package repository

// PRICE FILTER SOURCE LOCK — For Sale and Auction PostgreSQL hydration
// must apply inclusive min_price/max_price bounds inside the validation
// query, BEFORE page assembly / total / offset.
//
// Owner contract (incl. decision override):
//   - For Sale filters on for_sales.price_per_unit (canonical listing price).
//   - Auction filters on a.current_bid ONLY (Bid Saat Ini) — never
//     start_price, never buy_now_price.
//   - current_bid IS NULL (no bids yet) does not match when a bound is
//     present; no Start Price fallback.
//   - nil bounds are SQL NULL and never coerce to zero.
//   - No price field is added to Elasticsearch documents.

import (
	"strings"
	"testing"
)

func TestForSalePriceFilter_InValidationQueryOnCanonicalPrice(t *testing.T) {
	src := extractFuncSrcBySig(t, "func (r *SearchRepositoryImpl) validateForSaleCandidates")

	required := []struct {
		description string
		token       string
	}{
		{
			"inclusive lower bound on canonical listing price",
			"($2::bigint IS NULL OR fps.price_per_unit >= $2)",
		},
		{
			"inclusive upper bound on canonical listing price",
			"($3::bigint IS NULL OR fps.price_per_unit <= $3)",
		},
		{
			"filter args threaded from entity filters",
			"filters.MinPrice, filters.MaxPrice",
		},
	}
	for _, tt := range required {
		if !strings.Contains(src, tt.token) {
			t.Errorf("validateForSaleCandidates missing: %s\n  token: %q", tt.description, tt.token)
		}
	}

	forbidden := []string{
		// Buy Now does not exist on for_sales; price authority is price_per_unit only.
		"buy_now_price",
	}
	for _, token := range forbidden {
		if strings.Contains(src, token) {
			t.Errorf("validateForSaleCandidates must not use %q for For Sale price filter", token)
		}
	}
}

func TestAuctionPriceFilter_CurrentBidOnlyInValidationQuery(t *testing.T) {
	src := extractFuncSrcBySig(t, "func (r *SearchRepositoryImpl) validateAuctionCandidates")

	required := []struct {
		description string
		token       string
	}{
		{
			"inclusive lower bound on Current Bid (Bid Saat Ini)",
			"($2::bigint IS NULL OR a.current_bid >= $2)",
		},
		{
			"inclusive upper bound on Current Bid (Bid Saat Ini)",
			"($3::bigint IS NULL OR a.current_bid <= $3)",
		},
		{
			"filter args threaded from entity filters",
			"filters.MinPrice, filters.MaxPrice",
		},
	}
	for _, tt := range required {
		if !strings.Contains(src, tt.token) {
			t.Errorf("validateAuctionCandidates missing: %s\n  token: %q", tt.description, tt.token)
		}
	}

	// start_price and buy_now_price may still be SELECTed for display,
	// but must never appear in a price-range predicate.
	predicates := []string{
		"start_price >=",
		"start_price <=",
		"start_price >",
		"start_price <",
		"buy_now_price >=",
		"buy_now_price <=",
		"buy_now_price >",
		"buy_now_price <",
		"($2::bigint IS NULL OR a.start_price",
		"($3::bigint IS NULL OR a.start_price",
		"($2::bigint IS NULL OR a.buy_now_price",
		"($3::bigint IS NULL OR a.buy_now_price",
	}
	for _, token := range predicates {
		if strings.Contains(src, token) {
			t.Errorf("Auction price filter must use Current Bid only — found forbidden predicate: %q", token)
		}
	}
}

// TestForSalePriceFilter_AppliedBeforePageAssembly proves the filter lives
// in the PG validation helper (which SearchForSales consults before
// accepting a row into the page), not in a post-page client filter.
func TestForSalePriceFilter_AppliedBeforePageAssembly(t *testing.T) {
	pageSrc := extractFuncSrcBySig(t, "func (r *SearchRepositoryImpl) SearchForSales")
	validateSrc := extractFuncSrcBySig(t, "func (r *SearchRepositoryImpl) validateForSaleCandidates")

	// Page assembly must consult eligibility from validation — not re-filter price.
	if !strings.Contains(pageSrc, "validByID") {
		t.Error("SearchForSales must decide eligibility via validByID from validation")
	}
	if strings.Contains(pageSrc, "price_per_unit >=") || strings.Contains(pageSrc, "MinPrice") {
		t.Error("SearchForSales must not re-implement price filtering at page level")
	}
	if !strings.Contains(validateSrc, "price_per_unit >= $2") {
		t.Error("price filter must live in validateForSaleCandidates (pre-page)")
	}
}

// TestAuctionPriceFilter_AppliedBeforeTotalAndOffset proves auction price
// filtering happens in validation, so total = len(eligible) and offset
// slicing only see matching rows.
func TestAuctionPriceFilter_AppliedBeforeTotalAndOffset(t *testing.T) {
	pageSrc := extractFuncSrcBySig(t, "func (r *SearchRepositoryImpl) SearchAuctions")
	validateSrc := extractFuncSrcBySig(t, "func (r *SearchRepositoryImpl) validateAuctionCandidates")

	if !strings.Contains(pageSrc, "validateAuctionCandidates") {
		t.Error("SearchAuctions must validate via validateAuctionCandidates")
	}
	if !strings.Contains(pageSrc, "total := len(eligible)") {
		t.Error("SearchAuctions total must be derived from eligible sequence")
	}
	if strings.Contains(pageSrc, "current_bid >=") || strings.Contains(pageSrc, "MinPrice") {
		t.Error("SearchAuctions must not re-implement price filtering after validation")
	}
	if !strings.Contains(validateSrc, "current_bid >= $2") {
		t.Error("price filter must live in validateAuctionCandidates (pre-total)")
	}
}

// TestAuctionPriceFilter_NullCurrentBidDoesNotMatchWhenBoundPresent locks
// the SQL NULL semantics: when a bound is supplied, current_bid IS NULL
// fails the comparison and the row is excluded (no Start Price fallback).
// When no bound is supplied the predicate short-circuits and existing
// no-filter behaviour is unchanged.
func TestAuctionPriceFilter_NullCurrentBidDoesNotMatchWhenBoundPresent(t *testing.T) {
	// Models the pair of SQL predicates:
	//   ($2::bigint IS NULL OR a.current_bid >= $2)
	//   ($3::bigint IS NULL OR a.current_bid <= $3)
	priceInRange := func(minBound, maxBound, currentBid *int64) bool {
		if minBound != nil {
			if currentBid == nil || *currentBid < *minBound {
				return false
			}
		}
		if maxBound != nil {
			if currentBid == nil || *currentBid > *maxBound {
				return false
			}
		}
		return true
	}

	i64 := func(v int64) *int64 { return &v }

	// Owner override example: Open Bid 10k, Current Bid 200k, range 150k–250k → match.
	if !priceInRange(i64(150000), i64(250000), i64(200000)) {
		t.Error("Current Bid 200000 must match range 150000–250000")
	}
	// Inverse: Open Bid high, Current Bid low, same range → no match.
	if priceInRange(i64(150000), i64(250000), i64(10000)) {
		t.Error("Current Bid 10000 must not match range 150000–250000")
	}
	// Inclusive bounds.
	if !priceInRange(i64(200000), nil, i64(200000)) {
		t.Error("Current Bid equal to min bound must match (inclusive)")
	}
	if !priceInRange(nil, i64(200000), i64(200000)) {
		t.Error("Current Bid equal to max bound must match (inclusive)")
	}
	// NULL current_bid (no bids yet): excluded when bound present, kept when absent.
	if priceInRange(i64(1), nil, nil) {
		t.Error("NULL current_bid must not match when min bound present")
	}
	if priceInRange(nil, i64(1), nil) {
		t.Error("NULL current_bid must not match when max bound present")
	}
	if !priceInRange(nil, nil, nil) {
		t.Error("NULL current_bid must match when no bound (existing no-filter behaviour)")
	}
	// No-filter path: any current_bid matches.
	if !priceInRange(nil, nil, i64(1)) || !priceInRange(nil, nil, i64(999999)) {
		t.Error("absent bounds must not filter any current_bid value")
	}
}
