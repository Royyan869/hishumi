package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/pkg/db"
)

// KYCRequiredLifetimePurchaseThreshold is the agreed lifetime accumulated
// purchase threshold (Rp1,000,000) at which global KYC becomes mandatory before
// a purchase may complete.
//
// The amount is always taken from the persisted canonical order field
// `buyer_funded_base_amount` (product after discount + shipping, platform fee
// excluded). Client-supplied totals are never read.
const KYCRequiredLifetimePurchaseThreshold int64 = 1_000_000

// PurchaseKYCDecision is the one canonical purchase KYC decision shared by Buy
// and Bid (preflight, order creation, purchase completion, bid placement).
type PurchaseKYCDecision struct {
	// Required is true when the lifetime accumulated completed purchases plus
	// the current/proposed purchase base reaches the Rp1,000,000 threshold.
	Required bool
	// Verified is the canonical global KYC result (user_verifications.status ==
	// approved). It is only meaningful when Required is true.
	Verified bool
}

// BuyerKYCGuard is the order lifecycle's read-only view of the canonical global
// user KYC authority. Implemented by the existing VerificationService through
// IsUserVerifiedTx, so Buy and Bid consult exactly the same authority and
// predicate (`user_verifications.status == approved`).
//
// A read error is returned to the caller unchanged in spirit (wrapped for
// context): an infrastructure failure must never be converted into a business
// denial or an approval.
type BuyerKYCGuard interface {
	IsUserVerifiedTx(ctx context.Context, tx db.Tx, userID uuid.UUID) (bool, error)
}

// SetBuyerKYCGuard wires the canonical global KYC authority into the order
// completion lifecycle. Wired once at server boot; the gate fails closed when
// it is absent and the threshold has been reached.
func (s *OrderCompletionService) SetBuyerKYCGuard(guard BuyerKYCGuard) {
	s.buyerKYCGuard = guard
}

// PurchaseKYCRequired is the ONE threshold rule shared by Buy and Bid. Every
// purchase boundary (Buy preflight, order creation, completion, and Bid
// preflight/placement) calls this function; no path may re-implement it.
//
// RULE: KYC is required when the buyer's previous completed purchases plus the
// candidate purchase reach or exceed Rp1,000,000. A non-positive candidate adds
// nothing and never triggers KYC.
func PurchaseKYCRequired(priorCompleted, candidateBuyerFundedBase int64) bool {
	if candidateBuyerFundedBase <= 0 {
		return false
	}
	return priorCompleted+candidateBuyerFundedBase >= KYCRequiredLifetimePurchaseThreshold
}

// purchaseKYCRequired keeps the historical package-local name used by the Buy
// boundaries and their tests. It delegates to the exported canonical rule.
func purchaseKYCRequired(priorCompleted, currentBuyerFundedBase int64) bool {
	return PurchaseKYCRequired(priorCompleted, currentBuyerFundedBase)
}

// LockBuyerPurchaseAccumulation serializes lifetime-accumulation reads for one
// buyer inside the caller's transaction. Both the Buy completion gate and the
// Bid placement gate take this exact namespaced advisory lock before reading
// SumCompletedBuyerFundedBaseTx, so a bid decision can never race a purchase
// completion for the same buyer. The lock is released at commit/rollback.
func LockBuyerPurchaseAccumulation(ctx context.Context, tx db.Tx, buyerID uuid.UUID) error {
	if _, err := tx.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))`,
		"order.purchase.kyc:"+buyerID.String(),
	); err != nil {
		return fmt.Errorf("lock buyer purchase accumulation: %w", err)
	}
	return nil
}

// EvaluatePurchaseKYC is the exported canonical lifetime-accumulation
// evaluation shared by Buy and Bid. It reads the completed accumulation from the
// canonical order repository and, when the threshold is reached (or
// readGuardAlways is set), consults the canonical global KYC authority.
//
// The accumulation query sums every completed order of the buyer regardless of
// source_type (so For Sale and Auction purchases are one lifetime total),
// net of gateway-succeeded refunds per order (floored at zero per order).
//
// `excludeOrderID` exists for the completion boundary: the current order is
// added separately and must not be double-counted from completed history. All
// other boundaries pass uuid.Nil (no current order exists yet).
func EvaluatePurchaseKYC(
	ctx context.Context,
	tx db.Tx,
	repo orderrepository.OrderRepository,
	guard BuyerKYCGuard,
	buyerID uuid.UUID,
	candidateBuyerFundedBase int64,
	excludeOrderID uuid.UUID,
	readGuardAlways bool,
) (PurchaseKYCDecision, error) {
	priorCompleted, err := repo.SumCompletedBuyerFundedBaseTx(ctx, tx, buyerID, excludeOrderID)
	if err != nil {
		return PurchaseKYCDecision{}, err
	}

	decision := PurchaseKYCDecision{
		Required: purchaseKYCRequired(priorCompleted, candidateBuyerFundedBase),
	}
	if !decision.Required && !readGuardAlways {
		return decision, nil
	}

	if guard == nil {
		return PurchaseKYCDecision{}, fmt.Errorf("order: buyer KYC guard not configured; refusing KYC decision")
	}
	verified, err := guard.IsUserVerifiedTx(ctx, tx, buyerID)
	if err != nil {
		return PurchaseKYCDecision{}, fmt.Errorf("check buyer KYC: %w", err)
	}
	decision.Verified = verified
	return decision, nil
}

// evaluatePurchaseKYC keeps the historical package-local name used by the Buy
// boundaries and their tests. It delegates to the exported canonical evaluator.
func evaluatePurchaseKYC(
	ctx context.Context,
	tx db.Tx,
	repo orderrepository.OrderRepository,
	guard BuyerKYCGuard,
	buyerID uuid.UUID,
	currentBuyerFundedBase int64,
	excludeOrderID uuid.UUID,
	readGuardAlways bool,
) (PurchaseKYCDecision, error) {
	return EvaluatePurchaseKYC(
		ctx, tx, repo, guard, buyerID,
		currentBuyerFundedBase, excludeOrderID, readGuardAlways,
	)
}

// enforcePurchaseKYC is the single authoritative KYC gate for Buy completion.
//
// It runs INSIDE the transaction that is about to complete the purchase, after
// the order row is locked and its lifecycle state is validated, and BEFORE any
// escrow release or order status mutation. Therefore a purchase cannot become
// completed without passing this decision.
//
// CONCURRENCY: completions for one buyer take a transaction-scoped PostgreSQL
// advisory lock before reading the accumulated total. The second concurrent
// completion blocks until the first commits and then observes its completed
// order, so concurrent purchases cannot both pass on the same pre-completion
// total. The lock is released automatically at commit or rollback.
func (s *OrderCompletionService) enforcePurchaseKYC(
	ctx context.Context,
	tx db.Tx,
	order *entity.Order,
) error {
	current := order.BuyerFundedBaseAmount.Int64()
	if current <= 0 {
		// A zero-value money base adds nothing to lifetime accumulation.
		// Persisted canonical orders always carry a positive base.
		return nil
	}

	// Serialize all purchase-completion decisions for this buyer. The same
	// canonical lock is taken by PlaceBid, so Bid and Buy never evaluate the
	// same buyer's accumulation from a stale snapshot.
	if err := LockBuyerPurchaseAccumulation(ctx, tx, order.BuyerID); err != nil {
		return err
	}

	decision, err := evaluatePurchaseKYC(
		ctx, tx, s.repo, s.buyerKYCGuard, order.BuyerID,
		current, order.ID, false,
	)
	if err != nil {
		return err
	}
	if decision.Required && !decision.Verified {
		return verificationEntity.ErrKYCRequired
	}
	return nil
}

// enforceOrderCreationKYC applies the SAME canonical Buy rule at the order
// mutation boundary. It prevents a buyer from creating an order that the
// completion boundary would later refuse. The completion boundary remains the
// final authority (including its per-buyer concurrency lock); this early gate is
// fail-closed and transactional but is not the concurrency serialization point.
func (s *OrderCreationService) SetBuyerKYCGuard(guard BuyerKYCGuard) {
	s.buyerKYCGuard = guard
}

func (s *OrderCreationService) enforceOrderCreationKYC(
	ctx context.Context,
	tx db.Tx,
	buyerID uuid.UUID,
	currentBuyerFundedBase int64,
) error {
	if currentBuyerFundedBase <= 0 {
		return nil
	}
	decision, err := evaluatePurchaseKYC(
		ctx, tx, s.repo, s.buyerKYCGuard, buyerID,
		currentBuyerFundedBase, uuid.Nil, false,
	)
	if err != nil {
		return err
	}
	if decision.Required && !decision.Verified {
		return verificationEntity.ErrKYCRequired
	}
	return nil
}
