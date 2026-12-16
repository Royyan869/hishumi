package elasticsearch

// STAGE 2 — multi-select variety candidate pre-filter.
//
// Exactness is preserved: a single value still uses a `term` filter; more than
// one value uses a `terms` filter (OR within the field). PostgreSQL remains the
// filter authority and re-validates every candidate.

import (
	"context"
	"testing"
)

func TestSearchForSaleCandidates_MultiVarietyUsesTerms(t *testing.T) {
	idx, rec := newVarietyRecordingIndex(t)
	if _, err := idx.SearchForSaleCandidates(
		context.Background(), "koi", []string{"Kohaku", "Sanke", " "}, nil, nil, nil, 20,
	); err != nil {
		t.Fatalf("SearchForSaleCandidates: %v", err)
	}

	generic := decodeQueryBody(t, rec.lastBody)
	filters, _ := generic["query"].(map[string]interface{})["bool"].(map[string]interface{})["filter"].([]interface{})
	var terms map[string]interface{}
	for _, f := range filters {
		if clause, ok := f.(map[string]interface{})["terms"].(map[string]interface{}); ok {
			terms = clause
		}
	}
	if terms == nil {
		t.Fatalf("expected a terms clause for multi-variety, body: %s", rec.lastBody)
	}
	values, _ := terms["variety_name"].([]interface{})
	if len(values) != 2 || values[0] != "Kohaku" || values[1] != "Sanke" {
		t.Fatalf("terms values = %v, want [Kohaku Sanke] (blank dropped)", values)
	}
}

func TestSearchAuctionCandidates_MultiVarietyUsesTerms(t *testing.T) {
	idx, rec := newVarietyRecordingIndex(t)
	if _, _, err := idx.SearchAuctionCandidates(
		context.Background(), "koi", "relevance", "desc", []string{"Showa", "Tancho"}, nil, nil, 20,
	); err != nil {
		t.Fatalf("SearchAuctionCandidates: %v", err)
	}

	generic := decodeQueryBody(t, rec.lastBody)
	filters, _ := generic["query"].(map[string]interface{})["bool"].(map[string]interface{})["filter"].([]interface{})
	var terms map[string]interface{}
	for _, f := range filters {
		if clause, ok := f.(map[string]interface{})["terms"].(map[string]interface{}); ok {
			terms = clause
		}
	}
	if terms == nil {
		t.Fatalf("expected a terms clause for multi-variety, body: %s", rec.lastBody)
	}
	values, _ := terms["variety_name"].([]interface{})
	if len(values) != 2 || values[0] != "Showa" || values[1] != "Tancho" {
		t.Fatalf("terms values = %v, want [Showa Tancho]", values)
	}
}
