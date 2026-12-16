package main

import (
	"os"
	"strings"
	"testing"
)

// TestSellerActivationRouteGating pins the canonical route/gate alignment for
// Seller activation (OWNER TRUTH: a user becomes a Seller only after a
// successful activation payment; saved store data grants no Seller access):
//
//   - Store DATA (POST /seller/onboarding, GET/PATCH /seller/profile) is
//     reachable BEFORE activation (active account only) — the registration
//     wizard persists and confirms store identity here.
//   - The workspace group requires Seller IDENTITY (activated at least once),
//     so a user who only saved store data can NEVER reach earnings / analytics
//     / bank-accounts. KYC is user-scoped and lives on /verification.
//   - The market group requires an ACTIVE subscription.
func TestSellerActivationRouteGating(t *testing.T) {
	src, err := os.ReadFile("routes_core.go")
	if err != nil {
		t.Fatalf("read routes_core.go: %v", err)
	}
	code := string(src)

	// Store-data routes must be registered pre-activation on v1 (active account only).
	if !strings.Contains(code, `v1.GET("/seller/profile", middleware.RequireActiveAccount(db.Pgx()), deps.SellerHandler.GetProfile)`) {
		t.Fatal("MISSING: GET /seller/profile must be reachable before activation (v1 + RequireActiveAccount only)")
	}
	if !strings.Contains(code, `v1.PATCH("/seller/profile", middleware.RequireActiveAccount(db.Pgx()), deps.SellerHandler.UpdateProfile)`) {
		t.Fatal("MISSING: PATCH /seller/profile must be reachable before activation (v1 + RequireActiveAccount only)")
	}

	// NEGATIVE: the store-data routes must NOT sit behind a Seller authority gate.
	if strings.Contains(code, `sellerRoutes.GET("/profile"`) {
		t.Fatal("REGRESSION: GET /seller/profile must not be in the market-authority group")
	}
	if strings.Contains(code, `sellerWorkspaceRoutes.PATCH("/profile"`) {
		t.Fatal("REGRESSION: PATCH /seller/profile must not be gated by seller identity (it is pre-activation store data)")
	}

	// Workspace group: Seller IDENTITY, not profile existence, not market.
	wsIdx := strings.Index(code, `sellerWorkspaceRoutes := v1.Group("/seller")`)
	if wsIdx < 0 {
		t.Fatal("sellerWorkspaceRoutes group not found")
	}
	wsBlock := code[wsIdx : wsIdx+400]
	if !strings.Contains(wsBlock, "middleware.RequireSellerIdentityMiddleware") {
		t.Fatal("MISSING: workspace group must be gated by RequireSellerIdentityMiddleware")
	}
	if strings.Contains(wsBlock, "middleware.RequireSellerMiddleware(") {
		t.Fatal("REGRESSION: workspace group must NOT require an ACTIVE subscription (expired sellers must pass)")
	}

	// Market group: active subscription.
	mktIdx := strings.Index(code, `sellerRoutes := v1.Group("/seller")`)
	if mktIdx < 0 {
		t.Fatal("sellerRoutes group not found")
	}
	mktBlock := code[mktIdx : mktIdx+300]
	if !strings.Contains(mktBlock, "middleware.RequireSellerMiddleware(") {
		t.Fatal("MISSING: market group must require an active subscription")
	}
}
