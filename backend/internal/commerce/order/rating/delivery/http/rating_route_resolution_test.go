package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ROUTE-RESOLUTION PROOF for the LIVE rating route table.
//
// The rating summary counts come from two sibling endpoints that must BOTH be
// reachable on the real router shape from cmd/core_server/routes_core.go:
//
//	GET /api/v1/users/:id/ratings/summary        (received)
//	GET /api/v1/users/:id/ratings/given/summary  (given)
//
// This registers that EXACT /users subtree — including the sibling static
// `/users/me/ratings/given` and `/users/presence` segments beside the `:id`
// wildcard — because a gin tree that cannot hold both would silently make one
// side unreachable (which is exactly the "Given shows no count" symptom).
func TestRatingRoutesBothSummarySidesResolve(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()

	const (
		hitReceived = "received-summary"
		hitGiven    = "given-summary"
	)
	v1 := router.Group("/api/v1")
	v1.GET("/users/presence", func(c *gin.Context) { c.String(http.StatusOK, "presence") })
	v1.GET("/users/:id/ratings", func(c *gin.Context) { c.String(http.StatusOK, "received-list") })
	v1.GET("/users/:id/ratings/summary", func(c *gin.Context) { c.String(http.StatusOK, hitReceived) })
	v1.GET("/users/:id/ratings/given", func(c *gin.Context) { c.String(http.StatusOK, "given-list") })
	v1.GET("/users/:id/ratings/given/summary", func(c *gin.Context) { c.String(http.StatusOK, hitGiven) })
	v1.GET("/users/me/ratings/given", func(c *gin.Context) { c.String(http.StatusOK, "self-given-list") })

	id := uuid.New().String()

	for _, tc := range []struct {
		path string
		want string
	}{
		{"/api/v1/users/" + id + "/ratings/summary", hitReceived},
		{"/api/v1/users/" + id + "/ratings/given/summary", hitGiven},
		{"/api/v1/users/" + id + "/ratings/given", "given-list"},
		{"/api/v1/users/me/ratings/given", "self-given-list"},
		{"/api/v1/users/presence", "presence"},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", tc.path, rec.Code)
			continue
		}
		if got := rec.Body.String(); got != tc.want {
			t.Errorf("GET %s routed to %q, want %q", tc.path, got, tc.want)
		}
	}
}
