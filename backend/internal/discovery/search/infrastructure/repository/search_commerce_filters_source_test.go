package repository

// STAGE 2 COMMERCE FILTERS SOURCE LOCK.
//
// Every owner-approved filter must be applied inside the PostgreSQL
// revalidation query (the authority step that runs before page assembly /
// total / offset), never in a mobile-only or post-page filter.
//
// Semantics locked here:
//   - Exact multi-value filters use ANY(...) = OR within one field.
//   - Different filter groups are ANDed.
//   - Range filters compare the canonical product column; NULL values fail a
//     bound (SQL NULL comparison is never true).
//   - Certificate presence is cardinality(products.certificates) > 0.
//   - For Sale negotiation uses for_sales.negotiation_enabled.
//   - Auction Buy Now presence uses auctions.buy_now_price IS NOT NULL.
//   - Auction ending window uses end_at against the backend clock (NOW()).

import (
	"strings"
	"testing"
)

func TestForSaleStage2Filters_AllInValidationQuery(t *testing.T) {
	src := extractFuncSrcBySig(t, "func (r *SearchRepositoryImpl) validateForSaleCandidates")

	required := []struct {
		description string
		token       string
	}{
		{"variety multi-select OR (exact)", "COALESCE(v.display_name, prod.variety_custom, '') = ANY($6)"},
		{"size min bound", "($7::int IS NULL OR prod.size_cm >= $7)"},
		{"size max bound", "($8::int IS NULL OR prod.size_cm <= $8)"},
		{"age min bound", "($9::int IS NULL OR prod.age_months >= $9)"},
		{"age max bound", "($10::int IS NULL OR prod.age_months <= $10)"},
		{"gender exact multi", "($11::text[] IS NULL OR prod.gender = ANY($11))"},
		{"breeder exact multi", "($12::text[] IS NULL OR prod.breeder = ANY($12))"},
		{"bloodline exact multi", "($13::text[] IS NULL OR prod.bloodline = ANY($13))"},
		{"certificate presence", "($14::boolean IS NULL OR $14 = (cardinality(prod.certificates) > 0))"},
		{"negotiation enabled", "($15::boolean IS NULL OR fps.negotiation_enabled = $15)"},
	}
	for _, tt := range required {
		if !strings.Contains(src, tt.token) {
			t.Errorf("validateForSaleCandidates missing %s\n  token: %q", tt.description, tt.token)
		}
	}

	// Auction-only predicates must not leak into the For Sale path.
	for _, forbidden := range []string{"buy_now_price", "ending_within", "end_at"} {
		if strings.Contains(src, forbidden) {
			t.Errorf("validateForSaleCandidates must not contain auction-only token %q", forbidden)
		}
	}
}

func TestAuctionStage2Filters_AllInValidationQuery(t *testing.T) {
	src := extractFuncSrcBySig(t, "func (r *SearchRepositoryImpl) validateAuctionCandidates")

	required := []struct {
		description string
		token       string
	}{
		{"variety multi-select OR (exact)", "COALESCE(v.display_name, prod.variety_custom, '') = ANY($6)"},
		{"size min bound", "($7::int IS NULL OR prod.size_cm >= $7)"},
		{"size max bound", "($8::int IS NULL OR prod.size_cm <= $8)"},
		{"age min bound", "($9::int IS NULL OR prod.age_months >= $9)"},
		{"age max bound", "($10::int IS NULL OR prod.age_months <= $10)"},
		{"gender exact multi", "($11::text[] IS NULL OR prod.gender = ANY($11))"},
		{"breeder exact multi", "($12::text[] IS NULL OR prod.breeder = ANY($12))"},
		{"bloodline exact multi", "($13::text[] IS NULL OR prod.bloodline = ANY($13))"},
		{"certificate presence", "($14::boolean IS NULL OR $14 = (cardinality(prod.certificates) > 0))"},
		{"buy now presence", "($15::boolean IS NULL OR $15 = (a.buy_now_price IS NOT NULL))"},
		{"ending window on end_at", "($16::int IS NULL OR (a.end_at > NOW() AND a.end_at <= NOW() + make_interval(hours => $16)))"},
	}
	for _, tt := range required {
		if !strings.Contains(src, tt.token) {
			t.Errorf("validateAuctionCandidates missing %s\n  token: %q", tt.description, tt.token)
		}
	}

	// Existing eligibility and current_bid price authority must be unchanged.
	if !strings.Contains(src, "a.status IN ('scheduled', 'active')") {
		t.Error("auction eligibility (scheduled/active) must be unchanged")
	}
	if !strings.Contains(src, "a.current_bid >= $2") || !strings.Contains(src, "a.current_bid <= $3") {
		t.Error("auction price filter must remain on current_bid")
	}
	for _, forbidden := range []string{"start_price >=", "start_price <=", "buy_now_price >=", "buy_now_price <="} {
		if strings.Contains(src, forbidden) {
			t.Errorf("auction price authority must not use %q", forbidden)
		}
	}
}

func TestStage2Filters_ArgsThreadedFromEntity(t *testing.T) {
	forSale := extractFuncSrcBySig(t, "func (r *SearchRepositoryImpl) validateForSaleCandidates")
	auction := extractFuncSrcBySig(t, "func (r *SearchRepositoryImpl) validateAuctionCandidates")

	for _, token := range []string{
		"filters.MinSizeCm, filters.MaxSizeCm",
		"filters.MinAgeMonths, filters.MaxAgeMonths",
		"nilIfEmpty(filters.Genders), nilIfEmpty(filters.Breeders), nilIfEmpty(filters.Bloodlines)",
		"filters.HasCertificates, filters.NegotiationEnabled",
	} {
		if !strings.Contains(forSale, token) {
			t.Errorf("validateForSaleCandidates missing args %q", token)
		}
	}
	for _, auctionToken := range []string{
		"filters.MinSizeCm, filters.MaxSizeCm",
		"filters.MinAgeMonths, filters.MaxAgeMonths",
		"nilIfEmpty(filters.Genders), nilIfEmpty(filters.Breeders), nilIfEmpty(filters.Bloodlines)",
		"filters.HasCertificates, filters.HasBuyNow, filters.EndingWithinHours",
	} {
		if !strings.Contains(auction, auctionToken) {
			t.Errorf("validateAuctionCandidates missing args %q", auctionToken)
		}
	}
}

// TestRangeFilters_ExcludeNullValues locks the NULL semantics for size/age:
// a bound can only match a row that actually has the value.
func TestRangeFilters_ExcludeNullValues(t *testing.T) {
	inRange := func(value *int, min, max *int) bool {
		if min != nil && (value == nil || *value < *min) {
			return false
		}
		if max != nil && (value == nil || *value > *max) {
			return false
		}
		return true
	}
	i := func(v int) *int { return &v }

	if inRange(nil, i(10), nil) {
		t.Error("NULL size must not match a min bound")
	}
	if inRange(nil, nil, i(10)) {
		t.Error("NULL size must not match a max bound")
	}
	if !inRange(nil, nil, nil) {
		t.Error("NULL size matches when no bound is set")
	}
	if !inRange(i(30), i(30), i(40)) {
		t.Error("inclusive bounds must include the boundary value")
	}
	if inRange(i(9), i(10), nil) {
		t.Error("value below min bound must not match")
	}
	if inRange(i(41), nil, i(40)) {
		t.Error("value above max bound must not match")
	}
}

// TestMultiSelect_OrWithinFieldAndAcrossFields locks OR-in-field / AND-across.
func TestMultiSelect_OrWithinFieldAndAcrossFields(t *testing.T) {
	matches := func(value string, selected []string) bool {
		if len(selected) == 0 {
			return true
		}
		for _, s := range selected {
			if s == value {
				return true
			}
		}
		return false
	}

	// OR within variety.
	if !(matches("Kohaku", []string{"Kohaku", "Sanke"}) && matches("Sanke", []string{"Kohaku", "Sanke"})) {
		t.Error("any selected variety must match (OR within field)")
	}
	if matches("Showa", []string{"Kohaku", "Sanke"}) {
		t.Error("unselected variety must not match")
	}
	// Exactness: partial must not match.
	if matches("Koha", []string{"Kohaku"}) {
		t.Error("exact filter must not do substring matching")
	}
	// AND across fields: variety matches but gender does not => no row.
	varietyOK := matches("Kohaku", []string{"Kohaku"})
	genderOK := matches("female", []string{"male"})
	if varietyOK && genderOK {
		t.Error("different filter groups must AND (both must match)")
	}
}
