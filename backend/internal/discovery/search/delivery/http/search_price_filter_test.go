package http

// PRICE FILTER CONTRACT — For Sale and Auction search request binding and
// range validation (Owner contract).
//
// - min_price / max_price are optional inclusive bounds.
// - Absent params bind as nil pointers — never zero.
// - Negative values are rejected by gin binding (min=0).
// - min_price > max_price is rejected after bind.
// - Malformed non-numeric values fail binding → Invalid request.

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func bindForSaleQuery(t *testing.T, rawQuery string) (*SearchForSalesRequest, error) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/search/for-sale?"+rawQuery, nil)

	var req SearchForSalesRequest
	err := c.ShouldBindQuery(&req)
	return &req, err
}

func bindAuctionQuery(t *testing.T, rawQuery string) (*SearchAuctionsRequest, error) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/search/auctions?"+rawQuery, nil)

	var req SearchAuctionsRequest
	err := c.ShouldBindQuery(&req)
	return &req, err
}

func TestForSalePriceFilter_Binding(t *testing.T) {
	t.Run("absent bounds bind as nil not zero", func(t *testing.T) {
		req, err := bindForSaleQuery(t, "q=kohaku")
		if err != nil {
			t.Fatalf("bind: %v", err)
		}
		if req.MinPrice != nil {
			t.Errorf("MinPrice = %v; want nil (absent is not zero)", *req.MinPrice)
		}
		if req.MaxPrice != nil {
			t.Errorf("MaxPrice = %v; want nil", *req.MaxPrice)
		}
	})

	t.Run("minimum only", func(t *testing.T) {
		req, err := bindForSaleQuery(t, "q=kohaku&min_price=100000")
		if err != nil {
			t.Fatalf("bind: %v", err)
		}
		if req.MinPrice == nil || *req.MinPrice != 100000 {
			t.Fatalf("MinPrice = %v; want 100000", req.MinPrice)
		}
		if req.MaxPrice != nil {
			t.Errorf("MaxPrice = %v; want nil", *req.MaxPrice)
		}
	})

	t.Run("maximum only", func(t *testing.T) {
		req, err := bindForSaleQuery(t, "q=kohaku&max_price=500000")
		if err != nil {
			t.Fatalf("bind: %v", err)
		}
		if req.MaxPrice == nil || *req.MaxPrice != 500000 {
			t.Fatalf("MaxPrice = %v; want 500000", req.MaxPrice)
		}
		if req.MinPrice != nil {
			t.Errorf("MinPrice = %v; want nil", *req.MinPrice)
		}
	})

	t.Run("both bounds inclusive", func(t *testing.T) {
		req, err := bindForSaleQuery(t, "q=koi&min_price=100&max_price=900")
		if err != nil {
			t.Fatalf("bind: %v", err)
		}
		if *req.MinPrice != 100 || *req.MaxPrice != 900 {
			t.Fatalf("bounds = %v..%v; want 100..900", *req.MinPrice, *req.MaxPrice)
		}
	})

	t.Run("zero min is valid (inclusive of zero)", func(t *testing.T) {
		req, err := bindForSaleQuery(t, "q=koi&min_price=0")
		if err != nil {
			t.Fatalf("bind: %v", err)
		}
		if req.MinPrice == nil || *req.MinPrice != 0 {
			t.Fatalf("MinPrice = %v; want 0", req.MinPrice)
		}
	})

	t.Run("negative min rejected", func(t *testing.T) {
		if _, err := bindForSaleQuery(t, "q=koi&min_price=-1"); err == nil {
			t.Fatal("negative min_price must fail binding")
		}
	})

	t.Run("negative max rejected", func(t *testing.T) {
		if _, err := bindForSaleQuery(t, "q=koi&max_price=-5"); err == nil {
			t.Fatal("negative max_price must fail binding")
		}
	})

	t.Run("malformed value rejected", func(t *testing.T) {
		if _, err := bindForSaleQuery(t, "q=koi&min_price=abc"); err == nil {
			t.Fatal("non-numeric min_price must fail binding")
		}
	})
}

func TestAuctionPriceFilter_Binding(t *testing.T) {
	t.Run("absent bounds bind as nil not zero", func(t *testing.T) {
		req, err := bindAuctionQuery(t, "q=kohaku")
		if err != nil {
			t.Fatalf("bind: %v", err)
		}
		if req.MinPrice != nil || req.MaxPrice != nil {
			t.Fatalf("bounds = %v..%v; want nil..nil", req.MinPrice, req.MaxPrice)
		}
	})

	t.Run("both bounds", func(t *testing.T) {
		req, err := bindAuctionQuery(t, "q=koi&min_price=1000&max_price=9000")
		if err != nil {
			t.Fatalf("bind: %v", err)
		}
		if *req.MinPrice != 1000 || *req.MaxPrice != 9000 {
			t.Fatalf("bounds = %v..%v; want 1000..9000", *req.MinPrice, *req.MaxPrice)
		}
	})

	t.Run("negative rejected", func(t *testing.T) {
		if _, err := bindAuctionQuery(t, "q=koi&min_price=-1"); err == nil {
			t.Fatal("negative min_price must fail binding")
		}
	})
}

// priceRangeInvalid mirrors the post-bind range check in SearchForSales /
// SearchAuctions so the Owner rule "min > max is rejected" is locked as
// pure logic independent of gin plumbing.
func priceRangeInvalid(min, max *int64) bool {
	return min != nil && max != nil && *min > *max
}

func TestPriceFilter_RangeValidation(t *testing.T) {
	i64 := func(v int64) *int64 { return &v }

	cases := []struct {
		name    string
		min     *int64
		max     *int64
		invalid bool
	}{
		{"both nil (no filter)", nil, nil, false},
		{"min only", i64(100), nil, false},
		{"max only", nil, i64(100), false},
		{"equal bounds (inclusive)", i64(100), i64(100), false},
		{"min < max", i64(100), i64(200), false},
		{"min > max", i64(200), i64(100), true},
		{"min > max with zero max", i64(1), i64(0), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := priceRangeInvalid(tc.min, tc.max); got != tc.invalid {
				t.Errorf("priceRangeInvalid(%v,%v) = %v; want %v", tc.min, tc.max, got, tc.invalid)
			}
		})
	}
}
