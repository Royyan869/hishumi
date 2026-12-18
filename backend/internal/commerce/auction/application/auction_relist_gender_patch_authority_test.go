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
	shippingEntity "github.com/hishumi/backend/internal/commerce/shipping/entity"
	shippingRepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
)

// ---------------------------------------------------------------------------
// Relist product-patch gender authority.
//
// OWNER CANONICAL (migration 000148): koi gender is required product content
// with a closed set (male|female|unknown). Create enforces it at the handler
// (ValidateCreateProductContent); the relist path — the create form's second
// run — must enforce the SAME invariant through ProductContentPatch.Validate
// before any product write. These tests exercise the REAL AuctionService.Relist
// wiring (not just the validator in isolation), proving that:
//   - an invalid gender aborts relist BEFORE any product/auction write;
//   - a canonical gender is applied to the product by the same path.
// ---------------------------------------------------------------------------

// relistCoverageRepoStub provides the single active coverage row the schedule
// gate requires. Unneeded interface methods panic on use — the schedule gate
// only reads GetByShippingSetup.
type relistCoverageRepoStub struct {
	shippingRepo.ShippingCoverageRepository
	coverage *shippingEntity.ShippingCoverage
}

func (r relistCoverageRepoStub) GetByShippingSetup(_ context.Context, _ db.Tx, _ uuid.UUID) ([]*shippingEntity.ShippingCoverage, error) {
	return []*shippingEntity.ShippingCoverage{r.coverage}, nil
}

// relistProductShippingStub returns one linked shipping setup so
// ensureShippingCoverage consults the coverage stub above.
type relistProductShippingStub struct {
	shippingRepo.ProductShippingSetupRepository
	setup *shippingEntity.ShippingSetup
}

func (r relistProductShippingStub) GetByProduct(_ context.Context, _ db.Tx, _ uuid.UUID) ([]*shippingEntity.ShippingSetup, error) {
	return []*shippingEntity.ShippingSetup{r.setup}, nil
}

// newRelistGenderService wires an AuctionService whose schedule gates pass
// (ownership + capability + one available coverage) and whose product repo is
// the in-memory convergence fake. outbox uses the zero-value repository: it
// writes through the spy tx, never a pool.
func newRelistGenderService(
	auction *entity.Auction,
	productRepo *convergenceProductRepo,
) (*AuctionService, *auctionUpdateSpyTx) {
	sellerID := auction.SellerID
	setupID := uuid.New()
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
		shippingCoverageRepo: relistCoverageRepoStub{
			coverage: &shippingEntity.ShippingCoverage{IsAvailable: true},
		},
		productShippingRepo: relistProductShippingStub{
			setup: &shippingEntity.ShippingSetup{ID: setupID, SellerID: sellerID},
		},
	}
	return svc, tx
}

func TestRelist_InvalidGenderRejected_BeforeAnyWrite(t *testing.T) {
	sellerID := uuid.New()
	auction := newConvergenceAuction(entity.StatusEnded, sellerID)
	productRepo := newConvergenceProductRepo(sellerID, auction.ProductID, "Original Title", "Original desc")
	svc, tx := newRelistGenderService(auction, productRepo)

	invalid := "other" // outside the canonical male|female|unknown set
	_, err := svc.Relist(context.Background(), tx, RelistInput{
		AuctionID:    auction.ID,
		CallerID:     sellerID,
		StartMode:    entity.StartModeNow,
		EndAt:        time.Now().Add(24 * time.Hour),
		StartPrice:   1_000_000,
		BidIncrement: 100_000,
		Title:        strPtrForRelist("Republished Title"),
		Gender:       &invalid,
	})

	require.Error(t, err, "non-canonical gender must abort relist")
	assert.Contains(t, err.Error(), "gender", "error must name the offending field")
	assert.Equal(t, 0, productRepo.updateCalls, "no product write may happen for an invalid gender")
	for _, sql := range tx.execSQL {
		assert.NotContains(t, sql, "UPDATE auctions", "no auction write may happen for an invalid gender")
	}
	assert.Equal(t, entity.StatusEnded, auction.Status, "lifecycle must be untouched")
}

func TestRelist_BlankGenderRejected_BeforeAnyWrite(t *testing.T) {
	sellerID := uuid.New()
	auction := newConvergenceAuction(entity.StatusEnded, sellerID)
	productRepo := newConvergenceProductRepo(sellerID, auction.ProductID, "Original Title", "Original desc")
	svc, tx := newRelistGenderService(auction, productRepo)

	blank := "   "
	_, err := svc.Relist(context.Background(), tx, RelistInput{
		AuctionID:    auction.ID,
		CallerID:     sellerID,
		StartMode:    entity.StartModeNow,
		EndAt:        time.Now().Add(24 * time.Hour),
		StartPrice:   1_000_000,
		BidIncrement: 100_000,
		Title:        strPtrForRelist("Republished Title"),
		Gender:       &blank,
	})

	require.Error(t, err, "blank gender must abort relist")
	assert.Contains(t, err.Error(), "gender")
	assert.Equal(t, 0, productRepo.updateCalls)
}

func TestRelist_CanonicalGenderAppliedToProduct(t *testing.T) {
	sellerID := uuid.New()
	auction := newConvergenceAuction(entity.StatusEnded, sellerID)
	productRepo := newConvergenceProductRepo(sellerID, auction.ProductID, "Original Title", "Original desc")
	svc, tx := newRelistGenderService(auction, productRepo)

	canonical := "female"
	relisted, err := svc.Relist(context.Background(), tx, RelistInput{
		AuctionID:    auction.ID,
		CallerID:     sellerID,
		StartMode:    entity.StartModeNow,
		EndAt:        time.Now().Add(24 * time.Hour),
		StartPrice:   1_000_000,
		BidIncrement: 100_000,
		Title:        strPtrForRelist("Republished Title"),
		Gender:       &canonical,
	})

	require.NoError(t, err, "canonical gender must pass the patch gate")
	require.NotNil(t, productRepo.lastUpdated)
	require.NotNil(t, productRepo.lastUpdated.Gender,
		"canonical gender must be applied to the product")
	assert.Equal(t, "female", *productRepo.lastUpdated.Gender)
	assert.Equal(t, 1, productRepo.updateCalls)
	require.NotNil(t, relisted)
	assert.Equal(t, entity.StatusActive, relisted.Status, "start_mode=now republishes straight to active")
}

func strPtrForRelist(s string) *string { return &s }
