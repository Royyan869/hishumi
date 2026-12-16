package entity

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// MentionOccurrence is one inline mention in a Post caption or Comment body.
//
// Exactly one of PostID or CommentID is set. StartOffset/EndOffset are
// Unicode code point offsets into the parent content (half-open range).
// The same user may be mentioned more than once in the same parent.
type MentionOccurrence struct {
	ID          uuid.UUID
	PostID      *uuid.UUID
	CommentID   *uuid.UUID
	UserID      uuid.UUID
	StartOffset int
	EndOffset   int
	CreatedAt   time.Time
}

// NewPostMentionOccurrence creates a mention occurrence owned by a Post.
func NewPostMentionOccurrence(postID, userID uuid.UUID, startOffset, endOffset int) *MentionOccurrence {
	parent := postID
	return &MentionOccurrence{
		ID:          uuid.New(),
		PostID:      &parent,
		UserID:      userID,
		StartOffset: startOffset,
		EndOffset:   endOffset,
		CreatedAt:   time.Now(),
	}
}

// NewCommentMentionOccurrence creates a mention occurrence owned by a Comment.
func NewCommentMentionOccurrence(commentID, userID uuid.UUID, startOffset, endOffset int) *MentionOccurrence {
	parent := commentID
	return &MentionOccurrence{
		ID:          uuid.New(),
		CommentID:   &parent,
		UserID:      userID,
		StartOffset: startOffset,
		EndOffset:   endOffset,
		CreatedAt:   time.Now(),
	}
}

// Validate enforces the mention occurrence invariant before persistence.
// Database constraints remain the final structural guard.
func (m *MentionOccurrence) Validate() error {
	if m == nil {
		return fmt.Errorf("mention occurrence is required")
	}
	if m.UserID == uuid.Nil {
		return fmt.Errorf("mention occurrence user_id is required")
	}

	postSet := m.PostID != nil && *m.PostID != uuid.Nil
	commentSet := m.CommentID != nil && *m.CommentID != uuid.Nil
	if postSet == commentSet {
		return fmt.Errorf("mention occurrence must have exactly one parent")
	}

	if m.StartOffset < 0 {
		return fmt.Errorf("mention occurrence start_offset must be non-negative")
	}
	if m.EndOffset <= m.StartOffset {
		return fmt.Errorf("mention occurrence end_offset must be greater than start_offset")
	}

	return nil
}

// IsPost reports whether the occurrence belongs to a Post.
func (m *MentionOccurrence) IsPost() bool {
	return m != nil && m.PostID != nil && *m.PostID != uuid.Nil
}

// IsComment reports whether the occurrence belongs to a Comment.
func (m *MentionOccurrence) IsComment() bool {
	return m != nil && m.CommentID != nil && *m.CommentID != uuid.Nil
}

// MentionProjection is the read projection for one Post mention occurrence.
// It keeps the occurrence identity (user_id + offsets) together with the
// public identity needed for rendering/navigation. Unavailable or suspended
// users remain in the projection; the lifecycle column carries the
// presentation policy.
type MentionProjection struct {
	PostID        uuid.UUID
	UserID        uuid.UUID
	StartOffset   int
	EndOffset     int
	Username      string
	AvatarURL     *string
	AccountStatus string
	UserDeleted   bool
}

// CommentMentionProjection is the read projection for one Comment mention
// occurrence. It keeps the occurrence identity (user_id + offsets) together
// with the public identity needed for rendering/navigation. Unavailable or
// suspended users remain in the projection; the lifecycle column carries the
// presentation policy.
type CommentMentionProjection struct {
	CommentID     uuid.UUID
	UserID        uuid.UUID
	StartOffset   int
	EndOffset     int
	Username      string
	AvatarURL     *string
	AccountStatus string
	UserDeleted   bool
}
