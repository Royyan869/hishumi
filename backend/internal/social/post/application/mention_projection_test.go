package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	postdomainrepo "github.com/hishumi/backend/internal/social/post/repository"
	"github.com/hishumi/backend/pkg/db"
)

type mentionProjectionRepoStub struct {
	postdomainrepo.MentionRepository
	rows []*postentity.MentionProjection
}

func (s *mentionProjectionRepoStub) ListProjectionsByPostIDs(context.Context, db.Tx, []uuid.UUID) ([]*postentity.MentionProjection, error) {
	return s.rows, nil
}

type commentMentionProjectionRepoStub struct {
	postdomainrepo.MentionRepository
	rows []*postentity.CommentMentionProjection
}

func (s *commentMentionProjectionRepoStub) ListProjectionsByCommentIDs(context.Context, db.Tx, []uuid.UUID) ([]*postentity.CommentMentionProjection, error) {
	return s.rows, nil
}

func TestLoadCommentMentionOccurrenceViews_PreservesOccurrencesAndLifecycle(t *testing.T) {
	commentID := uuid.New()
	userA := uuid.New()
	userB := uuid.New()
	avatarURL := "https://cdn.example.test/a.jpg"

	repo := &commentMentionProjectionRepoStub{rows: []*postentity.CommentMentionProjection{
		{CommentID: commentID, UserID: userA, StartOffset: 0, EndOffset: 5, Username: "alice", AvatarURL: &avatarURL, AccountStatus: "active"},
		{CommentID: commentID, UserID: userA, StartOffset: 6, EndOffset: 11, Username: "alice", AvatarURL: &avatarURL, AccountStatus: "active"},
		{CommentID: commentID, UserID: userB, StartOffset: 12, EndOffset: 17, Username: "bob", AvatarURL: &avatarURL, AccountStatus: "banned"},
	}}

	views, err := LoadCommentMentionOccurrenceViews(context.Background(), nil, repo, []uuid.UUID{commentID})
	if err != nil {
		t.Fatalf("LoadCommentMentionOccurrenceViews: %v", err)
	}
	occurrences := views[commentID]
	if len(occurrences) != 3 {
		t.Fatalf("expected every occurrence, got %d", len(occurrences))
	}
	if occurrences[1].User.ID != userA || occurrences[1].StartOffset != 6 {
		t.Fatalf("repeated user occurrence was not preserved: %+v", occurrences[1])
	}
	if occurrences[2].User.ID != userB || occurrences[2].User.Lifecycle == nil || *occurrences[2].User.Lifecycle != "unavailable" {
		t.Fatalf("suspended user must remain with unavailable lifecycle: %+v", occurrences[2].User)
	}
	if occurrences[2].User.AvatarURL != nil {
		t.Fatalf("unavailable user avatar must be suppressed: %+v", occurrences[2].User)
	}
	if occurrences[0].User.AvatarURL == nil {
		t.Fatalf("active user avatar must be preserved: %+v", occurrences[0].User)
	}
}

func TestLoadMentionOccurrenceViews_PreservesOccurrencesAndLifecycle(t *testing.T) {
	postID := uuid.New()
	userA := uuid.New()
	userB := uuid.New()
	avatarURL := "https://cdn.example.test/a.jpg"

	repo := &mentionProjectionRepoStub{rows: []*postentity.MentionProjection{
		{PostID: postID, UserID: userA, StartOffset: 0, EndOffset: 5, Username: "alice", AvatarURL: &avatarURL, AccountStatus: "active"},
		{PostID: postID, UserID: userA, StartOffset: 6, EndOffset: 11, Username: "alice", AvatarURL: &avatarURL, AccountStatus: "active"},
		{PostID: postID, UserID: userB, StartOffset: 12, EndOffset: 17, Username: "bob", AvatarURL: &avatarURL, AccountStatus: "suspended"},
	}}

	views, err := LoadMentionOccurrenceViews(context.Background(), nil, repo, []uuid.UUID{postID})
	if err != nil {
		t.Fatalf("LoadMentionOccurrenceViews: %v", err)
	}
	occurrences := views[postID]
	if len(occurrences) != 3 {
		t.Fatalf("expected every occurrence, got %d", len(occurrences))
	}
	if occurrences[0].User.ID != userA || occurrences[0].StartOffset != 0 || occurrences[0].EndOffset != 5 {
		t.Fatalf("first occurrence mismatch: %+v", occurrences[0])
	}
	if occurrences[1].User.ID != userA || occurrences[1].StartOffset != 6 || occurrences[1].EndOffset != 11 {
		t.Fatalf("repeated user occurrence was not preserved: %+v", occurrences[1])
	}
	if occurrences[2].User.ID != userB || occurrences[2].StartOffset != 12 {
		t.Fatalf("second user occurrence mismatch: %+v", occurrences[2])
	}
	if occurrences[2].User.Lifecycle == nil || *occurrences[2].User.Lifecycle != "unavailable" {
		t.Fatalf("suspended user must remain with unavailable lifecycle: %+v", occurrences[2].User)
	}
	if occurrences[2].User.AvatarURL != nil {
		t.Fatalf("unavailable user avatar must be suppressed: %+v", occurrences[2].User)
	}
	if occurrences[0].User.AvatarURL == nil {
		t.Fatalf("active user avatar must be preserved: %+v", occurrences[0].User)
	}
}
