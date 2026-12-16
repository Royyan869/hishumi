package http

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	ratingEntity "github.com/hishumi/backend/internal/commerce/order/rating/entity"
	"github.com/hishumi/backend/internal/platform/response"
)

// =============================================================================
// CONTRACT LOCK — R-02: rating list empty-result wire contract.
//
// Root cause proven by this test: response.Success with a NIL slice
// serializes as "data":null, while an EMPTY slice serializes as "data":[].
// The canonical mobile envelope parser treats success+data:null as an
// EMPTY_DATA violation — so the list handlers must normalize a nil result
// to an empty slice BEFORE calling response.Success.
// =============================================================================

func TestRatingListEmpty_SuccessNilSliceIsNull_EmptySliceIsArray(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// Nil slice (what the repository returns for zero rows) → data:null —
	// the exact wire shape the mobile parser rejects. Documents WHY the
	// handler guard exists.
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	var nilSlice []*ratingEntity.OrderRating
	response.Success(c, nilSlice)
	if !strings.Contains(rec.Body.String(), `"data":null`) {
		t.Fatalf("nil slice must serialize as data:null (root cause), got %s", rec.Body.String())
	}

	// Empty slice (what the handlers now produce) → data:[] — the canonical
	// empty-list contract.
	rec = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(rec)
	response.Success(c, []*ratingEntity.OrderRating{})
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	data, ok := payload["data"].([]any)
	if !ok {
		t.Fatalf("empty slice must serialize as a JSON array, got %v", payload["data"])
	}
	if len(data) != 0 {
		t.Fatalf("expected empty array, got %v", data)
	}
}

func TestRatingListHandlers_GuardNilSliceToEmptyArray(t *testing.T) {
	src := readRatingHandlerSource(t)

	for _, sig := range []string{
		"func (h *RatingHandler) ListRatingsReceived(c *gin.Context)",
		"func (h *RatingHandler) ListRatingsGiven(c *gin.Context)",
	} {
		body := methodBody(t, src, sig)
		if !strings.Contains(body, "if ratings == nil {") {
			t.Errorf("%s must normalize a nil result to an empty slice", sig)
		}
		if !strings.Contains(body, "ratings = []*ratingRepo.PublicRatingRow{}") {
			t.Errorf("%s must produce []*ratingRepo.PublicRatingRow{} for the empty case", sig)
		}
		if !strings.Contains(body, "response.Success(c, ratings)") {
			t.Errorf("%s must still respond with the bare ratings collection", sig)
		}
	}
}
