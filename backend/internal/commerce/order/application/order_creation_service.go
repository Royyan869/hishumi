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
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	forSaleRepoImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	forSalerepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	negotiationRepoImpl "github.com/hishumi/backend/internal/commerce/negotiation/infrastructure/repository"
	negotiationRepo "github.com/hishumi/backend/internal/commerce/negotiation/repository"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderRepoImpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	ordermedia "github.com/hishumi/backend/internal/commerce/order/media"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	productRepoImpl "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	productRepo "github.com/hishumi/backend/internal/commerce/product/repository"
	seller "github.com/hishumi/backend/internal/commerce/seller"
	commerceShared "github.com/hishumi/backend/internal/commerce/shared"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	shippingRepoImpl "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	shippingquoteEntity "github.com/hishumi/backend/internal/commerce/shipping/quote/entity"

	sellerRepoImpl "github.com/hishumi/backend/internal/commerce/seller/infrastructure/repository"
	sellerRepo "github.com/hishumi/backend/internal/commerce/seller/repository"
	auditApp "github.com/hishumi/backend/internal/governance/audit/application"
	addressApp "github.com/hishumi/backend/internal/identity/address/application"
	addressentity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepoImpl "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	addressRepo "github.com/hishumi/backend/internal/identity/address/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	userRepo "github.com/hishumi/backend/internal/identity/user/repository"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	"github.com/hishumi/backend/internal/platform/events"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	contentRepoImpl "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	contentrepo "github.com/hishumi/backend/internal/social/post/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

// AuctionStatusChecker is an interface for checking auction status by product ID.
// Used by OrderCreationService to validate product is not in auction settlement.
type AuctionStatusChecker interface {
	GetAuctionStatusByProductID(ctx context.Context, tx db.Tx, productID uuid.UUID) (*string, error)
}

// AuctionObligationRepository is the canonical locked-Auction boundary used by
// OrderCreationService to prove an auction settlement obligation (and to bind
// the created order back onto the auction) inside the order transaction.
// Implemented by the Commerce/Auction repository; nil fails closed.
type AuctionObligationRepository interface {
	GetForUpdate(ctx context.Context, tx db.Tx, auctionID uuid.UUID) (*auctionEntity.Auction, error)
	UpdateTx(ctx context.Context, tx db.Tx, auction *auctionEntity.Auction) error
}

// AuctionPricingTokenLookup is the canonical authoritative pricing source for
// auction checkout: the persisted, locked pricing token row. The request's
// pricing snapshot is verified against this row; nil fails closed.
type AuctionPricingTokenLookup interface {
	GetByTokenForUpdate(ctx context.Context, tx db.Tx, token uuid.UUID) (*pricingtokenentity.PricingToken, error)
}

// CheckoutAddressResolver resolves and validates a buyer's shipping address
// for checkout (ownership + availability). Mirrors AuctionStatusChecker above:
// a minimal local interface for exactly the one method OrderCreationService
// calls, so that *addressApp.AddressService — which has no dependency-injected
// constructor (NewAddressService() hardcodes its own real repository) — can
// still be substituted with a test fake. The concrete *addressApp.AddressService
// satisfies this interface structurally; NewOrderCreationService's wiring is
// unchanged (PHASE 2.5: test coverage).
type CheckoutAddressResolver interface {
	GetAddressForCheckout(ctx context.Context, tx db.Tx, userID, addressID uuid.UUID) (*addressentity.Address, error)
}

// SellerStoreResolver resolves the seller's canonical store name
// (seller_profiles.store_name) at order creation so it can be frozen onto
// the order. Minimal interface (one method) so tests can fake it without a
// live seller repository; the production wiring uses the real seller repo.
type SellerStoreResolver interface {
	GetStoreNameByUserID(ctx context.Context, tx db.Tx, userID uuid.UUID) (string, error)
}

// ShippingQuoteCheckoutAuthority is the ONE authority for shipping-quote
// checkout validation and the ACTIVE -> USED transition. It is implemented by
// the Commerce Shipping Quote service (*shippingQuoteApp.Service). Order
// creation NEVER re-implements quote lifecycle rules; it delegates here inside
// the order's transaction so quote consumption and order mutation are atomic.
type ShippingQuoteCheckoutAuthority interface {
	// ConsumeQuoteForCheckout validates the quote against the expected context
	// and marks it USED in the caller's transaction.
	ConsumeQuoteForCheckout(ctx context.Context, tx db.Tx, in shippingquoteEntity.CheckoutContext) (*shippingquoteEntity.ShippingQuote, error)
	// InvalidateQuotesBySource invalidates eligible quotes for one listing source.
	InvalidateQuotesBySource(ctx context.Context, tx db.Tx, productID uuid.UUID, sourceType string, sourceID uuid.UUID) error
}

// ============================================================================
// PAYMENT EXPIRY CALCULATION (PHASE 2)
// ============================================================================

// SetProfileContactResolver wires the canonical SELLER profile-contact
// resolver (user_profiles.username + users.phone_number) used to freeze the
// order's sender contact. The buyer/recipient contact comes from the explicit
// checkout values and never from this resolver. Wired after construction
// during bootstrap (same reason as SetShippingQuoteCheckoutAuthority): the user
// repository needs *db.DB. Sender creation fail-closes while unwired.
func (s *OrderCreationService) SetProfileContactResolver(r ProfileContactResolver) {
	s.profileContact = r
}

// NewProfileContactResolver builds the production resolver over the real
// user repository. Call it where *db.DB is available (bootstrap) and pass
// the result to SetProfileContactResolver.
func NewProfileContactResolver(repo userRepo.UserRepository) ProfileContactResolver {
	return &profileContactResolver{repo: repo}
}

// sellerStoreResolver is the production SellerStoreResolver: it reads the
// canonical store name from seller_profiles via the real seller repository.
type sellerStoreResolver struct {
	repo sellerRepo.SellerRepository
}

func (r *sellerStoreResolver) GetStoreNameByUserID(ctx context.Context, tx db.Tx, userID uuid.UUID) (string, error) {
	profile, err := r.repo.GetByUserID(ctx, tx, userID)
	if err != nil {
		return "", fmt.Errorf("failed to resolve seller store name: seller_id=%s: %w", userID, err)
	}
	if profile == nil {
		return "", nil
	}
	return profile.StoreName, nil
}

// ProfileContactResolver resolves a user's canonical profile contact identity:
// username from user_profiles.username, phone from users.phone_number. It is
// used ONLY for the order's SELLER/sender snapshot; the recipient contact is
// explicit checkout data and never falls back to this resolver.
// Minimal interface so tests can fake it; production uses the real user repo.
type ProfileContactResolver interface {
	GetContactByUserID(ctx context.Context, tx db.Tx, userID uuid.UUID) (username, phone string, err error)
}

// profileContactResolver is the production ProfileContactResolver.
type profileContactResolver struct {
	repo userRepo.UserRepository
}

func (r *profileContactResolver) GetContactByUserID(ctx context.Context, tx db.Tx, userID uuid.UUID) (string, string, error) {
	user, err := r.repo.GetByID(ctx, tx, userID)
	if err != nil {
		return "", "", fmt.Errorf("failed to resolve user contact: user_id=%s: %w", userID, err)
	}
	if user == nil {
		return "", "", fmt.Errorf("user not found for contact: user_id=%s", userID)
	}
	profile, err := r.repo.GetProfileByID(ctx, tx, userID)
	if err != nil {
		return "", "", fmt.Errorf("failed to resolve user profile contact: user_id=%s: %w", userID, err)
	}
	var username, phone string
	if profile != nil && profile.Username != nil {
		username = *profile.Username
	}
	if user.PhoneNumber != nil {
		phone = *user.PhoneNumber
	}
	return username, phone, nil
}

// Payment method constants
const (
	PaymentMethodInstant = "instant" // QRIS, e-wallet (GoPay, OVO, Dana)
	PaymentMethodVA      = "va"      // Bank Transfer (Virtual Account)
	PaymentMethodRetail  = "retail"  // Alfamart/Indomaret
	PaymentMethodDefault = "default" // Unbound/unknown payment path
)

// PaymentMethodClassForCode maps the canonical payment_methods.method_code —
// the identity actually bound to the order (orders.payment_method_code) — to
// the expiry class consumed by calculatePaymentExpiry.
//
// This is the ONE mapping between payment-method identity and payment-window
// policy. Order creation resolves the method from the canonical table and
// writes the resulting class onto PricingSnapshot.PaymentMethod, so expiry is
// never derived from the unbound "default" placeholder.
//
// Unknown/new codes fail closed to the conservative default window until a
// class is assigned here.
func PaymentMethodClassForCode(methodCode string) string {
	switch methodCode {
	case "bank_transfer":
		return PaymentMethodVA
	case "convenience_store":
		return PaymentMethodRetail
	case "qris", "credit_card", "dana", "gopay", "ovo", "shopeepay":
		return PaymentMethodInstant
	default:
		return PaymentMethodDefault
	}
}

// calculatePaymentExpiry returns the payment expiry time based on payment method.
//
// PAYMENT EXPIRY RULES:
// - instant (QRIS, e-wallet): 15 minutes
// - va (Bank Transfer): 1 hour
// - retail (Alfamart/Indomaret): 6 hours
// - default: 30 minutes
//
// CRITICAL: This is the SINGLE SOURCE OF TRUTH for payment expiry calculation.
// All order creation paths MUST use this function.
func calculatePaymentExpiry(paymentMethod string, createdAt time.Time) time.Time {
	switch paymentMethod {
	case PaymentMethodInstant:
		return createdAt.Add(15 * time.Minute)
	case PaymentMethodVA:
		return createdAt.Add(1 * time.Hour)
	case PaymentMethodRetail:
		return createdAt.Add(6 * time.Hour)
	default:
		return createdAt.Add(30 * time.Minute) // Default expiry window
	}
}

// orderSellerAuthorityTxChecker is the narrow Commerce/Seller authority
// surface consumed by order creation. The verdict MUST be evaluated inside
// the caller's transaction through the canonical RoleCheckerDB adapter.
type orderSellerAuthorityTxChecker interface {
	HasActiveSellerCapabilityTx(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (bool, error)
}

// OrderCreationService handles order creation operations.
//
// MARKET AUTHORITY ENFORCEMENT (PHASE 1B):
//   - Buyers cannot create new-sale orders from sellers without market authority
//   - Existing transaction obligations (bid-win settlement) complete without
//     requiring new seller market authority
type OrderCreationService struct {
	repo                   orderrepository.OrderRepository
	forSaleRepo            forSalerepo.ForSaleRepository
	productRepo            productRepo.ProductRepository
	negotiationRepo        negotiationRepo.Repository
	productShippingRepo    shippingRepoImpl.ProductShippingSetupRepository
	shippingQuoteAuthority ShippingQuoteCheckoutAuthority // ONE authority for quote checkout validation + use
	shippingService        *shippingApp.ShippingService
	addressService         CheckoutAddressResolver       // See CheckoutAddressResolver doc for why this is an interface
	addressRepo            addressRepo.AddressRepository // For fetching farm address (shipping origin)
	sellerStore            SellerStoreResolver           // For freezing seller_profiles.store_name (store snapshot)
	profileContact         ProfileContactResolver        // For the SENDER (seller) contact only
	ownership              *auth.OwnershipValidator
	accountStatusChecker   auth.AccountStatusChecker
	roleChecker            orderSellerAuthorityTxChecker
	actorResolver          capabilityEntity.ActorResolver // SERVICE LAYER ENFORCEMENT
	outboxRepo             *outboxRepo.OutboxRepository
	configService          *platformconfigApp.ConfigService
	commentRepo            contentrepo.CommentRepository
	auditService           *auditApp.AuditService          // OBSERVABILITY: Audit logging service
	auctionRepo            AuctionStatusChecker            // BNR: Check auction settlement status
	auctionObligationRepo  AuctionObligationRepository     // BID-WIN / AUCTION: locked obligation proof + order binding
	pricingTokenLookup     AuctionPricingTokenLookup       // BID-WIN / AUCTION: authoritative pricing token verification
	commerceGovRepo        commercegov.Repository          // COMMERCE RESTRICTION: canonical restriction checker
	buyerKYCGuard          BuyerKYCGuard                   // Canonical global KYC authority for the Buy threshold
	blockGuard             commerceShared.TxBlockAuthority // BLOCK: bilateral relationship authority for new transactions (fail-closed when unwired)
	winningBidLookup       WinningBidLookup                // Authoritative winning-bid row proof for bid-win obligation + Block exception
}

// WinningBidLookup resolves the authoritative winning-bid record for bid-win
// checkout: the winner's own latest bid on the auction. Implemented by the
// canonical auction bid repository; it proves both the settlement obligation
// (bid row exists with the winning amount) and the Block-exception provenance
// (recorded_at predates the active block episode). A nil lookup fails closed.
type WinningBidLookup interface {
	GetUserLastBidForAuction(ctx context.Context, tx db.Tx, bidderID, auctionID uuid.UUID) (*auctionEntity.AuctionBid, error)
}

// SetBlockGuard wires the canonical bilateral block authority into the order
// creation path. Enforced inside the same transaction as the order mutation
// (lock + check + insert, TOCTOU prevention). Fail-closed: mutations are
// refused while this is unwired.
func (s *OrderCreationService) SetBlockGuard(guard commerceShared.TxBlockAuthority) {
	s.blockGuard = guard
}

// SetAuctionObligationRepository wires the canonical locked-Auction
// repository used to prove auction settlement obligations and bind the created
// order to the auction inside the same transaction. Fail-closed while unwired.
func (s *OrderCreationService) SetAuctionObligationRepository(repo AuctionObligationRepository) {
	s.auctionObligationRepo = repo
}

// SetPricingTokenLookup wires the canonical persisted pricing-token lookup
// used to verify auction pricing snapshots against the authoritative token.
// Fail-closed while unwired.
func (s *OrderCreationService) SetPricingTokenLookup(lookup AuctionPricingTokenLookup) {
	s.pricingTokenLookup = lookup
}

// SetWinningBidLookup wires the authoritative winning-bid resolver used for
// bid-win obligation proof and the Block exception. Fail-closed while unwired.
func (s *OrderCreationService) SetWinningBidLookup(lookup WinningBidLookup) {
	s.winningBidLookup = lookup
}

// NewOrderCreationService creates a new OrderCreationService.
func NewOrderCreationService(
	accountStatusChecker auth.AccountStatusChecker,
	shippingService *shippingApp.ShippingService,
	outboxRepo *outboxRepo.OutboxRepository,
	configService *platformconfigApp.ConfigService,
	roleChecker orderSellerAuthorityTxChecker,
	actorResolver capabilityEntity.ActorResolver, // SERVICE LAYER ENFORCEMENT
	auditService *auditApp.AuditService, // OBSERVABILITY: Audit service
	productShippingRepo shippingRepoImpl.ProductShippingSetupRepository, // DI: Product shipping options
	auctionStatusChecker AuctionStatusChecker, // BNR: Auction status checker (optional)
) *OrderCreationService {
	return &OrderCreationService{
		repo:                orderRepoImpl.NewOrderRepository(),
		forSaleRepo:         forSaleRepoImpl.NewForSaleRepository(),
		productRepo:         productRepoImpl.NewProductRepository(),
		negotiationRepo:     negotiationRepoImpl.NewNegotiationRepository(),
		productShippingRepo: productShippingRepo,
		shippingService:     shippingService,
		addressService:      addressApp.NewAddressService(),
		addressRepo:         addressRepoImpl.NewAddressRepository(),                           // For fetching farm address
		sellerStore:         &sellerStoreResolver{repo: sellerRepoImpl.NewSellerRepository()}, // For freezing store_name
		// profileContact stays nil until SetProfileContactResolver wires the
		// real user repository during bootstrap. Sender resolution fail-closes
		// when unwired — an order without a sender contact must never persist.
		// The RECIPIENT contact does not use this resolver; it is explicit
		// checkout data.
		ownership:            auth.NewOwnershipValidator(),
		accountStatusChecker: accountStatusChecker,
		roleChecker:          roleChecker,
		actorResolver:        actorResolver,
		outboxRepo:           outboxRepo,
		configService:        configService,
		commentRepo:          contentRepoImpl.NewCommentRepository(),
		auditService:         auditService,
		auctionRepo:          auctionStatusChecker,
	}
}

// SetCommerceGovRepository wires the canonical commerce restriction repository
// into the order creation path so buyer restriction can be enforced inside the
// same transaction as the order mutation (TOCTOU prevention).
func (s *OrderCreationService) SetCommerceGovRepository(repo commercegov.Repository) {
	s.commerceGovRepo = repo
}

// SetShippingQuoteCheckoutAuthority wires the ONE Commerce shipping-quote
// checkout authority. It is wired after construction because the Shipping Quote
// service is built after the order services (avoids an import/initialization
// cycle). Checkout that uses a shipping quote FAILS CLOSED when this is not
// wired — it never silently skips quote validation.
func (s *OrderCreationService) SetShippingQuoteCheckoutAuthority(a ShippingQuoteCheckoutAuthority) {
	s.shippingQuoteAuthority = a
}

// requireBuyerNotRestricted checks whether the given buyer has an active
// commerce restriction. Must be called inside the same transaction as the
// order mutation. Returns auth.ErrCommerceRestricted when restricted.
// Fail-closed: an unwired restriction authority denies access.
func (s *OrderCreationService) requireBuyerNotRestricted(ctx context.Context, tx db.Tx, buyerID uuid.UUID) error {
	if s.commerceGovRepo == nil {
		return fmt.Errorf("commerce restriction authority not configured")
	}
	restricted, _, err := commercegov.IsUserRestricted(ctx, tx, s.commerceGovRepo, buyerID)
	if err != nil {
		return fmt.Errorf("commerce restriction check failed: %w", err)
	}
	if restricted {
		return auth.ErrCommerceRestricted
	}
	return nil
}

// requireBidWinBlockEligibility enforces the Owner-selected bid-win exception
// under active block: a bid-win checkout is allowed only when the
// authoritative winning bid was validly recorded BEFORE the currently-active
// bilateral block episode began. Every other outcome — no active block
// proof possible, no winning bid, amount mismatch, unverifiable provenance
// on either side, bid at/after episode start — denies the checkout. Buy
// Now never reaches this path.
//
// The winning-bid obligation proof (row exists, bidder and amount match the
// locked auction) has already run in the same transaction; this function uses
// that verified row for the Block-exception provenance comparison.
//
// Proof sources (both authoritative, read inside the caller's mutation tx
// under the canonical pair lock):
//   - Episode start: the block_episodes row for the canonical pair,
//     written by the database at the 0->1 transition (post-lock statement
//     time) and preserved across directional unblocks; deleted only when
//     the final direction is removed. NULL start = legacy/unverified
//     episode whose true start was destroyed before this authority
//     existed — it can never authorize the exception.
//   - Winning bid: the winner's own latest bid row for this auction; its
//     amount equals the checkout's authoritative winning bid. Its recorded_at
//     is database-generated at INSERT execution (post-lock); NULL =
//     legacy/unverifiable provenance.
//
// Both stamps share one clock authority (the database, post-lock statement
// time), so the strict-before comparison establishes real operation order
// regardless of application clock skew or transaction-start staleness.
//
// Fail-closed: any verification failure denies with an internal error; an
// active block without a qualifying pre-episode winning bid denies with
// *commerceShared.BlockedByRelationshipError (stable 403 denial).
func (s *OrderCreationService) requireBidWinBlockEligibility(
	ctx context.Context,
	tx db.Tx,
	buyerID uuid.UUID,
	sellerID uuid.UUID,
	winningBid int64,
	bid *auctionEntity.AuctionBid,
) error {
	// The caller has already proven the authoritative winning bid row for the
	// locked auction; nil means the proof was not supplied.
	if bid == nil {
		return fmt.Errorf("winning bid proof not supplied; refusing bid-win checkout")
	}

	episodeStart, active, err := commerceShared.ActiveBlockEpisode(ctx, tx, s.blockGuard, buyerID, sellerID)
	if err != nil {
		return err
	}
	if !active {
		return nil
	}
	// Active episode with an unprovable start: legacy episode whose true
	// beginning was destroyed before episode persistence existed. Owner
	// decision: deny — do not guess from user_blocks timestamps.
	if episodeStart == nil {
		return &commerceShared.BlockedByRelationshipError{ActorID: buyerID, CounterpartyID: sellerID}
	}
	// No qualifying provenance, a mismatched amount, or a bid at/after the
	// episode start proves nothing: deny as a block denial (never reveal which
	// side blocked). Strictly-before is required; equality is denied
	// conservatively.
	if bid.Amount != winningBid || bid.RecordedAt == nil || !bid.RecordedAt.Before(*episodeStart) {
		return &commerceShared.BlockedByRelationshipError{ActorID: buyerID, CounterpartyID: sellerID}
	}
	return nil
}

// snapshotOrderMedia freezes the product media authority into the order's
// immutable snapshot. The snapshot stores stable storage references, never the
// resolved/presigned read URL; readers derive the URL through mediaresolve.
func snapshotOrderMedia(product *productentity.Product) []productentity.ProductMedia {
	return ordermedia.SnapshotProductMedia(product)
}

// getOriginRequestTargetID finds the originating request content target for a fixed-price forSale.
// Returns the target_id if the sale surface was created in response to a request.
// Returns uuid.Nil if no request origin is found or on error (non-fatal).
func (s *OrderCreationService) getOriginRequestTargetID(ctx context.Context, tx db.Tx, forSaleID uuid.UUID) uuid.UUID {
	targetID, err := s.commentRepo.FindTargetIDByCommerceReference(ctx, tx, forSaleID)
	if err != nil {
		// Log error but don't fail order creation
		// The request origin is a nice-to-have feature, not critical
		return uuid.Nil
	}
	return targetID
}

// emitChatLinkRequestedEvent inserts an order.chat_link_requested outbox event
// in the order's canonical transaction. The chat domain consumes this event
// asynchronously and idempotently establishes the buyer↔seller direct room and
// sets linked_order_id (LATEST ACTIVE ORDER RULE).
//
// DOCTRINAL POSITION (RUNTIME-INVARIANTS Â§1.2 — A transaction MUST NOT span two
// domain authorities):
//   - chat_rooms is owned by the chat domain (interaction/chat).
//   - Previously this was an inline cross-domain mutation in the order tx.
//   - Now it is an outbox handoff: order tx → outbox event → chat consumer.
//
// FAILURE SEMANTICS (RUNTIME-INVARIANTS Â§6.4 — Eventual consistency):
//   - Chat-link is a UX convenience, not commerce authority.
//   - Order is the source of truth; chat linkage failure does NOT roll back the
//     order. Outbox retries the consumer with exponential backoff; persistent
//     failure goes to DLQ (visible via the observability metrics added in the
//     prior hardening pass). The order remains valid regardless.
//
// REPLAY / IDEMPOTENCY:
//   - The consumer uses chat's existing UNIQUE (participant_a, participant_b,
//     room_type) constraint to avoid duplicate rooms.
//   - Setting linked_order_id to the same orderID twice is a no-op (same value).
//   - Safe under at-least-once delivery (RUNTIME-INVARIANTS Â§3.3).
//
// COMPENSATION:
//   - None needed. linked_order_id naturally rolls forward to the next active
//     order in the same buyer↔seller pair (existing LATEST ACTIVE ORDER RULE).
//     A cancelled order remains linked until the next order overwrites it; this
//     matches the prior inline behaviour.
func (s *OrderCreationService) emitChatLinkRequestedEvent(
	ctx context.Context,
	tx db.Tx,
	order *orderentity.Order,
) error {
	type chatLinkRequestedPayload struct {
		OrderID  string `json:"order_id"`
		BuyerID  string `json:"buyer_id"`
		SellerID string `json:"seller_id"`
	}
	payload, err := json.Marshal(chatLinkRequestedPayload{
		OrderID:  order.ID.String(),
		BuyerID:  order.BuyerID.String(),
		SellerID: order.SellerID.String(),
	})
	if err != nil {
		return fmt.Errorf("marshal chat-link payload: %w", err)
	}

	return s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(events.EventOrderChatLinkRequested, order.ID, payload))
}

// ============================================================================
// UNIFIED SALE-SURFACE VALIDATION FOR CHECKOUT
// ============================================================================

// ValidateSaleSurfaceForCheckoutInput contains parameters for validating a sale surface for checkout.
type ValidateSaleSurfaceForCheckoutInput struct {
	SaleSurface *entity.ForSale // Pre-loaded sale surface (must be locked with FOR UPDATE)
	BuyerID     uuid.UUID       // Buyer user ID
	Quantity    int             // Requested quantity

	// SellerAuthorityAction selects the canonical Commerce/Seller authority
	// requirement for this checkout. Zero value is handled as market entry
	// (fail-closed). Existing won-auction settlement obligations use
	// seller.ActionTransactionObligation; new sales use seller.ActionMarketEntry.
	SellerAuthorityAction seller.AuthorityAction
}

// validateSaleSurfaceForCheckout performs unified validation for all checkout entry paths.
//
// This consolidates validation logic used by:
// - CreateFromSaleSurface (direct checkout with optional negotiation)
// - CreateFromAuction (auction checkout)
//
// VALIDATIONS PERFORMED:
// 1. Sale surface status must be ACTIVE
// 2. Sale surface visibility must be PUBLIC
// 3. Buyer cannot purchase their own sale surface (self-purchase guard)
// 4. Sufficient quantity available
// 5. Auction sale surfaces must have quantity = 1
// 6. Seller must have active market authority (subscription)
//
// âš ï¸ CRITICAL LOCKING REQUIREMENT âš ï¸
// The sale surface passed in MUST already be locked with FOR UPDATE to prevent:
// 1. Race conditions during validation (status changes between check and use)
// 2. Double-spending inventory (multiple orders for same sale surface)
// 3. Price manipulation attacks (price changes after order calculation)
//
// âŒ NEVER bypass this lock - it protects the core commerce invariant
// âœ… ALWAYS use forSaleRepo.GetForUpdate() before calling this method
// âœ… DB constraints are the FINAL GUARD - never disable them
func (s *OrderCreationService) validateSaleSurfaceForCheckout(
	ctx context.Context,
	tx db.Tx,
	input ValidateSaleSurfaceForCheckoutInput,
) error {
	l := input.SaleSurface

	// Guard 1: Sale surface must be active
	if l.Status != entity.ForSaleStatusActive {
		return &entity.ForSaleNotActiveError{Status: l.Status}
	}

	// Guard 2: Public sales remain ordinarily purchasable. A Private sale is
	// purchasable only by its persisted exact recipient, evaluated here against
	// the For Sale row already locked by the caller's order transaction.
	if l.Visibility == entity.ForSaleVisibilityPrivate && !commerceShared.EvaluateForSaleViewAccess(commerceShared.ForSaleViewAccessInput{
		ViewerID:         input.BuyerID,
		SellerID:         l.SellerID,
		RecipientBuyerID: l.RecipientBuyerID,
		Status:           string(l.Status),
		Visibility:       string(l.Visibility),
	}) {
		return &entity.ForSaleNotAvailableError{
			ForSaleID: l.ID,
			Reason:    "buyer is not authorized for this private sale surface",
		}
	}
	if l.Visibility != entity.ForSaleVisibilityPublic && l.Visibility != entity.ForSaleVisibilityPrivate {
		return &entity.ForSaleNotAvailableError{ForSaleID: l.ID, Reason: "sale surface visibility is invalid"}
	}

	// Guard 3: Buyer cannot purchase their own sale surface
	if l.SellerID == input.BuyerID {
		return &orderentity.ErrSelfPurchase{
			BuyerID:  input.BuyerID,
			SellerID: l.SellerID,
			Source:   "checkout",
		}
	}

	// Guard 4: Sufficient quantity available
	if l.QuantityAvailable < input.Quantity {
		return &entity.InsufficientQuantityError{
			Available: l.QuantityAvailable,
			Requested: input.Quantity,
		}
	}

	// Guard 6: CANONICAL SELLER AUTHORITY ACTION
	// New sales (For Sale checkout, auction buy-now) require active market
	// authority evaluated in the caller's transaction. Existing transaction
	// obligations (won-auction settlement) do not require new market
	// authority, so the won order remains fulfillable after subscription
	// expiry. Unknown/zero actions fail closed to market entry.
	authorityAction := input.SellerAuthorityAction
	if authorityAction == "" {
		authorityAction = seller.ActionMarketEntry
	}
	switch authorityAction {
	case seller.ActionTransactionObligation:
		// Existing obligation: seller market authority is not required.
	case seller.ActionMarketEntry:
		if s.roleChecker == nil {
			return fmt.Errorf("seller authority checker not configured")
		}
		hasCapability, err := s.roleChecker.HasActiveSellerCapabilityTx(ctx, tx, l.SellerID)
		if err != nil {
			return fmt.Errorf("failed to verify seller market authority: %w", err)
		}
		if !hasCapability {
			return auth.ErrMarketAuthorityRequired
		}
	default:
		return fmt.Errorf("unknown seller authority action: %s", authorityAction)
	}

	return nil
}

// getSellerOriginSnapshot resolves the seller account's primary address and
// returns it as an immutable order shipping-origin snapshot.
//
// CANONICAL TRUTH: every product's origin is the seller account's primary
// address. There is no product-level origin address.
func (s *OrderCreationService) getSellerOriginSnapshot(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
) (addressentity.AddressSnapshot, error) {
	primary, err := s.addressRepo.GetPrimaryByUserID(ctx, tx, sellerID)
	if err != nil {
		return addressentity.AddressSnapshot{}, fmt.Errorf("failed to resolve seller primary address: seller_id=%s", sellerID)
	}
	if primary == nil {
		return addressentity.AddressSnapshot{}, fmt.Errorf("seller has no primary address: seller_id=%s", sellerID)
	}
	return primary.ToSnapshot(), nil
}

// applySellerStoreSnapshot freezes the seller's canonical store name
// (seller_profiles.store_name) onto the order. FAIL-CLOSED: a missing
// resolver, a resolver error, or an empty store name aborts order creation
// with a clear error — an order without a frozen store name must never be
// persisted, and no partial order may be left behind (the caller runs inside
// the order transaction, so returning an error rolls everything back).
func (s *OrderCreationService) applySellerStoreSnapshot(
	ctx context.Context,
	tx db.Tx,
	order *orderentity.Order,
	sellerID uuid.UUID,
) error {
	if s.sellerStore == nil {
		return fmt.Errorf("seller store snapshot unavailable: store resolver not wired (seller_id=%s)", sellerID)
	}
	name, err := s.sellerStore.GetStoreNameByUserID(ctx, tx, sellerID)
	if err != nil {
		return fmt.Errorf("seller store snapshot failed: %w", err)
	}
	if err := order.ApplySellerStoreSnapshot(name); err != nil {
		return fmt.Errorf("seller store snapshot invalid (seller_id=%s): %w", sellerID, err)
	}
	return nil
}

// resolveSenderContact freezes the seller's profile contact (username +
// phone) as the order's sender. FAIL-CLOSED like the store snapshot: the
// address book is never consulted for contacts.
func (s *OrderCreationService) resolveSenderContact(
	ctx context.Context,
	tx db.Tx,
	order *orderentity.Order,
	sellerID uuid.UUID,
) error {
	if s.profileContact == nil {
		return fmt.Errorf("sender snapshot unavailable: profile contact resolver not wired (seller_id=%s)", sellerID)
	}
	username, phone, err := s.profileContact.GetContactByUserID(ctx, tx, sellerID)
	if err != nil {
		return fmt.Errorf("sender snapshot failed: %w", err)
	}
	if err := order.ApplySenderContact(username, phone); err != nil {
		return fmt.Errorf("sender snapshot invalid (seller_id=%s): %w", sellerID, err)
	}
	return nil
}

// resolveRecipientContact freezes the buyer's per-order contact from the
// explicit checkout values (Owner canonical). There is NO fallback: the name is
// never taken from user_profiles.username, and the phone is never taken from
// users.phone_number. Both values are required, and the phone must satisfy the
// canonical order-contact format. The resolved values never write back to the
// profile or the address book.
func (s *OrderCreationService) resolveRecipientContact(
	_ context.Context,
	_ db.Tx,
	order *orderentity.Order,
	buyerID uuid.UUID,
	name, phone *string,
) error {
	if name == nil {
		return fmt.Errorf("recipient snapshot invalid (buyer_id=%s): %w", buyerID, orderentity.ErrRecipientNameRequired)
	}
	if phone == nil {
		return fmt.Errorf("recipient snapshot invalid (buyer_id=%s): %w", buyerID, orderentity.ErrRecipientPhoneRequired)
	}
	if err := order.ApplyRecipientContact(*name, *phone); err != nil {
		return fmt.Errorf("recipient snapshot invalid (buyer_id=%s): %w", buyerID, err)
	}
	return nil
}

// ============================================================================
// SHIPPING QUOTE CHECKOUT CONSUMPTION (DELEGATES TO THE ONE AUTHORITY)
// ============================================================================

// consumeShippingQuoteForOrder delegates shipping-quote checkout validation and
// the ACTIVE -> USED transition to the SINGLE Commerce authority
// (ShippingQuoteCheckoutAuthority), inside the caller's order transaction. Order
// creation owns NO quote lifecycle rules — it only supplies the expected
// commercial context.
//
// FAIL-CLOSED: if the authority is not wired, checkout that uses a quote is
// rejected rather than silently skipping validation.
//
// AUDIT: the authority returns a typed CheckoutRejectionError; this function
// maps it into the order-side audit trail (reason code + detail). The authority
// stays the single decision-maker; the order domain only records its own
// observability.
func (s *OrderCreationService) consumeShippingQuoteForOrder(
	ctx context.Context,
	tx db.Tx,
	in shippingquoteEntity.CheckoutContext,
) error {
	if s.shippingQuoteAuthority == nil {
		return fmt.Errorf("shipping quote checkout authority not configured: quote consumption rejected")
	}

	quote, err := s.shippingQuoteAuthority.ConsumeQuoteForCheckout(ctx, tx, in)
	if err != nil {
		var rejection *shippingquoteEntity.CheckoutRejectionError
		if errors.As(err, &rejection) && s.auditService != nil {
			if auditErr := s.auditService.ShippingQuoteRejected(ctx, tx, in.QuoteID, in.BuyerID, rejection.Field, rejection.Reason); auditErr != nil {
				return fmt.Errorf("audit shipping quote rejection: %w", auditErr)
			}
		}
		return err
	}

	if s.auditService != nil {
		if err := s.auditService.ShippingQuoteUsed(ctx, tx, in.QuoteID, in.BuyerID, quote.SellerID, quote.Cost.Int64()); err != nil {
			return fmt.Errorf("audit shipping quote use: %w", err)
		}
	}
	return nil
}

// ============================================================================
// SHIPPING QUOTE IDEMPOTENCY CHECK (SCENARIO 6 FIX)
// ============================================================================

// checkShippingQuoteIdempotency verifies that a shipping quote doesn't already
// have a live/successful blocking order. This prevents double-order attacks from:
// - Double-click checkout
// - Multiple tabs
// - Network retries
//
// CRITICAL: This check happens BEFORE the standard idempotency key check so
// shipping-quote-specific protection can short-circuit duplicate live orders.
//
// SCENARIO 6 FIX: Ensures 1 SHIPPING QUOTE = 1 LIVE/SUCCESSFUL ORDER ONLY
func (s *OrderCreationService) checkShippingQuoteIdempotency(
	ctx context.Context,
	tx db.Tx,
	shippingQuoteID uuid.UUID,
	buyerID uuid.UUID,
) (*orderentity.Order, error) {
	// Query for a blocking order with this shipping quote.
	existingOrder, err := s.repo.GetBlockingOrderByShippingQuoteID(ctx, tx, shippingQuoteID)
	if err != nil {
		return nil, fmt.Errorf("failed to check shipping quote idempotency: %w", err)
	}

	// If a blocking order exists, the quote is already consumed by a live or
	// successful commerce flow and must not be reused.
	if existingOrder != nil {
		// Verify buyer matches (security check)
		if existingOrder.BuyerID != buyerID {
			return nil, fmt.Errorf("shipping quote already used by different buyer: quote_id=%s, existing_buyer=%s, requested_buyer=%s (possible quote theft)",
				shippingQuoteID, existingOrder.BuyerID, buyerID)
		}

		// Log the idempotent response for audit
		// Note: Using generic audit log since specific method doesn't exist
		if s.auditService != nil {
			// Audit log for shipping quote idempotent response
			// This prevents duplicate orders when buyer double-clicks checkout
		}

		return existingOrder, nil
	}

	return nil, nil
}

// ============================================================================
// ORDER CREATION FROM AUCTION
// ============================================================================

// CreateFromAuctionInput contains parameters for creating an order from an
// auction. Settlement type, winner, winning price, seller and shipping-
// resolution anchor are NOT caller inputs: OrderCreationService derives them
// from the locked Auction and the verified authoritative pricing token.
type CreateFromAuctionInput struct {
	AuctionID       uuid.UUID
	ProductID       uuid.UUID
	BuyerID         uuid.UUID
	AddressID       uuid.UUID // Buyer's shipping address ID (location only)
	ShippingSetupID uuid.UUID
	// RecipientName/RecipientPhone are REQUIRED explicit checkout values
	// (Owner canonical). A nil/blank name or phone is rejected; the phone must
	// match the canonical phone format. There is NO username/profile fallback.
	// The values are frozen on the order; nothing writes back to the profile or
	// address book.
	RecipientName  *string
	RecipientPhone *string
	ProvinceCode   string // Deprecated: Use AddressID instead
	CityCode       string // Deprecated: Use AddressID instead
	// PricingSnapshot carries the pricing-token reference and (for buy-now
	// only) the bound payment-method class/fee. The service locks the token and
	// verifies the authoritative snapshot; caller pricing is never trusted.
	PricingSnapshot *PricingSnapshot
	IdempotencyKey  *string // Optional: HTTP idempotency key for safe retries
	// PaymentMethodCode is the exact method the buyer selected at checkout. It
	// is REQUIRED for auction buy-now and MUST be omitted for bid-win (which
	// selects a method at Order Detail; first payment binds).
	PaymentMethodCode *string
}

// calculateAuctionPaymentExpiry returns the payment deadline for an
// unbound-method bid-win auction order: shipping_resolved_at + 24h. There is
// no extension and no second payment-deadline authority. A zero anchor (order
// creation racing a missing shipping-resolution marker) falls back to now so
// the buyer still gets the full 24h window.
func calculateAuctionPaymentExpiry(shippingResolvedAt time.Time) time.Time {
	anchor := shippingResolvedAt
	if anchor.IsZero() {
		anchor = time.Now()
	}
	return anchor.Add(24 * time.Hour)
}

// auctionOrderPaymentExpiry computes the payment deadline for an auction
// order:
//   - bid-win: shipping_resolved_at + 24h - the Order-owned payment window
//     for orders created without a bound payment method (the winner picks the
//     method at Order Detail).
//   - buy-now: method-based expiry (the method was bound at creation).
func auctionOrderPaymentExpiry(
	settlementType orderentity.AuctionSettlementType,
	shippingResolvedAt time.Time,
	snapshot *PricingSnapshot,
) time.Time {
	if settlementType == orderentity.AuctionSettlementBuyNow {
		return calculatePaymentExpiry(snapshot.PaymentMethod, time.Now())
	}
	return calculateAuctionPaymentExpiry(shippingResolvedAt)
}

// BuildPricingSnapshotFromToken maps the persisted pricing token to the
// immutable order pricing snapshot. It is the ONE builder shared by HTTP order
// creation and the application-level auction obligation proof.
func BuildPricingSnapshotFromToken(token *pricingtokenentity.PricingToken) *PricingSnapshot {
	if token == nil {
		return nil
	}
	var shippingSource *string
	if token.ShippingQuoteID != nil {
		source := "shipping_quote"
		shippingSource = &source
	} else {
		source := "for_sale"
		shippingSource = &source
	}

	var addressSnapshot *addressentity.AddressSnapshot
	if len(token.AddressSnapshot) > 0 {
		var snapshot addressentity.AddressSnapshot
		if err := json.Unmarshal(token.AddressSnapshot, &snapshot); err == nil {
			addressSnapshot = &snapshot
		}
	}

	return &PricingSnapshot{
		UnitPrice:               token.UnitPrice,
		Subtotal:                token.Subtotal,
		ShippingTotal:           token.ShippingTotal,
		CommissionPercent:       token.CommissionPercent,
		CommissionAmount:        token.CommissionAmount,
		EscrowAmount:            token.EscrowAmount,
		ServiceFeeAmount:        token.ServiceFeeAmount,
		TotalPayableAmount:      token.TotalPayableAmount,
		DiscountAmount:          token.DiscountAmount,
		DiscountedProductAmount: token.DiscountedProductAmount,
		ShippingSetupName:       token.ShippingSetupName,
		ShippingTransportType:   token.ShippingTransportType,
		AddressSnapshot:         addressSnapshot,
		ShippingSource:          shippingSource,
		ShippingQuoteID:         token.ShippingQuoteID,
		ChatID:                  token.ChatID,
		AuctionID:               token.AuctionID,
		NegotiationID:           token.NegotiationID,
		TokenID:                 token.Token,
		PaymentMethod:           PaymentMethodDefault,
	}
}

// verifyPricingSnapshotAgainstToken keeps caller-supplied pricing from
// becoming authority. For bid-win (unbound) every base and charge field must
// match the persisted token; for buy-now the base fields must match while the
// handler-bound fee, total and method class are checked separately.
func verifyPricingSnapshotAgainstToken(
	requested *PricingSnapshot,
	authoritative *PricingSnapshot,
	includeBoundCharges bool,
) error {
	if requested == nil {
		return fmt.Errorf("auction pricing snapshot is required")
	}
	if authoritative == nil {
		return fmt.Errorf("authoritative auction pricing snapshot unavailable")
	}
	if requested.TokenID != authoritative.TokenID {
		return fmt.Errorf("auction pricing token id mismatch")
	}
	if requested.UnitPrice.Int64() != authoritative.UnitPrice.Int64() ||
		requested.Subtotal.Int64() != authoritative.Subtotal.Int64() ||
		requested.ShippingTotal.Int64() != authoritative.ShippingTotal.Int64() ||
		requested.CommissionPercent != authoritative.CommissionPercent ||
		requested.CommissionAmount.Int64() != authoritative.CommissionAmount.Int64() ||
		requested.EscrowAmount.Int64() != authoritative.EscrowAmount.Int64() ||
		requested.DiscountAmount.Int64() != authoritative.DiscountAmount.Int64() ||
		requested.DiscountedProductAmount != authoritative.DiscountedProductAmount ||
		requested.ShippingSetupName != authoritative.ShippingSetupName ||
		requested.ShippingTransportType != authoritative.ShippingTransportType ||
		!sameOptionalUUID(requested.ShippingQuoteID, authoritative.ShippingQuoteID) ||
		!sameOptionalUUID(requested.ChatID, authoritative.ChatID) {
		return fmt.Errorf("auction pricing snapshot does not match authoritative pricing token")
	}
	if includeBoundCharges {
		if requested.ServiceFeeAmount.Int64() != authoritative.ServiceFeeAmount.Int64() ||
			requested.TotalPayableAmount.Int64() != authoritative.TotalPayableAmount.Int64() {
			return fmt.Errorf("auction pricing snapshot charges do not match authoritative pricing token")
		}
	}
	return nil
}

// verifyAuctionPricingToken locks the persisted pricing token and verifies its
// binding (buyer, product, auction, address, shipping mode), its authoritative
// unit price against the locked Auction, and the caller snapshot against the
// token. It returns the authoritative token-derived snapshot.
func (s *OrderCreationService) verifyAuctionPricingToken(
	ctx context.Context,
	tx db.Tx,
	input CreateFromAuctionInput,
	requested *PricingSnapshot,
	product *productentity.Product,
	auction *auctionEntity.Auction,
	expectedUnitPrice int64,
	includeBoundCharges bool,
) (*PricingSnapshot, error) {
	if s.pricingTokenLookup == nil {
		return nil, fmt.Errorf("auction pricing token authority not configured; refusing auction checkout")
	}
	if requested == nil || requested.TokenID == uuid.Nil {
		return nil, fmt.Errorf("auction pricing token is required")
	}
	token, err := s.pricingTokenLookup.GetByTokenForUpdate(ctx, tx, requested.TokenID)
	if err != nil {
		if errors.Is(err, pricingtokenentity.ErrTokenNotFound) {
			return nil, fmt.Errorf("pricing token not found")
		}
		return nil, fmt.Errorf("failed to lock pricing token: %w", err)
	}
	if token == nil {
		return nil, fmt.Errorf("pricing token not found")
	}
	if token.AuctionID == nil || *token.AuctionID != auction.ID {
		return nil, fmt.Errorf("pricing token auction mismatch: token=%v auction=%s", token.AuctionID, auction.ID)
	}
	if token.UnitPrice.Int64() != expectedUnitPrice {
		return nil, fmt.Errorf("auction price mismatch: pricing_token=%d auction=%d", token.UnitPrice.Int64(), expectedUnitPrice)
	}
	if err := token.ValidateForOrder(
		input.BuyerID,
		product.ID,
		"auction",
		auction.ID,
		1,
		input.AddressID,
		input.ShippingSetupID,
	); err != nil {
		return nil, fmt.Errorf("pricing token validation failed: %w", err)
	}
	authoritative := BuildPricingSnapshotFromToken(token)
	if authoritative == nil {
		return nil, fmt.Errorf("authoritative auction pricing snapshot unavailable")
	}
	if err := verifyPricingSnapshotAgainstToken(requested, authoritative, includeBoundCharges); err != nil {
		return nil, err
	}
	return authoritative, nil
}

// requireAuctionWinningBidProof verifies that the locked Auction's winner and
// current bid are backed by a valid persisted Bid row for this buyer+auction.
func (s *OrderCreationService) requireAuctionWinningBidProof(
	ctx context.Context,
	tx db.Tx,
	auction *auctionEntity.Auction,
	buyerID uuid.UUID,
	winningBid int64,
) (*auctionEntity.AuctionBid, error) {
	if s.winningBidLookup == nil {
		return nil, fmt.Errorf("winning bid authority not configured; refusing bid-win checkout")
	}
	bid, err := s.winningBidLookup.GetUserLastBidForAuction(ctx, tx, buyerID, auction.ID)
	if err != nil {
		return nil, fmt.Errorf("resolve winning bid proof failed: %w", err)
	}
	if bid == nil {
		return nil, fmt.Errorf("winning bid proof missing: auction_id=%s bidder=%s", auction.ID, buyerID)
	}
	if bid.AuctionID != auction.ID || bid.BidderID != buyerID || bid.Amount != winningBid {
		return nil, fmt.Errorf("winning bid proof mismatch: auction_id=%s bidder=%s amount=%d expected=%d",
			auction.ID, buyerID, bid.Amount, winningBid)
	}
	return bid, nil
}

// CreateFromAuction creates an order from an auction.
//
// BID-WIN OBLIGATION PROOF (application boundary invariant):
// Inside the caller's transaction the service locks the Auction row FOR UPDATE
// and verifies, before any persistence or outbox write:
//   - Auction exists and is locked; ProductID and SellerID match the canonical Product;
//   - Auction is not already bound to another Order;
//   - Settlement is derived from Auction state, never from a caller enum;
//   - Bid-win requires ended/waiting_settlement + SettlementMethodBidWin +
//     buyer is the winner + current winning bid has a matching auction_bids row
//   - settlement deadline has not passed;
//   - Pricing token is locked and authoritative: same buyer/product/auction/
//     address/shipping, unit price equals the Auction price, caller snapshot matches;
//   - The order is created with the authoritative snapshot and the Auction is
//     bound to the order in the same transaction (double-settlement prevention).
//
// ATOMICITY: All operations happen within a caller-provided transaction.
func (s *OrderCreationService) CreateFromAuction(
	ctx context.Context,
	tx db.Tx,
	input CreateFromAuctionInput,
) (*orderentity.Order, error) {
	// ============================================================
	// STEP 0: CHECK IDEMPOTENCY KEY (if provided)
	// ============================================================
	// Auction orders don't carry a pricing-token in this input; permissive
	// idempotency is preserved (same buyer+key returns prior order).
	if input.IdempotencyKey != nil && *input.IdempotencyKey != "" {
		existingOrder, err := s.repo.GetByIdempotencyKey(ctx, tx, input.BuyerID, *input.IdempotencyKey)
		if err != nil {
			return nil, fmt.Errorf("failed to check idempotency key: %w", err)
		}
		if existingOrder != nil {
			return idempotentOrderRecovery(existingOrder, nil)
		}
	}

	// ============================================================
	// STEP 0.25: SHIPPING QUOTE IDEMPOTENCY CHECK (SCENARIO 6 FIX)
	// ============================================================
	// If using shipping quote, check if it was already used to create an order.
	if input.PricingSnapshot != nil && input.PricingSnapshot.ShippingQuoteID != nil {
		existingOrder, err := s.checkShippingQuoteIdempotency(ctx, tx, *input.PricingSnapshot.ShippingQuoteID, input.BuyerID)
		if err != nil {
			return nil, fmt.Errorf("failed to check shipping quote idempotency: %w", err)
		}
		if existingOrder != nil {
			if err := s.AuthorizeOrderRecovery(ctx, tx, input.BuyerID, existingOrder); err != nil {
				return nil, err
			}
			return existingOrder, nil
		}
	}

	// ============================================================
	// PRICING SNAPSHOT REQUIRED (HARD FAIL)
	// ============================================================
	if input.PricingSnapshot == nil {
		return nil, fmt.Errorf("pricing_snapshot is required: all orders must use pricing token")
	}
	requestedSnapshot := input.PricingSnapshot

	// Step 1: SERVICE LAYER ENFORCEMENT - CHECK BUYER CAN CHECKOUT
	actor, err := s.actorResolver.ResolveActor(ctx, input.BuyerID)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve buyer actor: %w", err)
	}
	if !actor.CanCheckout() {
		return nil, auth.ErrProfileNotComplete
	}

	// COMMERCE RESTRICTION: Reject restricted buyer at the order-mutation boundary.
	if err := s.requireBuyerNotRestricted(ctx, tx, input.BuyerID); err != nil {
		return nil, err
	}

	// Step 2: Load and validate shipping address
	address, err := s.addressService.GetAddressForCheckout(ctx, tx, input.BuyerID, input.AddressID)
	if err != nil {
		return nil, fmt.Errorf("failed to load address for checkout: %w", err)
	}
	addressSnapshot := address.ToSnapshot()

	// Step 3: Load canonical product for the settled auction.
	product, err := s.productRepo.GetByID(ctx, tx, input.ProductID)
	if err != nil {
		return nil, fmt.Errorf("failed to load auction product: %w", err)
	}
	if product == nil {
		return nil, fmt.Errorf("auction product not found: %s", input.ProductID)
	}

	// Step 4: Lock the Auction and derive/prove the settlement obligation.
	if s.auctionObligationRepo == nil {
		return nil, fmt.Errorf("auction obligation repository not configured; refusing auction checkout")
	}
	auction, err := s.auctionObligationRepo.GetForUpdate(ctx, tx, input.AuctionID)
	if err != nil {
		return nil, fmt.Errorf("failed to lock auction for settlement obligation: %w", err)
	}
	if auction == nil {
		return nil, fmt.Errorf("auction not found: %s", input.AuctionID)
	}
	if auction.OrderID != nil {
		return nil, fmt.Errorf("%w: order_id=%s", auctionEntity.ErrAlreadySettled, *auction.OrderID)
	}
	if auction.ID != input.AuctionID || auction.ProductID != product.ID || auction.ProductID != input.ProductID || auction.SellerID != product.SellerID {
		return nil, fmt.Errorf("auction product or seller mismatch: auction_id=%s input_auction=%s auction_product=%s product=%s auction_seller=%s product_seller=%s",
			auction.ID, input.AuctionID, auction.ProductID, product.ID, auction.SellerID, product.SellerID)
	}

	var (
		settlementType     orderentity.AuctionSettlementType
		effectivePrice     int64
		snapshot           *PricingSnapshot
		shippingResolvedAt time.Time
		winningBidRow      *auctionEntity.AuctionBid
	)

	switch {
	case auction.Status == auctionEntity.StatusEnded || auction.Status == auctionEntity.StatusWaitingSettlement:
		// ============================================================
		// BID-WIN OBLIGATION
		// ============================================================
		if auction.SettlementMethod != auctionEntity.SettlementMethodBidWin {
			return nil, fmt.Errorf("auction settlement method mismatch: auction_id=%s method=%q", auction.ID, auction.SettlementMethod)
		}
		if !auction.HasWinner() || auction.WinnerID() == nil || *auction.WinnerID() != input.BuyerID {
			return nil, auctionEntity.ErrNotWinner
		}
		if input.PaymentMethodCode != nil && *input.PaymentMethodCode != "" {
			return nil, fmt.Errorf("payment_method_code must be omitted for auction bid-win orders")
		}
		winningBid := auction.WinningBid()
		if winningBid == nil {
			return nil, fmt.Errorf("auction has no winning bid amount: auction_id=%s", auction.ID)
		}
		winningBidRow, err = s.requireAuctionWinningBidProof(ctx, tx, auction, input.BuyerID, *winningBid)
		if err != nil {
			return nil, err
		}
		if auction.SettlementDeadlinePassed(time.Now()) {
			return nil, auctionEntity.ErrSettlementDeadlinePassed
		}
		snapshot, err = s.verifyAuctionPricingToken(
			ctx, tx, input, requestedSnapshot, product, auction, *winningBid, true,
		)
		if err != nil {
			return nil, err
		}
		effectivePrice = *winningBid
		settlementType = orderentity.AuctionSettlementBidWin
		if auction.ShippingResolvedAt == nil {
			if err := auction.ResolveShipping(time.Now()); err != nil {
				return nil, fmt.Errorf("shipping resolution failed: %w", err)
			}
		}
		shippingResolvedAt = *auction.ShippingResolvedAt

	case auction.Status == auctionEntity.StatusActive && auction.BuyNowPrice != nil:
		// ============================================================
		// BUY NOW (new sale, not an existing obligation)
		// ============================================================
		if input.PaymentMethodCode == nil || *input.PaymentMethodCode == "" {
			return nil, fmt.Errorf("payment_method_code is required for auction buy-now orders")
		}
		authoritativeSnapshot, err := s.verifyAuctionPricingToken(
			ctx, tx, input, requestedSnapshot, product, auction, *auction.BuyNowPrice, false,
		)
		if err != nil {
			return nil, err
		}
		// Buy-now binds the buyer-selected method at creation. The token is
		// authoritative for base pricing; only the handler-bound fee, total and
		// method class are taken from the request snapshot.
		merged := *authoritativeSnapshot
		merged.ServiceFeeAmount = requestedSnapshot.ServiceFeeAmount
		merged.TotalPayableAmount = requestedSnapshot.TotalPayableAmount
		merged.PaymentMethod = requestedSnapshot.PaymentMethod
		if merged.PaymentMethod != PaymentMethodClassForCode(*input.PaymentMethodCode) {
			return nil, fmt.Errorf("payment method class mismatch for auction buy-now: method=%s class=%s",
				*input.PaymentMethodCode, merged.PaymentMethod)
		}
		snapshot = &merged
		effectivePrice = *auction.BuyNowPrice
		settlementType = orderentity.AuctionSettlementBuyNow

	default:
		return nil, fmt.Errorf("auction is not available for checkout: status=%s", auction.Status)
	}

	// The Auction snapshot is now the sole source for settlement type, price,
	// seller and shipping-resolution anchor.
	usesShippingQuote := snapshot.ShippingSource != nil &&
		*snapshot.ShippingSource == "shipping_quote" &&
		snapshot.ShippingQuoteID != nil

	// auctionSurface is a synthetic, never-persisted ForSale-shaped view built
	// solely to reuse validateSaleSurfaceForCheckout's generic
	// status/visibility/self-purchase/quantity/market-authority guards.
	auctionSurface := &entity.ForSale{
		ID:                input.AuctionID,
		ProductID:         product.ID,
		SellerID:          product.SellerID,
		Status:            entity.ForSaleStatusActive,
		Visibility:        entity.ForSaleVisibilityPublic,
		InventoryModel:    entity.InventoryModelUnique,
		QuantityAvailable: 1,
		Product:           product,
	}

	// Step 2.5: SHIPPING GUARD - Verify sale surface has shipping options configured.
	if !usesShippingQuote {
		shippingSetups, err := s.productShippingRepo.GetByProduct(ctx, tx, product.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to check sale surface shipping options: %w", err)
		}
		if len(shippingSetups) == 0 {
			return nil, fmt.Errorf("sale surface %s: %w", product.ID, shippingApp.ErrNoShippingSetups)
		}
	}

	// Step 3: VALIDATE SALE-SURFACE STATE (UNIFIED)
	// Bid-win is a transaction obligation (no new market-entry authority);
	// buy-now is a new sale and requires ActionMarketEntry.
	authorityAction := seller.ActionMarketEntry
	if settlementType == orderentity.AuctionSettlementBidWin {
		authorityAction = seller.ActionTransactionObligation
	}
	if err := s.validateSaleSurfaceForCheckout(ctx, tx, ValidateSaleSurfaceForCheckoutInput{
		SaleSurface:           auctionSurface,
		BuyerID:               input.BuyerID,
		Quantity:              1,
		SellerAuthorityAction: authorityAction,
	}); err != nil {
		return nil, err
	}

	// BLOCK: Buy Now is always a new transaction and is denied by any active
	// block. Bid-win allows only the pre-block winning-bid provenance exception;
	// the obligation proof above already verified the winning bid row.
	if settlementType == orderentity.AuctionSettlementBidWin {
		if err := s.requireBidWinBlockEligibility(
			ctx, tx, input.BuyerID, product.SellerID, effectivePrice, winningBidRow,
		); err != nil {
			return nil, err
		}
	} else if err := commerceShared.RequireNoRelationshipBlock(ctx, tx, s.blockGuard, input.BuyerID, product.SellerID); err != nil {
		return nil, err
	}

	// Step 4-7: Check delivery availability and validate the selected shipping
	// option - SKIPPED when using a shipping quote.
	var selectedOption *shippingApp.DeliveryOption
	if !usesShippingQuote {
		deliveryOptions, err := s.shippingService.CheckDeliveryAvailabilityForProduct(ctx, tx, product.ID, addressSnapshot.ProvinceID, addressSnapshot.CityID)
		if err != nil {
			return nil, fmt.Errorf("failed to check delivery availability: %w", err)
		}
		for i := range deliveryOptions {
			if deliveryOptions[i].ShippingSetupID == input.ShippingSetupID {
				selectedOption = &deliveryOptions[i]
				break
			}
		}
		if selectedOption == nil || !selectedOption.IsAvailable {
			return nil, fmt.Errorf("option_id=%s province_id=%s city_id=%s: %w",
				input.ShippingSetupID, addressSnapshot.ProvinceID, addressSnapshot.CityID,
				shippingApp.ErrShippingSetupUnavailable)
		}
	}

	// ============================================================
	// STEP 9.5: VALIDATE PAYMENT METHOD (snapshot class)
	// ============================================================
	var validPaymentMethod bool
	switch snapshot.PaymentMethod {
	case PaymentMethodInstant, PaymentMethodVA, PaymentMethodRetail, PaymentMethodDefault:
		validPaymentMethod = true
	}
	if !validPaymentMethod {
		return nil, fmt.Errorf("invalid payment method: %s (allowed: instant, va, retail, default)", snapshot.PaymentMethod)
	}

	// Step 10: Create order record with authoritative pricing snapshot
	winningBidAmount := money.New(effectivePrice)

	var shippingQuoteID *uuid.UUID
	var shippingQuotePrice *int64
	if snapshot.ShippingSource != nil && *snapshot.ShippingSource == "shipping_quote" {
		shippingQuoteID = snapshot.ShippingQuoteID
		if shippingQuoteID != nil && snapshot.ShippingTotal.Int64() > 0 {
			price := snapshot.ShippingTotal.Int64()
			shippingQuotePrice = &price
		}
	}

	// ============================================================
	// STEP 10.0: CONSUME THE SHIPPING QUOTE (ONE AUTHORITY)
	// ============================================================
	if shippingQuoteID != nil {
		if err := s.consumeShippingQuoteForOrder(ctx, tx, shippingquoteEntity.CheckoutContext{
			QuoteID:            *shippingQuoteID,
			BuyerID:            input.BuyerID,
			ProductID:          product.ID,
			SourceType:         "auction",
			SourceID:           input.AuctionID,
			SellerID:           product.SellerID,
			ChatID:             snapshot.ChatID,
			ShippingProvinceID: addressSnapshot.ProvinceID,
			ShippingCityID:     addressSnapshot.CityID,
		}); err != nil {
			return nil, fmt.Errorf("shipping quote validation failed: %w", err)
		}
	}

	// NULLABLE: nil when using a manual shipping quote.
	var shippingSetupID *uuid.UUID
	if selectedOption != nil {
		shippingSetupID = &selectedOption.ShippingSetupID
	}

	order := orderentity.NewOrderFromSource(
		input.BuyerID,
		product.SellerID,               // canonical auction product seller (matches locked Auction seller)
		orderentity.OrderSourceAuction, // Source type = auction
		input.AuctionID,                // Source ID = auction ID
		nil,                            // No negotiation ID
		1,                              // Quantity = 1
		winningBidAmount,               // Unit price = authoritative auction price
		snapshot.Subtotal,              // Subtotal from pricing snapshot
		snapshot.ShippingTotal,         // Shipping from pricing snapshot
		snapshot.CommissionPercent,     // Commission percent from pricing snapshot
		snapshot.CommissionAmount,      // Commission amount from pricing snapshot
		snapshot.ServiceFeeAmount,      // Buyer service fee from pricing snapshot
		snapshot.EscrowAmount,          // CANONICAL buyer-funded base PD + S (fee excluded)
		shippingSetupID,                // NULLABLE: pointer to shipping option ID
		snapshot.ShippingSetupName,     // Option name from pricing snapshot
		snapshot.ShippingTransportType, // Transport type from pricing snapshot
		product.PreparationTime,        // SNAPSHOT: Freeze preparation time from canonical product
		snapshot.ShippingSource,        // Shipping source from pricing snapshot
		shippingQuoteID,                // TASK F: Quote ID
		shippingQuotePrice,             // TASK F: Quote price snapshot
		&snapshot.TokenID,              // Store pricing token ID (prevents double-ordering)
		auctionOrderPaymentExpiry(settlementType, shippingResolvedAt, snapshot),
	)

	// Bind the buyer's selected payment method only for buy-now; bid-win stays
	// unbound until the first POST /payments.
	if settlementType == orderentity.AuctionSettlementBuyNow {
		order.PaymentMethodCode = input.PaymentMethodCode
	} else {
		order.PaymentMethodCode = nil
	}

	// Apply shipping destination snapshot
	order.ApplyAddressSnapshot(addressSnapshot)

	// Apply shipping origin snapshot from the seller account's primary address
	originSnapshot, err := s.getSellerOriginSnapshot(ctx, tx, product.SellerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get seller origin snapshot: %w", err)
	}
	order.ApplyShippingOrigin(originSnapshot)

	// Freeze the seller's canonical store name (seller_profiles.store_name).
	if err := s.applySellerStoreSnapshot(ctx, tx, order, product.SellerID); err != nil {
		return nil, err
	}

	// Freeze the sender contact from the seller profile (never the address).
	if err := s.resolveSenderContact(ctx, tx, order, product.SellerID); err != nil {
		return nil, err
	}

	// Freeze the recipient contact from the explicit checkout values.
	if err := s.resolveRecipientContact(ctx, tx, order, input.BuyerID, input.RecipientName, input.RecipientPhone); err != nil {
		return nil, err
	}

	// Create the order_item with the immutable Product identity/model snapshot.
	auctionInventoryModel := "unique"
	orderItem := orderentity.NewOrderItem(
		order.ID,
		product.ID,
		winningBidAmount,
		1,
		product.Title,
		product.VarietyDisplay(),
		product.SizeCm,
		&auctionInventoryModel,
	)
	order.MediaSnapshot = snapshotOrderMedia(product)

	// ============================================================
	// FINALIZE: snapshot integrity check, persistence,
	// outbox events, audit logging (shared with CreateFromSaleSurface)
	// ============================================================
	finalized, err := s.finalizeOrderCreationTx(ctx, tx, finalizeOrderCreationInput{
		Order:     order,
		OrderItem: orderItem,
		Snapshot:  snapshot,
	})
	if err != nil {
		return nil, err
	}

	// Auction-specific outbox event.
	type auctionOrderPayload struct {
		OrderID    string `json:"order_id"`
		BuyerID    string `json:"buyer_id"`
		SellerID   string `json:"seller_id"`
		AuctionID  string `json:"auction_id"`
		WinningBid int64  `json:"winning_bid"`
	}
	payload := auctionOrderPayload{
		OrderID:    finalized.ID.String(),
		BuyerID:    finalized.BuyerID.String(),
		SellerID:   finalized.SellerID.String(),
		AuctionID:  input.AuctionID.String(),
		WinningBid: effectivePrice,
	}
	p, _ := json.Marshal(payload)

	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("auction.order.created", finalized.ID, p)); err != nil {
		return nil, fmt.Errorf("failed to insert outbox event: %w", err)
	}

	// Bind the order to the Auction in the SAME transaction. For buy-now the
	// auction is reserved (active -> waiting_settlement, settlement_method =
	// buy_now, prior winner cleared). For bid-win it stays waiting_settlement
	// until payment settles, with the order binding preventing any second order.
	auction.OrderID = &finalized.ID
	if settlementType == orderentity.AuctionSettlementBuyNow {
		if err := auction.BeginBuyNowCommitment(); err != nil {
			return nil, fmt.Errorf("failed to reserve auction after buy-now: %w", err)
		}
	}
	if err := s.auctionObligationRepo.UpdateTx(ctx, tx, auction); err != nil {
		return nil, fmt.Errorf("failed to persist auction settlement: %w", err)
	}

	return finalized, nil
}

// CreateFromSaleSurfaceInput contains the parameters for creating a sale-surface order.
type CreateFromSaleSurfaceInput struct {
	ProductID       uuid.UUID // Canonical product identity
	SourceType      orderentity.OrderSourceType
	SourceID        uuid.UUID // Sale-surface identity (For Sale ID)
	BuyerID         uuid.UUID
	Quantity        int
	AddressID       uuid.UUID // Buyer's shipping address ID (location only)
	ShippingSetupID uuid.UUID
	// RecipientName/RecipientPhone are REQUIRED explicit checkout values
	// (Owner canonical). A nil/blank name or phone is rejected; the phone must
	// match the canonical phone format. There is NO username/profile fallback.
	// The values are frozen on the order; nothing writes back to profile/address.
	RecipientName   *string
	RecipientPhone  *string
	ProvinceCode    string           // Deprecated: Use AddressID instead
	CityCode        string           // Deprecated: Use AddressID instead
	PricingSnapshot *PricingSnapshot // Optional: Pricing snapshot from validated pricing token
	IdempotencyKey  *string          // Optional: HTTP idempotency key for safe retries
	NegotiationID   *uuid.UUID       // Optional: Negotiation session ID for price override
	PricingTokenID  *uuid.UUID       // Pricing token ID used for this order (prevents double-ordering)
	// PaymentMethodCode is the exact method the buyer selected at checkout. It
	// is bound to the order and enforced by POST /payments.
	PaymentMethodCode *string
}

// idempotentOrderRecovery returns the existing order when (buyer, idempotency_key)
// already exists AND the request payload matches. If the key is reused with a
// different pricing token (i.e. a different request), returns ErrDuplicateIdempotencyKey
// so callers can surface a 409 instead of silently rebinding the key to a new payload.
func idempotentOrderRecovery(existing *orderentity.Order, requestedPricingTokenID *uuid.UUID) (*orderentity.Order, error) {
	if requestedPricingTokenID == nil {
		// No pricing token on the new request (auction etc.) — preserve existing
		// permissive idempotency: same key returns the prior order.
		return existing, nil
	}
	if existing.PricingTokenID == nil {
		return nil, orderrepository.ErrDuplicateIdempotencyKey
	}
	if *existing.PricingTokenID != *requestedPricingTokenID {
		return nil, orderrepository.ErrDuplicateIdempotencyKey
	}
	return existing, nil
}

// samePurchaseIntent reports whether a retry carrying a DIFFERENT pricing
// token still describes the purchase that produced existingOrder.
//
// Canonical purchase intent = WHO (buyer, via the idempotency-key scope) +
// WHAT (sale surface + quantity) + WHERE (delivery address snapshot + shipping
// option/quote) + DEAL (negotiation) + CONTACT (explicit recipient name/phone).
// Money, discounts, and the payment-method binding are authorization and
// consequence, not identity: the recovered order keeps its stored snapshot —
// a new token never rewrites an existing order (see canonical truth: the
// created order is the source of truth for its checkout).
//
// What is deliberately NOT identity:
//   - ProductID: the surface (SourceType+SourceID) determines the product; a
//     listing's product linkage is immutable, so it cannot diverge.
//   - Pricing/money/discount/payment method: bound at creation and frozen on
//     the order; the recovery returns them unchanged.
func samePurchaseIntent(existing *orderentity.Order, input CreateFromSaleSurfaceInput) bool {
	if existing == nil {
		return false
	}
	if existing.SourceType != input.SourceType || existing.SourceID != input.SourceID {
		return false
	}
	if existing.Quantity != input.Quantity {
		return false
	}
	if !sameOptionalUUID(existing.NegotiationID, input.NegotiationID) {
		return false
	}
	if !sameShippingSelection(existing, input) {
		return false
	}
	var requestSnapshot *addressentity.AddressSnapshot
	if input.PricingSnapshot != nil {
		requestSnapshot = input.PricingSnapshot.AddressSnapshot
	}
	if !sameAddressSnapshot(existing.AddressSnapshot, requestSnapshot) {
		return false
	}
	return sameRecipient(existing, input.RecipientName, input.RecipientPhone)
}

func sameOptionalUUID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// sameShippingSelection compares the delivery-method choice. The request
// carries ShippingSetupID as a value (uuid.Nil = manual-quote path) while the
// order stores it nullable (nil = manual-quote path); the quote ID lives on
// the pricing snapshot for the request and on the order row for history.
func sameShippingSelection(existing *orderentity.Order, input CreateFromSaleSurfaceInput) bool {
	var requestSetup *uuid.UUID
	if input.ShippingSetupID != uuid.Nil {
		v := input.ShippingSetupID
		requestSetup = &v
	}
	if !sameOptionalUUID(existing.ShippingSetupID, requestSetup) {
		return false
	}
	var requestQuote *uuid.UUID
	if input.PricingSnapshot != nil {
		requestQuote = input.PricingSnapshot.ShippingQuoteID
	}
	return sameOptionalUUID(existing.ShippingQuoteID, requestQuote)
}

// sameAddressSnapshot compares the frozen destination core field by field.
//
// Compared set = exactly the fields the pricing token binds (the token's
// AddressSnapshot projection carries province/city/district/village, street,
// postal code, and geo — but NOT the free-text delivery notes; see
// PricingTokenService.getAddressSnapshot). The order row additionally freezes
// notes from the live address row at creation, so notes can legitimately
// differ between the stored order and a fresh token for the same destination.
// Notes are a fulfillment hint, not purchase identity: the recovered order
// keeps its stored notes, and a notes-only edit is not a different purchase.
func sameAddressSnapshot(existing, request *addressentity.AddressSnapshot) bool {
	if existing == nil || request == nil {
		return existing == nil && request == nil
	}
	if existing.ProvinceID != request.ProvinceID ||
		existing.ProvinceName != request.ProvinceName ||
		existing.CityID != request.CityID ||
		existing.CityName != request.CityName ||
		existing.DistrictID != request.DistrictID ||
		existing.DistrictName != request.DistrictName ||
		existing.VillageID != request.VillageID ||
		existing.VillageName != request.VillageName ||
		existing.StreetAddress != request.StreetAddress ||
		existing.PostalCode != request.PostalCode {
		return false
	}
	if (existing.Latitude == nil) != (request.Latitude == nil) ||
		(existing.Longitude == nil) != (request.Longitude == nil) {
		return false
	}
	if existing.Latitude != nil && *existing.Latitude != *request.Latitude {
		return false
	}
	if existing.Longitude != nil && *existing.Longitude != *request.Longitude {
		return false
	}
	return true
}

// sameRecipient compares the explicit per-order contact. Both sides are
// trimmed: the checkout form trims before submit and creation rejects
// blank values, so stored values are already canonical.
func sameRecipient(existing *orderentity.Order, name, phone *string) bool {
	var requestName, requestPhone string
	if name != nil {
		requestName = strings.TrimSpace(*name)
	}
	if phone != nil {
		requestPhone = strings.TrimSpace(*phone)
	}
	return strings.TrimSpace(existing.RecipientName) == requestName &&
		strings.TrimSpace(existing.RecipientPhone) == requestPhone
}

// PricingSnapshot contains the pricing breakdown from a validated pricing token.
//
// ============================================================================
// PRICING TOKEN HARDENING: SINGLE SOURCE OF TRUTH
// ============================================================================
// This snapshot contains ALL pricing values from the validated pricing token.
// When this snapshot is provided, NO pricing recalculation occurs.
//
// The snapshot values are used DIRECTLY for:
// - Order creation (all pricing fields)
// - Discount usage tracking (record only, no calculation)
//
// FIELDS:
// - Base pricing: UnitPrice, Subtotal, Shipping, Commission
// - Discount: DiscountAmount (for order value calculation)
// - Shipping details: Option name, type, expedition, ETA
// - Destination: Address snapshot
// - Shipping source: "for_sale" or "shipping_quote"
// - TASK A-G: ShippingQuoteID, ChatID, AuctionID for anti-tamper validation
// - Token ID: Reference to pricing token (prevents double-ordering)
//
// IMPORTANT: EscrowAmount is calculated dynamically from these values.
// ============================================================================
type PricingSnapshot struct {
	UnitPrice               money.Money
	Subtotal                money.Money
	ShippingTotal           money.Money
	CommissionPercent       int64
	CommissionAmount        money.Money
	EscrowAmount            money.Money // Escrow amount from pricing token ((Pâˆ’D)+S; commission is never buyer-funded)
	ServiceFeeAmount        money.Money // Flat buyer checkout service fee
	TotalPayableAmount      money.Money // EscrowAmount + ServiceFeeAmount
	DiscountAmount          money.Money // Discount amount for order value calculation
	DiscountedProductAmount int64       // Canonical discounted product value PD = (P - D) from the pricing token
	ShippingSetupName       string
	ShippingTransportType   string
	AddressSnapshot         *addressentity.AddressSnapshot // Shipping address snapshot (orders.address_snapshot)
	ShippingSource          *string                        // "for_sale" or "shipping_quote"
	ShippingQuoteID         *uuid.UUID                     // TASK A-G: Set when using shipping quote
	ChatID                  *uuid.UUID                     // TASK A-G: Chat context for validation
	AuctionID               *uuid.UUID                     // TASK A: Auction ID for auction quotes
	NegotiationID           *uuid.UUID                     // N8-B: Negotiation ID from pricing token (direct==nil)
	TokenID                 uuid.UUID                      // Pricing token ID (prevents double-ordering)
	PaymentMethod           string                         // PHASE 2: Payment method (instant, va, retail, default)
}

// finalizeOrderCreationInput bundles the data needed by the final,
// source-agnostic stage of order creation shared by every checkout entry
// point (sale surface, auction).
type finalizeOrderCreationInput struct {
	Order     *orderentity.Order
	OrderItem *orderentity.OrderItem
	Snapshot  *PricingSnapshot
}

// finalizeOrderCreationTx runs the final stage shared by every order-creation
// entry point: pricing-snapshot integrity validation, order + order-item
// persistence, outbox events, and audit logging.
//
// PHASE 2 (COMMERCE CORE REFACTOR): Extracted out of CreateFromSaleSurface so
// CreateFromAuction can reuse the exact same finalization logic instead of
// duplicating it (dedup target: order/item persistence, outbox
// events, audit log — 6 steps previously repeated in both functions).
//
// ATOMICITY: Runs entirely within the caller-provided transaction. Caller is
// responsible for constructing input.Order (via NewOrderFromSource) and
// input.OrderItem (via NewOrderItem) beforehand.
func (s *OrderCreationService) finalizeOrderCreationTx(
	ctx context.Context,
	tx db.Tx,
	input finalizeOrderCreationInput,
) (*orderentity.Order, error) {
	order := input.Order
	snapshot := input.Snapshot

	// ============================================================
	// SNAPSHOT INTEGRITY VALIDATION
	// ============================================================
	// HARD FAIL POLICY: Reject order if snapshot values are inconsistent
	// This prevents tampering and ensures pricing integrity
	// ============================================================

	// VALIDATION 1: All pricing values must be non-negative
	if snapshot.Subtotal.IsNegative() || snapshot.ShippingTotal.IsNegative() ||
		snapshot.CommissionAmount.IsNegative() || snapshot.ServiceFeeAmount.IsNegative() ||
		snapshot.TotalPayableAmount.IsNegative() || snapshot.DiscountAmount.IsNegative() {
		return nil, fmt.Errorf("snapshot integrity violation: pricing values cannot be negative")
	}

	// VALIDATION 2: Discount cannot exceed subtotal
	if snapshot.DiscountAmount.Int64() > snapshot.Subtotal.Int64() {
		return nil, fmt.Errorf("snapshot integrity violation: discount exceeds subtotal")
	}

	// VALIDATION 3: Buyer gross must equal escrow + service fee
	if snapshot.EscrowAmount.Add(snapshot.ServiceFeeAmount).Int64() != snapshot.TotalPayableAmount.Int64() {
		return nil, fmt.Errorf("snapshot integrity violation: total payable mismatch")
	}

	// VALIDATION 4: Seller store snapshot must be frozen (fail-closed).
	// Both creation paths populate it from seller_profiles.store_name before
	// reaching finalization; reaching here without one means a programmer
	// bypassed the snapshot step. Never persist such an order.
	if strings.TrimSpace(order.SellerStoreNameSnapshot) == "" {
		return nil, fmt.Errorf("snapshot integrity violation: seller store snapshot is required")
	}

	// VALIDATION 5: Sender + recipient contacts must be frozen (fail-closed).
	// Sender resolves from the seller profile; recipient comes from the explicit
	// checkout values — never from addresses and never from a profile fallback.
	if strings.TrimSpace(order.SenderName) == "" || strings.TrimSpace(order.SenderPhone) == "" {
		return nil, fmt.Errorf("snapshot integrity violation: sender contact snapshot is required")
	}
	if strings.TrimSpace(order.RecipientName) == "" || strings.TrimSpace(order.RecipientPhone) == "" {
		return nil, fmt.Errorf("snapshot integrity violation: recipient contact snapshot is required")
	}

	// ============================================================
	// BUY KYC GATE (canonical threshold, inside this transaction)
	// ============================================================
	// The order's canonical buyer-funded base (PD + S; platform fee excluded) is
	// the authoritative current purchase amount. This prevents creating an order
	// that the completion boundary would refuse. The completion gate remains the
	// concurrency-safe final authority for in-flight purchases.
	if err := s.enforceOrderCreationKYC(ctx, tx, order.BuyerID, order.BuyerFundedBaseAmount.Int64()); err != nil {
		return nil, err
	}

	// PERSIST ORDER
	// ============================================================
	if err := s.repo.CreateOrderTx(ctx, tx, order); err != nil {
		if errors.Is(err, orderrepository.ErrDuplicatePricingToken) ||
			errors.Is(err, orderrepository.ErrDuplicateIdempotencyKey) {
			return nil, err
		}
		return nil, fmt.Errorf("failed to create order: %w", err)
	}

	// ============================================================
	// PERSIST ORDER ITEM
	// ============================================================
	// Order items are immutable historical records - all data is copied at order creation time
	if err := s.repo.CreateOrderItemTx(ctx, tx, input.OrderItem); err != nil {
		return nil, fmt.Errorf("failed to create order item: %w", err)
	}

	// Buyer payment is captured through payment gateway after order creation.

	// ============================================================
	// EMIT OUTBOX EVENTS
	// ============================================================
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(events.EventOrderCreated, order.ID, buildOrderPayload(order))); err != nil {
		return nil, fmt.Errorf("failed to insert order.created event: %w", err)
	}

	// CHAT-BORN ORDER AUTO-LINK: decoupled from the canonical order tx — see
	// emitChatLinkRequestedEvent for failure semantics (eventual consistency,
	// never rolls back the order).
	if err := s.emitChatLinkRequestedEvent(ctx, tx, order); err != nil {
		return nil, fmt.Errorf("failed to insert order.chat_link_requested event: %w", err)
	}

	// ============================================================
	// OBSERVABILITY: AUDIT EVENT LOGGING
	// ============================================================
	// Emit audit event AFTER all operations succeed.
	// Mandatory audit: failure rolls back the order transaction.
	if s.auditService != nil {
		if err := s.auditService.OrderCreated(ctx, tx, order.ID, order.BuyerID, order.SellerID, order.Subtotal.Int64()); err != nil {
			return nil, fmt.Errorf("audit order creation: %w", err)
		}
	}

	return order, nil
}

// CreateFromSaleSurface creates a new order from a sale surface.
//
// This is the unified method for order creation from sale surfaces.
//
// LOCK HIERARCHY (strict order - MUST NOT reverse):
// 1. Load Address (no lock) - validates ownership and availability
// 2. Lock sale surface (FOR UPDATE) - prevents race conditions
//
// ATOMICITY: This method runs within a caller-provided transaction.
// It does NOT open a new transaction or commit - the caller manages tx lifecycle.
//
// SNAPSHOT RULES:
// - Sale-surface price is authoritative
// - Address snapshot from Address.ToSnapshot()
// - Shipping snapshot from input selection
// - Commission calculated once and stored
//
// PROCESS:
// 1. Check Buyer Account Status
// 2. Load and validate shipping address (ownership, availability)
// 3. Lock sale surface with FOR UPDATE
// 4. Validate: saleSurface.Status == active, saleSurface.IsAvailable(), sufficient quantity
// 5. Check shipping option availability for address location
// 6. Reduce sale-surface quantity (auto-transitions to sold if quantity reaches 0)
// 7. Create Order with snapshot from sale surface + address + shipping option
// 8. Persist Order + OrderItem
// 9. Emit outbox event: order.created
//
// All operations happen within the same transaction for atomicity.
func (s *OrderCreationService) CreateFromSaleSurface(
	ctx context.Context,
	tx db.Tx,
	input CreateFromSaleSurfaceInput,
) (*orderentity.Order, error) {
	// ============================================================
	// STEP 0: CHECK IDEMPOTENCY KEY (if provided)
	// ============================================================
	// If idempotency key is provided, check if an order already exists
	// for this buyer with the same key. If the existing order was created
	// from the SAME pricing token, return it (idempotent retry). If the key
	// is reused with a DIFFERENT pricing token, return ErrDuplicateIdempotencyKey
	// so the handler surfaces a 409 instead of silently rebinding the key.
	if input.IdempotencyKey != nil && *input.IdempotencyKey != "" {
		existingOrder, err := s.repo.GetByIdempotencyKey(ctx, tx, input.BuyerID, *input.IdempotencyKey)
		if err != nil {
			return nil, fmt.Errorf("failed to check idempotency key: %w", err)
		}
		if existingOrder != nil {
			// Idempotency is a response-recovery path, but it still crosses the
			// transaction authority boundary. Revalidate a Private For Sale's
			// persisted recipient under the sale row lock before returning the
			// existing order; otherwise a previously authorized buyer could use
			// a replay after the listing's recipient changed.
			if existingOrder.SourceType == orderentity.OrderSourceForSale {
				if err := s.authorizePrivateSaleOrderRetry(ctx, tx, input.BuyerID, existingOrder.SourceID); err != nil {
					return nil, err
				}
			}
			// SAME key replay. The pricing token is authorization, not purchase
			// identity: a retry may carry a FRESH token (e.g. the preview that
			// created the order expired while its response was lost). Recover
			// the existing order when the new attempt carries the SAME purchase
			// intent (see samePurchaseIntent); a reused key for a DIFFERENT
			// purchase stays rejected so we never return the wrong order. The
			// handler distinguishes recovery from a fresh order via
			// Order.PricingTokenID and must NOT consume the new token on
			// recovery (pricing_tokens.order_id is unique and the discount
			// quota was already recorded for the original token).
			if recovered, err := idempotentOrderRecovery(existingOrder, input.PricingTokenID); err == nil {
				return recovered, nil
			} else if !errors.Is(err, orderrepository.ErrDuplicateIdempotencyKey) {
				return nil, err
			}
			if samePurchaseIntent(existingOrder, input) {
				return existingOrder, nil
			}
			return nil, orderrepository.ErrDuplicateIdempotencyKey
		}
	}

	// ============================================================
	// STEP 0.25: SHIPPING QUOTE IDEMPOTENCY CHECK (SCENARIO 6 FIX)
	// ============================================================
	// If using shipping quote, check if it was already used to create an order
	// This prevents double-order attacks from double-click, multiple tabs, network retries
	// CRITICAL: This check happens AFTER the standard idempotency key check
	// to provide shipping-quote-specific protection
	if input.PricingSnapshot != nil && input.PricingSnapshot.ShippingQuoteID != nil {
		existingOrder, err := s.checkShippingQuoteIdempotency(ctx, tx, *input.PricingSnapshot.ShippingQuoteID, input.BuyerID)
		if err != nil {
			return nil, fmt.Errorf("failed to check shipping quote idempotency: %w", err)
		}
		// If order exists for this quote, return it (idempotent response)
		if existingOrder != nil {
			if err := s.AuthorizeOrderRecovery(ctx, tx, input.BuyerID, existingOrder); err != nil {
				return nil, err
			}
			return existingOrder, nil
		}
	}

	// ============================================================
	// PRICING SNAPSHOT REQUIRED (HARD FAIL)
	// ============================================================
	// ALL order creation MUST provide a PricingSnapshot from a validated pricing token.
	// No alternate calculation path exists.
	// No live recalculation path exists.
	//
	// If PricingSnapshot is nil → HARD FAIL
	if input.PricingSnapshot == nil {
		return nil, fmt.Errorf("pricing_snapshot is required: all orders must use pricing token")
	}
	snapshot := input.PricingSnapshot
	usesShippingQuote := snapshot.ShippingSource != nil &&
		*snapshot.ShippingSource == "shipping_quote" &&
		snapshot.ShippingQuoteID != nil

	// ============================================================
	// STEP 1: CHECK BUYER ACCOUNT STATUS
	// ============================================================
	// Guard: Buyer account must be active to create order
	if err := s.accountStatusChecker.EnsureActive(ctx, input.BuyerID); err != nil {
		return nil, fmt.Errorf("buyer account not active: %w", err)
	}

	// ============================================================
	// STEP 1.5: SERVICE LAYER ENFORCEMENT - CHECK BUYER CAN CHECKOUT
	// ============================================================
	// This checks: account active, email verified, profile complete
	actor, err := s.actorResolver.ResolveActor(ctx, input.BuyerID)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve buyer actor: %w", err)
	}
	if !actor.CanCheckout() {
		return nil, auth.ErrProfileNotComplete
	}

	// ============================================================
	// STEP 1.6: COMMERCE RESTRICTION - REJECT RESTRICTED BUYER
	// ============================================================
	// Cross-commerce restriction applies to buyer + seller; checked inside the
	// same transaction as the order mutation to prevent TOCTOU bypass.
	if err := s.requireBuyerNotRestricted(ctx, tx, input.BuyerID); err != nil {
		return nil, err
	}

	// ============================================================
	// STEP 2: LOAD AND VALIDATE SHIPPING ADDRESS
	// ============================================================
	// Load address using AddressService
	// Validates: address.user_id == buyerID, address.is_available_for_checkout == true
	address, err := s.addressService.GetAddressForCheckout(ctx, tx, input.BuyerID, input.AddressID)
	if err != nil {
		return nil, fmt.Errorf("failed to load address for checkout: %w", err)
	}

	// Create address snapshot for order immutability
	// RED TRACK R3: Removed - no longer used
	addressSnapshot := address.ToSnapshot()

	// ============================================================
	// STEP 2: LOCK SALE SURFACE (FOR UPDATE)
	// ============================================================
	// Lock hierarchy: Sale surface first to prevent race conditions
	if input.SourceID == uuid.Nil {
		return nil, fmt.Errorf("source_id is required for fixed-price checkout")
	}
	forSale, err := s.forSaleRepo.GetForUpdate(ctx, tx, input.SourceID)
	if err != nil {
		return nil, fmt.Errorf("failed to lock sale surface: %w", err)
	}

	// ============================================================
	// STEP 2.5: SHIPPING GUARD - Verify sale surface has shipping options configured.
	// Returns shippingApp.ErrNoShippingSetups wrapped with %w so the handler
	// surfaces NO_SHIPPING_OPTIONS via errors.Is.
	// ============================================================
	if !usesShippingQuote {
		shippingSetups, err := s.productShippingRepo.GetByProduct(ctx, tx, forSale.ProductID)
		if err != nil {
			return nil, fmt.Errorf("failed to check sale surface shipping options: %w", err)
		}
		if len(shippingSetups) == 0 {
			return nil, fmt.Errorf("sale surface %s: %w", forSale.ID, shippingApp.ErrNoShippingSetups)
		}
	}

	// ============================================================
	// STEP 2.6: BNR GUARD - Check if sale surface has auction in waiting_settlement
	// ============================================================
	// If the sale surface has an auction in waiting_settlement status, reject direct purchase
	// The auction winner has priority to complete checkout and create the order
	if s.auctionRepo != nil {
		auctionStatus, err := s.auctionRepo.GetAuctionStatusByProductID(ctx, tx, forSale.ProductID)
		if err != nil {
			return nil, fmt.Errorf("failed to check auction status: %w", err)
		}
		if auctionStatus != nil && *auctionStatus == "waiting_settlement" {
			return nil, fmt.Errorf("sale surface is locked due to auction settlement in progress")
		}
	}

	// ============================================================
	// STEP 3: VALIDATE SALE-SURFACE STATE (UNIFIED)
	// ============================================================
	// UNIFIED VALIDATION: All checkout paths use the same validation logic
	if err := s.validateSaleSurfaceForCheckout(ctx, tx, ValidateSaleSurfaceForCheckoutInput{
		SaleSurface:           forSale,
		BuyerID:               input.BuyerID,
		Quantity:              input.Quantity,
		SellerAuthorityAction: seller.ActionMarketEntry,
	}); err != nil {
		return nil, err
	}

	// ============================================================
	// STEP 3.25: BLOCK - BILATERAL DENIAL FOR NEW TRANSACTIONS
	// ============================================================
	// A block in either direction denies this checkout, including
	// negotiation-deal checkout: a session or pricing token created before
	// the block grants no exemption to a new for-sale order. Enforced in
	// this mutation tx (pair lock + check) before the negotiation binding,
	// stock mutation, or any persistence. Fail-closed when unwired.
	if err := commerceShared.RequireNoRelationshipBlock(ctx, tx, s.blockGuard, input.BuyerID, forSale.SellerID); err != nil {
		return nil, err
	}

	// ============================================================
	// STEP 3.5: NEGOTIATION SETTLEMENT BINDING (N8-B CANONICAL)
	// ============================================================
	// Canonical invariant:
	//   DIRECT:      snapshot.NegotiationID==nil && input.NegotiationID==nil
	//   NEGOTIATION: snapshot.NegotiationID !=nil && input.NegotiationID !=nil
	//                && *snapshot.NegotiationID == *input.NegotiationID == lockedSession.ID
	// All mismatched combinations are rejected here. Lock order remains
	// for_sale FOR UPDATE (above) before negotiation FOR UPDATE (here).
	// ============================================================
	// Token↔request binding (structural, not handler-only)
	snapshotNegotiationID := snapshot.NegotiationID
	if (snapshotNegotiationID == nil) != (input.NegotiationID == nil) {
		return nil, fmt.Errorf("negotiation binding mismatch: token negotiation_id=%v, request negotiation_id=%v", snapshotNegotiationID, input.NegotiationID)
	}
	if snapshotNegotiationID != nil && input.NegotiationID != nil && *snapshotNegotiationID != *input.NegotiationID {
		return nil, fmt.Errorf("negotiation binding mismatch: token=%s request=%s", snapshotNegotiationID.String(), input.NegotiationID.String())
	}
	var negotiatedPrice money.Money
	var hasNegotiation bool
	var lockedNegotiationSession *negotiationEntity.NegotiationSession
	if input.NegotiationID != nil {
		// Step 1: Lock negotiation row FOR UPDATE before any settlement validation
		session, err := s.negotiationRepo.GetSessionForUpdate(ctx, tx, *input.NegotiationID)
		if err != nil {
			return nil, fmt.Errorf("negotiation session not found: %w", err)
		}
		lockedNegotiationSession = session

		// Step 2: Validate ownership — runs BEFORE the settlement gate so a
		// non-owner can never observe a session's settlement state (OrderID).
		// (Handler-level pricing-token validation already binds the buyer to
		// this negotiation; the checks here are defense in depth.)
		if session.BuyerID != input.BuyerID {
			return nil, fmt.Errorf("negotiation buyer mismatch: session_buyer=%s, requester=%s",
				session.BuyerID, input.BuyerID)
		}

		if session.SellerID != forSale.SellerID {
			return nil, fmt.Errorf("negotiation seller mismatch: session_seller=%s, for_sale_seller=%s",
				session.SellerID, forSale.SellerID)
		}

		// Step 3: Validate identity match for the locked For Sale and canonical product
		if session.ForSaleID != forSale.ID {
			return nil, fmt.Errorf("negotiation sale mismatch: session_for_sale_id=%s, for_sale_id=%s",
				session.ForSaleID, forSale.ID)
		}
		if input.ProductID != forSale.ProductID {
			return nil, fmt.Errorf("negotiation product mismatch: input_product_id=%s, product_id=%s",
				input.ProductID, forSale.ProductID)
		}

		// Step 4: Lifecycle settlement eligibility — one canonical entity
		// predicate (accepted AND not expired AND not settled). The switch below
		// only maps the failure to a distinct actionable error; the eligibility
		// decision itself lives in NegotiationSession.CanSettle.
		if !session.CanSettle() {
			switch {
			case session.Status != negotiationEntity.NegotiationStatusAccepted:
				return nil, fmt.Errorf("negotiation is not accepted: current_status=%s", session.Status)
			case session.IsExpired():
				return nil, fmt.Errorf("negotiation expired: session_id=%s", session.ID)
			default:
				// Status accepted + not expired + CanSettle false ⇒ already settled
				// (OrderID != nil && != uuid.Nil) — dereference is safe here.
				return nil, &negotiationEntity.ErrNegotiationAlreadySettled{
					SessionID: session.ID,
					OrderID:   *session.OrderID,
				}
			}
		}

		// Step 5: Validate accepted_price is set
		if session.AcceptedPrice == nil {
			return nil, fmt.Errorf("negotiation accepted_price not set: session_id=%s", session.ID)
		}

		// Step 5.5: N8-B price agreement — snapshot unit price must equal locked accepted_price
		if snapshot.UnitPrice.Int64() != *session.AcceptedPrice {
			return nil, fmt.Errorf("negotiation price mismatch: token unit_price=%d accepted_price=%d", snapshot.UnitPrice.Int64(), *session.AcceptedPrice)
		}

		// Step 6: Apply negotiated price
		negotiatedPrice = money.New(*session.AcceptedPrice)
		hasNegotiation = true
	}

	// ============================================================
	// STEP 4: CHECK SHIPPING COVERAGE
	// ============================================================
	// Check delivery availability using address's province and city codes
	// Uses CheckDeliveryAvailabilityForProduct with address.ProvinceID and address.CityID
	var selectedOption *shippingApp.DeliveryOption
	if !usesShippingQuote {
		deliveryOptions, err := s.shippingService.CheckDeliveryAvailabilityForProduct(ctx, tx, forSale.ProductID, addressSnapshot.ProvinceID, addressSnapshot.CityID)
		if err != nil {
			return nil, fmt.Errorf("failed to check delivery availability: %w", err)
		}

		// Find the selected shipping option from available options
		for i := range deliveryOptions {
			if deliveryOptions[i].ShippingSetupID == input.ShippingSetupID {
				selectedOption = &deliveryOptions[i]
				break
			}
		}

		// Validate shipping option is available for this address location.
		// Wraps shippingApp.ErrShippingSetupUnavailable with %w so the handler
		// surfaces SHIPPING_OPTION_UNAVAILABLE via errors.Is.
		if selectedOption == nil || !selectedOption.IsAvailable {
			return nil, fmt.Errorf("option_id=%s province_id=%s city_id=%s: %w",
				input.ShippingSetupID, addressSnapshot.ProvinceID, addressSnapshot.CityID,
				shippingApp.ErrShippingSetupUnavailable)
		}
	}

	// ============================================================
	// STEP 5: REDUCE SALE SURFACE QUANTITY
	// ============================================================
	// HARDENING: Final availability check before ReduceQuantity
	// IsAvailable() checks: status == active, visibility == public, quantity > 0
	if !forSale.IsAvailable() {
		return nil, &entity.ForSaleNotAvailableError{
			ForSaleID: forSale.ID,
			Reason: fmt.Sprintf("sale surface not available at reduce time: status=%s, visibility=%s, quantity=%d",
				forSale.Status, forSale.Visibility, forSale.QuantityAvailable),
		}
	}

	// Reduce quantity (auto-transitions to sold if quantity reaches 0)
	// Track whether a sold transition occurs for event emission.
	previousQuantity := forSale.QuantityAvailable
	if err := forSale.ReduceQuantity(input.Quantity); err != nil {
		return nil, fmt.Errorf("failed to reduce sale surface quantity: %w", err)
	}
	willTransitionToSold := previousQuantity > 0 && forSale.QuantityAvailable == 0 && forSale.Status == entity.ForSaleStatusSold

	// Update sale surface in database
	if err := s.forSaleRepo.UpdateStock(ctx, tx, forSale); err != nil {
		return nil, fmt.Errorf("failed to update sale surface: %w", err)
	}

	// P1-3 FIX: Emit for_sale.sold event when the sale transitions to sold.
	// This is the ONLY emitter for for_sale.sold on order creation.
	// Event is emitted within the same transaction as the stock mutation.
	//
	// buyer_id is additive (WIRED consumer): the negotiation ForSaleLifecycleEventHandler
	// uses it to exclude the winning buyer from the "item sold" notifications and
	// to keep their canonical accepted negotiation untouched. Historical payloads
	// without buyer_id remain consumable (the handler tolerates its absence).
	if willTransitionToSold {
		type forSaleSoldPayload struct {
			ForSaleID    string `json:"for_sale_id"`
			SellerID     string `json:"seller_id"`
			BuyerID      string `json:"buyer_id"`
			Status       string `json:"status"`
			LifecycleSeq int64  `json:"lifecycle_seq"`
		}
		payload, _ := json.Marshal(forSaleSoldPayload{
			ForSaleID:    forSale.ID.String(),
			SellerID:     forSale.SellerID.String(),
			BuyerID:      input.BuyerID.String(),
			Status:       string(forSale.Status),
			LifecycleSeq: forSale.LifecycleSequence,
		})
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithSuffix(
			events.EventForSaleSold,
			forSale.ID,
			payload,
			// ONE KEY PER TERMINAL TRANSITION: the listing id alone repeats
			// after stock is restored, which made the outbox dedupe swallow
			// the next sold event and leave new negotiation sessions open.
			fmt.Sprintf("%d", forSale.LifecycleSequence),
		)); err != nil {
			return nil, fmt.Errorf("failed to insert for_sale.sold event: %w", err)
		}
	}

	// ============================================================
	// STEP 5.5: VALIDATE PAYMENT METHOD (PHASE 5: BACKEND-CONTROLLED PAYMENT)
	// ============================================================
	// ðŸ”¥ CRITICAL: Payment method MUST be validated against allowed values
	// - Prevents client-side manipulation
	// - Ensures expiry calculation is correct
	// - No arbitrary payment methods allowed
	// Validate payment method is one of the allowed values
	var validPaymentMethod bool
	switch snapshot.PaymentMethod {
	case PaymentMethodInstant, PaymentMethodVA, PaymentMethodRetail, PaymentMethodDefault:
		validPaymentMethod = true
	}

	if !validPaymentMethod {
		return nil, fmt.Errorf("invalid payment method: %s (allowed: instant, va, retail, default)", snapshot.PaymentMethod)
	}

	if input.SourceType != orderentity.OrderSourceForSale {
		return nil, fmt.Errorf("invalid source type for fixed-price checkout: %s", input.SourceType)
	}
	if input.SourceID == uuid.Nil {
		return nil, fmt.Errorf("source_id is required for fixed-price checkout")
	}

	// ============================================================
	// STEP 6: CREATE ORDER WITH PRICING SNAPSHOT
	// ============================================================
	// PricingSnapshot is MANDATORY - all values from pricing token.
	// NO calculation happens here - snapshot is the authority.

	// Determine quote snapshot values (TASK F)
	var shippingQuoteID *uuid.UUID
	var shippingQuotePrice *int64
	if snapshot.ShippingSource != nil && *snapshot.ShippingSource == "shipping_quote" {
		shippingQuoteID = snapshot.ShippingQuoteID
		if shippingQuoteID != nil && snapshot.ShippingTotal.Int64() > 0 {
			price := snapshot.ShippingTotal.Int64()
			shippingQuotePrice = &price
		}
	}

	// ============================================================
	// STEP 6.0: CONSUME THE SHIPPING QUOTE (ONE AUTHORITY)
	// ============================================================
	// Delegates validation + USED transition to the Commerce shipping-quote
	// authority inside this transaction. Consumed whenever the order carries a
	// quote — the chat id is passed when available (provenance check).
	if shippingQuoteID != nil {
		if err := s.consumeShippingQuoteForOrder(ctx, tx, shippingquoteEntity.CheckoutContext{
			QuoteID:            *shippingQuoteID,
			BuyerID:            input.BuyerID,
			ProductID:          forSale.ProductID,
			SourceType:         "for_sale",
			SourceID:           input.SourceID,
			SellerID:           forSale.SellerID,
			ChatID:             snapshot.ChatID,
			ShippingProvinceID: addressSnapshot.ProvinceID,
			ShippingCityID:     addressSnapshot.CityID,
		}); err != nil {
			return nil, fmt.Errorf("shipping quote validation failed: %w", err)
		}
	}

	// UX TRUTH HARDENING: Invalidate remaining ACTIVE shipping quotes if the sale surface becomes sold.
	// Run this after the current quote is marked USED so it is not invalidated mid-checkout.
	if forSale.Status == entity.ForSaleStatusSold && s.shippingQuoteAuthority != nil {
		if err := s.shippingQuoteAuthority.InvalidateQuotesBySource(ctx, tx, forSale.ProductID, "for_sale", input.SourceID); err != nil {
			return nil, fmt.Errorf("failed to invalidate shipping quotes: %w", err)
		}
	}

	// Determine unit price: use negotiated price if available, otherwise use sale-surface price from snapshot
	unitPrice := snapshot.UnitPrice
	negotiationIDToPass := input.NegotiationID
	if hasNegotiation {
		// Override with negotiated price
		unitPrice = negotiatedPrice
	}

	// Create order with pricing snapshot values (NO local calculation)
	var shippingSetupID *uuid.UUID
	if selectedOption != nil {
		shippingSetupID = &selectedOption.ShippingSetupID
	}

	order := orderentity.NewOrderFromSource(
		input.BuyerID,
		forSale.SellerID,
		input.SourceType,                        // Source type = for_sale
		input.SourceID,                          // Source ID = For Sale surface ID
		negotiationIDToPass,                     // Negotiation ID (optional)
		input.Quantity,                          // Quantity from input
		unitPrice,                               // Unit price (negotiated or forSale price)
		snapshot.Subtotal,                       // Subtotal from pricing snapshot
		snapshot.ShippingTotal,                  // Shipping from pricing snapshot
		snapshot.CommissionPercent,              // Commission percent from pricing snapshot
		snapshot.CommissionAmount,               // Commission amount from pricing snapshot
		snapshot.ServiceFeeAmount,               // Buyer service fee from pricing snapshot
		snapshot.EscrowAmount,                   // CANONICAL buyer-funded base PD + S (fee excluded)
		shippingSetupID,                         // NULLABLE: nil when using a manual shipping quote
		snapshot.ShippingSetupName,              // Option name from pricing snapshot
		snapshot.ShippingTransportType,          // Transport type from pricing snapshot
		string(forSale.Product.PreparationTime), // SNAPSHOT: Freeze preparation time from canonical product
		snapshot.ShippingSource,                 // Shipping source from pricing snapshot
		shippingQuoteID,                         // TASK F: Quote ID
		shippingQuotePrice,                      // TASK F: Quote price snapshot
		&snapshot.TokenID,                       // Store pricing token ID (prevents double-ordering)
		calculatePaymentExpiry(snapshot.PaymentMethod, time.Now()), // PHASE 2: Calculate expiry based on payment method
	)

	// Bind the buyer's selected payment method to the order.
	order.PaymentMethodCode = input.PaymentMethodCode

	// Apply shipping destination snapshot
	order.ApplyAddressSnapshot(addressSnapshot)

	// Apply shipping origin snapshot from the seller account's primary address
	originSnapshot, err := s.getSellerOriginSnapshot(ctx, tx, forSale.SellerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get seller origin snapshot: %w", err)
	}
	order.ApplyShippingOrigin(originSnapshot)

	// Freeze the seller's canonical store name (seller_profiles.store_name).
	// Fail-closed: no snapshot, no order.
	if err := s.applySellerStoreSnapshot(ctx, tx, order, forSale.SellerID); err != nil {
		return nil, err
	}

	// Freeze the sender contact from the seller profile (never the address).
	if err := s.resolveSenderContact(ctx, tx, order, forSale.SellerID); err != nil {
		return nil, err
	}

	// Freeze the recipient contact from the explicit checkout values.
	if err := s.resolveRecipientContact(ctx, tx, order, input.BuyerID, input.RecipientName, input.RecipientPhone); err != nil {
		return nil, err
	}

	// Set idempotency key if provided (for safe retries)
	if input.IdempotencyKey != nil && *input.IdempotencyKey != "" {
		order.IdempotencyKey = input.IdempotencyKey
	}

	// Set origin request target ID if this sale surface was created in response to a request
	// This links the order to the original buyer request for tracking and fulfillment
	// TODO: Implement SetOriginRequestID method on Order entity
	_ = s.getOriginRequestTargetID(ctx, tx, forSale.ID)

	// ============================================================
	// PRICING SNAPSHOT INTEGRITY VALIDATION
	// ============================================================

	// Use pre-calculated discounted product value from pricing snapshot
	// (canonical PD = (P - D)); no recalculation at order time.

	// PRE-GENERATE ORDER ID
	// Generate order ID now so the order item can reference it.
	orderID := uuid.New()
	order.ID = orderID

	// Order items are immutable historical records - all data is copied at order creation time.
	// Stage 5 (identity convergence): order_items.product_id is ALWAYS products.id.
	// forSale.ProductID is the canonical FPS -> Product relationship; the selling surface
	// identity stays on orders.source_type + orders.source_id.
	forSaleInventoryModel := string(forSale.InventoryModel)
	orderItem := orderentity.NewOrderItem(
		order.ID,
		forSale.ProductID,
		unitPrice,
		input.Quantity,
		forSale.Product.Title, // Canonical content authority — alias purged
		forSale.Product.VarietyDisplay(),
		forSale.Product.SizeCm,
		&forSaleInventoryModel,
	)
	order.MediaSnapshot = snapshotOrderMedia(forSale.Product)

	// ============================================================
	// FINALIZE: snapshot integrity check, persistence,
	// outbox events, audit logging (PHASE 2: shared with CreateFromAuction)
	// ============================================================
	finalized, err := s.finalizeOrderCreationTx(ctx, tx, finalizeOrderCreationInput{
		Order:     order,
		OrderItem: orderItem,
		Snapshot:  snapshot,
	})
	if err != nil {
		return nil, err
	}

	// ============================================================
	// MARK NEGOTIATION AS SETTLED (DUPLICATE PREVENTION)
	// ============================================================
	// N4 CONVERGENCE: reuse already-locked negotiation row — no second SELECT FOR UPDATE.
	// The row has been locked since step 3.5 and validated; assign order_id on that canonical entity.
	if hasNegotiation && lockedNegotiationSession != nil {
		lockedNegotiationSession.OrderID = &finalized.ID
		lockedNegotiationSession.UpdatedAt = time.Now()

		if err := s.negotiationRepo.UpdateSession(ctx, tx, lockedNegotiationSession); err != nil {
			return nil, fmt.Errorf("failed to mark negotiation as settled: %w", err)
		}
	}

	return finalized, nil
}

// AuthorizeOrderRecovery keeps existing-order recovery behind the same actor
// and current Private For Sale authority as checkout. Callers must pass the
// authenticated actor and invoke this within the transaction that loads the
// order.
func (s *OrderCreationService) AuthorizeOrderRecovery(
	ctx context.Context,
	tx db.Tx,
	actorID uuid.UUID,
	existingOrder *orderentity.Order,
) error {
	if existingOrder == nil {
		return errors.New("order recovery requires an existing order")
	}
	if existingOrder.BuyerID != actorID {
		return errors.New("order recovery actor does not own the order")
	}
	if existingOrder.SourceType == orderentity.OrderSourceForSale {
		return s.authorizePrivateSaleOrderRetry(ctx, tx, actorID, existingOrder.SourceID)
	}
	return nil
}

// authorizePrivateSaleOrderRetry keeps idempotent order recovery inside the
// same persisted For Sale authority boundary as first-time checkout. Public
// retries retain their existing behavior; a Private retry requires the buyer
// to remain the exact persisted recipient.
func (s *OrderCreationService) authorizePrivateSaleOrderRetry(
	ctx context.Context,
	tx db.Tx,
	buyerID uuid.UUID,
	forSaleID uuid.UUID,
) error {
	forSale, err := s.forSaleRepo.GetForUpdate(ctx, tx, forSaleID)
	if err != nil {
		return fmt.Errorf("failed to lock sale surface for idempotent retry: %w", err)
	}
	if forSale.Visibility == entity.ForSaleVisibilityPrivate && !commerceShared.EvaluateForSaleViewAccess(commerceShared.ForSaleViewAccessInput{
		ViewerID:         buyerID,
		SellerID:         forSale.SellerID,
		RecipientBuyerID: forSale.RecipientBuyerID,
		Status:           string(forSale.Status),
		Visibility:       string(forSale.Visibility),
	}) {
		return &entity.ForSaleNotAvailableError{
			ForSaleID: forSale.ID,
			Reason:    "buyer is not authorized for this private sale surface",
		}
	}
	return nil
}

// buildOrderPayload creates a JSON-serializable payload for order events.
// Note: financial amount buyer_funded_base_amount is intentionally NOT serialized
// here — projection re-queries the write model and notification handlers only need IDs.
// The previous escrow_amount and escrow_status payload fields were obsolete
// (no consumer; escrow state lives ONLY in the escrows table) and have been purged.
func buildOrderPayload(order *orderentity.Order) []byte {
	payload := map[string]interface{}{
		"order_id":          order.ID.String(),
		"buyer_id":          order.BuyerID.String(),
		"seller_id":         order.SellerID.String(),
		"source_type":       order.SourceType,
		"source_id":         order.SourceID,
		"status":            order.Status,
		"subtotal":          order.Subtotal.Int64(),
		"shipping_total":    order.ShippingTotal.Int64(),
		"commission_amount": order.CommissionAmount.Int64(),
		"created_at":        order.CreatedAt.Unix(),
	}
	data, _ := json.Marshal(payload)
	return data
}
