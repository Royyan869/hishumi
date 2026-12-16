package main

import (
	"os"
	"strings"
	"testing"
)

// TestSellerSubscriptionRoute_StaysMarketGated is a source-level guard proving
// GET /api/v1/seller/subscription is registered inside the SELLER MARKET group
// (RequireSellerMiddleware = canonical market verdict) and NOT inside the
// workspace group (RequireSellerIdentityMiddleware).
//
// Business contract (Owner decision): the subscription record stays behind the
// market gate. Expired and never-paid sellers receive lifecycle information
// from the /users/me snapshot instead. Moving this route into the workspace
// group would expose the market-gated record through identity-only access.
func TestSellerSubscriptionRoute_StaysMarketGated(t *testing.T) {
	src, err := os.ReadFile("routes_core.go")
	if err != nil {
		t.Fatalf("read routes_core.go: %v", err)
	}
	code := string(src)

	// The workspace group (identity-only) must NOT carry the subscription record.
	if strings.Contains(code, `sellerWorkspaceRoutes.GET("/subscription"`) {
		t.Fatal("REGRESSION: /seller/subscription must NOT be registered under sellerWorkspaceRoutes (identity-only gate); the subscription record stays market-gated")
	}

	// The market-authority group must carry the subscription record.
	marketGroupStart := strings.Index(code, `sellerRoutes := v1.Group("/seller")`)
	if marketGroupStart < 0 {
		t.Fatal("seller market route group not found")
	}
	routeIdx := strings.Index(code, `sellerRoutes.GET("/subscription"`)
	if routeIdx < 0 {
		t.Fatal("MISSING: /seller/subscription route not registered under sellerRoutes")
	}
	if routeIdx < marketGroupStart {
		t.Fatal("REGRESSION: /seller/subscription must be inside the market-authority group")
	}

	// The market group must be gated by RequireSellerMiddleware (canonical
	// market verdict), not the identity middleware.
	marketBlock := code[marketGroupStart : marketGroupStart+400]
	if !strings.Contains(marketBlock, "middleware.RequireSellerMiddleware") {
		t.Fatal("MISSING: sellerRoutes must be gated by RequireSellerMiddleware")
	}

	// The route must dispatch to the SellerHandler.GetSubscription handler.
	routeBlock := code[routeIdx : routeIdx+120]
	if !strings.Contains(routeBlock, "deps.SellerHandler.GetSubscription") {
		t.Fatal("MISSING: /seller/subscription must route to SellerHandler.GetSubscription")
	}
}
