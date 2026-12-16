package main

import (
	"os"
	"strings"
	"testing"
)

// TestForSalePublishRoute_SellerOnlyCanonicalWiring locks the ONE production
// route for Private → Public. The route must be registered inside the seller
// for-sale group with active-account + seller-identity middleware and must
// dispatch to ForSaleHandler.PublishForSale — never through UpdateForSale.
func TestForSalePublishRoute_SellerOnlyCanonicalWiring(t *testing.T) {
	src, err := os.ReadFile("routes_core.go")
	if err != nil {
		t.Fatalf("read routes_core.go: %v", err)
	}
	code := string(src)

	canonical := `forSaleSellerRoutes.POST("/:id/publish",
				middleware.RequireActiveAccount(db.Pgx()),
				middleware.RequireSellerIdentityMiddleware(deps.RoleChecker),
				deps.ForSaleHandler.PublishForSale,`
	if !strings.Contains(code, canonical) {
		t.Fatalf("missing canonical publish route wiring:\n%s", canonical)
	}

	if strings.Contains(code, `PUT("/:id/publish"`) {
		t.Fatal("regression: publish must not be wired as a PUT route")
	}
}
