package entity

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// PostTaggedUser is one independently persisted Tag People relation.
// Position is the zero-based selection order in the composer.
//
// Tag People is NOT Mention. This entity has no occurrence offsets and must
// never be stored in mention_occurrences.
type PostTaggedUser struct {
	PostID    uuid.UUID
	UserID    uuid.UUID
	Position  int
	CreatedAt time.Time
}

// MaxTaggedUsersPerPost is the canonical Tag People cap for one Post.
const MaxTaggedUsersPerPost = 50

// TaggedUserProjection is the read projection used by Post Detail, Feed
// previews, and the full tagged-people endpoint. Raw lifecycle truth is
// carried only for the application layer to coarsen; it never crosses the
// public wire boundary.
type TaggedUserProjection struct {
	PostID        uuid.UUID
	UserID        uuid.UUID
	Username      string
	AvatarURL     *string
	Position      int
	AccountStatus string
	UserDeleted   bool
	TotalCount    int
}

// NewPostTaggedUser creates a validated Tag People relation.
func NewPostTaggedUser(postID, userID uuid.UUID, position int) *PostTaggedUser {
	return &PostTaggedUser{
		PostID:    postID,
		UserID:    userID,
		Position:  position,
		CreatedAt: time.Now(),
	}
}

// Validate enforces the Tag People invariant before persistence.
func (t *PostTaggedUser) Validate() error {
	if t == nil {
		return fmt.Errorf("tagged user is required")
	}
	if t.PostID == uuid.Nil {
		return fmt.Errorf("tagged user post_id is required")
	}
	if t.UserID == uuid.Nil {
		return fmt.Errorf("tagged user user_id is required")
	}
	if t.Position < 0 {
		return fmt.Errorf("tagged user position must be non-negative")
	}
	return nil
}
