//go:build integration

package application_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	promotionapp "github.com/hishumi/backend/internal/pricing/promotion/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	promotionEntity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// f5RealChecker adapts the concrete canonical operability checker to the
// contract service surfaces (string-typed pool reads + typed tx revalidation),
// mirroring the production serverboot adapter.
type f5RealChecker struct {
	checker *promotionapp.OperabilityCheckerImpl
}

func newF5RealChecker(tdb *testdb.TestDB) *f5RealChecker {
	return &f5RealChecker{checker: promotionapp.NewOperabilityCheckerImpl(db.NewFromPool(tdb.Pool()))}
}

func (a *f5RealChecker) CheckOperability(ctx context.Context, targetType string, targetID *uuid.UUID) (bool, string, error) {
	return a.checker.CheckOperability(ctx, promotionEntity.TargetType(targetType), targetID)
}

func (a *f5RealChecker) ValidateOwnership(ctx context.Context, sellerID uuid.UUID, targetType string, targetID *uuid.UUID) error {
	return a.checker.ValidateOwnership(ctx, sellerID, promotionEntity.TargetType(targetType), targetID)
}

// f5Operability is a deterministic target-operability adapter for the F5
// sweep. The database is real; only the target verdict is controlled so the
// permanent/reversible classification can be exercised exactly.
type f5Operability struct {
	operable map[uuid.UUID]bool
	reason   map[uuid.UUID]string
}

func newF5Operability() *f5Operability {
	return &f5Operability{
		operable: map[uuid.UUID]bool{},
		reason:   map[uuid.UUID]string{},
	}
}

func (m *f5Operability) setOperable(id uuid.UUID) {
	m.operable[id] = true
	delete(m.reason, id)
}

func (m *f5Operability) setPermanent(id uuid.UUID, reason string) {
	m.operable[id] = false
	m.reason[id] = reason
}

func (m *f5Operability) CheckOperability(_ context.Context, _ string, targetID *uuid.UUID) (bool, string, error) {
	if targetID == nil {
		return false, "not_found", nil
	}
	if m.operable[*targetID] {
		return true, "", nil
	}
	if r, ok := m.reason[*targetID]; ok {
		return false, r, nil
	}
	return false, "not_found", nil
}

func (m *f5Operability) ValidateOwnership(context.Context, uuid.UUID, string, *uuid.UUID) error {
	return nil
}

func f5Targets(ids ...uuid.UUID) []application.PromotionTargetInput {
	out := make([]application.PromotionTargetInput, 0, len(ids))
	for _, id := range ids {
		out = append(out, application.PromotionTargetInput{TargetType: "for_sale", TargetID: id})
	}
	return out
}

// newF5ActiveContract creates a fully credit-funded (active) contract with the
// given queue. The harness has no operability authority wired during creation,
// so arbitrary target ids are accepted; the tests wire the checker afterwards.
func newF5ActiveContract(t *testing.T, targets []application.PromotionTargetInput) (*contractHarness, uuid.UUID, *entity.Contract) {
	t.Helper()
	h := newContractHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	seller := h.newSeller(t, 100_000)

	c, err := h.createApprovedContract(t, application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindInternal,
		Targets:      targets,
		BudgetRupiah: 30_000,
		DurationDays: 3,
		Nationwide:   true,
	})
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, c.Status)
	return h, seller, c
}

func f5AllocationBalance(t *testing.T, h *contractHarness, contractID uuid.UUID) int64 {
	t.Helper()
	var bal int64
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COALESCE(balance, 0) FROM financial_accounts
		WHERE account_type = $1 AND holder_id = $2
	`, finance.AccountPromotionAllocation, contractID).Scan(&bal))
	return bal
}

func f5Status(t *testing.T, svc *application.PromotionContractService, seller, contractID uuid.UUID) entity.Status {
	t.Helper()
	c, err := svc.Get(context.Background(), seller, contractID)
	require.NoError(t, err)
	return c.Status
}

// f5InsertForSale inserts a real canonical For Sale row owned by seller.
func f5InsertForSale(t *testing.T, h *contractHarness, seller uuid.UUID, status string, published bool, qty int) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	productID := uuid.New()
	forSaleID := uuid.New()
	_, err := h.tdb.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time)
		VALUES ($1, $2, 'F5', 'F5 target', '[]', 'kohaku', 'unknown', '1_3_days')
	`, productID, seller)
	require.NoError(t, err)

	var publishedAt interface{}
	if published {
		publishedAt = time.Now()
	}
	_, err = h.tdb.Pool().Exec(ctx, `
		INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, published_at, quantity_available,
			inventory_model)
		VALUES ($1, $2, $3, 10000, $4, $5, $6,
			'inventory')
	`, forSaleID, productID, seller, status, publishedAt, qty)
	require.NoError(t, err)
	return forSaleID
}

// f5InsertAuction inserts a real canonical auction row owned by seller.
func f5InsertAuction(t *testing.T, h *contractHarness, seller uuid.UUID, status string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	productID := uuid.New()
	auctionID := uuid.New()
	_, err := h.tdb.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time)
		VALUES ($1, $2, 'F5', 'F5 auction', '[]', 'kohaku', 'unknown', '1_3_days')
	`, productID, seller)
	require.NoError(t, err)
	_, err = h.tdb.Pool().Exec(ctx, `
		INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, start_at, end_at, status, created_at, updated_at)
		VALUES ($1, $2, $3, 100000, 10000, NOW(), NOW() + INTERVAL '2 days', $4, NOW(), NOW())
	`, auctionID, seller, productID, status)
	require.NoError(t, err)
	return auctionID
}

// ---------------------------------------------------------------------------
// Permanent vs temporary classification
// ---------------------------------------------------------------------------

func TestF5Sweep_PermanentInoperableFinalizesAndReleasesCredit(t *testing.T) {
	target := uuid.New()
	h, seller, c := newF5ActiveContract(t, f5Targets(target))

	require.Equal(t, int64(70_000), h.promotionCreditBalance(t, seller))
	require.Equal(t, int64(30_000), f5AllocationBalance(t, h, c.ID))

	op := newF5Operability()
	op.setPermanent(target, "for_sale_sold")
	h.svc.SetTargetOperability(op)

	n, err := h.svc.FinalizeContractsWithoutOperableTargets(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, 1, n)

	require.Equal(t, entity.StatusFinalized, f5Status(t, h.svc, seller, c.ID))
	require.Equal(t, int64(0), f5AllocationBalance(t, h, c.ID))
	require.Equal(t, int64(100_000), h.promotionCreditBalance(t, seller))
}

func TestF5Sweep_ReversibleConditionDoesNotFinalize(t *testing.T) {
	target := uuid.New()
	h, seller, c := newF5ActiveContract(t, f5Targets(target))

	op := newF5Operability()
	op.setPermanent(target, "for_sale_hidden") // withdrawn/unpublished = reversible
	h.svc.SetTargetOperability(op)

	n, err := h.svc.FinalizeContractsWithoutOperableTargets(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, 0, n)

	require.Equal(t, entity.StatusActive, f5Status(t, h.svc, seller, c.ID))
	require.Equal(t, int64(30_000), f5AllocationBalance(t, h, c.ID))
	require.Equal(t, int64(70_000), h.promotionCreditBalance(t, seller))
}

func TestF5Sweep_OperableTargetKeepsContractActive(t *testing.T) {
	target := uuid.New()
	h, seller, c := newF5ActiveContract(t, f5Targets(target))

	op := newF5Operability()
	op.setOperable(target)
	h.svc.SetTargetOperability(op)

	n, err := h.svc.FinalizeContractsWithoutOperableTargets(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, 0, n)
	require.Equal(t, entity.StatusActive, f5Status(t, h.svc, seller, c.ID))
}

func TestF5Sweep_MixedReversibleAndPermanentDoesNotFinalize(t *testing.T) {
	permanent := uuid.New()
	reversible := uuid.New()
	h, seller, c := newF5ActiveContract(t, f5Targets(permanent, reversible))

	op := newF5Operability()
	op.setPermanent(permanent, "for_sale_sold")
	op.setPermanent(reversible, "for_sale_hidden")
	h.svc.SetTargetOperability(op)

	n, err := h.svc.FinalizeContractsWithoutOperableTargets(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, 0, n, "a recoverable target must keep the contract active")
	require.Equal(t, entity.StatusActive, f5Status(t, h.svc, seller, c.ID))
}

func TestF5Sweep_AuctionEndedFinalizes(t *testing.T) {
	auctionID := uuid.New()
	h, seller, c := newF5ActiveContract(t, []application.PromotionTargetInput{
		{TargetType: "auction", TargetID: auctionID},
	})

	op := newF5Operability()
	op.setPermanent(auctionID, "auction_ended")
	h.svc.SetTargetOperability(op)

	n, err := h.svc.FinalizeContractsWithoutOperableTargets(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, entity.StatusFinalized, f5Status(t, h.svc, seller, c.ID))
}

// ---------------------------------------------------------------------------
// Real canonical operability checker (real commerce rows)
// ---------------------------------------------------------------------------

func TestF5RealChecker_DeletedForSaleFinalizes(t *testing.T) {
	target := uuid.New() // no for_sales row = deleted
	h, seller, c := newF5ActiveContract(t, f5Targets(target))

	h.svc.SetTargetOperability(newF5RealChecker(h.tdb))

	n, err := h.svc.FinalizeContractsWithoutOperableTargets(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, entity.StatusFinalized, f5Status(t, h.svc, seller, c.ID))
}

func TestF5RealChecker_WithdrawnForSaleDoesNotFinalize(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	seller := h.newSeller(t, 100_000)

	target := f5InsertForSale(t, h, seller, "withdrawn", true, 5)
	c, err := h.createApprovedContract(t, application.CreatePromotionInput{
		SellerID: seller, Kind: entity.KindInternal, Targets: f5Targets(target),
		BudgetRupiah: 30_000, DurationDays: 3, Nationwide: true,
	})
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, c.Status)

	h.svc.SetTargetOperability(newF5RealChecker(h.tdb))

	n, err := h.svc.FinalizeContractsWithoutOperableTargets(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, 0, n, "withdrawn For Sale is reversible (seller can re-activate)")
	require.Equal(t, entity.StatusActive, f5Status(t, h.svc, seller, c.ID))
}

func TestF5RealChecker_EndedAuctionFinalizes(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	seller := h.newSeller(t, 100_000)

	auctionID := f5InsertAuction(t, h, seller, "ended")
	c, err := h.createApprovedContract(t, application.CreatePromotionInput{
		SellerID: seller, Kind: entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "auction", TargetID: auctionID}},
		BudgetRupiah: 30_000, DurationDays: 3, Nationwide: true,
	})
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, c.Status)

	h.svc.SetTargetOperability(newF5RealChecker(h.tdb))

	n, err := h.svc.FinalizeContractsWithoutOperableTargets(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, entity.StatusFinalized, f5Status(t, h.svc, seller, c.ID))
}

// ---------------------------------------------------------------------------
// RemoveTarget immediate finalization
// ---------------------------------------------------------------------------

func TestF5RemoveTarget_FinalizesWhenLastTargetRemoved(t *testing.T) {
	first := uuid.New()
	second := uuid.New()
	h, seller, c := newF5ActiveContract(t, f5Targets(first, second))

	require.NoError(t, h.svc.RemoveTarget(context.Background(), application.RemoveTargetInput{
		SellerID: seller, ContractID: c.ID, TargetID: first,
	}))
	require.Equal(t, entity.StatusActive, f5Status(t, h.svc, seller, c.ID),
		"one target remains; the contract must stay active")

	require.NoError(t, h.svc.RemoveTarget(context.Background(), application.RemoveTargetInput{
		SellerID: seller, ContractID: c.ID, TargetID: second,
	}))
	require.Equal(t, entity.StatusFinalized, f5Status(t, h.svc, seller, c.ID),
		"zero targets = permanently targetless; finalize immediately")
	require.Equal(t, int64(0), f5AllocationBalance(t, h, c.ID))
	require.Equal(t, int64(100_000), h.promotionCreditBalance(t, seller))
}

// ---------------------------------------------------------------------------
// Idempotency
// ---------------------------------------------------------------------------

func TestF5Sweep_IdempotentDoubleRunReleasesOnce(t *testing.T) {
	target := uuid.New()
	h, seller, c := newF5ActiveContract(t, f5Targets(target))

	op := newF5Operability()
	op.setPermanent(target, "for_sale_sold")
	h.svc.SetTargetOperability(op)

	n1, err := h.svc.FinalizeContractsWithoutOperableTargets(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, 1, n1)
	creditAfterFirst := h.promotionCreditBalance(t, seller)
	require.Equal(t, int64(100_000), creditAfterFirst)

	n2, err := h.svc.FinalizeContractsWithoutOperableTargets(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, 0, n2)
	require.Equal(t, creditAfterFirst, h.promotionCreditBalance(t, seller))
	require.Equal(t, int64(0), f5AllocationBalance(t, h, c.ID))
}

func TestF5Sweep_ConcurrentRunsFinalizeOnce(t *testing.T) {
	target := uuid.New()
	h, seller, c := newF5ActiveContract(t, f5Targets(target))

	op := newF5Operability()
	op.setPermanent(target, "for_sale_sold")
	h.svc.SetTargetOperability(op)

	var wg sync.WaitGroup
	counts := make([]int, 2)
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			counts[i], errs[i] = h.svc.FinalizeContractsWithoutOperableTargets(context.Background(), 100)
		}(i)
	}
	wg.Wait()

	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.Equal(t, 1, counts[0]+counts[1], "exactly one run finalizes the contract")
	require.Equal(t, entity.StatusFinalized, f5Status(t, h.svc, seller, c.ID))
	require.Equal(t, int64(100_000), h.promotionCreditBalance(t, seller),
		"allocation is released exactly once")
}

// ---------------------------------------------------------------------------
// Direct-funded remainder -> refund pending
// ---------------------------------------------------------------------------

func TestF5Sweep_DirectFundedRemainderMovesToRefundPending(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 0) // no credit: entirely direct-funded
	target := h.newTarget(t, seller)

	c, err := h.createApprovedContract(t, application.CreatePromotionInput{
		SellerID: seller, Kind: entity.KindInternal, Targets: f5Targets(target),
		BudgetRupiah: 30_000, DurationDays: 3, Nationwide: true,
	})
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, c.Status)

	billingID, _, _ := h.fundingBilling(t, c.ID)
	newlyPaid, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.True(t, newlyPaid)

	active, err := h.svc.Get(context.Background(), seller, c.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)

	// The target is permanently gone.
	_, err = h.tdb.Pool().Exec(context.Background(),
		`UPDATE for_sales SET status = 'sold' WHERE id = $1`, target)
	require.NoError(t, err)
	h.svc.SetTargetOperability(newF5RealChecker(h.tdb))

	n, err := h.svc.FinalizeContractsWithoutOperableTargets(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, 1, n)

	require.Equal(t, entity.StatusFinalized, f5Status(t, h.svc, seller, c.ID))
	require.Equal(t, int64(30_000), h.refundPendingBalance(t, seller),
		"unused direct payment becomes PROMOTION_REFUND_PENDING, never credit")
	require.Equal(t, int64(0), h.contractAllocation(t, c.ID))
}

// ---------------------------------------------------------------------------
// No Qualified Impression after target-loss finalization
// ---------------------------------------------------------------------------

func TestF5Sweep_NoQualifiedImpressionAfterFinalization(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 100_000)
	target := h.newTarget(t, seller)

	c, err := h.createApprovedContract(t, application.CreatePromotionInput{
		SellerID: seller, Kind: entity.KindInternal, Targets: f5Targets(target),
		BudgetRupiah: 30_000, DurationDays: 3, Nationwide: true,
	})
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, c.Status)

	viewer := h.newViewer(t)
	ticket, err := h.deliver.IssueTicket(context.Background(), deliveryApp.IssueTicketInput{
		ContractID: c.ID,
		TargetType: "for_sale",
		TargetID:   target,
		ViewerID:   viewer,
		Surface:    deliveryApp.SurfaceFeed,
		Placement:  deliveryApp.PlacementFeedSlot1,
	})
	require.NoError(t, err)

	op := newF5Operability()
	op.setPermanent(target, "for_sale_sold")
	h.svc.SetTargetOperability(op)

	n, err := h.svc.FinalizeContractsWithoutOperableTargets(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, 1, n)

	_, err = h.recordQVI(t, ticket.ID, viewer)
	require.Error(t, err, "an in-flight ticket must never qualify after target-loss finalization")

	var qiCount int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM promotion_qualified_impressions WHERE contract_id = $1`, c.ID).Scan(&qiCount))
	require.Equal(t, 0, qiCount)
}
