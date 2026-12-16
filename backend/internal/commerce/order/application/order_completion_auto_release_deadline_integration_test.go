//go:build integration

package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderrepoimpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	resolutionrepoimpl "github.com/hishumi/backend/internal/commerce/order/resolution/infrastructure/repository"
	escrowapp "github.com/hishumi/backend/internal/core/escrow/application"
	escrowentity "github.com/hishumi/backend/internal/core/escrow/entity"
	escrowrepoimpl "github.com/hishumi/backend/internal/core/escrow/infrastructure/repository"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	refundrepoimpl "github.com/hishumi/backend/internal/finance/refund/infrastructure/repository"
	outboxrepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

// ============================================================================
// AUTO-RELEASE DEADLINE AUTHORITY — REAL DATABASE PROOF
//
// These tests prove the financial effects, not only the returned error:
//   - rejected auto-release leaves order shipped, escrow holding, ledger empty;
//   - extended deadline is the authority even when the worker selected the
//     order using the old deadline;
//   - a genuinely due order releases exactly once.
// ============================================================================

type autoReleaseFixture struct {
	orderID  uuid.UUID
	escrowID uuid.UUID
	buyerID  uuid.UUID
	sellerID uuid.UUID
}

func seedAutoReleaseFixture(
	t *testing.T,
	tdb *testdb.TestDB,
	deadline time.Time,
	extended bool,
) autoReleaseFixture {
	t.Helper()
	ctx := context.Background()

	buyerID, sellerID := uuid.New(), uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email)
		VALUES ($1,$2,$3),($4,$5,$6)
	`, buyerID, buyerID.String(), buyerID.String()+"@auto-release.test",
		sellerID, sellerID.String(), sellerID.String()+"@auto-release.test")
	require.NoError(t, err)

	orderRepo := orderrepoimpl.NewOrderRepository()
	escrowRepo := escrowrepoimpl.NewEscrowRepository()
	order := &orderentity.Order{
		ID:                      uuid.New(),
		BuyerID:                 buyerID,
		SellerID:                sellerID,
		SourceType:              orderentity.OrderSourceForSale,
		SourceID:                uuid.New(),
		Quantity:                1,
		UnitPrice:               money.New(100_000),
		Subtotal:                money.New(100_000),
		ShippingTotal:           money.Zero(),
		CommissionPercent:       10,
		CommissionAmount:        money.New(10_000),
		ServiceFeeAmount:        money.Zero(),
		TotalPayableAmount:      money.New(100_000),
		BuyerFundedBaseAmount:   money.New(100_000),
		Status:                  orderentity.StatusShipped,
		PreparationTimeSnapshot: "1_3_days",
		AutoReleaseAt:           &deadline,
		CreatedAt:               time.Now(),
		UpdatedAt:               time.Now(),
	}
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return orderRepo.CreateOrderTx(ctx, tx, order)
	}))

	escrow, err := escrowentity.NewEscrow(order.ID, 100_000)
	require.NoError(t, err)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return escrowRepo.Create(ctx, tx, escrow)
	}))

	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO payments (
			id, user_id, payment_number, midtrans_order_id,
			gross_amount, status, reference_type, reference_id,
			expired_at, created_at, updated_at
		) VALUES (
			$1,$2,$3,$4,$5,'settlement','order',$6,NOW()+INTERVAL '1 hour',NOW(),NOW()
		)
	`, uuid.New(), buyerID, "PAY-"+uuid.New().String(), "MID-"+uuid.New().String(),
		100_000, order.ID)
	require.NoError(t, err)

	for _, account := range []struct {
		kind    string
		name    string
		balance int64
	}{
		// Settlement credits GATEWAY_CLEARING (liability balance grows); the
		// release debits the same amount back to zero.
		{"GATEWAY_CLEARING", "Gateway Clearing", 100_000},
		{"PLATFORM_REVENUE", "Platform Revenue", 0},
	} {
		_, err = tdb.Pool().Exec(ctx, `
			INSERT INTO financial_accounts (
				id, user_id, account_type, balance, currency, name, is_active, created_at, updated_at
			)
			SELECT $1, NULL, $2::varchar, $4, 'IDR', $3::varchar, true, NOW(), NOW()
			WHERE NOT EXISTS (
				SELECT 1 FROM financial_accounts
				WHERE user_id IS NULL AND account_type = $2::varchar
			)
		`, uuid.New(), account.kind, account.name, account.balance)
		require.NoError(t, err)
	}

	if extended {
		_, err = tdb.Pool().Exec(ctx, `
			UPDATE orders
			SET auto_release_at = NOW() + INTERVAL '72 hours',
			    confirmation_extension_used = true,
			    updated_at = NOW()
			WHERE id = $1
		`, order.ID)
		require.NoError(t, err)
	}

	return autoReleaseFixture{
		orderID: order.ID, escrowID: escrow.ID, buyerID: buyerID, sellerID: sellerID,
	}
}

func newAutoReleaseCompletionServiceRealDB(t *testing.T, tdb *testdb.TestDB) *OrderCompletionService {
	t.Helper()
	database := db.NewFromPool(tdb.Pool())
	escrowService := escrowapp.NewEscrowService(database, zap.NewNop())
	paymentService := NewOrderPaymentService(escrowService)
	paymentService.SetFinanceReleaseRecorder(financeapp.NewFinanceService())

	svc := NewOrderCompletionService(
		nil,
		outboxrepo.NewOutboxRepository(database),
		paymentService,
		nil,
		escrowService,
		zap.NewNop(),
	)
	// Use the real active-case guard so the integration proof exercises the
	// canonical resolution_cases table, not a test stub.
	svc.SetResolutionCaseGuard(resolutionrepoimpl.NewResolutionCaseRepository())
	svc.refundReleaseGuard = refundrepoimpl.NewRefundRepository()
	return svc
}

func assertNoReleaseEffects(t *testing.T, tdb *testdb.TestDB, fx autoReleaseFixture) {
	t.Helper()
	ctx := context.Background()

	var orderStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM orders WHERE id=$1`, fx.orderID).Scan(&orderStatus))
	assert.Equal(t, string(orderentity.StatusShipped), orderStatus, "order must stay shipped")

	var escrowStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM escrows WHERE id=$1`, fx.escrowID).Scan(&escrowStatus))
	assert.Equal(t, string(escrowentity.EscrowStatusHolding), escrowStatus, "escrow must stay holding")

	var ledgerCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1`,
		"order_release_"+fx.orderID.String()).Scan(&ledgerCount))
	assert.Zero(t, ledgerCount, "no ledger release may be posted")

	var outboxCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM outbox WHERE aggregate_id = $1 AND event_type = 'order.completed'`,
		fx.orderID).Scan(&outboxCount))
	assert.Zero(t, outboxCount, "no order.completed event may be emitted")
}

// TestCompleteDueAutoRelease_ExtensionAfterSelectionRealDB is the race
// reproduction against real persistence: the order was due under the old
// deadline, then the buyer's extension committed. Completion must not release.
func TestCompleteDueAutoRelease_ExtensionAfterSelectionRealDB(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	fx := seedAutoReleaseFixture(t, tdb, time.Now().Add(-time.Minute), true)
	svc := newAutoReleaseCompletionServiceRealDB(t, tdb)

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.CompleteDueAutoRelease(ctx, tx, fx.orderID)
	})
	var notDue *orderentity.AutoReleaseNotDueError
	require.ErrorAs(t, err, &notDue)

	assertNoReleaseEffects(t, tdb, fx)
}

// TestCompleteDueAutoRelease_BeforeDeadlineRealDB proves an order that is not
// due yet cannot release, even when completion is invoked directly.
func TestCompleteDueAutoRelease_BeforeDeadlineRealDB(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	fx := seedAutoReleaseFixture(t, tdb, time.Now().Add(time.Hour), false)
	svc := newAutoReleaseCompletionServiceRealDB(t, tdb)

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.CompleteDueAutoRelease(ctx, tx, fx.orderID)
	})
	var notDue *orderentity.AutoReleaseNotDueError
	require.ErrorAs(t, err, &notDue)

	assertNoReleaseEffects(t, tdb, fx)
}

// TestCompleteDueAutoRelease_DueWithoutExtensionRealDB proves the normal
// auto-release still works after the 5-day deadline.
func TestCompleteDueAutoRelease_DueWithoutExtensionRealDB(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	fx := seedAutoReleaseFixture(t, tdb, time.Now().Add(-time.Minute), false)
	svc := newAutoReleaseCompletionServiceRealDB(t, tdb)

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.CompleteDueAutoRelease(ctx, tx, fx.orderID)
	}))

	var orderStatus string
	var completedAt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status, completed_at FROM orders WHERE id=$1`, fx.orderID,
	).Scan(&orderStatus, &completedAt))
	assert.Equal(t, string(orderentity.StatusCompleted), orderStatus)
	require.NotNil(t, completedAt,
		"completed order must persist completed_at for the KYC accumulation marker")

	var escrowStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM escrows WHERE id=$1`, fx.escrowID).Scan(&escrowStatus))
	assert.Equal(t, string(escrowentity.EscrowStatusReleased), escrowStatus)

	var ledgerCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1`,
		"order_release_"+fx.orderID.String()).Scan(&ledgerCount))
	assert.Equal(t, 1, ledgerCount, "exactly one release ledger transaction")
}

// TestCompleteDueAutoRelease_ExtendedDeadlinePassedRealDB proves the one-time
// +3-day extension remains the authority when its new deadline has ended.
func TestCompleteDueAutoRelease_ExtendedDeadlinePassedRealDB(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	fx := seedAutoReleaseFixture(t, tdb, time.Now().Add(-time.Minute), false)
	// Simulate a completed extension whose new deadline is also in the past.
	_, err := tdb.Pool().Exec(ctx, `
		UPDATE orders
		SET auto_release_at = NOW() - INTERVAL '1 minute',
		    confirmation_extension_used = true,
		    updated_at = NOW()
		WHERE id = $1
	`, fx.orderID)
	require.NoError(t, err)

	svc := newAutoReleaseCompletionServiceRealDB(t, tdb)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.CompleteDueAutoRelease(ctx, tx, fx.orderID)
	}))

	var orderStatus string
	var completedAt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status, completed_at FROM orders WHERE id=$1`, fx.orderID,
	).Scan(&orderStatus, &completedAt))
	assert.Equal(t, string(orderentity.StatusCompleted), orderStatus)
	require.NotNil(t, completedAt,
		"completed order must persist completed_at for the KYC accumulation marker")
}

// TestCompleteDueAutoRelease_ActiveResolutionCaseRealDB proves the canonical
// resolution_cases guard still blocks a due auto-release. The guard is the real
// repository backed by the real table.
func TestCompleteDueAutoRelease_ActiveResolutionCaseRealDB(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	fx := seedAutoReleaseFixture(t, tdb, time.Now().Add(-time.Minute), false)

	// Seed the active case directly: this test is about the completion guard,
	// not the intake DTO/repository path.
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO resolution_cases (
			id, order_id, buyer_id, seller_id,
			status, settlement_status, reason_code, evidence_urls,
			requested_amount, seller_response_deadline, opened_at, updated_at
		) VALUES (
			$1, $2, $3, $4,
			'awaiting_seller', 'none', 'item_damaged', ARRAY[]::text[],
			100000, NOW() + INTERVAL '24 hours', NOW(), NOW()
		)
	`, uuid.New(), fx.orderID, fx.buyerID, fx.sellerID)
	require.NoError(t, err)

	svc := newAutoReleaseCompletionServiceRealDB(t, tdb)
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.CompleteDueAutoRelease(ctx, tx, fx.orderID)
	})
	require.ErrorIs(t, err, ErrResolutionCaseActive)

	assertNoReleaseEffects(t, tdb, fx)
}
