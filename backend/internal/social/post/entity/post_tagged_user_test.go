package entity

import (
	"testing"

	"github.com/google/uuid"
)

func TestPostTaggedUser_Validate(t *testing.T) {
	postID := uuid.New()
	userID := uuid.New()

	valid := NewPostTaggedUser(postID, userID, 0)
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid tagged user, got %v", err)
	}

	if err := (&PostTaggedUser{UserID: userID, Position: 0}).Validate(); err == nil {
		t.Fatal("expected missing post_id to fail")
	}
	if err := (&PostTaggedUser{PostID: postID, Position: 0}).Validate(); err == nil {
		t.Fatal("expected missing user_id to fail")
	}
	if err := NewPostTaggedUser(postID, userID, -1).Validate(); err == nil {
		t.Fatal("expected negative position to fail")
	}
}

func TestPost_LocationLabelIsRepresentable(t *testing.T) {
	label := "Jakarta Selatan, DKI Jakarta"
	post := &Post{LocationLabel: &label}

	if post.LocationLabel == nil || *post.LocationLabel != label {
		t.Fatal("post location label must round-trip through the entity")
	}
}
