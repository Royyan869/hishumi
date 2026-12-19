package tests

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func readOQP1A11Source(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func functionSnippet(src, signature string) string {
	start := strings.Index(src, signature)
	if start < 0 {
		return ""
	}
	rest := src[start+len(signature):]
	end := strings.Index(rest, "\nfunc ")
	if end < 0 {
		return src[start:]
	}
	return src[start : start+len(signature)+end]
}

// TestOQP1A11_AddressLifecycleOwnershipShape locks OQ-P1A-11 / DC-07:
//   - Identity owns address mutations and publishes one durable outbox event
//     per mutation in the same transaction (no Commerce import/write);
//   - Commerce consumes the event only through its own application services,
//     reads current Identity address geography through the Identity query
//     contract, and updates only Commerce-owned listing origin projections;
//   - historical order/pricing-token snapshots are never rewritten;
//   - the old cross-domain database trigger path remains absent.
func TestOQP1A11_AddressLifecycleOwnershipShape(t *testing.T) {
	addressSvc := readOQP1A11Source(t, "../internal/identity/address/application/address_service.go")
	for _, forbidden := range []string{
		"github.com/hishumi/backend/internal/commerce",
		"HealDeferredListings",
		"ApplySellerOriginChanged",
		"outboxpkg.NewEnvelope(",
	} {
		if strings.Contains(addressSvc, forbidden) {
			t.Errorf("Identity address service must not contain cross-domain/legacy token %q", forbidden)
		}
	}
	for _, required := range []string{
		"outboxpkg.NewEnvelopeWithSuffix(",
		"address outbox is not configured",
		"emitAddressChanged(ctx, tx, input.UserID)",
	} {
		if !strings.Contains(addressSvc, required) {
			t.Errorf("Identity address service missing required outbox lifecycle token %q", required)
		}
	}
	if got := strings.Count(addressSvc, "emitAddressChanged(ctx, tx,"); got < 4 {
		t.Errorf("Identity address service emitAddressChanged call sites = %d, want create/update/delete/set-primary coverage", got)
	}

	handler := readOQP1A11Source(t, "../internal/worker/identity_address_changed_handler.go")
	for _, forbidden := range []string{
		"FROM addresses",
		"UPDATE for_sales",
		"UPDATE auctions",
		"UPDATE orders",
		"UPDATE pricing_tokens",
	} {
		if re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(forbidden)); re.MatchString(handler) {
			t.Errorf("address-changed consumer must not contain direct cross-domain SQL %q", forbidden)
		}
	}
	for _, required := range []string{
		"identityquery.Reader",
		"identity.GetPrimaryAddressGeography(ctx, tx, sellerID)",
		"ApplySellerOriginChanged(ctx, tx, sellerID, provinceID, cityID)",
		"h.db.WithTx(ctx,",
	} {
		if !strings.Contains(handler, required) {
			t.Errorf("address-changed consumer missing required owner-contract token %q", required)
		}
	}

	forSvc := readOQP1A11Source(t, "../internal/commerce/forsale/application/for_sale_service.go")
	forSaleApply := functionSnippet(forSvc, "func (s *ForSaleService) ApplySellerOriginChanged(")
	if forSaleApply == "" {
		t.Fatal("ForSaleService.ApplySellerOriginChanged not found")
	}
	if regexp.MustCompile(`\b(orders|order_items|pricing_tokens|addresses)\b`).MatchString(forSaleApply) {
		t.Error("ForSale origin projection must not touch historical/order/pricing/address tables")
	}

	forSaleRepo := readOQP1A11Source(t, "../internal/commerce/forsale/infrastructure/repository/for_sale_repository_impl.go")
	syncFS := functionSnippet(forSaleRepo, "func (r *ForSaleRepositoryImpl) SyncSellerOrigin(")
	if syncFS == "" {
		t.Fatal("ForSaleRepositoryImpl.SyncSellerOrigin not found")
	}
	if !strings.Contains(syncFS, "IS DISTINCT FROM") {
		t.Error("ForSale origin sync must be a no-op when the projected origin is unchanged")
	}
	if regexp.MustCompile(`\b(orders|order_items|pricing_tokens|addresses)\b`).MatchString(syncFS) {
		t.Error("ForSale origin sync must only update for_sales")
	}

	auctionRepo := readOQP1A11Source(t, "../internal/commerce/auction/infrastructure/repository/auction_repository.go")
	syncAuction := functionSnippet(auctionRepo, "func (r *AuctionRepository) SyncSellerOrigin(")
	if syncAuction == "" {
		t.Fatal("AuctionRepository.SyncSellerOrigin not found")
	}
	if !strings.Contains(syncAuction, "IS DISTINCT FROM") {
		t.Error("Auction origin sync must be a no-op when the projected origin is unchanged")
	}
	if regexp.MustCompile(`\b(orders|order_items|pricing_tokens|addresses)\b`).MatchString(syncAuction) {
		t.Error("Auction origin sync must only update auctions")
	}

	migration := readOQP1A11Source(t, "../migrations/000001_canonical_schema.up.sql")
	for _, legacyTrigger := range []string{
		"addresses_sync_for_sales_location",
		"addresses_sync_auctions_location",
		"sync_for_sales_location",
		"sync_auctions_location",
	} {
		if strings.Contains(strings.ToLower(migration), legacyTrigger) {
			t.Errorf("migration still contains legacy address->Commerce trigger %q", legacyTrigger)
		}
	}

	deps := readOQP1A11Source(t, "../internal/serverboot/dependencies.go")
	for _, required := range []string{
		"addressService.SetOutbox(outboxRepository)",
		"SetupIdentityAddressChangedHandler(db.Pgx(), forSaleService, auctionService, identityQueryReader)",
		"identityQueryReader := identityQuery.NewPostgresReader(db.Pgx())",
	} {
		if !strings.Contains(deps, required) {
			t.Errorf("composition root missing required address lifecycle wiring %q", required)
		}
	}
}
