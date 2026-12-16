package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	auctionentity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepoImpl "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	forSaleentity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forSaleRepoImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	forSalerepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	negotiationRepoImpl "github.com/hishumi/backend/internal/commerce/negotiation/infrastructure/repository"
	negotiationrepo "github.com/hishumi/backend/internal/commerce/negotiation/repository"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	orderRepoImpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	pricingtokenRepoImpl "github.com/hishumi/backend/internal/pricing/token/infrastructure/repository"
	pricingtokenrepo "github.com/hishumi/backend/internal/pricing/token/repository"
	"github.com/hishumi/backend/pkg/db"
)

// Purchase preflight decisions. Mobile only blocks navigation on "required";
// "undetermined" means the authoritative purchase amount is not available yet
// (no shipping/promo decision), so the checkout boundary must finish the
// decision before an order can be created.
const (
	PurchasePreflightDecisionRequired     = "required"
	PurchasePreflightDecisionEligible     = "eligible"
	PurchasePreflightDecisionUndetermined = "undetermined"
)

var (
	// ErrPreflightTokenInvalid means the supplied pricing token cannot be used
	// for this buyer/source (missing, used, expired, or identity mismatch).
	ErrPreflightTokenInvalid = errors.New("purchase preflight: pricing token is not valid for this purchase")
	// ErrPreflightUnavailable means the sale surface is not currently
	// purchasable, so no KYC decision can be made for it.
	ErrPreflightUnavailable = errors.New("purchase preflight: purchase is not currently available")
)

// AuctionPreflightReader is the narrow read surface needed to resolve an
// auction Buy Now price without consulting any client-supplied amount.
type AuctionPreflightReader interface {
	GetByID(ctx context.Context, tx db.Tx, auctionID uuid.UUID) (*auctionentity.Auction, error)
}

// PurchasePreflightInput identifies the purchase whose KYC requirement must be
// evaluated. It contains no price: every amount is resolved server-side.
type PurchasePreflightInput struct {
	BuyerID       uuid.UUID
	SourceType    entity.OrderSourceType
	SourceID      uuid.UUID
	Quantity      int
	NegotiationID *uuid.UUID
	// PricingTokenID is optional. When present (checkout has an authoritative
	// quote), the token's persisted buyer_funded_base_amount is the exact
	// current purchase amount.
	PricingTokenID *uuid.UUID
}

// PurchasePreflightResult is the canonical read-only preflight answer.
type PurchasePreflightResult struct {
	KYCRequired bool
	Decision    string
	// CurrentBase is the amount used for the decision. For token-based
	// preflight it is the exact persisted buyer_funded_base_amount.
	CurrentBase int64
	// Exact is true when CurrentBase is the authoritative full purchase amount
	// (pricing token). It is false when only the product/agreed price lower
	// bound was available (shipping and promo not yet chosen).
	Exact bool
}

// OrderPreflightService evaluates transaction eligibility WITHOUT mutating any
// order, escrow, ledger, bid, or pricing token state. It reuses the one canonical
// accumulation/threshold rule (evaluatePurchaseKYC) and the one canonical KYC
// authority (user_verifications.status == approved via BuyerKYCGuard). The Bid
// preflight/PlaceBid path consumes the same exported authority.
type OrderPreflightService struct {
	orderRepo       orderrepository.OrderRepository
	forSaleRepo     forSalerepo.ForSaleRepository
	negotiationRepo negotiationrepo.Repository
	auctionRepo     AuctionPreflightReader
	tokenRepo       pricingtokenrepo.PricingTokenRepository
	buyerKYCGuard   BuyerKYCGuard
}

// NewOrderPreflightService builds the preflight reader with the canonical
// repositories. The KYC guard is wired after construction (same lifecycle as the
// transaction gates).
func NewOrderPreflightService() *OrderPreflightService {
	return &OrderPreflightService{
		orderRepo:       orderRepoImpl.NewOrderRepository(),
		forSaleRepo:     forSaleRepoImpl.NewForSaleRepository(),
		negotiationRepo: negotiationRepoImpl.NewNegotiationRepository(),
		auctionRepo:     auctionRepoImpl.NewAuctionRepository(),
		tokenRepo:       pricingtokenRepoImpl.NewPricingTokenRepository(),
	}
}

// SetBuyerKYCGuard wires the canonical global KYC authority.
func (s *OrderPreflightService) SetBuyerKYCGuard(guard BuyerKYCGuard) {
	s.buyerKYCGuard = guard
}

// PreflightPurchase is read-only. It either uses the exact buyer-funded base
// persisted on a pricing token or resolves the canonical product/agreed price as
// a lower bound. It never writes.
func (s *OrderPreflightService) PreflightPurchase(
	ctx context.Context,
	tx db.Tx,
	input PurchasePreflightInput,
) (*PurchasePreflightResult, error) {
	if input.BuyerID == uuid.Nil {
		return nil, fmt.Errorf("purchase preflight: buyer is required")
	}
	if input.SourceID == uuid.Nil {
		return nil, fmt.Errorf("purchase preflight: source is required")
	}

	currentBase, exact, err := s.resolveCurrentBase(ctx, tx, input)
	if err != nil {
		return nil, err
	}

	decision, err := evaluatePurchaseKYC(
		ctx, tx, s.orderRepo, s.buyerKYCGuard, input.BuyerID,
		currentBase, uuid.Nil, true,
	)
	if err != nil {
		return nil, err
	}

	result := &PurchasePreflightResult{
		CurrentBase: currentBase,
		Exact:       exact,
	}
	switch {
	case decision.Verified:
		// Approved global KYC makes any purchase amount eligible.
		result.Decision = PurchasePreflightDecisionEligible
	case decision.Required:
		result.Decision = PurchasePreflightDecisionRequired
		result.KYCRequired = true
	case exact:
		// The exact authoritative amount is below the threshold.
		result.Decision = PurchasePreflightDecisionEligible
	default:
		// Product/agreed price is a lower bound; shipping/promo can still
		// change the final amount. Checkout will re-evaluate with the exact
		// pricing token before an order can be created.
		result.Decision = PurchasePreflightDecisionUndetermined
	}
	return result, nil
}

func (s *OrderPreflightService) resolveCurrentBase(
	ctx context.Context,
	tx db.Tx,
	input PurchasePreflightInput,
) (current int64, exact bool, err error) {
	if input.PricingTokenID != nil && *input.PricingTokenID != uuid.Nil {
		token, err := s.tokenRepo.GetByToken(ctx, tx, *input.PricingTokenID)
		if err != nil {
			return 0, false, err
		}
		if token == nil || token.UserID != input.BuyerID || token.IsUsed {
			return 0, false, ErrPreflightTokenInvalid
		}
		if !token.ExpiresAt.After(time.Now()) {
			return 0, false, ErrPreflightTokenInvalid
		}
		if token.SourceType != string(input.SourceType) || token.SourceID != input.SourceID {
			return 0, false, ErrPreflightTokenInvalid
		}
		if input.Quantity > 0 && token.Quantity != input.Quantity {
			return 0, false, ErrPreflightTokenInvalid
		}
		if input.NegotiationID != nil {
			if token.NegotiationID == nil || *token.NegotiationID != *input.NegotiationID {
				return 0, false, ErrPreflightTokenInvalid
			}
		}
		return token.EscrowAmount.Int64(), true, nil
	}

	quantity := input.Quantity
	if quantity <= 0 {
		quantity = 1
	}

	switch input.SourceType {
	case entity.OrderSourceForSale:
		forSale, err := s.forSaleRepo.GetByID(ctx, tx, input.SourceID)
		if err != nil {
			return 0, false, err
		}
		if forSale == nil || forSale.Status != forSaleentity.ForSaleStatusActive {
			return 0, false, ErrPreflightUnavailable
		}
		if quantity > forSale.QuantityAvailable {
			return 0, false, ErrPreflightUnavailable
		}

		unitPrice := forSale.PricePerUnit.Int64()
		if input.NegotiationID != nil {
			session, err := s.negotiationRepo.GetSession(ctx, tx, *input.NegotiationID)
			if err != nil {
				return 0, false, err
			}
			if session == nil ||
				session.BuyerID != input.BuyerID ||
				session.ForSaleID != forSale.ID ||
				!session.CanSettle() ||
				session.AcceptedPrice == nil {
				return 0, false, ErrPreflightUnavailable
			}
			unitPrice = *session.AcceptedPrice
		}
		return unitPrice * int64(quantity), false, nil

	case entity.OrderSourceAuction:
		auction, err := s.auctionRepo.GetByID(ctx, tx, input.SourceID)
		if err != nil {
			return 0, false, err
		}
		if auction == nil || auction.Status != auctionentity.StatusActive || auction.BuyNowPrice == nil {
			return 0, false, ErrPreflightUnavailable
		}
		return *auction.BuyNowPrice, false, nil

	default:
		return 0, false, ErrPreflightUnavailable
	}
}
