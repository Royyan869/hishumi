package http

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestNormalizeFilterValues_TrimsAndDropsBlanks(t *testing.T) {
	if got := normalizeFilterValues(nil); got != nil {
		t.Fatalf("nil input must stay nil, got %v", got)
	}
	if got := normalizeFilterValues([]string{"", "  "}); got != nil {
		t.Fatalf("blank-only input must become nil (no empty IN set), got %v", got)
	}
	got := normalizeFilterValues([]string{" Kohaku ", "", "Sanke"})
	if len(got) != 2 || got[0] != "Kohaku" || got[1] != "Sanke" {
		t.Fatalf("normalize = %v, want [Kohaku Sanke]", got)
	}
}

func TestValidRange(t *testing.T) {
	i := func(v int) *int { return &v }
	if !validRange(nil, i(10)) || !validRange(i(10), nil) || !validRange(nil, nil) {
		t.Error("single-sided / absent ranges are valid")
	}
	if !validRange(i(10), i(10)) {
		t.Error("equal bounds are valid (inclusive)")
	}
	if validRange(i(11), i(10)) {
		t.Error("min > max must be invalid")
	}
}

func TestSearchForSalesRequest_BindsRepeatedFilterParams(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET",
		"/?q=koi&variety=Kohaku&variety=Sanke&gender=male&breeder=Jumbo&bloodline=Marudo"+
			"&min_size_cm=20&max_size_cm=60&min_age_months=6&max_age_months=24"+
			"&has_certificates=true&negotiation_enabled=true", nil)

	var req SearchForSalesRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		t.Fatalf("bind: %v", err)
	}
	if len(req.Varieties) != 2 || req.Varieties[0] != "Kohaku" || req.Varieties[1] != "Sanke" {
		t.Fatalf("varieties = %v", req.Varieties)
	}
	if len(req.Genders) != 1 || req.Genders[0] != "male" {
		t.Fatalf("genders = %v", req.Genders)
	}
	if len(req.Breeders) != 1 || len(req.Bloodlines) != 1 {
		t.Fatalf("breeders=%v bloodlines=%v", req.Breeders, req.Bloodlines)
	}
	if req.MinSizeCm == nil || *req.MinSizeCm != 20 || req.MaxSizeCm == nil || *req.MaxSizeCm != 60 {
		t.Fatalf("size bounds not bound: %+v", req)
	}
	if req.MinAgeMonths == nil || *req.MinAgeMonths != 6 || req.MaxAgeMonths == nil || *req.MaxAgeMonths != 24 {
		t.Fatalf("age bounds not bound: %+v", req)
	}
	if req.HasCertificates == nil || !*req.HasCertificates {
		t.Fatal("has_certificates not bound")
	}
	if req.NegotiationEnabled == nil || !*req.NegotiationEnabled {
		t.Fatal("negotiation_enabled not bound")
	}
}

func TestSearchAuctionsRequest_BindsAuctionFilters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET",
		"/?q=lelang&has_buy_now=true&ending_within_hours=72&variety=Showa", nil)

	var req SearchAuctionsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		t.Fatalf("bind: %v", err)
	}
	if req.HasBuyNow == nil || !*req.HasBuyNow {
		t.Fatal("has_buy_now not bound")
	}
	if req.EndingWithinHours == nil || *req.EndingWithinHours != 72 {
		t.Fatalf("ending_within_hours = %v", req.EndingWithinHours)
	}
	if len(req.Varieties) != 1 || req.Varieties[0] != "Showa" {
		t.Fatalf("varieties = %v", req.Varieties)
	}
}

func TestSearchAuctionsRequest_RejectsInvalidEndingWindow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/?q=lelang&ending_within_hours=48", nil)

	var req SearchAuctionsRequest
	if err := c.ShouldBindQuery(&req); err == nil {
		t.Fatal("48 hours is not an owner-approved window (24/72/168)")
	}
}
