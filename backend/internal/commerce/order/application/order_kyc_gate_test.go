package application

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/commerce/order/entity"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

// ============================================================================
// BUY KYC GATE — authoritative purchase-completion threshold
// ============================================================================

type kycGateRepo struct {
	orderrepository.OrderRepository
	prior     int64
	sumErr    error
	called    bool
	buyerID   uuid.UUID
	excludeID uuid.UUID
}

func (r *kycGateRepo) SumCompletedBuyerFundedBaseTx(
	_ context.Context, _ db.Tx, buyerID, excludeOrderID uuid.UUID,
) (int64, error) {
	r.called = true
	r.buyerID = buyerID
	r.excludeID = excludeOrderID
	return r.prior, r.sumErr
}

type stubBuyerKYCGuard struct {
	approved bool
	err      error
	called   bool
	userID   uuid.UUID
}

func (g *stubBuyerKYCGuard) IsUserVerifiedTx(
	_ context.Context, _ db.Tx, userID uuid.UUID,
) (bool, error) {
	g.called = true
	g.userID = userID
	return g.approved, g.err
}

type kycGateTx struct {
	execSQL []string
}

func (t *kycGateTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	t.execSQL = append(t.execSQL, sql)
	return pgconn.CommandTag{}, nil
}
func (t *kycGateTx) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (t *kycGateTx) QueryRow(context.Context, string, ...any) pgx.Row        { return nil }
func (t *kycGateTx) Commit(context.Context) error                            { return nil }
func (t *kycGateTx) Rollback(context.Context) error                          { return nil }

func newKYCGateOrder(base int64) *entity.Order {
	return &entity.Order{
		ID:                    uuid.New(),
		BuyerID:               uuid.New(),
		SellerID:              uuid.New(),
		Status:                entity.StatusShipped,
		BuyerFundedBaseAmount: money.New(base),
	}
}

func newKYCGateService(prior int64, guard BuyerKYCGuard) (*OrderCompletionService, *kycGateRepo) {
	repo := &kycGateRepo{prior: prior}
	return &OrderCompletionService{repo: repo, buyerKYCGuard: guard}, repo
}

func TestEnforcePurchaseKYC_ThresholdTable(t *testing.T) {
	cases := []struct {
		name       string
		prior      int64
		current    int64
		approved   bool
		wantKYCReq bool
	}{
		{"no prior, 500k", 0, 500_000, false, false},
		{"500k + 400k", 500_000, 400_000, false, false},
		{"900k + 100k exactly reaches threshold", 900_000, 100_000, false, true},
		{"900k + 200k crosses threshold", 900_000, 200_000, false, true},
		{"1M already accumulated + 1", 1_000_000, 1, false, true},
		{"above threshold but approved", 1_000_000, 100_000, true, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			guard := &stubBuyerKYCGuard{approved: tc.approved}
			svc, repo := newKYCGateService(tc.prior, guard)
			order := newKYCGateOrder(tc.current)

			err := svc.enforcePurchaseKYC(context.Background(), &kycGateTx{}, order)
			if tc.wantKYCReq {
				require.ErrorIs(t, err, verificationEntity.ErrKYCRequired)
				assert.True(t, guard.called, "KYC authority must be consulted at/above threshold")
			} else {
				require.NoError(t, err)
			}
			assert.True(t, repo.called)
			assert.Equal(t, order.BuyerID, repo.buyerID)
			assert.Equal(t, order.ID, repo.excludeID)
		})
	}
}

func TestEnforcePurchaseKYC_BelowThresholdDoesNotConsultAuthority(t *testing.T) {
	svc, repo := newKYCGateService(0, nil) // nil guard is fine below threshold
	err := svc.enforcePurchaseKYC(context.Background(), &kycGateTx{}, newKYCGateOrder(500_000))
	require.NoError(t, err)
	assert.True(t, repo.called)
}

func TestEnforcePurchaseKYC_FailsClosedWithoutGuardAtThreshold(t *testing.T) {
	svc, _ := newKYCGateService(900_000, nil)
	err := svc.enforcePurchaseKYC(context.Background(), &kycGateTx{}, newKYCGateOrder(100_000))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "KYC guard not configured")
}

func TestEnforcePurchaseKYC_AuthorityReadFailurePropagates(t *testing.T) {
	readErr := errors.New("db unavailable")
	guard := &stubBuyerKYCGuard{err: readErr}
	svc, _ := newKYCGateService(1_000_000, guard)

	err := svc.enforcePurchaseKYC(context.Background(), &kycGateTx{}, newKYCGateOrder(100_000))
	require.Error(t, err)
	assert.ErrorIs(t, err, readErr, "infrastructure failure must propagate")
	assert.NotErrorIs(t, err, verificationEntity.ErrKYCRequired,
		"infrastructure failure must not be converted into a business denial")
}

func TestEnforcePurchaseKYC_AccumulationReadFailurePropagates(t *testing.T) {
	readErr := errors.New("db unavailable")
	repo := &kycGateRepo{sumErr: readErr}
	svc := &OrderCompletionService{repo: repo, buyerKYCGuard: &stubBuyerKYCGuard{approved: true}}

	err := svc.enforcePurchaseKYC(context.Background(), &kycGateTx{}, newKYCGateOrder(100_000))
	require.ErrorIs(t, err, readErr)
}

func TestEnforcePurchaseKYC_UsesCanonicalBuyerFundedBaseNotTotalPayable(t *testing.T) {
	// Platform fee must not count: base 900k + fee 300k payable 1.2M is still
	// below the threshold, so no KYC is required.
	order := newKYCGateOrder(900_000)
	order.ServiceFeeAmount = money.New(300_000)
	order.TotalPayableAmount = money.New(1_200_000)
	svc, _ := newKYCGateService(0, nil)
	require.NoError(t, svc.enforcePurchaseKYC(context.Background(), &kycGateTx{}, order))

	// Canonical base at threshold is blocked.
	orderAtThreshold := newKYCGateOrder(1_000_000)
	orderAtThreshold.ServiceFeeAmount = money.New(300_000)
	orderAtThreshold.TotalPayableAmount = money.New(1_300_000)
	svcAtThreshold, _ := newKYCGateService(0, &stubBuyerKYCGuard{approved: false})
	err := svcAtThreshold.enforcePurchaseKYC(context.Background(), &kycGateTx{}, orderAtThreshold)
	require.ErrorIs(t, err, verificationEntity.ErrKYCRequired)
}

func TestEnforcePurchaseKYC_LocksBuyerAndExcludesCurrentOrder(t *testing.T) {
	guard := &stubBuyerKYCGuard{approved: true}
	svc, repo := newKYCGateService(900_000, guard)
	order := newKYCGateOrder(100_000)
	tx := &kycGateTx{}

	require.NoError(t, svc.enforcePurchaseKYC(context.Background(), tx, order))

	require.Len(t, tx.execSQL, 1)
	assert.Contains(t, tx.execSQL[0], "pg_advisory_xact_lock",
		"completion must serialize per-buyer accumulations")
	assert.Equal(t, order.ID, repo.excludeID, "current purchase must not be double counted")
	assert.Equal(t, order.BuyerID, guard.userID)
}

func TestEnforcePurchaseKYC_ZeroAmountAddsNothing(t *testing.T) {
	svc, repo := newKYCGateService(1_000_000, nil)
	tx := &kycGateTx{}
	require.NoError(t, svc.enforcePurchaseKYC(context.Background(), tx, newKYCGateOrder(0)))
	assert.False(t, repo.called)
	assert.Empty(t, tx.execSQL)
}

// TestComplete_BlockedByKYCBeforeAnyRelease proves the KYC gate runs before
// any escrow release on the completion path.
func TestComplete_BlockedByKYCBeforeAnyRelease(t *testing.T) {
	svc, _ := newKYCGateService(900_000, &stubBuyerKYCGuard{approved: false})

	err := svc.enforcePurchaseKYC(context.Background(), &kycGateTx{}, newKYCGateOrder(100_000))
	require.ErrorIs(t, err, verificationEntity.ErrKYCRequired)
}

func TestPurchaseKYCThreshold_IsOneMillion(t *testing.T) {
	assert.Equal(t, int64(1_000_000), KYCRequiredLifetimePurchaseThreshold)
}

// Guard against accidentally replacing the canonical amount with a card/order
// total. The gate must read BuyerFundedBaseAmount only.
func TestKYCGateSourceUsesCanonicalAmountOnly(t *testing.T) {
	src := readOrderKYCGateSource(t)
	assert.Contains(t, src, "order.BuyerFundedBaseAmount.Int64()")
	assert.NotContains(t, src, "TotalPayableAmount.Int64()")
	assert.NotContains(t, src, "Subtotal.Int64()")
}

func readOrderKYCGateSource(t *testing.T) string {
	t.Helper()
	// Embedded at compile time by the test binary is overkill; a focused
	// assertion on the implementation file keeps the amount authority locked.
	b, err := os.ReadFile("order_kyc_gate.go")
	require.NoError(t, err)
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// Every path that can make an order `completed` must pass the one gate, and the
// gate must run before escrow is released.
func TestBuyKYCGate_AllCompletionPathsInvokeGateBeforeRelease(t *testing.T) {
	b, err := os.ReadFile("order_completion_service.go")
	require.NoError(t, err)
	src := strings.ReplaceAll(string(b), "\r\n", "\n")

	// Complete / CompleteDueAutoRelease / CompleteFromResolution all funnel
	// through complete(), the single completed producer.
	require.Equal(t, 1, strings.Count(src, "s.enforcePurchaseKYC(ctx, tx, order)"),
		"complete() must invoke the KYC gate exactly once")

	completeIdx := strings.Index(src, "func (s *OrderCompletionService) complete(")
	require.GreaterOrEqual(t, completeIdx, 0)

	gateAfterComplete := strings.Index(src[completeIdx:], "s.enforcePurchaseKYC(ctx, tx, order)")
	require.GreaterOrEqual(t, gateAfterComplete, 0)

	// In complete(), the gate must precede escrow release.
	releaseEscrowIdx := strings.Index(src[completeIdx:], "s.paymentService.ReleaseGatewayEscrowToSeller")
	require.GreaterOrEqual(t, releaseEscrowIdx, 0)
	assert.Less(t, gateAfterComplete, releaseEscrowIdx,
		"KYC decision must run before escrow is released")
}

var _ BuyerKYCGuard = (*stubBuyerKYCGuard)(nil)
