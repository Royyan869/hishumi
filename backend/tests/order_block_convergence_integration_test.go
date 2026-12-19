//go:build integration

package tests

// BLOCK CONVERGENCE — ORDER CREATION (runtime proof against real Postgres).
//
// Proves the bilateral Block invariant at the OrderCreationService mutation
// boundary (lock + check + insert in one tx) for every new-transaction branch
// of POST /api/v1/orders, plus the Owner-selected bid-win exception and
// existing-order preservation:
//
//   - for-sale checkout: no block → succeeds; block either direction → denied
//     with the stable typed denial, no order row, no stock mutation;
//   - negotiation-deal checkout with a pre-block session+token → denied;
//   - auction buy-now: no block → succeeds; block either direction → denied;
//   - auction bid-win: no block → succeeds; winning bid recorded before the
//     active block → allowed; bid at/after block start, amount mismatch, or no
//     bid → denied;
//   - direct service invocation enforces identically to the HTTP path (all
//     calls below go through the service boundary the handler calls);
//   - an order created before Block stays operable: read + buyer cancel
//     (pre-pay lifecycle mutation) succeed after Block.
//
// The canonical social repository is the authority, exactly as production
// wires it. Only identity-irrelevant gates are stubbed (account status,
// seller capability, actor resolution, profile contact).

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepoImpl "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	fpsinfra "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	commercegovrepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	negotiationApp "github.com/hishumi/backend/internal/commerce/negotiation/application"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderinfra "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	commerceShared "github.com/hishumi/backend/internal/commerce/shared"
	addressRepoImpl "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	outboxinfra "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	socialApp "github.com/hishumi/backend/internal/social/graph/application"
	socialRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

// blockOrderFixture bundles a buyer, seller, and a purchasable manual-shipping
// for-sale listing.
type blockOrderFixture struct {
	t              *testing.T
	ctx            context.Context
	tdb            *testdb.TestDB
	svc            *orderApp.OrderCreationService
	sellerID       uuid.UUID
	buyerID        uuid.UUID
	buyerAddressID uuid.UUID
	productID      uuid.UUID
	saleID         uuid.UUID
	optionID       uuid.UUID
}

func newBlockOrderService(t *testing.T) *orderApp.OrderCreationService {
	t.Helper()
	svc := newStage5OrderService()
	svc.SetProfileContactResolver(rateProfileContactResolver{})
	// BLOCK ENFORCEMENT is already wired by newStage5OrderService (canonical
	// authorities, exactly as production wires them).
	return svc
}

func setupBlockForSaleFixture(t *testing.T, qty int) *blockOrderFixture {
	t.Helper()
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	sellerID := uuid.New()
	buyerID := uuid.New()
	stage5User(t, ctx, tdb, sellerID)
	stage5User(t, ctx, tdb, buyerID)
	seedShippingRateSellerProfile(t, ctx, tdb, sellerID)

	// Seller origin (primary) + buyer destination.
	checkoutHTTPAddress(t, ctx, tdb, uuid.New(), sellerID)
	buyerAddressID := uuid.New()
	checkoutHTTPAddress(t, ctx, tdb, buyerAddressID, buyerID)

	productID, saleID := sqActiveForSale(t, ctx, tdb, sellerID, "Block Koi", qty)
	optionID := stage5Shipping(t, ctx, tdb, sellerID, productID)

	return &blockOrderFixture{
		t: t, ctx: ctx, tdb: tdb,
		svc:            newBlockOrderService(t),
		sellerID:       sellerID,
		buyerID:        buyerID,
		buyerAddressID: buyerAddressID,
		productID:      productID,
		saleID:         saleID,
		optionID:       optionID,
	}
}

func (f *blockOrderFixture) saleInput(snapshot *orderApp.PricingSnapshot) orderApp.CreateFromSaleSurfaceInput {
	return orderApp.CreateFromSaleSurfaceInput{
		ProductID:       f.productID,
		SourceType:      orderentity.OrderSourceForSale,
		SourceID:        f.saleID,
		BuyerID:         f.buyerID,
		Quantity:        1,
		AddressID:       f.buyerAddressID,
		ShippingSetupID: f.optionID,
		PricingSnapshot: snapshot,
		RecipientName:   orderRecipientName(),
		RecipientPhone:  orderRecipientPhone(),
	}
}

func (f *blockOrderFixture) createSaleOrder(snapshot *orderApp.PricingSnapshot) (*orderentity.Order, error) {
	var order *orderentity.Order
	err := f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var innerErr error
		order, innerErr = f.svc.CreateFromSaleSurface(f.ctx, tx, f.saleInput(snapshot))
		return innerErr
	})
	return order, err
}

func (f *blockOrderFixture) orderCount() int {
	f.t.Helper()
	var n int
	require.NoError(f.t, f.tdb.Pool().QueryRow(f.ctx, `SELECT COUNT(*) FROM orders`).Scan(&n))
	return n
}

func (f *blockOrderFixture) saleQuantity() int {
	f.t.Helper()
	var qty int
	require.NoError(f.t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT quantity_available FROM for_sales WHERE id = $1`, f.saleID).Scan(&qty))
	return qty
}

// insertBlockPairAt inserts a directional block row with an explicit
// created_at (nil → database now). Tests control episode timing exactly.
func insertBlockPairAt(t *testing.T, ctx context.Context, tdb *testdb.TestDB, blockerID, blockedID uuid.UUID, createdAt *time.Time) {
	t.Helper()
	if createdAt == nil {
		_, err := tdb.Pool().Exec(ctx,
			`INSERT INTO user_blocks (blocker_id, blocked_id) VALUES ($1, $2)`,
			blockerID, blockedID)
		require.NoError(t, err)
		return
	}
	_, err := tdb.Pool().Exec(ctx,
		`INSERT INTO user_blocks (blocker_id, blocked_id, created_at) VALUES ($1, $2, $3)`,
		blockerID, blockedID, *createdAt)
	require.NoError(t, err)
}

func requireBlockedDenial(t *testing.T, err error, msgAndArgs ...interface{}) {
	t.Helper()
	require.Error(t, err, msgAndArgs...)
	var blockedErr *commerceShared.BlockedByRelationshipError
	require.ErrorAs(t, err, &blockedErr, append([]interface{}{"denial must be the stable typed denial"}, msgAndArgs...)...)
	require.NotContains(t, err.Error(), "blocker", "denial internals must not leak direction")
}

// --- For-sale checkout -------------------------------------------------------

func TestOrderBlock_ForSale_NoBlock_Succeeds(t *testing.T) {
	f := setupBlockForSaleFixture(t, 2)

	snapshot := stage5Snapshot(uuid.New(), 100_000)
	stage5PricingToken(t, f.ctx, f.tdb, snapshot, f.buyerID, f.buyerAddressID, f.optionID)
	order, err := f.createSaleOrder(snapshot)
	require.NoError(t, err)
	require.NotNil(t, order)
	require.Equal(t, 1, f.orderCount())
	require.Equal(t, 1, f.saleQuantity(), "one unit must be consumed")
}

func TestOrderBlock_ForSale_SellerBlocksBuyer_Denied(t *testing.T) {
	f := setupBlockForSaleFixture(t, 2)
	insertBlockPairAt(t, f.ctx, f.tdb, f.sellerID, f.buyerID, nil)

	_, err := f.createSaleOrder(stage5Snapshot(uuid.New(), 100_000))
	requireBlockedDenial(t, err)
	require.Equal(t, 0, f.orderCount(), "denied checkout must persist no order")
	require.Equal(t, 2, f.saleQuantity(), "denied checkout must not consume stock")
}

func TestOrderBlock_ForSale_BuyerBlocksSeller_Denied(t *testing.T) {
	f := setupBlockForSaleFixture(t, 2)
	insertBlockPairAt(t, f.ctx, f.tdb, f.buyerID, f.sellerID, nil)

	_, err := f.createSaleOrder(stage5Snapshot(uuid.New(), 100_000))
	requireBlockedDenial(t, err)
	require.Equal(t, 0, f.orderCount())
	require.Equal(t, 2, f.saleQuantity())
}

func TestOrderBlock_ForSale_AuthorityUnwired_FailsClosed(t *testing.T) {
	f := setupBlockForSaleFixture(t, 2)
	f.svc.SetBlockGuard(nil)

	_, err := f.createSaleOrder(stage5Snapshot(uuid.New(), 100_000))
	require.Error(t, err)
	require.Contains(t, err.Error(), "relationship block authority not wired")
	require.Equal(t, 0, f.orderCount())
}

// --- Negotiation-deal checkout -----------------------------------------------

func TestOrderBlock_NegotiationDeal_PreBlockSession_Denied(t *testing.T) {
	f := setupBlockForSaleFixture(t, 2)

	// Negotiation must be enabled on this listing.
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `UPDATE for_sales SET negotiation_enabled = true WHERE id = $1`, f.saleID)
		return err
	}))

	// Buyer and seller negotiate BEFORE any block exists.
	roomID := sqSeedRoom(t, f.ctx, f.tdb, f.sellerID, f.buyerID)
	negSvc := negotiationApp.NewNegotiationService(
		db.NewFromPool(f.tdb.Pool()),
		fpsinfra.NewForSaleRepository(),
		outboxinfra.NewOutboxRepository(nil),
		nil,
		socialRepo.NewSocialRepository(),
		zap.NewNop(),
	)
	session, err := negSvc.StartNegotiation(f.ctx, negotiationApp.StartNegotiationRequest{
		ResourceType:           negotiationEntity.NegotiationResourceForSale,
		ForSaleID:              f.saleID,
		BuyerID:                f.buyerID,
		InitialPrice:           90_000,
		RoomID:                 roomID,
		RoomOtherParticipantID: f.sellerID,
	})
	require.NoError(t, err)
	// Seller accepts → settleable deal.
	accepted, err := negSvc.AcceptNegotiation(f.ctx, negotiationApp.AcceptNegotiationRequest{
		SessionID: session.ID, RoomID: roomID, ActorID: f.sellerID,
	})
	require.NoError(t, err)
	require.Equal(t, negotiationEntity.NegotiationStatusAccepted, accepted.Status)

	// THEN the block becomes active. The pre-block session and any pre-block
	// token grant no exemption to the new negotiation-deal order.
	insertBlockPairAt(t, f.ctx, f.tdb, f.sellerID, f.buyerID, nil)

	snapshot := stage5Snapshot(uuid.New(), 90_000)
	snapshot.NegotiationID = &session.ID
	input := f.saleInput(snapshot)
	input.NegotiationID = &session.ID
	var order *orderentity.Order
	err = f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var innerErr error
		order, innerErr = f.svc.CreateFromSaleSurface(f.ctx, tx, input)
		return innerErr
	})
	requireBlockedDenial(t, err)
	require.Nil(t, order)
	require.Equal(t, 0, f.orderCount())
}

// --- Auction buy-now / bid-win -------------------------------------------------

func blockSeedActiveBuyNowAuction(t *testing.T, ctx context.Context, tdb *testdb.TestDB, sellerID, productID uuid.UUID, buyNow int64) uuid.UUID {
	t.Helper()
	auction := auctionEntity.NewScheduled(
		sellerID, productID, 50_000, 5_000, &buyNow,
		time.Now().Add(-time.Hour), time.Now().Add(24*time.Hour),
	)
	require.NoError(t, auction.Activate())
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return auctionRepoImpl.NewAuctionRepository().CreateTx(ctx, tx, auction)
	}))
	return auction.ID
}

func blockSeedBidAt(t *testing.T, ctx context.Context, tdb *testdb.TestDB, auctionID, bidderID uuid.UUID, amount int64, createdAt time.Time) {
	t.Helper()
	// NOTE: recorded_at is intentionally omitted so the DB DEFAULT
	// (clock_timestamp(), evaluated at INSERT execution) applies. Tests that
	// need an explicit provenance value (legacy NULL, hand-set comparator
	// timestamps) use blockSeedBidAtWithProvenance instead.
	_, err := tdb.Pool().Exec(ctx,
		`INSERT INTO auction_bids (id, auction_id, bidder_id, amount, idempotency_key, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		uuid.New(), auctionID, bidderID, amount, uuid.NewString(), createdAt)
	require.NoError(t, err)
}

// blockSeedBidAtWithProvenance inserts a bid row with an EXPLICIT recorded_at
// (nil writes SQL NULL = legacy/unverifiable provenance). Production code can
// never do this — CreateTx omits the column so the DB default fires. These
// tests use it ONLY for (a) legacy-row simulation (NULL) and (b) comparator
// boundary checks, both clearly labeled at the call site.
func blockSeedBidAtWithProvenance(t *testing.T, ctx context.Context, tdb *testdb.TestDB, auctionID, bidderID uuid.UUID, amount int64, createdAt time.Time, recordedAt *time.Time) {
	t.Helper()
	_, err := tdb.Pool().Exec(ctx,
		`INSERT INTO auction_bids (id, auction_id, bidder_id, amount, idempotency_key, created_at, recorded_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		uuid.New(), auctionID, bidderID, amount, uuid.NewString(), createdAt, recordedAt)
	require.NoError(t, err)
}

// blockTestAccountStatus / blockTestRoleChecker are minimal local doubles:
// identity-irrelevant gates (account active, seller market authority) always
// pass; the Block authority under test is always the REAL social repository.
type blockTestAccountStatus struct{}

func (blockTestAccountStatus) EnsureActive(context.Context, uuid.UUID) error { return nil }
func (blockTestAccountStatus) GetStatus(context.Context, uuid.UUID) (string, error) {
	return "active", nil
}
func (blockTestAccountStatus) IsBanned(context.Context, uuid.UUID) (bool, error) { return false, nil }

type blockTestRoleChecker struct{}

var (
	_ auth.AccountStatusChecker          = blockTestAccountStatus{}
	_ auctionApp.AuctionAuthorityChecker = blockTestRoleChecker{}
)

func (blockTestRoleChecker) HasActiveSellerCapabilityTx(_ context.Context, _ db.Tx, _ uuid.UUID) (bool, error) {
	return true, nil
}
func (blockTestRoleChecker) HasSellerActiveAuctionAuthorityTx(_ context.Context, _ db.Tx, _ uuid.UUID) (bool, error) {
	return true, nil
}

// blockTestSocialService wires the REAL SocialService + canonical repository,
// exactly as production wires it. No mocks: these tests prove the real
// Block/Unblock transactions (pair lock, row mutation, episode maintenance).
func blockTestSocialService(t *testing.T, ctx context.Context, tdb *testdb.TestDB) *socialApp.SocialService {
	t.Helper()
	return socialApp.NewSocialService(
		db.NewFromPool(tdb.Pool()),
		socialRepo.NewSocialRepository(),
		outboxinfra.NewOutboxRepository(db.NewFromPool(tdb.Pool())),
	)
}

func blockViaService(t *testing.T, ctx context.Context, tdb *testdb.TestDB, blocker, blocked uuid.UUID) {
	t.Helper()
	require.NoError(t, blockTestSocialService(t, ctx, tdb).Block(ctx, blocker, blocked))
}

func unblockViaService(t *testing.T, ctx context.Context, tdb *testdb.TestDB, blocker, blocked uuid.UUID) {
	t.Helper()
	require.NoError(t, blockTestSocialService(t, ctx, tdb).Unblock(ctx, blocker, blocked))
}

func newBlockTestAuctionService(t *testing.T, ctx context.Context, tdb *testdb.TestDB) *auctionApp.AuctionService {
	t.Helper()
	database := db.NewFromPool(tdb.Pool())
	svc := auctionApp.NewAuctionService(
		blockTestAccountStatus{},
		nil, nil, nil, nil,
		outboxinfra.NewOutboxRepository(database),
		nil,
		blockTestRoleChecker{},
		nil,
		zap.NewNop(),
	)
	// BLOCK ENFORCEMENT: canonical authority, exactly as production wires it.
	// No KYC guard: test bids stay below the Rp1.000.000 global threshold, so
	// the KYC decision is computed without consulting a guard (fail-closed only
	// at/above threshold, which these tests never reach).
	svc.SetBlockGuard(socialRepo.NewSocialRepository())
	svc.SetCommerceGovRepository(commercegovrepo.NewRepository())
	return svc
}

// placeRealBid places a bid through the REAL PlaceBid service path (pair lock
// + block check + DB-generated recorded_at), in its own transaction.
func placeRealBid(t *testing.T, ctx context.Context, tdb *testdb.TestDB, svc *auctionApp.AuctionService, auctionID, bidderID uuid.UUID, amount int64) {
	t.Helper()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := svc.PlaceBid(ctx, tx, auctionApp.PlaceBidInput{
			AuctionID:      auctionID,
			BidderID:       bidderID,
			Amount:         amount,
			IdempotencyKey: "real-bid-" + uuid.New().String(),
		})
		return err
	}))
}

// blockAuctionSnapshot builds a manual-shipping pricing snapshot for tests.
func blockAuctionSnapshot(token uuid.UUID, unitPrice, shippingTotal int64) *orderApp.PricingSnapshot {
	serviceFee := int64(3_000)
	return &orderApp.PricingSnapshot{
		UnitPrice:               money.New(unitPrice),
		Subtotal:                money.New(unitPrice),
		ShippingTotal:           money.New(shippingTotal),
		CommissionPercent:       5,
		CommissionAmount:        money.New(unitPrice * 5 / 100),
		EscrowAmount:            money.New(unitPrice + shippingTotal),
		ServiceFeeAmount:        money.New(serviceFee),
		TotalPayableAmount:      money.New(unitPrice + shippingTotal + serviceFee),
		DiscountAmount:          money.New(0),
		DiscountedProductAmount: unitPrice + shippingTotal,
		ShippingSetupName:       "JNE Reguler",
		ShippingTransportType:   "train",
		TokenID:                 token,
		PaymentMethod:           orderApp.PaymentMethodInstant,
	}
}

type blockAuctionFixture struct {
	*blockOrderFixture
	auctionID uuid.UUID
}

func setupBlockBuyNowFixture(t *testing.T, buyNow int64) *blockAuctionFixture {
	t.Helper()
	f := setupBlockForSaleFixture(t, 1)
	// Auctions need their own product: a product claimed by a for-sale surface
	// cannot be reused for an auction.
	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "Block Auction Koi")
	f.productID = auctionProduct
	f.optionID = stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)
	auctionID := blockSeedActiveBuyNowAuction(t, f.ctx, f.tdb, f.sellerID, auctionProduct, buyNow)
	return &blockAuctionFixture{blockOrderFixture: f, auctionID: auctionID}
}

func (f *blockAuctionFixture) auctionInput(buyerID uuid.UUID, price int64, settlement orderentity.AuctionSettlementType) orderApp.CreateFromAuctionInput {
	// Bid-win orders are created UNBOUND (the winner picks a method at Order
	// Detail; first payment binds it). Buy-now binds the buyer-chosen method.
	var methodCode *string
	snapshot := blockAuctionSnapshot(uuid.New(), price, 15_000)
	snapshot.AuctionID = &f.auctionID
	if settlement == orderentity.AuctionSettlementBuyNow {
		code := "bank_transfer"
		methodCode = &code
		snapshot.PaymentMethod = orderApp.PaymentMethodClassForCode(code)
	}

	// Facts come from the persisted Auction row/bid exactly as the Auction
	// domain's checkout command would return them.
	var sellerID, productID uuid.UUID
	var currentBid, buyNow *int64
	var shippingResolvedAt *time.Time
	require.NoError(f.t, f.tdb.Pool().QueryRow(f.ctx, `
		SELECT seller_id, product_id, current_bid, buy_now_price, shipping_resolved_at
		FROM auctions WHERE id = $1
	`, f.auctionID).Scan(&sellerID, &productID, &currentBid, &buyNow, &shippingResolvedAt))
	effectivePrice := price
	if settlement == orderentity.AuctionSettlementBuyNow && buyNow != nil {
		effectivePrice = *buyNow
	} else if settlement == orderentity.AuctionSettlementBidWin && currentBid != nil {
		effectivePrice = *currentBid
	}
	var proofPresent bool
	var latestRecordedAt *time.Time
	var bidCount int
	require.NoError(f.t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT COUNT(*) FROM auction_bids WHERE auction_id=$1 AND bidder_id=$2`,
		f.auctionID, buyerID).Scan(&bidCount))
	if bidCount > 0 {
		proofPresent = true
		require.NoError(f.t, f.tdb.Pool().QueryRow(f.ctx, `
			SELECT recorded_at FROM auction_bids
			WHERE auction_id = $1 AND bidder_id = $2
			ORDER BY created_at DESC, id DESC LIMIT 1
		`, f.auctionID, buyerID).Scan(&latestRecordedAt))
	}
	resolvedAt := shippingResolvedAt
	if resolvedAt == nil {
		now := time.Now()
		resolvedAt = &now
	}
	return orderApp.CreateFromAuctionInput{
		AuctionID:       f.auctionID,
		ProductID:       f.productID,
		BuyerID:         buyerID,
		AddressID:       f.buyerAddressID,
		ShippingSetupID: f.optionID,
		PricingSnapshot: snapshot,
		AuctionFacts: &orderApp.AuctionCheckoutFacts{
			AuctionID:              f.auctionID,
			ProductID:              productID,
			BuyerID:                buyerID,
			SellerID:               sellerID,
			SettlementType:         settlement,
			EffectivePrice:         effectivePrice,
			ShippingResolvedAt:     resolvedAt,
			WinningBidRecordedAt:   latestRecordedAt,
			WinningBidProofPresent: proofPresent,
		},
		RecipientName:     orderRecipientName(),
		RecipientPhone:    orderRecipientPhone(),
		PaymentMethodCode: methodCode,
	}
}

func (f *blockAuctionFixture) seedAuctionToken(t *testing.T, snapshot *orderApp.PricingSnapshot) {
	t.Helper()
	stage5AuctionPricingToken(t, f.ctx, f.tdb, snapshot, f.buyerID, f.productID, f.auctionID, f.buyerAddressID, f.optionID)
}

func (f *blockAuctionFixture) createAuctionOrder(input orderApp.CreateFromAuctionInput) (*orderentity.Order, error) {
	var order *orderentity.Order
	err := f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var innerErr error
		order, innerErr = f.svc.CreateFromAuction(f.ctx, tx, input)
		return innerErr
	})
	return order, err
}

func TestOrderBlock_BuyNow_NoBlock_Succeeds(t *testing.T) {
	const buyNow = int64(150_000)
	f := setupBlockBuyNowFixture(t, buyNow)

	input := f.auctionInput(f.buyerID, buyNow, orderentity.AuctionSettlementBuyNow)
	f.seedAuctionToken(t, input.PricingSnapshot)
	order, err := f.createAuctionOrder(input)
	require.NoError(t, err)
	require.NotNil(t, order)
	require.Equal(t, 1, f.orderCount())
}

func TestOrderBlock_BuyNow_BlockedEitherDirection_Denied(t *testing.T) {
	const buyNow = int64(150_000)

	t.Run("seller blocks buyer", func(t *testing.T) {
		f := setupBlockBuyNowFixture(t, buyNow)
		insertBlockPairAt(t, f.ctx, f.tdb, f.sellerID, f.buyerID, nil)

		input := f.auctionInput(f.buyerID, buyNow, orderentity.AuctionSettlementBuyNow)
		f.seedAuctionToken(t, input.PricingSnapshot)
		_, err := f.createAuctionOrder(input)
		requireBlockedDenial(t, err)
		require.Equal(t, 0, f.orderCount())
	})

	t.Run("buyer blocks seller", func(t *testing.T) {
		f := setupBlockBuyNowFixture(t, buyNow)
		insertBlockPairAt(t, f.ctx, f.tdb, f.buyerID, f.sellerID, nil)

		input := f.auctionInput(f.buyerID, buyNow, orderentity.AuctionSettlementBuyNow)
		f.seedAuctionToken(t, input.PricingSnapshot)
		_, err := f.createAuctionOrder(input)
		requireBlockedDenial(t, err)
		require.Equal(t, 0, f.orderCount())
	})
}

// setupBlockBidWinFixture builds a waiting_settlement auction whose winner
// has NO bid row yet. Tests that need a real (trusted-provenance) bid place
// one via PlaceBid; tests that need a hand-set timestamp use
// blockSeedBidWithProvenance and say so explicitly.
func setupBlockBidWinFixture(t *testing.T, winningBid int64, bidAt time.Time) *blockAuctionFixture {
	t.Helper()
	f := setupBlockForSaleFixture(t, 1)
	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "Block BidWin Koi")
	f.productID = auctionProduct
	f.optionID = stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)
	auctionID := sqSeedWaitingSettlementAuction(t, f.ctx, f.tdb, f.sellerID, auctionProduct, f.buyerID, winningBid)
	blockSeedBidAt(t, f.ctx, f.tdb, auctionID, f.buyerID, winningBid, bidAt)
	return &blockAuctionFixture{blockOrderFixture: f, auctionID: auctionID}
}

// setupBlockBidWinRealBidFixture builds an ACTIVE auction, places a REAL bid
// through AuctionService.PlaceBid (production path: pair lock + block check +
// DB clock_timestamp() recorded_at), then settles the auction to
// waiting_settlement so bid-win checkout can run. This is the only way to
// obtain a bid with trustworthy provenance in tests.
func setupBlockBidWinRealBidFixture(t *testing.T, winningBid int64) (*blockAuctionFixture, *auctionApp.AuctionService) {
	t.Helper()
	f := setupBlockForSaleFixture(t, 1)
	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "Block RealBid Koi")
	f.productID = auctionProduct
	f.optionID = stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)
	auctionID := blockSeedActiveBuyNowAuction(t, f.ctx, f.tdb, f.sellerID, auctionProduct, winningBid*2)
	af := &blockAuctionFixture{blockOrderFixture: f, auctionID: auctionID}

	database := db.NewFromPool(f.tdb.Pool())
	roleChecker := auth.NewRoleCheckerDB(database, auctionBidRuntimeAuditLogger{})
	auctionSvc := auctionApp.NewAuctionService(
		auth.NewAccountStatusCheckerDB(database), nil, nil, nil, nil, nil, nil, roleChecker, nil, zap.NewNop(),
	)
	// BLOCK ENFORCEMENT: canonical authority, exactly as production wires it.
	auctionSvc.SetBlockGuard(socialRepo.NewSocialRepository())
	auctionSvc.SetCommerceGovRepository(commercegovrepo.NewRepository())
	return af, auctionSvc
}

// settleBlockAuctionForBidWin moves an active auction with a real winning bid
// into waiting_settlement, preserving the winner set by PlaceBid.
func settleBlockAuctionForBidWin(t *testing.T, ctx context.Context, tdb *testdb.TestDB, auctionID uuid.UUID) {
	t.Helper()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE auctions
			SET status = 'waiting_settlement',
			    end_at = NOW() - INTERVAL '1 hour',
			    updated_at = NOW()
			WHERE id = $1
		`, auctionID)
		return err
	}))
}

// episodeStartedAt reads the canonical episode row directly. Returns
// (nil, false) when no episode exists.
func episodeStartedAt(t *testing.T, ctx context.Context, tdb *testdb.TestDB, userA, userB uuid.UUID) (*time.Time, bool) {
	t.Helper()
	lo, hi := userA, userB
	if lo.String() > hi.String() {
		lo, hi = hi, lo
	}
	var startedAt *time.Time
	err := tdb.Pool().QueryRow(ctx,
		`SELECT started_at FROM block_episodes WHERE user_a = $1 AND user_b = $2`,
		lo, hi).Scan(&startedAt)
	if err != nil {
		require.Contains(t, err.Error(), "no rows in result set")
		return nil, false
	}
	return startedAt, true
}

// bidRecordedAt reads a bid's DB-generated provenance timestamp.
func bidRecordedAt(t *testing.T, ctx context.Context, tdb *testdb.TestDB, auctionID, bidderID uuid.UUID) *time.Time {
	t.Helper()
	var recordedAt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT recorded_at FROM auction_bids WHERE auction_id = $1 AND bidder_id = $2 ORDER BY created_at DESC, id DESC LIMIT 1`,
		auctionID, bidderID).Scan(&recordedAt))
	return recordedAt
}

// blockActive reports whether ANY block direction is currently active.
func blockActive(t *testing.T, ctx context.Context, tdb *testdb.TestDB, userA, userB uuid.UUID) bool {
	t.Helper()
	var exists bool
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM user_blocks WHERE (blocker_id = $1 AND blocked_id = $2) OR (blocker_id = $2 AND blocked_id = $1))`,
		userA, userB).Scan(&exists))
	return exists
}

// auctionBidRuntimeAuditLogger is defined in
// auction_bid_history_runtime_fixture_integration_test.go and reused here
// as the no-op audit logger for the canonical role checker.

func TestOrderBlock_BidWin_NoBlock_Succeeds(t *testing.T) {
	const winningBid = int64(100_000)
	f := setupBlockBidWinFixture(t, winningBid, time.Now().Add(-time.Hour))

	input := f.auctionInput(f.buyerID, winningBid, orderentity.AuctionSettlementBidWin)
	f.seedAuctionToken(t, input.PricingSnapshot)
	order, err := f.createAuctionOrder(input)
	require.NoError(t, err)
	require.NotNil(t, order)
	require.Equal(t, 1, f.orderCount())
}

// Rollback proof: after CreateFromAuction has written Order, outbox, shipping
// anchor, and Auction binding inside a real PostgreSQL transaction, forcing
// the transaction to roll back must leave zero Orders, zero auction.order.created
// outbox rows, and no Auction order_id / shipping_resolved_at binding.
func TestOrderBlock_BidWin_TransactionRollbackLeavesNoPartialState(t *testing.T) {
	const winningBid = int64(100_000)
	f := setupBlockForSaleFixture(t, 1)
	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "Rollback BidWin Koi")
	f.productID = auctionProduct
	f.optionID = stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)
	auctionID := sqSeedWaitingSettlementAuction(t, f.ctx, f.tdb, f.sellerID, auctionProduct, f.buyerID, winningBid)
	af := &blockAuctionFixture{blockOrderFixture: f, auctionID: auctionID}
	sqSeedWinningBid(t, f.ctx, f.tdb, auctionID, f.buyerID, winningBid)

	input := af.auctionInput(f.buyerID, winningBid, orderentity.AuctionSettlementBidWin)
	af.seedAuctionToken(t, input.PricingSnapshot)

	err := f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		order, innerErr := f.svc.CreateFromAuction(f.ctx, tx, input)
		if innerErr != nil {
			return innerErr
		}
		require.NotNil(t, order, "service must have created the order before the injected rollback")
		return errors.New("injected rollback after order/outbox/auction binding")
	})
	require.ErrorContains(t, err, "injected rollback after order/outbox/auction binding")

	var orderCount, outboxCount int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT COUNT(*) FROM orders WHERE source_type = 'auction' AND source_id = $1`, auctionID).Scan(&orderCount))
	require.Equal(t, 0, orderCount, "rolled-back transaction must not leave an Order")
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT COUNT(*) FROM outbox WHERE event_type = 'auction.order.created'`).Scan(&outboxCount))
	require.Equal(t, 0, outboxCount, "rolled-back transaction must not leave an auction.order.created outbox row")

	var boundOrderID *uuid.UUID
	var shippingResolvedAt *time.Time
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT order_id, shipping_resolved_at FROM auctions WHERE id = $1`, auctionID).
		Scan(&boundOrderID, &shippingResolvedAt))
	require.Nil(t, boundOrderID, "rolled-back transaction must not leave Auction order_id binding")
	require.Nil(t, shippingResolvedAt, "rolled-back transaction must not leave Auction shipping anchor")
}

// Owner-selected exception, proven end-to-end through production write paths:
// a REAL bid placed via PlaceBid (DB-generated recorded_at) BEFORE a REAL
// Block (DB-generated episode start) → checkout allowed while Block is active.
func TestOrderBlock_BidWin_PreBlockBid_Allowed(t *testing.T) {
	const winningBid = int64(100_000)
	f, auctionSvc := setupBlockBidWinRealBidFixture(t, winningBid)

	// REAL bid through the production write path.
	placeRealBid(t, f.ctx, f.tdb, auctionSvc, f.auctionID, f.buyerID, winningBid)

	recordedAt := bidRecordedAt(t, f.ctx, f.tdb, f.auctionID, f.buyerID)
	require.NotNil(t, recordedAt, "real PlaceBid must produce DB-generated recorded_at provenance")

	// Settle the auction so bid-win checkout can run (winner already set by PlaceBid).
	settleBlockAuctionForBidWin(t, f.ctx, f.tdb, f.auctionID)

	// THEN the block becomes active via the real Block service.
	blockViaService(t, f.ctx, f.tdb, f.sellerID, f.buyerID)

	episodeStart, active := episodeStartedAt(t, f.ctx, f.tdb, f.sellerID, f.buyerID)
	require.True(t, active, "episode row must exist after real Block")
	require.NotNil(t, episodeStart)
	require.True(t, recordedAt.Before(*episodeStart),
		"bid recorded before the episode began: recorded_at=%v episode_start=%v", recordedAt, episodeStart)

	input := f.auctionInput(f.buyerID, winningBid, orderentity.AuctionSettlementBidWin)
	f.seedAuctionToken(t, input.PricingSnapshot)
	order, err := f.createAuctionOrder(input)
	require.NoError(t, err, "winning bid predates the active block episode: exception must allow checkout")
	require.NotNil(t, order)
	require.Equal(t, 1, f.orderCount())
}

// Bid recorded AFTER the episode began → denied. Production PlaceBid can never
// create such a row (it denies bids while blocked), so the timestamp is
// hand-set: this tests the strict-before comparator, not provenance
// (provenance is covered by the fabrication and legacy tests below).
func TestOrderBlock_BidWin_PostBlockBid_Denied(t *testing.T) {
	const winningBid = int64(100_000)
	f := setupBlockForSaleFixture(t, 1)
	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "Block PostBid Koi")
	f.productID = auctionProduct
	f.optionID = stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)
	auctionID := sqSeedWaitingSettlementAuction(t, f.ctx, f.tdb, f.sellerID, auctionProduct, f.buyerID, winningBid)
	af := &blockAuctionFixture{blockOrderFixture: f, auctionID: auctionID}

	blockViaService(t, f.ctx, f.tdb, f.sellerID, f.buyerID)
	episodeStart, active := episodeStartedAt(t, f.ctx, f.tdb, f.sellerID, f.buyerID)
	require.True(t, active)
	require.NotNil(t, episodeStart)

	afterStart := episodeStart.Add(time.Hour)
	blockSeedBidAtWithProvenance(t, f.ctx, f.tdb, auctionID, f.buyerID, winningBid,
		afterStart, &afterStart)

	input := af.auctionInput(f.buyerID, winningBid, orderentity.AuctionSettlementBidWin)
	af.seedAuctionToken(t, input.PricingSnapshot)
	_, err := af.createAuctionOrder(input)
	requireBlockedDenial(t, err)
	require.Equal(t, 0, f.orderCount())
}

// The exception proof is authoritative: a forged winning amount never matches
// the persisted winning bid -> denied by the obligation proof.
func TestOrderBlock_BidWin_ForgedAmount_Denied(t *testing.T) {
	const winningBid = int64(100_000)
	f := setupBlockBidWinFixture(t, winningBid, time.Now().Add(-time.Hour))
	blockViaService(t, f.ctx, f.tdb, f.sellerID, f.buyerID)

	forged := f.auctionInput(f.buyerID, winningBid+5_000, orderentity.AuctionSettlementBidWin)
	f.seedAuctionToken(t, forged.PricingSnapshot)
	_, err := f.createAuctionOrder(forged)
	require.Error(t, err)
	require.Contains(t, err.Error(), "auction price mismatch")
	require.Equal(t, 0, f.orderCount())
}

// Block active but the winner has no recorded bid -> denied by the obligation
// proof (missing persisted winning-bid row).
func TestOrderBlock_BidWin_NoBidRecord_Denied(t *testing.T) {
	const winningBid = int64(100_000)
	f := setupBlockForSaleFixture(t, 1)
	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "Block BidWin NoBid Koi")
	f.productID = auctionProduct
	f.optionID = stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)
	auctionID := sqSeedWaitingSettlementAuction(t, f.ctx, f.tdb, f.sellerID, auctionProduct, f.buyerID, winningBid)
	af := &blockAuctionFixture{blockOrderFixture: f, auctionID: auctionID}
	blockViaService(t, f.ctx, f.tdb, f.sellerID, f.buyerID)

	input := af.auctionInput(f.buyerID, winningBid, orderentity.AuctionSettlementBidWin)
	af.seedAuctionToken(t, input.PricingSnapshot)
	_, err := af.createAuctionOrder(input)
	require.Error(t, err)
	require.Contains(t, err.Error(), "winning bid proof missing")
	require.Equal(t, 0, f.orderCount())
}

// Legacy bid without trustworthy provenance -> denied even though its
// app-clock timestamp predates the block. The bid row carries an explicit
// NULL recorded_at, exactly the state of every pre-correction row.
func TestOrderBlock_BidWin_LegacyBidWithoutProvenance_Denied(t *testing.T) {
	const winningBid = int64(100_000)
	f := setupBlockForSaleFixture(t, 1)
	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "Block Legacy Koi")
	f.productID = auctionProduct
	f.optionID = stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)
	auctionID := sqSeedWaitingSettlementAuction(t, f.ctx, f.tdb, f.sellerID, auctionProduct, f.buyerID, winningBid)

	// Legacy-shaped row: plausible app-clock timestamp, but NULL provenance.
	blockSeedBidAtWithProvenance(t, f.ctx, f.tdb, auctionID, f.buyerID, winningBid,
		time.Now().Add(-48*time.Hour), nil)

	blockViaService(t, f.ctx, f.tdb, f.sellerID, f.buyerID)

	af := &blockAuctionFixture{blockOrderFixture: f, auctionID: auctionID}
	input := af.auctionInput(f.buyerID, winningBid, orderentity.AuctionSettlementBidWin)
	af.seedAuctionToken(t, input.PricingSnapshot)
	_, err := af.createAuctionOrder(input)
	requireBlockedDenial(t, err, "unverifiable provenance must deny even a plausibly-old bid")
	require.Equal(t, 0, f.orderCount())
}

// A bid recorded exactly AT the episode start -> denied (strictly-before rule).
// Hand-set on both sides to construct the equality edge: this tests the
// comparator boundary, while provenance tests cover the write path.
func TestOrderBlock_BidWin_BidAtEpisodeStart_Denied(t *testing.T) {
	const winningBid = int64(100_000)
	f := setupBlockForSaleFixture(t, 1)
	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "Block Equality Koi")
	f.productID = auctionProduct
	f.optionID = stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)
	auctionID := sqSeedWaitingSettlementAuction(t, f.ctx, f.tdb, f.sellerID, auctionProduct, f.buyerID, winningBid)

	blockViaService(t, f.ctx, f.tdb, f.sellerID, f.buyerID)
	episodeStart, active := episodeStartedAt(t, f.ctx, f.tdb, f.sellerID, f.buyerID)
	require.True(t, active)
	require.NotNil(t, episodeStart)

	blockSeedBidAtWithProvenance(t, f.ctx, f.tdb, auctionID, f.buyerID, winningBid,
		*episodeStart, episodeStart)

	af := &blockAuctionFixture{blockOrderFixture: f, auctionID: auctionID}
	input := af.auctionInput(f.buyerID, winningBid, orderentity.AuctionSettlementBidWin)
	af.seedAuctionToken(t, input.PricingSnapshot)
	_, err := af.createAuctionOrder(input)
	requireBlockedDenial(t, err, "bid recorded exactly at the episode start must be denied")
	require.Equal(t, 0, f.orderCount())
}

// --- Existing-order preservation ------------------------------------------------

// An order created before Block must remain operable after Block: detail read
// and a pre-pay lifecycle mutation (buyer cancel) both succeed.
func TestOrderBlock_ExistingOrder_LifecyclePreserved(t *testing.T) {
	f := setupBlockForSaleFixture(t, 2)

	snapshot := stage5Snapshot(uuid.New(), 100_000)
	stage5PricingToken(t, f.ctx, f.tdb, snapshot, f.buyerID, f.buyerAddressID, f.optionID)
	order, err := f.createSaleOrder(snapshot)
	require.NoError(t, err)

	// THEN the block becomes active.
	insertBlockPairAt(t, f.ctx, f.tdb, f.sellerID, f.buyerID, nil)

	// Read path: order detail remains accessible to the participant.
	var repoOrder *orderentity.Order
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var innerErr error
		repoOrder, innerErr = orderinfra.NewOrderRepository().GetByID(f.ctx, tx, order.ID)
		return innerErr
	}))
	require.NotNil(t, repoOrder)
	require.Equal(t, order.ID, repoOrder.ID)

	// Lifecycle mutation: buyer cancels the pending order after Block.
	completionSvc := orderApp.NewOrderCompletionService(
		stage5AccountChecker{},
		outboxinfra.NewOutboxRepository(nil),
		orderApp.NewOrderPaymentService(nil),
		nil,
		nil,
		zap.NewNop(),
	)
	// GEO-2.2A F1 fail-closed contract: Cancel resolves the origin
	// advisory-first. Wire the real repository like production; this fixture
	// has no primary address, which yields the business-invalid outcome.
	completionSvc.SetAddressRepo(addressRepoImpl.NewAddressRepository())
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		return completionSvc.Cancel(f.ctx, tx, order.ID, "cancel-key-1", f.buyerID, "changed mind")
	}))

	var status string
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT status FROM orders WHERE id = $1`, order.ID).Scan(&status))
	require.Equal(t, "cancelled", status)
	require.Equal(t, 2, f.saleQuantity(), "cancel must restore the consumed stock")
}

// --- Concurrency ----------------------------------------------------------------

// Order-first: an order tx holding the pair lock commits before a racing
// Block; the Block waits and commits after; the order stands. The order
// mutation runs in the SAME tx that holds the lock (no nesting), exactly as
// production wires it.
func TestOrderBlock_Concurrency_OrderFirst_BlockWaits(t *testing.T) {
	f := setupBlockForSaleFixture(t, 2)
	snapshot := stage5Snapshot(uuid.New(), 100_000)
	stage5PricingToken(t, f.ctx, f.tdb, snapshot, f.buyerID, f.buyerAddressID, f.optionID)

	database := db.NewFromPool(f.tdb.Pool())
	socialSvc := socialApp.NewSocialService(database, socialRepo.NewSocialRepository(), outboxinfra.NewOutboxRepository(nil))

	lockHeld := make(chan struct{})
	orderPlaced := make(chan struct{})
	allowCommit := make(chan struct{})
	blockResult := make(chan error, 1)
	go func() {
		<-lockHeld
		blockResult <- socialSvc.Block(f.ctx, f.sellerID, f.buyerID)
	}()
	go func() {
		<-orderPlaced
		select {
		case berr := <-blockResult:
			blockResult <- berr
		case <-time.After(300 * time.Millisecond):
		}
		close(allowCommit)
	}()

	err := database.WithTx(f.ctx, func(tx db.Tx) error {
		if lerr := socialRepo.NewSocialRepository().AcquireFollowLock(f.ctx, tx, f.buyerID, f.sellerID); lerr != nil {
			return lerr
		}
		close(lockHeld)
		select {
		case berr := <-blockResult:
			require.NoError(t, berr)
			t.Fatal("Block must not complete while the order tx still holds the pair lock")
		case <-time.After(500 * time.Millisecond):
		}
		if _, perr := f.svc.CreateFromSaleSurface(f.ctx, tx, f.saleInput(snapshot)); perr != nil {
			return perr
		}
		close(orderPlaced)
		<-allowCommit
		return nil
	})
	require.NoError(t, err)
	require.NoError(t, <-blockResult, "racing Block must complete after the order tx commits")
	require.Equal(t, 1, f.orderCount(), "order committed first must stand")
}

// Block-first: a committed Block makes concurrent new orders fail.
func TestOrderBlock_Concurrency_BlockFirst_OrdersDenied(t *testing.T) {
	f := setupBlockForSaleFixture(t, 2)

	database := db.NewFromPool(f.tdb.Pool())
	socialSvc := socialApp.NewSocialService(database, socialRepo.NewSocialRepository(), outboxinfra.NewOutboxRepository(nil))
	require.NoError(t, socialSvc.Block(f.ctx, f.sellerID, f.buyerID))

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = f.createSaleOrder(stage5Snapshot(uuid.New(), 100_000))
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		requireBlockedDenial(t, err)
	}
	require.Equal(t, 0, f.orderCount())
	require.Equal(t, 2, f.saleQuantity())
}

// Bid-win checkout-first: a bid-win checkout tx holding the pair lock commits
// before a racing Block; the Block waits and commits after; the order stands.
// The checkout mutation runs in the SAME tx that holds the lock (no nesting),
// exactly as production wires it. Uses the real CreateFromAuction path with
// AuctionSettlementBidWin and a real pre-block winning bid.
func TestOrderBlock_Concurrency_BidWinCheckoutFirst_BlockWaits(t *testing.T) {
	const winningBid = int64(100_000)
	f, auctionSvc := setupBlockBidWinRealBidFixture(t, winningBid)

	// Real pre-block winning bid, then settle so bid-win checkout can run.
	placeRealBid(t, f.ctx, f.tdb, auctionSvc, f.auctionID, f.buyerID, winningBid)
	settleBlockAuctionForBidWin(t, f.ctx, f.tdb, f.auctionID)

	input := f.auctionInput(f.buyerID, winningBid, orderentity.AuctionSettlementBidWin)
	f.seedAuctionToken(t, input.PricingSnapshot)

	database := db.NewFromPool(f.tdb.Pool())
	socialSvc := blockTestSocialService(t, f.ctx, f.tdb)

	lockHeld := make(chan struct{})
	orderPlaced := make(chan struct{})
	allowCommit := make(chan struct{})
	blockResult := make(chan error, 1)
	go func() {
		<-lockHeld
		blockResult <- socialSvc.Block(f.ctx, f.sellerID, f.buyerID)
	}()
	go func() {
		<-orderPlaced
		select {
		case berr := <-blockResult:
			blockResult <- berr
		case <-time.After(300 * time.Millisecond):
		}
		close(allowCommit)
	}()

	var order *orderentity.Order
	err := database.WithTx(f.ctx, func(tx db.Tx) error {
		if lerr := socialRepo.NewSocialRepository().AcquireFollowLock(f.ctx, tx, f.buyerID, f.sellerID); lerr != nil {
			return lerr
		}
		close(lockHeld)
		select {
		case berr := <-blockResult:
			require.NoError(t, berr)
			t.Fatal("Block must not complete while the bid-win checkout tx still holds the pair lock")
		case <-time.After(500 * time.Millisecond):
		}
		var cerr error
		order, cerr = f.svc.CreateFromAuction(f.ctx, tx, input)
		if cerr != nil {
			return cerr
		}
		close(orderPlaced)
		<-allowCommit
		return nil
	})
	require.NoError(t, err)
	require.NoError(t, <-blockResult, "racing Block must complete after the checkout tx commits")
	require.NotNil(t, order)
	require.Equal(t, 1, f.orderCount(), "bid-win order committed first must stand")
}

// Block-first: a committed Block makes concurrent bid-win checkout attempts
// fail. The auction has a matching winning-bid row whose DB provenance falls
// AFTER the block episode started: the obligation proof passes, but the
// Block exception requires strictly-before provenance and therefore denies
// every attempt.
func TestOrderBlock_Concurrency_BlockFirst_BidWinCheckoutDenied(t *testing.T) {
	const winningBid = int64(100_000)
	f := setupBlockForSaleFixture(t, 1)
	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "Block BidWin Race Koi")
	f.productID = auctionProduct
	f.optionID = stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)
	auctionID := sqSeedWaitingSettlementAuction(t, f.ctx, f.tdb, f.sellerID, auctionProduct, f.buyerID, winningBid)
	af := &blockAuctionFixture{blockOrderFixture: f, auctionID: auctionID}

	blockViaService(t, f.ctx, f.tdb, f.sellerID, f.buyerID)
	episodeStart, active := episodeStartedAt(t, f.ctx, f.tdb, f.sellerID, f.buyerID)
	require.True(t, active)
	require.NotNil(t, episodeStart)
	afterStart := episodeStart.Add(time.Hour)
	blockSeedBidAtWithProvenance(t, f.ctx, f.tdb, auctionID, f.buyerID, winningBid, afterStart, &afterStart)

	input := af.auctionInput(f.buyerID, winningBid, orderentity.AuctionSettlementBidWin)
	af.seedAuctionToken(t, input.PricingSnapshot)
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = af.createAuctionOrder(input)
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		requireBlockedDenial(t, err)
	}
	require.Equal(t, 0, f.orderCount())
}
