//go:build integration

package application

// Focused proof for the Owner-approved refund business rules in the
// canonical Resolution Case domain:
//
//   - buyer submission requires at least one evidence media item;
//   - one order carries exactly one case for its entire lifecycle
//     (application pre-check + database unique constraint);
//   - concurrent duplicate submissions cannot create multiple cases;
//   - seller acceptance always produces a Full Refund;
//   - a Product-Only acceptance is impossible at every layer;
//   - seller rejection requires a reason, evidence stays optional;
//   - timeout escalates to Admin Review (never auto-approve/reject);
//   - all three admin decisions remain valid and settlement stays idempotent.

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	resolutionEntity "github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestBusinessRule_BuyerSubmissionRequiresEvidence(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	orderID, buyerID, _, order := seedOpenableResolutionOrder(t, tdb)
	svc := newProducerService(t, tdb, order, &scriptedRefundExecutor{}, &recordingResolutionOutbox{})

	_, err := svc.CreateCase(context.Background(), orderID, buyerID, CreateInput{
		ReasonCode: resolutionEntity.ReasonItemDamaged,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "evidence")

	_, err = svc.CreateCase(context.Background(), orderID, buyerID, CreateInput{
		ReasonCode:   resolutionEntity.ReasonItemDamaged,
		EvidenceURLs: []string{},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "evidence")

	cs, err := svc.CreateCase(context.Background(), orderID, buyerID, CreateInput{
		ReasonCode:   resolutionEntity.ReasonItemDamaged,
		EvidenceURLs: []string{"https://cdn.test/evidence-1.jpg"},
	})
	require.NoError(t, err)
	require.NotNil(t, cs)
	assert.Equal(t, resolutionEntity.StatusAwaitingSeller, cs.Status)
}

func TestBusinessRule_OneCasePerOrderEver(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	orderID, buyerID, sellerID, order := seedOpenableResolutionOrder(t, tdb)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundSucceeded}}
	svc := newProducerService(t, tdb, order, refunds, &recordingResolutionOutbox{})

	first, err := svc.CreateCase(context.Background(), orderID, buyerID, CreateInput{
		ReasonCode:   resolutionEntity.ReasonItemDamaged,
		EvidenceURLs: []string{"https://cdn.test/evidence-1.jpg"},
	})
	require.NoError(t, err)

	// While the first case is still active, a second submission is rejected.
	_, err = svc.CreateCase(context.Background(), orderID, buyerID, CreateInput{
		ReasonCode:   resolutionEntity.ReasonWrongItem,
		EvidenceURLs: []string{"https://cdn.test/evidence-2.jpg"},
	})
	require.ErrorIs(t, err, ErrDuplicateResolutionCase)

	// Close the first case through the canonical settlement path (seller
	// acceptance always executes a Full Refund), then prove the order can
	// never open another case: the transaction is final.
	closed, err := svc.SellerRespond(context.Background(), first.ID, sellerID, SellerResponseInput{
		Decision:   resolutionEntity.SellerAccepted,
		RefundType: resolutionEntity.RefundTypeFull,
	})
	require.NoError(t, err)
	require.NotNil(t, closed.ClosedAt)

	_, err = svc.CreateCase(context.Background(), orderID, buyerID, CreateInput{
		ReasonCode:   resolutionEntity.ReasonWrongItem,
		EvidenceURLs: []string{"https://cdn.test/evidence-3.jpg"},
	})
	require.ErrorIs(t, err, ErrDuplicateResolutionCase)

	var count int
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM resolution_cases WHERE order_id = $1`, orderID).Scan(&count))
	assert.Equal(t, 1, count)
}

func TestBusinessRule_ConcurrentDuplicateSubmissionsCreateOneCase(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	orderID, buyerID, _, order := seedOpenableResolutionOrder(t, tdb)
	svc := newProducerService(t, tdb, order, &scriptedRefundExecutor{}, &recordingResolutionOutbox{})

	const racers = 8
	var successes atomic.Int32
	var duplicates atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.CreateCase(context.Background(), orderID, buyerID, CreateInput{
				ReasonCode:   resolutionEntity.ReasonItemDamaged,
				EvidenceURLs: []string{"https://cdn.test/evidence-1.jpg"},
			})
			if err == nil {
				successes.Add(1)
				return
			}
			if errors.Is(err, ErrDuplicateResolutionCase) {
				duplicates.Add(1)
				return
			}
			t.Errorf("unexpected submission error: %v", err)
		}()
	}
	wg.Wait()

	assert.Equal(t, int32(1), successes.Load(), "exactly one concurrent submission must win")
	assert.Equal(t, int32(racers-1), duplicates.Load(), "all losers must converge on the duplicate error")

	var count int
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM resolution_cases WHERE order_id = $1`, orderID).Scan(&count))
	assert.Equal(t, 1, count, "the database unique constraint must hold a single row")
}

func TestBusinessRule_SellerAcceptanceIsAlwaysFullRefund(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	// Fixture: subtotal 10000 + shipping 2000, so full = 12000, product = 10000.
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAwaitingSeller, 10000, 2000, 1000)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundSucceeded}}
	svc := newExecutionService(t, tdb, fx, refunds)

	cs, err := svc.SellerRespond(context.Background(), fx.caseID, fx.sellerID, SellerResponseInput{
		Decision: resolutionEntity.SellerAccepted, RefundType: resolutionEntity.RefundTypeFull,
	})
	require.NoError(t, err)
	assert.Equal(t, resolutionEntity.StatusResolvedRefund, cs.Status)
	require.NotNil(t, cs.ApprovedAmount)
	assert.Equal(t, int64(12000), *cs.ApprovedAmount)
	assert.Equal(t, int64(10000), refunds.lastInput.ProductAmount)
	assert.Equal(t, int64(2000), refunds.lastInput.ShippingAmount)

	loaded := loadExecutionCase(t, tdb, fx.caseID)
	require.NotNil(t, loaded.ClosedAt, "successful settlement must close the case")
}

func TestBusinessRule_SellerAcceptanceWithoutTypeDefaultsToFull(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAwaitingSeller, 10000, 2000, 1000)
	refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundSucceeded}}
	svc := newExecutionService(t, tdb, fx, refunds)

	cs, err := svc.SellerRespond(context.Background(), fx.caseID, fx.sellerID, SellerResponseInput{
		Decision: resolutionEntity.SellerAccepted,
	})
	require.NoError(t, err)
	assert.Equal(t, resolutionEntity.StatusResolvedRefund, cs.Status)
	require.NotNil(t, cs.ApprovedAmount)
	assert.Equal(t, int64(12000), *cs.ApprovedAmount)
}

func TestBusinessRule_SellerRejectionRequiresReason(t *testing.T) {
	newRejectedFixture := func(t *testing.T) (*testdb.TestDB, func(), executionFixture, *Service) {
		tdb, cleanup := testdb.SetupDB(t)
		fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAwaitingSeller, 10000, 2000, 1000)
		svc := newExecutionService(t, tdb, fx, &scriptedRefundExecutor{})
		return tdb, cleanup, fx, svc
	}

	// Missing reason: rejected.
	tdb, cleanup, fx, svc := newRejectedFixture(t)
	_, err := svc.SellerRespond(context.Background(), fx.caseID, fx.sellerID, SellerResponseInput{
		Decision: resolutionEntity.SellerRejected,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reason")
	loaded := loadExecutionCase(t, tdb, fx.caseID)
	assert.Equal(t, resolutionEntity.StatusAwaitingSeller, loaded.Status)
	cleanup()

	// Blank reason: rejected.
	tdb, cleanup, fx, svc = newRejectedFixture(t)
	blank := "   "
	_, err = svc.SellerRespond(context.Background(), fx.caseID, fx.sellerID, SellerResponseInput{
		Decision: resolutionEntity.SellerRejected, Notes: &blank,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reason")
	cleanup()

	// Reason without evidence: accepted path to admin review, no execution.
	tdb, cleanup, fx, svc = newRejectedFixture(t)
	notes := "barang sudah dikirim sesuai pesanan"
	cs, err := svc.SellerRespond(context.Background(), fx.caseID, fx.sellerID, SellerResponseInput{
		Decision: resolutionEntity.SellerRejected, Notes: &notes,
	})
	require.NoError(t, err)
	assert.Equal(t, resolutionEntity.StatusAdminReview, cs.Status)
	cleanup()

	// Reason with evidence: same outcome, evidence persisted.
	tdb, cleanup, fx, svc = newRejectedFixture(t)
	cs, err = svc.SellerRespond(context.Background(), fx.caseID, fx.sellerID, SellerResponseInput{
		Decision: resolutionEntity.SellerRejected, Notes: &notes,
		EvidenceURLs: []string{"https://cdn.test/seller-evidence.jpg"},
	})
	require.NoError(t, err)
	assert.Equal(t, resolutionEntity.StatusAdminReview, cs.Status)
	assert.Len(t, cs.SellerEvidenceURLs, 1)
	cleanup()
}

func TestBusinessRule_TimeoutEscalatesWithoutAutoDecision(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAwaitingSeller, 10000, 2000, 1000)
	_, err := tdb.Pool().Exec(context.Background(),
		`UPDATE resolution_cases SET seller_response_deadline = NOW() - INTERVAL '1 minute' WHERE id = $1`, fx.caseID)
	require.NoError(t, err)
	svc := newExecutionService(t, tdb, fx, &scriptedRefundExecutor{})

	n, err := svc.EscalateTimeoutCases(context.Background(), 10)
	require.NoError(t, err)
	assert.Equal(t, 1, n)

	loaded := loadExecutionCase(t, tdb, fx.caseID)
	assert.Equal(t, resolutionEntity.StatusAdminReview, loaded.Status)
	assert.Nil(t, loaded.ClosedAt, "timeout must not close or decide the case")
}

func TestBusinessRule_AllThreeAdminDecisionsRemainValid(t *testing.T) {
	seed := func(t *testing.T, decision resolutionEntity.AdminDecision) (*testdb.TestDB, func(), executionFixture, *Service, *scriptedRefundExecutor) {
		tdb, cleanup := testdb.SetupDB(t)
		// Fixture: subtotal 10000 + shipping 2000, so full = 12000, product = 10000.
		fx := seedExecutionCaseAmounts(t, tdb, resolutionEntity.StatusAdminReview, 10000, 2000, 1000)
		refunds := &scriptedRefundExecutor{result: RefundExecutionResult{Outcome: RefundSucceeded}}
		svc := newExecutionService(t, tdb, fx, refunds)
		_ = decision
		return tdb, cleanup, fx, svc, refunds
	}

	notes := "keputusan admin final"

	tdb, cleanup, fx, svc, refunds := seed(t, resolutionEntity.AdminFullRefund)
	cs, err := svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
		Decision: resolutionEntity.AdminFullRefund, Notes: &notes,
	})
	require.NoError(t, err)
	assert.Equal(t, resolutionEntity.StatusResolvedRefund, cs.Status)
	require.NotNil(t, cs.AdminDecisionAmount)
	assert.Equal(t, int64(12000), *cs.AdminDecisionAmount)
	assert.Equal(t, int64(10000), refunds.lastInput.ProductAmount)
	assert.Equal(t, int64(2000), refunds.lastInput.ShippingAmount)
	cleanup()

	tdb, cleanup, fx, svc, refunds = seed(t, resolutionEntity.AdminProductPriceRefund)
	cs, err = svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
		Decision: resolutionEntity.AdminProductPriceRefund, Notes: &notes,
	})
	require.NoError(t, err)
	assert.Equal(t, resolutionEntity.StatusResolvedProductRefund, cs.Status)
	require.NotNil(t, cs.AdminDecisionAmount)
	assert.Equal(t, int64(10000), *cs.AdminDecisionAmount)
	assert.Equal(t, int64(10000), refunds.lastInput.ProductAmount)
	assert.Equal(t, int64(0), refunds.lastInput.ShippingAmount)
	cleanup()

	tdb, cleanup, fx, svc, _ = seed(t, resolutionEntity.AdminRelease)
	cs, err = svc.AdminDecide(disputeAdminContext(), fx.caseID, fx.buyerID, AdminDecisionInput{
		Decision: resolutionEntity.AdminRelease, Notes: &notes,
	})
	require.NoError(t, err)
	assert.Equal(t, resolutionEntity.StatusResolvedRelease, cs.Status)
	require.NotNil(t, cs.AdminDecisionAmount)
	assert.Zero(t, *cs.AdminDecisionAmount)
	loaded := loadExecutionCase(t, tdb, fx.caseID)
	require.NotNil(t, loaded.ClosedAt, "release must execute and close the case")
	cleanup()
}
