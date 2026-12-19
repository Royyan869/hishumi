package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5/pgconn"
)

// proofTx counts database writes so a rejected proof can be asserted to leave
// no persisted Order/order-item/outbox rows behind.
type proofTx struct {
	happyPathTx
	execCalls int
}

func (t *proofTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	t.execCalls++
	if strings.Contains(sql, "idempotency_records") {
		return pgconn.NewCommandTag("INSERT 0 1"), nil
	}
	return t.happyPathTx.Exec(ctx, sql, args...)
}

func newBidWinProofFixture(t *testing.T) (*OrderCreationService, CreateFromAuctionInput, *happyPathOrderRepo) {
	t.Helper()
	svc, saleInput, orderRepo := newHappyPathFixtures(t)
	auction := happyPathAuction(svc)
	winnerID := saleInput.BuyerID
	winningBid := int64(100_000)
	now := time.Now()

	input := CreateFromAuctionInput{
		AuctionID:       auction.ID,
		ProductID:       auction.ProductID,
		BuyerID:         winnerID,
		AddressID:       saleInput.AddressID,
		ShippingSetupID: saleInput.ShippingSetupID,
		PricingSnapshot: saleInput.PricingSnapshot,
		AuctionFacts: &AuctionCheckoutFacts{
			AuctionID:              auction.ID,
			ProductID:              auction.ProductID,
			BuyerID:                winnerID,
			SellerID:               auction.SellerID,
			SettlementType:         orderentity.AuctionSettlementBidWin,
			EffectivePrice:         winningBid,
			ShippingResolvedAt:     &now,
			WinningBidRecordedAt:   &now,
			WinningBidProofPresent: true,
		},
		RecipientName:  saleInput.RecipientName,
		RecipientPhone: saleInput.RecipientPhone,
	}
	return svc, input, orderRepo
}

// TestCreateFromAuction_RejectsInvalidSettlementFacts proves the Order domain
// rejects malformed/missing Auction-domain facts before any Order mutation.
// The Auction-origin proof itself is owned and tested by the Auction domain.
func TestCreateFromAuction_RejectsInvalidSettlementFacts(t *testing.T) {
	tests := []struct {
		name      string
		mutate    func(*CreateFromAuctionInput)
		wantErr   error
		wantInMsg string
	}{
		{
			name:      "missing facts",
			mutate:    func(in *CreateFromAuctionInput) { in.AuctionFacts = nil },
			wantInMsg: "auction settlement facts are required",
		},
		{
			name:      "auction mismatch",
			mutate:    func(in *CreateFromAuctionInput) { in.AuctionFacts.AuctionID = uuid.New() },
			wantInMsg: "auction settlement facts mismatch",
		},
		{
			name:      "buyer mismatch",
			mutate:    func(in *CreateFromAuctionInput) { in.AuctionFacts.BuyerID = uuid.New() },
			wantInMsg: "auction settlement facts mismatch",
		},
		{
			name:      "product mismatch",
			mutate:    func(in *CreateFromAuctionInput) { in.AuctionFacts.ProductID = uuid.New() },
			wantInMsg: "auction settlement facts mismatch",
		},
		{
			name: "seller mismatch",
			mutate: func(in *CreateFromAuctionInput) {
				in.AuctionFacts.SellerID = uuid.New()
			},
			wantInMsg: "auction product or seller mismatch",
		},
		{
			name:      "missing auction seller",
			mutate:    func(in *CreateFromAuctionInput) { in.AuctionFacts.SellerID = uuid.Nil },
			wantInMsg: "seller is required",
		},
		{
			name:      "price mismatch",
			mutate:    func(in *CreateFromAuctionInput) { in.AuctionFacts.EffectivePrice = 99_000 },
			wantInMsg: "auction price mismatch",
		},
		{
			name:      "missing token snapshot",
			mutate:    func(in *CreateFromAuctionInput) { in.PricingSnapshot = nil },
			wantInMsg: "pricing_snapshot is required",
		},
		{
			name: "payment method supplied for bid-win",
			mutate: func(in *CreateFromAuctionInput) {
				code := "bank_transfer"
				in.PaymentMethodCode = &code
			},
			wantInMsg: "payment_method_code must be omitted for auction bid-win orders",
		},
		{
			name: "bid-win missing proof",
			mutate: func(in *CreateFromAuctionInput) {
				in.AuctionFacts.WinningBidRecordedAt = nil
				in.AuctionFacts.WinningBidProofPresent = false
			},
			wantInMsg: "winning bid proof",
		},
		{
			name:      "bid-win missing shipping resolution",
			mutate:    func(in *CreateFromAuctionInput) { in.AuctionFacts.ShippingResolvedAt = nil },
			wantInMsg: "shipping resolution anchor is required",
		},
		{
			name:      "unknown settlement type",
			mutate:    func(in *CreateFromAuctionInput) { in.AuctionFacts.SettlementType = "other" },
			wantInMsg: "auction settlement method mismatch",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, input, orderRepo := newBidWinProofFixture(t)
			tc.mutate(&input)

			tx := &proofTx{}
			order, err := svc.CreateFromAuction(context.Background(), tx, input)

			require.Error(t, err)
			require.Nil(t, order)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			}
			if tc.wantInMsg != "" {
				require.Contains(t, err.Error(), tc.wantInMsg)
			}
			require.Equal(t, 0, orderRepo.createOrderCalls, "rejected proof must persist no Order")
			require.Equal(t, 0, orderRepo.createOrderItemCalls, "rejected proof must persist no order item")
			require.Equal(t, 0, tx.execCalls, "rejected proof must write no outbox/audit rows")
		})
	}
}

// TestCreateFromAuction_BidWinValidWinnerWithExpiredSeller proves a valid
// bid-win obligation is not blocked by seller subscription expiry (market-entry
// authority is false). The Order transaction no longer mutates Auction state;
// that binding is done by the Auction domain command.
func TestCreateFromAuction_BidWinValidWinnerWithExpiredSeller(t *testing.T) {
	svc, input, orderRepo := newBidWinProofFixture(t)
	svc.roleChecker = checkoutFakeRoleChecker{hasCapability: false}

	tx := &proofTx{}
	order, err := svc.CreateFromAuction(context.Background(), tx, input)

	require.NoError(t, err)
	require.NotNil(t, order)
	require.Equal(t, orderentity.OrderSourceAuction, order.SourceType)
	require.Equal(t, input.AuctionID, order.SourceID)
	require.Equal(t, input.BuyerID, order.BuyerID)
	require.Equal(t, input.AuctionFacts.SellerID, order.SellerID)
	require.Equal(t, int64(100_000), order.UnitPrice.Int64())
	require.Nil(t, order.PaymentMethodCode, "bid-win order must be created unbound")
	require.Equal(t, 1, orderRepo.createOrderCalls)
	require.Equal(t, 1, orderRepo.createOrderItemCalls)
	require.WithinDuration(t,
		input.AuctionFacts.ShippingResolvedAt.Add(24*time.Hour),
		order.PaymentExpiresAt, 2*time.Second)
}

// TestCreateFromAuction_BidWinOrderAllowedForSuspendedOrBannedSeller proves a
// valid bid-win obligation remains creatable by the buyer when the seller's
// account security status is suspended or banned.
func TestCreateFromAuction_BidWinOrderAllowedForSuspendedOrBannedSeller(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status string
		err    error
	}{{name: "suspended", status: "suspended", err: auth.ErrAccountSuspended}, {name: "banned", status: "banned", err: auth.ErrAccountBanned}} {
		t.Run(tc.name, func(t *testing.T) {
			svc, input, orderRepo := newBidWinProofFixture(t)
			sellerID := input.AuctionFacts.SellerID
			svc.roleChecker = checkoutFakeRoleChecker{hasCapability: false}
			svc.accountStatusChecker = &completionAccountStatusStub{
				ensureFn: func(userID uuid.UUID) error {
					if userID == sellerID {
						return tc.err
					}
					return nil
				},
				statusFn: func(userID uuid.UUID) (string, error) {
					if userID == sellerID {
						return tc.status, nil
					}
					return "active", nil
				},
			}

			order, err := svc.CreateFromAuction(context.Background(), &proofTx{}, input)

			require.NoError(t, err)
			require.NotNil(t, order)
			require.Equal(t, orderentity.OrderSourceAuction, order.SourceType)
			require.Equal(t, input.AuctionID, order.SourceID)
			require.Equal(t, input.BuyerID, order.BuyerID)
			require.Equal(t, sellerID, order.SellerID)
			require.Equal(t, int64(100_000), order.UnitPrice.Int64())
			require.Nil(t, order.PaymentMethodCode, "bid-win order must be created unbound")
			require.Equal(t, 1, orderRepo.createOrderCalls)
			require.Equal(t, 1, orderRepo.createOrderItemCalls)
		})
	}
}

// TestCreateFromAuction_BuyNowStillRequiresMarketAuthority distinguishes a new
// buy-now sale from an existing bid-win obligation.
func TestCreateFromAuction_BuyNowStillRequiresMarketAuthority(t *testing.T) {
	svc, input, orderRepo := newBidWinProofFixture(t)
	input.AuctionFacts.SettlementType = orderentity.AuctionSettlementBuyNow
	input.PaymentMethodCode = stringPtr("bank_transfer")
	svc.roleChecker = checkoutFakeRoleChecker{hasCapability: false}

	order, err := svc.CreateFromAuction(context.Background(), &proofTx{}, input)

	require.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	require.Nil(t, order)
	require.Equal(t, 0, orderRepo.createOrderCalls)
}

type completionAccountStatusStub struct {
	ensureFn func(uuid.UUID) error
	statusFn func(uuid.UUID) (string, error)
}

func (s *completionAccountStatusStub) EnsureActive(_ context.Context, userID uuid.UUID) error {
	if s.ensureFn != nil {
		return s.ensureFn(userID)
	}
	return nil
}

func (s *completionAccountStatusStub) GetStatus(_ context.Context, userID uuid.UUID) (string, error) {
	if s.statusFn != nil {
		return s.statusFn(userID)
	}
	return "active", nil
}

func (s *completionAccountStatusStub) IsBanned(_ context.Context, userID uuid.UUID) (bool, error) {
	status, _ := s.GetStatus(context.Background(), userID)
	return status == "banned", nil
}

// TestSellerSuspendedOrBanned_CannotPerformSellerSideActions proves suspended
// and banned sellers cannot perform seller-side order fulfilment, and buyer
// completion is routed to system/resolution rather than bypassing security.
func TestSellerSuspendedOrBanned_CannotPerformSellerSideActions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status string
		err    error
	}{
		{name: "suspended", status: "suspended", err: auth.ErrAccountSuspended},
		{name: "banned", status: "banned", err: auth.ErrAccountBanned},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sellerID := uuid.New()
			buyerID := uuid.New()
			orderID := uuid.New()
			order := &orderentity.Order{
				ID:       orderID,
				BuyerID:  buyerID,
				SellerID: sellerID,
				Status:   orderentity.StatusPaid,
			}
			repo := &stubOrderRepo{
				getForUpdateFn: func(context.Context, db.Tx, uuid.UUID) (*orderentity.Order, error) {
					return order, nil
				},
			}
			checker := &completionAccountStatusStub{
				ensureFn: func(userID uuid.UUID) error {
					if userID == sellerID {
						return tc.err
					}
					return nil
				},
				statusFn: func(uuid.UUID) (string, error) { return tc.status, nil },
			}
			svc := &OrderCompletionService{
				repo:                 repo,
				ownership:            auth.NewOwnershipValidator(),
				accountStatusChecker: checker,
				idempotencyRepo:      idempotencyRepo.NewRepository(),
			}

			err := svc.MarkShipped(context.Background(), &proofTx{}, sellerID, orderID, "ship-key", stringPtr("tracking"), stringPtr("ref"), nil, nil)
			require.Error(t, err)
			require.ErrorIs(t, err, tc.err, "seller-side fulfilment must require an active account")
			require.Equal(t, 0, repo.updateStatusCalls, "denied seller action must not mutate the Order")
		})
	}
}

func TestSellerSuspendedOrBanned_BuyerCompletionRoutesToSystem(t *testing.T) {
	for _, status := range []string{"suspended", "banned", "removed"} {
		t.Run(status, func(t *testing.T) {
			sellerID := uuid.New()
			buyerID := uuid.New()
			orderID := uuid.New()
			order := &orderentity.Order{
				ID:       orderID,
				BuyerID:  buyerID,
				SellerID: sellerID,
				Status:   orderentity.StatusShipped,
			}
			repo := &stubOrderRepo{
				getForUpdateFn: func(context.Context, db.Tx, uuid.UUID) (*orderentity.Order, error) {
					return order, nil
				},
			}
			checker := &completionAccountStatusStub{
				ensureFn: func(uuid.UUID) error { return nil },
				statusFn: func(uuid.UUID) (string, error) { return status, nil },
			}
			svc := &OrderCompletionService{
				repo:                 repo,
				ownership:            auth.NewOwnershipValidator(),
				accountStatusChecker: checker,
			}

			err := svc.Complete(context.Background(), &proofTx{}, buyerID, orderID, "")

			require.Error(t, err)
			require.Contains(t, err.Error(), "seller account is not active, system must handle completion")
			require.Equal(t, 0, repo.updateStatusCalls)
		})
	}
}
