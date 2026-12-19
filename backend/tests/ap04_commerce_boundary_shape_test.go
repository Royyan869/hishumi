package tests

import (
	"os"
	"strings"
	"testing"
)

func readAP04Source(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

// TestAP04_CommerceTransactionBoundaryShape locks the structural AP-04
// boundary: Order no longer owns PricingToken/Discount/Auction writes, and the
// cross-domain checkout commands run in the owning domains' local transactions
// with a durable process record + transactional outbox.
func TestAP04_CommerceTransactionBoundaryShape(t *testing.T) {
	orderCreation := readAP04Source(t, "../internal/commerce/order/application/order_creation_service.go")
	for _, forbidden := range []string{
		"auction/infrastructure/repository",
		"AuctionObligationRepository",
		"AuctionPricingTokenLookup",
		"WinningBidLookup",
		"pricingTokenLookup",
		"winningBidLookup",
		"auctionObligationRepo",
		"RecordUsage(",
		"GetByTokenForUpdate(",
	} {
		if strings.Contains(orderCreation, forbidden) {
			t.Errorf("OrderCreationService still contains cross-domain primitive %q", forbidden)
		}
	}

	orderCompletion := readAP04Source(t, "../internal/commerce/order/application/order_completion_service.go")
	for _, forbidden := range []string{
		"auction/infrastructure/repository",
		"auctionEntity",
		"auctionRepo",
		"commerceViolationRepo",
		"RecordViolationAndRestrict(",
		"InvalidateQuotesBySource(",
	} {
		if strings.Contains(orderCompletion, forbidden) {
			t.Errorf("OrderCompletionService still writes Auction/Governance via %q", forbidden)
		}
	}

	handler := readAP04Source(t, "../internal/commerce/order/delivery/http/order_handler.go")
	for _, forbidden := range []string{
		"ValidateForOrderLocked(",
		"FinalizeOrderConsumption(",
		"applySelectedPaymentMethod(",
	} {
		if strings.Contains(handler, forbidden) {
			t.Errorf("OrderHandler still uses retired cross-domain checkout path %q", forbidden)
		}
	}
	if !strings.Contains(handler, "h.checkout.CreateOrder(") {
		t.Error("OrderHandler.CreateOrder must delegate to checkout orchestrator")
	}

	orchestrator := readAP04Source(t, "../internal/commerce/order/checkout/orchestrator.go")
	for _, required := range []string{
		"ConsumeForOrder(",
		"ReleaseForOrder(",
		"BindOrderForCheckout(",
		"ConfirmOrderCheckout(",
		"ReleaseOrderCheckout(",
		"recordRetry",
		"ProcessDueOnce(",
	} {
		if !strings.Contains(orchestrator, required) {
			t.Errorf("checkout orchestrator missing required integration step %q", required)
		}
	}

	pricingCheckout := readAP04Source(t, "../internal/pricing/token/application/checkout_service.go")
	for _, required := range []string{
		"transactor.WithTx",
		"func (s *PricingTokenService) ConsumeForOrder(",
		"func (s *PricingTokenService) ReleaseForOrder(",
		"pricing.token.consumed",
		"pricing.token.released",
		"MarkAsUsedTx(",
		"MarkAsUnusedTx(",
	} {
		if !strings.Contains(pricingCheckout, required) {
			t.Errorf("Pricing checkout command missing %q", required)
		}
	}
	pricingService := readAP04Source(t, "../internal/pricing/token/application/pricing_token_service.go")
	if strings.Contains(pricingService, "FinalizeOrderConsumption") {
		t.Error("retired cross-domain FinalizeOrderConsumption must not remain")
	}

	auctionCheckout := readAP04Source(t, "../internal/commerce/auction/application/checkout_service.go")
	for _, required := range []string{
		"transactor.WithTx",
		"func (s *AuctionService) BindOrderForCheckout(",
		"func (s *AuctionService) ConfirmOrderCheckout(",
		"func (s *AuctionService) ReleaseOrderCheckout(",
		"auction_checkout_bindings",
		"func (s *AuctionService) SettleOrderPaid(",
		"func (s *AuctionService) ReleaseUnpaidOrder(",
	} {
		if !strings.Contains(auctionCheckout, required) {
			t.Errorf("Auction checkout command missing %q", required)
		}
	}
	if strings.Contains(auctionCheckout, "pricing/token") || strings.Contains(auctionCheckout, "discount") {
		t.Error("Auction checkout command must not access Pricing/Discount internals")
	}

	migration := readAP04Source(t, "../migrations/000001_canonical_schema.up.sql")
	for _, required := range []string{
		"CREATE TABLE public.order_checkout_intents",
		"CREATE TABLE public.auction_checkout_bindings",
	} {
		if !strings.Contains(migration, required) {
			t.Errorf("canonical baseline missing %q", required)
		}
	}
	for _, removed := range []string{
		"discount_usages_order_id_fkey",
		"auctions_order_id_fkey",
	} {
		if strings.Contains(migration, removed) {
			t.Errorf("cross-domain database FK %q must stay removed", removed)
		}
	}

	workerLifecycle := readAP04Source(t, "../internal/worker/order_auction_lifecycle_handler.go")
	for _, required := range []string{
		"OrderAuctionLifecycleHandler",
		"SetupOrderAuctionLifecycleHandler",
		"OrderCheckoutRecoveryWorker",
	} {
		if !strings.Contains(workerLifecycle, required) {
			t.Errorf("outbox/recovery worker missing %q", required)
		}
	}
}
