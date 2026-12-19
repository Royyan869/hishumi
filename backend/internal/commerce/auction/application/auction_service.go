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
	"github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepo "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	orderRepoImpl "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	shippingRepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	verificationEntity "github.com/hishumi/backend/internal/governance/verification/entity"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepo "github.com/hishumi/backend/internal/identity/address/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"
)

// ProductCreator creates and mutates canonical product records within a
// transaction. Defined locally so auction/application does not import
// product/infrastructure; dependencies.go wires the concrete
// productRepoImpl.ProductRepositoryImpl.
type ProductCreator interface {
	Create(ctx context.Context, tx db.Tx, product *productEntity.Product) error
	GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*productEntity.Product, error)
	Update(ctx context.Context, tx db.Tx, product *productEntity.Product) error
	ClaimSellingSurface(ctx context.Context, tx db.Tx, productID uuid.UUID, surface productEntity.SellingSurface) error
	GetVarietyDisplayName(ctx context.Context, tx db.Tx, varietyID uuid.UUID) (string, error)
}

// AuctionAuthorityChecker is the consumer-side market-authority contract for
// Auction. Both verdicts MUST be evaluated inside the caller's transaction
// (never on a separate pool connection) so check and mutation run in the same
// transaction and session — the For-Sale R1 shape, applied to Auction
// (WS-AUCTION REQUIRED-1). Under the callers' PostgreSQL READ COMMITTED
// isolation each statement observes its own snapshot; no authority rows are
// locked by these reads, so the guarantee is same-transaction/session
// evaluation (no cross-connection skew), not same-snapshot atomicity.
//
//   - HasActiveSellerCapabilityTx: canonical market-entry action
//     (account + profile + in-window subscription). Used at market-entry
//     boundaries: Create (=publish), Relist (republish), and scheduled→active
//     activation.
//   - HasSellerActiveAuctionAuthorityTx: canonical active-auction continuation
//     action (account + profile; subscription and Commerce Restriction are not
//     inputs). Used ONLY by PlaceBid on an already-active auction.
//
// Implemented by *auth.RoleCheckerDB. Defined at the consumer boundary so the
// service depends on the narrow contract it actually needs.
type AuctionAuthorityChecker interface {
	HasActiveSellerCapabilityTx(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (bool, error)
	HasSellerActiveAuctionAuthorityTx(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (bool, error)
}

// AuctionService handles auction state transitions and operations.
// It enforces state machine rules and persists changes with proper locking.
//
// ORDER CREATION IS NOT AN AUCTION CONCERN: auction-sourced orders (buy-now
// and bid-win) are created exclusively by POST /orders → OrderCreationService.
// The auction side only owns settlement eligibility, the settlement window,
// shipping prerequisite flags, and the order binding (auction.OrderID).
//
// MARKET AUTHORITY ENFORCEMENT (WS-AUCTION REQUIRED-1):
//   - Create (create = publish): requires an active seller subscription — the
//     shared market-entry gate runs inside the create transaction
//     (HasActiveSellerCapabilityTx with the caller's tx)
//   - Relist (republish): the identical gate, no exceptions
//   - Activation: the identical gate; expired sellers lapse instead of going live
//   - PlaceBid (active-only, Owner final decisions 1-3 / Option A):
//     subscription-exempt account gate (HasSellerActiveAuctionAuthorityTx with the
//     caller's tx). Subscription expiry and seller commerce restriction never
//     reject a bid on a live auction; suspended/banned/removed accounts and
//     missing profiles still deny. Bidder account, bidder restriction, and KYC
//     gates are unchanged.
type AuctionService struct {
	auctionRepo              *auctionRepo.AuctionRepository
	bidRepo                  *auctionRepo.AuctionBidRepository
	shippingSvc              *shippingApp.ShippingService
	shippingSetupRepo        shippingRepo.ShippingSetupRepository
	shippingCoverageRepo     shippingRepo.ShippingCoverageRepository
	productShippingRepo      shippingRepo.ProductShippingSetupRepository
	addressRepo              addressRepo.AddressRepository
	outboxRepo               *outboxRepo.OutboxRepository
	ownership                *auth.OwnershipValidator
	accountStatus            auth.AccountStatusChecker
	roleChecker              AuctionAuthorityChecker
	configService            *platformconfigApp.ConfigService
	productRepo              ProductCreator
	commerceGovRepo          commercegov.Repository          // COMMERCE RESTRICTION: canonical restriction checker
	shippingQuoteInvalidator ShippingQuoteInvalidator        // CROSS-LIFECYCLE: invalidate stale quotes on settlement failure
	bidderKYCGuard           BidderKYCGuard                  // Canonical global KYC authority for bid placement
	orderRepo                orderrepository.OrderRepository // Canonical lifetime accumulation authority (Buy + Bid)
	blockGuard               commerceshared.TxBlockAuthority // BLOCK: bilateral relationship authority for new bids (fail-closed when unwired)
	transactor               db.Transactor                   // Local transaction boundary for Auction-owned checkout commands
	log                      *zap.Logger
}

// Compile-time proof that the production checker satisfies the consumer-side
// Tx contract (both market-entry and Q1 bid gates).
var _ AuctionAuthorityChecker = (*auth.RoleCheckerDB)(nil)

// NewAuctionService creates a new AuctionService.
func NewAuctionService(
	accountStatus auth.AccountStatusChecker,
	shippingService *shippingApp.ShippingService,
	shippingSetupRepo shippingRepo.ShippingSetupRepository,
	shippingCoverageRepo shippingRepo.ShippingCoverageRepository,
	productShippingRepo shippingRepo.ProductShippingSetupRepository,
	outboxRepo *outboxRepo.OutboxRepository,
	configService *platformconfigApp.ConfigService,
	roleChecker AuctionAuthorityChecker,
	addressRepository addressRepo.AddressRepository,
	log *zap.Logger,
) *AuctionService {
	if log == nil {
		log = zap.NewNop()
	}

	return &AuctionService{
		auctionRepo:          auctionRepo.NewAuctionRepository(),
		bidRepo:              auctionRepo.NewAuctionBidRepository(),
		shippingSvc:          shippingService,
		shippingSetupRepo:    shippingSetupRepo,
		shippingCoverageRepo: shippingCoverageRepo,
		productShippingRepo:  productShippingRepo,
		addressRepo:          addressRepository,
		outboxRepo:           outboxRepo,
		ownership:            auth.NewOwnershipValidator(),
		accountStatus:        accountStatus,
		roleChecker:          roleChecker,
		configService:        configService,
		orderRepo:            orderRepoImpl.NewOrderRepository(),
		log:                  log,
	}
}

// ApplySellerOriginChanged consumes the Identity address-changed event inside
// the Commerce projection transaction by projecting the new primary origin
// onto the seller's scheduled/active/lapsed auctions.
func (s *AuctionService) ApplySellerOriginChanged(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	provinceID, cityID string,
) error {
	return s.auctionRepo.SyncSellerOrigin(ctx, tx, sellerID, provinceID, cityID)
}

// SetProductRepo attaches the product creator for inline product creation
// during create. Must be called before any AuctionService.Create invocation.
func (s *AuctionService) SetProductRepo(repo ProductCreator) {
	s.productRepo = repo
}

// SetCommerceGovRepository wires the canonical commerce restriction repository
// into the auction service so seller/bidder restrictions are enforced inside the
// same transaction as the mutation (TOCTOU prevention).
func (s *AuctionService) SetCommerceGovRepository(repo commercegov.Repository) {
	s.commerceGovRepo = repo
}

// SetBlockGuard wires the canonical bilateral block authority into bid
// placement. Enforced inside the same transaction as the bid mutation (pair
// lock + check + insert, TOCTOU prevention). Fail-closed: bids are refused
// while this is unwired.
func (s *AuctionService) SetBlockGuard(guard commerceshared.TxBlockAuthority) {
	s.blockGuard = guard
}

// BidderKYCGuard is an alias for the one canonical global KYC authority
// interface (order application's BuyerKYCGuard). Buy and Bid therefore consume
// the exact same type and predicate (`user_verifications.status == approved`).
//
// A read error is never converted into an approval or a denial: it propagates
// so the bid cannot be placed on an infrastructure failure.
type BidderKYCGuard = orderApp.BuyerKYCGuard

// SetBidderKYCGuard wires the canonical global KYC authority into bid
// placement. Wired once at server boot; the gate fails closed when absent.
func (s *AuctionService) SetBidderKYCGuard(guard BidderKYCGuard) {
	s.bidderKYCGuard = guard
}

// EvaluateBidderKYC is the ONE canonical Bid KYC eligibility decision, shared by
// the read-only bid preflight and the transactional PlaceBid mutation.
//
// It consumes the SAME lifetime accumulation authority and threshold rule as
// Buy: prior COMPLETED purchases (For Sale and Auction) plus the proposed bid
// amount. A bid that would cross Rp1,000,000 requires approved global KYC. A bid
// that stays below the threshold requires no KYC. An accumulation or KYC read
// error propagates (never an implicit approval or denial).
func (s *AuctionService) bidPurchaseKYCDecision(
	ctx context.Context,
	tx db.Tx,
	bidderID uuid.UUID,
	bidAmount int64,
) (orderApp.PurchaseKYCDecision, error) {
	if bidAmount <= 0 {
		return orderApp.PurchaseKYCDecision{}, fmt.Errorf("auction: bid amount must be positive for KYC evaluation")
	}
	if s.orderRepo == nil {
		return orderApp.PurchaseKYCDecision{}, fmt.Errorf("auction: order accumulation repository not configured; refusing bid")
	}
	return orderApp.EvaluatePurchaseKYC(
		ctx, tx, s.orderRepo, s.bidderKYCGuard, bidderID,
		bidAmount, uuid.Nil, false,
	)
}

// EvaluateBidderKYC answers whether KYC blocks this bidder at the proposed bid
// amount. It is read-only and used by the bid preflight handler.
func (s *AuctionService) EvaluateBidderKYC(
	ctx context.Context,
	tx db.Tx,
	bidderID uuid.UUID,
	bidAmount int64,
) (required bool, err error) {
	decision, err := s.bidPurchaseKYCDecision(ctx, tx, bidderID, bidAmount)
	if err != nil {
		return false, err
	}
	return decision.Required && !decision.Verified, nil
}

// enforceBidderKYC is the single authoritative KYC gate for Bid. It must run
// inside the bid transaction BEFORE the bid row is written, consumes the
// backend-validated bid amount, and shares the Buy accumulation lock so its
// read cannot race a purchase completion for the same buyer.
func (s *AuctionService) enforceBidderKYC(
	ctx context.Context,
	tx db.Tx,
	bidderID uuid.UUID,
	bidAmount int64,
) error {
	if bidAmount <= 0 {
		return fmt.Errorf("auction: bid amount must be positive")
	}
	if err := orderApp.LockBuyerPurchaseAccumulation(ctx, tx, bidderID); err != nil {
		return err
	}
	decision, err := s.bidPurchaseKYCDecision(ctx, tx, bidderID, bidAmount)
	if err != nil {
		return err
	}
	if decision.Required && !decision.Verified {
		return verificationEntity.ErrKYCRequired
	}
	return nil
}

// ShippingQuoteInvalidator invalidates eligible quotes for one auction lifecycle.
type ShippingQuoteInvalidator interface {
	InvalidateQuotesBySource(ctx context.Context, tx db.Tx, productID uuid.UUID, sourceType string, sourceID uuid.UUID) error
}

// SetShippingQuoteInvalidator wires the shipping quote invalidation capability
// for cross-lifecycle isolation on settlement failure.
func (s *AuctionService) SetShippingQuoteInvalidator(invalidator ShippingQuoteInvalidator) {
	s.shippingQuoteInvalidator = invalidator
}

// requireSellerNotRestricted checks whether the given seller has an active
// commerce restriction. Must be called inside the same transaction as the
// commerce mutation. Returns auth.ErrCommerceRestricted when restricted.
// Fail-closed: an unwired restriction authority denies every restricted-path
// operation instead of silently skipping the check.
func (s *AuctionService) requireSellerNotRestricted(ctx context.Context, tx db.Tx, sellerID uuid.UUID) error {
	if s.commerceGovRepo == nil {
		return fmt.Errorf("commerce restriction authority not configured")
	}
	restricted, _, err := commercegov.IsUserRestricted(ctx, tx, s.commerceGovRepo, sellerID)
	if err != nil {
		return fmt.Errorf("commerce restriction check failed: %w", err)
	}
	if restricted {
		return auth.ErrCommerceRestricted
	}
	return nil
}

// requireSellerBidAuthorityTx is the canonical active-auction continuation
// gate for bids on an already-ACTIVE auction.
// Subscription expiry AND seller commerce restriction never reject a bid: the
// run continues to end_at and the winner still settles. Restriction keeps
// biting at market-entry (Create, Relist, activation) and through the
// settlement-violation machinery — never by freezing a live run.
//
// What still denies, evaluated with the caller's tx (same transaction and
// session as the bid mutation):
//   - seller account not active (suspended/banned/removed) or seller profile
//     missing → auth.ErrMarketAuthorityRequired,
//   - transport failure → wrapped error (fail closed: no bid on an
//     unverifiable seller).
//
// Bidder-side gates (bidder account, bidder restriction, KYC) run separately
// in PlaceBid and are unchanged.
func (s *AuctionService) requireSellerBidAuthorityTx(ctx context.Context, tx db.Tx, sellerID uuid.UUID) error {
	hasAccountAuthority, err := s.roleChecker.HasSellerActiveAuctionAuthorityTx(ctx, tx, sellerID)
	if err != nil {
		return fmt.Errorf("failed to verify seller account authority: %w", err)
	}
	if !hasAccountAuthority {
		return auth.ErrMarketAuthorityRequired
	}
	return nil
}

// requireUserNotRestricted checks whether the given user has an active
// commerce restriction. Used for bidder/buyer restriction checks.
// Must be called inside the same transaction as the commerce mutation.
// Fail-closed when the restriction authority is not wired.
func (s *AuctionService) requireUserNotRestricted(ctx context.Context, tx db.Tx, userID uuid.UUID) error {
	if s.commerceGovRepo == nil {
		return fmt.Errorf("commerce restriction authority not configured")
	}
	restricted, _, err := commercegov.IsUserRestricted(ctx, tx, s.commerceGovRepo, userID)
	if err != nil {
		return fmt.Errorf("commerce restriction check failed: %w", err)
	}
	if restricted {
		return auth.ErrCommerceRestricted
	}
	return nil
}

// buildAuctionPayload creates a JSON payload for auction events.
//
// cancel_reason is stamped ONLY on auction.cancelled events (empty/omitted
// for every other lifecycle event — matching entity.CancelReasonLegacy).
// See entity.CancelReason for the authority vocabulary — an internal
// outbox-audit field, never a public wire field and never a notification
// routing key.
func buildAuctionPayload(auction *entity.Auction, cancelReason ...entity.CancelReason) []byte {
	type payload struct {
		AuctionID     string  `json:"auction_id"`
		SellerID      string  `json:"seller_id"`
		ProductID     string  `json:"product_id"`
		Status        string  `json:"status"`
		StartPrice    int64   `json:"start_price"`
		CurrentBid    *int64  `json:"current_bid,omitempty"`
		CurrentWinner *string `json:"current_winner,omitempty"`
		CancelReason  string  `json:"cancel_reason,omitempty"`
	}
	p := payload{
		AuctionID:  auction.ID.String(),
		SellerID:   auction.SellerID.String(),
		ProductID:  auction.ProductID.String(),
		Status:     string(auction.Status),
		StartPrice: auction.StartPrice,
		CurrentBid: auction.CurrentBid,
	}
	if auction.CurrentWinnerID != nil {
		winner := auction.CurrentWinnerID.String()
		p.CurrentWinner = &winner
	}
	if len(cancelReason) > 0 {
		p.CancelReason = string(cancelReason[0])
	}
	b, _ := json.Marshal(p)
	return b
}

// buildAuctionExtendedPayload creates a JSON payload for the auction.extended
// soft-close event (PASS_18C).
//
// This remains an audit/business event only. The realtime invalidation for the
// same bid is the per-bid auction.bid.updated event, which reaches every
// participant; a second realtime extension frame would duplicate the exact same
// REST reread.
func buildAuctionExtendedPayload(auction *entity.Auction, extension time.Duration) []byte {
	type payload struct {
		AuctionID             string `json:"auction_id"`
		NewEndAt              string `json:"new_end_at"`
		ExtensionSeconds      int64  `json:"extension_seconds"`
		TotalExtensionSeconds int64  `json:"total_extension_seconds"`
	}
	p := payload{
		AuctionID:             auction.ID.String(),
		NewEndAt:              auction.EndAt.Format(time.RFC3339),
		ExtensionSeconds:      int64(extension / time.Second),
		TotalExtensionSeconds: int64(auction.AntiSnipeExtensionTotal / time.Second),
	}
	b, _ := json.Marshal(p)
	return b
}

// buildAuctionBidPayload creates a JSON payload for auction bid events.
//
// previous_winner_id is the canonical pre-bid leader captured under the auction
// row lock. It lets the notification consumer identify the exact leading ->
// outbid transition; consumers must never infer this from client input.
func buildAuctionBidPayload(bid *entity.AuctionBid, previousWinnerID *uuid.UUID) []byte {
	type payload struct {
		BidID            string  `json:"bid_id"`
		AuctionID        string  `json:"auction_id"`
		BidderID         string  `json:"bidder_id"`
		Amount           int64   `json:"amount"`
		PreviousWinnerID *string `json:"previous_winner_id,omitempty"`
	}
	p := payload{
		BidID:     bid.ID.String(),
		AuctionID: bid.AuctionID.String(),
		BidderID:  bid.BidderID.String(),
		Amount:    bid.Amount,
	}
	if previousWinnerID != nil {
		previous := previousWinnerID.String()
		p.PreviousWinnerID = &previous
	}
	b, _ := json.Marshal(p)
	return b
}

// buildAuctionBidUpdatedPayload creates the single per-bid auction-state
// invalidation payload. audience_user_ids is the canonical participant audience
// resolved by the producer; the realtime dispatcher always delivers to the
// seller plus that audience. The frame itself only carries auction_id.
func buildAuctionBidUpdatedPayload(auction *entity.Auction, audienceUserIDs []uuid.UUID) []byte {
	type payload struct {
		AuctionID       string   `json:"auction_id"`
		SellerID        string   `json:"seller_id"`
		Status          string   `json:"status"`
		CurrentBid      *int64   `json:"current_bid,omitempty"`
		CurrentWinnerID *string  `json:"current_winner,omitempty"`
		AudienceUserIDs []string `json:"audience_user_ids"`
	}
	p := payload{
		AuctionID:       auction.ID.String(),
		SellerID:        auction.SellerID.String(),
		Status:          string(auction.Status),
		CurrentBid:      auction.CurrentBid,
		AudienceUserIDs: auctionAudienceIDs(audienceUserIDs),
	}
	if auction.CurrentWinnerID != nil {
		winner := auction.CurrentWinnerID.String()
		p.CurrentWinnerID = &winner
	}
	b, _ := json.Marshal(p)
	return b
}

// buildAuctionEndPayload creates the lifecycle payload used by auction.ended
// and auction.waiting_settlement. All existing lifecycle fields are preserved;
// audience_user_ids is additive delivery metadata consumed only by the
// realtime dispatcher.
func buildAuctionEndPayload(auction *entity.Auction, audienceUserIDs []uuid.UUID) []byte {
	type payload struct {
		AuctionID       string   `json:"auction_id"`
		SellerID        string   `json:"seller_id"`
		ProductID       string   `json:"product_id"`
		Status          string   `json:"status"`
		StartPrice      int64    `json:"start_price"`
		CurrentBid      *int64   `json:"current_bid,omitempty"`
		CurrentWinner   *string  `json:"current_winner,omitempty"`
		AudienceUserIDs []string `json:"audience_user_ids"`
	}
	p := payload{
		AuctionID:       auction.ID.String(),
		SellerID:        auction.SellerID.String(),
		ProductID:       auction.ProductID.String(),
		Status:          string(auction.Status),
		StartPrice:      auction.StartPrice,
		CurrentBid:      auction.CurrentBid,
		AudienceUserIDs: auctionAudienceIDs(audienceUserIDs),
	}
	if auction.CurrentWinnerID != nil {
		winner := auction.CurrentWinnerID.String()
		p.CurrentWinner = &winner
	}
	b, _ := json.Marshal(p)
	return b
}

func auctionAudienceIDs(ids []uuid.UUID) []string {
	if len(ids) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != uuid.Nil {
			out = append(out, id.String())
		}
	}
	return out
}

// ErrBuyNowBelowFloor is returned when buy_now_price is below
// start_price + bid_increment. The canonical pricing floor for BOTH create and
// relist-republish — a client-fixable request error (handlers map it to 400),
// never a server fault.
var ErrBuyNowBelowFloor = fmt.Errorf("buy_now_price must be >= start_price + bid_increment")

// ErrSellerOriginNotConfigured is returned when an auction cannot be created
// because the seller has no valid canonical primary address. GEO-1 parity
// with For Sale: every auction row must carry the search location mirror, so
// creation without an origin is rejected up-front — a client-fixable request
// error (handlers map it to the same 400 SELLER_ORIGIN_NOT_CONFIGURED code as
// For Sale), never a server fault.
var ErrSellerOriginNotConfigured = errors.New("SELLER_ORIGIN_NOT_CONFIGURED: seller requires a primary address before creating an auction")

// CreateAuctionInput contains parameters for creating an auction.
// By default a Product is created inline from the product fields. When
// ProductID is set (Product identity reuse), the auction attaches to that
// existing Product instead of minting a new one; the product must exist and
// belong to the seller.
type CreateAuctionInput struct {
	SellerID uuid.UUID
	// ProductID (optional) — Product identity reuse target.
	ProductID *uuid.UUID
	// Product fields — created atomically with the auction unless reused
	Title            string
	Description      string
	Media            []productEntity.ProductMedia
	VarietyID        *string // master UUID (wire form; XOR with VarietyCustom)
	VarietyCustom    *string // custom name (wire form; XOR with VarietyID)
	SizeCM           *int
	AgeMonths        *int
	Gender           *string
	Breeder          *string
	Bloodline        *string
	Certificates     []string
	ShippingSetupIDs []uuid.UUID
	// Auction-specific fields
	StartPrice   int64
	BidIncrement int64
	BuyNowPrice  *int64
	// Timing: the seller picks a start mode and an absolute end_at; the service
	// resolves the authoritative start_at and validates the derived initial
	// duration server-side. The client never supplies a duration authority.
	StartMode        entity.StartMode
	ScheduledStartAt *time.Time // required only when StartMode == StartModeScheduled
	EndAt            time.Time
	// Shipping readiness
	PreparationTime forsaleEntity.PreparationTime
}

// Create creates a new auction. CREATE = PUBLISH: there is no draft state —
// the auction is constructed already scheduled (or activated immediately for
// an immediate start) after clearing the shared market-entry gate.
//
// LOCK DISCIPLINE:
// - Validate product reference
// - Create auction
// - Emit outbox event
//
// All operations happen within the same transaction for atomicity.
func (s *AuctionService) Create(
	ctx context.Context,
	tx db.Tx,
	input CreateAuctionInput,
) (*entity.Auction, error) {
	// Validate seller account status
	if err := s.accountStatus.EnsureActive(ctx, input.SellerID); err != nil {
		return nil, fmt.Errorf("seller account not active: %w", err)
	}

	// COMMERCE RESTRICTION: Reject restricted seller before any auction creation.
	// Checked at the creation boundary; scheduleAuctionInternal re-checks inside
	// the same transaction for activation paths.
	if err := s.requireSellerNotRestricted(ctx, tx, input.SellerID); err != nil {
		return nil, err
	}

	// Resolve start_at from the seller's chosen start mode and validate the
	// seller-chosen end_at. Server time is the only trustworthy "now" — this is
	// the sole source of truth for the 1 minute .. 96 hour initial duration
	// bound.
	startAt, endAt, err := entity.ResolveAuctionTiming(input.StartMode, input.ScheduledStartAt, input.EndAt, time.Now())
	if err != nil {
		return nil, err
	}

	// Validate buy_now_price >= start_price + bid_increment
	if input.BuyNowPrice != nil && *input.BuyNowPrice < input.StartPrice+input.BidIncrement {
		return nil, ErrBuyNowBelowFloor
	}

	shippingSetupIDs, err := shippingApp.ValidateSellableShippingSelection(
		ctx,
		tx,
		s.shippingSetupRepo,
		s.shippingCoverageRepo,
		input.SellerID,
		input.ShippingSetupIDs,
	)
	if err != nil {
		return nil, err
	}

	// GEO INITIALIZATION (GEO-1): stamp the denormalized search location
	// from the seller's canonical primary address onto the new row, inside
	// the same transaction as the INSERT. ResolveListingOriginForWrite locks
	// the seller's address book first (the same lock address-book mutations
	// take), so the read-then-insert cannot race a concurrent primary
	// switch; a primary change committed right after this transaction is
	// picked up by the addresses trigger. Without a valid primary the
	// auction is rejected — parity with For Sale's origin requirement.
	provinceID, cityID, err := commerceshared.ResolveListingOriginForWrite(ctx, tx, s.addressRepo, input.SellerID)
	if err != nil {
		if errors.Is(err, commerceshared.ErrListingOriginNotConfigured) {
			return nil, fmt.Errorf("seller has no valid primary address: %w", ErrSellerOriginNotConfigured)
		}
		return nil, err
	}

	// Resolve the auctioned Product: reuse an existing Product (stable
	// Identity) when ProductID is supplied, otherwise mint one inline —
	// atomically with the auction in the same transaction (mirrors
	// ForSaleRepositoryImpl.Create()).
	var productID uuid.UUID
	if input.ProductID != nil {
		existing, err := s.productRepo.GetByID(ctx, tx, *input.ProductID)
		if err != nil {
			return nil, fmt.Errorf("reuse product failed: %w", err)
		}
		if existing.SellerID != input.SellerID {
			return nil, fmt.Errorf("cannot create auction on product owned by another seller")
		}
		// INVARIANT: Product must not already belong to any selling surface.
		// ClaimSellingSurface uses SELECT ... FOR UPDATE to prevent concurrent
		// attachment to both ForSale and Auction.
		if err := s.productRepo.ClaimSellingSurface(ctx, tx, existing.ID, productEntity.SellingSurfaceAuction); err != nil {
			return nil, fmt.Errorf("cannot attach auction to product: %w", err)
		}
		productID = existing.ID
	} else {
		// Canonical Product validation for mint
		if err := productEntity.ValidateTitle(&input.Title); err != nil {
			return nil, err
		}
		if err := productEntity.ValidateDescription(&input.Description); err != nil {
			return nil, err
		}
		if input.Certificates != nil {
			if err := productEntity.ValidateCertificates(&input.Certificates); err != nil {
				return nil, err
			}
		}
		if pt := string(input.PreparationTime); pt != "" {
			if err := productEntity.ValidatePreparationTime(&pt); err != nil {
				return nil, err
			}
		}
		media := input.Media
		if media == nil {
			media = []productEntity.ProductMedia{}
		}
		// Variety source is explicit (variety_id XOR variety_custom); master
		// existence is verified here. Display name is derived at read time.
		varietyID, varietyCustom, verr := productEntity.ParseVarietySource(input.VarietyID, input.VarietyCustom)
		if verr != nil {
			return nil, fmt.Errorf("invalid variety source: %w", verr)
		}
		var varietyDisplay string
		if varietyID != nil {
			display, derr := s.productRepo.GetVarietyDisplayName(ctx, tx, *varietyID)
			if derr != nil {
				return nil, fmt.Errorf("invalid variety_id: %w", derr)
			}
			varietyDisplay = display
		} else if varietyCustom != nil {
			varietyDisplay = *varietyCustom
		}
		product := &productEntity.Product{
			SellerID:           input.SellerID,
			Title:              input.Title,
			Description:        input.Description,
			MediaURLs:          media,
			VarietyID:          varietyID,
			VarietyCustom:      varietyCustom,
			VarietyDisplayName: varietyDisplay,
			SizeCm:             input.SizeCM,
			AgeMonths:          input.AgeMonths,
			Gender:             input.Gender,
			Breeder:            input.Breeder,
			Bloodline:          input.Bloodline,
			Certificates:       input.Certificates,
			PreparationTime:    string(input.PreparationTime),
			SellingSurface:     productEntity.SellingSurfaceAuction,
		}
		if err := s.productRepo.Create(ctx, tx, product); err != nil {
			return nil, fmt.Errorf("failed to create product: %w", err)
		}
		productID = product.ID
	}

	// Create the auction — already in its initial market state (scheduled);
	// Product content (title, description, koi attributes,
	// preparation, media) is owned by Product entity, not by Auction.
	auction := entity.NewScheduled(
		input.SellerID,
		productID,
		input.StartPrice,
		input.BidIncrement,
		input.BuyNowPrice,
		startAt,
		endAt,
	)
	auction.ProvinceID = &provinceID
	auction.CityID = &cityID

	// Persist auction
	if err := s.auctionRepo.CreateTx(ctx, tx, auction); err != nil {
		return nil, fmt.Errorf("failed to create auction: %w", err)
	}

	if err := shippingApp.ReplaceSellableShippingSelection(
		ctx,
		tx,
		s.productShippingRepo,
		productID,
		shippingSetupIDs,
	); err != nil {
		return nil, err
	}

	// Emit outbox event
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("auction.created", auction.ID, buildAuctionPayload(auction))); err != nil {
		return nil, fmt.Errorf("failed to insert outbox event: %w", err)
	}

	// CREATE = PUBLISH: the auction reaches the single market-entry gate
	// (ownership + restriction + market authority + shipping coverage) in this
	// same transaction, so no path can bypass it. It persists as scheduled and,
	// for an immediate start, progresses straight through to active below.
	if err := s.validateScheduleGates(ctx, tx, auction, input.SellerID); err != nil {
		return nil, err
	}
	if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
		return nil, fmt.Errorf("failed to schedule auction: %w", err)
	}
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("auction.scheduled", auction.ID, buildAuctionPayload(auction))); err != nil {
		return nil, fmt.Errorf("failed to insert outbox event: %w", err)
	}

	if input.StartMode == entity.StartModeNow {
		if err := auction.Activate(); err != nil {
			return nil, err
		}
		if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
			return nil, fmt.Errorf("failed to activate auction: %w", err)
		}
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("auction.activated", auction.ID, buildAuctionPayload(auction))); err != nil {
			return nil, fmt.Errorf("failed to insert outbox event: %w", err)
		}
	}

	s.log.Info("Auction created",
		zap.String("auction_id", auction.ID.String()),
		zap.String("seller_id", auction.SellerID.String()),
		zap.String("product_id", auction.ProductID.String()),
		zap.String("status", string(auction.Status)),
	)

	return auction, nil
}

// validateScheduleGates performs the shared ownership + COMMERCE RESTRICTION +
// MARKET AUTHORITY + SHIPPING COVERAGE checks required before an auction may
// (re)enter the market. It performs no state mutation, so every entry path —
// create and relist-republish — runs the identical gate. There is no separate
// schedule step: create IS the schedule (create = publish).
func (s *AuctionService) validateScheduleGates(
	ctx context.Context,
	tx db.Tx,
	auction *entity.Auction,
	callerID uuid.UUID,
) error {
	// Validate ownership
	if !s.ownership.IsSeller(callerID, auction.SellerID) {
		return auth.ErrSellerRequired
	}

	// COMMERCE RESTRICTION: Reject restricted seller before schedule/activation.
	// Checked inside the same transaction as the state mutation (TOCTOU prevention).
	if err := s.requireSellerNotRestricted(ctx, tx, callerID); err != nil {
		return err
	}

	// MARKET AUTHORITY CHECK: Scheduling requires active seller subscription.
	// REQUIRED-1: evaluated with the caller's tx so check and mutation run in
	// the same transaction and session (no pool-based read, no
	// cross-connection snapshot skew between the check and the commit).
	hasCapability, err := s.roleChecker.HasActiveSellerCapabilityTx(ctx, tx, callerID)
	if err != nil {
		return fmt.Errorf("failed to verify market authority: %w", err)
	}
	if !hasCapability {
		return auth.ErrMarketAuthorityRequired
	}

	// SHIPPING COVERAGE CHECK: optional (owner canonical). An empty shipping
	// selection publishes anyway (delivery covered via a manual shipping
	// quote). When options ARE linked, at least one must have active
	// coverage; otherwise buyers could never checkout via the option path.
	return s.ensureShippingCoverage(ctx, tx, auction.ProductID)
}

// ensureShippingCoverage verifies an optional shipping selection: when zero
// options are linked the auction publishes anyway (quote covers delivery).
// When options ARE linked, at least one must have an active
// (is_available=true) coverage row.
//
// Returns shippingApp.ErrShippingNotConfigured when linked options exist but
// none is coverable, so upstream handlers can surface the canonical
// SHIPPING_NOT_CONFIGURED code.
func (s *AuctionService) ensureShippingCoverage(
	ctx context.Context,
	tx db.Tx,
	productID uuid.UUID,
) error {
	options, err := s.productShippingRepo.GetByProduct(ctx, tx, productID)
	if err != nil {
		return fmt.Errorf("failed to load shipping options: %w", err)
	}
	if len(options) == 0 {
		return nil // Optional shipping: no options linked — publish anyway.
	}
	for _, opt := range options {
		coverages, err := s.shippingCoverageRepo.GetByShippingSetup(ctx, tx, opt.ID)
		if err != nil {
			return fmt.Errorf("failed to load coverage for option %s: %w", opt.ID, err)
		}
		for _, c := range coverages {
			if c.IsAvailable {
				return nil // At least one option can serve buyers — schedule is safe.
			}
		}
	}
	return shippingApp.ErrShippingNotConfigured
}

// UpdateScheduledInput contains parameters for updating a scheduled auction.
// Allowed: Product content (title/description) + timing (start_at/end_at).
// Pricing is immutable once scheduled.
type UpdateScheduledInput struct {
	AuctionID   uuid.UUID
	CallerID    uuid.UUID
	Title       *string
	Description *string
	StartAt     time.Time
	EndAt       time.Time
}

// UpdateScheduled updates a scheduled auction (restricted fields) and its
// Product content atomically.
func (s *AuctionService) UpdateScheduled(
	ctx context.Context,
	tx db.Tx,
	input UpdateScheduledInput,
) error {
	// Lock auction
	auction, err := s.auctionRepo.GetForUpdate(ctx, tx, input.AuctionID)
	if err != nil {
		return err
	}

	// Validate ownership
	if !s.ownership.IsSeller(input.CallerID, auction.SellerID) {
		return auth.ErrSellerRequired
	}

	// Lifecycle guard before any Product mutation
	if auction.Status != entity.StatusScheduled {
		return &entity.InvalidOperationError{Status: auction.Status, Reason: "can only update scheduled auctions"}
	}

	// Canonical Product validation (title/description only for scheduled)
	patch := productEntity.ProductContentPatch{
		Title:       input.Title,
		Description: input.Description,
	}
	if err := patch.Validate(); err != nil {
		return err
	}

	// Product content authority: update products.title/description when provided.
	if input.Title != nil || input.Description != nil {
		if s.productRepo == nil {
			return fmt.Errorf("product repo not wired for auction scheduled update")
		}
		product, err := s.productRepo.GetByID(ctx, tx, auction.ProductID)
		if err != nil {
			return fmt.Errorf("failed to load product for auction update: %w", err)
		}
		if product.SellerID != auction.SellerID {
			return fmt.Errorf("product ownership mismatch")
		}
		patch.ApplyTo(product)
		product.UpdatedAt = time.Now()
		if err := s.productRepo.Update(ctx, tx, product); err != nil {
			return fmt.Errorf("failed to update product: %w", err)
		}
	}

	// Update scheduled auction timing
	if err := auction.UpdateScheduled(
		input.StartAt,
		input.EndAt,
	); err != nil {
		return err
	}

	// Persist
	if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
		return err
	}

	return nil
}

// CancelInput contains parameters for cancelling an auction.
type CancelInput struct {
	AuctionID uuid.UUID
	CallerID  uuid.UUID
}

// Cancel cancels an auction.
//
// Can cancel from:
// - Scheduled: Always allowed
// - Active: Only if no bids
//
// LOCK DISCIPLINE:
// - Lock Auction (FOR UPDATE)
// - Validate ownership
// - Validate can cancel
// - Update auction
// - Emit outbox event
func (s *AuctionService) Cancel(
	ctx context.Context,
	tx db.Tx,
	input CancelInput,
) error {
	// Lock auction
	auction, err := s.auctionRepo.GetForUpdate(ctx, tx, input.AuctionID)
	if err != nil {
		return err
	}

	// Validate ownership
	if !s.ownership.IsSeller(input.CallerID, auction.SellerID) {
		return auth.ErrSellerRequired
	}

	// Validate can cancel
	if !auction.CanCancel() {
		return fmt.Errorf("auction cannot be cancelled in status %s with existing bids", auction.Status)
	}

	// Cancel
	if err := auction.Cancel(); err != nil {
		return err
	}

	// Persist
	if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
		return err
	}

	// Emit outbox event
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("auction.cancelled", auction.ID, buildAuctionPayload(auction, entity.CancelReasonSeller))); err != nil {
		return fmt.Errorf("failed to insert outbox event: %w", err)
	}

	return nil
}

// RelistInput contains parameters for REPUBLISHING a finished auction.
//
// Create-like payload by owner decision: relist IS the create form run again
// (autofilled, end time re-chosen), so it carries the same run-shaping
// authorities as create — timing (start mode + absolute end_at) and pricing —
// plus an optional Product content patch. Product identity and shipping
// selection are deliberately NOT part of it: the auction's Product is already
// bound and its shipping coverage is re-validated by the schedule gate, not
// re-selected.
type RelistInput struct {
	AuctionID uuid.UUID
	CallerID  uuid.UUID
	// Timing (create authority: entity.ResolveAuctionTiming)
	StartMode        entity.StartMode
	ScheduledStartAt *time.Time // required only when StartMode == StartModeScheduled
	EndAt            time.Time
	// Pricing (create authority: start price, increment, buy-now floor)
	StartPrice   int64
	BidIncrement int64
	BuyNowPrice  *int64
	// Product content patch — nil fields keep the Product's current values.
	// Variety source change is explicit XOR (variety_id / variety_custom);
	// when either is set the product's canonical source AND display are
	// rewritten together (no stale source left behind).
	Title           *string
	Description     *string
	Media           *[]productEntity.ProductMedia
	VarietyID       *string
	VarietyCustom   *string
	SizeCM          *int
	AgeMonths       *int
	Gender          *string
	Breeder         *string
	Bloodline       *string
	Certificates    *[]string
	PreparationTime *string
}

// Relist REPUBLISHES a finished auction: ended (no bid/winner/order) or
// lapsed -> scheduled (or active for start_mode=now), with a fresh run.
//
// OWNER BUSINESS TRUTH: relist = republish via the create form. Same record,
// new run, NO draft detour — the create-form UX must behave identically the
// second time around.
//
// LOCK DISCIPLINE:
//   - Lock Auction (FOR UPDATE)
//   - Shared schedule gates (ownership, restriction, market authority, coverage)
//   - Canonical timing + pricing validation (identical to create)
//   - Optional Product content patch (identical to update authority)
//   - Entity gate + lifecycle reset (entity.Relist)
//   - Invalidate stale shipping quotes, persist, emit auction.scheduled
//     (+ auction.activated for start_mode=now — same events as create)
func (s *AuctionService) Relist(
	ctx context.Context,
	tx db.Tx,
	input RelistInput,
) (*entity.Auction, error) {
	auction, err := s.auctionRepo.GetForUpdate(ctx, tx, input.AuctionID)
	if err != nil {
		return nil, err
	}

	// SAME GATE AS CREATE/SCHEDULE: an auction may only (re)enter the market
	// with live market authority, an unrestricted seller, and coverable shipping.
	if err := s.validateScheduleGates(ctx, tx, auction, input.CallerID); err != nil {
		return nil, err
	}

	// GEO-2: relist reactivates the SAME row (no INSERT), so the GEO-1
	// create-time stamp never runs here. Revalidate the canonical primary
	// origin with the same helper and contract as create: a relist without a
	// valid primary is rejected with SELLER_ORIGIN_NOT_CONFIGURED and the row
	// is left untouched. Placement is deliberate — after the ownership,
	// restriction and market-authority gates so existing denial precedence is
	// unchanged, and before any product/auction mutation so a rejection cannot
	// leave a partial republish. The advisory lock is taken inside the same
	// transaction, so validation cannot race a primary change; a change
	// committed right after this transaction is applied by the addresses
	// trigger (GEO-2 scoped to market rows).
	if _, _, err := commerceshared.ResolveListingOriginForWrite(ctx, tx, s.addressRepo, auction.SellerID); err != nil {
		if errors.Is(err, commerceshared.ErrListingOriginNotConfigured) {
			return nil, fmt.Errorf("seller has no valid primary address: %w", ErrSellerOriginNotConfigured)
		}
		return nil, err
	}

	// Canonical timing authority (identical to create): server clock is the
	// only "now", 1 minute .. 96 hour INITIAL duration bound, future scheduled
	// start, 30-day horizon.
	startAt, endAt, err := entity.ResolveAuctionTiming(input.StartMode, input.ScheduledStartAt, input.EndAt, time.Now())
	if err != nil {
		return nil, err
	}

	// Canonical pricing floor (identical to create).
	if input.BuyNowPrice != nil && *input.BuyNowPrice < input.StartPrice+input.BidIncrement {
		return nil, ErrBuyNowBelowFloor
	}

	// Product content authority: apply the provided patch before the run commits.
	// Variety source is handled separately from the display-only patch so a
	// master↔custom switch updates variety_id/variety_custom/variety together.
	patch := productEntity.ProductContentPatch{
		Title:           input.Title,
		Description:     input.Description,
		MediaURLs:       input.Media,
		SizeCM:          input.SizeCM,
		AgeMonths:       input.AgeMonths,
		Gender:          input.Gender,
		Breeder:         input.Breeder,
		Bloodline:       input.Bloodline,
		Certificates:    input.Certificates,
		PreparationTime: input.PreparationTime,
	}
	if err := patch.Validate(); err != nil {
		return nil, err
	}
	var newVarietyID *uuid.UUID
	var newVarietyCustom *string
	if input.VarietyID != nil || input.VarietyCustom != nil {
		var perr error
		newVarietyID, newVarietyCustom, perr = productEntity.ParseVarietySource(input.VarietyID, input.VarietyCustom)
		if perr != nil {
			return nil, fmt.Errorf("invalid variety source: %w", perr)
		}
	}
	hasProductContent := input.Title != nil || input.Description != nil || input.Media != nil ||
		newVarietyID != nil || newVarietyCustom != nil ||
		input.SizeCM != nil || input.AgeMonths != nil || input.Gender != nil || input.Breeder != nil ||
		input.Bloodline != nil || input.Certificates != nil || input.PreparationTime != nil
	if hasProductContent {
		if s.productRepo == nil {
			return nil, fmt.Errorf("product repo not wired for auction relist")
		}
		product, err := s.productRepo.GetByID(ctx, tx, auction.ProductID)
		if err != nil {
			return nil, fmt.Errorf("failed to load product for auction relist: %w", err)
		}
		if product.SellerID != auction.SellerID {
			return nil, fmt.Errorf("product ownership mismatch")
		}
		patch.ApplyTo(product)
		if newVarietyID != nil || newVarietyCustom != nil {
			if newVarietyID != nil {
				display, derr := s.productRepo.GetVarietyDisplayName(ctx, tx, *newVarietyID)
				if derr != nil {
					return nil, fmt.Errorf("invalid variety_id: %w", derr)
				}
				product.VarietyDisplayName = display
			} else if newVarietyCustom != nil {
				product.VarietyDisplayName = *newVarietyCustom
			}
			product.VarietyID = newVarietyID
			product.VarietyCustom = newVarietyCustom
		}
		product.UpdatedAt = time.Now()
		if err := s.productRepo.Update(ctx, tx, product); err != nil {
			return nil, fmt.Errorf("failed to update product on relist: %w", err)
		}
	}

	// ENTITY: gate (ended-no-outcome | lapsed) + lifecycle reset + new run.
	if err := auction.Relist(startAt, endAt, input.StartPrice, input.BidIncrement, input.BuyNowPrice); err != nil {
		return nil, err
	}

	// CROSS-LIFECYCLE: drop quotes produced by the finished run so no stale
	// quote can price the republished auction.
	if s.shippingQuoteInvalidator != nil {
		if err := s.shippingQuoteInvalidator.InvalidateQuotesBySource(ctx, tx, auction.ProductID, "auction", auction.ID); err != nil {
			return nil, fmt.Errorf("failed to invalidate shipping quotes for relist: %w", err)
		}
	}

	if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
		return nil, fmt.Errorf("failed to persist auction relist: %w", err)
	}
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("auction.scheduled", auction.ID, buildAuctionPayload(auction))); err != nil {
		return nil, fmt.Errorf("failed to insert outbox event: %w", err)
	}

	// start_mode=now republishes straight to live — same event pair as create.
	if input.StartMode == entity.StartModeNow {
		if err := auction.Activate(); err != nil {
			return nil, err
		}
		if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
			return nil, fmt.Errorf("failed to activate relisted auction: %w", err)
		}
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("auction.activated", auction.ID, buildAuctionPayload(auction))); err != nil {
			return nil, fmt.Errorf("failed to insert outbox event: %w", err)
		}
	}

	s.log.Info("Auction republished",
		zap.String("auction_id", auction.ID.String()),
		zap.String("seller_id", auction.SellerID.String()),
		zap.String("status", string(auction.Status)),
	)

	return auction, nil
}

// PlaceBidInput contains parameters for placing a bid.
type PlaceBidInput struct {
	AuctionID      uuid.UUID
	BidderID       uuid.UUID
	Amount         int64
	IdempotencyKey string
}

// PlaceBid places a bid on an active auction.
//
// LOCK DISCIPLINE:
// - Check idempotency (get existing bid by key)
// - Lock Auction (FOR UPDATE)
// - Validate via entity.PlaceBid()
// - Insert auction_bid
// - Update auction.current_bid
// - Emit outbox event
//
// Must use idempotency_key from request for retry safety.
func (s *AuctionService) PlaceBid(
	ctx context.Context,
	tx db.Tx,
	input PlaceBidInput,
) (*entity.AuctionBid, error) {
	// Validate idempotency key
	if input.IdempotencyKey == "" {
		return nil, fmt.Errorf("idempotency key is required")
	}

	// Validate bidder account status
	if err := s.accountStatus.EnsureActive(ctx, input.BidderID); err != nil {
		return nil, fmt.Errorf("bidder account not active: %w", err)
	}

	// COMMERCE RESTRICTION: Reject restricted bidder before any bid mutation.
	// Checked inside the same transaction as the bid to prevent TOCTOU bypass.
	if err := s.requireUserNotRestricted(ctx, tx, input.BidderID); err != nil {
		return nil, err
	}

	// Check for existing bid with same idempotency key scoped to this bidder.
	// Scoping to bidder prevents cross-actor collision: two different bidders
	// using the same key string on the same auction are independent.
	existingBid, err := s.bidRepo.GetByAuctionAndIdempotencyKey(ctx, tx, input.AuctionID, input.BidderID, input.IdempotencyKey)
	if err != nil {
		return nil, fmt.Errorf("failed to check idempotency: %w", err)
	}
	if existingBid != nil {
		// Idempotent replay for this bidder: return their existing bid.
		return existingBid, nil
	}

	// GLOBAL KYC GATE (authoritative, inside the same transaction as mutation):
	// see the post-validation gate below. It must consume the backend-validated
	// bid amount, so it runs after auction.PlaceBid validates the bid.

	// Lock auction
	auction, err := s.auctionRepo.GetForUpdate(ctx, tx, input.AuctionID)
	if err != nil {
		return nil, err
	}

	// Seller bid gate (Owner final decisions 1-3 / Option A):
	// subscription-exempt and restriction-exempt, tx-scoped.
	// See requireSellerBidAuthorityTx for the contract.
	if err := s.requireSellerBidAuthorityTx(ctx, tx, auction.SellerID); err != nil {
		return nil, err
	}

	// BLOCK: bilateral denial for a new bidder↔seller commitment, enforced in
	// this mutation tx (pair lock + check) before bid creation, auction
	// mutation, or outbox side effects. Fail-closed when unwired. A bid that
	// committed before the block remains valid; only new bids are denied.
	if err := commerceshared.RequireNoRelationshipBlock(ctx, tx, s.blockGuard, input.BidderID, auction.SellerID); err != nil {
		return nil, err
	}

	// Canonical leading -> outbid transition input: capture the previous leader
	// while the auction row is locked and BEFORE PlaceBid overwrites the winner.
	// Never derive this from client input or a WebSocket payload.
	var previousWinnerID *uuid.UUID
	if auction.CurrentWinnerID != nil {
		previous := *auction.CurrentWinnerID
		previousWinnerID = &previous
	}

	// Validate and place bid via entity. The entity is the backend validation
	// authority for the bid amount (active/live/seller/minimum rules). It only
	// mutates the in-memory aggregate; nothing is persisted yet.
	now := time.Now()
	endAtBeforeBid := auction.EndAt
	if err := auction.PlaceBid(input.BidderID, input.Amount, now); err != nil {
		return nil, err
	}
	extended := auction.EndAt.After(endAtBeforeBid)

	// GLOBAL KYC GATE (authoritative, inside the same transaction as mutation):
	// evaluate completed lifetime accumulation + this backend-validated bid
	// amount with the one canonical Buy/Bid authority. The replay path above
	// returns before this point and mutates nothing; every NEW bid must pass
	// this gate before the bid row is written. Lookup errors propagate, so an
	// infrastructure failure can never permit a bid.
	if err := s.enforceBidderKYC(ctx, tx, input.BidderID, input.Amount); err != nil {
		return nil, err
	}

	// Create bid entity
	bid, err := entity.NewAuctionBid(
		input.AuctionID,
		input.BidderID,
		input.Amount,
		input.IdempotencyKey,
	)
	if err != nil {
		return nil, err
	}

	// Insert bid
	if err := s.bidRepo.CreateTx(ctx, tx, bid); err != nil {
		// Handle UNIQUE constraint violation for idempotency (per-bidder race).
		if isUniqueViolationError(err) {
			// Load and return this bidder's existing bid.
			existing, loadErr := s.bidRepo.GetByAuctionAndIdempotencyKey(ctx, tx, input.AuctionID, input.BidderID, input.IdempotencyKey)
			if loadErr != nil {
				return nil, fmt.Errorf("idempotency conflict and failed to load existing bid: %w", loadErr)
			}
			return existing, nil
		}
		return nil, fmt.Errorf("failed to create bid: %w", err)
	}

	// Update auction with new current bid
	if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
		return nil, fmt.Errorf("failed to update auction: %w", err)
	}

	// Emit outbox event for bid placed
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("auction.bid.placed", bid.ID, buildAuctionBidPayload(bid, previousWinnerID))); err != nil {
		return nil, fmt.Errorf("failed to insert outbox event: %w", err)
	}

	// One canonical participant audience for this bid. Existing participants
	// whose My Bids current_bid/viewer_rank changed must reread REST even when
	// they are neither the previous nor the new leader.
	audience, audienceErr := s.bidRepo.ListDistinctBidderIDs(ctx, tx, auction.ID)
	if audienceErr != nil {
		return nil, fmt.Errorf("failed to resolve auction bid audience: %w", audienceErr)
	}

	// Emit per-bid auction-state invalidation. The bare InsertEvent key
	// (auction.bid.updated.<auctionID>) would silently swallow every bid after
	// the first; the bid ID suffix makes every legitimate bid distinct while
	// keeping retries idempotent.
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithSuffix("auction.bid.updated", auction.ID, buildAuctionBidUpdatedPayload(auction, audience), bid.ID.String())); err != nil {
		return nil, fmt.Errorf("failed to insert outbox event: %w", err)
	}

	// Soft-close (anti-sniping): emit the business/audit event when the bid
	// landed in the closing window and extended EndAt. Realtime is intentionally
	// NOT registered for this event: the per-bid auction.bid.updated above is
	// the one canonical invalidation, and its REST reread already carries the
	// new end_at. One auction may legitimately extend more than once, so the
	// event key is scoped to the bid that caused this extension.
	if extended {
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithSuffix("auction.extended", auction.ID, buildAuctionExtendedPayload(auction, auction.EndAt.Sub(endAtBeforeBid)), bid.ID.String())); err != nil {
			return nil, fmt.Errorf("failed to insert outbox event: %w", err)
		}
		s.log.Info("Auction soft-close extended",
			zap.String("auction_id", auction.ID.String()),
			zap.Time("new_end_at", auction.EndAt),
			zap.Duration("total_extension", auction.AntiSnipeExtensionTotal),
		)
	}

	s.log.Info("Bid placed",
		zap.String("bid_id", bid.ID.String()),
		zap.String("auction_id", auction.ID.String()),
		zap.String("bidder_id", input.BidderID.String()),
		zap.Int64("amount", input.Amount),
	)

	return bid, nil
}

// sellerQuoteRequiredForWinner determines whether the seller must provide a
// private shipping quote before the winner can resolve shipping (Case A).
//
// The winner's PRIMARY shipping address (purpose='shipping',
// is_available_for_checkout=true) is resolved; when no shipping setup linked
// to the auctioned product covers that destination, a private quote is
// required. Returns false when the winner has no usable primary address yet
// (the buyer resolves shipping — and provides an address — at checkout time).
func (s *AuctionService) sellerQuoteRequiredForWinner(
	ctx context.Context,
	tx db.Tx,
	auction *entity.Auction,
) (bool, error) {
	required, _, err := s.EvaluateSellerQuoteRequirement(ctx, tx, auction)
	return required, err
}

// EvaluateSellerQuoteRequirement computes the CURRENT seller quote obligation
// from the latest normal shipping configuration and the winner's current
// primary address. It is the single reconciliation point for the settlement
// worker: a quote obligation must never be enforced from a stale
// seller_action_required snapshot alone.
//
// evaluable=false means the winner has no usable primary shipping address yet;
// callers must fall back to the stored lifecycle classification rather than
// inventing a new obligation.
func (s *AuctionService) EvaluateSellerQuoteRequirement(
	ctx context.Context,
	tx db.Tx,
	auction *entity.Auction,
) (required bool, evaluable bool, err error) {
	if auction.WinnerID() == nil {
		return false, false, nil
	}
	if s.addressRepo == nil || s.shippingSvc == nil {
		// Tests/workers without the shipping dependencies cannot re-evaluate;
		// callers fall back to the stored lifecycle classification.
		return false, false, nil
	}
	winnerID := *auction.WinnerID()

	primary, err := s.addressRepo.GetPrimaryByUserID(ctx, tx, winnerID)
	if err != nil {
		return false, false, err
	}
	if primary == nil || !primary.IsAvailableForCheckout {
		// Winner has no usable primary address yet. The obligation cannot be
		// evaluated from normal coverage; leave the existing lifecycle
		// classification untouched.
		return false, false, nil
	}

	// A shipping setup covers the winner's destination when at least one
	// delivery option is available for the winner's province/city. No usable
	// option means the seller must provide a private quote.
	options, err := s.shippingSvc.CheckDeliveryAvailabilityForProduct(ctx, tx, auction.ProductID, primary.ProvinceID, primary.CityID)
	if err != nil {
		return false, true, err
	}
	return len(options) == 0, true, nil
}

// RescheduleAfterSettlementFailure atomically auto-reschedules a
// waiting_settlement auction after a settlement failure: settlement context is
// cleared on the entity and the auction re-enters the market at start=now,
// end=now+ORIGINAL duration (the seller's chosen run length, before any
// anti-sniping soft-close extension). Callers must already hold the auction
// FOR UPDATE. Persist via auctionRepo.UpdateTx within the same transaction; the
// caller emits auction.settlement_failed as the audit event for this transition.
func (s *AuctionService) RescheduleAfterSettlementFailure(
	ctx context.Context,
	tx db.Tx,
	auction *entity.Auction,
) error {
	if err := auction.RescheduleAfterSettlementFailure(); err != nil {
		return err
	}
	// CROSS-LIFECYCLE ISOLATION: invalidate all ACTIVE shipping quotes
	// for this product so no stale quote from the previous settlement
	// lifecycle can be used in the next lifecycle.
	if s.shippingQuoteInvalidator != nil {
		if err := s.shippingQuoteInvalidator.InvalidateQuotesBySource(ctx, tx, auction.ProductID, "auction", auction.ID); err != nil {
			return fmt.Errorf("failed to invalidate shipping quotes on settlement failure: %w", err)
		}
	}
	if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
		return fmt.Errorf("failed to persist auction reschedule after settlement failure: %w", err)
	}
	return nil
}

// EndAuctionInput contains parameters for ending an auction internally.
// Used by the auction end worker. Shipping details are NOT worker concerns:
// the winner supplies them in the shared Checkout (POST /orders bid-win).
type EndAuctionInput struct {
	AuctionID uuid.UUID
}

// EndAuctionInternal ends an auction and prepares it for settlement.
// This is called by the auction end worker.
//
// For auctions with no bids: simply ends the auction (no order_id set).
// For auctions with bids:
//   - Transitions to waiting_settlement status
//   - SellerActionRequired is classified from the winner's primary-address
//     coverage (seller must provide a private quote when no shipping setup
//     covers the winner's destination)
//   - Winner must complete the shared Checkout (POST /orders bid-win) inside
//     the canonical settlement window: end_at + 24h
//
// The worker NEVER creates orders: auction-sourced orders are created only by
// POST /orders, which binds auction.OrderID in the same transaction.
//
// LOCK DISCIPLINE:
// - Lock Auction (FOR UPDATE)
// - Validate status = active
// - Check NOT already settled (order_id is NULL)
// - Transition status based on winner existence
// - Emit outbox events
//
// SETTLEMENT SAFETY: Once order_id is set, no further order can be created.
func (s *AuctionService) EndAuctionInternal(
	ctx context.Context,
	tx db.Tx,
	input EndAuctionInput,
) error {
	// Lock auction
	auction, err := s.auctionRepo.GetForUpdate(ctx, tx, input.AuctionID)
	if err != nil {
		return err
	}

	// Validate auction is active
	if auction.Status != entity.StatusActive {
		// Already processed, skip
		return nil
	}

	// REVALIDATION (F22D-001): phase-1 discovery used DB NOW() but the
	// authoritative eligibility must be proven after the row is locked.
	// If a concurrent PlaceBid extended EndAt (anti-sniping) after phase-1,
	// the auction is no longer expired and must NOT be ended here.
	if time.Now().Before(auction.EndAt) {
		s.log.Info("Auction no longer expired, skipping stale end",
			zap.String("auction_id", auction.ID.String()),
			zap.Time("end_at", auction.EndAt),
		)
		return nil
	}

	// NOTE: Shipping details are NOT worker concerns: the worker only
	// transitions auction state. The winner supplies address + shipping in the
	// shared Checkout (POST /orders bid-win).
	if auction.HasWinner() {
		// Winner exists - transition to waiting_settlement. The winner
		// completes the shared Checkout to create the order.
		if err := auction.TransitionToWaitingSettlement(); err != nil {
			return err
		}

		// Canonical Case A/B classification: determine whether the seller must
		// provide a private shipping quote before the winner can complete
		// checkout. The winner's primary shipping address is resolved and
		// checked against the product's shipping coverage. When no selected
		// shipping setup covers the winner's destination, the seller must act
		// (seller_action_required = true). Fail-open (false) if the winner has
		// no primary address yet or coverage cannot be determined — the
		// settlement-window deadline then applies, and the winner resolves
		// shipping at checkout time.
		requiresSellerQuote, err := s.sellerQuoteRequiredForWinner(ctx, tx, auction)
		if err != nil {
			s.log.Warn("seller_action_required determination failed, defaulting false",
				zap.String("auction_id", auction.ID.String()),
				zap.Error(err),
			)
		}
		auction.SellerActionRequired = requiresSellerQuote

		s.log.Info("Auction entered waiting_settlement state",
			zap.String("auction_id", auction.ID.String()),
			zap.String("winner_id", auction.WinnerID().String()),
			zap.Int64("winning_bid", *auction.WinningBid()),
			zap.Bool("seller_action_required", auction.SellerActionRequired),
		)
	} else {
		// No winner - transition to ended
		if err := auction.End(); err != nil {
			return err
		}
		s.log.Info("Auction ended without winner",
			zap.String("auction_id", auction.ID.String()),
		)
	}

	// Persist auction
	if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
		return err
	}

	// Emit outbox event for auction status change. The audience is resolved in
	// the same transaction so every losing bidder and the seller receives the
	// canonical invalidation without a second dispatcher-side query.
	audience, audienceErr := s.bidRepo.ListDistinctBidderIDs(ctx, tx, auction.ID)
	if audienceErr != nil {
		return fmt.Errorf("failed to resolve auction end audience: %w", audienceErr)
	}
	eventType := "auction.ended"
	if auction.Status == entity.StatusWaitingSettlement {
		eventType = "auction.waiting_settlement"
	}
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(eventType, auction.ID, buildAuctionEndPayload(auction, audience))); err != nil {
		return fmt.Errorf("failed to insert outbox event: %w", err)
	}

	return nil
}

// GetAuction retrieves an auction without locking.
func (s *AuctionService) GetAuction(
	ctx context.Context,
	tx db.Tx,
	auctionID uuid.UUID,
) (*entity.Auction, error) {
	return s.auctionRepo.GetByID(ctx, tx, auctionID)
}

// PublicOriginLine returns the buyer-facing origin summary ("City, Province")
// for an auction detail read. The rule itself lives once in
// commerceshared.PublicSellerOrigin (account primary address,
// city+province only) so the auction and for_sale surfaces cannot drift.
func (s *AuctionService) PublicOriginLine(
	ctx context.Context,
	tx db.Tx,
	auction *entity.Auction,
) string {
	if auction == nil {
		return ""
	}
	return commerceshared.PublicSellerOrigin(ctx, tx, s.addressRepo, auction.Product)
}

// PublicMapLocation returns the map location the seller EXPLICITLY chose to
// share for an auction detail read, or nil. Same rule as the public profile.
func (s *AuctionService) PublicMapLocation(
	ctx context.Context,
	tx db.Tx,
	auction *entity.Auction,
) *addressEntity.PublicMapLocation {
	if auction == nil {
		return nil
	}
	return commerceshared.PublicSellerMapLocation(ctx, tx, s.addressRepo, auction.Product)
}

// ListBids retrieves bids for an auction.
func (s *AuctionService) ListBids(
	ctx context.Context,
	tx db.Tx,
	auctionID uuid.UUID,
	limit int,
) ([]*entity.AuctionBid, error) {
	return s.bidRepo.ListByAuction(ctx, tx, auctionID, limit)
}

// CountBids returns the true total number of bids for an auction — the
// canonical public "bid count" (independent of any listing page limit).
func (s *AuctionService) CountBids(ctx context.Context, tx db.Tx, auctionID uuid.UUID) (int, error) {
	return s.bidRepo.CountByAuction(ctx, tx, auctionID)
}

// CountBidsBatch returns bid counts for many auctions in one query (list
// surfaces must not issue N+1 counts).
func (s *AuctionService) CountBidsBatch(ctx context.Context, tx db.Tx, auctionIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	return s.bidRepo.CountByAuctions(ctx, tx, auctionIDs)
}

// ViewerRank returns the viewer's 1-based rank among distinct bidders on an
// auction (best bid descending). Nil when the viewer has no bid. This is a
// thin delegation to the canonical bid repository — the SINGLE rank authority.
func (s *AuctionService) ViewerRank(ctx context.Context, tx db.Tx, auctionID, viewerID uuid.UUID) (*int, error) {
	return s.bidRepo.GetViewerRank(ctx, tx, auctionID, viewerID)
}

// ListAuctionsFilter holds filter criteria for listing auctions.
type ListAuctionsFilter struct {
	Status   *entity.Status // Filter by status (optional)
	SellerID *uuid.UUID     // Filter by seller ID (optional)
	Cursor   *time.Time     // Cursor for pagination (created_at based)
	Limit    int            // Max results (default 20, max 50)

	// OwnerInventory marks a seller reading their OWN list with no explicit
	// status: every status is returned, including waiting_settlement, ended,
	// cancelled and lapsed. Set only by the handler when seller_id == viewer.
	// It never widens public browse — that keeps the public discovery default.
	OwnerInventory bool
}

// ListAuctionsResult holds the result of ListAuctions with pagination metadata.
type ListAuctionsResult struct {
	Auctions   []*entity.Auction
	NextCursor *string // RFC3339 timestamp of last item's created_at
	HasMore    bool    // True if there are more results
}

// ListAuctions retrieves auctions with filtering and cursor-based pagination.
// This is a read-only query - no business logic, no locks.
func (s *AuctionService) ListAuctions(
	ctx context.Context,
	tx db.Tx,
	filter ListAuctionsFilter,
) (ListAuctionsResult, error) {
	// Map filter to repository filter
	repoFilter := auctionRepo.AuctionFilter{
		Status:         filter.Status,
		SellerID:       filter.SellerID,
		Cursor:         filter.Cursor,
		Limit:          filter.Limit,
		OwnerInventory: filter.OwnerInventory,
	}

	// Fetch from repository (with limit+1 to detect has_more)
	auctions, err := s.auctionRepo.List(ctx, tx, repoFilter)
	if err != nil {
		return ListAuctionsResult{}, err
	}

	// Determine if there are more results
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}

	hasMore := len(auctions) > limit
	if hasMore {
		// Remove the extra item used only for has_more detection
		auctions = auctions[:limit]
	}

	// Generate next cursor from last item
	var nextCursor *string
	if len(auctions) > 0 {
		lastCreatedAt := auctions[len(auctions)-1].CreatedAt
		cursorStr := lastCreatedAt.Format(time.RFC3339Nano)
		nextCursor = &cursorStr
	}

	return ListAuctionsResult{
		Auctions:   auctions,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// ActivateScheduledAuctionInput contains parameters for activating a scheduled auction.
type ActivateScheduledAuctionInput struct {
	AuctionID uuid.UUID
}

// ActivateScheduledAuction transitions a scheduled auction to active state.
//
// ELIGIBILITY ENFORCEMENT:
//   - Re-verifies the seller's commerce restriction at activation time. A
//     restricted seller's auction is LAPSED (never live, relistable through the
//     normal relist flow once the restriction ends).
//   - Re-verifies seller subscription at activation time. If the subscription
//     expired, the auction is LAPSED instead of activated.
//   - If the seller is eligible, proceeds with activation.
//
// This enforces the business rule: "Auction yang baru SCHEDULED saat seller
// expire: tidak boleh masuk live"
//
// LOCK DISCIPLINE:
// - Lock Auction (FOR UPDATE)
// - Verify seller still has market authority
// - Activate or cancel based on authority
// - Emit outbox event
func (s *AuctionService) ActivateScheduledAuction(
	ctx context.Context,
	tx db.Tx,
	input ActivateScheduledAuctionInput,
) error {
	// Lock auction
	auction, err := s.auctionRepo.GetForUpdate(ctx, tx, input.AuctionID)
	if err != nil {
		return err
	}

	// Double-check status is still scheduled (idempotent)
	if auction.Status != entity.StatusScheduled {
		return nil // Already processed
	}

	// REVALIDATION (F22D-003): phase-1 discovery used DB NOW() but the
	// authoritative eligibility must be proven after the row is locked.
	// If a concurrent UpdateScheduled moved start_at into the future after
	// phase-1, the auction is no longer eligible and must NOT be activated.
	if time.Now().Before(auction.StartAt) {
		s.log.Info("Auction start_at in future, skipping stale activation",
			zap.String("auction_id", auction.ID.String()),
			zap.Time("start_at", auction.StartAt),
		)
		return nil
	}

	// COMMERCE RESTRICTION: An actively restricted seller must not go live.
	// This is a terminal business outcome for the activation attempt, not a
	// transient failure: returning the sentinel would leave the auction
	// `scheduled` with start_at in the past, so the worker would re-select and
	// re-log the same denial on every poll.
	//
	// Owner decision: LAPSE, not cancel — the seller took no action, the
	// restriction is temporary, and the auction never went live. It becomes
	// relistable through the normal relist flow (which re-runs the same
	// restriction gate) after the restriction ends.
	if err := s.requireSellerNotRestricted(ctx, tx, auction.SellerID); err != nil {
		if !errors.Is(err, auth.ErrCommerceRestricted) {
			return err
		}

		s.log.Info("Seller commerce restricted, lapsing scheduled auction",
			zap.String("auction_id", auction.ID.String()),
			zap.String("seller_id", auction.SellerID.String()),
		)

		if err := auction.Lapse(); err != nil {
			return err
		}

		if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
			return err
		}

		return nil
	}

	// MARKET AUTHORITY CHECK: Re-verify seller has active subscription.
	// REQUIRED-1: evaluated with the caller's tx so check and activation run
	// in the same transaction and session. A stale pool read must never lapse
	// a renewed seller, nor activate an expired one.
	// This prevents scheduled auctions from going live if seller expired
	hasCapability, err := s.roleChecker.HasActiveSellerCapabilityTx(ctx, tx, auction.SellerID)
	if err != nil {
		return fmt.Errorf("failed to verify market authority: %w", err)
	}

	if !hasCapability {
		// Seller market authority expired before activation. Owner decision
		// (Oct 2026): LAPSE, not cancel — the seller took no action. The
		// auction never went live; it is hidden from viewer surfaces and
		// relistable after renewal. Deliberately emits no outbox event: the
		// seller already receives the global seller.subscription.expired
		// notification, and this outcome is not an auction.cancelled.
		s.log.Info("Seller market authority lapsed, holding scheduled auction",
			zap.String("auction_id", auction.ID.String()),
			zap.String("seller_id", auction.SellerID.String()),
		)

		if err := auction.Lapse(); err != nil {
			return err
		}

		if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
			return err
		}

		return nil
	}

	// SHIPPING COVERAGE REVALIDATION (F22D-002 / F2.2F - fail-closed):
	// Scheduling requires at least one active coverage. Seller may deactivate
	// or delete coverages / unlink options after scheduling but before start_at.
	// Revalidate against authoritative current state after row lock; if no longer
	// shippable, keep scheduled and allow future retry when seller restores coverage.
	// Uses canonical ensureShippingCoverage (at least one option has is_available=true).
	// Fail-closed: required shipping dependencies must be present; missing repo is a
	// system error, not a silent skip.
	if s.productShippingRepo == nil || s.shippingCoverageRepo == nil {
		return fmt.Errorf("auction shipping validation requires productShippingRepo and shippingCoverageRepo")
	}
	if err := s.ensureShippingCoverage(ctx, tx, auction.ProductID); err != nil {
		if errors.Is(err, shippingApp.ErrShippingNotConfigured) {
			s.log.Info("Auction shipping coverage not available, skipping activation",
				zap.String("auction_id", auction.ID.String()),
				zap.String("product_id", auction.ProductID.String()),
				zap.Error(err),
			)
			return nil
		}
		return fmt.Errorf("failed to validate shipping coverage: %w", err)
	}

	// Seller has active subscription - proceed with activation
	if err := auction.Activate(); err != nil {
		return err
	}

	// Persist activation
	if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
		return err
	}

	// Emit outbox event for activation
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("auction.activated", auction.ID, buildAuctionPayload(auction))); err != nil {
		return fmt.Errorf("failed to insert outbox event: %w", err)
	}

	s.log.Info("Auction activated",
		zap.String("auction_id", auction.ID.String()),
		zap.String("seller_id", auction.SellerID.String()),
	)

	return nil
}

// LapseScheduledAuctionsForSellerTx is the Commerce/Auction application
// authority for the seller-subscription lapse outcome: every still-scheduled
// auction of the seller transitions scheduled → lapsed through the entity
// state machine. Running auctions and For Sale surfaces are deliberately not
// touched. Idempotent because only `scheduled` rows are selected/locked.
//
// No outbox event is emitted: this is not a seller/admin cancellation and the
// seller already receives the canonical seller.subscription.expired
// notification. Workers must call this method instead of writing auctions.
func (s *AuctionService) LapseScheduledAuctionsForSellerTx(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
) (int64, error) {
	if sellerID == uuid.Nil {
		return 0, nil
	}
	auctions, err := s.auctionRepo.ListScheduledBySellerForUpdate(ctx, tx, sellerID)
	if err != nil {
		return 0, err
	}
	var lapsed int64
	for _, auction := range auctions {
		if err := auction.Lapse(); err != nil {
			return 0, fmt.Errorf("lapse scheduled auction %s: %w", auction.ID, err)
		}
		if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
			return 0, err
		}
		lapsed++
	}
	return lapsed, nil
}

// CancelForModeration cancels an auction under governance enforcement authority.
//
// GOVERNANCE BYPASS: Skips IsSeller ownership check and CanCancel bid check.
// This method is only callable from moderation/governance workers — never from
// seller-facing API handlers.
//
// Handles all non-cancellable states: scheduled, active, waiting_settlement.
// Non-cancellable states (ended, cancelled) return InvalidTransitionError;
// callers must treat that as idempotent success.
//
//	// Emits auction.cancelled outbox event for downstream audit trail.
//
// Reason: governance enforcement (outcome also travels the canonical
// moderation channel).
func (s *AuctionService) CancelForModeration(
	ctx context.Context,
	tx db.Tx,
	auctionID uuid.UUID,
) error {
	auction, err := s.auctionRepo.GetForUpdate(ctx, tx, auctionID)
	if err != nil {
		return err
	}

	if err := auction.Cancel(); err != nil {
		// InvalidTransitionError for terminal states — caller handles idempotency
		return err
	}

	if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
		return fmt.Errorf("update auction failed: %w", err)
	}

	if s.outboxRepo != nil {
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("auction.cancelled", auction.ID, buildAuctionPayload(auction, entity.CancelReasonModeration))); err != nil {
			return fmt.Errorf("insert outbox event failed: %w", err)
		}
	}

	return nil
}

// AdminCancelInput contains parameters for an admin emergency auction cancellation.
type AdminCancelInput struct {
	AuctionID uuid.UUID
	Reason    string
}

// ErrAuctionCancelReasonRequired is returned when an admin cancel request has
// no (or only whitespace) reason. Admin cancel must always be attributable.
var ErrAuctionCancelReasonRequired = fmt.Errorf("reason is required for admin auction cancellation")

// ErrAuctionCancelConflict is returned when an admin cancel is attempted on
// an auction whose current state cannot be safely cancelled without a money,
// order, or a terminal state. The caller
// must be told to use the canonical order/refund path instead.
type ErrAuctionCancelConflict struct {
	AuctionID     uuid.UUID
	CurrentStatus entity.Status
	Reason        string
}

func (e *ErrAuctionCancelConflict) Error() string {
	return fmt.Sprintf("auction %s cannot be admin-cancelled from status %s: %s", e.AuctionID, e.CurrentStatus, e.Reason)
}

// applyAdminCancel is the pure, in-memory decision-and-mutation core of
// AdminCancel, extracted so the safe/conflict state contract is unit
// testable without a repository or transaction. It mutates auction in
// place (via entity.Cancel()) on success and returns an error otherwise.
//
// See AdminCancel's doc comment for the full safe/conflict state contract.
func applyAdminCancel(auction *entity.Auction) error {
	// Defense-in-depth: an order already exists for this auction — money/
	// order problems must go through the canonical order/resolution/refund path;
	// path, not this endpoint. In practice unreachable because OrderID is
	// only ever set in the same transaction that transitions status to the
	// settlement state in the POST /orders transaction (bid-win keeps waiting_settlement; buy-now ends), but this
	// guard is cheap insurance against that invariant ever drifting.
	if auction.OrderID != nil {
		return &ErrAuctionCancelConflict{
			AuctionID:     auction.ID,
			CurrentStatus: auction.Status,
			Reason:        "auction already has an order; use the order/resolution path",
		}
	}

	if err := auction.Cancel(); err != nil {
		var ite *entity.InvalidTransitionError
		if errors.As(err, &ite) {
			return &ErrAuctionCancelConflict{
				AuctionID:     auction.ID,
				CurrentStatus: auction.Status,
				Reason:        "auction is already in a terminal state",
			}
		}
		return err
	}

	return nil
}

// AdminCancel cancels an auction under admin governance authority.
//
// GOVERNANCE AUTHORITY, NOT SELLER AUTHORITY: unlike Cancel (seller-facing),
// this does not check auction ownership — any caller holding the
// governance.auction.cancel capability (enforced at the HTTP layer) may
// cancel any seller's auction. This is the emergency-intervention path for
// an unreachable/abusive seller or a trust-and-safety stop, not a
// replacement for the seller's own Cancel.
//
// Unlike CancelForModeration (automated moderation-worker enforcement,
// which treats a terminal-state InvalidTransitionError as idempotent
// success because retries are safe there), this is a human-triggered action
// that must surface a clear, stable conflict instead of silently
// succeeding — an admin clicking "cancel" needs to know whether it worked.
//
// SAFE STATES (bypasses the bid-count restriction in CanCancel(), matching
// CancelForModeration's precedent — cancelling never mutates money, escrow,
// or order state at this stage: PlaceBid only ever writes bid rows and
// auction.current_bid; no ledger/order side effect exists until an order is
// actually created via bid-win checkout / buy-now):
//   - scheduled, active (with or without bids), waiting_settlement
//     (winner determined; safe only while no order is bound — the non-nil
//     OrderID conflict guard below covers the bound-but-unpaid case).
//
// CONFLICT STATES (fail closed, return ErrAuctionCancelConflict):
//   - ended, cancelled (already terminal)
//   - any auction with a non-nil OrderID (defense-in-depth: an order
//     already exists — go through the order/resolution domain instead;
//     in practice this is unreachable because a bid-win auction keeps its
//     OrderID bound in waiting_settlement until payment, but this guard is
//     cheap insurance against that invariant ever drifting).
//
// Does NOT delete bids, does NOT delete the auction/product, does NOT touch
// the ledger, does NOT create or cancel an order, does NOT issue a refund.
// Bid history and audit traceability are fully preserved — only the
// auction's own status column changes.
func (s *AuctionService) AdminCancel(
	ctx context.Context,
	tx db.Tx,
	input AdminCancelInput,
) (*entity.Auction, entity.Status, error) {
	if strings.TrimSpace(input.Reason) == "" {
		return nil, "", ErrAuctionCancelReasonRequired
	}

	auction, err := s.auctionRepo.GetForUpdate(ctx, tx, input.AuctionID)
	if err != nil {
		return nil, "", err
	}

	previousStatus := auction.Status

	if err := applyAdminCancel(auction); err != nil {
		return nil, previousStatus, err
	}

	if err := s.auctionRepo.UpdateTx(ctx, tx, auction); err != nil {
		return nil, previousStatus, fmt.Errorf("update auction failed: %w", err)
	}

	if s.outboxRepo != nil {
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("auction.cancelled", auction.ID, buildAuctionPayload(auction, entity.CancelReasonAdmin))); err != nil {
			return nil, previousStatus, fmt.Errorf("insert outbox event failed: %w", err)
		}
	}

	return auction, previousStatus, nil
}

// isUniqueViolationError checks if the error is a PostgreSQL UNIQUE constraint violation.
func isUniqueViolationError(err error) bool {
	if err == nil {
		return false
	}
	pgErr, ok := err.(*pgconn.PgError)
	return ok && pgErr.Code == "23505" // UNIQUE_VIOLATION
}
