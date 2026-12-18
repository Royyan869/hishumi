package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auctionentity "github.com/hishumi/backend/internal/commerce/auction/entity"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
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

func newBidWinProofFixture(t *testing.T) (
	*OrderCreationService,
	CreateFromAuctionInput,
	*happyPathOrderRepo,
	*happyPathAuctionObligationRepo,
	*happyPathPricingTokenRepo,
	*happyPathWinningBidLookup,
) {
	t.Helper()
	svc, saleInput, orderRepo := newHappyPathFixtures(t)
	auctionRepo := svc.auctionObligationRepo.(*happyPathAuctionObligationRepo)
	auction := auctionRepo.auction
	winnerID := saleInput.BuyerID
	winningBid := int64(100_000)

	auction.Status = auctionentity.StatusWaitingSettlement
	auction.SettlementMethod = auctionentity.SettlementMethodBidWin
	auction.OrderID = nil
	auction.ShippingResolvedAt = nil
	auction.CurrentWinnerID = &winnerID
	auction.CurrentBid = &winningBid
	auction.EndAt = time.Now().Add(-time.Hour)

	tokenRepo := svc.pricingTokenLookup.(*happyPathPricingTokenRepo)
	bidLookup := svc.winningBidLookup.(*happyPathWinningBidLookup)
	recordedAt := time.Now().Add(-2 * time.Hour)
	bidLookup.bid = &auctionentity.AuctionBid{
		ID:             uuid.New(),
		AuctionID:      auction.ID,
		BidderID:       winnerID,
		Amount:         winningBid,
		IdempotencyKey: uuid.NewString(),
		CreatedAt:      time.Now(),
		RecordedAt:     &recordedAt,
	}

	input := CreateFromAuctionInput{
		AuctionID:       auction.ID,
		ProductID:       auction.ProductID,
		BuyerID:         winnerID,
		AddressID:       saleInput.AddressID,
		ShippingSetupID: saleInput.ShippingSetupID,
		PricingSnapshot: saleInput.PricingSnapshot,
		RecipientName:   saleInput.RecipientName,
		RecipientPhone:  saleInput.RecipientPhone,
	}
	return svc, input, orderRepo, auctionRepo, tokenRepo, bidLookup
}

// TestCreateFromAuction_BidWinObligationProofRejectsInvalidState proves the
// application boundary rejects every invalid Auction/Bid/Pricing proof before
// any Order, order-item, outbox, or Auction mutation.
func TestCreateFromAuction_BidWinObligationProofRejectsInvalidState(t *testing.T) {
	tests := []struct {
		name      string
		mutate    func(*OrderCreationService, *CreateFromAuctionInput, *happyPathAuctionObligationRepo, *happyPathPricingTokenRepo, *happyPathWinningBidLookup)
		wantErr   error
		wantInMsg string
	}{
		{
			name: "auction not ended or buy-now available",
			mutate: func(_ *OrderCreationService, _ *CreateFromAuctionInput, auctionRepo *happyPathAuctionObligationRepo, _ *happyPathPricingTokenRepo, _ *happyPathWinningBidLookup) {
				auctionRepo.auction.Status = auctionentity.StatusActive
				auctionRepo.auction.BuyNowPrice = nil
			},
			wantInMsg: "auction is not available for checkout",
		},
		{
			name: "winner mismatch",
			mutate: func(_ *OrderCreationService, _ *CreateFromAuctionInput, auctionRepo *happyPathAuctionObligationRepo, _ *happyPathPricingTokenRepo, _ *happyPathWinningBidLookup) {
				other := uuid.New()
				auctionRepo.auction.CurrentWinnerID = &other
			},
			wantErr: auctionentity.ErrNotWinner,
		},
		{
			name: "settlement method mismatch",
			mutate: func(_ *OrderCreationService, _ *CreateFromAuctionInput, auctionRepo *happyPathAuctionObligationRepo, _ *happyPathPricingTokenRepo, _ *happyPathWinningBidLookup) {
				auctionRepo.auction.SettlementMethod = auctionentity.SettlementMethodBuyNow
			},
			wantInMsg: "settlement method mismatch",
		},
		{
			name: "bid row missing",
			mutate: func(_ *OrderCreationService, _ *CreateFromAuctionInput, _ *happyPathAuctionObligationRepo, _ *happyPathPricingTokenRepo, bidLookup *happyPathWinningBidLookup) {
				bidLookup.bid = nil
			},
			wantInMsg: "winning bid proof missing",
		},
		{
			name: "bid amount mismatch",
			mutate: func(_ *OrderCreationService, _ *CreateFromAuctionInput, _ *happyPathAuctionObligationRepo, _ *happyPathPricingTokenRepo, bidLookup *happyPathWinningBidLookup) {
				bidLookup.bid.Amount -= 1_000
			},
			wantInMsg: "winning bid proof mismatch",
		},
		{
			name: "product auction mismatch",
			mutate: func(_ *OrderCreationService, in *CreateFromAuctionInput, _ *happyPathAuctionObligationRepo, _ *happyPathPricingTokenRepo, _ *happyPathWinningBidLookup) {
				in.ProductID = uuid.New()
			},
			wantInMsg: "auction product or seller mismatch",
		},
		{
			name: "order already bound",
			mutate: func(_ *OrderCreationService, _ *CreateFromAuctionInput, auctionRepo *happyPathAuctionObligationRepo, _ *happyPathPricingTokenRepo, _ *happyPathWinningBidLookup) {
				bound := uuid.New()
				auctionRepo.auction.OrderID = &bound
			},
			wantErr: auctionentity.ErrAlreadySettled,
		},
		{
			name: "deadline passed",
			mutate: func(_ *OrderCreationService, _ *CreateFromAuctionInput, auctionRepo *happyPathAuctionObligationRepo, _ *happyPathPricingTokenRepo, _ *happyPathWinningBidLookup) {
				auctionRepo.auction.EndAt = time.Now().Add(-25 * time.Hour)
			},
			wantErr: auctionentity.ErrSettlementDeadlinePassed,
		},
		{
			name: "authoritative token price mismatch",
			mutate: func(_ *OrderCreationService, _ *CreateFromAuctionInput, _ *happyPathAuctionObligationRepo, tokenRepo *happyPathPricingTokenRepo, _ *happyPathWinningBidLookup) {
				tokenRepo.token.UnitPrice = money.New(tokenRepo.token.UnitPrice.Int64() + 5_000)
			},
			wantInMsg: "auction price mismatch",
		},
		{
			name: "caller snapshot forged",
			mutate: func(_ *OrderCreationService, in *CreateFromAuctionInput, _ *happyPathAuctionObligationRepo, _ *happyPathPricingTokenRepo, _ *happyPathWinningBidLookup) {
				copied := *in.PricingSnapshot
				copied.UnitPrice = money.New(copied.UnitPrice.Int64() - 1_000)
				in.PricingSnapshot = &copied
			},
			wantInMsg: "auction pricing snapshot does not match authoritative pricing token",
		},
		{
			name: "pricing token missing",
			mutate: func(_ *OrderCreationService, _ *CreateFromAuctionInput, _ *happyPathAuctionObligationRepo, tokenRepo *happyPathPricingTokenRepo, _ *happyPathWinningBidLookup) {
				tokenRepo.token = nil
			},
			wantInMsg: "pricing token not found",
		},
		{
			name: "payment method supplied for bid-win",
			mutate: func(_ *OrderCreationService, in *CreateFromAuctionInput, _ *happyPathAuctionObligationRepo, _ *happyPathPricingTokenRepo, _ *happyPathWinningBidLookup) {
				code := "bank_transfer"
				in.PaymentMethodCode = &code
			},
			wantInMsg: "payment_method_code must be omitted for auction bid-win orders",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, input, orderRepo, auctionRepo, tokenRepo, bidLookup := newBidWinProofFixture(t)
			tc.mutate(svc, &input, auctionRepo, tokenRepo, bidLookup)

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
			require.Equal(t, 0, auctionRepo.updateCalls, "rejected proof must not mutate the Auction")
			if tc.name != "order already bound" {
				require.Nil(t, auctionRepo.auction.OrderID, "rejected proof must not bind the Auction")
			}
		})
	}
}

// TestCreateFromAuction_BidWinProofFailsClosedWhenAuthorityUnwired proves a
// direct service caller cannot bypass obligation proof when a proof authority
// is not wired.
func TestCreateFromAuction_BidWinProofFailsClosedWhenAuthorityUnwired(t *testing.T) {
	tests := []struct {
		name      string
		mutate    func(*OrderCreationService)
		wantInMsg string
	}{
		{
			name:      "auction obligation repository",
			mutate:    func(svc *OrderCreationService) { svc.auctionObligationRepo = nil },
			wantInMsg: "auction obligation repository not configured",
		},
		{
			name:      "pricing token authority",
			mutate:    func(svc *OrderCreationService) { svc.pricingTokenLookup = nil },
			wantInMsg: "auction pricing token authority not configured",
		},
		{
			name:      "winning bid lookup",
			mutate:    func(svc *OrderCreationService) { svc.winningBidLookup = nil },
			wantInMsg: "winning bid authority not configured",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, input, orderRepo, auctionRepo, _, _ := newBidWinProofFixture(t)
			tc.mutate(svc)

			tx := &proofTx{}
			order, err := svc.CreateFromAuction(context.Background(), tx, input)

			require.Error(t, err)
			require.Contains(t, err.Error(), tc.wantInMsg)
			require.Nil(t, order)
			require.Equal(t, 0, orderRepo.createOrderCalls)
			require.Equal(t, 0, tx.execCalls)
			require.Equal(t, 0, auctionRepo.updateCalls)
		})
	}
}

// TestCreateFromAuction_BidWinValidWinnerWithExpiredSeller proves a valid
// bid-win obligation is not blocked by seller subscription expiry (market-entry
// authority is false) and binds the Order to the Auction in the same call.
func TestCreateFromAuction_BidWinValidWinnerWithExpiredSeller(t *testing.T) {
	svc, input, orderRepo, auctionRepo, _, _ := newBidWinProofFixture(t)
	// Seller subscription expired/lapsed: market-entry authority is false.
	svc.roleChecker = checkoutFakeRoleChecker{hasCapability: false}

	tx := &proofTx{}
	order, err := svc.CreateFromAuction(context.Background(), tx, input)

	require.NoError(t, err)
	require.NotNil(t, order)
	require.Equal(t, orderentity.OrderSourceAuction, order.SourceType)
	require.Equal(t, input.AuctionID, order.SourceID)
	require.Equal(t, input.BuyerID, order.BuyerID)
	require.Equal(t, auctionRepo.auction.SellerID, order.SellerID)
	require.Equal(t, int64(100_000), order.UnitPrice.Int64())
	require.Nil(t, order.PaymentMethodCode, "bid-win order must be created unbound")
	require.Equal(t, 1, orderRepo.createOrderCalls)
	require.Equal(t, 1, orderRepo.createOrderItemCalls)
	require.Equal(t, 1, auctionRepo.updateCalls)
	require.NotNil(t, auctionRepo.auction.OrderID)
	require.Equal(t, order.ID, *auctionRepo.auction.OrderID)
	require.Equal(t, auctionentity.StatusWaitingSettlement, auctionRepo.auction.Status,
		"bid-win binding keeps the auction waiting_settlement until payment settles")
	require.Equal(t, auctionentity.SettlementMethodBidWin, auctionRepo.auction.SettlementMethod)
	require.NotNil(t, auctionRepo.auction.ShippingResolvedAt)
	require.WithinDuration(t,
		auctionRepo.auction.ShippingResolvedAt.Add(24*time.Hour),
		order.PaymentExpiresAt, 2*time.Second)
}

// TestCreateFromAuction_BidWinOrderAllowedForSuspendedOrBannedSeller proves a
// valid bid-win obligation remains creatable by the buyer when the seller's
// account security status is suspended or banned. Seller account status is not
// Seller Market Authority: the winner's existing transaction obligation is not
// erased, while seller-side actions still require an active account.
func TestCreateFromAuction_BidWinOrderAllowedForSuspendedOrBannedSeller(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status string
		err    error
	}{
		{name: "suspended", status: "suspended", err: auth.ErrAccountSuspended},
		{name: "banned", status: "banned", err: auth.ErrAccountBanned},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, input, orderRepo, auctionRepo, _, _ := newBidWinProofFixture(t)
			sellerID := auctionRepo.auction.SellerID
			// Both seller market authority and account security report the
			// seller as ineligible; the winner's obligation must still settle.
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
			require.Equal(t, 1, auctionRepo.updateCalls)
			require.NotNil(t, auctionRepo.auction.OrderID)
			require.Equal(t, order.ID, *auctionRepo.auction.OrderID)
			require.Equal(t, auctionentity.StatusWaitingSettlement, auctionRepo.auction.Status)
			require.Equal(t, auctionentity.SettlementMethodBidWin, auctionRepo.auction.SettlementMethod)
		})
	}
}

// TestCreateFromAuction_BidWinDoubleSettlement_Rejected proves a second
// settlement attempt on the same Auction is rejected by the locked binding.
func TestCreateFromAuction_BidWinDoubleSettlement_Rejected(t *testing.T) {
	svc, input, orderRepo, auctionRepo, _, _ := newBidWinProofFixture(t)

	first, err := svc.CreateFromAuction(context.Background(), &proofTx{}, input)
	require.NoError(t, err)
	require.NotNil(t, first)
	require.Equal(t, 1, orderRepo.createOrderCalls)
	updatesAfterFirst := auctionRepo.updateCalls

	second, err := svc.CreateFromAuction(context.Background(), &proofTx{}, input)
	require.ErrorIs(t, err, auctionentity.ErrAlreadySettled)
	require.Nil(t, second)
	require.Equal(t, 1, orderRepo.createOrderCalls, "no second Order may be created")
	require.Equal(t, updatesAfterFirst, auctionRepo.updateCalls, "no second Auction binding may be written")
}

// TestCreateFromAuction_BuyNowStillRequiresMarketAuthority distinguishes a new
// buy-now sale from an existing bid-win obligation.
func TestCreateFromAuction_BuyNowStillRequiresMarketAuthority(t *testing.T) {
	svc, input, orderRepo, auctionRepo, _, _ := newBidWinProofFixture(t)
	auction := auctionRepo.auction
	buyNow := int64(100_000)
	auction.Status = auctionentity.StatusActive
	auction.SettlementMethod = ""
	auction.CurrentWinnerID = nil
	auction.CurrentBid = nil
	auction.BuyNowPrice = &buyNow
	input.PaymentMethodCode = stringPtr("bank_transfer")
	svc.roleChecker = checkoutFakeRoleChecker{hasCapability: false}

	order, err := svc.CreateFromAuction(context.Background(), &proofTx{}, input)

	require.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	require.Nil(t, order)
	require.Equal(t, 0, orderRepo.createOrderCalls)
	require.Equal(t, 0, auctionRepo.updateCalls)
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
