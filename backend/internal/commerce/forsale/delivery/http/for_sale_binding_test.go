package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func bindCreateForSaleRequest(body string) (captured *CreateForSaleRequest, statusCode int, responseBody string) {
	router := gin.New()
	router.POST("/for_sales", func(c *gin.Context) {
		var req CreateForSaleRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		captured = &req
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/for_sales", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	return captured, w.Code, w.Body.String()
}

func TestCreateForSaleRequest_MissingShippingSetupIDs_Binds(t *testing.T) {
	body := `{
		"title": "Kohaku ForSale",
		"description": "A test for_sale",
		"price": 10000,
		"inventory_model": "unique"
	}`

	captured, code, _ := bindCreateForSaleRequest(body)

	require.NotNil(t, captured, "absent shipping_setup_ids must bind (optional shipping)")
	assert.Equal(t, http.StatusOK, code)
	assert.Empty(t, captured.ShippingSetupIDs)
}

func TestCreateForSaleRequest_MissingInventoryModel_Returns400(t *testing.T) {
	body := `{
		"title": "Kohaku ForSale",
		"description": "A test for_sale",
		"price": 10000
	}`

	captured, code, _ := bindCreateForSaleRequest(body)

	assert.Nil(t, captured, "inventory_model is required and must never default")
	assert.Equal(t, http.StatusBadRequest, code)
}

func TestCreateForSaleRequest_UnknownInventoryModel_Returns400(t *testing.T) {
	body := `{
		"title": "Kohaku ForSale",
		"description": "A test for_sale",
		"price": 10000,
		"inventory_model": "mass"
	}`

	captured, code, _ := bindCreateForSaleRequest(body)

	assert.Nil(t, captured, "unknown inventory_model must be rejected")
	assert.Equal(t, http.StatusBadRequest, code)
}

func TestCreateForSaleRequest_BindsCanonicalInventoryModels(t *testing.T) {
	for _, model := range []string{"unique", "inventory"} {
		t.Run(model, func(t *testing.T) {
			body := `{
				"title": "Kohaku ForSale",
				"description": "A test for_sale",
				"price": 10000,
				"inventory_model": "` + model + `"
			}`

			captured, code, _ := bindCreateForSaleRequest(body)

			require.NotNil(t, captured)
			assert.Equal(t, http.StatusOK, code)
			assert.Equal(t, model, captured.InventoryModel)
		})
	}
}

func TestResolveCreateInventoryModel_CanonicalPairs(t *testing.T) {
	q := func(v int) *int { return &v }

	t.Run("unique defaults quantity to 1", func(t *testing.T) {
		model, quantity, err := resolveCreateInventoryModel("unique", nil)
		require.NoError(t, err)
		assert.Equal(t, "unique", string(model))
		assert.Equal(t, 1, quantity)
	})

	t.Run("unique with quantity 1", func(t *testing.T) {
		model, quantity, err := resolveCreateInventoryModel("unique", q(1))
		require.NoError(t, err)
		assert.Equal(t, "unique", string(model))
		assert.Equal(t, 1, quantity)
	})

	t.Run("inventory with quantity 5", func(t *testing.T) {
		model, quantity, err := resolveCreateInventoryModel("inventory", q(5))
		require.NoError(t, err)
		assert.Equal(t, "inventory", string(model))
		assert.Equal(t, 5, quantity)
	})

	t.Run("unique with quantity greater than 1 is rejected", func(t *testing.T) {
		_, _, err := resolveCreateInventoryModel("unique", q(2))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unique inventory model requires quantity 1")
	})

	t.Run("inventory requires explicit quantity", func(t *testing.T) {
		_, _, err := resolveCreateInventoryModel("inventory", nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "inventory model requires explicit quantity")
	})

	t.Run("missing model is rejected", func(t *testing.T) {
		_, _, err := resolveCreateInventoryModel("", q(1))
		require.Error(t, err)
	})

	t.Run("unknown model is rejected", func(t *testing.T) {
		_, _, err := resolveCreateInventoryModel("mass", q(1))
		require.Error(t, err)
	})
}

func TestCreateForSaleRequest_EmptyShippingSetupIDs_Binds(t *testing.T) {
	body := `{
		"title": "Kohaku ForSale",
		"description": "A test for_sale",
		"price": 10000,
		"inventory_model": "unique",
		"shipping_setup_ids": []
	}`

	captured, code, _ := bindCreateForSaleRequest(body)

	require.NotNil(t, captured, "empty shipping_setup_ids must bind (optional shipping)")
	assert.Equal(t, http.StatusOK, code)
	assert.Empty(t, captured.ShippingSetupIDs)
}

func TestCreateForSaleRequest_IgnoresTypedMediaPayload(t *testing.T) {
	body := `{
		"title": "Kohaku ForSale",
		"description": "A test for_sale",
		"price": 10000,
		"inventory_model": "unique",
		"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"],
		"media": [
			{"type":"image","url":"https://cdn.example.com/a.jpg"},
			{"type":"video","url":"https://cdn.example.com/b.mp4","duration":12}
		]
	}`

	captured, code, _ := bindCreateForSaleRequest(body)

	require.NotNil(t, captured)
	assert.Equal(t, http.StatusOK, code)
	assert.Empty(t, captured.MediaURLs)
}

// Canonical product-content bounds shared with Auction: title 1..200,
// description OPTIONAL max 5000. Required koi fields (variety/size/gender/
// media) are enforced post-bind by ValidateCreateProductContent on the
// inline-mint path, so binding stays permissive for product_id reuse.
func TestCreateForSaleRequest_TitleMax200(t *testing.T) {
	longTitle := strings.Repeat("a", 201)
	body := `{
		"title": "` + longTitle + `",
		"description": "ok",
		"price": 10000,
		"inventory_model": "unique",
		"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"]
	}`

	captured, code, _ := bindCreateForSaleRequest(body)

	assert.Nil(t, captured)
	assert.Equal(t, http.StatusBadRequest, code)
}

func TestCreateForSaleRequest_DescriptionOptional(t *testing.T) {
	body := `{
		"title": "Kohaku ForSale",
		"description": "",
		"price": 10000,
		"inventory_model": "unique",
		"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"]
	}`

	captured, code, _ := bindCreateForSaleRequest(body)

	require.NotNil(t, captured, "empty description must pass binding (optional, max 5000)")
	assert.Equal(t, http.StatusOK, code)
}

func TestCreateForSaleRequest_DescriptionMax5000(t *testing.T) {
	longDesc := strings.Repeat("a", 5001)
	body := `{
		"title": "Kohaku ForSale",
		"description": "` + longDesc + `",
		"price": 10000,
		"inventory_model": "unique",
		"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"]
	}`

	captured, code, _ := bindCreateForSaleRequest(body)

	assert.Nil(t, captured)
	assert.Equal(t, http.StatusBadRequest, code)
}

// Canonical price floor (owner decision): Rp 10.000 minor units, enforced at
// binding, entity constructor, and mobile validator — no layer may accept
// below-floor prices that another rejects.
func TestCreateForSaleRequest_PriceBelow10000_Returns400(t *testing.T) {
	for _, price := range []int{1, 9999} {
		body := `{
			"title": "Kohaku ForSale",
			"description": "A test for_sale",
			"price": ` + strconv.Itoa(price) + `,
			"inventory_model": "unique",
			"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"]
		}`

		captured, code, _ := bindCreateForSaleRequest(body)

		assert.Nil(t, captured, "price=%d must fail binding (floor 10000)", price)
		assert.Equal(t, http.StatusBadRequest, code, "price=%d", price)
	}
}

func TestCreateForSaleRequest_PriceAt10000_Binds(t *testing.T) {
	body := `{
		"title": "Kohaku ForSale",
		"description": "A test for_sale",
		"price": 10000,
		"inventory_model": "unique",
		"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"]
	}`

	captured, code, _ := bindCreateForSaleRequest(body)

	require.NotNil(t, captured, "price exactly at the floor must bind")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, int64(10000), captured.Price)
}

func TestCreateForSaleRequest_BindsLegacyMediaURLs(t *testing.T) {
	body := `{
		"title": "Kohaku ForSale",
		"description": "A test for_sale",
		"price": 10000,
		"inventory_model": "unique",
		"shipping_setup_ids": ["11111111-1111-1111-1111-111111111111"],
		"media_urls": [
			"https://cdn.example.com/a.jpg"
		]
	}`

	captured, code, _ := bindCreateForSaleRequest(body)

	require.NotNil(t, captured)
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, []string{"https://cdn.example.com/a.jpg"}, captured.MediaURLs)
}
