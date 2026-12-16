package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auth "github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/middleware"
	capability "github.com/hishumi/backend/internal/platform/capability"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
)

// ============================================================================
// POST /admin/promotions/contracts/:id/stop â€” authorization boundary
//
// Owner requirement: prove that an admin holding the dedicated capability is
// authorized, and that a non-admin (and an admin WITHOUT the capability) is
// refused. This test EXECUTES the real RequireAdminMiddleware and
// RequireCapability chain (not a source-string match), with a stub terminal
// handler standing in for the real one so the test never touches a database.
// ============================================================================

// stopRouteRoleChecker reports a fixed admin verdict.
type stopRouteRoleChecker struct{ isAdmin bool }

func (r stopRouteRoleChecker) IsAdmin(context.Context, uuid.UUID) (bool, error) {
	return r.isAdmin, nil
}
func (r stopRouteRoleChecker) HasActiveSellerCapability(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}
func (r stopRouteRoleChecker) IsSeller(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}

var _ auth.RoleChecker = stopRouteRoleChecker{}

// newStopRouteRouter builds the same chain the production admin group applies:
//
//	user_id (auth) â†’ admin membership â†’ explicit capability â†’ handler
func newStopRouteRouter(isAdmin bool, handler gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()

	router.POST("/api/v1/admin/promotions/contracts/:id/stop",
		func(c *gin.Context) {
			// Stands in for HiShumiAuthMiddleware + UserLookupMiddleware:
			// every caller in this test is an authenticated user.
			c.Set("user_id", uuid.New())
			c.Next()
		},
		middleware.RequireAdminMiddleware(stopRouteRoleChecker{isAdmin: isAdmin}),
		middleware.RequireCapability(string(capability.CapPromotionContractStop)),
		handler,
	)
	return router
}

// The route is registered with the dedicated capability, not a shared one.
// This is the source-level half of the proof; the execution half follows.
func TestAdminStopRoute_UsesDedicatedCapability(t *testing.T) {
	src, err := os.ReadFile("routes_core.go")
	require.NoError(t, err)
	code := string(src)

	idx := strings.Index(code, `adminRoutes.POST("/promotions/contracts/:id/stop",`)
	require.GreaterOrEqual(t, idx, 0, "MISSING: POST /admin/promotions/contracts/:id/stop route")

	block := code[idx : idx+400]
	require.Contains(t, block, `middleware.RequireCapability("promotion.contract.stop")`,
		"the stop route must be gated by the dedicated promotion.contract.stop capability")
	require.Contains(t, block, "deps.PromotionContractHandler.AdminStopContract")
	require.NotContains(t, block, `"finance.withdraw.read"`,
		"stop must not reuse the read-only monitoring capability")
}

// An admin holding promotion.contract.stop reaches the handler.
func TestAdminStopRoute_AdminWithCapabilityAllowed(t *testing.T) {
	reached := false
	router := newStopRouteRouter(true, func(c *gin.Context) {
		reached = true
		c.Status(http.StatusOK)
	})

	// The capability gate reads the actor from the request context, so the
	// test injects one carrying the required capability.
	req := httptest.NewRequest(http.MethodPost,
		"/api/v1/admin/promotions/contracts/"+uuid.New().String()+"/stop", nil)
	req = req.WithContext(capability.WithActor(req.Context(), &capabilityEntity.Actor{
		ID:           uuid.New(),
		Role:         "admin",
		Capabilities: []string{string(capability.CapPromotionContractStop)},
	}))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.True(t, reached, "an authorized admin must reach the stop handler")
	require.Equal(t, http.StatusOK, rec.Code)
}

// An admin WITHOUT the capability is forbidden, even though membership passes.
func TestAdminStopRoute_AdminWithoutCapabilityForbidden(t *testing.T) {
	reached := false
	router := newStopRouteRouter(true, func(c *gin.Context) {
		reached = true
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost,
		"/api/v1/admin/promotions/contracts/"+uuid.New().String()+"/stop", nil)
	req = req.WithContext(capability.WithActor(req.Context(), &capabilityEntity.Actor{
		ID:           uuid.New(),
		Role:         "admin",
		Capabilities: []string{"promotion.contract.review"}, // wrong authority
	}))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.False(t, reached, "a capability-less admin must never reach the stop handler")
	require.Equal(t, http.StatusForbidden, rec.Code)
}

// A non-admin is refused at the membership boundary, before the capability gate.
func TestAdminStopRoute_NonAdminForbidden(t *testing.T) {
	reached := false
	router := newStopRouteRouter(false, func(c *gin.Context) {
		reached = true
		c.Status(http.StatusOK)
	})

	// The actor even carries the capability â€” membership alone must still deny.
	req := httptest.NewRequest(http.MethodPost,
		"/api/v1/admin/promotions/contracts/"+uuid.New().String()+"/stop", nil)
	req = req.WithContext(capability.WithActor(req.Context(), &capabilityEntity.Actor{
		ID:           uuid.New(),
		Role:         "user",
		Capabilities: []string{string(capability.CapPromotionContractStop)},
	}))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.False(t, reached, "a non-admin must never reach the stop handler")
	require.Equal(t, http.StatusForbidden, rec.Code)
}
