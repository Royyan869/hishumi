package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// Test helpers
// ============================================================================

func init() {
	gin.SetMode(gin.TestMode)
}

func setupTestRouter(handler *AddressHandler) *gin.Engine {
	r := gin.New()
	g := r.Group("/addresses")
	{
		g.POST("", handler.CreateAddress)
		g.GET("", handler.ListAddresses)
		g.GET("/primary", handler.GetPrimary)
		g.GET("/count", handler.GetCount)
		g.GET("/:id", handler.GetAddress)
		g.PUT("/:id", handler.UpdateAddress)
		g.DELETE("/:id", handler.DeleteAddress)
		g.POST("/:id/primary", handler.SetPrimary)
	}
	return r
}

func setUserID(c *gin.Context, userID uuid.UUID) {
	c.Set("user_id", userID)
	c.Set("user_id", userID)
}

// ============================================================================
// Test: Unauthenticated returns 401
// ============================================================================

func TestCreateAddress_Unauthenticated(t *testing.T) {
	handler := &AddressHandler{}
	r := setupTestRouter(handler)

	body := `{"province_id":"32","city_id":"3204","street_address":"Jl Test"}`
	req := httptest.NewRequest(http.MethodPost, "/addresses", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestListAddresses_Unauthenticated(t *testing.T) {
	handler := &AddressHandler{}
	r := setupTestRouter(handler)

	req := httptest.NewRequest(http.MethodGet, "/addresses", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestGetAddress_Unauthenticated(t *testing.T) {
	handler := &AddressHandler{}
	r := setupTestRouter(handler)

	req := httptest.NewRequest(http.MethodGet, "/addresses/"+uuid.New().String(), nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestDeleteAddress_Unauthenticated(t *testing.T) {
	handler := &AddressHandler{}
	r := setupTestRouter(handler)

	req := httptest.NewRequest(http.MethodDelete, "/addresses/"+uuid.New().String(), nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestSetPrimary_Unauthenticated(t *testing.T) {
	handler := &AddressHandler{}
	r := setupTestRouter(handler)

	req := httptest.NewRequest(http.MethodPost, "/addresses/"+uuid.New().String()+"/primary", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

// ============================================================================
// Test: Response shape computed fields
// ============================================================================

func TestToAddressResponse_ComputedFields(t *testing.T) {
	lat := 6.9175
	lon := 107.6191
	addr := &addressEntity.Address{
		ID:                     uuid.New(),
		UserID:                 uuid.New(),
		Nickname:               "Rumah",
		ProvinceID:             "32",
		ProvinceName:           "Jawa Barat",
		CityID:                 "3204",
		CityName:               "Bandung",
		DistrictID:             "320401",
		DistrictName:           "Coblong",
		VillageID:              "3204011001",
		VillageName:            "Dago",
		StreetAddress:          "Jl. Juanda No. 100",
		PostalCode:             "40135",
		Notes:                  "Ketuk 2x",
		Latitude:               &lat,
		Longitude:              &lon,
		IsPrimary:              true,
		IsAvailableForCheckout: true,
		CreatedAt:              time.Now(),
		UpdatedAt:              time.Now(),
	}

	resp := toAddressResponse(addr)

	// nickname is the canonical recognition label
	assert.Equal(t, "Rumah", resp.Nickname)

	// has_coordinates
	assert.True(t, resp.HasCoordinates)

	// notes
	assert.Equal(t, "Ketuk 2x", resp.Notes)

	// Without coordinates
	addr.Latitude = nil
	addr.Longitude = nil
	resp3 := toAddressResponse(addr)
	assert.False(t, resp3.HasCoordinates)
}

// ============================================================================
// Test: Body user_id cannot spoof owner
// ============================================================================

func TestCreateAddress_BodyUserIDIgnored(t *testing.T) {
	// Even if request body sends user_id, handler uses auth context userID.
	// createAddressRequest has no user_id field, so body spoofing is
	// structurally impossible. Legacy contact keys are likewise dropped:
	// addresses carry no recipient/phone since the contact purge.
	//
	// NEGATIVE PROOF (geography authority): region labels, the postal code and
	// is_primary have no field to bind to. A client can never submit them, so
	// they can never become stored geography or steal primary-ness.
	var req createAddressRequest
	body := `{"province_id":"32","city_id":"3204","district_id":"320401","village_id":"3204011001","street_address":"Jl Test","user_id":"00000000-0000-0000-0000-000000000001","recipient_name":"Ali","phone":"08123456789","province_name":"FAKE","city_name":"FAKE","district_name":"FAKE","village_name":"FAKE","postal_code":"00000","is_primary":true}`

	err := json.Unmarshal([]byte(body), &req)
	require.NoError(t, err)

	assert.Equal(t, "32", req.ProvinceID)
	// user_id from body is silently dropped — no field to bind to

	// Legacy contact keys and client geography labels must not round-trip.
	roundTripped, err := json.Marshal(req)
	require.NoError(t, err)
	assert.NotContains(t, string(roundTripped), "recipient_name")
	assert.NotContains(t, string(roundTripped), `"phone"`)
	assert.NotContains(t, string(roundTripped), "province_name")
	assert.NotContains(t, string(roundTripped), "city_name")
	assert.NotContains(t, string(roundTripped), "district_name")
	assert.NotContains(t, string(roundTripped), "village_name")
	assert.NotContains(t, string(roundTripped), "postal_code")
	assert.NotContains(t, string(roundTripped), "is_primary")
}

// ============================================================================
// Test: Get/Update/Delete ownership guard
// ============================================================================

func TestGetAddress_InvalidID(t *testing.T) {
	handler := &AddressHandler{}

	r := gin.New()
	r.GET("/addresses/:id", func(c *gin.Context) {
		setUserID(c, uuid.New())
		c.Next()
	}, handler.GetAddress)

	req := httptest.NewRequest(http.MethodGet, "/addresses/not-a-uuid", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateAddress_InvalidID(t *testing.T) {
	handler := &AddressHandler{}

	r := gin.New()
	r.PUT("/addresses/:id", func(c *gin.Context) {
		setUserID(c, uuid.New())
		c.Next()
	}, handler.UpdateAddress)

	body := `{"nickname":"test"}`
	req := httptest.NewRequest(http.MethodPut, "/addresses/not-a-uuid", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestDeleteAddress_InvalidID(t *testing.T) {
	handler := &AddressHandler{}

	r := gin.New()
	r.DELETE("/addresses/:id", func(c *gin.Context) {
		setUserID(c, uuid.New())
		c.Next()
	}, handler.DeleteAddress)

	req := httptest.NewRequest(http.MethodDelete, "/addresses/not-a-uuid", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestSetPrimary_InvalidID(t *testing.T) {
	handler := &AddressHandler{}

	r := gin.New()
	r.POST("/addresses/:id/primary", func(c *gin.Context) {
		setUserID(c, uuid.New())
		c.Next()
	}, handler.SetPrimary)

	req := httptest.NewRequest(http.MethodPost, "/addresses/not-a-uuid/primary", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ============================================================================
// Test: Count response shape
// ============================================================================

func TestAddressCountResponse_JSONShape(t *testing.T) {
	resp := addressCountResponse{Total: 5}

	data, err := json.Marshal(resp)
	require.NoError(t, err)

	var raw map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &raw))

	assert.Equal(t, float64(5), raw["total"])
	assert.NotContains(t, raw, "shipping_count")
	assert.NotContains(t, raw, "sender_count")
}

// ============================================================================
// Test: Create validation
// ============================================================================

func TestCreateAddress_MissingRequiredFields(t *testing.T) {
	handler := &AddressHandler{}

	r := gin.New()
	r.POST("/addresses", func(c *gin.Context) {
		setUserID(c, uuid.New())
		c.Next()
	}, handler.CreateAddress)

	// Missing province_id (location is required; contacts are not part of
	// addresses since the contact purge).
	body := `{"city_id":"3204","street_address":"Jl Test"}`
	req := httptest.NewRequest(http.MethodPost, "/addresses", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ============================================================================
// Mock role checker
// ============================================================================

type mockRoleChecker struct {
	hasCapability bool
	err           error
}

func (m *mockRoleChecker) HasActiveSellerCapability(_ context.Context, _ uuid.UUID) (bool, error) {
	return m.hasCapability, m.err
}

func (m *mockRoleChecker) IsAdmin(_ context.Context, _ uuid.UUID) (bool, error) {
	return false, nil
}

func (m *mockRoleChecker) IsSeller(_ context.Context, _ uuid.UUID) (bool, error) {
	return m.hasCapability, m.err
}
