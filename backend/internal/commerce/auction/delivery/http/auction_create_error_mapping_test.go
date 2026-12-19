package http

// WS-AUCTION Q4/REQUIRED-2 contract: service denials must surface as canonical
// HTTP codes, never 500. Pure-function tests over writeCreateAuctionError and
// writePlaceBidError — no DB, no service wiring.

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/stretchr/testify/require"
)

func invokeCreateError(t *testing.T, err error) (int, response.Response) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	writeCreateAuctionError(c, err)
	require.Equal(t, false, w.Body.Len() == 0)
	var resp response.Response
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return w.Code, resp
}

func invokePlaceBidError(t *testing.T, err error) (int, response.Response) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	writePlaceBidError(c, err)
	var resp response.Response
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return w.Code, resp
}

// E12: market-authority denial on create is 403, not 500.
func TestWriteCreateAuctionError_MarketAuthorityRequired_Is403(t *testing.T) {
	code, resp := invokeCreateError(t, auth.ErrMarketAuthorityRequired)
	require.Equal(t, http.StatusForbidden, code)
	require.NotNil(t, resp.Error)
	require.Equal(t, response.ErrCodeMarketAuthorityRequired, resp.Error.Code)
	require.Contains(t, resp.Error.Message, "Active seller subscription")
}

// Q4: commerce restriction on create is 403 COMMERCE_RESTRICTED, not 500.
func TestWriteCreateAuctionError_CommerceRestricted_Is403(t *testing.T) {
	code, resp := invokeCreateError(t, auth.ErrCommerceRestricted)
	require.Equal(t, http.StatusForbidden, code)
	require.NotNil(t, resp.Error)
	require.Equal(t, "COMMERCE_RESTRICTED", resp.Error.Code)
}

// Q4: ownership denial on create is 403 FORBIDDEN, not 500.
func TestWriteCreateAuctionError_SellerRequired_Is403(t *testing.T) {
	code, resp := invokeCreateError(t, auth.ErrSellerRequired)
	require.Equal(t, http.StatusForbidden, code)
	require.NotNil(t, resp.Error)
	require.Equal(t, response.ErrCodeForbidden, resp.Error.Code)
}

// GEO-1: missing seller origin on create is 400 SELLER_ORIGIN_NOT_CONFIGURED,
// the same wire contract as For Sale — never 500.
func TestWriteCreateAuctionError_SellerOriginNotConfigured_Is400(t *testing.T) {
	code, resp := invokeCreateError(t, auctionApp.ErrSellerOriginNotConfigured)
	require.Equal(t, http.StatusBadRequest, code)
	require.NotNil(t, resp.Error)
	require.Equal(t, "SELLER_ORIGIN_NOT_CONFIGURED", resp.Error.Code)
}

// Pre-existing mappings are preserved: no behavior drift outside Q4.
func TestWriteCreateAuctionError_PreservesExistingMappings(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		// NOTE: idempotency-conflict and media-staging denials are returned by
		// early branches in CreateAuction before this mapping runs, so they are
		// not duplicated here (Task 4 cleanup).
		{"buy-now floor", auctionApp.ErrBuyNowBelowFloor, http.StatusBadRequest, "BAD_REQUEST"},
		{"shipping selection", shippingApp.ErrInvalidSellableCreateShippingSelection, http.StatusBadRequest, "BAD_REQUEST"},
		{"shipping not configured", shippingApp.ErrShippingNotConfigured, http.StatusBadRequest, "SHIPPING_NOT_CONFIGURED"},
		{"unknown", errors.New("boom"), http.StatusInternalServerError, "INTERNAL_SERVER_ERROR"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, resp := invokeCreateError(t, tc.err)
			require.Equal(t, tc.wantStatus, code)
			require.NotNil(t, resp.Error)
			require.Equal(t, tc.wantCode, resp.Error.Code)
		})
	}
}

// Wrapped sentinels map identically (handlers must use errors.Is semantics).
func TestWriteCreateAuctionError_WrappedDenials_MapIdentically(t *testing.T) {
	code, resp := invokeCreateError(t, errors.Join(errors.New("tx failed: "), auth.ErrMarketAuthorityRequired))
	require.Equal(t, http.StatusForbidden, code)
	require.Equal(t, response.ErrCodeMarketAuthorityRequired, resp.Error.Code)
}

// GEO-2: missing seller origin on relist is 400 SELLER_ORIGIN_NOT_CONFIGURED,
// the same wire contract as create — never 500.
func TestWriteRelistAuctionError_SellerOriginNotConfigured_Is400(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	writeRelistAuctionError(c, auctionApp.ErrSellerOriginNotConfigured)
	require.Equal(t, http.StatusBadRequest, w.Code)
	var resp response.Response
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.NotNil(t, resp.Error)
	require.Equal(t, "SELLER_ORIGIN_NOT_CONFIGURED", resp.Error.Code)
}

// Relist uses the same canonical mapping: market authority and commerce
// restriction are distinct 403 codes when wrapped.
func TestWriteRelistAuctionError_MarketAndRestrictionAreDistinct403(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code string
	}{
		{"market authority", errors.Join(errors.New("tx"), auth.ErrMarketAuthorityRequired), response.ErrCodeMarketAuthorityRequired},
		{"commerce restriction", errors.Join(errors.New("tx"), auth.ErrCommerceRestricted), "COMMERCE_RESTRICTED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			writeRelistAuctionError(c, tc.err)
			require.Equal(t, http.StatusForbidden, w.Code)
			var resp response.Response
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
			require.NotNil(t, resp.Error)
			require.Equal(t, tc.code, resp.Error.Code)
		})
	}
}

// PlaceBid: market-authority denial stays 403 with the bid message.
func TestWritePlaceBidError_MarketAuthorityRequired_Is403(t *testing.T) {
	code, resp := invokePlaceBidError(t, auth.ErrMarketAuthorityRequired)
	require.Equal(t, http.StatusForbidden, code)
	require.NotNil(t, resp.Error)
	require.Equal(t, response.ErrCodeMarketAuthorityRequired, resp.Error.Code)
}

// PlaceBid: commerce restriction (bidder- or seller-side) is 403, not 500.
func TestWritePlaceBidError_CommerceRestricted_Is403(t *testing.T) {
	code, resp := invokePlaceBidError(t, auth.ErrCommerceRestricted)
	require.Equal(t, http.StatusForbidden, code)
	require.NotNil(t, resp.Error)
	require.Equal(t, "COMMERCE_RESTRICTED", resp.Error.Code)
}

// PlaceBid: KYC and fallback mappings are preserved.
func TestWritePlaceBidError_PreservesExistingMappings(t *testing.T) {
	code, resp := invokePlaceBidError(t, verificationEntity.ErrKYCRequired)
	require.Equal(t, http.StatusForbidden, code)
	require.Equal(t, "KYC_REQUIRED", resp.Error.Code)

	code, resp = invokePlaceBidError(t, errors.New("boom"))
	require.Equal(t, http.StatusInternalServerError, code)
	require.Equal(t, "INTERNAL_SERVER_ERROR", resp.Error.Code)
}
