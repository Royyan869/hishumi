package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/capability"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
)

// An alert-only operator must never reach list, detail, decision, or settlement
// retry. The handler itself is deliberately empty: authorization must abort
// before any domain service is touched.
func TestAdminResolutionHandlers_AlertOnlyActorIsForbidden(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	admin := router.Group("/admin")
	admin.Use(func(c *gin.Context) {
		actor := &capabilityEntity.Actor{
			ID:           uuid.New(),
			Role:         "admin",
			Capabilities: []string{"governance.alert.read"},
		}
		c.Request = c.Request.WithContext(capability.WithActor(c.Request.Context(), actor))
		c.Next()
	})

	handler := &AdminHandler{}
	cap := middleware.RequireCapability("finance.resolution.manage")
	admin.GET("/resolution-cases", cap, handler.List)
	admin.GET("/resolution-cases/:id", cap, handler.Detail)
	admin.POST("/resolution-cases/:id/decision", cap, handler.Decide)
	admin.POST("/resolution-cases/:id/retry-settlement", cap, handler.RetrySettlement)

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/admin/resolution-cases"},
		{http.MethodGet, "/admin/resolution-cases/" + uuid.NewString()},
		{http.MethodPost, "/admin/resolution-cases/" + uuid.NewString() + "/decision"},
		{http.MethodPost, "/admin/resolution-cases/" + uuid.NewString() + "/retry-settlement"},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, nil)
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("status=%d, want 403", rec.Code)
			}
			if got := rec.Body.String(); !contains(got, "Insufficient permissions") {
				t.Fatalf("body=%q, want insufficient permissions", got)
			}
		})
	}
}
