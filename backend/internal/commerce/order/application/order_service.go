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
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	orderRepoImpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	commerceShared "github.com/hishumi/backend/internal/commerce/shared"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	shippingRepoImpl "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	escrowApp "github.com/hishumi/backend/internal/core/escrow/application"
	auditApp "github.com/hishumi/backend/internal/governance/audit/application"
	addressRepo "github.com/hishumi/backend/internal/identity/address/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// OrderService is a facade that delegates to specialized order services.
// It keeps the orchestration layer thin while separating concerns.
type OrderService struct {
	repo              orderrepository.OrderRepository
	creationService   *OrderCreationService
	paymentService    *OrderPaymentService
	completionService *OrderCompletionService
}

// PaymentService returns the underlying OrderPaymentService for late dependency
// wiring (e.g. SetFinanceReleaseRecorder during dependency injection bootstrap).
// Domain logic should NOT use this — call methods on OrderService instead.
func (s *OrderService) PaymentService() *OrderPaymentService {
	return s.paymentService
}

// NewOrderService creates a new OrderService facade with all dependencies.
// Constructor signature remains stable for existing callers.
func NewOrderService(
	accountStatusChecker auth.AccountStatusChecker,
	shippingService *shippingApp.ShippingService,
	outboxRepo *outboxRepo.OutboxRepository,
	configService *platformconfigApp.ConfigService,
	roleChecker orderSellerAuthorityTxChecker,
	actorResolver capabilityEntity.ActorResolver, // SERVICE LAYER ENFORCEMENT
	auditService *auditApp.AuditService, // OBSERVABILITY: Audit service
	productShippingRepo shippingRepoImpl.ProductShippingSetupRepository, // DI: Product shipping options
	escrowService *escrowApp.EscrowService, // CANONICAL: escrow lifecycle authority
	shippingQuoteService ShippingQuoteService, // HARD FIX: Shipping quote reactivation
) *OrderService {
	// Create payment service first (needed by other services)
	paymentService := NewOrderPaymentService(escrowService)

	// Create specialized services
	creationService := NewOrderCreationService(
		accountStatusChecker,
		shippingService,
		outboxRepo,
		configService,
		roleChecker,
		actorResolver,       // SERVICE LAYER ENFORCEMENT
		auditService,        // Pass audit service to creation service
		productShippingRepo, // DI: Product shipping options
		nil,                 // auctionStatusChecker - optional
	)

	completionService := NewOrderCompletionService(
		accountStatusChecker,
		outboxRepo,
		paymentService,
		shippingQuoteService, // HARD FIX: Shipping quote reactivation
		escrowService,        // Canonical escrow authority (settlement assertion + lifecycle guards)
		zap.NewNop(),         // Logger is required but not used in this facade
	)

	return &OrderService{
		repo:              orderRepoImpl.NewOrderRepository(),
		creationService:   creationService,
		paymentService:    paymentService,
		completionService: completionService,
	}
}

// SetCommerceGovRepository wires the canonical commerce restriction repository
// into the order creation path so buyer restriction is enforced inside the
// same transaction as the order mutation.
func (s *OrderService) SetCommerceGovRepository(repo commercegov.Repository) {
	s.creationService.SetCommerceGovRepository(repo)
}

// SetBlockGuard wires the canonical bilateral block authority into the order
// creation path so new buyer↔seller transactions are denied inside the same
// transaction as the order mutation. Fail-closed while unwired.
func (s *OrderService) SetBlockGuard(guard commerceShared.TxBlockAuthority) {
	s.creationService.SetBlockGuard(guard)
}

// SetAuctionObligationRepository wires the canonical locked-Auction
// repository used by CreateFromAuction to prove settlement obligations and bind
// the created order to the auction inside the same transaction. Fail-closed
// while unwired.
func (s *OrderService) SetAuctionObligationRepository(repo AuctionObligationRepository) {
	s.creationService.SetAuctionObligationRepository(repo)
}

// SetPricingTokenLookup wires the persisted pricing-token lookup used by
// CreateFromAuction to verify the authoritative auction pricing snapshot.
// Fail-closed while unwired.
func (s *OrderService) SetPricingTokenLookup(lookup AuctionPricingTokenLookup) {
	s.creationService.SetPricingTokenLookup(lookup)
}

// SetWinningBidLookup wires the authoritative winning-bid resolver used for
// bid-win obligation proof and the Block exception. Fail-closed while unwired.
func (s *OrderService) SetWinningBidLookup(lookup WinningBidLookup) {
	s.creationService.SetWinningBidLookup(lookup)
}

// SetProfileContactResolver wires the canonical profile-contact resolver
// (user_profiles.username + users.phone_number) into order creation so
// sender/recipient snapshots resolve from profiles, never addresses.
func (s *OrderService) SetProfileContactResolver(r ProfileContactResolver) {
	s.creationService.SetProfileContactResolver(r)
}

// SetShippingQuoteService sets the shipping quote service for shipping quote reactivation.
// This allows the service to be wired up after OrderService creation to avoid circular dependencies.
func (s *OrderService) SetShippingQuoteService(shippingQuoteService ShippingQuoteService) {
	s.completionService.shippingQuoteService = shippingQuoteService
}

// SetShippingQuoteCheckoutAuthority wires the SINGLE shipping-quote checkout
// authority into the order-creation path. Wired after construction (same reason
// as SetShippingQuoteService) because the Shipping Quote service is built after
// the order services.
func (s *OrderService) SetShippingQuoteCheckoutAuthority(a ShippingQuoteCheckoutAuthority) {
	s.creationService.SetShippingQuoteCheckoutAuthority(a)
}

// SetCommerceViolationRepo wires the canonical commerce violation/restriction
// repository into the completion path (auction settlement-failure rollback).
func (s *OrderService) SetCommerceViolationRepo(repo commercegov.Repository) {
	s.completionService.SetCommerceViolationRepo(repo)
}

// SetAddressRepo wires the canonical address repository into the completion
// path so stock restoration stamps the latest primary origin onto reactivated
// for_sale rows (GEO-2.2A, best-effort).
func (s *OrderService) SetAddressRepo(repo addressRepo.AddressRepository) {
	s.completionService.SetAddressRepo(repo)
}

// SetBuyerKYCGuard wires the canonical global user KYC authority into the
// purchase-completion lifecycle. Wired after construction because the
// verification service is built later in server boot.
func (s *OrderService) SetBuyerKYCGuard(guard BuyerKYCGuard) {
	s.completionService.SetBuyerKYCGuard(guard)
	s.creationService.SetBuyerKYCGuard(guard)
}

// SetRefundReleaseGuard wires the canonical refund release guard into the
// completion path.
//
// Blocks completion while a refund must still be respected: money owed to the
// buyer has not settled at the gateway, or the refund decision is still open
// inside the order's own refund window. Fail-closed: the completion service
// REFUSES to complete when this guard is not wired.
func (s *OrderService) SetRefundReleaseGuard(guard RefundReleaseGuard) {
	s.completionService.refundReleaseGuard = guard
}

// GetOrder retrieves an order by ID.
func (s *OrderService) GetOrder(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) (*entity.Order, error) {
	return s.repo.GetByID(ctx, tx, orderID)
}

// GetOrderForValidation retrieves an order's buyer and seller IDs for ownership validation.
// Used by support domain to verify ticket creation is linked to a valid order.
func (s *OrderService) GetOrderForValidation(
	ctx context.Context,
	orderID uuid.UUID,
) (buyerID, sellerID uuid.UUID, err error) {
	order, err := s.repo.GetByID(ctx, nil, orderID)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	return order.BuyerID, order.SellerID, nil
}

// ============================================================================
// ORDER CREATION METHODS (delegated to OrderCreationService)
// ============================================================================

// CreateFromAuction creates an order from a completed auction.
func (s *OrderService) CreateFromAuction(
	ctx context.Context,
	tx db.Tx,
	input CreateFromAuctionInput,
) (*entity.Order, error) {
	return s.creationService.CreateFromAuction(ctx, tx, input)
}

// CreateFromSaleSurface creates a direct purchase order from a sale surface.
// Supports optional negotiation context via Input.NegotiationID field.
func (s *OrderService) CreateFromSaleSurface(
	ctx context.Context,
	tx db.Tx,
	input CreateFromSaleSurfaceInput,
) (*entity.Order, error) {
	return s.creationService.CreateFromSaleSurface(ctx, tx, input)
}

// AuthorizeOrderRecovery revalidates the authenticated actor before an
// idempotent or used-token replay returns an existing order.
func (s *OrderService) AuthorizeOrderRecovery(
	ctx context.Context,
	tx db.Tx,
	actorID uuid.UUID,
	order *entity.Order,
) error {
	return s.creationService.AuthorizeOrderRecovery(ctx, tx, actorID, order)
}

// ============================================================================
// ORDER COMPLETION METHODS (delegated to OrderCompletionService)
// ============================================================================

// MarkPaid transitions an order from pending to paid.
func (s *OrderService) MarkPaid(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) error {
	return s.completionService.MarkPaid(ctx, tx, orderID)
}

// MarkShipped transitions an order from paid to shipped.
//
// SHIPPING PROOF REQUIREMENTS (STRICT - NO FAKE SHIPMENT):
// - proofType: REQUIRED - "tracking" | "phone" | "manual"
// - shippingReference: REQUIRED for tracking/phone types
// - shippingProofMedia: REQUIRED for manual type
// - note: Optional shipping note
func (s *OrderService) MarkShipped(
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
	return s.completionService.MarkShipped(ctx, tx, callerID, orderID, idempotencyKey, proofType, shippingReference, shippingProofMedia, note)
}

// Complete completes an order and releases escrow to seller.
// B4A: This is the canonical "Terima Barang" path — buyer's single-click final acceptance.
func (s *OrderService) Complete(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	orderID uuid.UUID,
	idempotencyKey string,
) error {
	return s.completionService.Complete(ctx, tx, callerID, orderID, idempotencyKey)
}

// CompleteDueAutoRelease is the canonical auto-release execution path. It
// re-validates the current buyer-protection deadline inside the completion
// transaction; the worker's candidate selection is not authorization.
func (s *OrderService) CompleteDueAutoRelease(ctx context.Context, tx db.Tx, orderID uuid.UUID) error {
	return s.completionService.CompleteDueAutoRelease(ctx, tx, orderID)
}

// CompleteFromResolution is used only by the canonical Resolution Case
// authority to execute a final seller-wins decision.
func (s *OrderService) CompleteFromResolution(ctx context.Context, tx db.Tx, orderID, adminID uuid.UUID) error {
	return s.completionService.CompleteFromResolution(ctx, tx, orderID, adminID)
}

// SetResolutionCaseGuard wires the active-case guard into completion/extension.
func (s *OrderService) SetResolutionCaseGuard(guard ResolutionCaseGuard) {
	s.completionService.SetResolutionCaseGuard(guard)
}

// ExtendConfirmation extends the confirmation window for a shipped order.
func (s *OrderService) ExtendConfirmation(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	orderID uuid.UUID,
	idempotencyKey string,
) error {
	return s.completionService.ExtendConfirmation(ctx, tx, callerID, orderID, idempotencyKey)
}

// Cancel cancels an order and refunds escrow to buyer.
// reason is the optional buyer-supplied free text from the manual cancel
// dialog (empty → NULL; owner canonical 3C-2).
func (s *OrderService) Cancel(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	idempotencyKey string,
	callerID uuid.UUID,
	reason string,
) error {
	return s.completionService.Cancel(ctx, tx, orderID, idempotencyKey, callerID, reason)
}

// CancelOverdue allows buyer to cancel an order that is overdue for shipment.
// 🔥 PHASE 3: BUYER FORCE ACTION
// This method allows buyers to cancel orders when seller has not shipped
// within the ReadyToShipBy + grace period deadline.
// reason is the optional buyer-supplied free text from the manual overdue
// cancel dialog (worker/system paths pass "" → NULL).
func (s *OrderService) CancelOverdue(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	idempotencyKey string,
	callerID uuid.UUID,
	reason string,
) error {
	return s.completionService.CancelOverdue(ctx, tx, orderID, idempotencyKey, callerID, reason)
}

// Expire expires an order when payment times out.
func (s *OrderService) Expire(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
) error {
	return s.completionService.Expire(ctx, tx, orderID)
}

// SyncRefundSettlementFromGatewayAck is the order-domain authority hook used
// by refund webhook ack handling to sync order.status (the escrow flip is
// performed by the refund pipeline on the escrows table — sole authority).
// refundID is accepted for trace parity with caller context.
func (s *OrderService) SyncRefundSettlementFromGatewayAck(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	_ uuid.UUID,
	fullyRefunded bool,
	occurredAt time.Time,
) error {
	return s.completionService.SyncRefundSettlementFromGatewayAck(
		ctx, tx, orderID, fullyRefunded, occurredAt,
	)
}
