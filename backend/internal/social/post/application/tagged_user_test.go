package application

import (
	"context"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/social/post/entity"
	postdomainrepo "github.com/hishumi/backend/internal/social/post/repository"
	"github.com/hishumi/backend/pkg/db"
)

type taggedRepoStub struct {
	stored      []*entity.PostTaggedUser
	projections []*entity.TaggedUserProjection
	replaceErr  error
}

func (r *taggedRepoStub) ReplaceForPost(_ context.Context, _ db.Tx, postID uuid.UUID, tagged []*entity.PostTaggedUser) error {
	if r.replaceErr != nil {
		return r.replaceErr
	}
	r.stored = append([]*entity.PostTaggedUser(nil), tagged...)
	return nil
}

func (r *taggedRepoStub) ListByPostID(_ context.Context, _ db.Tx, _ uuid.UUID) ([]*entity.PostTaggedUser, error) {
	return r.stored, nil
}

func (r *taggedRepoStub) ListProjectionsByPostIDs(_ context.Context, _ db.Tx, _ []uuid.UUID, _ int) ([]*entity.TaggedUserProjection, error) {
	return r.projections, nil
}

var _ postdomainrepo.TaggedUserRepository = (*taggedRepoStub)(nil)

type outboxStub struct {
	types []string
	keys  []string
}

func (o *outboxStub) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	eventType := env.EventType
	idempotencyKey := env.IdempotencyKey
	o.types = append(o.types, eventType)
	o.keys = append(o.keys, idempotencyKey)
	return nil
}

func TestValidateTaggedUserIDs(t *testing.T) {
	caller := uuid.New()
	second := uuid.New()
	svc := NewPostService(nil, nil, nil, fakeAccountChecker{}, nil)

	t.Run("order is preserved", func(t *testing.T) {
		out, err := svc.validateTaggedUserIDs(context.Background(), &fakeTx{followExists: true}, []uuid.UUID{caller, second})
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{caller, second}, out)
	})

	t.Run("duplicate user rejected", func(t *testing.T) {
		_, err := svc.validateTaggedUserIDs(context.Background(), &fakeTx{followExists: true}, []uuid.UUID{caller, caller})
		require.ErrorIs(t, err, entity.ErrInvalidTaggedUser)
	})

	t.Run("nil user rejected", func(t *testing.T) {
		_, err := svc.validateTaggedUserIDs(context.Background(), &fakeTx{followExists: true}, []uuid.UUID{uuid.Nil})
		require.ErrorIs(t, err, entity.ErrInvalidTaggedUser)
	})

	t.Run("missing user rejected", func(t *testing.T) {
		_, err := svc.validateTaggedUserIDs(context.Background(), &fakeTx{followExists: false}, []uuid.UUID{caller})
		require.ErrorIs(t, err, entity.ErrInvalidTaggedUser)
	})

	t.Run("over cap rejected", func(t *testing.T) {
		ids := make([]uuid.UUID, entity.MaxTaggedUsersPerPost+1)
		for i := range ids {
			ids[i] = uuid.New()
		}
		_, err := svc.validateTaggedUserIDs(context.Background(), &fakeTx{followExists: true}, ids)
		require.ErrorIs(t, err, entity.ErrTooManyTaggedUsers)
	})
}

func TestPersistTaggedUsersPreservesOrderAndEmitsIndependentNotifications(t *testing.T) {
	repo := &taggedRepoStub{}
	outbox := &outboxStub{}
	svc := NewPostService(nil, nil, nil, fakeAccountChecker{}, nil)
	svc.SetTaggedUserRepository(repo)
	svc.SetOutboxInserter(outbox)

	author := uuid.New()
	taggedOne := uuid.New()
	taggedTwo := uuid.New()
	post := entity.NewPost(author, "tag people")
	post.ID = uuid.New()

	err := svc.persistTaggedUsers(context.Background(), &fakeTx{}, post, author, []uuid.UUID{taggedOne, taggedTwo})
	require.NoError(t, err)
	require.Len(t, repo.stored, 2)
	require.Equal(t, 0, repo.stored[0].Position)
	require.Equal(t, taggedOne, repo.stored[0].UserID)
	require.Equal(t, 1, repo.stored[1].Position)
	require.Equal(t, taggedTwo, repo.stored[1].UserID)

	require.Equal(t, []string{"post.tagged", "post.tagged"}, outbox.types)
	require.Contains(t, outbox.keys[0], taggedOne.String())
	require.Contains(t, outbox.keys[1], taggedTwo.String())
}

func TestPersistTaggedUsersSkipsSelfTag(t *testing.T) {
	repo := &taggedRepoStub{}
	outbox := &outboxStub{}
	svc := NewPostService(nil, nil, nil, fakeAccountChecker{}, nil)
	svc.SetTaggedUserRepository(repo)
	svc.SetOutboxInserter(outbox)

	author := uuid.New()
	post := entity.NewPost(author, "self tag")
	post.ID = uuid.New()
	require.NoError(t, svc.persistTaggedUsers(context.Background(), &fakeTx{}, post, author, []uuid.UUID{author}))
	require.Empty(t, outbox.types)
}

func TestLoadTaggedUserViewsCoarsensLifecycle(t *testing.T) {
	postID := uuid.New()
	activeID := uuid.New()
	unavailableID := uuid.New()
	avatar := "avatar.jpg"
	repo := &taggedRepoStub{projections: []*entity.TaggedUserProjection{
		{PostID: postID, UserID: activeID, Username: "gigi", AvatarURL: &avatar, Position: 0, AccountStatus: "active", TotalCount: 2},
		{PostID: postID, UserID: unavailableID, Username: "qiqi", AvatarURL: &avatar, Position: 1, AccountStatus: "suspended", TotalCount: 2},
	}}

	views, counts, err := LoadTaggedUserViews(context.Background(), &fakeTx{}, repo, []uuid.UUID{postID}, 0)
	require.NoError(t, err)
	require.Equal(t, 2, counts[postID])
	require.Len(t, views[postID], 2)
	require.Equal(t, "active", *views[postID][0].User.Lifecycle)
	require.NotNil(t, views[postID][0].User.AvatarURL)
	require.Equal(t, "unavailable", *views[postID][1].User.Lifecycle)
	require.Nil(t, views[postID][1].User.AvatarURL)
}

func TestPostCreateFingerprintTagOrderIsBusinessTruth(t *testing.T) {
	author := uuid.New()
	first := uuid.New()
	second := uuid.New()

	one := postCreateFingerprint(author, "caption", entity.VisibilityPublic, nil, nil, nil, nil, nil, []uuid.UUID{first, second}, nil, nil)
	two := postCreateFingerprint(author, "caption", entity.VisibilityPublic, nil, nil, nil, nil, nil, []uuid.UUID{second, first}, nil, nil)
	require.NotEqual(t, one, two, "Tag People order must be part of the idempotency identity")
}
