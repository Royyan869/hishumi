package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/social/post/entity"
)

// fakeContentRepo captures created/updated content for moderation independence tests.
type fakePostRepo struct {
	stored map[uuid.UUID]*entity.Post
}

func newFakePostRepo() *fakePostRepo {
	return &fakePostRepo{stored: map[uuid.UUID]*entity.Post{}}
}
func (r *fakePostRepo) Create(_ context.Context, _ interface{}, c *entity.Post) error {
	r.stored[c.ID] = c
	return nil
}
func (r *fakePostRepo) GetByID(_ context.Context, _ interface{}, id uuid.UUID) (*entity.Post, error) {
	if c, ok := r.stored[id]; ok {
		return c, nil
	}
	return nil, errNotFound(id.String())
}
func (r *fakePostRepo) GetForUpdate(_ context.Context, _ interface{}, id uuid.UUID) (*entity.Post, error) {
	return r.GetByID(context.Background(), nil, id)
}
func (r *fakePostRepo) Update(_ context.Context, _ interface{}, c *entity.Post) error {
	r.stored[c.ID] = c
	return nil
}
func (r *fakePostRepo) ListByAuthor(_ context.Context, _ interface{}, _ uuid.UUID, _ uuid.UUID, _ int, _ string) ([]*entity.Post, string, error) {
	return nil, "", nil
}
func (r *fakePostRepo) GetMedia(_ context.Context, _ interface{}, _ uuid.UUID) ([]*entity.PostMedia, error) {
	return nil, nil
}
func (r *fakePostRepo) CreateResourceOccurrence(_ context.Context, _ interface{}, _ *entity.PostResourceOccurrence) error {
	return nil
}
func (r *fakePostRepo) GetResourceOccurrenceByPostID(_ context.Context, _ interface{}, _ uuid.UUID) (*entity.PostResourceOccurrence, error) {
	return nil, errNotFound("")
}
func (r *fakePostRepo) GetTagsByPostID(_ context.Context, _ interface{}, _ uuid.UUID) ([]string, error) {
	return nil, nil
}
func (r *fakePostRepo) InsertTags(_ context.Context, _ interface{}, _ uuid.UUID, _ []string) error {
	return nil
}
func (r *fakePostRepo) CreateMedia(_ context.Context, _ interface{}, _ []*entity.PostMedia) error {
	return nil
}
func errNotFound(s string) error { return &fakeNotFound{s} }

type fakeNotFound struct{ s string }

func (e *fakeNotFound) Error() string { return "content not found: " + e.s }

type fakeAccountChecker struct{}

func (fakeAccountChecker) EnsureActive(_ context.Context, _ uuid.UUID) error { return nil }
func (fakeAccountChecker) GetStatus(_ context.Context, _ uuid.UUID) (string, error) {
	return "active", nil
}
func (fakeAccountChecker) IsBanned(_ context.Context, _ uuid.UUID) (bool, error) { return false, nil }

// fakeTx for follower visibility checks.
type fakeTx struct {
	followExists bool
}

func (f *fakeTx) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	if containsStr(sql, "account_status") {
		return &fakeAuthorRow{}
	}
	if containsStr(sql, "user_follows") {
		return &fakeExistsRow{exists: f.followExists}
	}
	if containsStr(sql, "author_id") && containsStr(sql, "posts") {
		// SELECT author_id FROM posts WHERE id=$1 — not used in these tests (repo path), but fallback
		return &fakeExistsRow{exists: false}
	}
	return &fakeExistsRow{exists: f.followExists}
}
func containsStr(s, substr string) bool {
	if len(s) < len(substr) {
		return false
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
func (f *fakeTx) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) { return nil, nil }
func (f *fakeTx) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag(""), nil
}
func (f *fakeTx) Commit(_ context.Context) error   { return nil }
func (f *fakeTx) Rollback(_ context.Context) error { return nil }

type fakeAuthorRow struct{}

func (r *fakeAuthorRow) Scan(dest ...any) error {
	if len(dest) >= 2 {
		if s, ok := dest[0].(*string); ok {
			*s = "active"
		}
		if b, ok := dest[1].(*bool); ok {
			*b = false
		}
	}
	return nil
}

type fakeExistsRow struct{ exists bool }

func (r *fakeExistsRow) Scan(dest ...any) error {
	if len(dest) > 0 {
		if b, ok := dest[0].(*bool); ok {
			*b = r.exists
			return nil
		}
	}
	return nil
}

func TestVisibility_PrivateDoesNotSetHiddenOnCreateWithOccurrence(t *testing.T) {
	repo := newFakePostRepo()
	svc := NewPostService(repo, nil, nil, fakeAccountChecker{}, nil)
	// also need likeRepo nil is ok for create
	caller := uuid.New()
	// create via CreateContentWithResourceOccurrence with private visibility and no occurrence (nil) — but we test the sync path via CreateContentWithResourceOccurrence which previously set IsHidden=true
	// Use the non-idempotent path directly (bypasses validator)
	post, err := svc.CreatePostWithResourceOccurrence(context.Background(), &fakeTx{}, caller, "hello private", entity.VisibilityPrivate, nil, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.Equal(t, entity.VisibilityPrivate, post.Visibility)
	require.False(t, post.IsHidden, "private visibility must NOT set is_hidden — moderation authority independent")
}

func TestVisibility_PrivateDoesNotSetHiddenOnUpdate(t *testing.T) {
	repo := newFakePostRepo()
	svc := NewPostService(repo, nil, nil, fakeAccountChecker{}, nil)
	author := uuid.New()
	c := entity.NewPost(author, "initial public")
	c.Visibility = entity.VisibilityPublic
	c.IsHidden = false
	repo.stored[c.ID] = c
	vis := string(entity.VisibilityPrivate)
	err := svc.UpdateCaptionAndVisibility(context.Background(), &fakeTx{}, author, c.ID, nil, &vis)
	require.NoError(t, err)
	updated, _ := repo.GetByID(context.Background(), nil, c.ID)
	require.Equal(t, entity.VisibilityPrivate, updated.Visibility)
	require.False(t, updated.IsHidden, "UpdateCaptionAndVisibility must NOT sync is_hidden with private")
}

func TestVisibility_PublicDoesNotUnhideModeratedPost(t *testing.T) {
	repo := newFakePostRepo()
	svc := NewPostService(repo, nil, nil, fakeAccountChecker{}, nil)
	author := uuid.New()
	c := entity.NewPost(author, "moderated")
	c.Visibility = entity.VisibilityPublic
	c.IsHidden = true // moderated hidden
	repo.stored[c.ID] = c
	vis := string(entity.VisibilityPublic)
	err := svc.UpdateCaptionAndVisibility(context.Background(), &fakeTx{}, author, c.ID, nil, &vis)
	require.NoError(t, err)
	updated, _ := repo.GetByID(context.Background(), nil, c.ID)
	require.True(t, updated.IsHidden, "public visibility must NOT clear is_hidden — moderation independent")
	require.Equal(t, entity.VisibilityPublic, updated.Visibility)
}

func TestVisibility_HideUnhideDoesNotChangeVisibility(t *testing.T) {
	repo := newFakePostRepo()
	svc := NewPostService(repo, nil, nil, fakeAccountChecker{}, nil)
	author := uuid.New()
	c := entity.NewPost(author, "private content")
	c.Visibility = entity.VisibilityPrivate
	c.IsHidden = false
	repo.stored[c.ID] = c
	// Hide via service (moderation)
	err := svc.HidePost(context.Background(), &fakeTx{}, author, c.ID)
	require.NoError(t, err)
	hidden, _ := repo.GetByID(context.Background(), nil, c.ID)
	require.True(t, hidden.IsHidden)
	require.Equal(t, entity.VisibilityPrivate, hidden.Visibility, "Hide must not change visibility")
	// Unhide
	err = svc.UnhidePost(context.Background(), &fakeTx{}, author, c.ID)
	require.NoError(t, err)
	unhidden, _ := repo.GetByID(context.Background(), nil, c.ID)
	require.False(t, unhidden.IsHidden)
	require.Equal(t, entity.VisibilityPrivate, unhidden.Visibility)
}

func TestGetPostVisibleToViewer_PrivateOnlyOwner(t *testing.T) {
	repo := newFakePostRepo()
	svc := NewPostService(repo, nil, nil, fakeAccountChecker{}, nil)
	author := uuid.New()
	other := uuid.New()
	c := entity.NewPost(author, "private")
	c.Visibility = entity.VisibilityPrivate
	c.Status = entity.StatusActive
	c.IsHidden = false
	repo.stored[c.ID] = c
	// owner sees
	got, err := svc.GetPostVisibleToViewer(context.Background(), &fakeTx{followExists: false}, author, c.ID)
	require.NoError(t, err)
	require.Equal(t, c.ID, got.ID)
	// non-owner (even follower) cannot see private
	_, err = svc.GetPostVisibleToViewer(context.Background(), &fakeTx{followExists: true}, other, c.ID)
	require.Error(t, err, "non-owner must not see private")
}

func TestGetPostVisibleToViewer_FollowersOnlyRequiresFollow(t *testing.T) {
	repo := newFakePostRepo()
	svc := NewPostService(repo, nil, nil, fakeAccountChecker{}, nil)
	author := uuid.New()
	follower := uuid.New()
	nonFollower := uuid.New()
	c := entity.NewPost(author, "followers only")
	c.Visibility = entity.VisibilityFollowersOnly
	c.Status = entity.StatusActive
	repo.stored[c.ID] = c
	// follower sees
	_, err := svc.GetPostVisibleToViewer(context.Background(), &fakeTx{followExists: true}, follower, c.ID)
	require.NoError(t, err)
	// non-follower denied
	_, err = svc.GetPostVisibleToViewer(context.Background(), &fakeTx{followExists: false}, nonFollower, c.ID)
	require.Error(t, err)
	// anonymous denied
	_, err = svc.GetPostVisibleToViewer(context.Background(), &fakeTx{followExists: false}, uuid.Nil, c.ID)
	require.Error(t, err)
}

// Anonymous viewers are the S3 public comment-read case: a public parent must
// be readable with no viewer identity.
func TestGetPostVisibleToViewer_PublicAllowedForAnonymous(t *testing.T) {
	repo := newFakePostRepo()
	svc := NewPostService(repo, nil, nil, fakeAccountChecker{}, nil)
	author := uuid.New()
	c := entity.NewPost(author, "public")
	c.Visibility = entity.VisibilityPublic
	c.Status = entity.StatusActive
	c.IsHidden = false
	repo.stored[c.ID] = c

	got, err := svc.GetPostVisibleToViewer(context.Background(), &fakeTx{}, uuid.Nil, c.ID)
	require.NoError(t, err, "anonymous must read a public parent")
	require.Equal(t, c.ID, got.ID)
}

func TestGetPostVisibleToViewer_PrivateDeniedForAnonymous(t *testing.T) {
	repo := newFakePostRepo()
	svc := NewPostService(repo, nil, nil, fakeAccountChecker{}, nil)
	author := uuid.New()
	c := entity.NewPost(author, "private")
	c.Visibility = entity.VisibilityPrivate
	c.Status = entity.StatusActive
	repo.stored[c.ID] = c

	_, err := svc.GetPostVisibleToViewer(context.Background(), &fakeTx{}, uuid.Nil, c.ID)
	require.Error(t, err, "anonymous must not read a private parent")
}

func TestGetPostVisibleToViewer_MissingParentDenied(t *testing.T) {
	repo := newFakePostRepo()
	svc := NewPostService(repo, nil, nil, fakeAccountChecker{}, nil)

	_, err := svc.GetPostVisibleToViewer(context.Background(), &fakeTx{}, uuid.Nil, uuid.New())
	require.Error(t, err, "a missing parent must not resolve comments")
}
