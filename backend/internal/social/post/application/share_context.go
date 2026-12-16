package application

import (
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
)

// ShareAttributionContext is the canonical backend attribution context.
// It is backend-only and does not alter the public wire shape.
type ShareAttributionContext struct {
	ActorID          uuid.UUID
	TargetOwnerID    *uuid.UUID
	OriginalAuthorID *uuid.UUID
	DisplayName      string
	Username         string
	SellerFarmName   string
	LifecycleState   string
	VisibilityState  string
}

// ShareSnapshotContext is the canonical backend snapshot context.
// It remains available for projection code that needs a zero-value snapshot.
type ShareSnapshotContext struct {
	TargetType entity.ShareTargetType
	TargetID   string

	Title    string
	Subtitle string
	Image    string

	Availability bool
	Lifecycle    string

	OwnerID             *uuid.UUID
	OwnerDisplayName    string
	OwnerUsername       string
	OwnerSellerFarmName string
	OwnerLifecycleState string

	PriceSummary string
	BidSummary   string

	IsSold    bool
	IsClosed  bool
	IsDeleted bool
}

// BuildPostAttributionContext derives the backend-only attribution context
// from the persisted content row.
func BuildPostAttributionContext(post *entity.Post) ShareAttributionContext {
	if post == nil {
		return ShareAttributionContext{}
	}

	ctx := ShareAttributionContext{
		ActorID:         post.AuthorID,
		LifecycleState:  post.Status.PublicLifecycle(),
		VisibilityState: "public",
	}

	if post.IsHidden {
		ctx.VisibilityState = "private"
	}

	if post.IsRepost() && post.OriginalAuthorID != nil {
		original := *post.OriginalAuthorID
		ctx.OriginalAuthorID = &original
		ctx.TargetOwnerID = &original
	}

	return ctx
}
