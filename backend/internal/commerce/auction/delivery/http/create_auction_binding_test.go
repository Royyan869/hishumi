// OPTIONAL-SHIPPING: CreateAuctionRequest's JSON binding contract.
//
// Shipping is OPTIONAL (owner canonical): `shipping_setup_ids` may be absent
// or empty — an empty selection publishes anyway and delivery is covered via
// a manual shipping quote. A non-empty selection is still validated
// server-side for ownership + active coverage.
//
// Full handler construction (AuctionService + *db.DB) is unnecessary here:
// c.ShouldBindJSON runs before either dependency is touched in CreateAuction,
// so testing the request struct's binding tags directly is the correct,
// lighter-weight boundary.
package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// bindCreateAuctionRequest exercises exactly the binding step CreateAuction
// runs before touching h.auctionService/h.db, capturing the parsed struct
// on success so field-level assertions can be made without constructing the
// full handler.
func bindCreateAuctionRequest(body string) (captured *CreateAuctionRequest, statusCode int, responseBody string) {
	router := gin.New()
	router.POST("/auctions", func(c *gin.Context) {
		var req CreateAuctionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		captured = &req
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auctions", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	return captured, w.Code, w.Body.String()
}

func TestCreateAuctionRequest_MissingShippingSetupIDs_Binds(t *testing.T) {
	body := `{
		"title": "Showa Auction",
		"description": "A test auction",
		"start_price": 10000,
		"bid_increment": 1000,
		"start_mode": "now",
		"end_at": "2030-01-02T00:00:00Z"
	}`

	captured, code, _ := bindCreateAuctionRequest(body)

	require.NotNil(t, captured, "absent shipping_setup_ids must bind (optional shipping)")
	assert.Equal(t, http.StatusOK, code)
	assert.Empty(t, captured.ShippingSetupIDs)
}

func TestCreateAuctionRequest_EmptyShippingSetupIDs_Binds(t *testing.T) {
	body := `{
		"title": "Showa Auction",
		"description": "A test auction",
		"shipping_setup_ids": [],
		"start_price": 10000,
		"bid_increment": 1000,
		"start_mode": "now",
		"end_at": "2030-01-02T00:00:00Z"
	}`

	captured, code, _ := bindCreateAuctionRequest(body)

	require.NotNil(t, captured, "empty shipping_setup_ids must bind (optional shipping)")
	assert.Equal(t, http.StatusOK, code)
	assert.Empty(t, captured.ShippingSetupIDs)
}

func TestCreateAuctionRequest_ValidPayload_BindsShippingMediaAndVariety(t *testing.T) {
	body := `{
		"title": "Showa Auction",
		"description": "A test auction",
		"media_urls": ["https://cdn.example.com/a.jpg"],
		"variety_custom": "showa",
		"size_cm": 28,
		"age_months": 18,
		"gender": "female",
		"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"],
		"start_price": 10000,
		"bid_increment": 1000,
		"start_mode": "now",
		"end_at": "2030-01-02T00:00:00Z"
	}`

	captured, code, _ := bindCreateAuctionRequest(body)

	require.NotNil(t, captured, "valid payload must pass the binding boundary")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, []string{"11111111-1111-1111-1111-111111111111"}, captured.ShippingSetupIDs)
	assert.Equal(t, []string{"https://cdn.example.com/a.jpg"}, captured.MediaURLs)
	require.NotNil(t, captured.VarietyCustom)
	assert.Equal(t, "showa", *captured.VarietyCustom)
	assert.Nil(t, captured.VarietyID, "custom source must not carry variety_id")
	require.NotNil(t, captured.SizeCM)
	assert.Equal(t, 28, *captured.SizeCM)
	require.NotNil(t, captured.AgeMonths)
	assert.Equal(t, 18, *captured.AgeMonths)
	require.NotNil(t, captured.Gender)
	assert.Equal(t, "female", *captured.Gender)
}

// Canonical product-content bounds shared with For Sale: description is
// OPTIONAL (max 5000). Required koi fields (variety/size/gender/media) are
// enforced post-bind by ValidateCreateProductContent on the inline-mint path.
func TestCreateAuctionRequest_EmptyDescription_Binds(t *testing.T) {
	body := `{
		"title": "Showa Auction",
		"description": "",
		"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"],
		"start_price": 10000,
		"bid_increment": 1000,
		"start_mode": "now",
		"end_at": "2030-01-02T00:00:00Z"
	}`

	captured, code, _ := bindCreateAuctionRequest(body)

	require.NotNil(t, captured, "empty description must pass binding (optional, max 5000)")
	assert.Equal(t, http.StatusOK, code)
}

// end_at is the mandatory absolute timing authority on the wire; there is no
// duration field in the contract.
func TestCreateAuctionRequest_MissingEndAt_Returns400(t *testing.T) {
	body := `{
		"title": "Showa Auction",
		"description": "A test auction",
		"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"],
		"start_price": 10000,
		"bid_increment": 1000,
		"start_mode": "now"
	}`

	captured, code, _ := bindCreateAuctionRequest(body)

	assert.Nil(t, captured, "absent end_at must fail binding")
	assert.Equal(t, http.StatusBadRequest, code)
}

func TestCreateAuctionRequest_BindsEndAt(t *testing.T) {
	body := `{
		"title": "Showa Auction",
		"description": "A test auction",
		"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"],
		"start_price": 10000,
		"bid_increment": 1000,
		"start_mode": "now",
		"end_at": "2030-01-02T00:00:00Z"
	}`

	captured, code, _ := bindCreateAuctionRequest(body)

	require.NotNil(t, captured)
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, "2030-01-02T00:00:00Z", captured.EndAt)
}

// Negative contract: the removed duration authority must never be silently
// accepted on create/relist.
func TestCreateAuction_RejectsLegacyDurationHours(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewAuctionHandler(nil, nil, nil, nil, nil, nil)

	body := `{"start_mode":"now","duration_hours":24}`
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auctions", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	c.Set("user_id", uuid.New())

	handler.CreateAuction(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "end_at")
}

// Relist reuses the create timing contract; the removed duration authority must
// be rejected there too, before any DB work.
func TestRelistAuction_RejectsLegacyDurationHours(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewAuctionHandler(nil, nil, nil, nil, nil, nil)

	body := `{"start_mode":"now","duration_hours":24}`
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auctions/x/relist", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: uuid.New().String()}}
	c.Set("user_id", uuid.New())

	handler.RelistAuction(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "end_at")
}

// WIB and UTC spellings of the same instant must resolve identically and be
// normalized to UTC before reaching the domain.
func TestParseTimingInstant_WIBAndUTC_AreTheSameInstant(t *testing.T) {
	wib, err := parseTimingInstant("2026-01-01T00:00:00+07:00")
	require.NoError(t, err)
	utc, err := parseTimingInstant("2025-12-31T17:00:00Z")
	require.NoError(t, err)

	assert.True(t, wib.Equal(utc), "WIB 00:00 == UTC 17:00 previous day")
	assert.Equal(t, time.UTC, wib.Location())
	assert.Equal(t, time.UTC, utc.Location())
}

// Owner decision: a Rp0 start is allowed (binding min=0); mobile mirrors it.
func TestCreateAuctionRequest_ZeroStartPrice_Binds(t *testing.T) {
	body := `{
		"title": "Showa Auction",
		"description": "A test auction",
		"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"],
		"start_price": 0,
		"bid_increment": 1000,
		"start_mode": "now",
		"end_at": "2030-01-02T00:00:00Z"
	}`

	captured, code, _ := bindCreateAuctionRequest(body)

	require.NotNil(t, captured, "Rp0 start must bind (owner allows free starts)")
	require.NotNil(t, captured.StartPrice)
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, int64(0), *captured.StartPrice)
}

func TestCreateAuctionRequest_MissingStartPrice_Returns400(t *testing.T) {
	body := `{
		"title": "Showa Auction",
		"description": "A test auction",
		"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"],
		"bid_increment": 1000,
		"start_mode": "now",
		"end_at": "2030-01-02T00:00:00Z"
	}`

	captured, code, _ := bindCreateAuctionRequest(body)

	assert.Nil(t, captured, "absent start_price must fail (Rp0 must be explicit)")
	assert.Equal(t, http.StatusBadRequest, code)
}

func TestCreateAuctionRequest_MissingStartMode_Returns400(t *testing.T) {
	body := `{
		"title": "Showa Auction",
		"description": "A test auction",
		"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"],
		"start_price": 10000,
		"bid_increment": 1000,
		"end_at": "2030-01-02T00:00:00Z"
	}`

	captured, code, _ := bindCreateAuctionRequest(body)

	assert.Nil(t, captured)
	assert.Equal(t, http.StatusBadRequest, code)
}
