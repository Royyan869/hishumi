// DOMAIN: SOCIAL
// NOTE: User-generated content.

package entity

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// DeletionSource identifies who caused a soft-deletion.
//
// It is the provenance authority that keeps owner Trash separate from
// moderation takedowns: only DeletionSourceUser rows may be listed in a
// user's Trash or restored by that user.
type DeletionSource string

const (
	// DeletionSourceUser means the Post author deleted the Post into Trash.
	DeletionSourceUser DeletionSource = "user"

	// DeletionSourceModeration means a governance/moderation enforcement
	// removed the Post. It is not user-restorable.
	DeletionSourceModeration DeletionSource = "moderation"
)

// TrashRetention is how long an owner-deleted Post remains restorable.
// Expiry is derived from DeletedAt at read/enforcement time; there is no
// stored deadline column.
const TrashRetention = 30 * 24 * time.Hour

var (
	// ErrPostNotDeleted is returned when a restore/permanent-delete is
	// attempted on a Post that is not in the deleted state.
	ErrPostNotDeleted = errors.New("content is not in trash")

	// ErrPostDeletedByModeration is returned when a user attempts to
	// restore or permanently delete a moderation-removed Post through the
	// owner Trash surface.
	ErrPostDeletedByModeration = errors.New("content was deleted by moderation")

	// ErrTrashRetentionExpired is returned when the 30-day restore window has
	// elapsed.
	ErrTrashRetentionExpired = errors.New("content trash retention period has expired")
)

// Post represents user-generated content.
type Post struct {
	ID         uuid.UUID
	AuthorID   uuid.UUID
	Status     Status
	Visibility Visibility
	Caption    *string
	// LocationLabel is the post's OWN place — the place name the author typed
	// or picked. It is never the author's profile address, and it is the ONE
	// display authority for a post location.
	LocationLabel *string
	// Latitude/Longitude are the OPTIONAL map pin the author attached to the
	// post's own place. They are never the author's profile address, and a pin
	// is always a pair (both set or both nil — posts_location_pair_check).
	Latitude  *float64
	Longitude *float64
	IsHidden         bool
	OriginalAuthorID *uuid.UUID
	Tags             []string // Hashtags from post_hashtags; nil when not loaded
	CreatedAt        time.Time
	UpdatedAt        time.Time
	DeletedAt        *time.Time
	DeletionSource   DeletionSource
}

// InvalidTransitionError is returned when attempting an invalid state transition.
type InvalidTransitionError struct {
	CurrentStatus Status
	TargetStatus  Status
}

func (e *InvalidTransitionError) Error() string {
	return fmt.Sprintf("invalid content status transition: %s -> %s",
		e.CurrentStatus, e.TargetStatus)
}

// PostNotActiveError is returned when attempting operation on non-active content.
type PostNotActiveError struct {
	Status Status
}

func (e *PostNotActiveError) Error() string {
	return fmt.Sprintf("content not active: current status=%s", e.Status)
}

// AlreadyDeletedError is returned when attempting to modify deleted content.
type AlreadyDeletedError struct {
	PostID uuid.UUID
}

func (e *AlreadyDeletedError) Error() string {
	return fmt.Sprintf("post is already deleted: post_id=%s", e.PostID)
}

// NewPost creates a new active content with caption.
func NewPost(authorID uuid.UUID, caption string) *Post {
	now := time.Now()
	return &Post{
		ID:         uuid.New(),
		AuthorID:   authorID,
		Status:     StatusActive,
		Visibility: VisibilityPublic,
		Caption:    &caption,
		IsHidden:   false,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}

// DeleteByUser transitions content to the owner-deleted (Trash) state.
func (c *Post) DeleteByUser() error {
	return c.deleteWithSource(DeletionSourceUser)
}

// DeleteForModeration transitions content to the moderation-deleted state.
// A moderation deletion is never restorable through the owner Trash surface.
func (c *Post) DeleteForModeration() error {
	return c.deleteWithSource(DeletionSourceModeration)
}

func (c *Post) deleteWithSource(source DeletionSource) error {
	// Guard: Already deleted? Idempotent, but moderation authority always
	// wins: a moderation action on an owner-deleted Post must make it
	// non-restorable by the owner.
	if c.Status == StatusDeleted {
		if c.DeletionSource == "" {
			c.DeletionSource = source
			c.UpdatedAt = time.Now()
		} else if source == DeletionSourceModeration && c.DeletionSource != DeletionSourceModeration {
			c.DeletionSource = DeletionSourceModeration
			c.UpdatedAt = time.Now()
		}
		return nil
	}

	// Validate state transition
	if !CanTransition(c.Status, StatusDeleted) {
		return &InvalidTransitionError{
			CurrentStatus: c.Status,
			TargetStatus:  StatusDeleted,
		}
	}

	now := time.Now()
	c.Status = StatusDeleted
	c.DeletedAt = &now
	c.DeletionSource = source
	c.UpdatedAt = now
	return nil
}

// Restore returns an owner-deleted Post to the active state.
//
// ENFORCES:
//   - only content in Trash is restorable;
//   - only owner deletions are restorable (moderation takedowns never are);
//   - the 30-day retention window is still open.
func (c *Post) Restore(now time.Time) error {
	if c.Status != StatusDeleted || c.DeletedAt == nil {
		return ErrPostNotDeleted
	}
	if c.DeletionSource != DeletionSourceUser {
		return ErrPostDeletedByModeration
	}
	if now.After(c.DeletedAt.Add(TrashRetention)) {
		return ErrTrashRetentionExpired
	}
	if !CanTransition(c.Status, StatusActive) {
		return &InvalidTransitionError{
			CurrentStatus: c.Status,
			TargetStatus:  StatusActive,
		}
	}

	c.Status = StatusActive
	c.DeletedAt = nil
	c.DeletionSource = ""
	c.UpdatedAt = now
	return nil
}

// Hide marks content as hidden without changing status.
func (c *Post) Hide() error {
	// Guard: Cannot modify deleted content
	if c.Status == StatusDeleted {
		return &AlreadyDeletedError{PostID: c.ID}
	}

	if c.IsHidden {
		return nil // Idempotent - already hidden
	}

	c.IsHidden = true
	c.UpdatedAt = time.Now()
	return nil
}

// Unhide marks content as visible without changing status.
func (c *Post) Unhide() error {
	// Guard: Cannot modify deleted content
	if c.Status == StatusDeleted {
		return &AlreadyDeletedError{PostID: c.ID}
	}

	if !c.IsHidden {
		return nil // Idempotent - already visible
	}

	c.IsHidden = false
	c.UpdatedAt = time.Now()
	return nil
}

// IsVisible returns true if content is visible (not hidden and not deleted).
func (c *Post) IsVisible() bool {
	return !c.IsHidden && c.Status != StatusDeleted
}

// ============================================================================
// SHARE CONTRACT V1: Repost Methods
// ============================================================================

// IsRepost returns true if this content is a repost of another content.
func (c *Post) IsRepost() bool {
	return c.OriginalAuthorID != nil
}

// GetOriginalAuthorID returns the original author ID if this is a repost, nil otherwise.
func (c *Post) GetOriginalAuthorID() *uuid.UUID {
	return c.OriginalAuthorID
}
