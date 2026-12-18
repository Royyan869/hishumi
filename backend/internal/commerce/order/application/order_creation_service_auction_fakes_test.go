package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	auctionentity "github.com/hishumi/backend/internal/commerce/auction/entity"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	"github.com/hishumi/backend/pkg/db"
)

// happyPathAuctionObligationRepo backs OrderCreationService.auctionObligationRepo
// for unit tests. GetForUpdate returns the configured locked Auction; UpdateTx
// records the mutated Auction (order binding / shipping resolution).
type happyPathAuctionObligationRepo struct {
	auction     *auctionentity.Auction
	updateCalls int
	updated     *auctionentity.Auction
}

func (r *happyPathAuctionObligationRepo) GetForUpdate(_ context.Context, _ db.Tx, auctionID uuid.UUID) (*auctionentity.Auction, error) {
	if r.auction == nil || r.auction.ID != auctionID {
		return nil, fmt.Errorf("%w: %s", auctionentity.ErrAuctionNotFound, auctionID)
	}
	return r.auction, nil
}

func (r *happyPathAuctionObligationRepo) UpdateTx(_ context.Context, _ db.Tx, auction *auctionentity.Auction) error {
	r.updateCalls++
	r.updated = auction
	return nil
}

// happyPathPricingTokenRepo backs OrderCreationService.pricingTokenLookup.
type happyPathPricingTokenRepo struct {
	token   *pricingtokenentity.PricingToken
	lookups int
}

func (r *happyPathPricingTokenRepo) GetByTokenForUpdate(_ context.Context, _ db.Tx, token uuid.UUID) (*pricingtokenentity.PricingToken, error) {
	r.lookups++
	if r.token == nil || r.token.Token != token {
		return nil, pricingtokenentity.ErrTokenNotFound
	}
	return r.token, nil
}

// happyPathWinningBidLookup backs OrderCreationService.winningBidLookup.
type happyPathWinningBidLookup struct {
	bid   *auctionentity.AuctionBid
	calls int
}

func (r *happyPathWinningBidLookup) GetUserLastBidForAuction(_ context.Context, _ db.Tx, _, _ uuid.UUID) (*auctionentity.AuctionBid, error) {
	r.calls++
	return r.bid, nil
}

func happyPathAuction(svc *OrderCreationService) *auctionentity.Auction {
	return svc.auctionObligationRepo.(*happyPathAuctionObligationRepo).auction
}
