package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/stretchr/testify/require"
)

// The conversation offer capability is the SAME rule set as CreateShippingQuote
// (ForSaleQuoteOfferEligibility / AuctionQuoteOfferEligibility). These tests
// prove both the shared predicates and the runtime projection method.

func TestForSaleQuoteOfferEligibility_RuleSet(t *testing.T) {
	seller := uuid.New()
	buyer := uuid.New()

	require.NoError(t, ForSaleQuoteOfferEligibility(seller, seller, forsaleEntity.ForSaleStatusActive))
	require.ErrorIs(t, ForSaleQuoteOfferEligibility(buyer, seller, forsaleEntity.ForSaleStatusActive), ErrShippingQuoteForbidden)
	require.ErrorIs(t, ForSaleQuoteOfferEligibility(seller, seller, forsaleEntity.ForSaleStatusSold), ErrShippingQuoteForSaleNotEligible)
	require.ErrorIs(t, ForSaleQuoteOfferEligibility(seller, seller, forsaleEntity.ForSaleStatusWithdrawn), ErrShippingQuoteForSaleNotEligible)
	require.ErrorIs(t, ForSaleQuoteOfferEligibility(uuid.Nil, seller, forsaleEntity.ForSaleStatusActive), ErrShippingQuoteForbidden)
}

func TestAuctionQuoteOfferEligibility_RuleSet(t *testing.T) {
	seller := uuid.New()
	winner := uuid.New()
	loser := uuid.New()
	winnerCopy := winner

	require.NoError(t, AuctionQuoteOfferEligibility(seller, seller, auctionEntity.StatusWaitingSettlement, &winnerCopy, winner))
	require.ErrorIs(t, AuctionQuoteOfferEligibility(seller, seller, auctionEntity.StatusWaitingSettlement, &winnerCopy, loser), ErrShippingQuoteRecipientMismatch)
	require.ErrorIs(t, AuctionQuoteOfferEligibility(seller, seller, auctionEntity.StatusWaitingSettlement, nil, winner), ErrShippingQuoteRecipientMismatch)
	require.ErrorIs(t, AuctionQuoteOfferEligibility(seller, seller, auctionEntity.StatusActive, &winnerCopy, winner), ErrShippingQuoteAuctionNotEligible)
	require.ErrorIs(t, AuctionQuoteOfferEligibility(winner, seller, auctionEntity.StatusWaitingSettlement, &winnerCopy, winner), ErrShippingQuoteForbidden)
}

func TestResolveShippingQuoteOfferEligibility_ForSale(t *testing.T) {
	ctx := context.Background()
	seller := uuid.New()
	buyer := uuid.New()
	room := newAuctionChatRoom(seller, buyer)
	messageID := uuid.New()
	saleID := uuid.New()

	cases := []struct {
		name      string
		viewer    uuid.UUID
		status    forsaleEntity.ForSaleStatus
		productID uuid.UUID
		nilSale   bool
		want      bool
	}{
		{name: "owner active", viewer: seller, status: forsaleEntity.ForSaleStatusActive, productID: uuid.New(), want: true},
		{name: "owner sold", viewer: seller, status: forsaleEntity.ForSaleStatusSold, productID: uuid.New(), want: false},
		{name: "owner withdrawn", viewer: seller, status: forsaleEntity.ForSaleStatusWithdrawn, productID: uuid.New(), want: false},
		{name: "owner missing product context", viewer: seller, status: forsaleEntity.ForSaleStatusActive, productID: uuid.Nil, want: false},
		{name: "owner missing listing", viewer: seller, status: forsaleEntity.ForSaleStatusActive, productID: uuid.New(), nilSale: true, want: false},
		{name: "buyer", viewer: buyer, status: forsaleEntity.ForSaleStatusActive, productID: uuid.New(), want: false},
		{name: "non-participant", viewer: uuid.New(), status: forsaleEntity.ForSaleStatusActive, productID: uuid.New(), want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			forSaleRepo := &forSaleQuoteRepoStub{
				sellerID:  seller,
				productID: tc.productID,
				status:    tc.status,
				nilSale:   tc.nilSale,
			}
			svc := newAuctionQuoteService(&shippingQuoteRepoStub{}, room, forSaleRepo, &auctionQuoteRepoStub{}, nil)
			got, err := svc.ResolveShippingQuoteOfferEligibility(ctx, tc.viewer, []ShippingQuoteOfferEligibilityTarget{{
				TargetID:   messageID,
				ChatID:     room.ID,
				SourceType: "for_sale",
				SourceID:   saleID,
			}})
			require.NoError(t, err)
			require.Equal(t, tc.want, got[messageID])
		})
	}
}

func TestResolveShippingQuoteOfferEligibility_Auction(t *testing.T) {
	ctx := context.Background()
	seller := uuid.New()
	winner := uuid.New()
	other := uuid.New()
	room := newAuctionChatRoom(seller, winner)
	messageID := uuid.New()
	auctionID := uuid.New()

	auction := func(status auctionEntity.Status, winnerID *uuid.UUID) *auctionEntity.Auction {
		return &auctionEntity.Auction{ID: auctionID, SellerID: seller, Status: status, CurrentWinnerID: winnerID}
	}
	winnerPtr := winner

	cases := []struct {
		name    string
		viewer  uuid.UUID
		auction *auctionEntity.Auction
		room    *chatEntity.ChatRoom
		want    bool
	}{
		{name: "owner waiting settlement with winner", viewer: seller, auction: auction(auctionEntity.StatusWaitingSettlement, &winnerPtr), room: room, want: true},
		{name: "owner waiting settlement with non-winner", viewer: seller, auction: auction(auctionEntity.StatusWaitingSettlement, &winnerPtr), room: newAuctionChatRoom(seller, other), want: false},
		{name: "owner waiting settlement without winner", viewer: seller, auction: auction(auctionEntity.StatusWaitingSettlement, nil), room: room, want: false},
		{name: "owner scheduled", viewer: seller, auction: auction(auctionEntity.StatusScheduled, &winnerPtr), room: room, want: false},
		{name: "owner active", viewer: seller, auction: auction(auctionEntity.StatusActive, &winnerPtr), room: room, want: false},
		{name: "owner ended", viewer: seller, auction: auction(auctionEntity.StatusEnded, &winnerPtr), room: room, want: false},
		{name: "owner cancelled", viewer: seller, auction: auction(auctionEntity.StatusCancelled, &winnerPtr), room: room, want: false},
		{name: "buyer", viewer: winner, auction: auction(auctionEntity.StatusWaitingSettlement, &winnerPtr), room: room, want: false},
		{name: "non-participant", viewer: uuid.New(), auction: auction(auctionEntity.StatusWaitingSettlement, &winnerPtr), room: room, want: false},
		{name: "missing auction", viewer: seller, auction: nil, room: room, want: false},
		{name: "missing room", viewer: seller, auction: auction(auctionEntity.StatusWaitingSettlement, &winnerPtr), room: nil, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := newAuctionQuoteService(
				&shippingQuoteRepoStub{},
				tc.room,
				&forSaleQuoteRepoStub{sellerID: seller},
				&auctionQuoteRepoStub{auction: tc.auction},
				nil,
			)
			chatID := room.ID
			if tc.room != nil {
				chatID = tc.room.ID
			}
			got, err := svc.ResolveShippingQuoteOfferEligibility(ctx, tc.viewer, []ShippingQuoteOfferEligibilityTarget{{
				TargetID:   messageID,
				ChatID:     chatID,
				SourceType: "auction",
				SourceID:   auctionID,
			}})
			require.NoError(t, err)
			require.Equal(t, tc.want, got[messageID])
		})
	}
}

func TestResolveShippingQuoteOfferEligibility_LookupErrorIsNotTrue(t *testing.T) {
	ctx := context.Background()
	seller := uuid.New()
	buyer := uuid.New()
	room := newAuctionChatRoom(seller, buyer)

	svc := newAuctionQuoteService(
		&shippingQuoteRepoStub{},
		room,
		&forSaleQuoteRepoStub{sellerID: seller, productID: uuid.New(), err: errors.New("db down")},
		&auctionQuoteRepoStub{},
		nil,
	)
	got, err := svc.ResolveShippingQuoteOfferEligibility(ctx, seller, []ShippingQuoteOfferEligibilityTarget{{
		TargetID:   uuid.New(),
		ChatID:     room.ID,
		SourceType: "for_sale",
		SourceID:   uuid.New(),
	}})
	require.Error(t, err)
	require.Nil(t, got)
}
