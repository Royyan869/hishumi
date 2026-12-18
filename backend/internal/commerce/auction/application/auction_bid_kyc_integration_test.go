//go:build integration

package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	commercegovrepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	verificationApp "github.com/hishumi/backend/internal/governance/verification/application"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	verificationRepo "github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// ============================================================================
// BID KYC GATE — real database proof of the SHARED Buy/Bid accumulation rule
// ============================================================================

func newBidKYCService(database *db.DB) (*AuctionService, *verificationApp.VerificationService) {
	verificationService := verificationApp.NewVerificationService(
		database,
		verificationRepo.NewUserVerificationRepository(),
		nil, nil, nil,
	)
	service := NewAuctionService(
		noopAccountStatusForRevalidation{},
		nil, nil, nil, nil,
		outboxRepo.NewOutboxRepository(database),
		nil,
		auctionRoleCheckerStub{hasCapability: true},
		nil,
		zap.NewNop(),
	)
	service.SetBidderKYCGuard(verificationService)
	// BLOCK ENFORCEMENT: canonical authority, exactly as production wires it.
	wireTestBlockGuard(service)
	service.SetCommerceGovRepository(commercegovrepo.NewRepository())
	return service, verificationService
}

func seedBidKYCUser(t *testing.T, ctx context.Context, database *db.DB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := database.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())
	`, id, "fb-"+id.String(), id.String()+"@bid-kyc.test")
	require.NoError(t, err)
	return id
}

func seedBidKYCVerificationStatus(
	t *testing.T,
	ctx context.Context,
	database *db.DB,
	userID uuid.UUID,
	status string,
) {
	t.Helper()
	_, err := database.Pool().Exec(ctx, `
		INSERT INTO user_verifications (user_id, status, full_name)
		VALUES ($1, $2, 'Test KYC User')
		ON CONFLICT (user_id) DO UPDATE SET status = EXCLUDED.status, updated_at = NOW()
	`, userID, status)
	require.NoError(t, err)
}

// seedBidKYCOrder persists one order carrying the canonical buyer-funded base
// (product after discount + shipping). Completion is expressed by completed_at,
// exactly as the canonical accumulation query reads it.
func seedBidKYCOrder(
	t *testing.T,
	ctx context.Context,
	database *db.DB,
	buyerID, sellerID uuid.UUID,
	sourceType string,
	base int64,
	status string,
	completed bool,
) uuid.UUID {
	t.Helper()
	orderID := uuid.New()
	var completedAt any
	if completed {
		completedAt = time.Now().UTC()
	}
	_, err := database.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id, quantity,
			unit_price, subtotal, shipping_total, commission_percent, commission_amount,
			buyer_funded_base_amount, service_fee_amount, total_payable_amount,
			status, completed_at, payment_expires_at, seller_store_name_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone,
			created_at, updated_at
		) VALUES (
			$1,$2,$3,$4::order_source_enum,$1,1,
			$5::bigint,$5::bigint,0,0,0,
			$5::bigint,0,($5::bigint + 100000),
			$6::order_status_enum,$7,NOW()+INTERVAL '1 hour','Bid KYC Store',
			'Bid KYC Sender','0800000000','Bid KYC Recipient','0811111111',
			NOW(),NOW()
		)
	`, orderID, buyerID, sellerID, sourceType, base, status, completedAt)
	require.NoError(t, err)
	return orderID
}

func placeBidForKYC(
	t *testing.T,
	ctx context.Context,
	database *db.DB,
	service *AuctionService,
	auctionID, bidderID uuid.UUID,
	amount int64,
) error {
	t.Helper()
	return database.WithTx(ctx, func(tx db.Tx) error {
		_, err := service.PlaceBid(ctx, tx, PlaceBidInput{
			AuctionID:      auctionID,
			BidderID:       bidderID,
			Amount:         amount,
			IdempotencyKey: uuid.NewString(),
		})
		return err
	})
}

func countAuctionBids(t *testing.T, ctx context.Context, database *db.DB, auctionID uuid.UUID) int {
	t.Helper()
	var count int
	require.NoError(t, database.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM auction_bids WHERE auction_id = $1`, auctionID,
	).Scan(&count))
	return count
}

func TestBidKYCGate_RealDB_SharedAccumulationAcrossForSaleAndAuction(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	service, _ := newBidKYCService(database)
	sellerID := seedBidKYCUser(t, ctx, database)

	type seededRefund struct {
		decision       string
		gateway        string
		final, product int64
		shipping       int64
	}
	type seededOrder struct {
		sourceType string
		base       int64
		status     string
		refund     *seededRefund
	}

	seedOrderRefund := func(orderID, buyerID, sellerID uuid.UUID, r *seededRefund) {
		t.Helper()
		_, err := database.Pool().Exec(ctx, `
			INSERT INTO refunds (
				order_id, buyer_id, seller_id, reason, requested_amount, status,
				final_refund_amount, refunded_product_amount, refunded_shipping_amount,
				gateway_status, refunded_at
			) VALUES (
				$1,$2,$3,'item_damaged',$4::bigint,$5::refund_status_enum,
				$4::bigint,$6::bigint,$7::bigint,
				$8::text,NOW()
			)
		`, orderID, buyerID, sellerID, r.final, r.decision, r.product, r.shipping, r.gateway)
		require.NoError(t, err)
	}
	cases := []struct {
		name         string
		orders       []seededOrder
		proposedBid  int64
		wantRequired bool
	}{
		{
			name:         "ForSale completed 500k + bid 500k",
			orders:       []seededOrder{{sourceType: "for_sale", base: 500_000, status: "completed"}},
			proposedBid:  500_000,
			wantRequired: true,
		},
		{
			name:         "Auction completed 500k + bid 500k",
			orders:       []seededOrder{{sourceType: "auction", base: 500_000, status: "completed"}},
			proposedBid:  500_000,
			wantRequired: true,
		},
		{
			name:         "ForSale completed 700k + bid 200k stays below",
			orders:       []seededOrder{{sourceType: "for_sale", base: 700_000, status: "completed"}},
			proposedBid:  200_000,
			wantRequired: false,
		},
		{
			name:         "exactly 1M requires KYC",
			orders:       []seededOrder{{sourceType: "for_sale", base: 600_000, status: "completed"}},
			proposedBid:  400_000,
			wantRequired: true,
		},
		{
			name:         "above 1M requires KYC",
			orders:       []seededOrder{{sourceType: "for_sale", base: 600_000, status: "completed"}},
			proposedBid:  500_000,
			wantRequired: true,
		},
		{
			name:         "ForSale + Auction totals are one lifetime accumulation",
			orders:       []seededOrder{{sourceType: "for_sale", base: 300_000, status: "completed"}, {sourceType: "auction", base: 300_000, status: "completed"}},
			proposedBid:  400_000,
			wantRequired: true,
		},
		{
			name:         "full gateway-settled refund zeroes completed contribution",
			orders:       []seededOrder{{sourceType: "for_sale", base: 500_000, status: "completed", refund: &seededRefund{decision: "seller_approved", gateway: "succeeded", final: 500_000, product: 500_000}}},
			proposedBid:  500_000,
			wantRequired: false,
		},
		{
			name:         "partial gateway-settled refund reduces accumulation",
			orders:       []seededOrder{{sourceType: "for_sale", base: 600_000, status: "completed", refund: &seededRefund{decision: "seller_approved", gateway: "succeeded", final: 200_000, product: 200_000}}},
			proposedBid:  500_000,
			wantRequired: false,
		},
		{
			name:         "partial refund still requires KYC at net threshold",
			orders:       []seededOrder{{sourceType: "auction", base: 600_000, status: "completed", refund: &seededRefund{decision: "system_refunded", gateway: "succeeded", final: 100_000, product: 100_000}}},
			proposedBid:  500_000,
			wantRequired: true,
		},
		{
			name:         "pending gateway refund does not reduce accumulation",
			orders:       []seededOrder{{sourceType: "for_sale", base: 500_000, status: "completed", refund: &seededRefund{decision: "seller_approved", gateway: "pending", final: 500_000, product: 500_000}}},
			proposedBid:  500_000,
			wantRequired: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buyerID := seedBidKYCUser(t, ctx, database)
			for _, order := range tc.orders {
				orderID := seedBidKYCOrder(t, ctx, database, buyerID, sellerID, order.sourceType, order.base, order.status, true)
				if order.refund != nil {
					seedOrderRefund(orderID, buyerID, sellerID, order.refund)
				}
			}
			auctionID := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))

			err := placeBidForKYC(t, ctx, database, service, auctionID, buyerID, tc.proposedBid)
			if tc.wantRequired {
				require.ErrorIs(t, err, verificationEntity.ErrKYCRequired)
				assert.Equal(t, 0, countAuctionBids(t, ctx, database, auctionID),
					"a KYC-blocked bid must not be written")
			} else {
				require.NoError(t, err)
				assert.Equal(t, 1, countAuctionBids(t, ctx, database, auctionID))
			}
		})
	}
}

func TestBidKYCGate_RealDB_ApprovedAllowsAtThreshold(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	service, _ := newBidKYCService(database)
	sellerID := seedBidKYCUser(t, ctx, database)
	buyerID := seedBidKYCUser(t, ctx, database)

	seedBidKYCOrder(t, ctx, database, buyerID, sellerID, "for_sale", 500_000, "completed", true)
	seedBidKYCVerificationStatus(t, ctx, database, buyerID, "approved")
	auctionID := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))

	require.NoError(t, placeBidForKYC(t, ctx, database, service, auctionID, buyerID, 500_000))
	assert.Equal(t, 1, countAuctionBids(t, ctx, database, auctionID))
}

func TestBidKYCGate_RealDB_NonApprovedOrMissingFailsClosedAtThreshold(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	service, _ := newBidKYCService(database)
	sellerID := seedBidKYCUser(t, ctx, database)

	for _, status := range []string{
		"not_submitted", "pending_review", "needs_resubmission",
		"rejected", "suspended", "revoked", "under_investigation",
	} {
		t.Run(status, func(t *testing.T) {
			buyerID := seedBidKYCUser(t, ctx, database)
			seedBidKYCOrder(t, ctx, database, buyerID, sellerID, "for_sale", 500_000, "completed", true)
			seedBidKYCVerificationStatus(t, ctx, database, buyerID, status)
			auctionID := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))

			err := placeBidForKYC(t, ctx, database, service, auctionID, buyerID, 500_000)
			require.ErrorIs(t, err, verificationEntity.ErrKYCRequired, "status %s must fail closed", status)
			assert.Equal(t, 0, countAuctionBids(t, ctx, database, auctionID))
		})
	}

	t.Run("missing verification row", func(t *testing.T) {
		buyerID := seedBidKYCUser(t, ctx, database)
		seedBidKYCOrder(t, ctx, database, buyerID, sellerID, "auction", 500_000, "completed", true)
		auctionID := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))

		err := placeBidForKYC(t, ctx, database, service, auctionID, buyerID, 500_000)
		require.ErrorIs(t, err, verificationEntity.ErrKYCRequired)
		assert.Equal(t, 0, countAuctionBids(t, ctx, database, auctionID))
	})
}

// Two fresh bids are NOT completed purchases and must never be summed as
// lifetime accumulation.
func TestBidKYCGate_RealDB_UnfinishedBidsDoNotAccumulate(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	service, _ := newBidKYCService(database)
	sellerID := seedBidKYCUser(t, ctx, database)
	buyerID := seedBidKYCUser(t, ctx, database)

	first := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))
	second := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))
	third := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))

	// Two open bids of 600k each would look like 1.2M if bids were (wrongly)
	// included in the accumulation; each is independently below the threshold.
	require.NoError(t, placeBidForKYC(t, ctx, database, service, first, buyerID, 600_000))
	require.NoError(t, placeBidForKYC(t, ctx, database, service, second, buyerID, 600_000))

	// Completed accumulation is still zero, so a 900k bid stays below the
	// threshold even though the buyer's open bids total 1.2M.
	require.NoError(t, placeBidForKYC(t, ctx, database, service, third, buyerID, 900_000))

	assert.Equal(t, 1, countAuctionBids(t, ctx, database, first))
	assert.Equal(t, 1, countAuctionBids(t, ctx, database, second))
	assert.Equal(t, 1, countAuctionBids(t, ctx, database, third))
}

func TestBidKYCPreflight_RealDB_ReadOnlyAndUsesProposedBidAmount(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	service, _ := newBidKYCService(database)
	sellerID := seedBidKYCUser(t, ctx, database)
	buyerID := seedBidKYCUser(t, ctx, database)

	seedBidKYCOrder(t, ctx, database, buyerID, sellerID, "for_sale", 700_000, "completed", true)
	auctionID := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))

	evaluate := func(amount int64) bool {
		var required bool
		require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
			var err error
			required, err = service.EvaluateBidderKYC(ctx, tx, buyerID, amount)
			return err
		}))
		return required
	}

	assert.False(t, evaluate(200_000), "700k + 200k is below the threshold")
	assert.True(t, evaluate(300_000), "700k + 300k reaches the threshold")

	// Read-only: no bid row and no auction mutation.
	assert.Equal(t, 0, countAuctionBids(t, ctx, database, auctionID))
	var currentBid *int64
	require.NoError(t, database.Pool().QueryRow(ctx,
		`SELECT current_bid FROM auctions WHERE id = $1`, auctionID,
	).Scan(&currentBid))
	assert.Nil(t, currentBid, "preflight must not mutate the auction")

	// The mutation boundary must spend the backend-validated amount too: 300k
	// is refused before any bid write, 200k is accepted.
	err := placeBidForKYC(t, ctx, database, service, auctionID, buyerID, 300_000)
	require.ErrorIs(t, err, verificationEntity.ErrKYCRequired)
	assert.Equal(t, 0, countAuctionBids(t, ctx, database, auctionID))

	require.NoError(t, placeBidForKYC(t, ctx, database, service, auctionID, buyerID, 200_000))
	assert.Equal(t, 1, countAuctionBids(t, ctx, database, auctionID))
}

// A bid decision must serialize with the Buy completion gate through the shared
// per-buyer advisory lock, so it cannot read a stale pre-completion total while
// another transaction is completing a purchase for the same buyer.
func TestBidKYCGate_RealDB_SerializesWithCompletionLock(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	service, _ := newBidKYCService(database)
	sellerID := seedBidKYCUser(t, ctx, database)
	buyerID := seedBidKYCUser(t, ctx, database)

	orderID := seedBidKYCOrder(t, ctx, database, buyerID, sellerID, "for_sale", 500_000, "shipped", false)
	auctionID := seedBidTransitionFixture(t, ctx, database, sellerID, uuid.New(), time.Now().Add(time.Hour))

	tx1, err := database.Pool().Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx1.Rollback(ctx) }()

	require.NoError(t, orderApp.LockBuyerPurchaseAccumulation(ctx, tx1, buyerID))
	_, err = tx1.Exec(ctx, `
		UPDATE orders SET status = 'completed', completed_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, orderID)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() {
		done <- placeBidForKYC(t, ctx, database, service, auctionID, buyerID, 500_000)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		var waiting int
		require.NoError(t, database.Pool().QueryRow(ctx,
			`SELECT COUNT(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted`,
		).Scan(&waiting))
		if waiting > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("bid did not wait on the shared per-buyer accumulation lock")
		}
		time.Sleep(20 * time.Millisecond)
	}

	require.NoError(t, tx1.Commit(ctx))
	err = <-done
	require.ErrorIs(t, err, verificationEntity.ErrKYCRequired,
		"after the completion commits, 500k completed + 500k bid reaches the threshold")
	assert.Equal(t, 0, countAuctionBids(t, ctx, database, auctionID))
}
