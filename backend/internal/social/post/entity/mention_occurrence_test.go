package entity

import (
	"testing"

	"github.com/google/uuid"
)

func TestMentionOccurrence_Validate(t *testing.T) {
	postID := uuid.New()
	commentID := uuid.New()
	userID := uuid.New()

	t.Run("post occurrence is valid", func(t *testing.T) {
		occurrence := NewPostMentionOccurrence(postID, userID, 6, 11)
		if err := occurrence.Validate(); err != nil {
			t.Fatalf("expected valid post occurrence, got %v", err)
		}
		if !occurrence.IsPost() || occurrence.IsComment() {
			t.Fatal("expected occurrence to belong to a post only")
		}
	})

	t.Run("comment occurrence is valid", func(t *testing.T) {
		occurrence := NewCommentMentionOccurrence(commentID, userID, 0, 5)
		if err := occurrence.Validate(); err != nil {
			t.Fatalf("expected valid comment occurrence, got %v", err)
		}
		if !occurrence.IsComment() || occurrence.IsPost() {
			t.Fatal("expected occurrence to belong to a comment only")
		}
	})

	t.Run("exactly one parent is required", func(t *testing.T) {
		if err := (&MentionOccurrence{UserID: userID, StartOffset: 0, EndOffset: 1}).Validate(); err == nil {
			t.Fatal("expected missing parent to fail")
		}
		if err := (&MentionOccurrence{
			PostID:      &postID,
			CommentID:   &commentID,
			UserID:      userID,
			StartOffset: 0,
			EndOffset:   1,
		}).Validate(); err == nil {
			t.Fatal("expected two parents to fail")
		}
	})

	t.Run("user is required", func(t *testing.T) {
		if err := NewPostMentionOccurrence(postID, uuid.Nil, 0, 1).Validate(); err == nil {
			t.Fatal("expected nil user to fail")
		}
	})

	t.Run("offset range is valid", func(t *testing.T) {
		if err := NewPostMentionOccurrence(postID, userID, -1, 1).Validate(); err == nil {
			t.Fatal("expected negative start to fail")
		}
		if err := NewPostMentionOccurrence(postID, userID, 5, 5).Validate(); err == nil {
			t.Fatal("expected empty range to fail")
		}
		if err := NewPostMentionOccurrence(postID, userID, 6, 5).Validate(); err == nil {
			t.Fatal("expected reversed range to fail")
		}
	})
}
