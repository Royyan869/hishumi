package elasticsearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/google/uuid"
)

// fakeESTransport is a minimal http.RoundTripper capturing requests for
// assertion and replaying scripted responses. Every response carries the
// X-Elastic-Product header the v8 client requires.
type fakeESTransport struct {
	t        *testing.T
	handler  func(req *http.Request, body []byte) *http.Response
	bodies   [][]byte
	reqPaths []string
}

func (f *fakeESTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(body))
	}
	f.bodies = append(f.bodies, body)
	p := req.URL.Path
	if req.URL.RawQuery != "" {
		p += "?" + req.URL.RawQuery
	}
	f.reqPaths = append(f.reqPaths, req.Method+" "+p)
	resp := f.handler(req, body)
	if resp.Header == nil {
		resp.Header = http.Header{}
	}
	resp.Header.Set("X-Elastic-Product", "Elasticsearch")
	return resp, nil
}

func esResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{},
	}
}

func newTestIndex(t *testing.T, handler func(req *http.Request, body []byte) *http.Response) (*Index, *fakeESTransport) {
	t.Helper()
	ft := &fakeESTransport{t: t, handler: handler}
	client, err := elasticsearch.NewClient(elasticsearch.Config{
		Addresses: []string{"http://es.test"},
		Transport: ft,
	})
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	return NewIndex(client, nil), ft
}

func TestBulkUpsertDocs_ExternalGteVersionAndLowercasedDoc(t *testing.T) {
	id := uuid.New()
	ui, ft := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		return esResp(200, `{"errors":false,"items":[{"index":{"_id":"`+id.String()+`","status":201}}]}`)
	})

	stale, err := ui.BulkUpsertDocs(context.Background(), UsersAlias, []DocWrite{
		{ID: id, Doc: BuildUserDoc(id, "JohanShop"), Rev: 7},
	})
	if err != nil {
		t.Fatalf("BulkUpsertDocs: %v", err)
	}
	if stale != 0 {
		t.Fatalf("stale = %d; want 0", stale)
	}

	raw := string(ft.bodies[0])
	for _, want := range []string{
		`"version":7`,
		`"version_type":"external_gte"`,
		`"username_prefix":"johanshop"`,
		`"username_ngram":"johanshop"`,
		`"doc_key":"` + id.String() + `"`,
		id.String(),
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("bulk body missing %s\nbody: %s", want, raw)
		}
	}
	if strings.Contains(raw, `"username":"JohanShop"`) {
		t.Errorf("doc must carry only normalized search fields, not raw username\nbody: %s", raw)
	}
	// NRT visibility: the bulk must wait for refresh so a read-after-write
	// (reconcile → search, tests, operators) can never observe a stale page.
	if !strings.Contains(ft.reqPaths[0], "refresh=wait_for") {
		t.Errorf("bulk request must use refresh=wait_for; got %s", ft.reqPaths[0])
	}
}

func TestBulkUpsertDocs_VersionConflictIsStaleNotError(t *testing.T) {
	id := uuid.New()
	ui, _ := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		return esResp(200, `{"errors":true,"items":[{"index":{"_id":"`+id.String()+`","status":409,"error":{"type":"version_conflict_engine_exception","reason":"conflict"}}}]}`)
	})

	stale, err := ui.BulkUpsertDocs(context.Background(), UsersAlias, []DocWrite{
		{ID: id, Doc: BuildUserDoc(id, "old"), Rev: 3},
	})
	if err != nil {
		t.Fatalf("version conflict must not be a hard error: %v", err)
	}
	if stale != 1 {
		t.Fatalf("stale = %d; want 1", stale)
	}
}

func TestBulkUpsertDocs_ServerErrorIsUnavailable(t *testing.T) {
	ui, _ := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		return esResp(503, `{"error":"down"}`)
	})
	_, err := ui.BulkUpsertDocs(context.Background(), UsersAlias, []DocWrite{
		{ID: uuid.New(), Doc: BuildUserDoc(uuid.New(), "x"), Rev: 1},
	})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v; want ErrUnavailable", err)
	}
}

func TestSearchUserCandidates_TwoTierPrefixPlusInfixAndScoreSort(t *testing.T) {
	ui, ft := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		return esResp(200, `{"hits":{"total":{"value":42},"hits":[{"_id":"`+uuid.New().String()+`"}]}}`)
	})

	ids, total, err := ui.SearchUserCandidates(context.Background(), "  Johan ", 30)
	if err != nil {
		t.Fatalf("SearchUserCandidates: %v", err)
	}
	if total != 42 || len(ids) != 1 {
		t.Fatalf("total=%d ids=%d; want 42/1", total, len(ids))
	}

	var body map[string]interface{}
	if err := json.Unmarshal(ft.bodies[0], &body); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	should, ok := body["query"].(map[string]interface{})["bool"].(map[string]interface{})["should"].([]interface{})
	if !ok || len(should) != 3 {
		t.Fatalf("query must be bool.should with [term, prefix, match]; got %v", body["query"])
	}
	clauses := make([]string, 0, 3)
	for _, c := range should {
		m := c.(map[string]interface{})
		for k := range m {
			clauses = append(clauses, k)
		}
	}
	for _, want := range []string{"term", "prefix", "match"} {
		found := false
		for _, c := range clauses {
			if c == want {
				found = true
			}
		}
		if !found {
			t.Errorf("bool.should missing %q clause; got %v", want, clauses)
		}
	}
	raw, _ := json.Marshal(body["query"])
	for _, want := range []string{`"username_prefix"`, `"username_ngram"`, `"minimum_should_match":1`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("query body missing %s\nbody: %s", want, raw)
		}
	}
	// Boost tiering: exact (10) > prefix (5) > infix (1).
	if !strings.Contains(string(raw), `"boost":10`) || !strings.Contains(string(raw), `"boost":5`) || !strings.Contains(string(raw), `"boost":1`) {
		t.Errorf("boost tiering 10/5/1 missing\nbody: %s", raw)
	}
	if body["_source"] != false {
		t.Errorf("_source must be false (ids only), got %v", body["_source"])
	}
	sortRaw, _ := json.Marshal(body["sort"])
	if !strings.Contains(string(sortRaw), "_score") || !strings.Contains(string(sortRaw), "username_prefix") || !strings.Contains(string(sortRaw), "doc_key") {
		t.Errorf("sort must be [_score, username_prefix, doc_key]; got %s", sortRaw)
	}
	scoreIdx := strings.Index(string(sortRaw), "_score")
	prefixIdx := strings.Index(string(sortRaw), "username_prefix")
	if scoreIdx > prefixIdx {
		t.Errorf("_score must sort before username_prefix; got %s", sortRaw)
	}
	if strings.Contains(string(sortRaw), `"_id"`) {
		t.Errorf("sorting on _id is forbidden by Elasticsearch 8 — must use doc_key; got %s", sortRaw)
	}
}

func TestSearchUserCandidates_TwoCharQueryOmitsNgramClause(t *testing.T) {
	ui, ft := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		return esResp(200, `{"hits":{"total":{"value":0},"hits":[]}}`)
	})
	if _, _, err := ui.SearchUserCandidates(context.Background(), "jo", 20); err != nil {
		t.Fatalf("SearchUserCandidates: %v", err)
	}
	raw := string(ft.bodies[0])
	if strings.Contains(raw, "username_ngram") {
		t.Errorf("2-char query must stay prefix-only (no ngram clause); got %s", raw)
	}
	if !strings.Contains(raw, `"prefix"`) {
		t.Errorf("2-char query must keep the prefix clause; got %s", raw)
	}
}

func TestSearchUserCandidates_IndexMissingIsUnavailableNotEmpty(t *testing.T) {
	ui, _ := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		return esResp(404, `{"error":{"type":"index_not_found_exception"}}`)
	})
	_, _, err := ui.SearchUserCandidates(context.Background(), "johan", 10)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("missing index must be ErrUnavailable (500), got %v", err)
	}
}

func TestCreatePhysical_400WithoutIndexIsLoudErrorNotSilentSuccess(t *testing.T) {
	ui, ft := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		switch {
		case req.Method == http.MethodHead:
			return esResp(404, `{}`) // nothing exists
		case req.Method == http.MethodGet:
			return esResp(404, `{}`) // no physical versions
		default: // PUT create → 400 illegal_argument (e.g. n-gram diff over the limit)
			return esResp(400, `{"error":{"type":"illegal_argument_exception","reason":"ngram diff"}}`)
		}
	})
	err := ui.EnsureAlias(context.Background(), "hishumi-probe-users", UsersIndexDefinition())
	if err == nil {
		t.Fatalf("rejected mapping must fail loudly, not masquerade as idempotent success")
	}
	if !strings.Contains(err.Error(), "create physical index") {
		t.Errorf("error must name the creation step; got %v", err)
	}
	// The alias flip must never be attempted after a failed creation.
	for _, p := range ft.reqPaths {
		if p == "POST /_aliases" {
			t.Errorf("alias flip attempted despite failed index creation")
		}
	}
}

func TestCreatePhysical_400WithExistingIndexStaysIdempotent(t *testing.T) {
	ui, _ := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		if strings.Contains(req.URL.Path, "_alias") {
			if req.Method == http.MethodHead {
				return esResp(404, "") // alias missing
			}
			return esResp(200, `{}`) // POST /_aliases flip
		}
		if req.Method == http.MethodHead {
			return esResp(200, `{}`) // physical exists (creation race won elsewhere)
		}
		if req.Method == http.MethodGet {
			return esResp(200, `{"hishumi-probe-users-v1":{}}`)
		}
		return esResp(400, `{"error":{"type":"resource_already_exists_exception"}}`)
	})
	// Alias missing + create racing an existing index: still converges.
	if err := ui.EnsureAlias(context.Background(), "hishumi-probe-users", UsersIndexDefinition()); err != nil {
		t.Fatalf("400 with existing physical must stay idempotent; got %v", err)
	}
}

func TestEnsureAlias_IdempotentWhenAliasPresent(t *testing.T) {
	ui, ft := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		if strings.Contains(req.URL.Path, "_alias") || strings.Contains(req.URL.Path, "_aliases") {
			if req.Method == http.MethodHead {
				return esResp(200, "")
			}
			return esResp(200, `{}`)
		}
		return esResp(200, `{}`)
	})
	if err := ui.EnsureAlias(context.Background(), UsersAlias, UsersIndexDefinition()); err != nil {
		t.Fatalf("EnsureAlias: %v", err)
	}
	for _, p := range ft.reqPaths {
		if strings.HasPrefix(p, "PUT /"+UsersAlias) {
			t.Errorf("no index/alias writes expected when alias exists; saw %s", p)
		}
	}
}

func TestEnsureAlias_CreatesV1AndWiresAliasWhenAbsent(t *testing.T) {
	var created string
	ui, ft := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		switch {
		case req.Method == http.MethodHead && strings.Contains(req.URL.Path, "_alias"):
			return esResp(404, "")
		case req.Method == http.MethodGet && strings.Contains(req.URL.Path, UsersAlias+"-v*"):
			return esResp(404, `{}`)
		case req.Method == http.MethodPut && strings.Contains(req.URL.Path, UsersAlias+"-v1"):
			created = req.URL.Path
			return esResp(200, `{}`)
		case req.Method == http.MethodPost && strings.Contains(req.URL.Path, "_aliases"):
			return esResp(200, `{}`)
		}
		return esResp(200, `{}`)
	})
	if err := ui.EnsureAlias(context.Background(), UsersAlias, UsersIndexDefinition()); err != nil {
		t.Fatalf("EnsureAlias: %v", err)
	}
	if !strings.Contains(created, UsersAlias+"-v1") {
		t.Errorf("physical v1 not created; paths: %v", ft.reqPaths)
	}
	sawAliasAdd := false
	for _, p := range ft.reqPaths {
		if p == "POST /_aliases" {
			sawAliasAdd = true
		}
	}
	if !sawAliasAdd {
		t.Errorf("alias wiring call missing; paths: %v", ft.reqPaths)
	}
	// The alias body must reference both the alias and the physical index.
	for _, b := range ft.bodies {
		if strings.Contains(string(b), `"alias":"`+UsersAlias+`"`) && strings.Contains(string(b), UsersAlias+"-v1") {
			return
		}
	}
	t.Errorf("no _aliases body wired %s -> %s-v1", UsersAlias, UsersAlias)
}

func TestBuildUserDoc_NormalizesCaseAndCarriesSortKey(t *testing.T) {
	id := uuid.New()
	doc := BuildUserDoc(id, "KoiLover88")
	if doc["username_prefix"] != "koilover88" {
		t.Fatalf("username_prefix = %q; want %q", doc["username_prefix"], "koilover88")
	}
	if doc["username_ngram"] != "koilover88" {
		t.Fatalf("username_ngram = %q; want %q", doc["username_ngram"], "koilover88")
	}
	if doc["doc_key"] != id.String() {
		t.Fatalf("doc_key = %q; want %q", doc["doc_key"], id.String())
	}
	if len(doc) != 3 {
		t.Fatalf("doc must carry exactly three fields, got %v", doc)
	}
}

func TestUsersIndexDefinition_HasNgramInfixField(t *testing.T) {
	def := UsersIndexDefinition()
	raw, _ := json.Marshal(def)
	for _, want := range []string{
		`"username_ngram"`, `"username_ngram_index"`, `"username_ngram_search"`,
		`"username_ngram_filter"`, `"ngram"`, `"min_gram":2`, `"max_gram":20`, `"keyword"`,
		`"index.max_ngram_diff":18`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("users mapping missing %s\nmapping: %s", want, raw)
		}
	}
	// username_prefix authority must be untouched.
	props := def["mappings"].(map[string]interface{})["properties"].(map[string]interface{})
	prefix, ok := props["username_prefix"].(map[string]interface{})
	if !ok || prefix["type"] != "keyword" || prefix["normalizer"] != "lowercase_normalizer" {
		t.Errorf("username_prefix mapping must stay keyword+lowercase_normalizer; got %v", props["username_prefix"])
	}
}
