package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
	postdomainrepo "github.com/hishumi/backend/internal/social/post/repository"
	"github.com/hishumi/backend/pkg/db"
)

// ---------------------------------------------------------------------------
// Test doubles for canonical Mention occurrence persistence
// ---------------------------------------------------------------------------

// mentionTrackingRepo records the canonical occurrence set passed to the
// MentionRepository. It is the only Mention write authority in these tests.
type mentionTrackingRepo struct {
	calls map[uuid.UUID][]*entity.MentionOccurrence
}

func newMentionTrackingRepo() *mentionTrackingRepo {
	return &mentionTrackingRepo{}
}

func (r *mentionTrackingRepo) ReplaceForPost(
	_ context.Context,
	_ db.Tx,
	postID uuid.UUID,
	occurrences []*entity.MentionOccurrence,
) error {
	if r.calls == nil {
		r.calls = map[uuid.UUID][]*entity.MentionOccurrence{}
	}
	r.calls[postID] = append([]*entity.MentionOccurrence(nil), occurrences...)
	return nil
}

func (r *mentionTrackingRepo) ReplaceForComment(context.Context, db.Tx, uuid.UUID, []*entity.MentionOccurrence) error {
	return nil
}

func (r *mentionTrackingRepo) ListByPostID(context.Context, db.Tx, uuid.UUID) ([]*entity.MentionOccurrence, error) {
	return nil, nil
}

func (r *mentionTrackingRepo) ListProjectionsByPostIDs(context.Context, db.Tx, []uuid.UUID) ([]*entity.MentionProjection, error) {
	return nil, nil
}

func (r *mentionTrackingRepo) ListByCommentID(context.Context, db.Tx, uuid.UUID) ([]*entity.MentionOccurrence, error) {
	return nil, nil
}

func (r *mentionTrackingRepo) ListProjectionsByCommentIDs(context.Context, db.Tx, []uuid.UUID) ([]*entity.CommentMentionProjection, error) {
	return nil, nil
}

var _ postdomainrepo.MentionRepository = (*mentionTrackingRepo)(nil)

// newMentionTestService creates a PostService wired with the canonical Mention
// tracking repo.
func newMentionTestService() (*PostService, *mentionTrackingRepo) {
	repo := newMentionTrackingRepo()
	svc := &PostService{
		postRepo:             newCountingPostRepo(),
		accountStatusChecker: isActiveAccountChecker{},
		mentionRepo:          repo,
	}
	return svc, repo
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

// TestCreatePostWithResourceOccurrence_PersistsCanonicalMentions proves that
// every occurrence is persisted through the canonical Mention repository with
// its user ID and Unicode code point offsets preserved exactly.
func TestCreatePostWithResourceOccurrence_PersistsCanonicalMentions(t *testing.T) {
	svc, repo := newMentionTestService()

	callerID := uuid.New()
	mentionID1 := uuid.New()
	mentionID2 := uuid.New()

	post, err := svc.CreatePostWithResourceOccurrence(
		context.Background(),
		nil, // tx — validation is covered by the DB integration suite
		callerID,
		"Post with mentions",
		entity.VisibilityPublic,
		nil, // location label
		nil, // latitude
		nil, // longitude
		nil, // occurrence — no commerce reference
		nil, // tags
		[]MentionOccurrenceInput{
			{UserID: mentionID1, StartOffset: 0, EndOffset: 5},
			{UserID: mentionID2, StartOffset: 6, EndOffset: 11},
		},
	)

	if err != nil {
		t.Fatalf("CreatePostWithResourceOccurrence should succeed: %v", err)
	}
	if post == nil {
		t.Fatal("expected content to be created")
	}

	occurrences := repo.calls[post.ID]
	if len(occurrences) != 2 {
		t.Fatalf("expected 2 canonical occurrences, got %d", len(occurrences))
	}
	if occurrences[0].UserID != mentionID1 || occurrences[0].StartOffset != 0 || occurrences[0].EndOffset != 5 {
		t.Fatalf("first occurrence mismatch: %+v", occurrences[0])
	}
	if occurrences[1].UserID != mentionID2 || occurrences[1].StartOffset != 6 || occurrences[1].EndOffset != 11 {
		t.Fatalf("second occurrence mismatch: %+v", occurrences[1])
	}
}

// TestCreatePostWithResourceOccurrence_EmptyMentionsOk proves that creating
// content with no mentions does not call the Mention repository.
func TestCreatePostWithResourceOccurrence_EmptyMentionsOk(t *testing.T) {
	svc, repo := newMentionTestService()

	post, err := svc.CreatePostWithResourceOccurrence(
		context.Background(),
		nil,
		uuid.New(),
		"Post without mentions",
		entity.VisibilityPublic,
		nil, nil, nil,
		nil, // occurrence
		nil, // tags
		nil, // no mentions
	)

	if err != nil {
		t.Fatalf("should succeed: %v", err)
	}
	if post == nil {
		t.Fatal("expected content")
	}
	if len(repo.calls) != 0 {
		t.Fatalf("expected no mention calls, got %d", len(repo.calls))
	}
}

// TestCreatePostWithResourceOccurrence_RepeatedUserKeepsBothOccurrences proves
// that the same user mentioned at two different offsets is stored as two
// separate occurrences and is never collapsed by user-ID dedup.
func TestCreatePostWithResourceOccurrence_RepeatedUserKeepsBothOccurrences(t *testing.T) {
	svc, repo := newMentionTestService()

	mentionID := uuid.New()
	post, err := svc.CreatePostWithResourceOccurrence(
		context.Background(),
		nil,
		uuid.New(),
		"@user and @user",
		entity.VisibilityPublic,
		nil, nil, nil,
		nil,
		nil,
		[]MentionOccurrenceInput{
			{UserID: mentionID, StartOffset: 0, EndOffset: 5},
			{UserID: mentionID, StartOffset: 10, EndOffset: 15},
		},
	)
	if err != nil {
		t.Fatalf("should succeed: %v", err)
	}

	occurrences := repo.calls[post.ID]
	if len(occurrences) != 2 {
		t.Fatalf("expected both occurrences for the repeated user, got %d", len(occurrences))
	}
	if occurrences[0].StartOffset != 0 || occurrences[1].StartOffset != 10 {
		t.Fatalf("occurrence offsets were not preserved: %+v", occurrences)
	}
}
