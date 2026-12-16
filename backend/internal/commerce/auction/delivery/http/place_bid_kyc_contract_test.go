package http

// PlaceBid must map the canonical KYC sentinel to the stable KYC_REQUIRED
// contract and must not fall through to the generic 500.
//
// WS-AUCTION final decision 9: this is a RUNTIME contract test. It invokes
// the actual error mapping used by the PlaceBid handler and asserts the wire
// result. It deliberately depends on no source layout (no file reads, no
// declaration-order assertions): helper functions may live anywhere.

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/stretchr/testify/require"
)

func invokePlaceBidMapping(t *testing.T, err error) (int, response.Response) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	writePlaceBidError(c, err)
	var resp response.Response
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return w.Code, resp
}

// The KYC denial is a stable client contract: HTTP 403 + KYC_REQUIRED +
// canonical message, never the generic 500 used for unexpected failures.
func TestPlaceBid_MapsKYCRequiredContract(t *testing.T) {
	code, resp := invokePlaceBidMapping(t, verificationEntity.ErrKYCRequired)

	require.Equal(t, http.StatusForbidden, code, "KYC denial must be 403, not 500")
	require.NotNil(t, resp.Error)
	require.Equal(t, "KYC_REQUIRED", resp.Error.Code)
	require.Equal(t, "Identity verification (KYC) is required before placing a bid.", resp.Error.Message)
}

// The generic fallback must remain distinct from the KYC contract: an
// unexpected error is 500 INTERNAL_SERVER_ERROR, so the two can never be
// confused by consumers branching on status or code.
func TestPlaceBid_MapsUnknownErrorToGeneric500(t *testing.T) {
	code, resp := invokePlaceBidMapping(t, errors.New("unexpected settlement dependency failure"))

	require.Equal(t, http.StatusInternalServerError, code)
	require.NotNil(t, resp.Error)
	require.Equal(t, "INTERNAL_SERVER_ERROR", resp.Error.Code)
	require.NotEqual(t, "KYC_REQUIRED", resp.Error.Code)
}
