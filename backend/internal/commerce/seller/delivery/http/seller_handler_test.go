package http

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

// setupTestSellerContext creates a test gin context with user_id set.
func setupTestSellerContext() (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	userID := uuid.New()
	c.Set("user_id", userID)
	return c, w
}

// ============================================================================
// TEST: GetPerformance - Handler Logic Tests
// ============================================================================

func TestGetPerformance_Unauthorized_NoUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/seller/performance", nil)

	handler := &SellerHandler{log: nil, db: nil}
	handler.GetPerformance(c)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestGetPerformance_Unauthorized_InvalidUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/seller/performance", nil)
	c.Set("user_id", "not-a-uuid")

	handler := &SellerHandler{log: nil, db: nil}
	handler.GetPerformance(c)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// ============================================================================
// TEST: GetEarnings - Handler Logic Tests
// ============================================================================

func TestGetEarnings_Unauthorized_NoUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/seller/earnings", nil)

	handler := &SellerHandler{log: nil, db: nil}
	handler.GetEarnings(c)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestGetEarnings_Unauthorized_InvalidUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/seller/earnings", nil)
	c.Set("user_id", "not-a-uuid")

	handler := &SellerHandler{log: nil, db: nil}
	handler.GetEarnings(c)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// ============================================================================
// TEST: Security - Verify Context User Enforcement
// ============================================================================

func TestSellerEndpoints_RequireAuthenticatedUser(t *testing.T) {
	tests := []struct {
		name           string
		path           string
		handlerFunc    func(*SellerHandler, *gin.Context)
		expectedStatus int
	}{
		{
			name:           "GetPerformance without userID",
			path:           "/api/v1/seller/performance",
			handlerFunc:    func(h *SellerHandler, c *gin.Context) { h.GetPerformance(c) },
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "GetEarnings without userID",
			path:           "/api/v1/seller/earnings",
			handlerFunc:    func(h *SellerHandler, c *gin.Context) { h.GetEarnings(c) },
			expectedStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request, _ = http.NewRequest("GET", tt.path, nil)

			handler := &SellerHandler{log: nil, db: nil}
			tt.handlerFunc(handler, c)

			assert.Equal(t, tt.expectedStatus, w.Code)
		})
	}
}

// ============================================================================
// TEST: Response Structure Validation
// ============================================================================

func TestSellerPerformanceResponse_Structure(t *testing.T) {
	resp := SellerPerformanceResponse{
		Tier:             "pro",
		FulfillmentRate:  0.9667,
		CompletedOrders:  320,
		CancelledTimeout: 4,
		AverageRating:    4.8,
		ReviewCount:      210,
		OneStarCount:     1,
		TwoStarCount:     2,
		ThreeStarCount:   10,
		FourStarCount:    45,
		FiveStarCount:    152,
	}

	assert.IsType(t, "", resp.Tier)
	assert.IsType(t, float64(0), resp.FulfillmentRate)
	assert.IsType(t, int64(0), resp.CompletedOrders)
	assert.IsType(t, int64(0), resp.CancelledTimeout)
	assert.IsType(t, float64(0), resp.AverageRating)
	assert.IsType(t, int64(0), resp.ReviewCount)
	assert.IsType(t, int64(0), resp.OneStarCount)
	assert.IsType(t, int64(0), resp.TwoStarCount)
	assert.IsType(t, int64(0), resp.ThreeStarCount)
	assert.IsType(t, int64(0), resp.FourStarCount)
	assert.IsType(t, int64(0), resp.FiveStarCount)
}

func TestSellerPerformanceResponse_NoObsoleteFields(t *testing.T) {
	typ := reflect.TypeOf(SellerPerformanceResponse{})

	obsolete := []string{"Rating", "CancelRate", "ResponseTime"}
	for _, name := range obsolete {
		_, ok := typ.FieldByName(name)
		assert.False(t, ok, "obsolete field %s must be removed from SellerPerformanceResponse", name)
	}

	required := map[string]string{
		"Tier":             "tier",
		"FulfillmentRate":  "fulfillment_rate",
		"CompletedOrders":  "completed_orders",
		"CancelledTimeout": "cancelled_timeout",
		"AverageRating":    "average_rating",
		"ReviewCount":      "review_count",
		"FiveStarCount":    "five_star_count",
	}
	for fieldName, jsonTag := range required {
		field, ok := typ.FieldByName(fieldName)
		assert.True(t, ok, "field %s must exist on SellerPerformanceResponse", fieldName)
		assert.Equal(t, jsonTag, field.Tag.Get("json"),
			"field %s must have json tag %q", fieldName, jsonTag)
	}
}

func TestSellerEarningsResponse_CanonicalStructure(t *testing.T) {
	resp := SellerEarningsResponse{
		LifetimeEarnings:    20_000_000,
		AvailableBalance:    5_200_000,
		TotalWithdrawn:      5_000_000,
		WithdrawalFeeAmount: 5_000,
	}

	assert.IsType(t, int64(0), resp.LifetimeEarnings)
	assert.IsType(t, int64(0), resp.AvailableBalance)
	assert.IsType(t, int64(0), resp.TotalWithdrawn)
	assert.IsType(t, int64(0), resp.WithdrawalFeeAmount)
}

func TestSellerEarningsResponse_CanonicalJSONTags(t *testing.T) {
	typ := reflect.TypeOf(SellerEarningsResponse{})

	expected := map[string]string{
		"LifetimeEarnings":    "lifetime_earnings",
		"AvailableBalance":    "available_balance",
		"TotalWithdrawn":      "total_withdrawn",
		"WithdrawalFeeAmount": "withdrawal_fee_amount",
	}
	for fieldName, jsonTag := range expected {
		field, ok := typ.FieldByName(fieldName)
		assert.True(t, ok, "field %s must exist on SellerEarningsResponse", fieldName)
		assert.Equal(t, jsonTag, field.Tag.Get("json"),
			"field %s must have json tag %q", fieldName, jsonTag)
	}

	for _, obsolete := range []string{
		"TotalEarned",
		"PendingBalance",
		"GrossPayable",
		"WithdrawableBalance",
	} {
		_, ok := typ.FieldByName(obsolete)
		assert.False(t, ok, "obsolete earnings field %s must be removed", obsolete)
	}
}

// ============================================================================
// TEST: Earnings authority — ledger, not payable_maturity
// ============================================================================

func TestGetEarnings_UsesLedgerAuthority_NoPayoutRiskServiceField(t *testing.T) {
	typ := reflect.TypeOf(SellerHandler{})
	for i := 0; i < typ.NumField(); i++ {
		assert.NotEqual(t, "payoutRiskService", typ.Field(i).Name,
			"GetEarnings must use FinanceService.GetSellerEarningsSnapshot; "+
				"payoutRiskService / payable_maturity path must be absent")
	}
}
