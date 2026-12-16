package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	auctionentity "github.com/hishumi/backend/internal/commerce/auction/entity"
	forSaleentity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forSalerepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	negotiationentity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	negotiationrepo "github.com/hishumi/backend/internal/commerce/negotiation/repository"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	pricingtokenrepo "github.com/hishumi/backend/internal/pricing/token/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

// ============================================================================
// CANONICAL BUY RULE
// ============================================================================

func TestPurchaseKYCRequired_CanonicalThreshold(t *testing.T) {
	cases := []struct {
		name    string
		prior   int64
		current int64
		want    bool
	}{
		{"zero current adds nothing", 1_000_000, 0, false},
		{"below threshold", 0, 999_999, false},
		{"exact threshold", 0, 1_000_000, true},
		{"above threshold", 0, 1_000_001, true},
		{"prior plus current exact", 900_000, 100_000, true},
		{"prior plus current below", 900_000, 99_999, false},
		{"already over lifetime still needs current purchase", 1_000_000, 1, true},
		{"negative current adds nothing", 1_000_000, -1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, purchaseKYCRequired(tc.prior, tc.current))
		})
	}
}

// ============================================================================
// PREFLIGHT — EXACT TOKEN AMOUNT
// ============================================================================

type preflightOrderRepo struct {
	orderrepository.OrderRepository
	prior    int64
	err      error
	sumCalls int
}

func (r *preflightOrderRepo) SumCompletedBuyerFundedBaseTx(
	_ context.Context, _ db.Tx, _, _ uuid.UUID,
) (int64, error) {
	r.sumCalls++
	return r.prior, r.err
}

type preflightForSaleRepo struct {
	forSalerepo.ForSaleRepository
	item *forSaleentity.ForSale
	err  error
}

func (r *preflightForSaleRepo) GetByID(
	_ context.Context, _ db.Tx, _ uuid.UUID,
) (*forSaleentity.ForSale, error) {
	return r.item, r.err
}

type preflightNegotiationRepo struct {
	negotiationrepo.Repository
	session *negotiationentity.NegotiationSession
	err     error
}

func (r *preflightNegotiationRepo) GetSession(
	_ context.Context, _ db.Tx, _ uuid.UUID,
) (*negotiationentity.NegotiationSession, error) {
	return r.session, r.err
}

type preflightAuctionRepo struct {
	auction *auctionentity.Auction
	err     error
}

func (r *preflightAuctionRepo) GetByID(
	_ context.Context, _ db.Tx, _ uuid.UUID,
) (*auctionentity.Auction, error) {
	return r.auction, r.err
}

type preflightTokenRepo struct {
	pricingtokenrepo.PricingTokenRepository
	token *pricingtokenentity.PricingToken
	err   error
}

func (r *preflightTokenRepo) GetByToken(
	_ context.Context, _ db.Tx, _ uuid.UUID,
) (*pricingtokenentity.PricingToken, error) {
	return r.token, r.err
}

func newPreflightService(
	prior int64,
	guard BuyerKYCGuard,
) (*OrderPreflightService, *preflightOrderRepo) {
	repo := &preflightOrderRepo{prior: prior}
	return &OrderPreflightService{orderRepo: repo, buyerKYCGuard: guard}, repo
}

func preflightToken(
	buyerID, sourceID uuid.UUID,
	escrow, totalPayable int64,
) *pricingtokenentity.PricingToken {
	return &pricingtokenentity.PricingToken{
		ID:                 uuid.New(),
		Token:              uuid.New(),
		UserID:             buyerID,
		SourceType:         string(entity.OrderSourceForSale),
		SourceID:           sourceID,
		Quantity:           1,
		EscrowAmount:       money.New(escrow),
		TotalPayableAmount: money.New(totalPayable),
		ExpiresAt:          time.Now().Add(time.Minute),
	}
}

func TestPreflightPurchase_ExactTokenUsesBuyerFundedBase(t *testing.T) {
	buyerID := uuid.New()
	sourceID := uuid.New()
	tokenID := uuid.New()

	cases := []struct {
		name         string
		prior        int64
		escrow       int64
		total        int64
		approved     bool
		wantReq      bool
		wantDecision string
	}{
		{"prior+purchase below", 400_000, 599_999, 799_999, false, false, PurchasePreflightDecisionEligible},
		{"exact threshold requires KYC", 500_000, 500_000, 900_000, false, true, PurchasePreflightDecisionRequired},
		{"above threshold requires KYC", 500_000, 600_000, 900_000, false, true, PurchasePreflightDecisionRequired},
		{"approved is eligible at threshold", 500_000, 500_000, 900_000, true, false, PurchasePreflightDecisionEligible},
		{"platform fee excluded from basis", 100_000, 800_000, 1_100_000, false, false, PurchasePreflightDecisionEligible},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newPreflightService(tc.prior, &stubBuyerKYCGuard{approved: tc.approved})
			svc.tokenRepo = &preflightTokenRepo{token: preflightToken(buyerID, sourceID, tc.escrow, tc.total)}

			res, err := svc.PreflightPurchase(context.Background(), &kycGateTx{}, PurchasePreflightInput{
				BuyerID:        buyerID,
				SourceType:     entity.OrderSourceForSale,
				SourceID:       sourceID,
				Quantity:       1,
				PricingTokenID: &tokenID,
			})
			require.NoError(t, err)
			require.NotNil(t, res)
			assert.Equal(t, tc.wantReq, res.KYCRequired)
			assert.Equal(t, tc.wantDecision, res.Decision)
			assert.True(t, res.Exact, "token preflight uses the exact persisted base")
			assert.Equal(t, tc.escrow, res.CurrentBase, "must use escrow (PD+S), never total payable")
		})
	}
}

func TestPreflightPurchase_TokenIdentityIsEnforced(t *testing.T) {
	buyerID := uuid.New()
	otherUser := uuid.New()
	sourceID := uuid.New()
	tokenID := uuid.New()

	t.Run("wrong buyer", func(t *testing.T) {
		token := preflightToken(otherUser, sourceID, 1_000_000, 1_100_000)
		svc, _ := newPreflightService(0, &stubBuyerKYCGuard{approved: false})
		svc.tokenRepo = &preflightTokenRepo{token: token}
		_, err := svc.PreflightPurchase(context.Background(), &kycGateTx{}, PurchasePreflightInput{
			BuyerID: buyerID, SourceType: entity.OrderSourceForSale, SourceID: sourceID, PricingTokenID: &tokenID,
		})
		require.ErrorIs(t, err, ErrPreflightTokenInvalid)
	})

	t.Run("used token", func(t *testing.T) {
		token := preflightToken(buyerID, sourceID, 1_000_000, 1_100_000)
		token.IsUsed = true
		svc, _ := newPreflightService(0, &stubBuyerKYCGuard{approved: false})
		svc.tokenRepo = &preflightTokenRepo{token: token}
		_, err := svc.PreflightPurchase(context.Background(), &kycGateTx{}, PurchasePreflightInput{
			BuyerID: buyerID, SourceType: entity.OrderSourceForSale, SourceID: sourceID, PricingTokenID: &tokenID,
		})
		require.ErrorIs(t, err, ErrPreflightTokenInvalid)
	})

	t.Run("expired token", func(t *testing.T) {
		token := preflightToken(buyerID, sourceID, 1_000_000, 1_100_000)
		token.ExpiresAt = time.Now().Add(-time.Second)
		svc, _ := newPreflightService(0, &stubBuyerKYCGuard{approved: false})
		svc.tokenRepo = &preflightTokenRepo{token: token}
		_, err := svc.PreflightPurchase(context.Background(), &kycGateTx{}, PurchasePreflightInput{
			BuyerID: buyerID, SourceType: entity.OrderSourceForSale, SourceID: sourceID, PricingTokenID: &tokenID,
		})
		require.ErrorIs(t, err, ErrPreflightTokenInvalid)
	})

	t.Run("source mismatch", func(t *testing.T) {
		token := preflightToken(buyerID, uuid.New(), 1_000_000, 1_100_000)
		svc, _ := newPreflightService(0, &stubBuyerKYCGuard{approved: false})
		svc.tokenRepo = &preflightTokenRepo{token: token}
		_, err := svc.PreflightPurchase(context.Background(), &kycGateTx{}, PurchasePreflightInput{
			BuyerID: buyerID, SourceType: entity.OrderSourceForSale, SourceID: sourceID, PricingTokenID: &tokenID,
		})
		require.ErrorIs(t, err, ErrPreflightTokenInvalid)
	})
}

// ============================================================================
// PREFLIGHT — LOWER BOUND (NO AUTHORITATIVE QUOTE YET)
// ============================================================================

func TestPreflightPurchase_ForSaleLowerBoundIsHonest(t *testing.T) {
	buyerID := uuid.New()
	sourceID := uuid.New()

	cases := []struct {
		name         string
		prior        int64
		price        int64
		approved     bool
		wantReq      bool
		wantDecision string
	}{
		{"product price alone reaches threshold", 0, 1_000_000, false, true, PurchasePreflightDecisionRequired},
		{"prior plus product price reaches threshold", 600_000, 500_000, false, true, PurchasePreflightDecisionRequired},
		{"below threshold but shipping unknown", 0, 500_000, false, false, PurchasePreflightDecisionUndetermined},
		{"approved is eligible even with unknown shipping", 0, 500_000, true, false, PurchasePreflightDecisionEligible},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newPreflightService(tc.prior, &stubBuyerKYCGuard{approved: tc.approved})
			svc.forSaleRepo = &preflightForSaleRepo{item: &forSaleentity.ForSale{
				ID:                sourceID,
				Status:            forSaleentity.ForSaleStatusActive,
				QuantityAvailable: 10,
				PricePerUnit:      money.New(tc.price),
			}}

			res, err := svc.PreflightPurchase(context.Background(), &kycGateTx{}, PurchasePreflightInput{
				BuyerID: buyerID, SourceType: entity.OrderSourceForSale, SourceID: sourceID, Quantity: 1,
			})
			require.NoError(t, err)
			assert.Equal(t, tc.wantReq, res.KYCRequired)
			assert.Equal(t, tc.wantDecision, res.Decision)
			assert.False(t, res.Exact, "without a pricing token the amount is a lower bound")
			assert.Equal(t, tc.price, res.CurrentBase)
		})
	}
}

func TestPreflightPurchase_NegotiationUsesAcceptedPrice(t *testing.T) {
	buyerID := uuid.New()
	sourceID := uuid.New()
	negotiationID := uuid.New()
	accepted := int64(500_000)
	expires := time.Now().Add(time.Hour)

	svc, _ := newPreflightService(500_000, &stubBuyerKYCGuard{approved: false})
	svc.forSaleRepo = &preflightForSaleRepo{item: &forSaleentity.ForSale{
		ID:                sourceID,
		Status:            forSaleentity.ForSaleStatusActive,
		QuantityAvailable: 10,
		PricePerUnit:      money.New(2_000_000), // listing price must be ignored
	}}
	svc.negotiationRepo = &preflightNegotiationRepo{session: &negotiationentity.NegotiationSession{
		ID:            negotiationID,
		ForSaleID:     sourceID,
		BuyerID:       buyerID,
		Status:        negotiationentity.NegotiationStatusAccepted,
		AcceptedPrice: &accepted,
		ExpiresAt:     &expires,
	}}

	res, err := svc.PreflightPurchase(context.Background(), &kycGateTx{}, PurchasePreflightInput{
		BuyerID: buyerID, SourceType: entity.OrderSourceForSale, SourceID: sourceID,
		Quantity: 1, NegotiationID: &negotiationID,
	})
	require.NoError(t, err)
	assert.Equal(t, accepted, res.CurrentBase, "the agreed deal price is the canonical basis")
	assert.True(t, res.KYCRequired)
	assert.Equal(t, PurchasePreflightDecisionRequired, res.Decision)
}

func TestPreflightPurchase_AuctionBuyNowUsesServerPrice(t *testing.T) {
	buyerID := uuid.New()
	auctionID := uuid.New()
	buyNow := int64(1_200_000)

	svc, _ := newPreflightService(0, &stubBuyerKYCGuard{approved: false})
	svc.auctionRepo = &preflightAuctionRepo{auction: &auctionentity.Auction{
		ID:          auctionID,
		Status:      auctionentity.StatusActive,
		BuyNowPrice: &buyNow,
	}}

	res, err := svc.PreflightPurchase(context.Background(), &kycGateTx{}, PurchasePreflightInput{
		BuyerID: buyerID, SourceType: entity.OrderSourceAuction, SourceID: auctionID, Quantity: 1,
	})
	require.NoError(t, err)
	assert.Equal(t, buyNow, res.CurrentBase)
	assert.True(t, res.KYCRequired)
}

func TestPreflightPurchase_NoOrderIsCreatedOrMutated(t *testing.T) {
	buyerID := uuid.New()
	sourceID := uuid.New()
	repo := &preflightOrderRepo{prior: 500_000}
	svc := &OrderPreflightService{
		orderRepo:     repo,
		buyerKYCGuard: &stubBuyerKYCGuard{approved: false},
		forSaleRepo: &preflightForSaleRepo{item: &forSaleentity.ForSale{
			ID: sourceID, Status: forSaleentity.ForSaleStatusActive,
			QuantityAvailable: 10, PricePerUnit: money.New(400_000),
		}},
	}

	res, err := svc.PreflightPurchase(context.Background(), &kycGateTx{}, PurchasePreflightInput{
		BuyerID: buyerID, SourceType: entity.OrderSourceForSale, SourceID: sourceID, Quantity: 1,
	})
	require.NoError(t, err)
	assert.False(t, res.KYCRequired) // 500k + 400k < 1M; shipping unknown
	assert.Equal(t, PurchasePreflightDecisionUndetermined, res.Decision)
	assert.Equal(t, 1, repo.sumCalls, "preflight performs only the canonical accumulation read")
}

func TestPreflightPurchase_ReadFailurePropagates(t *testing.T) {
	buyerID := uuid.New()
	sourceID := uuid.New()
	readErr := errors.New("db unavailable")
	repo := &preflightOrderRepo{err: readErr}
	svc := &OrderPreflightService{
		orderRepo:     repo,
		buyerKYCGuard: &stubBuyerKYCGuard{approved: false},
		forSaleRepo: &preflightForSaleRepo{item: &forSaleentity.ForSale{
			ID: sourceID, Status: forSaleentity.ForSaleStatusActive,
			QuantityAvailable: 10, PricePerUnit: money.New(100_000),
		}},
	}
	_, err := svc.PreflightPurchase(context.Background(), &kycGateTx{}, PurchasePreflightInput{
		BuyerID: buyerID, SourceType: entity.OrderSourceForSale, SourceID: sourceID, Quantity: 1,
	})
	require.ErrorIs(t, err, readErr)
}

// ============================================================================
// PREFLIGHT ↔ MUTATION CONSISTENCY
// ============================================================================

func TestPreflightAndCreationShareTheSameCanonicalRule(t *testing.T) {
	// The pure rule is the single decision source. Preflight and creation both
	// branch only on purchaseKYCRequired + the canonical verified predicate.
	for _, tc := range []struct {
		prior, current int64
		wantRequired   bool
	}{
		{0, 999_999, false},
		{0, 1_000_000, true},
		{900_000, 100_000, true},
		{900_000, 99_999, false},
	} {
		assert.Equal(t, tc.wantRequired, purchaseKYCRequired(tc.prior, tc.current))
	}
}

func TestOrderCreationKYCGate_UsesSameRuleAndFailsClosed(t *testing.T) {
	t.Run("below threshold allowed", func(t *testing.T) {
		repo := &preflightOrderRepo{prior: 500_000}
		svc := &OrderCreationService{repo: repo, buyerKYCGuard: &stubBuyerKYCGuard{approved: false}}
		require.NoError(t, svc.enforceOrderCreationKYC(context.Background(), &kycGateTx{}, uuid.New(), 400_000))
	})

	t.Run("at threshold denied without approval", func(t *testing.T) {
		repo := &preflightOrderRepo{prior: 500_000}
		svc := &OrderCreationService{repo: repo, buyerKYCGuard: &stubBuyerKYCGuard{approved: false}}
		err := svc.enforceOrderCreationKYC(context.Background(), &kycGateTx{}, uuid.New(), 500_000)
		require.ErrorIs(t, err, verificationEntity.ErrKYCRequired)
	})

	t.Run("at threshold allowed when approved", func(t *testing.T) {
		repo := &preflightOrderRepo{prior: 500_000}
		svc := &OrderCreationService{repo: repo, buyerKYCGuard: &stubBuyerKYCGuard{approved: true}}
		require.NoError(t, svc.enforceOrderCreationKYC(context.Background(), &kycGateTx{}, uuid.New(), 500_000))
	})

	t.Run("missing guard fails closed at threshold", func(t *testing.T) {
		repo := &preflightOrderRepo{prior: 500_000}
		svc := &OrderCreationService{repo: repo}
		err := svc.enforceOrderCreationKYC(context.Background(), &kycGateTx{}, uuid.New(), 500_000)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "KYC guard not configured")
	})

	t.Run("zero current adds nothing", func(t *testing.T) {
		repo := &preflightOrderRepo{prior: 5_000_000}
		svc := &OrderCreationService{repo: repo}
		require.NoError(t, svc.enforceOrderCreationKYC(context.Background(), &kycGateTx{}, uuid.New(), 0))
		assert.Equal(t, 0, repo.sumCalls)
	})
}
