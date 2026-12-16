// DOMAIN: SOCIAL
// NOTE: Post engagement through likes

package entity

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// TargetType represents the type of entity that can be liked.
//
// - post: Social Post
// - comment: Comments on a Post
type TargetType string

const (
	TargetTypePost    TargetType = "post"
	TargetTypeComment TargetType = "comment"
)

// Like represents a like on a Post by a user.
// Likes are immutable - once created, they cannot be modified.
// To remove a like, delete the record.
type Like struct {
	PostID    uuid.UUID
	UserID    uuid.UUID
	CreatedAt time.Time
}

// ErrTargetNotFound is returned when target doesn't exist.
type ErrTargetNotFound struct {
	TargetID   uuid.UUID
	TargetType TargetType
}

func (e *ErrTargetNotFound) Error() string {
	return fmt.Sprintf("target not found: target_type=%s, target_id=%s", e.TargetType, e.TargetID)
}

// ErrPostNotFound is returned when a Post doesn't exist.
type ErrPostNotFound struct {
	PostID uuid.UUID
}

func (e *ErrPostNotFound) Error() string {
	return fmt.Sprintf("post not found: post_id=%s", e.PostID)
}

// ErrPostDeleted is returned when trying to like a deleted Post.
type ErrPostDeleted struct {
	PostID uuid.UUID
}

func (e *ErrPostDeleted) Error() string {
	return fmt.Sprintf("post is deleted: post_id=%s", e.PostID)
}

// ErrInvalidTargetType is returned when an invalid target type is provided.
type ErrInvalidTargetType struct {
	TargetType TargetType
}

func (e *ErrInvalidTargetType) Error() string {
	return fmt.Sprintf("invalid target type: %s", e.TargetType)
}

// ErrLikeStatsInaccessible is returned when like stats are requested for a
// target that is not visible to the viewer (deleted/hidden post, blocked
// relationship, or nonexistent target). It lets the handler answer 404 without
// leaking engagement metadata.
var ErrLikeStatsInaccessible = fmt.Errorf("like stats not accessible")

// IsValidTargetType checks if a target type is valid for likes.
// Valid types: post, comment
func IsValidTargetType(t TargetType) bool {
	switch t {
	case TargetTypePost, TargetTypeComment:
		return true
	default:
		return false
	}
}
