package entity

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// PostResourceOccurrenceOperation discriminates share_to_feed from
// direct_commerce_insert_post.
type PostResourceOccurrenceOperation string

const (
	PostResourceOccurrenceOperationShareToFeed              PostResourceOccurrenceOperation = "share_to_feed"
	PostResourceOccurrenceOperationDirectCommerceInsertPost PostResourceOccurrenceOperation = "direct_commerce_insert_post"
)

// IsValid reports whether the operation is canonical.
func (o PostResourceOccurrenceOperation) IsValid() bool {
	switch o {
	case PostResourceOccurrenceOperationShareToFeed,
		PostResourceOccurrenceOperationDirectCommerceInsertPost:
		return true
	default:
		return false
	}
}

// PostResourceOccurrenceResourceType identifies the canonical source
// resource domain.
type PostResourceOccurrenceResourceType string

const (
	PostResourceOccurrenceResourceTypeProfile PostResourceOccurrenceResourceType = "profile"
	PostResourceOccurrenceResourceTypePost    PostResourceOccurrenceResourceType = "post"
	PostResourceOccurrenceResourceTypeForSale PostResourceOccurrenceResourceType = "for_sale"
	PostResourceOccurrenceResourceTypeAuction PostResourceOccurrenceResourceType = "auction"
)

// ResourceType is the canonical commerce/content resource type alias used by
// newer comment-security tests and commerce-facing call sites.
type ResourceType = PostResourceOccurrenceResourceType

const (
	ResourceTypeProfile = PostResourceOccurrenceResourceTypeProfile
	ResourceTypePost    = PostResourceOccurrenceResourceTypePost
	ResourceTypeForSale = PostResourceOccurrenceResourceTypeForSale
	ResourceTypeAuction = PostResourceOccurrenceResourceTypeAuction
)

// IsValid reports whether the resource type is canonical.
func (t PostResourceOccurrenceResourceType) IsValid() bool {
	switch t {
	case PostResourceOccurrenceResourceTypeProfile,
		PostResourceOccurrenceResourceTypePost,
		PostResourceOccurrenceResourceTypeForSale,
		PostResourceOccurrenceResourceTypeAuction:
		return true
	default:
		return false
	}
}

// CanDirectCommerceInsert reports whether the resource type is allowed for
// direct_commerce_insert_post.
func (t PostResourceOccurrenceResourceType) CanDirectCommerceInsert() bool {
	return t == PostResourceOccurrenceResourceTypeForSale ||
		t == PostResourceOccurrenceResourceTypeAuction
}

// PostResourceOccurrenceIdentity is the client-submitted wire identity for a
// content resource occurrence.
type PostResourceOccurrenceIdentity struct {
	Operation    PostResourceOccurrenceOperation    `json:"operation"`
	ResourceType PostResourceOccurrenceResourceType `json:"resource_type"`
	ResourceID   uuid.UUID                          `json:"resource_id"`
}

// PostResourceOccurrence is the persisted canonical resource occurrence
// attached to a content row.
//
// STRICT RULES:
// - Immutable after creation
// - Exactly one source FK is non-null
// - Actor derives from the authenticated caller
// - No client preview/snapshot authority
type PostResourceOccurrence struct {
	PostID          uuid.UUID
	ActorID         uuid.UUID
	Operation       PostResourceOccurrenceOperation
	ProfileSourceID *uuid.UUID
	PostSourceID    *uuid.UUID
	ForSaleSourceID *uuid.UUID
	AuctionSourceID *uuid.UUID
	CreatedAt       time.Time
}

// SourceID returns the non-nil source FK.
func (o *PostResourceOccurrence) SourceID() uuid.UUID {
	switch {
	case o.ProfileSourceID != nil:
		return *o.ProfileSourceID
	case o.PostSourceID != nil:
		return *o.PostSourceID
	case o.ForSaleSourceID != nil:
		return *o.ForSaleSourceID
	case o.AuctionSourceID != nil:
		return *o.AuctionSourceID
	default:
		return uuid.Nil
	}
}

// ResourceType derives the resource type from the non-null FK.
func (o *PostResourceOccurrence) ResourceType() PostResourceOccurrenceResourceType {
	switch {
	case o.ProfileSourceID != nil:
		return PostResourceOccurrenceResourceTypeProfile
	case o.PostSourceID != nil:
		return PostResourceOccurrenceResourceTypePost
	case o.ForSaleSourceID != nil:
		return PostResourceOccurrenceResourceTypeForSale
	case o.AuctionSourceID != nil:
		return PostResourceOccurrenceResourceTypeAuction
	default:
		return ""
	}
}

// NewPostResourceOccurrence creates a new immutable occurrence row model.
func NewPostResourceOccurrence(
	postID uuid.UUID,
	actorID uuid.UUID,
	identity *PostResourceOccurrenceIdentity,
) *PostResourceOccurrence {
	occurrence := &PostResourceOccurrence{
		PostID:    postID,
		ActorID:   actorID,
		Operation: identity.Operation,
		CreatedAt: time.Now(),
	}

	switch identity.ResourceType {
	case PostResourceOccurrenceResourceTypeProfile:
		occurrence.ProfileSourceID = &identity.ResourceID
	case PostResourceOccurrenceResourceTypePost:
		occurrence.PostSourceID = &identity.ResourceID
	case PostResourceOccurrenceResourceTypeForSale:
		occurrence.ForSaleSourceID = &identity.ResourceID
	case PostResourceOccurrenceResourceTypeAuction:
		occurrence.AuctionSourceID = &identity.ResourceID
	default:
		panic(fmt.Sprintf("unsupported content resource type: %s", identity.ResourceType))
	}

	return occurrence
}
