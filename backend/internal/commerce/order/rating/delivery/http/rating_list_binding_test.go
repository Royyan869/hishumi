package http

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/google/uuid"
)

// R-07 CONTRACT LOCK — list query validation:
//   - cursor must be a non-negative int64 (malformed/negative → 400)
//   - rating_value, when present, must be 1-5 (out of range → 400)
// Binding rejects these BEFORE any DB access, so the handler can be
// exercised with nil dependencies.

func ratingListBindingRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	handler := NewRatingHandler(nil, nil, nil, nil)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", uuid.New())
		c.Next()
	})
	router.GET("/users/:id/ratings", handler.ListRatingsReceived)
	router.GET("/users/me/ratings/given", handler.ListRatingsGiven)
	return router
}

func getBindingStatus(router *gin.Engine, path string) int {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	router.ServeHTTP(w, req)
	return w.Code
}

func TestListRatings_BindingRejectsMalformedPaginationAndFilter(t *testing.T) {
	router := ratingListBindingRouter()
	sellerID := uuid.New()

	cases := []struct {
		name string
		path string
	}{
		{"received: non-numeric legacy cursor junk", "/users/" + sellerID.String() + "/ratings?cursor=abc"},
		{"received: base64 without composite separator", "/users/" + sellerID.String() + "/ratings?cursor=Zm9v"},
		{"received: composite with invalid uuid half", "/users/" + sellerID.String() + "/ratings?cursor=" + b64("1782901800123456000|not-a-uuid")},
		{"received: composite with zero nanoseconds", "/users/" + sellerID.String() + "/ratings?cursor=" + b64("0|550e8400-e29b-41d4-a716-446655440000")},
		{"received: composite with negative nanoseconds", "/users/" + sellerID.String() + "/ratings?cursor=" + b64("-5|550e8400-e29b-41d4-a716-446655440000")},
		{"received: composite missing id half", "/users/" + sellerID.String() + "/ratings?cursor=" + b64("1782901800123456000|")},
		{"received: rating_value 0", "/users/" + sellerID.String() + "/ratings?rating_value=0"},
		{"received: rating_value 6", "/users/" + sellerID.String() + "/ratings?rating_value=6"},
		{"received: non-numeric rating_value", "/users/" + sellerID.String() + "/ratings?rating_value=star"},
		{"given: non-numeric legacy cursor junk", "/users/me/ratings/given?cursor=abc"},
		{"given: composite with invalid uuid half", "/users/me/ratings/given?cursor=" + b64("1782901800123456000|not-a-uuid")},
		{"given: rating_value 0", "/users/me/ratings/given?rating_value=0"},
		{"given: rating_value 6", "/users/me/ratings/given?rating_value=6"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if code := getBindingStatus(router, tc.path); code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 for %s", code, tc.path)
			}
		})
	}
}

// b64 encodes a raw composite payload the way the canonical cursor does.
func b64(raw string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func TestListRatings_BindingAcceptsValidPaginationAndFilter(t *testing.T) {
	// Valid combos bind cleanly on the exact request structs the handlers use
	// (binding happens before any DB access in the handlers).
	golden := "MTc4MjkwMTgwMDEyMzQ1NjAwMHw1NTBlODQwMC1lMjliLTQxZDQtYTcxNi00NDY2NTU0NDAwMDA"
	cases := []struct {
		name      string
		query     string
		wantValue *int
	}{
		{"received full combo", "limit=20&cursor=" + golden + "&rating_value=5", intPtr(5)},
		{"given star only", "rating_value=1", intPtr(1)},
		{"no filter at all", "limit=20", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/x?"+tc.query, nil)
			var received ListRatingsReceivedRequest
			if err := binding.Query.Bind(req, &received); err != nil {
				t.Fatalf("received binding rejected valid query %q: %v", tc.query, err)
			}
			var given ListRatingsGivenRequest
			if err := binding.Query.Bind(req, &given); err != nil {
				t.Fatalf("given binding rejected valid query %q: %v", tc.query, err)
			}
			if tc.wantValue != nil && (received.RatingValue == nil || *received.RatingValue != *tc.wantValue) {
				t.Fatalf("received.RatingValue = %v, want %d", received.RatingValue, *tc.wantValue)
			}
			if tc.wantValue == nil && received.RatingValue != nil {
				t.Fatalf("received.RatingValue = %v, want nil", received.RatingValue)
			}
		})
	}
}

func intPtr(v int) *int { return &v }
