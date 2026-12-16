package main

import (
	"os"
	"strings"
	"testing"
)

// TestSearchForSaleRoute_CanonicalSearchHandlerOnly locks the SINGLE
// authority behind GET /api/v1/search/for-sale: the discovery Search
// module's SearchHandler. The commerce ForSaleHandler search
// implementation was purged (authority consolidation, Nov 2026) — this
// test is the route-level anti-resurrection guard.
func TestSearchForSaleRoute_CanonicalSearchHandlerOnly(t *testing.T) {
	src, err := os.ReadFile("routes_core.go")
	if err != nil {
		t.Fatalf("read routes_core.go: %v", err)
	}
	code := string(src)

	canonical := `v1Browse.GET("/search/for-sale", deps.SearchHandler.SearchForSales)`
	if !strings.Contains(code, canonical) {
		t.Fatalf("missing canonical route wiring: %s", canonical)
	}

	// NEGATIVE PROOF: the detector rejects the purged commerce wiring.
	// If this ever fires, the competing authority has been re-routed.
	forbidden := `deps.ForSaleHandler.SearchForSales`
	if strings.Contains(code, forbidden) {
		t.Fatalf("regression: /search/for-sale must not be wired to the purged commerce handler: %s", forbidden)
	}
}
