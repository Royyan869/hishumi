//go:build integration

package application

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	orderRepoImpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	verificationApp "github.com/hishumi/backend/internal/governance/verification/application"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	verificationRepo "github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// BUY KYC GATE — real database proof
// ============================================================================

func seedKYCUser(t *testing.T, ctx context.Context, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())
	`, id, "fb-"+id.String(), id.String()+"@kyc-gate.test")
	require.NoError(t, err)
	return id
}

func seedGateOrder(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	orderID, buyerID, sellerID uuid.UUID,
	base int64,
	status string,
	completed bool,
) {
	t.Helper()
	var completedAt any
	if completed {
		completedAt = time.Now().UTC()
	}
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id, quantity,
			unit_price, subtotal, shipping_total, commission_percent, commission_amount,
			buyer_funded_base_amount, service_fee_amount, total_payable_amount,
			status, completed_at, payment_expires_at, seller_store_name_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone,
			created_at, updated_at
		) VALUES (
			$1,$2,$3,'for_sale',$1,1,
			$4::bigint,$4::bigint,0,0,0,
			$4::bigint,0,($4::bigint + 100000),
			$5,$6,NOW()+INTERVAL '1 hour','KYC Gate Store',
			'KYC Sender','0800000000','KYC Recipient','0811111111',
			NOW(),NOW()
		)
	`, orderID, buyerID, sellerID, base, status, completedAt)
	require.NoError(t, err)
}

// seedSucceededRefund inserts one gateway-settled refunds row for an order:
// a buyer-owing decision plus gateway_status = 'succeeded' is the only refund
// state that reduces lifetime accumulation. finalAmount is mirrored into the
// product/shipping component split (partial vs full is expressed by the split).
func seedSucceededRefund(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	orderID, buyerID, sellerID uuid.UUID,
	decision string,
	finalAmount, productAmount, shippingAmount int64,
) {
	t.Helper()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO refunds (
			order_id, buyer_id, seller_id, reason, requested_amount, status,
			final_refund_amount, refunded_product_amount, refunded_shipping_amount,
			gateway_status, refunded_at
		) VALUES (
			$1,$2,$3,'item_damaged',$4::bigint,$5::refund_status_enum,
			$4::bigint,$6::bigint,$7::bigint,
			'succeeded',NOW()
		)
	`, orderID, buyerID, sellerID, finalAmount, decision, productAmount, shippingAmount)
	require.NoError(t, err)
}

func seedVerificationStatus(t *testing.T, ctx context.Context, tdb *testdb.TestDB, userID uuid.UUID, status string) {
	t.Helper()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO user_verifications (user_id, status, full_name)
		VALUES ($1, $2, 'Test KYC User')
		ON CONFLICT (user_id) DO UPDATE SET status = EXCLUDED.status, updated_at = NOW()
	`, userID, status)
	require.NoError(t, err)
}

func TestBuyKYCGate_RealDB_AccumulationAndCanonicalAuthority(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)
	database := db.NewFromPool(tdb.Pool())

	// Prior completed purchases: 500k clean + 600k with a gateway-settled
	// partial refund of 200k (net 400k), so net prior = 900k. A shipped order
	// (999k) has not completed and must be ignored.
	seedGateOrder(t, ctx, tdb, uuid.New(), buyerID, sellerID, 500_000, "completed", true)
	partiallyRefundedID := uuid.New()
	seedGateOrder(t, ctx, tdb, partiallyRefundedID, buyerID, sellerID, 600_000, "completed", true)
	seedSucceededRefund(t, ctx, tdb, partiallyRefundedID, buyerID, sellerID, "seller_approved", 200_000, 200_000, 0)
	seedGateOrder(t, ctx, tdb, uuid.New(), buyerID, sellerID, 999_000, "shipped", false)

	currentID := uuid.New()
	seedGateOrder(t, ctx, tdb, currentID, buyerID, sellerID, 300_000, "shipped", false)

	verificationService := verificationApp.NewVerificationService(
		database,
		verificationRepo.NewUserVerificationRepository(),
		nil, nil, nil,
	)
	svc := &OrderCompletionService{
		repo:          orderRepoImpl.NewOrderRepository(),
		buyerKYCGuard: verificationService,
	}
	order := entityOrderStub{id: currentID, buyerID: buyerID, base: 300_000}.toEntity()

	// Missing row → denied.
	require.ErrorIs(t,
		tdb.WithTx(ctx, func(tx db.Tx) error { return svc.enforcePurchaseKYC(ctx, tx, order) }),
		verificationEntity.ErrKYCRequired,
		"net prior 900k + current 300k reaches Rp1,000,000; missing KYC row must deny",
	)

	// Every non-approved lifecycle state → denied.
	for _, status := range []string{
		"not_submitted", "pending_review", "needs_resubmission",
		"rejected", "suspended", "revoked", "under_investigation",
	} {
		seedVerificationStatus(t, ctx, tdb, buyerID, status)
		err := tdb.WithTx(ctx, func(tx db.Tx) error { return svc.enforcePurchaseKYC(ctx, tx, order) })
		require.ErrorIs(t, err, verificationEntity.ErrKYCRequired, "status %s must deny", status)
	}

	// Approved → allowed.
	seedVerificationStatus(t, ctx, tdb, buyerID, "approved")
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.enforcePurchaseKYC(ctx, tx, order)
	}))
}

func TestBuyKYCGate_RealDB_BelowThresholdNeedsNoKYC(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)
	database := db.NewFromPool(tdb.Pool())

	seedGateOrder(t, ctx, tdb, uuid.New(), buyerID, sellerID, 500_000, "completed", true)
	currentID := uuid.New()
	seedGateOrder(t, ctx, tdb, currentID, buyerID, sellerID, 400_000, "shipped", false)

	verificationService := verificationApp.NewVerificationService(
		database, verificationRepo.NewUserVerificationRepository(), nil, nil, nil,
	)
	svc := &OrderCompletionService{repo: orderRepoImpl.NewOrderRepository(), buyerKYCGuard: verificationService}
	order := entityOrderStub{id: currentID, buyerID: buyerID, base: 400_000}.toEntity()

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.enforcePurchaseKYC(ctx, tx, order)
	}), "500k + 400k = 900k is below the threshold; no KYC row is required")
}

// The accumulation is the persisted canonical base (product after discount +
// shipping, platform fee excluded), never total payable or subtotal.
func TestBuyKYCGate_RealDB_CanonicalAmountComposition(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)
	database := db.NewFromPool(tdb.Pool())

	// Prior completed purchase: product after discount 700k + shipping 100k =
	// canonical base 800k. Platform fee 150k is NOT part of the base, even
	// though total payable (950k) is far larger.
	priorID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id, quantity,
			unit_price, subtotal, shipping_total, commission_percent, commission_amount,
			buyer_funded_base_amount, service_fee_amount, total_payable_amount,
			status, completed_at, payment_expires_at, seller_store_name_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone,
			created_at, updated_at
		) VALUES (
			$1,$2,$3,'for_sale',$1,1,
			700000,700000,100000,0,0,
			800000,150000,950000,
			'completed',NOW(),NOW()+INTERVAL '1 hour','KYC Gate Store',
			'KYC Sender','0800000000','KYC Recipient','0811111111',
			NOW(),NOW()
		)
	`, priorID, buyerID, sellerID)
	require.NoError(t, err)

	currentID := uuid.New()
	seedGateOrder(t, ctx, tdb, currentID, buyerID, sellerID, 100_000, "shipped", false)

	verificationService := verificationApp.NewVerificationService(
		database, verificationRepo.NewUserVerificationRepository(), nil, nil, nil,
	)
	svc := &OrderCompletionService{repo: orderRepoImpl.NewOrderRepository(), buyerKYCGuard: verificationService}
	order := entityOrderStub{id: currentID, buyerID: buyerID, base: 100_000}.toEntity()

	// 800k (canonical, shipping included, fee excluded) + 100k = 900k → allowed.
	// If the fee or total payable were used, this would wrongly cross 1M.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.enforcePurchaseKYC(ctx, tx, order)
	}))
}

func TestBuyKYCGate_RealDB_ConcurrentCompletionsCannotBypassThreshold(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)
	database := db.NewFromPool(tdb.Pool())

	orderA := uuid.New()
	orderB := uuid.New()
	seedGateOrder(t, ctx, tdb, orderA, buyerID, sellerID, 500_000, "shipped", false)
	seedGateOrder(t, ctx, tdb, orderB, buyerID, sellerID, 500_000, "shipped", false)

	verificationService := verificationApp.NewVerificationService(
		database, verificationRepo.NewUserVerificationRepository(), nil, nil, nil,
	)
	svc := &OrderCompletionService{repo: orderRepoImpl.NewOrderRepository(), buyerKYCGuard: verificationService}

	type outcome struct {
		orderID uuid.UUID
		err     error
	}
	start := make(chan struct{})
	results := make(chan outcome, 2)
	var wg sync.WaitGroup

	complete := func(orderID uuid.UUID) {
		defer wg.Done()
		order := entityOrderStub{id: orderID, buyerID: buyerID, base: 500_000}.toEntity()
		err := tdb.WithTx(ctx, func(tx db.Tx) error {
			if err := svc.enforcePurchaseKYC(ctx, tx, order); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `
				UPDATE orders SET status = 'completed', completed_at = NOW(), updated_at = NOW()
				WHERE id = $1
			`, orderID)
			return err
		})
		results <- outcome{orderID: orderID, err: err}
	}

	wg.Add(2)
	go func() { <-start; complete(orderA) }()
	go func() { <-start; complete(orderB) }()
	close(start)
	wg.Wait()
	close(results)

	var allowed, denied int
	for r := range results {
		switch {
		case r.err == nil:
			allowed++
		case errors.Is(r.err, verificationEntity.ErrKYCRequired):
			denied++
		default:
			t.Fatalf("unexpected concurrency error: %v", r.err)
		}
	}
	assert.Equal(t, 1, allowed, "exactly one 500k completion may pass without KYC")
	assert.Equal(t, 1, denied, "the second concurrent completion must be blocked at the 1M threshold")

	var completedCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM orders WHERE buyer_id = $1 AND completed_at IS NOT NULL`, buyerID,
	).Scan(&completedCount))
	assert.Equal(t, 1, completedCount, "only the first completion may commit")
}

// The current purchase amount is read from the persisted canonical order row,
// never from a client-supplied payload.
func TestBuyKYCGate_RealDB_PersistedOrderAmountIsAuthority(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := seedKYCUser(t, ctx, tdb)
	sellerID := seedKYCUser(t, ctx, tdb)
	database := db.NewFromPool(tdb.Pool())

	seedGateOrder(t, ctx, tdb, uuid.New(), buyerID, sellerID, 500_000, "completed", true)
	currentID := uuid.New()
	seedGateOrder(t, ctx, tdb, currentID, buyerID, sellerID, 400_000, "shipped", false)

	verificationService := verificationApp.NewVerificationService(
		database, verificationRepo.NewUserVerificationRepository(), nil, nil, nil,
	)
	repo := orderRepoImpl.NewOrderRepository()
	svc := &OrderCompletionService{repo: repo, buyerKYCGuard: verificationService}

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		// Load the locked order exactly as the completion lifecycle does.
		persisted, err := repo.GetForUpdate(ctx, tx, currentID)
		if err != nil {
			return err
		}
		require.Equal(t, int64(400_000), persisted.BuyerFundedBaseAmount.Int64(),
			"the completion gate must read the persisted canonical amount")
		// 500k prior + 400k persisted = 900k → below threshold, no KYC needed.
		return svc.enforcePurchaseKYC(ctx, tx, persisted)
	}))
}

// entityOrderStub keeps this integration file self-contained while still
// building the real entity.Order the gate reads.
type entityOrderStub struct {
	id, buyerID uuid.UUID
	base        int64
}

func (s entityOrderStub) toEntity() *entity.Order {
	return &entity.Order{
		ID:                    s.id,
		BuyerID:               s.buyerID,
		Status:                entity.StatusShipped,
		BuyerFundedBaseAmount: money.New(s.base),
	}
}
