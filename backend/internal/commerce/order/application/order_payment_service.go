// ⚠️ FINANCIAL RULE:
// All escrow lifecycle operations MUST go through EscrowService.
// Direct state mutation is forbidden.
//
// Order domain is a PRICING SNAPSHOT only.
// Escrow domain is the SINGLE SOURCE OF TRUTH for escrow row state.
// Finance ledger is the SINGLE SOURCE OF TRUTH for money movement.
package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	escrowApp "github.com/hishumi/backend/internal/core/escrow/application"
	"github.com/hishumi/backend/pkg/db"
)

// OrderPaymentService handles payment operations for orders.
//
// ARCHITECTURE (canonical gateway-funded model):
// - Order is a PRICING SNAPSHOT ONLY (immutable after creation)
// - Order does NOT store: EscrowAmount, RefundedAmount, or Discount fields
// - EscrowService is the SINGLE SOURCE OF TRUTH for escrow row state
// - Finance ledger is the SINGLE SOURCE OF TRUTH for money movement
// - This service calculates amounts dynamically from Order snapshots when needed
//
// FinanceReleaseRecorder is the minimal finance-domain dependency required by
// the gateway-aware release path. FinanceService satisfies this interface;
// the indirection keeps OrderPaymentService free of a hard import on the
// finance application package.
type FinanceReleaseRecorder interface {
	RecordOrderRelease(
		ctx context.Context,
		tx db.Tx,
		orderID uuid.UUID,
		sellerID uuid.UUID,
		gross int64,
		commission int64,
		sellerNet int64,
	) error
}

// GatewayRefundInitiator is the minimal RefundService surface required by
// OrderPaymentService to dispatch a canonical gateway-aware system refund.
// Implemented by *refund/application.RefundService.CreateAndDispatchSystemRefund;
// the indirection keeps OrderPaymentService free of a hard import on the
// finance/refund package.
//
// The contract:
//   - synchronous: dispatches the gateway refund inside the caller's tx
//   - idempotent on idempotencyKey: replays return the existing refund row
//   - on dispatch failure: returns a non-nil error AND leaves the refund row
//     at gateway_status=failed so retries are visible
//   - on success: refund row is at gateway_status=pending; canonical ledger
//     reversal + escrow flip happen later via the webhook ack pipeline
type GatewayRefundInitiator interface {
	CreateAndDispatchSystemRefundFlat(
		ctx context.Context,
		tx db.Tx,
		orderID uuid.UUID,
		buyerID uuid.UUID,
		sellerID uuid.UUID,
		adminID uuid.UUID,
		productAmount int64,
		shippingAmount int64,
		pd int64,
		s int64,
		c int64,
		reason string,
		idempotencyKey string,
	) error
}

// EscrowService is the ONLY authority for escrow row state.
// All escrow operations MUST go through EscrowService.
type OrderPaymentService struct {
	escrowService *escrowApp.EscrowService

	// financeRecorder is set after construction via SetFinanceReleaseRecorder.
	// It is required by ReleaseGatewayEscrowToSeller and only that method;
	// other methods on this service work without it.
	financeRecorder FinanceReleaseRecorder

	// gatewayRefundInitiator dispatches platform-initiated gateway refunds.
	// Wired via SetGatewayRefundInitiator. Required by every PAID refund
	// path: when unset, InitiateGatewayRefundForOrder fails closed instead
	// of pretending a refund was issued.
	gatewayRefundInitiator GatewayRefundInitiator
}

// NewOrderPaymentService creates a new OrderPaymentService.
func NewOrderPaymentService(escrowService *escrowApp.EscrowService) *OrderPaymentService {
	return &OrderPaymentService{
		escrowService: escrowService,
	}
}

// SetFinanceReleaseRecorder installs the finance-domain ledger recorder used
// by ReleaseGatewayEscrowToSeller. Call this once during dependency wiring.
// Safe to leave unset only if the gateway-aware release path is not used.
func (s *OrderPaymentService) SetFinanceReleaseRecorder(r FinanceReleaseRecorder) {
	s.financeRecorder = r
}

// SetGatewayRefundInitiator wires the RefundService dependency used to
// dispatch platform-initiated gateway refunds. Required by every PAID
// refund path (resolution / timeout / manual / expire-with-escrow). When
// unset, InitiateGatewayRefundForOrder fails closed.
func (s *OrderPaymentService) SetGatewayRefundInitiator(g GatewayRefundInitiator) {
	s.gatewayRefundInitiator = g
}

// ErrGatewayRefundInitiatorNotConfigured is returned by
// InitiateGatewayRefundForOrder when the dependency has not been wired.
var ErrGatewayRefundInitiatorNotConfigured = fmt.Errorf("gateway refund initiator not configured")

// InitiateGatewayRefundForOrder dispatches a canonical gateway refund for a
// PAID order whose escrow is still in holding state. It MUST be called by
// every platform-initiated refund (resolution settlement, timeout,
// expire-with-escrow, manual admin) BEFORE any escrow primitive flips
// escrow.status, so the gateway-side reversal is in flight when the local
// state moves.
//
// The refund row is created (or located by idempotency key) and the gateway
// API is called synchronously. On dispatch failure the surrounding tx MUST
// be aborted by the caller (return the error up); the local state never
// pretends a refund happened when the gateway refused.
//
// reviewerID is the human admin who decided this refund, recorded as
// refunds.reviewed_by. Automatic platform/system refunds have no human reviewer
// and MUST pass uuid.Nil (persisted as NULL) — auth.SystemCallerID is an
// authorization/audit sentinel and is never a persistable users.id.
// idempotencyKey MUST be deterministic per (orderID, trigger) so replays
// converge to a single refund row.
func (s *OrderPaymentService) InitiateGatewayRefundForOrder(
	ctx context.Context,
	tx db.Tx,
	order *entity.Order,
	reviewerID uuid.UUID,
	refundAmount int64,
	reason string,
	idempotencyKey string,
) error {
	if s.gatewayRefundInitiator == nil {
		return ErrGatewayRefundInitiatorNotConfigured
	}
	// REFUND ECONOMICS: buyer cash refund excludes commission (C) and
	// payment fee (F). Pass the pricing components (PD, S, C) so the
	// gateway refund pipeline can compute proportional commission reversal
	// at ack time.
	// TODO(refund-economics): legacy single-amount callers pass the whole
	// refundAmount as productAmount with shippingAmount=0; they will be
	// migrated to explicit product/shipping split amounts.
	// CANONICAL SNAPSHOT DERIVATION: PD = BuyerFundedBase - S where
	// BuyerFundedBase = (P-D)+S is the persisted, token-validated buyer
	// funding base. orders.discount_amount is NOT authoritative (never
	// persisted).
	//
	// FAIL CLOSED: no fallback to Subtotal (P). PD is derived ONLY through the
	// order entity's canonical derivation; an order without a valid buyer-funded
	// base has no derivable PD and must not dispatch a refund.
	if !order.HasCanonicalMoneyBase() {
		return fmt.Errorf("InitiateGatewayRefundForOrder: canonical money base invalid (order_id=%s total_before_coins=%d shipping=%d) — no P fallback", order.ID.String(), order.BuyerFundedBaseAmount.Int64(), order.ShippingTotal.Int64())
	}
	pd := order.DiscountedProductAmount().Int64()
	sVal := order.ShippingTotal.Int64()
	cVal := order.CommissionAmount.Int64()
	return s.gatewayRefundInitiator.CreateAndDispatchSystemRefundFlat(
		ctx, tx,
		order.ID,
		order.BuyerID,
		order.SellerID,
		reviewerID,
		refundAmount, // productAmount (legacy single-amount callers)
		0,            // shippingAmount (legacy single-amount callers)
		pd,
		sVal,
		cVal,
		reason,
		idempotencyKey,
	)
}

// ============================================================================
// ESCROW OPERATIONS - ESCROW SERVICE REDIRECT
// ============================================================================
// All escrow row operations are handled by EscrowService, which is the
// SINGLE SOURCE OF TRUTH for escrow state.
//
// FINANCIAL AUTHORITY (gateway-funded model):
// - Order domain = pricing snapshot only
// - Escrow domain owns escrow row state (holding / released / refunded)
// - Finance ledger owns money state (GATEWAY_CLEARING, SELLER_PAYABLE, etc.)
// - No user balance is touched by the escrow lifecycle — money
//   physically lives at the platform clearing account.
// ============================================================================

// RefundToBuyer flips the order's escrow to "refunded" without any
// balance mutation. Gateway-side refund issuance (Midtrans) and the matching
// ledger reversal are orchestrated separately via the refund pipeline
// (RefundService.InitiateGatewayRefund + HandleGatewayRefundAck →
// FinanceService.RecordRefundReversal).
//
// Idempotent: if the escrow is already refunded, returns success.
func (s *OrderPaymentService) RefundToBuyer(
	ctx context.Context,
	tx db.Tx,
	order *entity.Order,
) error {
	_, _, err := s.escrowService.RefundGatewayEscrow(ctx, tx, order.ID)
	return err
}

// ReleaseSummary describes the amounts moved by a gateway-aware release.
type ReleaseSummary struct {
	OrderID       uuid.UUID
	SellerID      uuid.UUID
	Gross         int64
	Commission    int64
	SellerNet     int64
	NewlyReleased bool // false if the escrow was already released (idempotent)
}

// ReleaseGatewayEscrowToSeller performs the canonical gateway-aware release.
//
// Flow (single tx, caller-owned):
//  1. Compute gross/commission/sellerNet from the order pricing snapshot.
//  2. Lock + validate + flip escrow.status via EscrowService.ReleaseGatewayEscrow.
//  3. Book finance ledger via FinanceService.RecordOrderRelease (idempotent
//     via UNIQUE idempotency_key="order_release_<order_id>").
//
// IDEMPOTENCY: both the escrow flip and the ledger write are
// idempotent; replays are no-ops.
//
// User balances are NOT touched. The seller's withdrawable surface is
// financial_accounts[SELLER_PAYABLE].
func (s *OrderPaymentService) ReleaseGatewayEscrowToSeller(
	ctx context.Context,
	tx db.Tx,
	order *entity.Order,
) (*ReleaseSummary, error) {
	if s.financeRecorder == nil {
		return nil, fmt.Errorf("ReleaseGatewayEscrowToSeller: finance recorder not configured")
	}

	// CANONICAL ESCROW/RELEASE GROSS: gross = buyer_funded_base_amount = PD + S.
	// Commission C is a seller/platform-side allocation carved out of the
	// buyer-funded pool: sellerNet = gross - C, and the ledger invariant
	// sellerNet + commission == gross holds. The rejected model (gross =
	// P+S+C, treating commission as buyer-funded cash) must not fund the
	// release. The escrow row was created with this same canonical amount at
	// finalization (CreateEscrowFromGatewaySettlement), so ReleaseGatewayEscrow's
	// amount-match guard stays consistent.
	gross := order.BuyerFundedBaseAmount.Int64()
	if gross <= 0 {
		// FAIL CLOSED: no fallback to P+S or P+S+C. Without the persisted
		// canonical buyer-funded base (PD + S) there is no funded gross to
		// release, so no money may move.
		return nil, fmt.Errorf("ReleaseGatewayEscrowToSeller: canonical buyer-funded base invalid (order_id=%s total_before_coins=%d) — refusing to release without the pricing-token base", order.ID.String(), gross)
	}
	commission := order.CommissionAmount.Int64()
	if commission > gross {
		return nil, fmt.Errorf("ReleaseGatewayEscrowToSeller: commission %d exceeds funded gross %d", commission, gross)
	}
	sellerNet := gross - commission

	// Escrow half: lock escrow, validate state/amount, flip status.
	_, newly, err := s.escrowService.ReleaseGatewayEscrow(ctx, tx, order.ID, gross)
	if err != nil {
		return nil, err
	}

	// Finance half: write ledger transaction. Idempotent via UNIQUE key,
	// so calling on an already-released escrow is a safe no-op.
	if err := s.financeRecorder.RecordOrderRelease(
		ctx, tx, order.ID, order.SellerID, gross, commission, sellerNet,
	); err != nil {
		return nil, err
	}

	return &ReleaseSummary{
		OrderID:       order.ID,
		SellerID:      order.SellerID,
		Gross:         gross,
		Commission:    commission,
		SellerNet:     sellerNet,
		NewlyReleased: newly,
	}, nil
}
