package entity

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// ErrForSalePublishConflict is the canonical sentinel for a rejected
// private → public transition. It means the listing is not in the publishable
// private state (already public, invalid visibility, or no recipient). It lets
// the application layer and the HTTP adapter distinguish a deterministic state
// conflict (409) from a storage failure (5xx) without matching error text.
var ErrForSalePublishConflict = errors.New("for sale publish conflict: listing is not a private listing with a recipient")

// ForSaleVisibility represents the visibility of a for_sale.
//
// Visibility is an INDEPENDENT dimension: it is not derived from lifecycle
// status (active/sold/withdrawn) and it is not derived from published_at.
//
// Canonical transition (one way only):
//
//	private → public   (ForSale.Publish, seller-owned, recipient cleared)
//	public  → private  FORBIDDEN
//
// A listing is created either private (buyer-targeted; exactly one recipient)
// or public (ordinary market listing). A private listing may later be
// published through the canonical Publish application path.
type ForSaleVisibility string

const (
	// ForSaleVisibilityPublic is visible to all users.
	ForSaleVisibilityPublic ForSaleVisibility = "public"
	// ForSaleVisibilityPrivate is addressed to exactly one recipient buyer.
	// It has no public discovery exposure until it is published.
	ForSaleVisibilityPrivate ForSaleVisibility = "private"
)

// IsValid checks if the visibility is valid.
func (v ForSaleVisibility) IsValid() bool {
	switch v {
	case ForSaleVisibilityPublic, ForSaleVisibilityPrivate:
		return true
	default:
		return false
	}
}

// String returns the string representation of the visibility.
func (v ForSaleVisibility) String() string {
	return string(v)
}

// ValidateRecipient enforces visibility/recipient pairing.
func (v ForSaleVisibility) ValidateRecipient(recipientBuyerID *uuid.UUID) error {
	switch v {
	case ForSaleVisibilityPrivate:
		if recipientBuyerID == nil || *recipientBuyerID == uuid.Nil {
			return fmt.Errorf("private For Sale requires recipient buyer")
		}
	case ForSaleVisibilityPublic:
		if recipientBuyerID != nil {
			return fmt.Errorf("public For Sale cannot have recipient buyer")
		}
	default:
		return fmt.Errorf("invalid For Sale visibility: %q", v)
	}
	return nil
}

// CanPublish reports whether a private listing may become public.
func (v ForSaleVisibility) CanPublish() bool {
	return v == ForSaleVisibilityPrivate
}
