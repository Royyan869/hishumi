package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	shippingEntity "github.com/hishumi/backend/internal/commerce/shipping/entity"
	"github.com/hishumi/backend/pkg/money"
	"github.com/stretchr/testify/require"
)

// The quote identity uses the SAME canonical transport vocabulary as normal
// shipping, and its destination is resolved through the ONE Geography Master.
func TestCreateShippingQuote_IdentityValidationAndCanonicalDestination(t *testing.T) {
	sellerID := uuid.New()
	buyerID := uuid.New()
	chatRoom := newAuctionChatRoom(sellerID, buyerID)
	forSaleID := uuid.New()

	newService := func() *Service {
		return newAuctionQuoteService(
			&shippingQuoteRepoStub{},
			chatRoom,
			&forSaleQuoteRepoStub{sellerID: sellerID},
			&auctionQuoteRepoStub{},
			&auctionQuoteSender{},
		)
	}
	baseInput := func() CreateShippingQuoteInput {
		return CreateShippingQuoteInput{
			ChatID:                chatRoom.ID,
			ProductID:             forSaleID,
			SourceType:            "for_sale",
			SourceID:              forSaleID,
			SellerID:              sellerID,
			Cost:                  money.New(15000),
			TransportType:         "train",
			CourierName:           "Bus Kencana",
			DestinationProvinceID: quoteStrPtr("31"),
			DestinationCityID:     quoteStrPtr("3171"),
		}
	}

	t.Run("missing transport type is rejected", func(t *testing.T) {
		in := baseInput()
		in.TransportType = ""
		_, err := newService().CreateShippingQuote(context.Background(), in)
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})

	t.Run("unknown transport type is rejected", func(t *testing.T) {
		in := baseInput()
		in.TransportType = "courier"
		_, err := newService().CreateShippingQuote(context.Background(), in)
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})

	t.Run("missing courier name is rejected", func(t *testing.T) {
		in := baseInput()
		in.CourierName = "  "
		_, err := newService().CreateShippingQuote(context.Background(), in)
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})

	t.Run("non-auction quote requires both destination codes", func(t *testing.T) {
		in := baseInput()
		in.DestinationProvinceID = nil
		_, err := newService().CreateShippingQuote(context.Background(), in)
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})

	t.Run("for_sale quote rejects both destination codes empty", func(t *testing.T) {
		in := baseInput()
		in.DestinationProvinceID = nil
		in.DestinationCityID = nil
		_, err := newService().CreateShippingQuote(context.Background(), in)
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})

	t.Run("invalid destination code is rejected by the geography validator", func(t *testing.T) {
		svc := newService()
		svc.geo = failingQuoteGeoStub{}
		_, err := svc.CreateShippingQuote(context.Background(), baseInput())
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})

	t.Run("negative cost is invalid input", func(t *testing.T) {
		in := baseInput()
		in.Cost = money.New(-1)
		_, err := newService().CreateShippingQuote(context.Background(), in)
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})

	t.Run("non-positive expiry is invalid input", func(t *testing.T) {
		in := baseInput()
		zero := 0
		in.ExpiresInHours = &zero
		_, err := newService().CreateShippingQuote(context.Background(), in)
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})

	t.Run("expiry beyond maximum is invalid input", func(t *testing.T) {
		in := baseInput()
		tooLong := MaxShippingQuoteExpiryHours + 1
		in.ExpiresInHours = &tooLong
		_, err := newService().CreateShippingQuote(context.Background(), in)
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})

	t.Run("valid identity and canonical destination are stored", func(t *testing.T) {
		quote, err := newService().CreateShippingQuote(context.Background(), baseInput())
		require.NoError(t, err)
		require.Equal(t, shippingEntity.TransportTrain, quote.TransportType)
		require.Equal(t, "Bus Kencana", quote.CourierName)
		require.NotNil(t, quote.DestinationProvinceName)
		require.Equal(t, "DKI Jakarta", *quote.DestinationProvinceName)
		require.NotNil(t, quote.DestinationCityName)
		require.Equal(t, "Jakarta Selatan", *quote.DestinationCityName)
	})
}

// OWNER DECISION: the Auction quote destination lock is mandatory at creation
// and is stored on the quote. Partial destination codes are always rejected.
func TestCreateShippingQuote_AuctionDestinationLockContract(t *testing.T) {
	sellerID := uuid.New()
	winnerID := uuid.New()
	chatRoom := newAuctionChatRoom(sellerID, winnerID)
	auction := newWaitingSettlementAuction(sellerID, winnerID)

	newService := func() *Service {
		return newAuctionQuoteService(
			&shippingQuoteRepoStub{},
			chatRoom,
			&forSaleQuoteRepoStub{sellerID: sellerID},
			&auctionQuoteRepoStub{auction: auction},
			&auctionQuoteSender{},
		)
	}
	baseInput := func() CreateShippingQuoteInput {
		return CreateShippingQuoteInput{
			ChatID:                chatRoom.ID,
			ProductID:             auction.ProductID,
			SourceType:            "auction",
			SourceID:              auction.ID,
			SellerID:              sellerID,
			Cost:                  money.New(15000),
			TransportType:         "train",
			CourierName:           "Bus Kencana",
			DestinationProvinceID: quoteStrPtr("31"),
			DestinationCityID:     quoteStrPtr("3171"),
		}
	}

	t.Run("valid destination is locked onto the quote", func(t *testing.T) {
		quote, err := newService().CreateShippingQuote(context.Background(), baseInput())
		require.NoError(t, err)
		require.NotNil(t, quote.DestinationProvinceID)
		require.Equal(t, "31", *quote.DestinationProvinceID)
		require.NotNil(t, quote.DestinationCityID)
		require.Equal(t, "3171", *quote.DestinationCityID)
		require.NotNil(t, quote.DestinationProvinceName)
		require.NotNil(t, quote.DestinationCityName)
	})

	t.Run("province without city is rejected", func(t *testing.T) {
		in := baseInput()
		in.DestinationCityID = nil
		_, err := newService().CreateShippingQuote(context.Background(), in)
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})

	t.Run("city without province is rejected", func(t *testing.T) {
		in := baseInput()
		in.DestinationProvinceID = nil
		_, err := newService().CreateShippingQuote(context.Background(), in)
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})

	t.Run("both destination codes empty is rejected", func(t *testing.T) {
		in := baseInput()
		in.DestinationProvinceID = nil
		in.DestinationCityID = nil
		_, err := newService().CreateShippingQuote(context.Background(), in)
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})

	t.Run("whitespace destination codes are rejected", func(t *testing.T) {
		in := baseInput()
		in.DestinationProvinceID = quoteStrPtr("   ")
		in.DestinationCityID = quoteStrPtr("   ")
		_, err := newService().CreateShippingQuote(context.Background(), in)
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})

	t.Run("invalid destination code is rejected by the geography validator", func(t *testing.T) {
		svc := newService()
		svc.geo = failingQuoteGeoStub{}
		_, err := svc.CreateShippingQuote(context.Background(), baseInput())
		require.ErrorIs(t, err, ErrShippingQuoteInvalid)
	})
}
