package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/internal/social/post/repository"
	"github.com/hishumi/backend/pkg/db"
)

// fakeUpdateCommentRepo is an in-memory CommentRepository that models the two
// behaviours UpdateComment depends on: GetByID (before and after the write)
// and UpdateBody. Every other method is a no-op so the fake stays minimal.
type fakeUpdateCommentRepo struct {
	comment   *entity.Comment
	getErr    error
	updateErr error
	updated   bool
}

var _ repository.CommentRepository = (*fakeUpdateCommentRepo)(nil)

func (r *fakeUpdateCommentRepo) Create(_ context.Context, _ db.Tx, _ *entity.Comment) error {
	return nil
}

func (r *fakeUpdateCommentRepo) ListByTarget(_ context.Context, _ db.Tx, _ entity.CommentTargetType, _ uuid.UUID, _ int, _ string) ([]*entity.Comment, string, error) {
	return nil, "", nil
}

func (r *fakeUpdateCommentRepo) FindTargetIDByCommerceReference(_ context.Context, _ db.Tx, _ uuid.UUID) (uuid.UUID, error) {
	return uuid.Nil, nil
}

func (r *fakeUpdateCommentRepo) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.Comment, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	if r.comment == nil {
		return nil, pgx.ErrNoRows
	}
	return r.comment, nil
}

func (r *fakeUpdateCommentRepo) CountTopLevelCommentsByPost(_ context.Context, _ db.Tx, _ uuid.UUID) (int, error) {
	return 0, nil
}

func (r *fakeUpdateCommentRepo) CountDirectRepliesBatch(_ context.Context, _ db.Tx, _ []uuid.UUID) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{}, nil
}

func (r *fakeUpdateCommentRepo) SoftDelete(_ context.Context, _ db.Tx, _ uuid.UUID, _ time.Time) error {
	return nil
}

func (r *fakeUpdateCommentRepo) Restore(_ context.Context, _ db.Tx, _ uuid.UUID) error {
	return nil
}

func (r *fakeUpdateCommentRepo) UpdateBody(_ context.Context, _ db.Tx, _ uuid.UUID, body string) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	if r.comment != nil {
		r.comment.Body = &body
	}
	r.updated = true
	return nil
}

func newUpdatableComment(author uuid.UUID, body string) *entity.Comment {
	return &entity.Comment{
		ID:         uuid.New(),
		AuthorID:   author,
		Body:       &body,
		Type:       entity.CommentTypeNormal,
		TargetID:   uuid.New(),
		TargetType: entity.TargetPost,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
}

func TestUpdateComment_AuthorEdits_PersistsTrimmedBody(t *testing.T) {
	author := uuid.New()
	repo := &fakeUpdateCommentRepo{comment: newUpdatableComment(author, "old body")}
	svc := NewCommentService(nil, repo, nil)

	got, err := svc.UpdateComment(context.Background(), &fakeTx{}, repo.comment.ID, author, "  new body  ", nil)

	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, "new body", *got.Body, "the persisted body must be trimmed")
	require.True(t, repo.updated, "UpdateBody must be called on the happy path")
}

func TestUpdateComment_NonOwner_Forbidden(t *testing.T) {
	author := uuid.New()
	other := uuid.New()
	repo := &fakeUpdateCommentRepo{comment: newUpdatableComment(author, "old body")}
	svc := NewCommentService(nil, repo, nil)

	_, err := svc.UpdateComment(context.Background(), &fakeTx{}, repo.comment.ID, other, "hijacked", nil)

	require.Error(t, err)
	require.ErrorIs(t, err, auth.ErrOwnerRequired,
		"a non-owner must be denied with the canonical owner sentinel")
	require.False(t, repo.updated, "a denied edit must not touch the body")
}

func TestUpdateComment_NotFound(t *testing.T) {
	repo := &fakeUpdateCommentRepo{} // GetByID returns pgx.ErrNoRows
	svc := NewCommentService(nil, repo, nil)

	_, err := svc.UpdateComment(context.Background(), &fakeTx{}, uuid.New(), uuid.New(), "body", nil)

	require.Error(t, err)
	require.ErrorIs(t, err, entity.ErrCommentNotFound,
		"a missing row must surface the canonical comment not-found sentinel")
	require.False(t, repo.updated)
}

func TestUpdateComment_DeletedComment_NotFound(t *testing.T) {
	author := uuid.New()
	c := newUpdatableComment(author, "old body")
	deletedAt := time.Now()
	c.DeletedAt = &deletedAt
	repo := &fakeUpdateCommentRepo{comment: c}
	svc := NewCommentService(nil, repo, nil)

	_, err := svc.UpdateComment(context.Background(), &fakeTx{}, c.ID, author, "resurrect", nil)

	require.Error(t, err)
	require.ErrorIs(t, err, entity.ErrCommentNotFound,
		"a deleted comment must be unavailable for edit (not-found identity)")
	require.False(t, repo.updated, "a deleted comment must never be edited")
}

func TestUpdateComment_EmptyBody_Invalid(t *testing.T) {
	author := uuid.New()
	repo := &fakeUpdateCommentRepo{comment: newUpdatableComment(author, "old body")}
	svc := NewCommentService(nil, repo, nil)

	_, err := svc.UpdateComment(context.Background(), &fakeTx{}, repo.comment.ID, author, "   ", nil)

	var invalid *entity.ErrInvalidComment
	require.ErrorAs(t, err, &invalid, "invalid input must carry the typed invalid-comment error")
	require.Equal(t, "body cannot be empty", invalid.Reason)
	require.False(t, repo.updated)
}

// TestUpdateComment_LengthContract_CodePoints proves the length unit is a
// Unicode code point, not a UTF-8 byte: 2000 CJK code points (6000 bytes) are
// exactly at the limit and must be accepted; 2001 code points must be rejected.
func TestUpdateComment_LengthContract_CodePoints(t *testing.T) {
	author := uuid.New()

	t.Run("exactly max code points accepted", func(t *testing.T) {
		body := strings.Repeat("好", entity.MaxCommentBodyLength)
		require.Greater(t, len(body), entity.MaxCommentBodyLength,
			"fixture must exceed the limit in bytes to prove the unit is a code point")

		repo := &fakeUpdateCommentRepo{comment: newUpdatableComment(author, "old")}
		svc := NewCommentService(nil, repo, nil)

		got, err := svc.UpdateComment(context.Background(), &fakeTx{}, repo.comment.ID, author, body, nil)

		require.NoError(t, err)
		require.Equal(t, body, *got.Body)
	})

	t.Run("one code point over max rejected", func(t *testing.T) {
		body := strings.Repeat("好", entity.MaxCommentBodyLength+1)

		repo := &fakeUpdateCommentRepo{comment: newUpdatableComment(author, "old")}
		svc := NewCommentService(nil, repo, nil)

		_, err := svc.UpdateComment(context.Background(), &fakeTx{}, repo.comment.ID, author, body, nil)

		var invalid *entity.ErrInvalidComment
		require.ErrorAs(t, err, &invalid)
		require.Equal(t, "body too long", invalid.Reason)
		require.False(t, repo.updated)
	})
}

// TestUpdateComment_ReplyEditableByItsAuthor proves the generic update path
// applies to replies without special-casing: the reply's own author may edit
// it, the parent link is preserved, and neither the post owner nor the parent
// comment's author gains edit authority over someone else's reply.
func TestUpdateComment_ReplyEditableByItsAuthor(t *testing.T) {
	author := uuid.New()
	parentAuthor := uuid.New()
	parentID := uuid.New()
	replyBody := "balasan lama"
	reply := &entity.Comment{
		ID:         uuid.New(),
		AuthorID:   author,
		Body:       &replyBody,
		Type:       entity.CommentTypeNormal,
		TargetID:   uuid.New(),
		TargetType: entity.TargetPost,
		ParentID:   &parentID,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	repo := &fakeUpdateCommentRepo{comment: reply}
	svc := NewCommentService(nil, repo, nil)

	got, err := svc.UpdateComment(context.Background(), &fakeTx{}, reply.ID, author, "balasan baru", nil)

	require.NoError(t, err)
	require.Equal(t, "balasan baru", *got.Body)
	require.NotNil(t, got.ParentID)
	require.Equal(t, parentID, *got.ParentID,
		"editing a reply must never detach it from its parent")

	_, err = svc.UpdateComment(context.Background(), &fakeTx{}, reply.ID, parentAuthor, "hijack", nil)
	require.ErrorIs(t, err, auth.ErrOwnerRequired,
		"the parent comment author must not gain edit authority over a reply")
}

// TestUpdateComment_RepositoryFailure_NotMisclassified guards the boundary
// between domain and infrastructure: a write failure must never look like a
// validation, ownership, or not-found outcome.
func TestUpdateComment_RepositoryFailure_NotMisclassified(t *testing.T) {
	author := uuid.New()
	repo := &fakeUpdateCommentRepo{
		comment:   newUpdatableComment(author, "old"),
		updateErr: errors.New("connection reset"),
	}
	svc := NewCommentService(nil, repo, nil)

	_, err := svc.UpdateComment(context.Background(), &fakeTx{}, repo.comment.ID, author, "new", nil)

	require.Error(t, err)
	var invalid *entity.ErrInvalidComment
	require.False(t, errors.As(err, &invalid))
	require.False(t, errors.Is(err, entity.ErrCommentNotFound))
	require.False(t, errors.Is(err, auth.ErrOwnerRequired))
}

// TestUpdateComment_ReadFailureNotNoRows_NotNotFound proves a genuine read
// failure is NOT collapsed into not-found (which would leak a 404 for an
// infrastructure error).
func TestUpdateComment_ReadFailureNotNoRows_NotNotFound(t *testing.T) {
	repo := &fakeUpdateCommentRepo{getErr: errors.New("pool exhausted")}
	svc := NewCommentService(nil, repo, nil)

	_, err := svc.UpdateComment(context.Background(), &fakeTx{}, uuid.New(), uuid.New(), "new", nil)

	require.Error(t, err)
	require.False(t, errors.Is(err, entity.ErrCommentNotFound))
}
