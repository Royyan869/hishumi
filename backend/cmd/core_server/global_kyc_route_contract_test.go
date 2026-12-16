package main

import (
	"os"
	"strings"
	"testing"
)

// TestGlobalKYCRoutes_UserScopedNotSellerScoped locks the canonical global
// KYC surface:
//
//   - KYC routes are registered on /verification,
//   - they require an active + email-verified account,
//   - they do NOT require seller identity or an active seller subscription,
//   - the old seller-workspace KYC routes are not registered anywhere.
func TestGlobalKYCRoutes_UserScopedNotSellerScoped(t *testing.T) {
	src, err := os.ReadFile("routes_core.go")
	if err != nil {
		t.Fatalf("read routes_core.go: %v", err)
	}
	code := string(src)

	start := strings.Index(code, `verificationRoutes := v1.Group("/verification")`)
	if start < 0 {
		t.Fatal("MISSING: canonical /verification group")
	}
	end := strings.Index(code[start:], `// Bank account domain routes (CORE)`)
	if end < 0 {
		t.Fatal("could not bound /verification group")
	}
	block := code[start : start+end]

	for _, route := range []string{
		`verificationRoutes.POST("/documents/upload-url"`,
		`verificationRoutes.POST("/submit"`,
		`verificationRoutes.GET("/status"`,
	} {
		if !strings.Contains(block, route) {
			t.Fatalf("MISSING canonical KYC route: %s", route)
		}
	}
	if !strings.Contains(block, "middleware.RequireActiveAccount(db.Pgx())") {
		t.Fatal("MISSING: /verification must require an active + email-verified account")
	}
	if strings.Contains(block, "RequireSellerIdentityMiddleware") ||
		strings.Contains(block, "RequireSellerMiddleware") {
		t.Fatal("REGRESSION: /verification must not require seller identity or subscription")
	}

	if strings.Contains(code, `sellerWorkspaceRoutes.POST("/verification`) ||
		strings.Contains(code, `sellerWorkspaceRoutes.GET("/verification`) {
		t.Fatal("REGRESSION: KYC must not be registered inside the seller workspace")
	}
	if strings.Contains(code, `"/seller/verification`) {
		t.Fatal("REGRESSION: seller-scoped KYC route path must not remain")
	}
}
