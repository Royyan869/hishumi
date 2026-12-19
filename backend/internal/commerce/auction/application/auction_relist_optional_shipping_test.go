package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepo "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
)

// ---------------------------------------------------------------------------
// GEO-2 blank-guard (unit-level: the addresses FK forbids blank province
// through the real repository, so the blank path is exercised with a stub).
// A primary address with blank geo is not a valid origin for relist.
// ---------------------------------------------------------------------------

func TestRelist_BlankPrimaryGeo_Rejected(t *testing.T) {
	sellerID := uuid.New()
	auction := newConvergenceAuction(entity.StatusEnded, sellerID)
	svc, tx := newRelistTimingService(auction)
	blank := newStubOriginAddressRepo()
	blank.primary.ProvinceID = ""
	svc.addressRepo = blank

	_, err := svc.Relist(context.Background(), tx, RelistInput{
		AuctionID:    auction.ID,
		CallerID:     sellerID,
		StartMode:    entity.StartModeNow,
		EndAt:        time.Now().Add(24 * time.Hour),
		StartPrice:   1_000_000,
		BidIncrement: 100_000,
	})
	require.ErrorIs(t, err, ErrSellerOriginNotConfigured)
	assert.Equal(t, entity.StatusEnded, auction.Status, "rejected relist must not mutate the auction")
}

// ---------------------------------------------------------------------------
// Optional-shipping relist proof.
//
// Relist reuses validateScheduleGates; with zero linked shipping options the
// gate must pass (quote covers delivery). The stub returns NO linked options
// — a genuinely empty state, not a hidden active option.
// ---------------------------------------------------------------------------

func TestRelist_ZeroLinkedOptions_Publishes(t *testing.T) {
	sellerID := uuid.New()
	auction := newConvergenceAuction(entity.StatusEnded, sellerID)
	productRepo := newConvergenceProductRepo(sellerID, auction.ProductID, "Original Title", "Original desc")
	tx := &auctionUpdateSpyTx{row: auctionUpdateSpyRow{auction: auction}}
	svc := &AuctionService{
		auctionRepo:     &auctionRepo.AuctionRepository{},
		productRepo:     productRepo,
		ownership:       auth.NewOwnershipValidator(),
		roleChecker:     auctionRoleCheckerStub{hasCapability: true},
		commerceGovRepo: &auctionCommerceRestrictionRepo{restricted: false},
		addressRepo:     newStubOriginAddressRepo(),
		log:             zap.NewNop(),
		outboxRepo:      &outboxRepo.OutboxRepository{},
		productShippingRepo: &scheduleStubProductShippingRepo{
			options: nil, // genuinely empty — no hidden active option
		},
		shippingCoverageRepo: &scheduleStubCoverageRepo{},
	}

	relisted, err := svc.Relist(context.Background(), tx, RelistInput{
		AuctionID:    auction.ID,
		CallerID:     sellerID,
		StartMode:    entity.StartModeNow,
		EndAt:        time.Now().Add(24 * time.Hour),
		StartPrice:   1_000_000,
		BidIncrement: 100_000,
		Title:        strPtrForRelist("Republished Without Shipping"),
	})

	require.NoError(t, err, "relist with zero linked shipping options must publish")
	require.NotNil(t, relisted)
	assert.Equal(t, entity.StatusActive, relisted.Status)
}

// newRelistTimingService wires the same zero-linked-options relist gates used
// above, so the canonical timing authority runs before any product write.
func newRelistTimingService(auction *entity.Auction) (*AuctionService, *auctionUpdateSpyTx) {
	tx := &auctionUpdateSpyTx{row: auctionUpdateSpyRow{auction: auction}}
	svc := &AuctionService{
		auctionRepo:     &auctionRepo.AuctionRepository{},
		ownership:       auth.NewOwnershipValidator(),
		roleChecker:     auctionRoleCheckerStub{hasCapability: true},
		commerceGovRepo: &auctionCommerceRestrictionRepo{restricted: false},
		addressRepo:     newStubOriginAddressRepo(),
		log:             zap.NewNop(),
		outboxRepo:      &outboxRepo.OutboxRepository{},
		productShippingRepo: &scheduleStubProductShippingRepo{
			options: nil,
		},
		shippingCoverageRepo: &scheduleStubCoverageRepo{},
	}
	return svc, tx
}

// Relist is market entry and must deny an expired seller before any mutation.
func TestRelist_ExpiredSellerDenied(t *testing.T) {
	sellerID := uuid.New()
	auction := newConvergenceAuction(entity.StatusEnded, sellerID)
	svc, tx := newRelistTimingService(auction)
	svc.roleChecker = auctionRoleCheckerStub{hasCapability: false}

	_, err := svc.Relist(context.Background(), tx, RelistInput{
		AuctionID:    auction.ID,
		CallerID:     sellerID,
		StartMode:    entity.StartModeNow,
		EndAt:        time.Now().Add(24 * time.Hour),
		StartPrice:   1_000_000,
		BidIncrement: 100_000,
	})
	require.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	assert.Equal(t, entity.StatusEnded, auction.Status, "denied relist must not mutate the auction")
}

// Relist is the create form's second run and must enforce the SAME 96-hour
// initial-duration authority as create. Bind the run to an explicit future
// scheduled start so the exactly-96h duration is measured against the fixed
// start instant, not two independent wall-clock reads.
func TestRelist_AcceptsExactly96Hours(t *testing.T) {
	sellerID := uuid.New()
	auction := newConvergenceAuction(entity.StatusEnded, sellerID)
	svc, tx := newRelistTimingService(auction)

	scheduledStart := time.Now().Add(time.Hour)
	relisted, err := svc.Relist(context.Background(), tx, RelistInput{
		AuctionID:        auction.ID,
		CallerID:         sellerID,
		StartMode:        entity.StartModeScheduled,
		ScheduledStartAt: &scheduledStart,
		EndAt:            scheduledStart.Add(entity.MaxAuctionDuration),
		StartPrice:       1_000_000,
		BidIncrement:     100_000,
	})

	require.NoError(t, err)
	require.NotNil(t, relisted)
	assert.Equal(t, entity.MaxAuctionDuration, relisted.EndAt.Sub(relisted.StartAt))
}

func TestRelist_RejectsDurationAbove96Hours(t *testing.T) {
	sellerID := uuid.New()
	auction := newConvergenceAuction(entity.StatusEnded, sellerID)
	svc, tx := newRelistTimingService(auction)

	_, err := svc.Relist(context.Background(), tx, RelistInput{
		AuctionID:    auction.ID,
		CallerID:     sellerID,
		StartMode:    entity.StartModeNow,
		EndAt:        time.Now().Add(entity.MaxAuctionDuration + time.Second),
		StartPrice:   1_000_000,
		BidIncrement: 100_000,
	})

	var durErr *entity.ErrAuctionDurationOutOfRange
	assert.ErrorAs(t, err, &durErr)
}

func TestRelist_RejectsFiveDayDuration(t *testing.T) {
	sellerID := uuid.New()
	auction := newConvergenceAuction(entity.StatusEnded, sellerID)
	svc, tx := newRelistTimingService(auction)

	_, err := svc.Relist(context.Background(), tx, RelistInput{
		AuctionID:    auction.ID,
		CallerID:     sellerID,
		StartMode:    entity.StartModeNow,
		EndAt:        time.Now().Add(5 * 24 * time.Hour),
		StartPrice:   1_000_000,
		BidIncrement: 100_000,
	})

	var durErr *entity.ErrAuctionDurationOutOfRange
	assert.ErrorAs(t, err, &durErr)
}
