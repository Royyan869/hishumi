package elasticsearch

// UNIT — SearchAuctionCandidates request contract: tiered multi_match
// (whole-token, phrase_prefix, ngram) over title/description,
// deterministic sort with doc_key tie-breaker, track_total_hits for the
// exact-overflow contract, and NO wildcard/regexp/fuzzy residue.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	esclient "github.com/elastic/go-elasticsearch/v8"
)

type recordingTransport struct {
	lastBody []byte
}

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		body, _ := io.ReadAll(req.Body)
		r.lastBody = body
	}
	return &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(bytes.NewReader([]byte(`{"hits":{"total":{"value":0},"hits":[]}}`))),
		Header:     http.Header{"X-Elastic-Product": []string{"Elasticsearch"}},
	}, nil
}

func newRecordingIndex(t *testing.T) (*Index, *recordingTransport) {
	t.Helper()
	rec := &recordingTransport{}
	client, err := esclient.NewClient(esclient.Config{
		Addresses: []string{"http://auction.engine.stub"},
		Transport: rec,
	})
	if err != nil {
		t.Fatalf("stub client: %v", err)
	}
	return NewIndex(client, nil), rec
}

func TestSearchAuctionCandidates_TieredMatchQueryAndDeterministicSort(t *testing.T) {
	idx, rec := newRecordingIndex(t)

	if _, _, err := idx.SearchAuctionCandidates(context.Background(), "Kohaku", "relevance", "desc", nil, nil, nil, 100); err != nil {
		t.Fatalf("SearchAuctionCandidates: %v", err)
	}

	// Decode generically to assert both query and sort.
	var generic map[string]interface{}
	if err := json.Unmarshal(rec.lastBody, &generic); err != nil {
		t.Fatalf("decode request body: %v", err)
	}

	boolQ, ok := generic["query"].(map[string]interface{})["bool"].(map[string]interface{})
	if !ok {
		t.Fatalf("query must be bool-wrapped, body: %s", rec.lastBody)
	}
	must, ok := boolQ["must"].([]interface{})
	if !ok || len(must) != 1 {
		t.Fatalf("bool.must must hold the single tiered should-clause, body: %s", rec.lastBody)
	}
	should, ok := must[0].(map[string]interface{})["bool"].(map[string]interface{})["should"].([]interface{})
	if !ok || len(should) != 3 {
		t.Fatalf("must[0] must be bool.should with [whole, phrase_prefix, ngram], body: %s", rec.lastBody)
	}
	rawShould, _ := json.Marshal(should)
	for _, want := range []string{`"title^3"`, `"phrase_prefix"`, `title.ngram`, `"operator":"and"`, `"minimum_should_match":1`} {
		if !strings.Contains(string(rawShould), want) && !strings.Contains(string(rec.lastBody), want) {
			t.Errorf("tiered query missing %s; should-clauses: %s", want, rawShould)
		}
	}

	// Relevance sort: _score desc, created_at desc, doc_key asc.
	sortSpec, _ := generic["sort"].([]interface{})
	if len(sortSpec) != 3 {
		t.Fatalf("relevance sort must have 3 keys (_score, created_at, doc_key), got %v", sortSpec)
	}
	if got := sortSpec[0].(map[string]interface{})["_score"].(map[string]interface{})["order"]; got != "desc" {
		t.Errorf("_score order = %v, want desc", got)
	}
	if got := sortSpec[1].(map[string]interface{})["created_at"].(map[string]interface{})["order"]; got != "desc" {
		t.Errorf("created_at order = %v, want desc", got)
	}
	if got := sortSpec[2].(map[string]interface{})["doc_key"].(map[string]interface{})["order"]; got != "asc" {
		t.Errorf("doc_key tie-break order = %v, want asc", got)
	}
	if generic["track_total_hits"] != true {
		t.Errorf("track_total_hits must be true for the exact-overflow contract")
	}

	raw := string(rec.lastBody)
	for _, forbidden := range []string{"wildcard", "regexp", "fuzzy"} {
		if strings.Contains(raw, forbidden) {
			t.Errorf("auction query must not use %q in %s", forbidden, raw)
		}
	}
}

func TestSearchAuctionCandidates_TwoCharQueryStaysWholeTokenOnly(t *testing.T) {
	idx, rec := newRecordingIndex(t)

	if _, _, err := idx.SearchAuctionCandidates(context.Background(), "ko", "relevance", "desc", nil, nil, nil, 20); err != nil {
		t.Fatalf("SearchAuctionCandidates: %v", err)
	}
	raw := string(rec.lastBody)
	if strings.Contains(raw, ".ngram") || strings.Contains(raw, "phrase_prefix") {
		t.Errorf("2-char query must stay whole-token only (no ngram/phrase_prefix tiers); body: %s", raw)
	}
}

func TestAuctionsIndexDefinition_HasNgramInfixSurface(t *testing.T) {
	def := AuctionsIndexDefinition()
	raw, _ := json.Marshal(def)
	for _, want := range []string{
		`"ngram"`, `"auction_ngram_index"`, `"auction_ngram_filter"`,
		`"min_gram":2`, `"max_gram":20`, `"index.max_ngram_diff":18`,
		`"title"`, `"description"`, `"search_analyzer":"hishumi_simple"`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("auction mapping missing %s", want)
		}
	}
	props := def["mappings"].(map[string]interface{})["properties"].(map[string]interface{})
	for _, f := range []string{"title", "description"} {
		field, ok := props[f].(map[string]interface{})
		if !ok || field["analyzer"] != "hishumi_simple" {
			t.Errorf("%s base analyzer must stay hishumi_simple; got %v", f, props[f])
		}
	}
}

func TestSearchAuctionCandidates_CreatedAtSortUsesIndexedTimestampAndDocKey(t *testing.T) {
	idx, rec := newRecordingIndex(t)

	if _, _, err := idx.SearchAuctionCandidates(context.Background(), "koi", "created_at", "asc", nil, nil, nil, 50); err != nil {
		t.Fatalf("SearchAuctionCandidates: %v", err)
	}
	var generic map[string]interface{}
	if err := json.Unmarshal(rec.lastBody, &generic); err != nil {
		t.Fatalf("decode: %v", err)
	}
	sortSpec, _ := generic["sort"].([]interface{})
	if len(sortSpec) != 2 {
		t.Fatalf("created_at sort must have 2 keys, got %v", sortSpec)
	}
	if got := sortSpec[0].(map[string]interface{})["created_at"].(map[string]interface{})["order"]; got != "asc" {
		t.Errorf("created_at order = %v, want asc", got)
	}
	if got := sortSpec[1].(map[string]interface{})["doc_key"].(map[string]interface{})["order"]; got != "asc" {
		t.Errorf("doc_key tie-break order = %v, want asc", got)
	}
}
