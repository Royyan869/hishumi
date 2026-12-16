package elasticsearch

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hishumi/backend/internal/discovery/search/entity"
)

func TestSearchForSaleCandidates_TieredMatchScoreSortKeyset(t *testing.T) {
	id := uuid.New()
	createdAt := time.Date(2026, 11, 20, 10, 0, 0, 123000000, time.UTC)
	ui, ft := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		return esResp(200, `{"hits":{"hits":[{"_score":2.5,"_id":"`+id.String()+`","_source":{"created_at":"`+createdAt.Format(time.RFC3339Nano)+`"}}]}}`)
	})

	after := &entity.ForSaleCursor{Score: 1.5, CreatedAt: createdAt, ID: id}
	cands, err := ui.SearchForSaleCandidates(context.Background(), " Kohaku ", nil, nil, nil, after, 21)
	if err != nil {
		t.Fatalf("SearchForSaleCandidates: %v", err)
	}
	if len(cands) != 1 || cands[0].ID != id || !cands[0].CreatedAt.Equal(createdAt) {
		t.Fatalf("candidates = %+v; want the single hit with full-precision created_at", cands)
	}
	if cands[0].Score != 2.5 {
		t.Fatalf("candidate Score = %v; want 2.5 from _score", cands[0].Score)
	}

	var body map[string]interface{}
	if err := json.Unmarshal(ft.bodies[0], &body); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	boolQ, ok := body["query"].(map[string]interface{})["bool"].(map[string]interface{})
	if !ok {
		t.Fatalf("query must be bool-wrapped, body: %s", ft.bodies[0])
	}
	must, ok := boolQ["must"].([]interface{})
	if !ok || len(must) != 1 {
		t.Fatalf("bool.must must hold the single tiered should-clause, body: %s", ft.bodies[0])
	}
	should, ok := must[0].(map[string]interface{})["bool"].(map[string]interface{})["should"].([]interface{})
	if !ok || len(should) != 3 {
		t.Fatalf("must[0] must be bool.should with [whole, phrase_prefix, ngram], body: %s", ft.bodies[0])
	}
	raw, _ := json.Marshal(should)
	for _, want := range []string{`"title^3"`, `"phrase_prefix"`, `title.ngram`, `"operator":"and"`, `"minimum_should_match":1`} {
		if !strings.Contains(string(raw), want) && !strings.Contains(string(ft.bodies[0]), want) {
			t.Errorf("tiered query missing %s; should-clauses: %s", want, raw)
		}
	}
	fields, _ := json.Marshal(boolQ["filter"])
	if !strings.Contains(string(fields), `"province_id"`) {
		t.Fatalf("bool.filter must include exists province_id eligibility gate; got %s", fields)
	}
	sortRaw, _ := json.Marshal(body["sort"])
	scoreIdx := strings.Index(string(sortRaw), "_score")
	createdIdx := strings.Index(string(sortRaw), `"created_at"`)
	docIdx := strings.Index(string(sortRaw), `"doc_key"`)
	if scoreIdx < 0 || createdIdx < 0 || docIdx < 0 || !(scoreIdx < createdIdx && createdIdx < docIdx) {
		t.Errorf("sort must be [_score desc, created_at desc, doc_key desc]; got %s", sortRaw)
	}
	afterRaw, _ := json.Marshal(body["search_after"])
	afterStr := string(afterRaw)
	if !strings.Contains(afterStr, "1.5") || !strings.Contains(afterStr, createdAt.Format(time.RFC3339Nano)) || !strings.Contains(afterStr, id.String()) {
		t.Errorf("search_after must carry (score, created_at, id); got %s", afterStr)
	}
	srcRaw, _ := json.Marshal(body["_source"])
	if !strings.Contains(string(srcRaw), "created_at") {
		t.Errorf("_source must include created_at for exact cursor building; got %s", srcRaw)
	}
}

func TestSearchForSaleCandidates_TwoCharQueryStaysWholeTokenOnly(t *testing.T) {
	ui, ft := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		return esResp(200, `{"hits":{"hits":[]}}`)
	})
	if _, err := ui.SearchForSaleCandidates(context.Background(), "ko", nil, nil, nil, nil, 21); err != nil {
		t.Fatalf("SearchForSaleCandidates: %v", err)
	}
	raw := string(ft.bodies[0])
	if strings.Contains(raw, ".ngram") || strings.Contains(raw, "phrase_prefix") {
		t.Errorf("2-char query must stay whole-token only (no ngram/phrase_prefix tiers); body: %s", raw)
	}
	if !strings.Contains(raw, "multi_match") {
		t.Errorf("2-char query must keep the whole-token multi_match; body: %s", raw)
	}
}

func TestSearchForSaleCandidates_MultiwordQueryRequiresAllTerms(t *testing.T) {
	ui, ft := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		return esResp(200, `{"hits":{"hits":[]}}`)
	})
	if _, err := ui.SearchForSaleCandidates(context.Background(), "koi koh", nil, nil, nil, nil, 21); err != nil {
		t.Fatalf("SearchForSaleCandidates: %v", err)
	}
	raw := string(ft.bodies[0])
	if strings.Count(raw, `"operator":"and"`) < 2 {
		t.Errorf("whole-token and ngram clauses must both use AND so partial words narrow, not widen; body: %s", raw)
	}
}

func TestSearchForSaleCandidates_FirstPageOmitsSearchAfter(t *testing.T) {
	ui, ft := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		return esResp(200, `{"hits":{"hits":[]}}`)
	})
	if _, err := ui.SearchForSaleCandidates(context.Background(), "koi", nil, nil, nil, nil, 21); err != nil {
		t.Fatalf("SearchForSaleCandidates: %v", err)
	}
	if strings.Contains(string(ft.bodies[0]), "search_after") {
		t.Errorf("first page must omit search_after entirely; body: %s", ft.bodies[0])
	}
}

func TestSearchForSaleCandidates_AliasMissingIsUnavailable(t *testing.T) {
	ui, _ := newTestIndex(t, func(req *http.Request, body []byte) *http.Response {
		return esResp(404, `{"error":{"type":"index_not_found_exception"}}`)
	})
	_, err := ui.SearchForSaleCandidates(context.Background(), "koi", nil, nil, nil, nil, 21)
	if err == nil || !strings.Contains(err.Error(), ErrUnavailable.Error()) {
		t.Fatalf("missing alias must surface ErrUnavailable; got %v", err)
	}
}

func TestBuildForSaleDoc_CarriesTextKeysetAndSortKey(t *testing.T) {
	id := uuid.New()
	createdAt := time.Date(2026, 11, 20, 10, 0, 0, 987654321, time.UTC)
	doc := BuildForSaleDoc(id, "Kohaku Nishikigoi", "Kohaku", "pelagic import", nil, nil, "active", createdAt)
	if doc["title"] != "Kohaku Nishikigoi" || doc["variety"] != "Kohaku" || doc["description"] != "pelagic import" {
		t.Fatalf("text fields wrong: %v", doc)
	}
	if doc["created_at"] != createdAt.Format(time.RFC3339Nano) {
		t.Fatalf("created_at = %q; want RFC3339Nano %q", doc["created_at"], createdAt.Format(time.RFC3339Nano))
	}
	if doc["doc_key"] != id.String() {
		t.Fatalf("doc_key = %q; want %q", doc["doc_key"], id.String())
	}
	if len(doc) != 7 {
		t.Fatalf("doc must carry exactly seven fields, got %v", doc)
	}
	for _, forbidden := range []string{"seller_id", "price", "quantity"} {
		if _, ok := doc[forbidden]; ok {
			t.Errorf("doc must never carry eligibility/display field %q", forbidden)
		}
	}
}

func TestForSaleIndexDefinition_HasNgramInfixSurface(t *testing.T) {
	def := ForSaleIndexDefinition()
	raw, _ := json.Marshal(def)
	for _, want := range []string{
		`"ngram"`, `"commerce_ngram_index"`, `"commerce_ngram_filter"`,
		`"min_gram":2`, `"max_gram":20`, `"index.max_ngram_diff":18`,
		`"title"`, `"variety"`, `"description"`, `"search_analyzer":"hishumi_simple"`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("for-sale mapping missing %s", want)
		}
	}
	// Whole-token authority untouched: base analyzer stays hishumi_simple.
	props := def["mappings"].(map[string]interface{})["properties"].(map[string]interface{})
	for _, f := range []string{"title", "variety", "description"} {
		field, ok := props[f].(map[string]interface{})
		if !ok || field["analyzer"] != "hishumi_simple" {
			t.Errorf("%s base analyzer must stay hishumi_simple; got %v", f, props[f])
		}
	}
}

func TestForSaleDocSource_UsesCanonicalPublicDiscoveryPredicate(t *testing.T) {
	_, thisFile, _, _ := runtime.Caller(0)
	source, err := os.ReadFile(filepath.Join(filepath.Dir(thisFile), "for_sale_doc_source.go"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(source), `sharedpkg.ForSalePublicDiscoveryPredicateSQL("fps", "u")`); got != 3 {
		t.Fatalf("pager, keep-set, and live-count must all use the canonical public predicate, got %d uses", got)
	}
}
