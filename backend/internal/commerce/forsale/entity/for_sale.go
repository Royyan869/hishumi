// DOMAIN: COMMERCE
// NOTE: Core commerce entity representing sellable items

package entity

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	"github.com/hishumi/backend/pkg/money"
)

// ForSale represents the selling surface owned by a seller.
// Product content (title, description, media, koi attributes, preparation) is
// owned exclusively by Product — ForSale surface owns ONLY price/stock/visibility/status.
//
// DEPRECATED ALIAS FIELDS PURGED (closure scope): the former Title/Description/
// MediaURLs/Variety/SizeCM/AgeMonths/Gender/Breeder/Bloodline/Certificates/
// FarmAddressID/PreparationTime mirrors were competing truth —
// every consumer now reads the canonical Product. ForSaleType (single-valued
// "fixed_price") was also removed: the concept carried no information. The
// for_sale_type column itself is DROPPED (migration 000112) — do not
// reintroduce either the concept or the column.
type ForSale struct {
	ID        uuid.UUID
	ProductID uuid.UUID
	SellerID  uuid.UUID

	// Pricing and inventory — ForSale surface authority
	//
	// InventoryModel is the PERSISTENT product model chosen by the seller
	// (unique | inventory). It is independent of QuantityAvailable: an
	// inventory listing whose stock reaches 1 remains inventory.
	PricePerUnit      money.Money
	InventoryModel    InventoryModel
	QuantityAvailable int

	// Feature flags
	NegotiationEnabled bool
	Visibility         ForSaleVisibility
	RecipientBuyerID   *uuid.UUID

	// Status
	Status ForSaleStatus

	// Search location mirror — denormalized copy of the seller's canonical
	// primary address (province_id, city_id; BPS geography codes).
	// Written once at create (GEO-1) and kept in sync afterwards by the
	// addresses trigger (migration 000154). NULL excludes the listing from
	// Search. Never edited through the ForSale surface; reads resolve the
	// live origin from the addresses table instead.
	ProvinceID *string
	CityID     *string

	// LifecycleSequence counts TERMINAL lifecycle transitions
	// (active -> sold, active -> withdrawn) for this listing.
	//
	// It is the stable identity of one lifecycle transition, used as the
	// outbox idempotency-key suffix for for_sale.sold / for_sale.withdrawn.
	// The listing id alone repeats after a restore, so the outbox dedupe
	// would swallow the next terminal event and leave newly-created
	// negotiation sessions open. A monotonic counter advances on every
	// terminal transition and never on restore, so:
	//   - one transition       = one event identity;
	//   - the same transition  = the same identity (redelivery-safe);
	//   - a new transition after restore = a new identity.
	LifecycleSequence int64

	// Timestamps
	PublishedAt *time.Time
	SoldAt      *time.Time
	WithdrawnAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time

	// Canonical joined product snapshot.
	Product *productEntity.Product
}

// ============================================================================
// INVENTORY MODEL
// ============================================================================

// InventoryModel is the seller's persistent For Sale inventory model.
//
// It is a business fact separate from current stock quantity:
//   - unique: one individual item; quantity is always 1 while listed.
//   - inventory: stock-managed listing; quantity is the actual available stock,
//     and the model survives quantity changes (including reaching 0).
//
// NEVER infer this value from QuantityAvailable.
type InventoryModel string

const (
	InventoryModelUnique    InventoryModel = "unique"
	InventoryModelInventory InventoryModel = "inventory"
)

// IsValid reports whether the model is one of the canonical values.
func (m InventoryModel) IsValid() bool {
	return m == InventoryModelUnique || m == InventoryModelInventory
}

// ParseInventoryModel converts a wire value into an InventoryModel and rejects
// missing/unknown values. It never defaults.
func ParseInventoryModel(value string) (InventoryModel, error) {
	model := InventoryModel(value)
	if !model.IsValid() {
		return "", &InvalidInventoryModelError{Model: value}
	}
	return model, nil
}

// InvalidInventoryModelError is returned for a missing/unknown model or an
// invalid model/quantity combination.
type InvalidInventoryModelError struct {
	Model    string
	Quantity int
	Reason   string
}

func (e *InvalidInventoryModelError) Error() string {
	if e.Reason != "" {
		return e.Reason
	}
	return fmt.Sprintf("invalid inventory model: %q", e.Model)
}

// ============================================================================
// BUSINESS INVARiants
// ============================================================================

// InsufficientQuantityError is returned when quantity is not available.
type InsufficientQuantityError struct {
	Available int
	Requested int
}

func (e *InsufficientQuantityError) Error() string {
	return fmt.Sprintf("insufficient quantity: available=%d, requested=%d", e.Available, e.Requested)
}

// InvalidQuantityError is returned when amount is invalid (<= 0).
type InvalidQuantityError struct {
	Amount int
}

func (e *InvalidQuantityError) Error() string {
	return fmt.Sprintf("invalid quantity: must be positive, got=%d", e.Amount)
}

// ForSaleNotActiveError is returned when attempting operation on non-active for_sale.
type ForSaleNotActiveError struct {
	Status ForSaleStatus
}

func (e *ForSaleNotActiveError) Error() string {
	return fmt.Sprintf("for_sale not active: current status=%s", e.Status)
}

// ForSaleNotAvailableError is returned when for_sale is not available for purchase.
type ForSaleNotAvailableError struct {
	ForSaleID uuid.UUID
	Reason    string
}

func (e *ForSaleNotAvailableError) Error() string {
	return fmt.Sprintf("for_sale not available: id=%s, reason=%s", e.ForSaleID, e.Reason)
}

// ============================================================================
// STATE TRANSITIONS
// ============================================================================

// Publish transitions a private listing to public without changing its ID,
// Product ID, lifecycle, stock, price, or published timestamp history.
//
// Lifecycle is independent: Publish does not inspect or mutate Status, so a
// private active/sold/withdrawn listing keeps its lifecycle exactly as-is.
// The only mutation is visibility (private → public) plus clearing the private
// recipient. Public → private is not representable here (rejected).
func (l *ForSale) Publish() error {
	if err := l.Visibility.ValidateRecipient(l.RecipientBuyerID); err != nil {
		return fmt.Errorf("%w: %v", ErrForSalePublishConflict, err)
	}
	if l.Visibility == ForSaleVisibilityPublic {
		return fmt.Errorf("%w: For Sale is already public", ErrForSalePublishConflict)
	}
	if l.Visibility != ForSaleVisibilityPrivate {
		return fmt.Errorf("%w: invalid visibility %q", ErrForSalePublishConflict, l.Visibility)
	}
	l.Visibility = ForSaleVisibilityPublic
	l.RecipientBuyerID = nil
	if err := l.Visibility.ValidateRecipient(l.RecipientBuyerID); err != nil {
		return fmt.Errorf("%w: %v", ErrForSalePublishConflict, err)
	}
	l.UpdatedAt = time.Now()
	return nil
}

// MarkRelisted transitions a withdrawn for_sale back to active (seller relist).
//
// This is the canonical seller-initiated withdrawn → active transition. It
// preserves the listing identity (same row, same ID) and the existing
// visibility; only the lifecycle status is restored.
//
// GUARD: Only applies when status == withdrawn.
//   - active → conflict (already market-available; nothing to relist).
//   - sold → conflict (stock was claimed by a buyer; sold listings can never
//     be relisted as the same listing).
//   - deferred/unknown → conflict (not a relist source).
//
// Market eligibility (subscription, restriction) is enforced by the service
// layer, not here.
func (l *ForSale) MarkRelisted() error {
	switch l.Status {
	case ForSaleStatusWithdrawn:
		l.Status = ForSaleStatusActive
		l.LifecycleSequence++
		now := time.Now()
		l.PublishedAt = &now
		l.UpdatedAt = now
		return nil
	case ForSaleStatusActive:
		return fmt.Errorf("%w: listing is already active", ErrForSalePublishConflict)
	case ForSaleStatusSold:
		return fmt.Errorf("%w: sold listings cannot be relisted", ErrForSalePublishConflict)
	default:
		return fmt.Errorf("%w: status %q cannot be relisted", ErrForSalePublishConflict, l.Status)
	}
}

// MarkWithdrawn transitions the for_sale to withdrawn status.
func (l *ForSale) MarkWithdrawn() error {
	if !CanTransition(l.Status, ForSaleStatusWithdrawn) {
		return &InvalidTransitionError{
			CurrentStatus: l.Status,
			TargetStatus:  ForSaleStatusWithdrawn,
		}
	}
	l.Status = ForSaleStatusWithdrawn
	l.LifecycleSequence++
	now := time.Now()
	l.WithdrawnAt = &now
	l.UpdatedAt = time.Now()
	return nil
}

// MarkActiveFromModeration restores a moderation-withdrawn for_sale to active.
//
// GOVERNANCE BYPASS: This method intentionally bypasses the ordinary transition
// graph (CanTransition) because moderation restoration is a governance authority
// override, not a seller action. It is the governance path for withdrawn →
// active; the seller path for the same transition is Relist (MarkRelisted),
// which enforces market eligibility instead of governance override.
//
// GUARD: Only applies when status == withdrawn. Sold for_sales are rejected
// (stock was claimed by buyer). Unknown statuses are rejected.
//
// IDEMPOTENT: If already active, this is a no-op.
func (l *ForSale) MarkActiveFromModeration() error {
	switch l.Status {
	case ForSaleStatusActive:
		// Already active — idempotent no-op.
		return nil
	case ForSaleStatusWithdrawn:
		// Restore: transition withdrawn → active (governance bypass).
		l.Status = ForSaleStatusActive
		now := time.Now()
		l.PublishedAt = &now
		l.UpdatedAt = time.Now()
		return nil
	case ForSaleStatusSold:
		// Cannot restore sold inventory — stock was claimed.
		return fmt.Errorf("cannot restore for_sale from moderation: status is sold (id=%s)", l.ID)
	default:
		// Unknown status — not a valid restoration target.
		return fmt.Errorf("cannot restore for_sale from moderation: unexpected status %q (id=%s)", l.Status, l.ID)
	}
}

// ============================================================================
// STOCK MANAGEMENT
// ============================================================================
//
// Stock restoration is ONLY allowed through the governed restoration methods:
// - RestoreAndReactivate / RestoreAndDefer - order cancellation/expiration
//   (called via OrderService), with the origin decision made by the caller.
// - Healing (deferred → active) - applied by the address-side healing helper.
//
// Direct calls to RestoreQuantity from ForSaleService are prohibited.
// This ensures stock restoration is always paired with order lifecycle events.
// Only the governed restoration methods can leave the sold state.

// ReduceQuantity reduces available quantity by specified amount.
// Enforces:
// - ForSale status must be active
// - Amount must be positive
// - Sufficient quantity available
// - Auto marks as sold when quantity reaches 0
//
// InventoryModel is never changed by stock mutation.
func (l *ForSale) ReduceQuantity(amount int) error {
	// Guard: ForSale must be active
	if l.Status != ForSaleStatusActive {
		return &ForSaleNotActiveError{Status: l.Status}
	}

	// Guard: Amount must be positive
	if amount <= 0 {
		return &InvalidQuantityError{Amount: amount}
	}

	// Guard: Sufficient quantity available
	if l.QuantityAvailable < amount {
		return &InsufficientQuantityError{
			Available: l.QuantityAvailable,
			Requested: amount,
		}
	}

	l.QuantityAvailable -= amount
	l.UpdatedAt = time.Now()

	// Auto transition to sold when quantity exhausted.
	// SoldAt is stamped atomically with the terminal transition.
	if l.QuantityAvailable == 0 {
		l.Status = ForSaleStatusSold
		l.LifecycleSequence++
		now := time.Now()
		l.SoldAt = &now
		l.UpdatedAt = time.Now()
	}

	return nil
}

// addRestoredStock is the single shared stock-arithmetic core for governed
// restoration. It validates the amount, adds the restored quantity, and
// clears SoldAt: a restored row (active or deferred) holds no terminal
// transition, so a stale sold timestamp must not linger. It never changes
// status and never touches LifecycleSequence; the caller assigns the
// explicit target status after this returns.
func (l *ForSale) addRestoredStock(amount int) error {
	// Guard: Amount must be positive
	if amount <= 0 {
		return &InvalidQuantityError{Amount: amount}
	}

	l.QuantityAvailable += amount
	l.SoldAt = nil
	l.UpdatedAt = time.Now()

	return nil
}

// RestoreAndReactivate restores quantity after order cancellation/expiration
// when the seller has a valid primary origin.
//
// Contract (all validated before any mutation):
//   - Source status must be sold; active, withdrawn, deferred and unknown
//     statuses are rejected.
//   - Amount must be positive.
//   - Quantity is added, status becomes active, SoldAt is cleared.
//   - LifecycleSequence is NOT incremented: reactivation is a restore, not a
//     terminal transition (outbox sold/withdrawn identity is sequence-keyed).
//
// The caller stamps the resolved origin geo after this returns and persists
// status, quantity, SoldAt and geo atomically via UpdateStock.
func (l *ForSale) RestoreAndReactivate(amount int) error {
	if l.Status != ForSaleStatusSold {
		return &InvalidTransitionError{
			CurrentStatus: l.Status,
			TargetStatus:  ForSaleStatusActive,
		}
	}

	if err := l.addRestoredStock(amount); err != nil {
		return err
	}

	l.Status = ForSaleStatusActive
	l.UpdatedAt = time.Now()

	return nil
}

// RestoreAndDefer restores quantity after order cancellation/expiration when
// the seller has NO valid primary origin. The stock returns but the listing
// parks in deferred instead of reactivating: it is unavailable, undiscoverable,
// and can leave only via origin healing (deferred → active) or withdrawal
// (deferred → withdrawn).
//
// Contract mirrors RestoreAndReactivate: sold-only source, positive amount,
// shared stock arithmetic, SoldAt cleared, LifecycleSequence untouched.
func (l *ForSale) RestoreAndDefer(amount int) error {
	if l.Status != ForSaleStatusSold {
		return &InvalidTransitionError{
			CurrentStatus: l.Status,
			TargetStatus:  ForSaleStatusDeferred,
		}
	}

	if err := l.addRestoredStock(amount); err != nil {
		return err
	}

	l.Status = ForSaleStatusDeferred
	l.UpdatedAt = time.Now()

	return nil
}

// RestoreQuantity restores quantity after order cancellation/expiration.
//
// DEPRECATED (GEO-2.2A-1): preserved only for the single remaining production
// caller OrderCompletionService.restoreForSaleSurfaceStock, which is migrated
// to RestoreAndReactivate/RestoreAndDefer in GEO-2.2A-2 (F1). New code must
// use the explicit governed methods. Behavior is unchanged.
func (l *ForSale) RestoreQuantity(amount int) error {
	// Guard: Amount must be positive
	if amount <= 0 {
		return &InvalidQuantityError{Amount: amount}
	}

	l.QuantityAvailable += amount
	l.UpdatedAt = time.Now()

	// If we were in sold state and now have quantity, revert to active.
	// SoldAt is cleared: a re-activated sale has no terminal transition, so a
	// stale sold timestamp must not anchor future grace-period computations.
	if l.Status == ForSaleStatusSold && l.QuantityAvailable > 0 {
		l.Status = ForSaleStatusActive
		l.SoldAt = nil
		l.UpdatedAt = time.Now()
	}

	return nil
}

// IsAvailable checks if the for_sale is available for purchase.
//
// A for_sale is available when ALL conditions are met:
// 1. Status is ACTIVE
// 2. Quantity available > 0
//
// Visibility is a separate dimension and is not inferred here: a private
// listing is visible only to its recipient, but this buyability predicate is
// shared by order/saved-item/purchase paths and stays visibility-agnostic.
// This is the authoritative buyability check used by:
// - Order creation
// - Saved item creation
// - Purchase validation
func (l *ForSale) IsAvailable() bool {
	return l.Status == ForSaleStatusActive && l.QuantityAvailable > 0
}

// ============================================================================
// FACTORY
// ============================================================================

// NewForSaleSurface creates a ForSale surface-only entity (no Product content).
// Use this in service mint path where Product is created explicitly via ProductRepository.
// This is the canonical constructor for production service code — no hidden Product creation.
//
// The constructor returns the ordinary public/active surface. The explicit
// private creation path (chat-targeted listing) overrides Visibility and
// RecipientBuyerID with the resolved creation context; there is no implicit
// status→visibility rule.
// MinPricePerUnit is the minimum For Sale price in minor currency units
// (Rp 10.000 — owner decision). It is enforced at every layer: mobile
// validator, handler binding (create + update), and this constructor, so no
// caller can persist a below-floor price.
//
// The constructor also enforces the inventory-model invariant: unique must
// start at quantity 1; inventory may start at any positive quantity. The
// model is supplied explicitly and is never derived from quantity.
const MinPricePerUnit = 10000

func NewForSaleSurface(
	sellerID uuid.UUID,
	pricePerUnit money.Money,
	inventoryModel InventoryModel,
	quantityAvailable int,
	negotiationEnabled bool,
) (*ForSale, error) {
	if !inventoryModel.IsValid() {
		return nil, &InvalidInventoryModelError{Model: string(inventoryModel)}
	}
	if quantityAvailable < 1 {
		return nil, &InvalidQuantityError{Amount: quantityAvailable}
	}
	if inventoryModel == InventoryModelUnique && quantityAvailable != 1 {
		return nil, &InvalidInventoryModelError{
			Model:    string(inventoryModel),
			Quantity: quantityAvailable,
			Reason:   fmt.Sprintf("unique inventory model requires quantity 1, got %d", quantityAvailable),
		}
	}
	if pricePerUnit.Int64() < MinPricePerUnit {
		return nil, fmt.Errorf("price below minimum %d: %d", MinPricePerUnit, pricePerUnit.Int64())
	}
	now := time.Now()
	return &ForSale{
		ID:                 uuid.New(),
		SellerID:           sellerID,
		PricePerUnit:       pricePerUnit,
		InventoryModel:     inventoryModel,
		QuantityAvailable:  quantityAvailable,
		NegotiationEnabled: negotiationEnabled,
		Visibility:         ForSaleVisibilityPublic,
		Status:             ForSaleStatusActive,
		PublishedAt:        &now,
		SoldAt:             nil,
		WithdrawnAt:        nil,
		CreatedAt:          now,
		UpdatedAt:          now,
	}, nil
}
