//go:build integration

package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/platform/capability/entity"
	lowdb "github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// TestGlobalKYCGate_BuyerPassesActiveAccountButFailsSellerIdentity proves the
// route authority split the audit required:
//
//   - /verification uses RequireActiveAccount only;
//   - a buyer with no seller_subscriptions row passes that gate;
//   - the old RequireSellerIdentityMiddleware rejects the same buyer.
func TestGlobalKYCGate_BuyerPassesActiveAccountButFailsSellerIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	buyerID := uuid.New()
	if _, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, role, email_verified_at)
		VALUES ($1, $2, $3, 'active', 'user', NOW())
	`, buyerID, "fb-"+buyerID.String(), buyerID.String()+"@example.test"); err != nil {
		t.Fatalf("insert buyer: %v", err)
	}
	var sellerSubs int
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM seller_subscriptions WHERE user_id = $1
	`, buyerID).Scan(&sellerSubs); err != nil {
		t.Fatalf("seller subscription count: %v", err)
	}
	if sellerSubs != 0 {
		t.Fatal("fixture buyer must not have a seller subscription")
	}

	pgxDB := lowdb.NewFromPool(tdb.Pool())
	roleChecker := auth.NewRoleCheckerDB(pgxDB, nil)

	base := func(c *gin.Context) {
		c.Set("user_id", buyerID)
		actor := &entity.Actor{
			ID:            buyerID,
			Role:          "user",
			EmailVerified: true,
			AccountStatus: "active",
		}
		c.Request = c.Request.WithContext(WithActor(c.Request.Context(), actor))
		c.Next()
	}
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }

	run := func(mw gin.HandlerFunc) int {
		r := gin.New()
		r.Use(base)
		r.GET("/verification/status", mw, ok)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/verification/status", nil)
		r.ServeHTTP(w, req)
		return w.Code
	}

	if code := run(RequireActiveAccount(pgxDB)); code != http.StatusOK {
		t.Fatalf("buyer must pass RequireActiveAccount, got %d", code)
	}
	if code := run(RequireSellerIdentityMiddleware(roleChecker)); code != http.StatusForbidden {
		t.Fatalf("same buyer must fail RequireSellerIdentityMiddleware, got %d", code)
	}
}
