//go:build integration

package tests

import (
	"context"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepoImpl "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	forsaleRepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderRepo "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	productInfraRepo "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	shippingQuoteApp "github.com/hishumi/backend/internal/commerce/shipping/quote/application"
	shippingQuoteEntity "github.com/hishumi/backend/internal/commerce/shipping/quote/entity"
	shippingQuoteRepo "github.com/hishumi/backend/internal/commerce/shipping/quote/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatInfraRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	platformconfigRepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/geography"
	outboxrepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	pricingtokenApp "github.com/hishumi/backend/internal/pricing/token/application"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/rate"
	"github.com/hishumi/backend/pkg/testdb"
)

// ============================================================================
// AUCTION SHIPPING QUOTE — REAL END-TO-END FLOW
//
// OWNER DECISION: auction shipping quotes ARE supported from Chat, following
// the For Sale flow where possible while honoring auction-specific conditions
// (auction must be in waiting_settlement, seller is a participant, and the
// buyer is the auction WINNER — all enforced by the canonical Commerce
// authority, not re-implemented here).
//
// Proves, with the real application services against real Postgres:
//   seller (Chat) -> CreateShippingQuote (auction context) -> atomic quote +
//   conversation message -> winner previews (GenerateForAuction) -> winner
//   checks out (CreateFromAuction) -> ConsumeQuoteForCheckout -> order + USED.
//   plus: wrong buyer (auction winner gate), wrong conversation, expired, reuse.
// ============================================================================

type sqRoomGetterAdapter struct{ repo chatRepo.Repository }

func (a sqRoomGetterAdapter) GetRoomByID(ctx context.Context, tx db.Tx, roomID uuid.UUID) (*chatEntity.ChatRoom, error) {
	return a.repo.GetRoomByID(ctx, tx, roomID)
}
func (a sqRoomGetterAdapter) GetRoomByIDForUpdate(ctx context.Context, tx db.Tx, roomID uuid.UUID) (*chatEntity.ChatRoom, error) {
	return a.repo.GetRoomByIDForUpdate(ctx, tx, roomID)
}

type sqNoopOutbox struct{}

func (sqNoopOutbox) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error { return nil }

func sqSeedAuctionProduct(t *testing.T, ctx context.Context, tdb *testdb.TestDB, sellerID uuid.UUID, title string) uuid.UUID {
	t.Helper()
	custom := "Kohaku"
	product := &productEntity.Product{
		Gender:          strPtrLive("unknown"),
		SellerID:        sellerID,
		Title:           title,
		Description:     "desc",
		VarietyCustom:   &custom,
		PreparationTime: "1_3_days",
	}
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return productInfraRepo.NewProductRepository().Create(ctx, tx, product)
	}))
	return product.ID
}

func sqSeedWaitingSettlementAuction(
	t *testing.T, ctx context.Context, tdb *testdb.TestDB,
	sellerID, productID, winnerID uuid.UUID, winningBid int64,
) uuid.UUID {
	t.Helper()
	auction := auctionEntity.NewScheduled(
		sellerID, productID, 50_000, 5_000, nil,
		time.Now().Add(-2*time.Hour), time.Now().Add(-time.Hour),
	)
	require.NoError(t, auction.Activate())
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return auctionRepoImpl.NewAuctionRepository().CreateTx(ctx, tx, auction)
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE auctions
			SET status = 'waiting_settlement',
			    current_winner_id = $2,
			    current_bid = $3,
			    settlement_method = 'bid_win',
			    end_at = NOW() - INTERVAL '1 hour',
			    updated_at = NOW()
			WHERE id = $1
		`, auction.ID, winnerID, winningBid)
		return err
	}))
	return auction.ID
}

func sqSeedWinningBid(
	t *testing.T, ctx context.Context, tdb *testdb.TestDB,
	auctionID, bidderID uuid.UUID, amount int64,
) {
	t.Helper()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return auctionRepoImpl.NewAuctionBidRepository().CreateTx(ctx, tx, &auctionEntity.AuctionBid{
			ID:             uuid.New(),
			AuctionID:      auctionID,
			BidderID:       bidderID,
			Amount:         amount,
			IdempotencyKey: uuid.NewString(),
			CreatedAt:      time.Now(),
		})
	}))
}

func sqNewShippingQuoteService(t *testing.T, ctx context.Context, tdb *testdb.TestDB) (*shippingQuoteApp.Service, *chatApp.Service) {
	t.Helper()
	appDB := db.NewFromPool(tdb.Pool())
	chatSvc := chatApp.NewServiceWithDefaults(
		appDB,
		sqNoopOutbox{},
		rate.NewRateLimiter(),
		nil,
		auth.NewAccountStatusCheckerDB(appDB),
		nil,
		zap.NewNop(),
	)
	quoteSvc := shippingQuoteApp.NewService(
		appDB,
		shippingQuoteRepo.NewShippingQuoteRepository(),
		sqRoomGetterAdapter{repo: chatInfraRepo.NewChatRepository()},
		forsaleRepo.NewForSaleRepository(),
		auctionRepoImpl.NewAuctionRepository(),
		chatSvc,
		orderRepo.NewOrderRepository(),
		zap.NewNop(),
	)
	quoteSvc.SetGeographyValidator(geography.NewValidator())
	return quoteSvc, chatSvc
}

func sqAuctionCheckoutFacts(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	auctionID, sellerID, productID, buyerID uuid.UUID,
	winningBid int64,
) *orderApp.AuctionCheckoutFacts {
	t.Helper()
	var recordedAt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT recorded_at FROM auction_bids
		WHERE auction_id=$1 AND bidder_id=$2
		ORDER BY created_at DESC, id DESC LIMIT 1
	`, auctionID, buyerID).Scan(&recordedAt))
	now := time.Now()
	return &orderApp.AuctionCheckoutFacts{
		AuctionID:              auctionID,
		ProductID:              productID,
		BuyerID:                buyerID,
		SellerID:               sellerID,
		SettlementType:         orderEntity.AuctionSettlementBidWin,
		EffectivePrice:         winningBid,
		ShippingResolvedAt:     &now,
		WinningBidRecordedAt:   recordedAt,
		WinningBidProofPresent: true,
	}
}

func sqAuctionSnapshot(token, quoteID, chatID uuid.UUID, unitPrice, shippingTotal int64) *orderApp.PricingSnapshot {
	shippingSource := "shipping_quote"
	return &orderApp.PricingSnapshot{
		UnitPrice:               money.New(unitPrice),
		Subtotal:                money.New(unitPrice),
		ShippingTotal:           money.New(shippingTotal),
		CommissionPercent:       4,
		CommissionAmount:        money.New(unitPrice * 4 / 100),
		EscrowAmount:            money.New(unitPrice + shippingTotal),
		ServiceFeeAmount:        money.New(0),
		TotalPayableAmount:      money.New(unitPrice + shippingTotal),
		DiscountAmount:          money.New(0),
		DiscountedProductAmount: unitPrice + shippingTotal,
		ShippingSetupName:       "Bus Kencana",
		ShippingTransportType:   "train",
		ShippingSource:          &shippingSource,
		ShippingQuoteID:         &quoteID,
		ChatID:                  &chatID,
		TokenID:                 token,
		PaymentMethod:           orderApp.PaymentMethodDefault,
	}
}

func TestShippingQuote_Auction_ProductionFlow(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	sellerID := uuid.New()
	winnerID := uuid.New()
	otherID := uuid.New()
	stage5User(t, ctx, tdb, sellerID)
	stage5User(t, ctx, tdb, winnerID)
	stage5User(t, ctx, tdb, otherID)
	stage5Address(t, ctx, tdb, uuid.New(), sellerID, "31")
	winnerAddressID := uuid.New()
	sqAddress(t, ctx, tdb, winnerAddressID, winnerID, "31", "3171")
	otherAddressID := uuid.New()
	sqAddress(t, ctx, tdb, otherAddressID, otherID, "31", "3171")

	// Auction product + auction in waiting_settlement with a winner.
	product := sqSeedAuctionProduct(t, ctx, tdb, sellerID, "SQ Auction Koi")
	const winningBid int64 = 100_000
	auctionID := sqSeedWaitingSettlementAuction(t, ctx, tdb, sellerID, product, winnerID, winningBid)
	sqSeedWinningBid(t, ctx, tdb, auctionID, winnerID, winningBid)

	// Chat A: seller <-> winner (direct). Chat B: a DIFFERENT conversation for
	// the same pair (different room_type), used for wrong-conversation/expired.
	roomA := sqSeedRoom(t, ctx, tdb, sellerID, winnerID)
	roomB := sqSeedNegotiationRoom(t, ctx, tdb, sellerID, winnerID)
	require.NotEqual(t, roomA, roomB)

	city := "3171"
	province := "31"

	quoteSvc, _ := sqNewShippingQuoteService(t, ctx, tdb)

	// ---- 1-3. Seller creates the auction quote through Chat ----
	quote, err := quoteSvc.CreateShippingQuote(ctx, shippingQuoteApp.CreateShippingQuoteInput{
		ChatID:                roomA,
		ProductID:             product,
		SourceType:            "auction",
		SourceID:              auctionID,
		SellerID:              sellerID,
		Cost:                  money.New(25_000),
		TransportType:         "train",
		CourierName:           "Bus Kencana",
		DestinationCityID:     &city,
		DestinationProvinceID: &province,
	})
	require.NoError(t, err)
	require.NotNil(t, quote)
	require.Equal(t, "auction", *quote.SourceType)
	require.Equal(t, auctionID, *quote.SourceID)
	require.Equal(t, winnerID, quote.BuyerID)

	// Quote + conversation message are persisted atomically.
	var msgCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT count(*) FROM chat_messages
		WHERE room_id = $1 AND sender_id = $2 AND message_type = 'shipping_quote'
		  AND attachment_json -> 'data' ->> 'offer_id' = $3
	`, roomA, sellerID, quote.ID.String()).Scan(&msgCount))
	require.Equal(t, 1, msgCount, "auction quote must persist its conversation message")

	// ---- Real pricing preview + order services ----
	appDB := db.NewFromPool(tdb.Pool())
	configSvc := platformconfigApp.NewConfigService(platformconfigRepo.NewPlatformConfigRepository())
	pricingSvc := pricingtokenApp.NewPricingTokenService(configSvc)
	pricingSvc.SetTransactor(appDB)
	pricingSvc.SetOutboxRepository(outboxrepo.NewOutboxRepository(appDB))
	orderSvc := newStage5OrderService()

	// ---- 4-5. Wrong buyer cannot preview (auction winner gate) ----
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		_, e := pricingSvc.GenerateForAuction(ctx, tx, &pricingtokenApp.GenerateForAuctionRequest{
			UserID:          otherID,
			AuctionID:       auctionID,
			AddressID:       otherAddressID,
			ShippingQuoteID: &quote.ID,
			ChatID:          &roomA,
		})
		return e
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "not the auction winner")

	// ---- 4/7/8/9/10. Winner checks out with the quote -> order + USED ----
	var tokenA uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		res, e := pricingSvc.GenerateForAuction(ctx, tx, &pricingtokenApp.GenerateForAuctionRequest{
			UserID:          winnerID,
			AuctionID:       auctionID,
			AddressID:       winnerAddressID,
			ShippingQuoteID: &quote.ID,
			ChatID:          &roomA,
		})
		if e != nil {
			return e
		}
		tokenA = res.Token
		require.Equal(t, "quote", res.PricingSnapshot.ShippingMode)
		return nil
	}))
	require.NotEqual(t, uuid.Nil, tokenA)

	loadedA := sqLoadPricingToken(t, ctx, tdb, tokenA)
	require.NotNil(t, loadedA.ShippingQuoteID)
	require.Equal(t, quote.ID, *loadedA.ShippingQuoteID)
	require.NotNil(t, loadedA.ChatID)
	require.Equal(t, roomA, *loadedA.ChatID)

	// Mirror the POST /orders bid-win path: validate the pricing token snapshot
	// in Pricing's own local transaction (quote mode => shipping_option_id nil).
	require.NoError(t, func() error {
		_, e := pricingSvc.ValidateForOrderSnapshot(ctx, pricingtokenApp.OrderTokenRequest{
			Token: tokenA, RequesterID: winnerID, ProductID: product,
			SourceType: "auction", SourceID: auctionID,
			AddressID: winnerAddressID, ShippingSetupID: uuid.Nil,
		})
		return e
	}())
	facts := sqAuctionCheckoutFacts(t, ctx, tdb, auctionID, sellerID, product, winnerID, winningBid)
	snapshotA := sqAuctionSnapshot(tokenA, quote.ID, roomA, winningBid, 25_000)
	snapshotA.AuctionID = &auctionID

	var orderID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		order, e := orderSvc.CreateFromAuction(ctx, tx, orderApp.CreateFromAuctionInput{
			AuctionID:       auctionID,
			ProductID:       product,
			BuyerID:         winnerID,
			AddressID:       winnerAddressID,
			PricingSnapshot: snapshotA,
			AuctionFacts:    facts,
			RecipientName:   orderRecipientName(),
			RecipientPhone:  orderRecipientPhone(),
		})
		if e != nil {
			return e
		}
		orderID = order.ID
		return nil
	}))
	require.NotEqual(t, uuid.Nil, orderID)

	var status string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status FROM shipping_quotes WHERE id = $1`, quote.ID).Scan(&status))
	require.Equal(t, string(shippingQuoteEntity.QuoteStatusUsed), status)

	var sourceType, shipSource string
	var orderQuoteID uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT source_type, shipping_source, shipping_quote_id FROM orders WHERE id = $1`, orderID).
		Scan(&sourceType, &shipSource, &orderQuoteID))
	require.Equal(t, "auction", sourceType)
	require.Equal(t, "shipping_quote", shipSource)
	require.Equal(t, quote.ID, orderQuoteID)

	// ---- 12. USED quote cannot produce a second order ----
	var reusedOrderID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		snapshotReuse := sqAuctionSnapshot(uuid.New(), quote.ID, roomA, winningBid, 25_000)
		snapshotReuse.AuctionID = &auctionID
		order, e := orderSvc.CreateFromAuction(ctx, tx, orderApp.CreateFromAuctionInput{
			AuctionID:       auctionID,
			ProductID:       product,
			BuyerID:         winnerID,
			AddressID:       winnerAddressID,
			PricingSnapshot: snapshotReuse,
			AuctionFacts:    facts,
			RecipientName:   orderRecipientName(),
			RecipientPhone:  orderRecipientPhone(),
		})
		if e != nil {
			return e
		}
		reusedOrderID = order.ID
		return nil
	}))
	require.Equal(t, orderID, reusedOrderID, "reusing a USED auction quote must converge on the existing order")

	// ---- 6. Same buyer + WRONG conversation is rejected ----
	quote2, err := quoteSvc.CreateShippingQuote(ctx, shippingQuoteApp.CreateShippingQuoteInput{
		ChatID:                roomA,
		ProductID:             product,
		SourceType:            "auction",
		SourceID:              auctionID,
		SellerID:              sellerID,
		Cost:                  money.New(25_000),
		TransportType:         "train",
		CourierName:           "Bus Kencana",
		DestinationCityID:     &city,
		DestinationProvinceID: &province,
	})
	require.NoError(t, err)

	var tokenB uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		res, e := pricingSvc.GenerateForAuction(ctx, tx, &pricingtokenApp.GenerateForAuctionRequest{
			UserID:          winnerID,
			AuctionID:       auctionID,
			AddressID:       winnerAddressID,
			ShippingQuoteID: &quote2.ID,
			ChatID:          &roomB, // wrong conversation
		})
		if e != nil {
			return e
		}
		tokenB = res.Token
		return nil
	}))

	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		snapshotB := sqAuctionSnapshot(tokenB, quote2.ID, roomB, winningBid, 25_000)
		snapshotB.AuctionID = &auctionID
		_, e := orderSvc.CreateFromAuction(ctx, tx, orderApp.CreateFromAuctionInput{
			AuctionID:       auctionID,
			ProductID:       product,
			BuyerID:         winnerID,
			AddressID:       winnerAddressID,
			PricingSnapshot: snapshotB,
			AuctionFacts:    facts,
			RecipientName:   orderRecipientName(),
			RecipientPhone:  orderRecipientPhone(),
		})
		return e
	})
	var rejection *shippingQuoteEntity.CheckoutRejectionError
	require.ErrorAs(t, err, &rejection)
	require.Equal(t, "chat_mismatch", rejection.Field)

	// ---- 11. EXPIRED auction quote cannot be used ----
	quote3, err := quoteSvc.CreateShippingQuote(ctx, shippingQuoteApp.CreateShippingQuoteInput{
		ChatID:                roomB,
		ProductID:             product,
		SourceType:            "auction",
		SourceID:              auctionID,
		SellerID:              sellerID,
		Cost:                  money.New(25_000),
		TransportType:         "train",
		CourierName:           "Bus Kencana",
		DestinationCityID:     &city,
		DestinationProvinceID: &province,
	})
	require.NoError(t, err)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, e := tx.Exec(ctx, `UPDATE shipping_quotes SET expires_at = NOW() - INTERVAL '1 hour' WHERE id = $1`, quote3.ID)
		return e
	}))

	var tokenC uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		res, e := pricingSvc.GenerateForAuction(ctx, tx, &pricingtokenApp.GenerateForAuctionRequest{
			UserID:          winnerID,
			AuctionID:       auctionID,
			AddressID:       winnerAddressID,
			ShippingQuoteID: &quote3.ID,
			ChatID:          &roomB,
		})
		if e != nil {
			return e
		}
		tokenC = res.Token
		return nil
	}))
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		snapshotC := sqAuctionSnapshot(tokenC, quote3.ID, roomB, winningBid, 25_000)
		snapshotC.AuctionID = &auctionID
		_, e := orderSvc.CreateFromAuction(ctx, tx, orderApp.CreateFromAuctionInput{
			AuctionID:       auctionID,
			ProductID:       product,
			BuyerID:         winnerID,
			AddressID:       winnerAddressID,
			PricingSnapshot: snapshotC,
			AuctionFacts:    facts,
			RecipientName:   orderRecipientName(),
			RecipientPhone:  orderRecipientPhone(),
		})
		return e
	})
	var expiredRejection *shippingQuoteEntity.CheckoutRejectionError
	require.ErrorAs(t, err, &expiredRejection)
	require.Equal(t, "expired", expiredRejection.Field)
}
