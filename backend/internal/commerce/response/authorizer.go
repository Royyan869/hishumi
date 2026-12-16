// Package response provides the canonical Commerce Response resource
// validation boundary. It validates that referenced commerce resources
// exist and are in a valid state for display/reference in Create Content,
// Comment, and Chat contexts.
//
// This package does NOT enforce:
//   - Ownership (the validator has no caller identity)
//   - Seller capability (the validator has no caller identity)
//   - Commerce lifecycle mutations
//   - Feed / Social Repost / Internal Share
//   - Profile
//   - Chat room membership
//   - Comment permission
//   - Content creation permission
//   - HTTP / JSON / UI
//
// Ownership and lifecycle authority remains exclusively in the commerce
// domain (For Sale / Auction CRUD services). Surfaces that require ownership
// or seller capability MUST enforce them at their own boundary; this validator
// never substitutes for that. The Comment commerce-reference endpoint enforces
// auth.RoleChecker seller capability and ForSale.SellerID / Auction.SellerID
// ownership before persistence.
package response

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	forSaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/hishumi/backend/pkg/db"
)

// Sentinel errors for Commerce Response reference validation.
var (
	// ErrResourceNotFound is returned when the referenced resource does not exist.
	ErrResourceNotFound = errors.New("resource not found")

	// ErrResourceNotDisplayable is returned when the resource exists but its
	// state does not permit display/reference in Commerce Response contexts
	// (e.g. sold, ended, withdrawn).
	ErrResourceNotDisplayable = errors.New("resource not valid for Commerce Response")
)

// ResourceType identifies a commerce resource eligible for Commerce Response
// reference/display.
type ResourceType string

const (
	// ResourceTypeForSale identifies a For Sale resource.
	ResourceTypeForSale ResourceType = "for_sale"

	// ResourceTypeAuction identifies an auction resource.
	ResourceTypeAuction ResourceType = "auction"
)

// Narrow domain interfaces for the commerce resources the validator reads.

// ForSaleGetter loads a ForSale aggregate by ID.
type ForSaleGetter interface {
	GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*forSaleEntity.ForSale, error)
}

// AuctionGetter loads an Auction aggregate by ID.
type AuctionGetter interface {
	GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*auctionEntity.Auction, error)
}

// Validator is the canonical Commerce Response resource reference validator.
// It validates that:
//
//	resource exists
//	AND resource state is valid for display/reference
//
// It does NOT enforce ownership or seller capability. Those authorities
// remain exclusively in the commerce domain (For Sale / Auction CRUD).
type Validator interface {
	// ValidateReference checks that the specified commerce resource exists
	// and is in a state that permits display/reference. Returns nil on
	// success, or a typed sentinel error on failure.
	ValidateReference(ctx context.Context, tx db.Tx, resourceType ResourceType, resourceID uuid.UUID) error
}

// PublicReferenceValidator is implemented by validators that can enforce the
// stricter public-surface rule. Private For Sales may be referenced only in
// their exact direct Chat; they are never valid on a public Post or Comment.
type PublicReferenceValidator interface {
	ValidatePublicReference(ctx context.Context, tx db.Tx, resourceType ResourceType, resourceID uuid.UUID) error
}

// ChatReferenceValidator enforces the Chat surface audience in addition to
// normal For Sale entitlement. Room facts are supplied by the persisted Chat
// room; client-supplied audience claims are never accepted.
type ChatReferenceValidator interface {
	ValidateChatReference(ctx context.Context, tx db.Tx, resourceType ResourceType, resourceID, senderID, participantA, participantB uuid.UUID, roomType string) error
}

// commerceResourceValidator implements Validator using canonical domain services.
type commerceResourceValidator struct {
	fpsGetter     ForSaleGetter
	auctionGetter AuctionGetter
}

// ReferenceValidator combines the canonical generic and public-surface validators.
// ReferenceValidator is the complete validator returned by NewValidator.
// Surface-specific consumers may depend on either narrow facet.
type ReferenceValidator interface {
	Validator
	PublicReferenceValidator
}

// NewValidator creates the canonical Commerce Response resource reference validator.
func NewValidator(
	fpsGetter ForSaleGetter,
	auctionGetter AuctionGetter,
) ReferenceValidator {
	return &commerceResourceValidator{
		fpsGetter:     fpsGetter,
		auctionGetter: auctionGetter,
	}
}

// ValidateReference dispatches to the type-specific validation chain.
func (v *commerceResourceValidator) ValidateReference(
	ctx context.Context, tx db.Tx,
	resourceType ResourceType, resourceID uuid.UUID,
) error {
	switch resourceType {
	case ResourceTypeForSale:
		return v.validateForSale(ctx, tx, resourceID)
	case ResourceTypeAuction:
		return v.validateAuction(ctx, tx, resourceID)
	default:
		return fmt.Errorf("unsupported commerce resource type for Commerce Response: %s", resourceType)
	}
}

// validateForSale checks:
//   - resource exists
//   - status == active (IsRepostable for ForSale returns true only for active)
func (v *commerceResourceValidator) ValidateChatReference(
	ctx context.Context, tx db.Tx,
	resourceType ResourceType, resourceID, senderID, participantA, participantB uuid.UUID,
	roomType string,
) error {
	if resourceType != ResourceTypeForSale {
		return v.ValidateReference(ctx, tx, resourceType, resourceID)
	}
	fps, err := v.fpsGetter.GetByID(ctx, tx, resourceID)
	if err != nil {
		return ErrResourceNotFound
	}
	if fps.Status.IsRepostable() && fps.Visibility == forSaleEntity.ForSaleVisibilityPublic {
		return nil
	}
	if !EvaluateChatAudience(ChatAudienceInput{
		ViewerID: senderID, RoomType: roomType, ParticipantA: participantA, ParticipantB: participantB,
		SellerID: fps.SellerID, RecipientBuyerID: fps.RecipientBuyerID, Visibility: fps.Visibility,
	}) {
		return ErrResourceNotDisplayable
	}
	return nil
}

func (v *commerceResourceValidator) ValidatePublicReference(
	ctx context.Context, tx db.Tx, resourceType ResourceType, resourceID uuid.UUID,
) error {
	if resourceType != ResourceTypeForSale {
		return v.ValidateReference(ctx, tx, resourceType, resourceID)
	}
	fps, err := v.fpsGetter.GetByID(ctx, tx, resourceID)
	if err != nil {
		return ErrResourceNotFound
	}
	if !fps.Status.IsRepostable() || fps.Visibility != forSaleEntity.ForSaleVisibilityPublic {
		return ErrResourceNotDisplayable
	}
	return nil
}

func (v *commerceResourceValidator) validateForSale(
	ctx context.Context, tx db.Tx, fpsID uuid.UUID,
) error {
	fps, err := v.fpsGetter.GetByID(ctx, tx, fpsID)
	if err != nil {
		return ErrResourceNotFound
	}

	// ForSale: only active is valid for display/reference.
	// IsRepostable returns true only for active status.
	if !fps.Status.IsRepostable() {
		return ErrResourceNotDisplayable
	}

	return nil
}

// validateAuction checks:
//   - resource exists
//   - status in {scheduled, active} (IsRepostable for Auction)
func (v *commerceResourceValidator) validateAuction(
	ctx context.Context, tx db.Tx, auctionID uuid.UUID,
) error {
	auc, err := v.auctionGetter.GetByID(ctx, tx, auctionID)
	if err != nil {
		return ErrResourceNotFound
	}

	// Auction: scheduled or active is valid for display/reference.
	// IsRepostable returns true for scheduled and active.
	if !auc.Status.IsRepostable() {
		return ErrResourceNotDisplayable
	}

	return nil
}
