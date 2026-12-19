package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	for_saleRepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	productRepo "github.com/hishumi/backend/internal/commerce/product/repository"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	shippingRepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	shippingquoteRepo "github.com/hishumi/backend/internal/commerce/shipping/quote/repository"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepoInterface "github.com/hishumi/backend/internal/identity/address/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	"github.com/hishumi/backend/internal/platform/events"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/jackc/pgx/v5"
)

// ErrSellerOriginNotConfigured is returned when a seller publishes without a
// primary address. Every product's origin is the account's primary address, so
// a seller with no address yet cannot publish.
var ErrSellerOriginNotConfigured = errors.New("SELLER_ORIGIN_NOT_CONFIGURED: seller requires a primary address before publishing")

// ErrForSalePublishForbidden is the canonical rejection for a publish attempt
// by a user who does not own the listing. It maps to HTTP 403.
var ErrForSalePublishForbidden = errors.New("forbidden: only the listing owner can publish this for_sale")

// ForSaleService handles for_sale business operations.
//
// STOCK RESTORATION POLICY:
// RestoreStock is intentionally NOT exposed here.
// Stock restoration is ONLY allowed through:
// - OrderService.Cancel() - when order is cancelled
// - OrderService.Expire() - when payment expires
//
// This ensures stock restoration is always paired with order lifecycle events.
//
// MARKET AUTHORITY ENFORCEMENT:
// Create and the private → public Publish transition require an active seller
// subscription (checked inside the same transaction as the mutation).
// Private creation itself remains available for workspace safety.
//
// PRODUCT AUTHORITY (FASE 2.1): Product is the sole persistence authority for
// title/description/media/koi/farm/preparation. ForSale never stores a copy.
// Unified PUT /for-sale edits Product content via ProductRepository and
// ForSale surface via ForSaleRepository in the same transaction — no bridge.
// CreateForSaleFailureInjector is a test seam for proving rollback after
// specific transactional mutations. It is nil in production wiring.
type CreateForSaleFailureInjector func(stage string) error

// marketAuthorityTxChecker is the in-transaction market-authority surface.
// Implemented by *auth.RoleCheckerDB. Defined at the consumer boundary so the
// service depends on a narrow contract: the verdict must be evaluated inside
// the mutation transaction, never on a separate connection.
type marketAuthorityTxChecker interface {
	HasActiveSellerCapabilityTx(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (bool, error)
}

type ForSaleService struct {
	repo                  for_saleRepo.ForSaleRepository
	productRepo           productRepo.ProductRepository
	outboxRepo            *outboxRepo.OutboxRepository
	roleChecker           marketAuthorityTxChecker
	shippingSetupRepo     shippingRepo.ShippingSetupRepository
	productShippingRepo   shippingRepo.ProductShippingSetupRepository
	coverageRepo          shippingRepo.ShippingCoverageRepository
	shippingQuoteRepo     shippingquoteRepo.ShippingQuoteRepository
	addressRepo           addressRepoInterface.AddressRepository
	commerceGovRepo       commercegov.Repository // COMMERCE RESTRICTION: canonical restriction checker
	creationResolver      CreationContextResolver
	createFailureInjector CreateForSaleFailureInjector
}

// ForSaleServiceDependencies declares every repository and authority used by
// ForSaleService. Construction is explicit: missing wiring fails at compile time
// instead of silently producing a partially configured service.
type ForSaleServiceDependencies struct {
	ForSaleRepo         for_saleRepo.ForSaleRepository
	ProductRepo         productRepo.ProductRepository
	OutboxRepo          *outboxRepo.OutboxRepository
	RoleChecker         marketAuthorityTxChecker
	ShippingSetupRepo   shippingRepo.ShippingSetupRepository
	ProductShippingRepo shippingRepo.ProductShippingSetupRepository
	CoverageRepo        shippingRepo.ShippingCoverageRepository
	ShippingQuoteRepo   shippingquoteRepo.ShippingQuoteRepository
	AddressRepo         addressRepoInterface.AddressRepository
	CommerceGovRepo     commercegov.Repository
	ChatRepo            chatRepo.Repository
}

// NewForSaleService creates a new ForSaleService from explicit dependencies.
// Core repositories are required by every service instance; optional collaborators
// are required only by the mutation paths that use them.
func NewForSaleService(deps ForSaleServiceDependencies) *ForSaleService {
	if deps.ForSaleRepo == nil || deps.ProductRepo == nil || deps.ChatRepo == nil {
		panic("ForSaleService requires ForSaleRepo, ProductRepo, and ChatRepo")
	}
	return &ForSaleService{
		repo:                deps.ForSaleRepo,
		productRepo:         deps.ProductRepo,
		outboxRepo:          deps.OutboxRepo,
		roleChecker:         deps.RoleChecker,
		shippingSetupRepo:   deps.ShippingSetupRepo,
		productShippingRepo: deps.ProductShippingRepo,
		coverageRepo:        deps.CoverageRepo,
		shippingQuoteRepo:   deps.ShippingQuoteRepo,
		addressRepo:         deps.AddressRepo,
		commerceGovRepo:     deps.CommerceGovRepo,
		creationResolver:    NewCreationContextResolver(deps.ChatRepo),
	}
}

// SetCommerceGovRepository wires the canonical commerce restriction repository
// into the for-sale service so seller restrictions are enforced at the create/
// publish mutation boundaries (TOCTOU prevention).
func (s *ForSaleService) SetCommerceGovRepository(repo commercegov.Repository) {
	s.commerceGovRepo = repo
}

// SetCreateFailureInjector configures a test-only failure seam. Production
// callers leave it nil; business behavior is unchanged.
func (s *ForSaleService) SetCreateFailureInjector(injector CreateForSaleFailureInjector) {
	s.createFailureInjector = injector
}

func (s *ForSaleService) injectCreateFailure(stage string) error {
	if s.createFailureInjector == nil {
		return nil
	}
	return s.createFailureInjector(stage)
}

// requireSellerNotRestricted checks whether the given seller has an active
// commerce restriction. Must be called inside the same transaction as the
// commerce mutation. Returns auth.ErrCommerceRestricted when restricted.
// Fail-closed: an unwired restriction authority denies access.
func (s *ForSaleService) requireSellerNotRestricted(ctx context.Context, tx db.Tx, sellerID uuid.UUID) error {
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

// ensureWorkspaceAuthorityTx enforces workspace authority for create:
// active account (not suspended/banned/removed) + verified email + seller profile exists.
// Uses tx for TOCTOU safety; does NOT require active subscription (that is the
// market-authority gate, checked separately inside the same transaction).
func (s *ForSaleService) ensureWorkspaceAuthorityTx(ctx context.Context, tx db.Tx, sellerID uuid.UUID) error {
	if sellerID == uuid.Nil {
		return auth.ErrInvalidCaller
	}
	var accountStatus string
	var deletedAt *time.Time
	var emailVerifiedAt *time.Time
	err := tx.QueryRow(ctx, `SELECT account_status, deleted_at, email_verified_at FROM users WHERE id = $1`, sellerID).Scan(&accountStatus, &deletedAt, &emailVerifiedAt)
	if err != nil {
		return fmt.Errorf("failed to verify account: %w", err)
	}
	if deletedAt != nil {
		return auth.ErrAccountRemoved
	}
	switch accountStatus {
	case "active":
	default:
		if accountStatus == "suspended" {
			return auth.ErrAccountSuspended
		}
		if accountStatus == "banned" {
			return auth.ErrAccountBanned
		}
		return auth.ErrAccountInactive
	}
	if emailVerifiedAt == nil {
		return auth.ErrSellerNotReady
	}
	var hasProfile bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM seller_profiles WHERE user_id = $1)`, sellerID).Scan(&hasProfile)
	if err != nil {
		return fmt.Errorf("failed to check seller profile: %w", err)
	}
	if !hasProfile {
		return auth.ErrSellerNotReady
	}
	return nil
}

// buildForSaleEventPayload creates a JSON payload for For Sale events.
// Product is the sole authority for title/variety — read from for_sale.Product.
func buildForSaleEventPayload(for_sale *entity.ForSale) []byte {
	type payload struct {
		ForSaleID    string `json:"for_sale_id"`
		SellerID     string `json:"seller_id"`
		Status       string `json:"status,omitempty"`
		LifecycleSeq int64  `json:"lifecycle_seq,omitempty"`
		Title        string `json:"title,omitempty"`
		Variety      string `json:"variety,omitempty"`
		Price        int64  `json:"price,omitempty"`
	}
	title, variety := "", ""
	if for_sale.Product != nil {
		title = for_sale.Product.Title
		variety = for_sale.Product.VarietyDisplay()
	}
	p := payload{
		ForSaleID:    for_sale.ID.String(),
		SellerID:     for_sale.SellerID.String(),
		Status:       string(for_sale.Status),
		LifecycleSeq: for_sale.LifecycleSequence,
		Title:        title,
		Variety:      variety,
		Price:        for_sale.PricePerUnit.Int64(),
	}
	b, _ := json.Marshal(p)
	return b
}

// CreateForSaleCommand contains authenticated and client creation intent.
type CreateForSaleCommand struct {
	SellerID uuid.UUID
	// ProductID (optional) — Product identity reuse. When set, the new
	// For Sale attaches to this existing Product instead of minting
	// a new one. The Product must exist and belong to the seller. When nil,
	// a Product is minted inline (legacy per-attempt behavior).
	ProductID          *uuid.UUID
	Title              string
	Description        string
	Media              []productEntity.ProductMedia
	VarietyID          *string // master UUID (wire form; XOR with VarietyCustom)
	VarietyCustom      *string // custom name (wire form; XOR with VarietyID)
	SizeCM             *int
	AgeMonths          *int
	Gender             *string
	Breeder            *string
	Bloodline          *string
	Certificates       []string
	PricePerUnit       money.Money
	InventoryModel     entity.InventoryModel
	QuantityAvailable  int
	NegotiationEnabled bool
	// Shipping selection (OWNER CANONICAL: optional — empty publishes anyway;
	// delivery is covered via a manual shipping quote. A non-empty selection
	// is validated for ownership + active coverage, then linked to the
	// product inside the same transaction.)
	ShippingSetupIDs []uuid.UUID
	// Shipping readiness
	PreparationTime entity.PreparationTime
	// Creation context. Empty room means outside Chat. Nil requested visibility
	// preserves omitted versus explicit public/private intent.
	ChatRoomID          *uuid.UUID
	RequestedVisibility *entity.ForSaleVisibility
}

// Create persists a new for_sale from the explicit creation context.
// Ordinary creation is public + active; a chat-targeted creation may resolve
// to private + recipient. Visibility is an independent dimension and there is
// no draft stage to edit into either way.
//
// AUTHORITY MODEL (OWNER CANONICAL):
//   - MARKET AUTHORITY: HasActiveSellerCapability (active + not deleted +
//     profile + active subscription interval) is REQUIRED at create. An
//     expired seller cannot create at all.
//   - SHIPPING: optional. A non-empty selection is validated for ownership +
//     active coverage and linked to the product in the same transaction. An
//     empty selection is accepted; delivery is covered via a manual
//     shipping quote. The seller's primary address must still be valid.
func (s *ForSaleService) Create(
	ctx context.Context,
	tx db.Tx,
	input CreateForSaleCommand,
) (*entity.ForSale, error) {
	resolved, err := s.creationResolver.Resolve(ctx, tx, input.SellerID, input.ChatRoomID, input.RequestedVisibility)
	if err != nil {
		return nil, err
	}
	visibility := resolved.Visibility
	recipient := resolved.RecipientBuyerID

	// WORKSPACE AUTHORITY: verified email + active account + seller profile.
	// Transactional checks via tx (TOCTOU-safe) – not via stale Actor projection.
	if err := s.ensureWorkspaceAuthorityTx(ctx, tx, input.SellerID); err != nil {
		return nil, err
	}

	// COMMERCE RESTRICTION: Reject restricted seller at creation boundary.
	// Checked inside the same transaction as the for_sale mutation (TOCTOU prevention).
	if err := s.requireSellerNotRestricted(ctx, tx, input.SellerID); err != nil {
		return nil, err
	}

	// MARKET AUTHORITY CHECK: canonical create requires market eligibility.
	// Evaluated inside the same transaction as the mutation (TOCTOU-safe):
	// expired sellers are rejected up-front — they cannot create at all.
	if err := s.CheckMarketAuthorityForForSaleTx(ctx, tx, input.SellerID); err != nil {
		return nil, err
	}

	// GEO INITIALIZATION (GEO-1): stamp the denormalized search location
	// from the seller's canonical primary address onto the new row, inside
	// the same transaction as the INSERT. ResolveListingOriginForWrite locks
	// the seller's address book first (the same lock address-book mutations
	// take), so the read-then-insert cannot race a concurrent primary
	// switch; a primary change committed right after this transaction is
	// picked up by the addresses trigger. Failure preserves the existing
	// SELLER_ORIGIN_NOT_CONFIGURED contract.
	provinceID, cityID, err := commerceshared.ResolveListingOriginForWrite(ctx, tx, s.addressRepo, input.SellerID)
	if err != nil {
		if errors.Is(err, commerceshared.ErrListingOriginNotConfigured) {
			return nil, fmt.Errorf("seller has no valid primary address: %w", ErrSellerOriginNotConfigured)
		}
		return nil, err
	}

	// SHIPPING SELECTION: optional. An empty selection publishes anyway
	// (delivery covered via manual shipping quote). A non-empty selection is
	// validated for ownership + active coverage per option.
	validatedShippingIDs, err := shippingApp.ValidateSellableShippingSelection(
		ctx, tx, s.shippingSetupRepo, s.coverageRepo,
		input.SellerID, input.ShippingSetupIDs,
	)
	if err != nil {
		return nil, err
	}

	// Create ForSale surface entity — surface-only, no hidden Product creation.
	// Product content is handled explicitly below via ProductRepository.
	for_sale, err := entity.NewForSaleSurface(
		input.SellerID,
		input.PricePerUnit,
		input.InventoryModel,
		input.QuantityAvailable,
		input.NegotiationEnabled,
	)
	if err != nil {
		return nil, fmt.Errorf("create for_sale entity failed: %w", err)
	}
	for_sale.ProvinceID = &provinceID
	for_sale.CityID = &cityID

	for_sale.Visibility = visibility
	for_sale.RecipientBuyerID = recipient
	if err := for_sale.Visibility.ValidateRecipient(for_sale.RecipientBuyerID); err != nil {
		return nil, err
	}

	// Product handling — Product is the sole persistence authority for content.
	// Explicit split: mint a new Product or reuse an existing one, then attach ForSale.
	mediaURLs := input.Media
	if mediaURLs == nil {
		mediaURLs = []productEntity.ProductMedia{}
	}
	certificates := input.Certificates
	if certificates == nil {
		certificates = []string{}
	}
	if input.ProductID != nil {
		// Reuse path: attach to existing Product
		product, err := s.productRepo.GetByID(ctx, tx, *input.ProductID)
		if err != nil {
			return nil, fmt.Errorf("reuse product failed: %w", err)
		}
		if product.SellerID != input.SellerID {
			return nil, fmt.Errorf("cannot attach for_sale to product owned by another seller")
		}
		if err := s.productRepo.ClaimSellingSurface(ctx, tx, product.ID, productEntity.SellingSurfaceForSale); err != nil {
			return nil, fmt.Errorf("cannot attach for_sale to product: %w", err)
		}
		for_sale.ProductID = product.ID
		for_sale.Product = product
	} else {
		// Mint path: create Product inline with content fields.
		// Variety source is explicit (variety_id XOR variety_custom); master
		// existence is verified here. Display name is derived at read time.
		varietyID, varietyCustom, err := productEntity.ParseVarietySource(input.VarietyID, input.VarietyCustom)
		if err != nil {
			return nil, fmt.Errorf("invalid variety source: %w", err)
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
			MediaURLs:          mediaURLs,
			VarietyID:          varietyID,
			VarietyCustom:      varietyCustom,
			VarietyDisplayName: varietyDisplay,
			SizeCm:             input.SizeCM,
			AgeMonths:          input.AgeMonths,
			Gender:             input.Gender,
			Breeder:            input.Breeder,
			Bloodline:          input.Bloodline,
			Certificates:       certificates,
			PreparationTime:    string(input.PreparationTime),
			SellingSurface:     productEntity.SellingSurfaceForSale,
		}
		if err := s.productRepo.Create(ctx, tx, product); err != nil {
			return nil, fmt.Errorf("create product failed: %w", err)
		}
		for_sale.ProductID = product.ID
		for_sale.Product = product
	}
	if err := s.injectCreateFailure("after_product"); err != nil {
		return nil, err
	}

	// Persist the for_sale surface (product already persisted)
	if err := s.repo.Create(ctx, tx, for_sale); err != nil {
		return nil, fmt.Errorf("persist for_sale failed: %w", err)
	}
	if err := s.injectCreateFailure("after_for_sale"); err != nil {
		return nil, err
	}

	// Persist the validated shipping selection through the ONE product-level
	// writer. Empty clears (optional shipping); the product is new/reused, so
	// this is deterministic and cannot append a second set.
	if err := shippingApp.ReplaceSellableShippingSelection(ctx, tx, s.productShippingRepo, for_sale.ProductID, validatedShippingIDs); err != nil {
		return nil, fmt.Errorf("persist shipping options failed: %w", err)
	}

	// CREATE BOUNDARY: the seller origin was already resolved and locked above
	// (GEO-1) before the persist, under the same SELLER_ORIGIN_NOT_CONFIGURED
	// contract. Shipping coverage is intentionally NOT a gate here: an empty
	// shipping selection is accepted (quote covers delivery).

	// Emit for_sale.created event
	if s.outboxRepo != nil {
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(events.EventForSaleCreated, for_sale.ID, buildForSaleEventPayload(for_sale))); err != nil {
			return nil, fmt.Errorf("failed to insert for_sale.created event: %w", err)
		}
	}
	if err := s.injectCreateFailure("after_outbox"); err != nil {
		return nil, err
	}

	return for_sale, nil
}

// GetByID retrieves a for_sale by ID (read-only).
func (s *ForSaleService) GetByID(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
) (*entity.ForSale, error) {
	return s.repo.GetByID(ctx, tx, id)
}

// CheckMarketAuthorityForForSaleTx checks if the seller has authority to hold a
// market-visible for_sale. Used at the create and publish boundaries.
//
// The verdict MUST be evaluated inside the same transaction as the mutation:
// the authority state is only meaningful at mutation time. A pool-based
// evaluation on a separate connection admits a TOCTOU window between the
// check and the write.
//
// Returns nil if seller has authority, ErrMarketAuthorityRequired otherwise.
func (s *ForSaleService) CheckMarketAuthorityForForSaleTx(ctx context.Context, tx db.Tx, sellerID uuid.UUID) error {
	hasCapability, err := s.roleChecker.HasActiveSellerCapabilityTx(ctx, tx, sellerID)
	if err != nil {
		return fmt.Errorf("failed to verify market authority: %w", err)
	}
	if !hasCapability {
		return auth.ErrMarketAuthorityRequired
	}
	return nil
}

// GetForUpdate retrieves a for_sale with FOR UPDATE lock.
// This must be used within a transaction for stock mutations.
func (s *ForSaleService) GetForUpdate(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
) (*entity.ForSale, error) {
	return s.repo.GetForUpdate(ctx, tx, id)
}

// PublishForSaleInput is the canonical private → public publish intent.
// SellerID is the authenticated caller identity, never a client-supplied field.
type PublishForSaleInput struct {
	ForSaleID uuid.UUID
	SellerID  uuid.UUID
}

// Publish is the ONE canonical application path for Private → Public.
//
// Flow (all inside the caller's transaction):
//  1. GetForUpdate — row lock serializes concurrent publish/lifecycle writes;
//  2. ownership — only the listing's seller may publish;
//  3. visibility conflict — only a private listing is publishable;
//  4. lifecycle gate — only an ACTIVE listing may enter the market (deferred,
//     sold, withdrawn are rejected as conflicts; GEO-2.2A);
//  5. commerce restriction — the canonical seller restriction gate;
//  6. market authority — an active seller subscription is required;
//  7. entity.Publish() — private → public, recipient cleared;
//  8. repo.Publish() — conditional UPDATE (visibility='private' + recipient);
//  9. for_sale.published outbox event (audit-only, atomic with the update).
//
// Visibility and lifecycle stay independent dimensions (publish never changes
// status or stock), but market entry additionally requires the active
// lifecycle: a parked, sold, or withdrawn listing must not become public.
// Public → private is not representable; a repeated publish is rejected as a
// conflict before any side effect, so retries never duplicate events.
func (s *ForSaleService) Publish(
	ctx context.Context,
	tx db.Tx,
	input PublishForSaleInput,
) (*entity.ForSale, error) {
	forSale, err := s.repo.GetForUpdate(ctx, tx, input.ForSaleID)
	if err != nil {
		return nil, err
	}
	if forSale.SellerID != input.SellerID {
		return nil, ErrForSalePublishForbidden
	}
	if !forSale.Visibility.CanPublish() {
		return nil, fmt.Errorf("%w: visibility=%s", entity.ErrForSalePublishConflict, forSale.Visibility)
	}
	// GEO-2.2A: only active listings may be published. Deferred (parked for
	// invalid origin), sold, and withdrawn listings must never become public
	// through this path — publish is a market-entry transition, and only an
	// active listing is market-eligible.
	if forSale.Status != entity.ForSaleStatusActive {
		return nil, fmt.Errorf("%w: status=%s", entity.ErrForSalePublishConflict, forSale.Status)
	}
	if err := s.requireSellerNotRestricted(ctx, tx, input.SellerID); err != nil {
		return nil, err
	}
	if err := s.CheckMarketAuthorityForForSaleTx(ctx, tx, input.SellerID); err != nil {
		return nil, err
	}
	if err := forSale.Publish(); err != nil {
		return nil, err
	}
	if err := s.repo.Publish(ctx, tx, forSale); err != nil {
		return nil, err
	}
	if s.outboxRepo != nil {
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(events.EventForSalePublished, forSale.ID, buildForSaleEventPayload(forSale))); err != nil {
			return nil, fmt.Errorf("failed to insert for_sale.published event: %w", err)
		}
	}
	return forSale, nil
}

// RelistForSaleInput is the canonical withdrawn → active relist intent.
// SellerID is the authenticated caller identity, never a client-supplied field.
// The listing identity (row, ID) is preserved; no duplicate is created.
type RelistForSaleInput struct {
	ForSaleID uuid.UUID
	SellerID  uuid.UUID
}

// Relist is the ONE canonical application path for Withdrawn → Active.
//
// Flow (all inside the caller's transaction):
//  1. GetForUpdate — row lock serializes concurrent relist/publish/withdraw writes;
//  2. ownership — only the listing's seller may relist;
//  3. lifecycle gate — only a WITHDRAWN listing is relistable (sold listings
//     can never be relisted; active listings are already market-available;
//     deferred listings are rejected);
//  4. commerce restriction — the canonical seller restriction gate;
//  5. market authority — an active seller subscription is required;
//  6. entity.MarkRelisted() — withdrawn → active, identity and visibility preserved;
//  7. repo.UpdateStatus() — status-only persistence (visibility untouched);
//  8. for_sale.published outbox event when the relisted listing is publicly
//     visible (market re-entry); no event for private listings.
//
// Visibility and lifecycle stay independent dimensions (relist never changes
// visibility or stock). A repeated relist of an active listing is rejected as
// a conflict before any side effect, so retries never duplicate events.
func (s *ForSaleService) Relist(
	ctx context.Context,
	tx db.Tx,
	input RelistForSaleInput,
) (*entity.ForSale, error) {
	forSale, err := s.repo.GetForUpdate(ctx, tx, input.ForSaleID)
	if err != nil {
		return nil, err
	}
	if forSale.SellerID != input.SellerID {
		return nil, ErrForSalePublishForbidden
	}
	// Market-entry gates run before any entity transition so a denied relist
	// leaves the withdrawn listing untouched (no in-memory or persistence
	// mutation before authority is proven).
	if err := s.requireSellerNotRestricted(ctx, tx, input.SellerID); err != nil {
		return nil, err
	}
	if err := s.CheckMarketAuthorityForForSaleTx(ctx, tx, input.SellerID); err != nil {
		return nil, err
	}
	if err := forSale.MarkRelisted(); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateStatus(ctx, tx, forSale); err != nil {
		return nil, err
	}
	if forSale.Visibility == entity.ForSaleVisibilityPublic && s.outboxRepo != nil {
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(events.EventForSalePublished, forSale.ID, buildForSaleEventPayload(forSale))); err != nil {
			return nil, fmt.Errorf("failed to insert for_sale.published event: %w", err)
		}
	}
	return forSale, nil
}

// UpdateSellerInput carries the canonical seller-edit vocabulary for a
// for_sale (content + price/stock-adjacent fields). Quantity is intentionally
// absent (stock-only path). No field is mutable anymore — see UpdateSeller.
type UpdateSellerInput struct {
	ForSaleID          uuid.UUID
	SellerID           uuid.UUID
	Title              *string
	Description        *string
	Price              *int64
	NegotiationEnabled *bool
	Media              *[]productEntity.ProductMedia
	SizeCM             *int
	AgeMonths          *int
	Gender             *string
	Breeder            *string
	Bloodline          *string
	Certificates       *[]string
	PreparationTime    *string
}

// UpdateSeller is the canonical seller-edit authority for ForSale.
//
// There is no draft state: every persisted for_sale is live, so seller content
// edits are rejected (live immutability invariant). The canonical lock +
// ownership + commerce-restriction checks still run first, so the caller
// always receives the most specific domain error.
//
// Flow: GetForUpdate → ownership → commerce restriction → LIVE_IMMUTABLE.
func (s *ForSaleService) UpdateSeller(
	ctx context.Context,
	tx db.Tx,
	input UpdateSellerInput,
) (*entity.ForSale, error) {
	// Acquire canonical lock on for_sale.
	forSale, err := s.repo.GetForUpdate(ctx, tx, input.ForSaleID)
	if err != nil {
		return nil, err
	}
	// Ownership
	if forSale.SellerID != input.SellerID {
		return nil, fmt.Errorf("forbidden: you can only update your own for_sales")
	}
	// Commerce restriction inside same tx
	if err := s.requireSellerNotRestricted(ctx, tx, input.SellerID); err != nil {
		return nil, err
	}
	// LIVE IMMUTABILITY: there is no draft/edit state, so no status is an
	// editable state. This is the single rejection authority for
	// PUT /for-sale/:id content edits.
	return nil, fmt.Errorf("%w: status=%s", entity.ErrLiveImmutable, forSale.Status)
}

// Withdraw withdraws a for_sale from sale.
func (s *ForSaleService) Withdraw(
	ctx context.Context,
	tx db.Tx,
	for_saleID uuid.UUID,
) error {
	for_sale, err := s.repo.GetForUpdate(ctx, tx, for_saleID)
	if err != nil {
		return err
	}

	if err := for_sale.MarkWithdrawn(); err != nil {
		return err
	}

	if err := s.repo.UpdateStatus(ctx, tx, for_sale); err != nil {
		return err
	}

	// Invalidate all active shipping quotes for this for_sale
	if s.shippingQuoteRepo != nil {
		if err := s.shippingQuoteRepo.InvalidateQuotesBySource(ctx, tx, for_sale.ProductID, "for_sale", for_sale.ID); err != nil {
			return fmt.Errorf("failed to invalidate shipping quotes: %w", err)
		}
	}

	// Emit for_sale.withdrawn event.
	//
	// IDENTITY = ONE LIFECYCLE TRANSITION, not the listing. The suffix is the
	// monotonic lifecycle sequence advanced by MarkWithdrawn, so:
	//   - the first withdrawal gets a fresh key;
	//   - a moderation restore does NOT advance it;
	//   - the next withdrawal after restore gets a NEW key and is not
	//     swallowed by the outbox ON CONFLICT dedupe.
	if s.outboxRepo != nil {
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithSuffix(events.EventForSaleWithdrawn, for_sale.ID, buildForSaleEventPayload(for_sale), fmt.Sprintf("%d", for_sale.LifecycleSequence))); err != nil {
			return fmt.Errorf("failed to insert for_sale.withdrawn event: %w", err)
		}
	}

	return nil
}

// ModerationRestoreOutcome describes how a moderation restoration resolved.
// The handler maps the outcome to the enforcement terminal state:
// Activated/AlreadyActive → succeeded; Held → deferred. Only infrastructure
// errors leave the enforcement non-terminal (outbox redelivery retries).
type ModerationRestoreOutcome string

const (
	// ModerationRestoreActivated means withdrawn → active with the latest
	// valid primary origin stamped.
	ModerationRestoreActivated ModerationRestoreOutcome = "activated"
	// ModerationRestoreAlreadyActive means the listing was already active:
	// idempotent no-op, restoration already achieved.
	ModerationRestoreAlreadyActive ModerationRestoreOutcome = "already_active"
	// ModerationRestoreHeld means the listing was deliberately left
	// unchanged: a deferred listing (never activated through moderation) or
	// a withdrawn listing whose origin is business-invalid. The event is
	// consumed; the enforcement outcome is recorded as deferred.
	ModerationRestoreHeld ModerationRestoreOutcome = "held"
)

// RestoreFromModeration restores a for_sale to active after a successful
// moderation appeal. This is the canonical moderation-authority restoration
// path and must only be called from the moderation event handler.
//
// Outcomes:
//   - active → (AlreadyActive, nil): idempotent no-op.
//   - deferred → (Held, nil): explicit audited no-op. Moderation restoration
//     never activates a deferred listing.
//   - withdrawn + valid origin → (Activated, nil): active with the latest
//     primary origin stamped.
//   - withdrawn + business-invalid origin → (Held, error wrapping
//     ErrListingOriginNotConfigured): the listing stays withdrawn. The error
//     is a business signal for the handler to consume (not retry), never an
//     activation.
//   - sold / unknown status → ("", error): non-retryable rejection,
//     classified by the handler without retry.
//   - infrastructure failure (storage, lock, unwired repository, origin
//     resolution failure) → ("", error): the transaction must roll back and
//     the outbox redelivery retries. Never recorded as business-deferred.
//
// IDEMPOTENT: safe to retry — already-active is a no-op and every terminal
// enforcement state guards re-entry.
//
// Lock order is advisory-first (GEO-2.2A): the seller identity is pre-read
// without a row lock, the address advisory lock is taken and the origin
// resolved, and only then is the listing row locked. This matches the
// address-mutation path (advisory before rows), so no advisory/row lock
// cycle can form with concurrent address writes.
func (s *ForSaleService) RestoreFromModeration(
	ctx context.Context,
	tx db.Tx,
	for_saleID uuid.UUID,
) (ModerationRestoreOutcome, error) {
	// STEP 0: advisory-first pre-read. seller_id is creation-immutable, so
	// the pre-read identity stays valid across the lock acquisition; the
	// locked row is still revalidated below as a defensive guard.
	pre, err := s.repo.GetByID(ctx, tx, for_saleID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", fmt.Errorf("moderation restore for_sale %s: %w: %w", for_saleID, entity.ErrForSaleNotFound, err)
		}
		return "", fmt.Errorf("pre-read for_sale for moderation restore failed: %w", err)
	}
	if pre == nil {
		return "", fmt.Errorf("moderation restore for_sale %s: %w", for_saleID, entity.ErrForSaleNotFound)
	}

	// STEP 0b: advisory-first origin resolution. Business-invalid origin
	// (ErrListingOriginNotConfigured) is remembered, not returned yet: the
	// locked status below decides whether it matters. Infrastructure errors
	// abort immediately.
	provinceID, cityID, rerr := commerceshared.ResolveListingOriginForWrite(ctx, tx, s.addressRepo, pre.SellerID)
	if rerr != nil && !errors.Is(rerr, commerceshared.ErrListingOriginNotConfigured) {
		return "", fmt.Errorf("resolve listing origin for restored for_sale failed: %w", rerr)
	}

	for_sale, err := s.repo.GetForUpdate(ctx, tx, for_saleID)
	if err != nil {
		// IDENTITY: a missing row is a terminal no-op for moderation restore,
		// not a transient failure. Keep the canonical sentinel (and the
		// underlying error) so the worker can classify it with errors.Is.
		if errors.Is(err, entity.ErrForSaleNotFound) {
			return "", fmt.Errorf("moderation restore for_sale %s: %w", for_saleID, err)
		}
		return "", fmt.Errorf("get for_sale for moderation restore failed: %w", err)
	}

	if for_sale.SellerID != pre.SellerID {
		return "", fmt.Errorf("moderation restore identity changed for for_sale %s: pre-read seller %s, locked seller %s",
			for_saleID, pre.SellerID, for_sale.SellerID)
	}

	switch for_sale.Status {
	case entity.ForSaleStatusActive:
		return ModerationRestoreAlreadyActive, nil
	case entity.ForSaleStatusDeferred:
		// Explicit audited no-op: a deferred listing parks for invalid
		// origin and only origin healing may reactivate it. Moderation
		// restoration must never bypass that gate.
		return ModerationRestoreHeld, nil
	case entity.ForSaleStatusWithdrawn:
		// Governed restore path below. The origin was already resolved
		// advisory-first; the entity mutation runs only on a valid origin,
		// so a held listing is never flipped in memory.
	default:
		// Sold and unknown statuses: delegate to the entity for the
		// canonical rejection (non-retryable, classified by the handler).
		if merr := for_sale.MarkActiveFromModeration(); merr != nil {
			return "", merr
		}
		return "", fmt.Errorf("cannot restore for_sale from moderation: unexpected status %q (id=%s)", for_sale.Status, for_sale.ID)
	}

	if rerr != nil {
		// Business-invalid origin: fail closed. The listing stays withdrawn;
		// the wrapped sentinel lets the handler consume the event and record
		// the enforcement as deferred instead of retrying.
		return ModerationRestoreHeld, fmt.Errorf("restore for_sale %s held withdrawn: %w", for_saleID, rerr)
	}

	if err := for_sale.MarkActiveFromModeration(); err != nil {
		return "", err
	}
	for_sale.ProvinceID = &provinceID
	for_sale.CityID = &cityID

	if err := s.repo.UpdateStatus(ctx, tx, for_sale); err != nil {
		return "", fmt.Errorf("failed to persist for_sale restore: %w", err)
	}

	return ModerationRestoreActivated, nil
}

// HealDeferredListings reactivates a seller's parked For Sale listings after
// the primary origin becomes valid again. Application-level healing for the
// GEO deferred lifecycle (no trigger changes).
//
// Contract:
//   - Uses the caller's existing transaction; takes no new advisory lock
//     (the caller — every address-book mutation — already holds the seller
//     advisory lock first, preserving the global advisory → rows order).
//   - Re-resolves the primary origin inside the transaction. Never accepts
//     caller-supplied province/city.
//   - ErrListingOriginNotConfigured is a clean no-op (nil): the address
//     mutation still commits, listings stay deferred.
//   - Any other error aborts the caller's transaction.
//   - Only seller_id + status='deferred' rows move to active with the
//     validated origin stamped; sold_at stays NULL; withdrawn/sold/active
//     and other sellers' rows are never touched.
func HealDeferredListings(
	ctx context.Context,
	tx db.Tx,
	addrRepo addressRepoInterface.AddressRepository,
	saleRepo for_saleRepo.ForSaleRepository,
	sellerID uuid.UUID,
) error {
	if addrRepo == nil {
		return fmt.Errorf("heal deferred listings: address repository not wired")
	}
	if saleRepo == nil {
		return fmt.Errorf("heal deferred listings: for_sale repository not wired")
	}

	provinceID, cityID, err := commerceshared.ResolveListingOriginForWrite(ctx, tx, addrRepo, sellerID)
	if err != nil {
		if errors.Is(err, commerceshared.ErrListingOriginNotConfigured) {
			return nil
		}
		return fmt.Errorf("heal deferred listings: resolve origin failed: %w", err)
	}

	return saleRepo.HealDeferredListings(ctx, tx, sellerID, provinceID, cityID)
}

// EnsureSellerOriginValid validates that the seller has a primary address
// configured before publish. Every product's origin is the account's primary
// address, so a seller with no address cannot publish.
//
// Returns ErrSellerOriginNotConfigured (wrapped) so handlers can branch via
// errors.Is and surface the SELLER_ORIGIN_NOT_CONFIGURED error code.
func (s *ForSaleService) EnsureSellerOriginValid(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
) error {
	address, err := s.addressRepo.GetPrimaryByUserID(ctx, tx, sellerID)
	if err != nil {
		return fmt.Errorf("failed to resolve seller primary address: %w", ErrSellerOriginNotConfigured)
	}
	if address == nil {
		return fmt.Errorf("seller has no primary address: %w", ErrSellerOriginNotConfigured)
	}

	return nil
}

// PublicOriginLine returns the buyer-facing origin summary ("City, Province")
// for a for_sale detail read. The rule itself lives once in
// commerceshared.PublicSellerOrigin (account primary address, city+province
// only) so the for_sale and auction surfaces cannot drift.
func (s *ForSaleService) PublicOriginLine(
	ctx context.Context,
	tx db.Tx,
	for_sale *entity.ForSale,
) string {
	if for_sale == nil {
		return ""
	}
	return commerceshared.PublicSellerOrigin(ctx, tx, s.addressRepo, for_sale.Product)
}

// PublicMapLocation returns the map location the seller EXPLICITLY chose to
// share for a for_sale detail read, or nil. Same rule as the public profile
// (identity/address ResolvePublicMapLocation) — the seller card and the profile
// cannot expose different pins.
func (s *ForSaleService) PublicMapLocation(
	ctx context.Context,
	tx db.Tx,
	for_sale *entity.ForSale,
) *addressEntity.PublicMapLocation {
	if for_sale == nil {
		return nil
	}
	return commerceshared.PublicSellerMapLocation(ctx, tx, s.addressRepo, for_sale.Product)
}

// GetBySellerIDPaginated retrieves for_sales for a seller with SQL-based pagination.
// When includeWithdrawn is false, withdrawn for_sales are excluded from results.
func (s *ForSaleService) GetBySellerIDPaginated(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	limit, offset int,
	includeWithdrawn bool,
) ([]*entity.ForSale, error) {
	return s.repo.GetBySellerIDPaginated(ctx, tx, sellerID, limit, offset, includeWithdrawn)
}

// GetPublic retrieves public active for_sales.
func (s *ForSaleService) GetPublic(
	ctx context.Context,
	tx db.Tx,
	limit, offset int,
) ([]*entity.ForSale, error) {
	return s.repo.GetPublic(ctx, tx, limit, offset)
}

// GetPublicBySellerID retrieves public discoverable for_sales of one seller
// (active + in-stock). Non-owner public seller page lookups only — never the
// seller inventory/owner surface.
func (s *ForSaleService) GetPublicBySellerID(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	limit, offset int,
) ([]*entity.ForSale, error) {
	return s.repo.GetPublicBySellerID(ctx, tx, sellerID, limit, offset)
}

// CountPublic returns the eligible public catalogue size (same predicate as
// GetPublic), never a page length.
func (s *ForSaleService) CountPublic(ctx context.Context, tx db.Tx) (int, error) {
	return s.repo.CountPublic(ctx, tx)
}

// CountPublicBySellerID returns one seller's publicly discoverable size.
func (s *ForSaleService) CountPublicBySellerID(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (int, error) {
	return s.repo.CountPublicBySellerID(ctx, tx, sellerID)
}

// CountBySellerIDPaginated returns the owner inventory size for the same
// withdrawn-inclusion rule as GetBySellerIDPaginated.
func (s *ForSaleService) CountBySellerIDPaginated(ctx context.Context, tx db.Tx, sellerID uuid.UUID, includeWithdrawn bool) (int, error) {
	return s.repo.CountBySellerIDPaginated(ctx, tx, sellerID, includeWithdrawn)
}
