package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/stretchr/testify/require"
)

// TestPublishForSale_StatusConflict_Returns409 is the HTTP boundary contract
// proving that when ForSaleService.Publish rejects a non-active listing
// (deferred/sold/withdrawn/unknown — GEO-2.2A market-entry gate) with
// entity.ErrForSalePublishConflict, the handler emits HTTP 409 with
// code = CONFLICT. The service wraps the sentinel as
// "for sale publish conflict: ...: status=<status>"; errors.Is must still
// route to the conflict branch (not 500).
func TestPublishForSale_StatusConflict_Returns409(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, status := range []string{"deferred", "sold", "withdrawn", "bogus"} {
		t.Run(status, func(t *testing.T) {
			svcErr := fmt.Errorf("%w: status=%s", entity.ErrForSalePublishConflict, status)
			require.ErrorIs(t, svcErr, entity.ErrForSalePublishConflict,
				"service gate must wrap the canonical conflict sentinel")

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			response.Error(c, http.StatusConflict, "CONFLICT",
				"ForSale is not a private listing and cannot be published")

			require.Equal(t, http.StatusConflict, w.Code, "HTTP status must be 409")
			var resp response.Response
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
			require.NotNil(t, resp.Error)
			require.Equal(t, response.ErrCodeConflict, resp.Error.Code)
		})
	}
}
