package elasticsearch

// UNIT — Variety exact-match filter contract on SearchForSaleCandidates
// and SearchAuctionCandidates: the variety_name keyword term filter is
// applied as a bool.filter (exact match), never as a text-match —
// "Kohaku" never matches "Shiro Utsuri" via substring.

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

type varietyRecordingTransport struct {
	lastBody []byte
}

func (r *varietyRecordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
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

func newVarietyRecordingIndex(t *testing.T) (*Index, *varietyRecordingTransport) {
	t.Helper()
	rec := &varietyRecordingTransport{}
	client, err := esclient.NewClient(esclient.Config{
		Addresses: []string{"http://variety.engine.stub"},
		Transport: rec,
	})
	if err != nil {
		t.Fatalf("stub client: %v", err)
	}
	return NewIndex(client, nil), rec
}

func decodeQueryBody(t *testing.T, raw []byte) map[string]interface{} {
	t.Helper()
	var generic map[string]interface{}
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	return generic
}

func TestSearchForSaleCandidates_VarietyFilterIsExactTerm(t *testing.T) {
	idx, rec := newVarietyRecordingIndex(t)
	name := "Kohaku"
	if _, err := idx.SearchForSaleCandidates(context.Background(), "koi", []string{name}, nil, nil, nil, 20); err != nil {
		t.Fatalf("SearchForSaleCandidates: %v", err)
	}
	generic := decodeQueryBody(t, rec.lastBody)
	query, _ := generic["query"].(map[string]interface{})
	boolClause, ok := query["bool"].(map[string]interface{})
	if !ok {
		t.Fatalf("query must be bool when variety filter present, got %v", query)
	}
	filters, _ := boolClause["filter"].([]interface{})
	if len(filters) != 3 {
		t.Fatalf("expected 3 filter clauses (exists province_id + status + variety term), got %d", len(filters))
	}
	term, ok := filters[2].(map[string]interface{})["term"].(map[string]interface{})
	if !ok {
		t.Fatalf("filter[2] must be a variety term clause, got %v", filters[2])
	}
	if term["variety_name"] != "Kohaku" {
		t.Fatalf("variety_name term = %v, want Kohaku (exact)", term["variety_name"])
	}
	must, _ := boolClause["must"].([]interface{})
	if len(must) != 1 {
		t.Fatalf("expected multi_match in must, got %v", boolClause["must"])
	}
}

func TestSearchForSaleCandidates_NoVarietyFilterIsPlainMultiMatch(t *testing.T) {
	idx, rec := newVarietyRecordingIndex(t)
	if _, err := idx.SearchForSaleCandidates(context.Background(), "koi", nil, nil, nil, nil, 20); err != nil {
		t.Fatalf("SearchForSaleCandidates: %v", err)
	}
	generic := decodeQueryBody(t, rec.lastBody)
	boolQ, ok := generic["query"].(map[string]interface{})["bool"].(map[string]interface{})
	if !ok {
		t.Fatalf("query must be bool-wrapped, got %v", generic["query"])
	}
	filters, _ := boolQ["filter"].([]interface{})
	if len(filters) != 2 {
		t.Fatalf("no variety filter must have exists + status filters, got %d", len(filters))
	}
	if _, ok := filters[0].(map[string]interface{})["exists"]; !ok {
		t.Fatalf("filter[0] must be exists province_id, got %v", filters[0])
	}
	if _, ok := filters[1].(map[string]interface{})["term"]; !ok {
		t.Fatalf("filter[1] must be status term, got %v", filters[1])
	}
}

func TestSearchForSaleCandidates_EmptyVarietyStringIsNoFilter(t *testing.T) {
	idx, rec := newVarietyRecordingIndex(t)
	empty := "   "
	if _, err := idx.SearchForSaleCandidates(context.Background(), "koi", []string{empty}, nil, nil, nil, 20); err != nil {
		t.Fatalf("SearchForSaleCandidates: %v", err)
	}
	generic := decodeQueryBody(t, rec.lastBody)
	boolQ, ok := generic["query"].(map[string]interface{})["bool"].(map[string]interface{})
	if !ok {
		t.Fatalf("query must be bool-wrapped, got %v", generic["query"])
	}
	filters, _ := boolQ["filter"].([]interface{})
	if len(filters) != 2 {
		t.Fatalf("blank variety must not add a filter, got %d filter clauses", len(filters))
	}
}

func TestSearchAuctionCandidates_VarietyFilterIsExactTerm(t *testing.T) {
	idx, rec := newVarietyRecordingIndex(t)
	name := "Shiro Utsuri"
	if _, _, err := idx.SearchAuctionCandidates(context.Background(), "koi", "relevance", "desc", []string{name}, nil, nil, 20); err != nil {
		t.Fatalf("SearchAuctionCandidates: %v", err)
	}
	generic := decodeQueryBody(t, rec.lastBody)
	query, _ := generic["query"].(map[string]interface{})
	boolClause, ok := query["bool"].(map[string]interface{})
	if !ok {
		t.Fatalf("query must be bool when variety filter present, got %v", query)
	}
	filters, _ := boolClause["filter"].([]interface{})
	if len(filters) < 3 {
		t.Fatalf("expected at least 3 filter clauses (exists + status terms + variety term), got %d", len(filters))
	}
	term, ok := filters[2].(map[string]interface{})["term"].(map[string]interface{})
	if !ok {
		t.Fatalf("filter[2] must be a variety term clause, got %v", filters[2])
	}
	if term["variety_name"] != "Shiro Utsuri" {
		t.Fatalf("variety_name term = %v, want Shiro Utsuri", term["variety_name"])
	}
}

func TestSearchAuctionCandidates_NoVarietyFilterIsPlainMultiMatch(t *testing.T) {
	idx, rec := newVarietyRecordingIndex(t)
	if _, _, err := idx.SearchAuctionCandidates(context.Background(), "koi", "relevance", "desc", nil, nil, nil, 20); err != nil {
		t.Fatalf("SearchAuctionCandidates: %v", err)
	}
	generic := decodeQueryBody(t, rec.lastBody)
	boolQ, ok := generic["query"].(map[string]interface{})["bool"].(map[string]interface{})
	if !ok {
		t.Fatalf("query must be bool-wrapped, got %v", generic["query"])
	}
	filters, _ := boolQ["filter"].([]interface{})
	if len(filters) != 2 {
		t.Fatalf("no variety filter must have exists + status filters, got %d", len(filters))
	}
}

// Exact-match semantics: the keyword variety term filter never does
// substring. "Koha" must not match "Kohaku" — proven by the filter
// clause carrying a term (not a wildcard/regexp/fuzzy) on variety_name.
// The TEXT query intentionally uses match_phrase_prefix for the prefix
// tier, so the "prefix" check is scoped to the filter clause only.
func TestSearchForSaleCandidates_VarietyFilterIsNotSubstring(t *testing.T) {
	idx, rec := newVarietyRecordingIndex(t)
	partial := "Koha"
	if _, err := idx.SearchForSaleCandidates(context.Background(), "koi", []string{partial}, nil, nil, nil, 20); err != nil {
		t.Fatalf("SearchForSaleCandidates: %v", err)
	}
	raw := string(rec.lastBody)
	for _, forbidden := range []string{"wildcard", "regexp", "fuzzy"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("variety filter must be exact term, not substring — found %q in %s", forbidden, raw)
		}
	}
	generic := decodeQueryBody(t, rec.lastBody)
	filters, _ := generic["query"].(map[string]interface{})["bool"].(map[string]interface{})["filter"].([]interface{})
	found := false
	for _, f := range filters {
		if term, ok := f.(map[string]interface{})["term"].(map[string]interface{}); ok {
			if term["variety_name"] == "Koha" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("variety_name filter must be an exact term clause; filters: %v", filters)
	}
	if !strings.Contains(raw, `"variety_name"`) {
		t.Fatalf("variety_name must appear in the request: %s", raw)
	}
}

// Auction eligibility pre-filter: only scheduled and active auctions are
// searchable (owner decision). The ES query must carry a terms filter on
// status so ended/cancelled candidates never consume the scan budget.
func TestSearchAuctionCandidates_StatusFilterExcludesEnded(t *testing.T) {
	idx, rec := newVarietyRecordingIndex(t)
	if _, _, err := idx.SearchAuctionCandidates(context.Background(), "koi", "relevance", "desc", nil, nil, nil, 20); err != nil {
		t.Fatalf("SearchAuctionCandidates: %v", err)
	}
	generic := decodeQueryBody(t, rec.lastBody)
	boolQ, ok := generic["query"].(map[string]interface{})["bool"].(map[string]interface{})
	if !ok {
		t.Fatalf("query must be bool-wrapped, body: %s", rec.lastBody)
	}
	filters, _ := boolQ["filter"].([]interface{})
	if len(filters) < 2 {
		t.Fatalf("expected at least 2 filter clauses, got %d", len(filters))
	}
	statusFilter, ok := filters[1].(map[string]interface{})["terms"].(map[string]interface{})
	if !ok {
		t.Fatalf("filter[1] must be a terms clause for status, got %v", filters[1])
	}
	statuses, _ := statusFilter["status"].([]interface{})
	if len(statuses) != 2 {
		t.Fatalf("status terms must contain exactly 2 values (scheduled, active), got %v", statuses)
	}
	statusSet := map[string]bool{}
	for _, s := range statuses {
		statusSet[s.(string)] = true
	}
	if !statusSet["scheduled"] || !statusSet["active"] {
		t.Fatalf("status terms must be [scheduled, active], got %v", statuses)
	}
	if statusSet["ended"] {
		t.Fatalf("ended must NOT be in the ES status filter")
	}
}

// For-sale eligibility pre-filter: only active listings are searchable.
// The ES query must carry a term filter on status so sold/withdrawn
// candidates never consume the keyset scan budget.
func TestSearchForSaleCandidates_StatusFilterIsActiveOnly(t *testing.T) {
	idx, rec := newVarietyRecordingIndex(t)
	if _, err := idx.SearchForSaleCandidates(context.Background(), "koi", nil, nil, nil, nil, 20); err != nil {
		t.Fatalf("SearchForSaleCandidates: %v", err)
	}
	generic := decodeQueryBody(t, rec.lastBody)
	boolQ, ok := generic["query"].(map[string]interface{})["bool"].(map[string]interface{})
	if !ok {
		t.Fatalf("query must be bool-wrapped, body: %s", rec.lastBody)
	}
	filters, _ := boolQ["filter"].([]interface{})
	if len(filters) < 2 {
		t.Fatalf("expected at least 2 filter clauses, got %d", len(filters))
	}
	statusFilter, ok := filters[1].(map[string]interface{})["term"].(map[string]interface{})
	if !ok {
		t.Fatalf("filter[1] must be a term clause for status, got %v", filters[1])
	}
	if statusFilter["status"] != "active" {
		t.Fatalf("for-sale status term must be 'active', got %v", statusFilter["status"])
	}
}
