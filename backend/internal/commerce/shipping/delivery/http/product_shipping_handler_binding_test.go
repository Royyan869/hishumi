package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func bindProductShippingSetups(t *testing.T, body string) (*SetProductShippingSetupsRequest, error) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/products/00000000-0000-0000-0000-000000000001/shipping", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	var req SetProductShippingSetupsRequest
	err := c.ShouldBindJSON(&req)
	return &req, err
}

func TestSetProductShippingSetupsRequest_EmptyArrayBindsAsClear(t *testing.T) {
	req, err := bindProductShippingSetups(t, `{"shipping_setup_ids":[]}`)
	require.NoError(t, err)
	require.NotNil(t, req.ShippingSetupIDs)
	require.Empty(t, *req.ShippingSetupIDs)
}

func TestSetProductShippingSetupsRequest_MissingFieldRejected(t *testing.T) {
	_, err := bindProductShippingSetups(t, `{}`)
	require.Error(t, err, "missing field must not silently clear shipping")
}
