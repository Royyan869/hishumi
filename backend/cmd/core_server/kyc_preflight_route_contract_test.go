package main

import (
	"os"
	"strings"
	"testing"
)

// TestKYCPreflightRoutes locks the read-only pre-transaction KYC surfaces:
//   - Buy: POST /orders/purchase-preflight
//   - Bid:  GET  /auctions/:id/bid-preflight
//
// Both require an active account and delegate to the canonical handlers. They
// are preflight reads, not alternate mutations.
func TestKYCPreflightRoutes(t *testing.T) {
	src, err := os.ReadFile("routes_core.go")
	if err != nil {
		t.Fatalf("read routes_core.go: %v", err)
	}
	code := string(src)

	buyRoute := `orderRoutes.POST("/purchase-preflight", middleware.RequireActiveAccount(db.Pgx()), deps.OrderHandler.PurchasePreflight)`
	if !strings.Contains(code, buyRoute) {
		t.Fatalf("MISSING canonical Buy preflight route: %s", buyRoute)
	}

	bidRoute := `auctionRoutes.GET("/:id/bid-preflight", middleware.RequireActiveAccount(db.Pgx()), deps.AuctionHandler.BidPreflight)`
	if !strings.Contains(code, bidRoute) {
		t.Fatalf("MISSING canonical Bid preflight route: %s", bidRoute)
	}

	// The preflight must never be registered as a mutation alias.
	if strings.Contains(code, `orderRoutes.POST("/purchase-preflight", deps.OrderHandler.CreateOrder`) {
		t.Fatal("REGRESSION: Buy preflight must not be an order-creation alias")
	}
	if strings.Contains(code, `auctionRoutes.POST("/:id/bid-preflight"`) {
		t.Fatal("REGRESSION: Bid preflight must remain read-only (GET)")
	}
}
