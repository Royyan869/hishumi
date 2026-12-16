package http

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	sellerShippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
)

// ============================================================================
// HTTP STATUS MAPPING FOR PACKAGE VALIDATION
//
// Client-input violations must be 400, not a generic 500. The application
// service wraps them in ErrShippingPackageInvalid; the handler owns the HTTP
// translation.
// ============================================================================

func TestWriteServiceError_InvalidPackage_ReturnsBadRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	h := &SellerShippingHandler{log: zap.NewNop()}

	err := fmt.Errorf(
		"%w: city override rate for '3171' must be greater than 0",
		sellerShippingApp.ErrShippingPackageInvalid,
	)

	h.writeServiceError(c, nil, err, "Failed to create shipping option")

	require.Equal(t, http.StatusBadRequest, w.Code,
		"client validation failures must not surface as 500")
}

func TestWriteServiceError_GenericFailure_RemainsInternalServerError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	h := &SellerShippingHandler{log: zap.NewNop()}

	h.writeServiceError(c, nil, fmt.Errorf("database exploded"), "Failed to create shipping option")

	require.Equal(t, http.StatusInternalServerError, w.Code,
		"unclassified failures must still be honest 500s")
}
