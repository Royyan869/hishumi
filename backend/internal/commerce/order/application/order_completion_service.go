// âš ï¸ FINANCIAL RULE:
// All escrow lifecycle operations MUST go through EscrowService.
// Direct state mutation is forbidden.
//
// Order domain is a PRICING SNAPSHOT only.
// Escrow domain is the SINGLE SOURCE OF TRUTH for escrow row state.
// Finance ledger is the SINGLE SOURCE OF TRUTH for money movement.
package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"strings"
	"time"

	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepoImpl "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	forsaleentity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forSaleRepoImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	forSalerepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	orderRepoImpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	escrowApp "github.com/hishumi/backend/internal/core/escrow/application"
	supportRepoImpl "github.com/hishumi/backend/internal/governance/support/infrastructure/repository"
	supportrepo "github.com/hishumi/backend/internal/governance/support/repository"
	addressRepo "github.com/hishumi/backend/internal/identity/address/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	paymentRepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/events"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// ErrFinalRefundDecisionOwesBuyer is returned when escrow is asked to be
// released to the seller while the order's refund process already carries a
// FINAL decision that owes the buyer money (seller ACCEPT, admin buyer-wins, or
// a platform-initiated refund). That decision is final, so the escrow belongs to
// the buyer: paying the seller as well would move the same money twice.
var ErrFinalRefundDecisionOwesBuyer = errors.New(
	"cannot release escrow: the refund decision to pay the buyer is final",
)

// ErrRefundReleaseGuardNotConfigured is returned when Complete() is called
// without a wired RefundReleaseGuard. Fail-closed by design: escrow must not be
// released if the refund guard is absent.
var ErrRefundReleaseGuardNotConfigured = fmt.Errorf(
	"order: refund release guard not configured; cannot complete order safely")

// ============================================================================
// ESCROW AUTHORITY
// ============================================================================
// The escrows table is the SOLE authority for escrow existence/amount/state.
// Order.EscrowStatus (the old persisted projection) has been purged; every
// escrow question is answered by reading the canonical escrow row.

// OrderCompletionService handles order state transitions and completion operations.
//
// ESCROW INTEGRATION:
// - Uses EscrowService to read/flip the canonical escrow row (sole authority)
type OrderCompletionService struct {
	repo                  orderrepository.OrderRepository
	forSaleRepo           forSalerepo.ForSaleRepository
	auctionRepo           *auctionRepoImpl.AuctionRepository // PASS_20B: auction order-binding release on cancel/expire
	commerceViolationRepo commercegov.Repository             // Canonical violation/restriction authority for settlement failure
	ownership             *auth.OwnershipValidator
	accountStatusChecker  auth.AccountStatusChecker
	outboxRepo            *outboxRepo.OutboxRepository
	idempotencyRepo       *idempotencyRepo.Repository
	paymentService        *OrderPaymentService
	paymentRepo           *paymentRepo.PaymentRepository
	supportRepo           supportrepo.Repository
	shippingQuoteService  ShippingQuoteService
	escrowService         *escrowApp.EscrowService // Canonical escrow authority (existence/state reads + lifecycle flips)
	resolutionGuard       ResolutionCaseGuard      // Canonical: active Resolution Case blocks completion
	refundReleaseGuard    RefundReleaseGuard       // Canonical: block release while a refund must be respected
	buyerKYCGuard         BuyerKYCGuard            // Canonical global KYC authority for the Rp1,000,000 purchase threshold
	logger                *zap.Logger
	addressRepo           addressRepo.AddressRepository // GEO-2.2A: optional; stamps restored geo. Nil = skip stamp (legacy/test path).
}

// ResolutionCaseGuard answers whether an order has an active Resolution Case.
type ResolutionCaseGuard interface {
	HasActiveCase(ctx context.Context, tx db.Tx, orderID uuid.UUID) (bool, error)
}

// ErrResolutionCaseActive is returned when completion/release is attempted while
// a Resolution Case is still active.
var ErrResolutionCaseActive = errors.New("order: active resolution case blocks completion")

// ShippingQuoteService defines the interface for shipping quote operations.
type ShippingQuoteService interface {
	ReactivateQuoteIfEligible(ctx context.Context, tx db.Tx, quoteID uuid.UUID) error
	// InvalidateQuotesBySource invalidates eligible quotes for one auction lifecycle.
	InvalidateQuotesBySource(ctx context.Context, tx db.Tx, productID uuid.UUID, sourceType string, sourceID uuid.UUID) error
}

// RefundReleaseGuard answers the ONE question the order lifecycle must ask
// before releasing money to the seller: does this order have a refund that still
// has to be respected?
//
// It blocks when money owed to the buyer has not settled at the gateway yet, or
// when the refund decision is still open while the order's own refund window is
// still open (refundWindowOpen — owned by the order domain via
// Order.IsRefundWindowOpen). Implemented by the refund repository as the SQL
// mirror of refundEntity.Refund.BlocksOrderRelease.
type RefundReleaseGuard interface {
	HasRefundBlockingRelease(ctx context.Context, tx db.Tx, orderID uuid.UUID, refundWindowOpen bool) (bool, error)
}

// reactivateShippingQuoteIfEligible reactivates a USED shipping quote after an
// order failure — but ONLY for fixed-price (for_sale) orders.
//
// QUOTE ISOLATION (canonical auction settlement): auction-sourced orders must
// NEVER reactivate their quote on expiry/cancel/refund. A relist reuses the
// same auction record (source_type=auction, source_id=auction.id), so a
// reactivated old quote would become the current settlement authority for the
// relist. The quote stays a historical record; the next settlement must obtain
// a fresh quote (or normal shipping).
func (s *OrderCompletionService) reactivateShippingQuoteIfEligible(
	ctx context.Context,
	tx db.Tx,
	order *entity.Order,
) {
	if order.SourceType == entity.OrderSourceAuction {
		return
	}
	if order.ShippingQuoteID != nil && *order.ShippingQuoteID != uuid.Nil {
		if err := s.shippingQuoteService.ReactivateQuoteIfEligible(ctx, tx, *order.ShippingQuoteID); err != nil {
			s.logger.Warn("Failed to reactivate shipping quote after order failure",
				zap.String("order_id", order.ID.String()),
				zap.String("shipping_quote_id", order.ShippingQuoteID.String()),
				zap.Error(err),
			)
		}
	}
}

// SetAddressRepo wires the canonical address repository used to stamp the
// seller's current primary origin onto a for_sale row reactivated by stock
// restoration (GEO-2.2A). Called post-construction from serverboot.
// A nil repository preserves the legacy behavior (restore without stamping).
func (s *OrderCompletionService) SetAddressRepo(repo addressRepo.AddressRepository) {
	s.addressRepo = repo
}

// SetCommerceViolationRepo wires the canonical commerce violation/restriction
// repository used when an auction order expires unpaid and its auction
// auto-reschedules. Called post-construction from serverboot.
func (s *OrderCompletionService) SetCommerceViolationRepo(repo commercegov.Repository) {
	s.commerceViolationRepo = repo
}

// NewOrderCompletionService creates a new OrderCompletionService.
func NewOrderCompletionService(
	accountStatusChecker auth.AccountStatusChecker,
	outboxRepo *outboxRepo.OutboxRepository,
	paymentService *OrderPaymentService,
	shippingQuoteService ShippingQuoteService,
	escrowService *escrowApp.EscrowService,
	logger *zap.Logger,
) *OrderCompletionService {
	return &OrderCompletionService{
		repo:                 orderRepoImpl.NewOrderRepository(),
		forSaleRepo:          forSaleRepoImpl.NewForSaleRepository(),
		auctionRepo:          auctionRepoImpl.NewAuctionRepository(),
		ownership:            auth.NewOwnershipValidator(),
		accountStatusChecker: accountStatusChecker,
		outboxRepo:           outboxRepo,
		idempotencyRepo:      idempotencyRepo.NewRepository(),
		paymentService:       paymentService,
		paymentRepo:          paymentRepo.NewPaymentRepository(),
		supportRepo:          supportRepoImpl.NewSupportRepository(),
		shippingQuoteService: shippingQuoteService,
		escrowService:        escrowService, // Canonical escrow authority
		logger:               logger,
	}
}

// SetResolutionCaseGuard wires the canonical Resolution Case guard.
func (s *OrderCompletionService) SetResolutionCaseGuard(guard ResolutionCaseGuard) {
	s.resolutionGuard = guard
}

// MarkPaid transitions an order from pending to paid.
// Locks the row, validates transition, and persists the status update.
//
// UNIFIED SETTLEMENT MODEL V2:
// - ESCROW funding is handled by the canonical finalization service (payment layer)
// - This method ONLY manages order state transitions
// - No ledger entries created here (prevents double escrow posting)
//
// CANONICAL ESCROW ASSERTION: the settlement transaction creates the escrow
// row BEFORE calling this method (same tx). A missing escrow row fails the
// whole settlement — state is never fabricated.
//
// IDEMPOTENCY: If order is already in paid status, returns success immediately.
// This prevents duplicate state transitions on retry.
//
// CRITICAL ORDER:
// 1. Lock order and validate transition
// 2. CRITICAL: Check if order is expired (PHASE 6 DEFENSIVE GUARD)
// 3. Check idempotency (already paid -> return success)
// 4. Assert the canonical escrow row exists (fail-closed)
// 5. Update order status (pending -> paid)
// 6. Emit outbox event
//
// This ensures that if the state update succeeds but outbox fails,
// the outbox worker can still reconcile from the order status.
//
// LEDGER ENTRIES: None (created by PaymentSettlementService.SettlePaymentByID)
func (s *OrderCompletionService) MarkPaid(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) error {
	// Step 1: Lock and validate
	order, err := s.repo.GetForUpdate(ctx, tx, orderID)
	if err != nil {
		return err
	}

	// Step 2: CRITICAL EXPIRY CHECK (PHASE 6 DEFENSIVE GUARD)
	// HARD BLOCK: Cannot mark paid if order is expired
	// This prevents payment after expiry window
	if order.IsExpired() {
		return errors.New("cannot mark paid - order expired")
	}

	// Step 3: IDEMPOTENCY CHECK - If already paid, return success
	if order.Status == entity.StatusPaid {
		// Already in target state - idempotent operation
		return nil
	}

	// Step 4: CANONICAL ESCROW ASSERTION (fail-closed).
	// MarkPaid only runs inside the canonical settlement transaction, after
	// CreateEscrowFromGatewaySettlement has inserted the escrow row in the
	// same tx. A missing escrow row here means the settlement invariant is
	// broken — never fabricate state, fail the whole transaction.
	escrowRow, err := s.escrowService.GetEscrowForOrder(ctx, tx, orderID)
	if err != nil {
		return fmt.Errorf("failed to fetch escrow for order: %w", err)
	}
	if escrowRow == nil {
		return fmt.Errorf("CRITICAL: settled order has no escrow row — settlement invariant broken (order_id=%s)", orderID)
	}

	// Step 5: Update order state
	if err := order.MarkPaid(); err != nil {
		return err
	}

	// No ledger entries here - escrow already funded by PaymentSettlementService
	if err := s.repo.UpdateStatusTx(ctx, tx, order); err != nil {
		return err
	}

	// Settlement success: when this is an auction-sourced order and the auction
	// is still in waiting_settlement, settle the auction to ended atomically
	// with payment success. BOTH sale paths reserve in waiting_settlement:
	// bid-win (winner checkout) and buy-now. Buy Now therefore only becomes a
	// completed sale here — its auction was reserved, not ended, at order
	// creation. An auction already ended/auto-rescheduled is a no-op.
	if order.SourceType == entity.OrderSourceAuction {
		if err := s.settleAuctionOnPaymentSuccess(ctx, tx, order); err != nil {
			return err
		}
	}

	// Step 5: Emit outbox event
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(events.EventOrderPaid, order.ID, buildOrderPayload(order))); err != nil {
		return err
	}

	return nil
}

// settleAuctionOnPaymentSuccess settles an auction reservation
// (waiting_settlement) to ended once its bound order is paid. This covers BOTH
// sale paths — a bid-win winner checkout and a Buy Now purchase — because both
// reserve the auction in waiting_settlement and only become a completed sale on
// payment settlement. Idempotent: an auction already ended (or auto-rescheduled
// by a concurrent expiry) is a no-op.
func (s *OrderCompletionService) settleAuctionOnPaymentSuccess(
	ctx context.Context,
	tx db.Tx,
	order *entity.Order,
) error {
	auction, err := s.auctionRepo.GetForUpdate(ctx, tx, order.SourceID)
	if err != nil {
		return fmt.Errorf("failed to lock auction for payment settlement: %w", err)
	}
	if auction.Status != auctionEntity.StatusWaitingSettlement {
		// Already ended or auto-rescheduled by a concurrent expiry — nothing
		// to settle. The settlement_method recorded when the auction was
		// reserved (bid_win / buy_now) is preserved on the ended row.
		return nil
	}
	if err := auction.Settle(); err != nil {
		return fmt.Errorf("failed to settle auction on payment success: %w", err)
	}
	if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
		return fmt.Errorf("failed to persist auction settlement: %w", err)
	}
	return nil
}

// MarkShipped transitions an order from paid to shipped.
// AUTHORIZATION: Only the seller can mark an order as shipped, or system caller.
//
// SHIPPING PROOF REQUIREMENTS (STRICT - NO FAKE SHIPMENT):
// - proofType: REQUIRED - "tracking" | "phone" | "manual"
// - shippingReference: REQUIRED for tracking/phone types
// - shippingProofMedia: REQUIRED for manual type
// - note: Optional shipping note
//
// BUSINESS RULE: Auto-complete timer starts when seller marks order as shipped.
//
// IDEMPOTENCY: Uses idempotencyKey to ensure safe retries.
// If a record with the same idempotency key exists, returns nil (operation already performed).
// The idempotency check is performed inside the transaction for atomicity.
func (s *OrderCompletionService) MarkShipped(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	orderID uuid.UUID,
	idempotencyKey string,
	proofType *string,
	shippingReference *string,
	shippingProofMedia *string,
	note *string,
) error {
	// ============================================================
	// STEP 1: IDEMPOTENCY CHECK (inside transaction)
	// ============================================================
	operation := fmt.Sprintf("order.shipped.%s", orderID.String())
	if err := s.idempotencyRepo.TryInsert(ctx, tx, idempotencyKey, operation, orderID); err != nil {
		if errors.Is(err, idempotencyRepo.ErrAlreadyExists) {
			// Idempotent - operation already performed
			return nil
		}
		return err
	}

	// Validate caller
	if err := auth.ValidateCaller(callerID); err != nil {
		return err
	}

	// Get order with row lock FIRST (for ban check context)
	order, err := s.repo.GetForUpdate(ctx, tx, orderID)
	if err != nil {
		return err
	}

	// AUTHORIZATION: Only seller can mark as shipped (or system caller)
	if !auth.IsSystemCaller(callerID) && !s.ownership.IsSeller(callerID, order.SellerID) {
		return auth.ErrSellerRequired
	}

	// MODERATION DOMAIN HARD CHECK (STEP 1 & 2):
	// - banned users CANNOT mark shipped
	// - banned seller cannot control order after ban
	// - only system can proceed
	if !auth.IsSystemCaller(callerID) {
		if err := s.accountStatusChecker.EnsureActive(ctx, callerID); err != nil {
			return fmt.Errorf("seller cannot mark shipped: %w", err)
		}
	}

	if err := order.MarkShipped(proofType, shippingReference, shippingProofMedia, note); err != nil {
		return err
	}

	if err := s.repo.UpdateStatusTx(ctx, tx, order); err != nil {
		return err
	}

	// Emit outbox event for order.shipped
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("order.shipped", order.ID, buildOrderPayload(order))); err != nil {
		return err
	}

	return nil
}

// Complete transitions an order from shipped to completed.
// B4A: This is the canonical "Terima Barang" path — buyer's single-click final acceptance.
//
// AUTHORIZATION: Only the buyer can complete an order (releases escrow to seller), or system caller.
//
// CRITICAL IDEMPOTENCY (defense-in-depth):
// 1. LAYER 1 - Idempotency repo: Uses key "order.complete.<order_id>" (if caller provides key)
// 2. LAYER 2 - Service check: Returns success if already completed (no-op)
// 3. LAYER 3 - Ledger idempotency: Uses key "order_release_<order_id>"
// 4. LAYER 4 - Service guard: active Resolution Case check immediately after GetForUpdate (RACE PREVENTION)
// 5. LAYER 5 - Entity guards: order.ValidateComplete() checks shipped-only transition
//
// MULTI-LAYER SAFETY (prevents completing orders under active resolution):
// - Query layer: active resolution cases exclude orders from the auto-complete worker
// - Service layer: HasActiveCase check immediately after GetForUpdate (THIS METHOD)
// - Entity layer: order.ValidateComplete() enforces the shipped-only transition
func (s *OrderCompletionService) Complete(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	orderID uuid.UUID,
	idempotencyKey string,
) error {
	return s.complete(ctx, tx, callerID, orderID, idempotencyKey, false, false, false)
}

// CompleteDueAutoRelease is the ONLY entry point that may auto-release funds
// because a buyer-protection deadline ended.
//
// The worker candidate query is a selection hint, never the release authority:
// the deadline is re-read from the locked order row and compared with the
// database clock inside this transaction. If the buyer extended the window
// after selection, the current deadline is still in the future and completion
// fails closed without touching order state, escrow, or ledger.
func (s *OrderCompletionService) CompleteDueAutoRelease(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) error {
	return s.complete(ctx, tx, auth.SystemCallerID, orderID, "", false, true, false)
}

// CompleteFromResolution is the seller-wins execution entry point used only by
// the Resolution Case authority after a final release decision. It shares the
// exact same escrow/ledger semantics as Complete, but bypasses the active-case
// block because the case itself is the decision being executed.
//
// It also bypasses the ordinary active Support-ticket block: a Support ticket is
// an independent domain and does not override a final Resolution decision that
// releases escrow to the seller. Every other guard (refund release, payment,
// order state, escrow, ledger) remains active.
func (s *OrderCompletionService) CompleteFromResolution(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	adminID uuid.UUID,
) error {
	// Escrow/ledger execution is system-authorized; admin attribution lives on
	// the Resolution Case and its audit events, not on the ledger release.
	_ = adminID
	return s.complete(ctx, tx, auth.SystemCallerID, orderID, "", true, false, true)
}

func (s *OrderCompletionService) complete(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	orderID uuid.UUID,
	idempotencyKey string,
	allowActiveCase bool,
	requireAutoReleaseDeadline bool,
	allowActiveSupportTicket bool,
) error {
	// ============================================================
	// STEP 0: IDEMPOTENCY CHECK (inside transaction)
	// ============================================================
	// B4A: Complete() is now buyer-facing with Idempotency-Key header.
	// Empty key = system/worker caller (uses ledger-level idempotency only).
	if idempotencyKey != "" {
		operation := fmt.Sprintf("order.complete.%s", orderID.String())
		if err := s.idempotencyRepo.TryInsert(ctx, tx, idempotencyKey, operation, orderID); err != nil {
			if errors.Is(err, idempotencyRepo.ErrAlreadyExists) {
				return nil
			}
			return err
		}
	}

	// Validate caller
	if err := auth.ValidateCaller(callerID); err != nil {
		return err
	}

	// Get order with row lock FIRST (for ban check context)
	order, err := s.repo.GetForUpdate(ctx, tx, orderID)
	if err != nil {
		return err
	}

	// IDEMPOTENCY CHECK: If already completed, return success immediately
	// This makes the completion operation safe to retry without side effects
	if order.Status == entity.StatusCompleted {
		// Already in target state - idempotent operation
		return nil
	}

	// AUTO-RELEASE DEADLINE AUTHORITY: the worker's candidate selection is not
	// authorization. Re-read the CURRENT deadline from the locked order row and
	// compare it with the database clock in this transaction. A buyer extension
	// committed after selection changes auto_release_at; this check then fails
	// closed before any order/escrow/ledger mutation.
	if requireAutoReleaseDeadline {
		dbNow, err := currentDatabaseTime(ctx, tx)
		if err != nil {
			return err
		}
		if err := order.ValidateAutoReleaseDue(dbNow); err != nil {
			return err
		}
	}

	// AUTHORIZATION: Only buyer can complete order (or system caller)
	if !auth.IsSystemCaller(callerID) && !s.ownership.IsBuyer(callerID, order.BuyerID) {
		return auth.ErrBuyerRequired
	}

	// MODERATION DOMAIN HARD CHECK (STEP 1 & 2):
	// - banned buyers CANNOT complete orders (release escrow)
	// - banned sellers: system handles completion flow
	// - check BOTH parties for safe completion
	if !auth.IsSystemCaller(callerID) {
		// Check buyer (actor) status
		if err := s.accountStatusChecker.EnsureActive(ctx, callerID); err != nil {
			return fmt.Errorf("buyer cannot complete order: %w", err)
		}

		// seller account security: non-active seller requires system/resolution
		// intervention, never buyer completion as a security bypass.
		sellerStatus, err := s.accountStatusChecker.GetStatus(ctx, order.SellerID)
		if err == nil && sellerStatus != "active" {
			return fmt.Errorf("cannot complete order: seller account is not active, system must handle completion")
		}
	}

	// CANONICAL RESOLUTION GUARD: no completion/release while a Resolution Case
	// is still active (awaiting seller, admin review, or refund settlement
	// pending). CompleteFromResolution is the only bypass and is called only by
	// the Resolution Case authority after a final release decision.
	if !allowActiveCase {
		if s.resolutionGuard == nil {
			return errors.New("order: resolution case guard not configured; refusing unsafe completion")
		}
		activeCase, err := s.resolutionGuard.HasActiveCase(ctx, tx, order.ID)
		if err != nil {
			return fmt.Errorf("check active resolution case: %w", err)
		}
		if activeCase {
			return ErrResolutionCaseActive
		}
	}

	// REFUND DOMAIN GUARD: block release while a refund still has to be
	// respected. Two independent reasons (see RefundReleaseGuard): money owed to
	// the buyer has not settled at the gateway yet (releasing now would pay the
	// same money twice), or the refund decision is still open inside the order's
	// own refund window. Once that window closes the order lifecycle owns the
	// outcome, so an undecided refund no longer freezes the order forever.
	if s.refundReleaseGuard == nil {
		return ErrRefundReleaseGuardNotConfigured
	}
	refundBlocksRelease, err := s.refundReleaseGuard.HasRefundBlockingRelease(
		ctx, tx, order.ID, order.IsRefundWindowOpen(),
	)
	if err != nil {
		return fmt.Errorf("failed to check refund release guard: %w", err)
	}
	if refundBlocksRelease {
		return fmt.Errorf("cannot complete order: refund still blocking release (order_id=%s)", order.ID)
	}

	// SUPPORT DOMAIN GUARD: Block ordinary completion if an active support
	// ticket exists. A final Resolution release is the ONE exception: Support
	// is an independent domain and does not override the Resolution outcome.
	if !allowActiveSupportTicket {
		activeTicketCount, err := s.supportRepo.CountActiveTicketsByOrderID(ctx, tx, orderID)
		if err != nil {
			return fmt.Errorf("failed to check for active support tickets: %w", err)
		}
		if activeTicketCount > 0 {
			return errors.New("cannot complete order: active support ticket exists")
		}
	}

	// PAYMENT STATUS GUARD: Cannot complete order if payment is not confirmed
	// Only allow completion when payment.status is 'settlement' or 'capture'
	payment, err := s.paymentRepo.GetPaymentByReference(ctx, tx, paymentRepo.ReferenceTypeOrder, orderID)
	if err != nil {
		return fmt.Errorf("cannot complete order: payment not found")
	}
	if payment.Status != paymentRepo.PaymentStatusSettlement && payment.Status != paymentRepo.PaymentStatusCapture {
		return fmt.Errorf("cannot complete order: payment not confirmed (current status: %s)", payment.Status)
	}

	// ============================================================
	// STEP 1: VALIDATE ORDER STATE (before any money movement)
	// ============================================================
	// Check that order can be completed (status, resolution, escrow, etc.)
	// This is validation only - no state changes yet
	if err := order.ValidateComplete(); err != nil {
		return err
	}

	// ============================================================
	// BUY KYC GATE (authoritative, inside this transaction)
	// ============================================================
	// Consult the one global user KYC authority when the buyer's completed
	// purchases plus this purchase reach Rp1,000,000. Runs before any escrow
	// release or order mutation, so a purchase cannot complete without it.
	if err := s.enforcePurchaseKYC(ctx, tx, order); err != nil {
		return err
	}

	// ============================================================
	// STEP 2: GATEWAY-AWARE RELEASE
	// ============================================================
	// Locks escrow, validates state and amount, flips
	// escrow.status to 'released', and writes the finance ledger:
	//   GATEWAY_CLEARING -= gross, SELLER_PAYABLE += sellerNet, PLATFORM_REVENUE += commission.
	// Idempotency key (finance ledger): "order_release_<order_id>".
	// No user balance is touched — the canonical seller payable
	// surface is financial_accounts[SELLER_PAYABLE].
	releaseSummary, err := s.paymentService.ReleaseGatewayEscrowToSeller(ctx, tx, order)
	if err != nil {
		return err
	}

	// ============================================================
	// STEP 3: UPDATE ORDER STATE (reflect financial state)
	// ============================================================
	// The escrow flip (holding → released) already happened inside
	// ReleaseGatewayEscrowToSeller in this same transaction — the escrows
	// table is the sole escrow authority. Order status follows.
	order.Status = entity.StatusCompleted
	now := time.Now()
	order.CompletedAt = &now
	order.UpdatedAt = now

	// ========================================================================
	// ORDER COMPLETION REWARD (LOYALTY POINTS)
	// ========================================================================
	// Order completion finalizes the canonical release path. Loyalty-point
	// rewards were removed together with the Coins domain.
	// ========================================================================

	// Persist order status changes
	if err := s.repo.UpdateStatusTx(ctx, tx, order); err != nil {
		return err
	}

	// Emit outbox event for order.completed
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(events.EventOrderCompleted, order.ID, buildOrderPayload(order))); err != nil {
		return err
	}

	// Emit money.released describing the financial split for downstream
	// consumers (analytics, seller earnings, reconcilers). Outbox layer dedups
	// on idempotency_key="money.released.<order_id>" via ON CONFLICT, so
	// re-emits on retried Complete() calls are safe no-ops.
	moneyReleasedPayload, mrErr := json.Marshal(map[string]interface{}{
		"order_id":       order.ID.String(),
		"seller_id":      releaseSummary.SellerID.String(),
		"gross":          releaseSummary.Gross,
		"commission":     releaseSummary.Commission,
		"seller_net":     releaseSummary.SellerNet,
		"newly_released": releaseSummary.NewlyReleased,
		"released_at":    now.UTC().Format(time.RFC3339Nano),
	})
	if mrErr != nil {
		return fmt.Errorf("marshal money.released payload: %w", mrErr)
	}
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(events.EventMoneyReleased, order.ID, moneyReleasedPayload)); err != nil {
		return err
	}

	return nil
}

// currentDatabaseTime reads the authoritative clock inside the caller's
// transaction. The auto-complete worker selects candidates with the database
// clock (`auto_release_at <= NOW()`), so the release decision must compare the
// locked deadline with the same clock source instead of a process-local clock.
func currentDatabaseTime(ctx context.Context, tx db.Tx) (time.Time, error) {
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT NOW()`).Scan(&now); err != nil {
		return time.Time{}, fmt.Errorf("order: read database time: %w", err)
	}
	return now, nil
}

// ExtendConfirmation extends the buyer confirmation period by 3 days.
// AUTHORIZATION: Only the buyer can extend confirmation, or system caller.
//
// BUSINESS RULES:
// - status must be 'shipped'
// - no active Resolution Case
// - confirmation_extension_used must be false
// - auto_release_at must be in the future (now < auto_release_at)
//
// ACTION:
// - auto_release_at += 3 days
// - confirmation_extension_used = true
// - confirmation_extended_at = now()
//
// IDEMPOTENCY: Uses idempotencyKey to ensure safe retries.
func (s *OrderCompletionService) ExtendConfirmation(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	orderID uuid.UUID,
	idempotencyKey string,
) error {
	// ============================================================
	// STEP 1: IDEMPOTENCY CHECK (inside transaction)
	// ============================================================
	operation := fmt.Sprintf("order.extend_confirmation.%s", orderID.String())
	if err := s.idempotencyRepo.TryInsert(ctx, tx, idempotencyKey, operation, orderID); err != nil {
		if errors.Is(err, idempotencyRepo.ErrAlreadyExists) {
			// Idempotent - operation already performed
			return nil
		}
		return err
	}

	// Validate caller
	if err := auth.ValidateCaller(callerID); err != nil {
		return err
	}

	// ACCOUNT STATUS: Check if buyer's account is active (system caller bypasses)
	if !auth.IsSystemCaller(callerID) {
		if err := s.accountStatusChecker.EnsureActive(ctx, callerID); err != nil {
			return err
		}
	}

	// ============================================================
	// STEP 2: LOCK ORDER (FOR UPDATE)
	// ============================================================
	order, err := s.repo.GetForUpdate(ctx, tx, orderID)
	if err != nil {
		return err
	}

	// ============================================================
	// STEP 3: AUTHORIZATION - Only buyer can extend confirmation
	// ============================================================
	if !auth.IsSystemCaller(callerID) && !s.ownership.IsBuyer(callerID, order.BuyerID) {
		return auth.ErrBuyerRequired
	}

	// ============================================================
	// STEP 4: EXTEND CONFIRMATION PERIOD
	// ============================================================
	// An active Resolution Case means the buyer already escalated the problem;
	// extending the ordinary protection window would be a second timeline.
	if s.resolutionGuard == nil {
		return errors.New("order: resolution case guard not configured; refusing extension")
	}
	activeCase, err := s.resolutionGuard.HasActiveCase(ctx, tx, order.ID)
	if err != nil {
		return err
	}
	if activeCase {
		return ErrResolutionCaseActive
	}
	// This validates all business rules and extends auto_release_at by 3 days
	if err := order.ExtendConfirmationPeriod(); err != nil {
		return err
	}

	// ============================================================
	// STEP 5: UPDATE ORDER IN DATABASE
	// ============================================================
	if err := s.repo.UpdateStatusTx(ctx, tx, order); err != nil {
		return err
	}

	// ============================================================
	// STEP 6: EMIT OUTBOX EVENT
	// ============================================================
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(events.EventOrderConfirmationExtended, order.ID, buildOrderPayload(order))); err != nil {
		return err
	}

	return nil
}

// Cancel transitions an order from pending to cancelled.
//
// IDEMPOTENCY: Uses idempotencyKey to ensure safe retries.
// If a record with the same idempotency key exists, returns nil (operation already performed).
// The idempotency check is performed inside the transaction for atomicity.
//
// LOCK HIERARCHY (strict order - MUST NOT reverse):
// 1. Try insert idempotency record (UNIQUE constraint)
// 2. Lock Order (FOR UPDATE)
//
// STOCK RESTORATION:
//   - Restores forSale quantities when order is cancelled
//   - Handles multi-item orders
//   - All operations happen inside same transaction for atomicity
//
// AUTHORIZATION: Only buyer can cancel (or system caller for payment expiry)
// cancelReasonPtr normalizes the optional buyer-supplied cancellation
// reason (owner canonical 3C-2): trimmed empty → NULL; otherwise the
// trimmed text. Oversized input is rejected by the HTTP layer before
// reaching here; the schema CHECK (≤500 chars) is the last line of defense.
func cancelReasonPtr(reason string) *string {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func (s *OrderCompletionService) Cancel(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	idempotencyKey string,
	callerID uuid.UUID,
	reason string,
) error {
	// ============================================================
	// STEP 0: ADVISORY-FIRST ORIGIN RESOLUTION (GEO-2.2A)
	// ============================================================
	// Pre-read immutable order identity, take the seller address advisory
	// lock, and resolve the origin — before any row lock. Business-invalid
	// origin yields origin.valid=false (defer path); infrastructure errors
	// abort here and roll the transaction back.
	origin, err := s.resolveRestoreOrigin(ctx, tx, orderID)
	if err != nil {
		return err
	}

	// ============================================================
	// STEP 1: IDEMPOTENCY CHECK (inside transaction)
	// ============================================================
	operation := fmt.Sprintf("order.cancel.%s", orderID.String())
	if err := s.idempotencyRepo.TryInsert(ctx, tx, idempotencyKey, operation, orderID); err != nil {
		if errors.Is(err, idempotencyRepo.ErrAlreadyExists) {
			// Idempotent - operation already performed
			return nil
		}
		return err
	}

	// ============================================================
	// STEP 2: LOCK ORDER (FOR UPDATE)
	// ============================================================
	order, err := s.repo.GetForUpdate(ctx, tx, orderID)
	if err != nil {
		return err
	}

	// Revalidate the locked order against the pre-read identity used for
	// advisory-first origin resolution. Abort on mismatch.
	if err := revalidateRestoreIdentity(order, origin); err != nil {
		return err
	}

	// ============================================================
	// STEP 3: AUTHORIZATION - Only buyer can cancel order (or system caller)
	// ============================================================
	if !auth.IsSystemCaller(callerID) && !s.ownership.IsBuyer(callerID, order.BuyerID) {
		return auth.ErrBuyerRequired
	}

	// ============================================================
	// STEP 3.5: CANCEL GUARD (EXPLICIT SAFETY CHECK)
	// ============================================================
	// Cannot cancel after order has been shipped
	// This provides an explicit guard on top of the state machine transition check
	if order.Status == entity.StatusShipped {
		return errors.New("cannot cancel order: order already shipped")
	}

	// ============================================================
	// STEP 4: VALIDATE ORDER STATUS TRANSITION
	// ============================================================
	// order.Cancel() enforces: only pending -> cancelled is allowed
	if err := order.Cancel(); err != nil {
		return err
	}

	// ============================================================
	// STEP 5: RESTORE LISTING STOCK
	// ============================================================
	// Restore stock for all forSales in this order
	// This must happen BEFORE updating order status to ensure atomicity
	if err := s.restoreForSaleStock(ctx, tx, order, origin); err != nil {
		return err
	}

	// ============================================================
	// STEP 5.5: REACTIVATE SHIPPING QUOTE IF ELIGIBLE (fixed-price only)
	// ============================================================
	// Quote is marked USED at order creation (checkout), before payment.
	// If buyer cancels from pending, the quote was consumed for an order
	// that was never paid — reactivate so buyer can retry. Auction-sourced
	// orders are excluded (quote isolation: an old auction quote must never
	// become the current settlement authority for a relist).
	s.reactivateShippingQuoteIfEligible(ctx, tx, order)

	// ============================================================
	// STEP 6: UPDATE ORDER STATUS
	// ============================================================
	// OPTIONAL BUYER REASON (owner canonical 3C-2): written in the SAME
	// transaction as the status transition; system paths pass "" → NULL.
	order.CancelReason = cancelReasonPtr(reason)
	if err := s.repo.UpdateStatusTx(ctx, tx, order); err != nil {
		return err
	}

	// ============================================================
	// STEP 7: EMIT OUTBOX EVENT FOR ORDER.CANCELLED
	// ============================================================
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(events.EventOrderCancelled, order.ID, buildOrderPayload(order))); err != nil {
		return err
	}

	return nil
}

// CancelOverdue allows buyer to cancel an order that is overdue for shipment.
//
// ðŸ”¥ PHASE 3: BUYER FORCE ACTION
//
// This method allows buyers to cancel orders when the seller has not shipped
// within the ReadyToShipBy + grace period deadline.
//
// AUTHORIZATION: Only buyer can cancel overdue orders (or system caller)
//
// VALIDATION:
// - Order must be in 'paid' status
// - Order must be overdue (ready_to_ship_by + grace_period < NOW())
// - Caller must be the buyer
//
// ATOMICITY:
// - Idempotent cancellation
// - Restores forSale stock
// - Refunds escrow to buyer (via paymentService)
// - Emits outbox event
func (s *OrderCompletionService) CancelOverdue(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	idempotencyKey string,
	callerID uuid.UUID,
	reason string,
) error {
	// ============================================================
	// STEP 0: ADVISORY-FIRST ORIGIN RESOLUTION (GEO-2.2A)
	// ============================================================
	// Pre-read immutable order identity, take the seller address advisory
	// lock, and resolve the origin — before any row lock. Business-invalid
	// origin yields origin.valid=false (defer path); infrastructure errors
	// abort here and roll the transaction back.
	origin, err := s.resolveRestoreOrigin(ctx, tx, orderID)
	if err != nil {
		return err
	}

	// ============================================================
	// STEP 1: IDEMPOTENCY CHECK (inside transaction)
	// ============================================================
	operation := fmt.Sprintf("order.cancel_overdue.%s", orderID.String())
	if err := s.idempotencyRepo.TryInsert(ctx, tx, idempotencyKey, operation, orderID); err != nil {
		if errors.Is(err, idempotencyRepo.ErrAlreadyExists) {
			// Idempotent - operation already performed
			return nil
		}
		return err
	}

	// ============================================================
	// STEP 2: LOCK ORDER (FOR UPDATE)
	// ============================================================
	order, err := s.repo.GetForUpdate(ctx, tx, orderID)
	if err != nil {
		return err
	}

	// Revalidate the locked order against the pre-read identity used for
	// advisory-first origin resolution. Abort on mismatch.
	if err := revalidateRestoreIdentity(order, origin); err != nil {
		return err
	}

	// ============================================================
	// STEP 3: AUTHORIZATION - Only buyer can cancel overdue order
	// ============================================================
	if !auth.IsSystemCaller(callerID) && !s.ownership.IsBuyer(callerID, order.BuyerID) {
		return auth.ErrBuyerRequired
	}

	// ============================================================
	// STEP 4: VALIDATE ORDER IS OVERDUE
	// ============================================================
	// Check if order is eligible for overdue cancellation
	if !order.IsBuyerEligibleForCancel() {
		return &entity.ErrBuyerNotEligibleForCancel{
			OrderID:        order.ID,
			ReadyToShipBy:  *order.ReadyToShipBy,
			GracePeriodEnd: *order.GetGracePeriodEnd(),
		}
	}

	// ============================================================
	// STEP 5: VALIDATE ORDER STATE (before any money movement)
	// ============================================================
	// Check that order can be cancelled due to timeout
	// This is validation only - no state changes yet
	if err := order.ValidateCancelTimeout(); err != nil {
		return err
	}

	// ============================================================
	// STEP 6: CANONICAL REFUND (gateway dispatch FIRST, escrow flip locally)
	// ============================================================
	// Order was paid (otherwise it would not be eligible for buyer overdue
	// cancel), so escrow exists in holding. Dispatch the canonical gateway
	// refund BEFORE the local escrow flip so we never advance local state
	// without the gateway-side reversal in flight. Ledger reversal happens
	// at webhook ack (FinanceService.RecordRefundReversal).
	// CANONICAL FULL REFUND: buyer-funded base PD+S = buyer_funded_base_amount.
	// P+S is WRONG when D>0. No fallback — 0 is invalid/corrupt, fail closed.
	refundAmount := order.BuyerFundedBaseAmount.Int64()
	if refundAmount <= 0 {
		return fmt.Errorf("refund failed: buyer_funded_base_amount invalid (order_id=%s total_before_coins=%d)", order.ID.String(), refundAmount)
	}
	if err := s.paymentService.InitiateGatewayRefundForOrder(
		ctx, tx, order, uuid.Nil, // automatic system refund — reviewed_by persists as NULL
		refundAmount, "other",
		fmt.Sprintf("system_refund_buyer_overdue_%s", order.ID.String()),
	); err != nil {
		return fmt.Errorf("gateway refund initiation failed: %w", err)
	}

	// Flip local escrow status to refunded. The canonical money movement is
	// the ledger reversal booked at webhook ack; this flip records intent.
	if err := s.paymentService.RefundToBuyer(ctx, tx, order); err != nil {
		return fmt.Errorf("failed to refund escrow: %w", err)
	}

	// ============================================================
	// STEP 7: UPDATE ORDER STATE (reflect financial state)
	// ============================================================
	// The escrow flip (holding → refunded) already happened inside
	// RefundToBuyer in this same transaction — the escrows table is the
	// sole escrow authority. Order status follows.
	order.Status = entity.StatusCancelledTimeout
	order.UpdatedAt = time.Now()

	// ============================================================
	// STEP 9: RESTORE LISTING STOCK
	// ============================================================
	// Restore stock for all forSales in this order
	// This must happen BEFORE updating order status to ensure atomicity
	if err := s.restoreForSaleStock(ctx, tx, order, origin); err != nil {
		return err
	}

	// ============================================================
	// STEP 9.5: REACTIVATE SHIPPING QUOTE IF ELIGIBLE (fixed-price only)
	// ============================================================
	// Seller did not ship, buyer force-cancelled with full refund.
	// Quote was consumed at checkout — reactivate so buyer can retry
	// (auction orders excluded — quote isolation).
	s.reactivateShippingQuoteIfEligible(ctx, tx, order)

	// ============================================================
	// STEP 10: PERSIST ORDER STATE TO DATABASE
	// ============================================================
	// OPTIONAL BUYER REASON (owner canonical 3C-2): the manual overdue
	// self-cancel dialog supplies a reason; the overdue-cancel WORKER
	// passes "" → NULL (never a fabricated user reason).
	order.CancelReason = cancelReasonPtr(reason)
	if err := s.repo.UpdateStatusTx(ctx, tx, order); err != nil {
		return err
	}

	// ============================================================
	// STEP 11: EMIT OUTBOX EVENT FOR ORDER.CANCELLED_TIMEOUT
	// ============================================================
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(events.EventOrderCancelledTimeout, order.ID, buildOrderPayload(order))); err != nil {
		return err
	}

	return nil
}

// Expire transitions an order from pending to expired.
// Called by PaymentExpiryWorker when payment expires.
//
// LOCK HIERARCHY (strict order - MUST NOT reverse):
// 1. Lock Order (FOR UPDATE)
//
// STOCK RESTORATION:
//   - Restores forSale quantities when order expires
//   - Handles multi-item orders
//   - All operations happen inside same transaction for atomicity
//
// IMPORTANT: This does NOT trigger any ledger operations.
// Expired orders have no funds held, so no escrow movement is needed.
func (s *OrderCompletionService) Expire(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) error {
	// ============================================================
	// STEP 0: ADVISORY-FIRST ORIGIN RESOLUTION (GEO-2.2A)
	// ============================================================
	// Pre-read immutable order identity, take the seller address advisory
	// lock, and resolve the origin — before any row lock. Business-invalid
	// origin yields origin.valid=false (defer path); infrastructure errors
	// abort here and roll the transaction back.
	origin, err := s.resolveRestoreOrigin(ctx, tx, orderID)
	if err != nil {
		return err
	}

	// ============================================================
	// STEP 1: LOCK ORDER (FOR UPDATE)
	// ============================================================
	order, err := s.repo.GetForUpdate(ctx, tx, orderID)
	if err != nil {
		return err
	}

	// Revalidate the locked order against the pre-read identity used for
	// advisory-first origin resolution. Abort on mismatch.
	if err := revalidateRestoreIdentity(order, origin); err != nil {
		return err
	}

	// ============================================================
	// STEP 2: VALIDATE ORDER STATUS TRANSITION
	// ============================================================
	// order.MarkExpired() enforces: only pending -> expired is allowed
	if err := order.MarkExpired(); err != nil {
		return err
	}

	// ============================================================
	// STEP 3: RESTORE LISTING STOCK
	// ============================================================
	// Restore stock for all forSales in this order
	// This must happen BEFORE updating order status to ensure atomicity
	if err := s.restoreForSaleStock(ctx, tx, order, origin); err != nil {
		return err
	}

	// ============================================================
	// STEP 3.5: REFUND ESCROW IF ONE EXISTS (CANONICAL GATEWAY-FUNDED MODEL)
	// ============================================================
	// CANONICAL MODEL: escrow is created ONLY when the gateway settles a
	// payment (exactly one escrow row, status=holding). Unpaid orders have
	// NO escrow — expiry of an unpaid order is a pure status transition.
	//
	// Paid expiry-with-escrow MUST refund the buyer:
	//   - dispatch the canonical gateway refund BEFORE the local escrow flip
	//   - if refund fails → entire expiry transaction FAILS (blocking)
	//   - no state: expired + escrow held (money leak is impossible)
	//
	// SAFETY: RefundGatewayEscrow is idempotent
	// - Safe to call multiple times (only succeeds once)
	// - If no escrow exists, returns success (no-op)
	escrowForExpiry, escrowErr := s.escrowService.GetEscrowForOrder(ctx, tx, order.ID)
	if escrowErr != nil {
		return fmt.Errorf("CRITICAL: failed to load escrow for expiry: order_id=%s, error=%w", orderID, escrowErr)
	}
	if escrowForExpiry != nil {
		// CANONICAL FULL REFUND: PD+S = buyer_funded_base_amount. No P+S fallback — 0 is invalid.
		refundAmount := order.BuyerFundedBaseAmount.Int64()
		if refundAmount <= 0 {
			return fmt.Errorf("refund failed: buyer_funded_base_amount invalid (order_id=%s total_before_coins=%d)", order.ID.String(), refundAmount)
		}
		if err := s.paymentService.InitiateGatewayRefundForOrder(
			ctx, tx, order, uuid.Nil, // automatic system refund — reviewed_by persists as NULL
			refundAmount, "other",
			fmt.Sprintf("system_refund_payment_expired_%s", order.ID.String()),
		); err != nil {
			return fmt.Errorf("CRITICAL: gateway refund initiation failed during expiry: order_id=%s, error=%w", orderID, err)
		}
		if err := s.paymentService.RefundToBuyer(ctx, tx, order); err != nil {
			return fmt.Errorf("CRITICAL: escrow refund failed, abort expiry: order_id=%s, error=%w", orderID, err)
		}
	} else {
		s.logger.Info("expiry_no_escrow_canonical_skip",
			zap.String("order_id", orderID.String()),
			zap.String("reason", "payment never settled; no gateway refund needed"),
		)
	}

	// ============================================================
	// STEP 4.5: REACTIVATE SHIPPING QUOTE IF ELIGIBLE (fixed-price only)
	// ============================================================
	// HARD FIX - SHIPPING QUOTE REUSE
	// When order expires, reactivate the shipping quote if it was used.
	// This allows the buyer to reuse the quote for a new order attempt.
	// Auction orders excluded — quote isolation (an expired auction order's
	// quote must not become the current settlement authority for a relist).
	s.reactivateShippingQuoteIfEligible(ctx, tx, order)

	// ============================================================
	// STEP 5: UPDATE ORDER STATUS
	// ============================================================
	if err := s.repo.UpdateStatusTx(ctx, tx, order); err != nil {
		return err
	}

	// ============================================================
	// STEP 6: EMIT OUTBOX EVENT FOR ORDER.EXPIRED
	// ============================================================
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(events.EventOrderExpired, order.ID, buildOrderPayload(order))); err != nil {
		return err
	}

	return nil
}

// SyncRefundSettlementFromGatewayAck syncs order terminal refund status after
// gateway ack has been accepted and reversal booked.
//
// Authority: order domain owns order.status mutation. The escrow flip
// (holding → refunded/released) is performed by the refund gateway-ack
// pipeline in the same transaction (RefundGatewayEscrow /
// PartialRefundGatewayEscrow) — the escrows table is the sole escrow
// authority and is never mirrored onto the order.
// Behavior parity with legacy finance-side SQL:
// - fullyRefunded=true  -> status=refunded
// - fullyRefunded=false -> status=partially_refunded
// - idempotent on already-target state
// - no outbox emission (matches previous behavior)
func (s *OrderCompletionService) SyncRefundSettlementFromGatewayAck(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	fullyRefunded bool,
	occurredAt time.Time,
) error {
	order, err := s.repo.GetForUpdate(ctx, tx, orderID)
	if err != nil {
		return err
	}

	targetStatus := entity.StatusPartiallyRefunded
	if fullyRefunded {
		targetStatus = entity.StatusRefunded
	}

	if order.Status == targetStatus {
		return nil
	}

	if targetStatus == entity.StatusPartiallyRefunded {
		if err := order.MarkPartiallyRefunded(); err != nil {
			return err
		}
	} else {
		if err := order.MarkRefunded(); err != nil {
			return err
		}
	}
	order.UpdatedAt = occurredAt

	return s.repo.UpdateStatusTx(ctx, tx, order)
}

// ============================================================================
// F1 ADVISORY-FIRST ORIGIN RESOLUTION (GEO-2.2A)
//
// ErrOrderIdentityChanged is returned when the locked order's immutable
// identity (seller, source) differs from the pre-read used for advisory-first
// origin resolution. Order identity is creation-immutable (no production
// UPDATE writes seller_id/source_type/source_id), so this is a defensive
// guard: abort and let WithTx retry with a fresh pre-read.
var ErrOrderIdentityChanged = errors.New("order identity changed between pre-read and row lock")

// restoreOriginOutcome carries the advisory-first origin decision for one F1
// restoration. valid=false means business-invalid origin (no primary,
// unavailable, or blank geo) → the order path still completes and the listing
// parks deferred. Infrastructure failures never produce an outcome — they
// return an error and roll the transaction back.
type restoreOriginOutcome struct {
	sellerID   uuid.UUID
	sourceType entity.OrderSourceType
	sourceID   uuid.UUID
	provinceID string
	cityID     string
	valid      bool
}

// resolveRestoreOrigin pre-reads the order's immutable identity (no row lock),
// then acquires the seller address advisory lock and resolves the origin —
// all inside the caller's transaction. Lock order is advisory before any row
// lock, matching the address-mutation path, so no advisory/row lock cycle
// can form between F1 and address writes.
func (s *OrderCompletionService) resolveRestoreOrigin(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) (*restoreOriginOutcome, error) {
	// STEP 0: Pre-read immutable identity without locking. seller_id,
	// source_type and source_id are set once at creation and never updated.
	pre, err := s.repo.GetByID(ctx, tx, orderID)
	if err != nil {
		return nil, fmt.Errorf("pre-read order identity failed: %w", err)
	}
	if pre == nil {
		return nil, fmt.Errorf("pre-read order identity failed: order %s not found", orderID)
	}
	out := &restoreOriginOutcome{
		sellerID:   pre.SellerID,
		sourceType: pre.SourceType,
		sourceID:   pre.SourceID,
	}

	// Advisory-first origin resolution. Business-invalid origin
	// (ErrListingOriginNotConfigured) yields valid=false; any other error is
	// infrastructure and aborts the transaction.
	provinceID, cityID, rerr := commerceshared.ResolveListingOriginForWrite(ctx, tx, s.addressRepo, pre.SellerID)
	if rerr != nil {
		if errors.Is(rerr, commerceshared.ErrListingOriginNotConfigured) {
			return out, nil
		}
		return nil, fmt.Errorf("resolve listing origin for restore failed: %w", rerr)
	}
	out.provinceID = provinceID
	out.cityID = cityID
	out.valid = true
	return out, nil
}

// revalidateRestoreIdentity aborts when the locked order's identity differs
// from the pre-read used for origin resolution.
func revalidateRestoreIdentity(locked *entity.Order, pre *restoreOriginOutcome) error {
	if locked == nil || pre == nil {
		return fmt.Errorf("%w: missing order or pre-read identity", ErrOrderIdentityChanged)
	}
	if locked.SellerID != pre.sellerID ||
		locked.SourceID != pre.sourceID ||
		locked.SourceType != pre.sourceType {
		return fmt.Errorf("%w: order=%s", ErrOrderIdentityChanged, locked.ID)
	}
	return nil
}

// restoreForSaleStock restores stock/inventory binding for an order that is
// being cancelled or expired.
//
// PASS_20B: branches by order.SourceType. Auction orders have no
// for_sales row at all (CreateFromAuction builds a purely in-memory
// ForSale surface for validation, never persists one) — routing them
// through the fixed-price restore path below made forSaleRepo.GetForUpdate
// look up a nonexistent for_sales.id and fail the whole
// Cancel/CancelOverdue/Expire transaction.
//
// Stage 5 (identity convergence): the selling surface is resolved from
// orders.source_type + orders.source_id — never from order_items.product_id,
// which is the Product identity only. order_items.product_id MUST be
// products.id for every order path (FPS, negotiation, auction).

func (s *OrderCompletionService) restoreForSaleStock(
	ctx context.Context,
	tx db.Tx,
	order *entity.Order,
	origin *restoreOriginOutcome,
) error {
	if order.SourceType == entity.OrderSourceAuction {
		return s.releaseAuctionOrderBinding(ctx, tx, order)
	}
	return s.restoreForSaleSurfaceStock(ctx, tx, order, origin)
}

// restoreForSaleSurfaceStock restores stock for the fixed-price forSale
// that sourced an order. This is called when a fixed-price/negotiation order
// is cancelled or expired.
//
// SOURCE RESOLUTION (Stage 5): the forSale is locked via order.SourceID
// (order.source_type = 'for_sale' -> for_sales.id). It is a
// hard error for order_items.product_id to be treated as a selling-surface
// ID — a fixed-price/negotiation order maps to exactly one surface, and that
// surface is orders.source_id. item.Quantity is summed because every item of
// a single-source order belongs to that same surface.
//
// LOCK HIERARCHY (GEO-2.2A advisory-first):
// - Seller address advisory lock already held (resolveRestoreOrigin, STEP 0)
// - Order is already locked (FOR UPDATE) by caller
// - The sourcing forSale is locked (FOR UPDATE) before restoration
//
// IDEMPOTENCY: the caller's idempotency row (Cancel/CancelOverdue) or state
// machine guard (Expire pending→expired) makes repeat calls converge; a
// repeated call after commit never reaches this function twice for the same
// order. A rollback discards the in-memory entity mutation with the tx.
//
// ORIGIN (threaded, never re-resolved here): origin.valid selects the
// governed restoration method for sold listings. Non-sold listings keep the
// legacy quantity-only restore with no status change.
func (s *OrderCompletionService) restoreForSaleSurfaceStock(
	ctx context.Context,
	tx db.Tx,
	order *entity.Order,
	origin *restoreOriginOutcome,
) error {
	// Sum quantities across order items and restore them against the sourcing
	// surface. order_items.product_id is NOT consulted here (Product identity only).
	orderItems, err := s.repo.GetOrderItems(ctx, tx, order.ID)
	if err != nil {
		return err
	}
	// No items means no stock was claimed on this order — nothing to restore
	// (also keeps the shortcut for synthetic/empty orders).
	if len(orderItems) == 0 {
		return nil
	}

	// The sourcing forSale is order.source_id (order.source_type =
	// 'for_sale' -> for_sales.id). Never treat
	// order_items.product_id as a selling-surface ID.
	if order.SourceID == uuid.Nil {
		return fmt.Errorf("fixed-price order has no source_id: order=%s", order.ID)
	}

	// Lock the sourcing forSale (FOR UPDATE).
	forSale, err := s.forSaleRepo.GetForUpdate(ctx, tx, order.SourceID)
	if err != nil {
		return err
	}

	totalQuantity := 0
	for _, item := range orderItems {
		totalQuantity += item.Quantity
	}

	// GEO-2.2A governed restoration. The origin was resolved advisory-first
	// (STEP 0) and the caller revalidated order identity after the order
	// lock — it is never re-resolved here, so no advisory/row lock cycle
	// can form with concurrent address mutations.
	switch {
	case forSale.Status == forsaleentity.ForSaleStatusSold && origin != nil && origin.valid:
		// Valid origin: sold → active, stamp the latest resolved geo.
		if err := forSale.RestoreAndReactivate(totalQuantity); err != nil {
			return err
		}
		forSale.ProvinceID = &origin.provinceID
		forSale.CityID = &origin.cityID
	case forSale.Status == forsaleentity.ForSaleStatusSold:
		// Business-invalid origin (or unwired outcome): sold → deferred.
		// Stock returns, geo fields are preserved untouched for GEO-3
		// history, and the order path still completes.
		if err := forSale.RestoreAndDefer(totalQuantity); err != nil {
			return err
		}
	default:
		// Non-sold listing (e.g. active with remaining stock): legacy
		// quantity-only restore with no status decision. Sold rows can never
		// reach here — both sold branches above are exhaustive.
		if forSale.Status == forsaleentity.ForSaleStatusSold {
			return fmt.Errorf("unreachable sold state in non-sold restore branch: for_sale=%s", forSale.ID)
		}
		if err := forSale.RestoreQuantity(totalQuantity); err != nil {
			return err
		}
		// Opportunistic geo stamp for active listings with a valid origin,
		// preserving the pre-GEO-2.2A behavior. Invalid origin leaves geo
		// untouched (COALESCE preserve in UpdateStock).
		if origin != nil && origin.valid && forSale.Status == forsaleentity.ForSaleStatusActive {
			forSale.ProvinceID = &origin.provinceID
			forSale.CityID = &origin.cityID
		}
	}

	// Persist the stock restoration
	if err := s.forSaleRepo.UpdateStock(ctx, tx, forSale); err != nil {
		return err
	}

	return nil
}

// releaseAuctionOrderBinding handles an auction-sourced order that is being
// cancelled or expired before payment succeeded.
//
// Bid-win checkout: the auction stays in waiting_settlement with OrderID
// bound until payment succeeds. When the bound order is cancelled/expired
// unpaid, the settlement has FAILED: release the binding, record the buyer's
// commerce violation (buyer_bnr), apply/extend the buyer restriction, and
// AUTO-RESCHEDULE the auction (scheduled, start=now) so the same auction
// record re-enters the market on a fresh run. All in the caller's transaction.
//
// Buy-now flow: the auction was RESERVED at order creation (active ->
// waiting_settlement, settlement_method = buy_now), not ended. Cancelling or
// expiring the unpaid order therefore follows the SAME settlement-failure path
// as a bid-win: release the binding and return the auction to the market
// (RescheduleAfterSettlementFailure). A failed Buy Now must never leave the
// item unavailable or falsely reported as sold.
//
// Idempotent: an auction with OrderID already nil or already rescheduled by a
// prior partial attempt is a no-op.
func (s *OrderCompletionService) releaseAuctionOrderBinding(
	ctx context.Context,
	tx db.Tx,
	order *entity.Order,
) error {
	auction, err := s.auctionRepo.GetForUpdate(ctx, tx, order.SourceID)
	if err != nil {
		return fmt.Errorf("failed to lock auction for order release: %w", err)
	}

	if auction.OrderID == nil {
		// Already released (idempotent retry).
		return nil
	}

	// Release the binding first (validates the order actually belongs to this
	// auction).
	if err := auction.ReleaseUnpaidOrder(order.ID); err != nil {
		return fmt.Errorf("failed to release auction order binding: %w", err)
	}

	if auction.Status == auctionEntity.StatusWaitingSettlement {
		// Auction reservation failed (payment window elapsed, buyer cancelled).
		// The buyer violation + restriction is specific to a BID-WIN settlement
		// (the buyer won by bidding and then failed to pay). A Buy Now
		// reservation that lapses is handled as a plain release: the item must
		// simply return to the market without a buyer penalty.
		if auction.SettlementMethod != auctionEntity.SettlementMethodBuyNow {
			if s.commerceViolationRepo == nil {
				return fmt.Errorf("commerce violation repo not wired; cannot auto-reschedule auction %s safely", auction.ID)
			}
			if _, _, err := commercegov.RecordViolationAndRestrict(
				ctx, tx, s.commerceViolationRepo, commercegov.RecordInput{
					UserID:        order.BuyerID,
					ViolationType: commercegov.ViolationBuyerBNR,
					SourceType:    commercegov.SourceTypeAuction,
					SourceID:      auction.ID,
					Reason:        "buyer failed to pay after shipping was resolved (payment window elapsed)",
					Metadata: map[string]any{
						"order_id":             order.ID.String(),
						"shipping_resolved_at": auction.ShippingResolvedAt,
					},
				},
			); err != nil {
				return fmt.Errorf("failed to record buyer violation for expired auction order: %w", err)
			}
		}
		// BOTH sale paths return the auction to the market on settlement
		// failure. RescheduleAfterSettlementFailure (resetForRelist) clears the
		// order binding, winner, bid state AND settlement_method, so the
		// released auction carries no stale outcome.
		if err := auction.RescheduleAfterSettlementFailure(); err != nil {
			return fmt.Errorf("failed to auto-reschedule auction on payment failure: %w", err)
		}
		// CROSS-LIFECYCLE ISOLATION: invalidate all ACTIVE shipping quotes
		// for this product so no stale quote from the previous settlement
		// lifecycle can be used in the next lifecycle.
		if s.shippingQuoteService != nil {
			if err := s.shippingQuoteService.InvalidateQuotesBySource(ctx, tx, auction.ProductID, "auction", auction.ID); err != nil {
				return fmt.Errorf("failed to invalidate shipping quotes on settlement failure: %w", err)
			}
		}
	}

	if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
		return fmt.Errorf("failed to persist auction order release: %w", err)
	}

	return nil
}
