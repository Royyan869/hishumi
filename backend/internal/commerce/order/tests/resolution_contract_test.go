package tests

import (
	"os"
	"strings"
	"testing"
)

// Negative contract: the old buyer refund/dispute intakes and the old admin
// decision routes must not exist in the active route table.
func TestCanonicalResolutionRoutesOnly(t *testing.T) {
	raw, err := os.ReadFile("../../../../cmd/core_server/routes_core.go")
	if err != nil {
		t.Skip("routes file not available from this package depth")
	}
	src := string(raw)
	for _, forbidden := range []string{
		`POST("/:id/refund"`,
		`POST("/:id/dispute"`,
		`POST("/:id/approve"`,
		`POST("/:id/reject"`,
		`POST("/:id/escalate"`,
		`adminRoutes.POST("/disputes`,
		`adminRoutes.GET("/disputes`,
		`adminRoutes.POST("/refunds/`,
	} {
		if strings.Contains(src, forbidden) {
			t.Fatalf("forbidden legacy route still registered: %s", forbidden)
		}
	}
	for _, required := range []string{
		`POST("/:id/resolution-case"`,
		`POST("/:id/seller-response"`,
		`adminRoutes.POST("/resolution-cases/:id/decision"`,
	} {
		if !strings.Contains(src, required) {
			t.Fatalf("canonical resolution route missing: %s", required)
		}
	}
}

// Negative contract: auto-complete must never pass an active Resolution Case.
func TestAutoCompleteQueryBlocksActiveResolutionCase(t *testing.T) {
	raw, err := os.ReadFile("../infrastructure/repository/order_repository.go")
	if err != nil {
		t.Fatalf("read order repository: %v", err)
	}
	src := string(raw)
	if !strings.Contains(src, "resolution_cases") || !strings.Contains(src, "closed_at IS NULL") {
		t.Fatal("auto-complete query must exclude orders with an active resolution case")
	}
}

// Canonical rule: one case per order, ever. The canonical schema must enforce
// a database-level unique constraint on resolution_cases(order_id) so
// concurrent duplicate submissions converge on a single row.
func TestMigrationEnforcesOneCasePerOrder(t *testing.T) {
	raw, err := os.ReadFile("../../../../migrations/000001_canonical_schema.up.sql")
	if err != nil {
		t.Fatalf("read canonical schema: %v", err)
	}
	src := string(raw)
	if !strings.Contains(src, "ux_resolution_cases_one_per_order") ||
		!strings.Contains(src, "UNIQUE (order_id)") {
		t.Fatal("canonical schema must add UNIQUE (order_id) on resolution_cases")
	}
}

// Canonical rule: seller acceptance is always a full refund. The service
// SellerRespond path must not branch on the product-price type for an
// acceptance.
func TestSellerRespondServiceHasNoProductPriceAcceptance(t *testing.T) {
	raw, err := os.ReadFile("../resolution/application/resolution_service.go")
	if err != nil {
		t.Fatalf("read resolution service: %v", err)
	}
	src := string(raw)
	start := strings.Index(src, "func (s *Service) SellerRespond(")
	if start < 0 {
		t.Fatal("SellerRespond not found in resolution service")
	}
	rest := src[start:]
	end := strings.Index(rest[len("func (s *Service) SellerRespond("):], "\nfunc ")
	if end < 0 {
		t.Fatal("SellerRespond body boundary not found")
	}
	body := rest[:len("func (s *Service) SellerRespond(")+end]
	if strings.Contains(body, "RefundTypeProductPrice") {
		t.Fatal("SellerRespond must not reference the product-price type: acceptance is always a full refund")
	}
}
