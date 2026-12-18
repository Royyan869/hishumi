package application

// Tests for the canonical auction create timing policy: immediate vs
// scheduled start and the owner-approved INITIAL duration bound
// (1 minute .. 96 hours) derived from the seller-chosen end_at and
// enforced server-side (Create), not just at the HTTP/UI layer.

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepo "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	shippingEntity "github.com/hishumi/backend/internal/commerce/shipping/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// fakeProductCreator satisfies ProductCreator without touching a real DB —
// Create only needs product.ID populated to proceed to auction creation.
type fakeProductCreator struct{}

func (fakeProductCreator) Create(_ context.Context, _ db.Tx, product *productEntity.Product) error {
	product.ID = uuid.New()
	return nil
}

func (fakeProductCreator) ClaimSellingSurface(_ context.Context, _ db.Tx, _ uuid.UUID, _ productEntity.SellingSurface) error {
	return nil
}

func (fakeProductCreator) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*productEntity.Product, error) {
	return &productEntity.Product{ID: uuid.New(), SellerID: uuid.New(), Title: "dummy", Description: "dummy"}, nil
}

func (fakeProductCreator) Update(_ context.Context, _ db.Tx, _ *productEntity.Product) error {
	return nil
}

func (fakeProductCreator) GetVarietyDisplayName(_ context.Context, _ db.Tx, id uuid.UUID) (string, error) {
	return "Kohaku", nil
}

func (fakeProductCreator) ListActiveVarieties(_ context.Context, _ db.Tx) ([]productEntity.VarietyMaster, error) {
	return nil, nil
}

// newAuctionServiceForCreateTiming builds a fully-wired AuctionService whose
// dependencies are either real (repos operating against fakeTx, which no-ops
// successfully) or minimal stubs, so Create can run end-to-end including
// its market-authority + shipping-coverage progression to scheduled/active
// (scheduleAuctionInternal) without a live Postgres.
func newAuctionServiceForCreateTiming() *AuctionService {
	optID := uuid.New()
	return &AuctionService{
		accountStatus:   noopAccountStatusChecker{},
		auctionRepo:     &auctionRepo.AuctionRepository{},
		outboxRepo:      &outboxRepo.OutboxRepository{},
		configService:   &platformconfigApp.ConfigService{},
		roleChecker:     noopRoleChecker{},
		commerceGovRepo: &auctionCommerceRestrictionRepo{restricted: false},
		ownership:       auth.NewOwnershipValidator(),
		productShippingRepo: &scheduleStubProductShippingRepo{
			options: []*shippingEntity.ShippingSetup{{ID: optID}},
		},
		shippingCoverageRepo: &scheduleStubCoverageRepo{
			coveragesByOption: map[uuid.UUID][]*shippingEntity.ShippingCoverage{
				optID: {{ID: uuid.New(), ShippingSetupID: optID, IsAvailable: true}},
			},
		},
		productRepo: fakeProductCreator{},
		addressRepo: newStubOriginAddressRepo(),
		log:         zap.NewNop(),
	}
}

func baseCreateAuctionInput() CreateAuctionInput {
	custom := "Kohaku"
	return CreateAuctionInput{
		SellerID:      uuid.New(),
		Title:         "Test Auction",
		Description:   "PASS_18C timing test",
		VarietyCustom: &custom,
		StartPrice:    10000,
		BidIncrement:  1000,
	}
}

func TestCreateAuction_ImmediateStart_IsActiveWithServerTimeAndChosenEnd(t *testing.T) {
	svc := newAuctionServiceForCreateTiming()
	input := baseCreateAuctionInput()
	input.StartMode = entity.StartModeNow
	end := time.Now().Add(24 * time.Hour)
	input.EndAt = end

	before := time.Now()
	auction, err := svc.Create(context.Background(), fakeTx{}, input)
	after := time.Now()
	require.NoError(t, err)
	require.NotNil(t, auction)

	assert.Equal(t, entity.StatusActive, auction.Status, "immediate start must go straight to active — no separate schedule call required")
	assert.False(t, auction.StartAt.Before(before), "start_at must be server time, not before the call")
	assert.False(t, auction.StartAt.After(after), "start_at must be server time, not after the call")
	assert.True(t, end.Equal(auction.EndAt), "the seller-chosen absolute end_at is preserved exactly")
	assert.InDelta(t, float64(24*time.Hour), float64(auction.EndAt.Sub(auction.StartAt)), float64(2*time.Second))
}

func TestCreateAuction_ScheduledStart_IsScheduledAtRequestedFutureTime(t *testing.T) {
	svc := newAuctionServiceForCreateTiming()
	future := time.Now().Add(48 * time.Hour).Truncate(time.Second)
	end := future.Add(72 * time.Hour)
	input := baseCreateAuctionInput()
	input.StartMode = entity.StartModeScheduled
	input.ScheduledStartAt = &future
	input.EndAt = end

	auction, err := svc.Create(context.Background(), fakeTx{}, input)
	require.NoError(t, err)
	require.NotNil(t, auction)

	assert.Equal(t, entity.StatusScheduled, auction.Status, "scheduled start must reach scheduled — no separate seller action required after submit")
	assert.Equal(t, future, auction.StartAt)
	assert.Equal(t, end, auction.EndAt)
}

func TestCreateAuction_ScheduledStart_RequiresFutureTime(t *testing.T) {
	svc := newAuctionServiceForCreateTiming()
	past := time.Now().Add(-time.Hour)
	input := baseCreateAuctionInput()
	input.StartMode = entity.StartModeScheduled
	input.ScheduledStartAt = &past
	input.EndAt = time.Now().Add(24 * time.Hour)

	_, err := svc.Create(context.Background(), fakeTx{}, input)
	var futureErr *entity.ErrScheduledStartMustBeFuture
	assert.ErrorAs(t, err, &futureErr)
}

func TestCreateAuction_ScheduledStart_RejectsBeyond30DayHorizon(t *testing.T) {
	svc := newAuctionServiceForCreateTiming()
	tooFar := time.Now().Add(entity.MaxScheduledStartHorizon + time.Hour)
	input := baseCreateAuctionInput()
	input.StartMode = entity.StartModeScheduled
	input.ScheduledStartAt = &tooFar
	input.EndAt = tooFar.Add(time.Hour)

	_, err := svc.Create(context.Background(), fakeTx{}, input)
	var horizonErr *entity.ErrScheduledStartBeyondHorizon
	assert.ErrorAs(t, err, &horizonErr)
}

func TestCreateAuction_RejectsDurationBelowMinimum(t *testing.T) {
	svc := newAuctionServiceForCreateTiming()
	start := time.Now().Add(time.Hour)
	input := baseCreateAuctionInput()
	input.StartMode = entity.StartModeScheduled
	input.ScheduledStartAt = &start
	input.EndAt = start.Add(entity.MinAuctionDuration - time.Second)

	_, err := svc.Create(context.Background(), fakeTx{}, input)
	var durErr *entity.ErrAuctionDurationOutOfRange
	assert.ErrorAs(t, err, &durErr)
}

func TestCreateAuction_RejectsDurationAboveMaximum(t *testing.T) {
	svc := newAuctionServiceForCreateTiming()
	start := time.Now().Add(time.Hour)
	input := baseCreateAuctionInput()
	input.StartMode = entity.StartModeScheduled
	input.ScheduledStartAt = &start
	input.EndAt = start.Add(entity.MaxAuctionDuration + time.Second)

	_, err := svc.Create(context.Background(), fakeTx{}, input)
	var durErr *entity.ErrAuctionDurationOutOfRange
	assert.ErrorAs(t, err, &durErr)
}

func TestCreateAuction_AcceptsExactly96Hours(t *testing.T) {
	svc := newAuctionServiceForCreateTiming()
	start := time.Now().Add(time.Hour)
	input := baseCreateAuctionInput()
	input.StartMode = entity.StartModeScheduled
	input.ScheduledStartAt = &start
	input.EndAt = start.Add(4 * 24 * time.Hour)

	auction, err := svc.Create(context.Background(), fakeTx{}, input)
	require.NoError(t, err)
	require.NotNil(t, auction)
	assert.Equal(t, 4*24*time.Hour, auction.EndAt.Sub(auction.StartAt))
}

func TestCreateAuction_AcceptsDurationAtBoundaries(t *testing.T) {
	for _, d := range []time.Duration{entity.MinAuctionDuration, entity.MaxAuctionDuration} {
		svc := newAuctionServiceForCreateTiming()
		start := time.Now().Add(time.Hour)
		input := baseCreateAuctionInput()
		input.StartMode = entity.StartModeScheduled
		input.ScheduledStartAt = &start
		input.EndAt = start.Add(d)

		auction, err := svc.Create(context.Background(), fakeTx{}, input)
		require.NoError(t, err)
		assert.Equal(t, d, auction.EndAt.Sub(auction.StartAt))
	}
}
