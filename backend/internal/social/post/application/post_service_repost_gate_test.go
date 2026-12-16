package application

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type repostGateTx struct {
	authorStatus  map[uuid.UUID]string
	authorDeleted map[uuid.UUID]bool
	followsAuthor bool
}

func (m *repostGateTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (m *repostGateTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return nil, nil
}

func (m *repostGateTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "user_follows") {
		return &repostGateRow{followsAuthor: m.followsAuthor, isFollowerCheck: true}
	}
	status := "active"
	deleted := false
	if len(args) > 0 {
		if authorID, ok := args[0].(uuid.UUID); ok {
			if m.authorStatus != nil {
				if v, ok := m.authorStatus[authorID]; ok {
					status = v
				}
			}
			if m.authorDeleted != nil {
				if v, ok := m.authorDeleted[authorID]; ok {
					deleted = v
				}
			}
		}
	}
	return &repostGateRow{status: status, deleted: deleted}
}

func (m *repostGateTx) Commit(ctx context.Context) error {
	return nil
}

func (m *repostGateTx) Rollback(ctx context.Context) error {
	return nil
}

type repostGateRow struct {
	status          string
	deleted         bool
	err             error
	followsAuthor   bool
	isFollowerCheck bool
}

func (r *repostGateRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	for i, d := range dest {
		switch v := d.(type) {
		case *uuid.UUID:
		case *string:
			if i == 0 {
				*v = r.status
			}
		case *bool:
			if r.isFollowerCheck {
				if i == 0 {
					*v = r.followsAuthor
				}
			} else if i == 1 {
				*v = r.deleted
			}
		}
	}
	return nil
}

type repostGateRepo struct {
	postrepo.PostRepository
	target      *entity.Post
	postByID    map[uuid.UUID]*entity.Post
	occurrences map[uuid.UUID]*entity.PostResourceOccurrence
	createCalls int
	lastCreated *entity.Post
}

func (r *repostGateRepo) Create(ctx context.Context, tx interface{}, post *entity.Post) error {
	r.createCalls++
	r.lastCreated = post
	return nil
}

func (r *repostGateRepo) CreateMedia(ctx context.Context, tx interface{}, media []*entity.PostMedia) error {
	return nil
}

func (r *repostGateRepo) CreateResourceOccurrence(ctx context.Context, tx interface{}, occurrence *entity.PostResourceOccurrence) error {
	if r.occurrences == nil {
		r.occurrences = map[uuid.UUID]*entity.PostResourceOccurrence{}
	}
	r.occurrences[occurrence.PostID] = occurrence
	return nil
}

func (r *repostGateRepo) GetByID(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
	if r.postByID != nil {
		if post, ok := r.postByID[id]; ok {
			return post, nil
		}
	}
	if r.target != nil && r.target.ID == id {
		return r.target, nil
	}
	return nil, errors.New("content not found")
}

func (r *repostGateRepo) GetForUpdate(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
	return r.GetByID(ctx, tx, id)
}

func (r *repostGateRepo) Update(ctx context.Context, tx interface{}, post *entity.Post) error {
	return nil
}

func (r *repostGateRepo) ListByAuthor(ctx context.Context, tx interface{}, authorID uuid.UUID, viewerID uuid.UUID, limit int, cursor string) ([]*entity.Post, string, error) {
	return nil, "", nil
}

func (r *repostGateRepo) GetMedia(ctx context.Context, tx interface{}, postID uuid.UUID) ([]*entity.PostMedia, error) {
	return nil, nil
}

func (r *repostGateRepo) GetResourceOccurrenceByPostID(ctx context.Context, tx interface{}, postID uuid.UUID) (*entity.PostResourceOccurrence, error) {
	if r.occurrences != nil {
		if occ, ok := r.occurrences[postID]; ok {
			return occ, nil
		}
	}
	return nil, errors.New("content resource occurrence not found")
}

func (r *repostGateRepo) InsertTags(ctx context.Context, tx interface{}, postID uuid.UUID, tags []string) error {
	return nil
}

func (r *repostGateRepo) GetTagsByPostID(ctx context.Context, tx interface{}, postID uuid.UUID) ([]string, error) {
	return []string{}, nil
}

type activeAccountChecker struct{}

func (a activeAccountChecker) EnsureActive(ctx context.Context, userID uuid.UUID) error {
	return nil
}

func (a activeAccountChecker) GetStatus(ctx context.Context, userID uuid.UUID) (string, error) {
	return "active", nil
}

func (a activeAccountChecker) IsBanned(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}

func newRepostGateService(target *entity.Post) (*PostService, *repostGateRepo) {
	repo := &repostGateRepo{
		target: target,
	}
	if target != nil {
		repo.postByID = map[uuid.UUID]*entity.Post{
			target.ID: target,
		}
	}
	return &PostService{
		postRepo:             repo,
		accountStatusChecker: activeAccountChecker{},
	}, repo
}

func newRepostGateServiceWithRepo(repo *repostGateRepo) *PostService {
	return &PostService{
		postRepo:             repo,
		accountStatusChecker: activeAccountChecker{},
	}
}

func TestCreateShareToFeed_AllowsActivePost(t *testing.T) {
	ctx := context.Background()
	callerID := uuid.New()
	originalPostID := uuid.New()

	originalAuthorID := uuid.New()
	tx := &repostGateTx{
		authorStatus: map[uuid.UUID]string{
			originalAuthorID: "active",
		},
	}
	service, repo := newRepostGateService(&entity.Post{
		ID:         originalPostID,
		AuthorID:   originalAuthorID,
		Status:     entity.StatusActive,
		Visibility: entity.VisibilityPublic,
		Caption:    ptrString("original post"),
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	})

	req := &CreateShareToFeedRequest{
		TargetType: entity.ShareTargetTypePost,
		TargetID:   originalPostID,
		Caption:    "share caption",
	}

	post, err := service.CreateShareToFeed(ctx, tx, callerID, req)

	if err != nil {
		t.Fatalf("CreateShareToFeed unexpectedly failed for active post: %v", err)
	}
	if repo.createCalls != 1 {
		t.Fatalf("CreateShareToFeed write count = %d, want 1", repo.createCalls)
	}
	if post == nil || !post.IsRepost() {
		t.Fatal("expected share content to be created")
	}
}

func TestCreateShareToFeed_RejectsTargetAuthorLifecycle(t *testing.T) {
	cases := []struct {
		name          string
		status        string
		deleted       bool
		errorFragment string
	}{
		{name: "suspended", status: "suspended", errorFragment: "content not found"},
		{name: "banned", status: "banned", errorFragment: "content not found"},
		{name: "soft-deleted", status: "active", deleted: true, errorFragment: "content not found"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			callerID := uuid.New()
			originalPostID := uuid.New()
			originalAuthorID := uuid.New()
			tx := &repostGateTx{
				authorStatus: map[uuid.UUID]string{
					originalAuthorID: tc.status,
				},
				authorDeleted: map[uuid.UUID]bool{
					originalAuthorID: tc.deleted,
				},
			}

			service, repo := newRepostGateService(&entity.Post{
				ID:        originalPostID,
				AuthorID:  originalAuthorID,
				Status:    entity.StatusActive,
				Caption:   ptrString("original post"),
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			})

			req := &CreateShareToFeedRequest{
				TargetType: entity.ShareTargetTypePost,
				TargetID:   originalPostID,
				Caption:    "share caption",
			}

			post, err := service.CreateShareToFeed(ctx, tx, callerID, req)

			if err == nil {
				t.Fatal("CreateShareToFeed unexpectedly succeeded for non-active target author")
			}
			if !strings.Contains(err.Error(), tc.errorFragment) {
				t.Fatalf("CreateShareToFeed error = %v; want fragment %q", err, tc.errorFragment)
			}
			if repo.createCalls != 0 {
				t.Fatalf("CreateShareToFeed write count = %d, want 0", repo.createCalls)
			}
			if post != nil {
				t.Fatal("expected share content to be nil on validation error")
			}
		})
	}
}

func TestCreateShareToFeed_AllowsActivePostWithoutType(t *testing.T) {
	ctx := context.Background()
	callerID := uuid.New()
	originalPostID := uuid.New()
	originalAuthorID := uuid.New()
	tx := &repostGateTx{
		authorStatus: map[uuid.UUID]string{
			originalAuthorID: "active",
		},
	}

	service, repo := newRepostGateService(&entity.Post{
		ID:         originalPostID,
		AuthorID:   originalAuthorID,
		Status:     entity.StatusActive,
		Visibility: entity.VisibilityPublic,
		Caption:    ptrString("original request"),
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	})

	req := &CreateShareToFeedRequest{
		TargetType: entity.ShareTargetTypePost,
		TargetID:   originalPostID,
		Caption:    "share caption",
	}

	post, err := service.CreateShareToFeed(ctx, tx, callerID, req)

	if err != nil {
		t.Fatalf("CreateShareToFeed unexpectedly failed for active request: %v", err)
	}
	if repo.createCalls != 1 {
		t.Fatalf("CreateShareToFeed write count = %d, want 1", repo.createCalls)
	}
	if post == nil || !post.IsRepost() {
		t.Fatal("expected share content to be created")
	}
}

func TestCreateShareToFeed_RejectsDeletedRequest(t *testing.T) {
	ctx := context.Background()
	tx := &repostGateTx{}
	callerID := uuid.New()
	originalPostID := uuid.New()

	service, repo := newRepostGateService(&entity.Post{
		ID:        originalPostID,
		AuthorID:  uuid.New(),
		Status:    entity.StatusDeleted,
		Caption:   ptrString("deleted request"),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	})

	req := &CreateShareToFeedRequest{
		TargetType: entity.ShareTargetTypePost,
		TargetID:   originalPostID,
		Caption:    "share caption",
	}

	post, err := service.CreateShareToFeed(ctx, tx, callerID, req)

	if err == nil {
		t.Fatal("CreateShareToFeed should reject deleted requests")
	}
	if got := err.Error(); got == "" || (!contains(got, "deleted content") && !contains(got, "content not found")) {
		t.Fatalf("error = %q, want deleted-content or not-found rejection", got)
	}
	if repo.createCalls != 0 {
		t.Fatalf("CreateShareToFeed write count = %d, want 0", repo.createCalls)
	}
	if post != nil {
		t.Fatal("expected no content to be created for deleted request")
	}
}

func TestGetPostPublic_EnforcesTargetAuthorLifecycle(t *testing.T) {
	cases := []struct {
		name          string
		targetStatus  string
		targetDeleted bool
		wantSuccess   bool
	}{
		{name: "suspended", targetStatus: "suspended"},
		{name: "banned", targetStatus: "banned"},
		{name: "soft-deleted", targetStatus: "active", targetDeleted: true},
		{name: "active", targetStatus: "active", wantSuccess: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()

			currentID := uuid.New()
			targetID := uuid.New()
			currentAuthorID := uuid.New()
			targetAuthorID := uuid.New()

			current := &entity.Post{
				ID:               currentID,
				AuthorID:         currentAuthorID,
				Status:           entity.StatusActive,
				Visibility:       entity.VisibilityPublic,
				OriginalAuthorID: &targetAuthorID,
				CreatedAt:        time.Now(),
				UpdatedAt:        time.Now(),
			}

			target := &entity.Post{
				ID:         targetID,
				AuthorID:   targetAuthorID,
				Status:     entity.StatusActive,
				Visibility: entity.VisibilityPublic,
				Caption:    ptrString("target"),
				CreatedAt:  time.Now(),
				UpdatedAt:  time.Now(),
			}
			if tc.targetDeleted {
				target.Status = entity.StatusDeleted
				target.DeletedAt = ptrTime(time.Now())
			}

			repo := &repostGateRepo{
				postByID: map[uuid.UUID]*entity.Post{
					currentID: current,
					targetID:  target,
				},
				occurrences: map[uuid.UUID]*entity.PostResourceOccurrence{
					currentID: entity.NewPostResourceOccurrence(currentID, currentAuthorID, &entity.PostResourceOccurrenceIdentity{
						Operation:    entity.PostResourceOccurrenceOperationShareToFeed,
						ResourceType: entity.PostResourceOccurrenceResourceTypePost,
						ResourceID:   targetID,
					}),
				},
			}
			service := newRepostGateServiceWithRepo(repo)
			tx := &repostGateTx{
				authorStatus: map[uuid.UUID]string{
					currentAuthorID: "active",
					targetAuthorID:  tc.targetStatus,
				},
				authorDeleted: map[uuid.UUID]bool{
					currentAuthorID: false,
					targetAuthorID:  tc.targetDeleted,
				},
			}

			got, err := service.GetPostPublic(ctx, tx, currentID)
			if tc.wantSuccess {
				if err != nil {
					t.Fatalf("GetPostPublic unexpectedly failed: %v", err)
				}
				if got == nil || got.ID != currentID {
					t.Fatalf("GetPostPublic returned %#v, want current content", got)
				}
				return
			}

			if err == nil {
				t.Fatal("GetPostPublic unexpectedly succeeded for non-active target author")
			}
			if !strings.Contains(err.Error(), "content not found") {
				t.Fatalf("GetPostPublic error = %v; want content-not-found response", err)
			}
			if got != nil {
				t.Fatalf("GetPostPublic returned %#v; want nil", got)
			}
		})
	}
}

// SC-4: Share of hidden (admin-moderated) content must be rejected at write-time.
func TestCreateShareToFeed_RejectsHiddenPost(t *testing.T) {
	ctx := context.Background()
	tx := &repostGateTx{}
	callerID := uuid.New()
	originalPostID := uuid.New()

	service, repo := newRepostGateService(&entity.Post{
		ID:        originalPostID,
		AuthorID:  uuid.New(),
		Status:    entity.StatusActive,
		IsHidden:  true, // moderated/admin-hidden
		Caption:   ptrString("hidden post"),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	})

	req := &CreateShareToFeedRequest{
		TargetType: entity.ShareTargetTypePost,
		TargetID:   originalPostID,
		Caption:    "share caption",
	}

	post, err := service.CreateShareToFeed(ctx, tx, callerID, req)

	if err == nil {
		t.Fatal("CreateShareToFeed should reject hidden (moderated) content")
	}
	if repo.createCalls != 0 {
		t.Fatalf("CreateShareToFeed write count = %d, want 0 for hidden content", repo.createCalls)
	}
	if post != nil {
		t.Fatal("expected no content to be created for hidden target")
	}
}

// SC-4: Share of hidden request must also be rejected (not just posts).
func TestCreateShareToFeed_RejectsHiddenRequest(t *testing.T) {
	ctx := context.Background()
	tx := &repostGateTx{}
	callerID := uuid.New()
	originalPostID := uuid.New()

	service, repo := newRepostGateService(&entity.Post{
		ID:        originalPostID,
		AuthorID:  uuid.New(),
		Status:    entity.StatusActive,
		IsHidden:  true,
		Caption:   ptrString("hidden request"),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	})

	req := &CreateShareToFeedRequest{
		TargetType: entity.ShareTargetTypePost,
		TargetID:   originalPostID,
		Caption:    "share caption",
	}

	post, err := service.CreateShareToFeed(ctx, tx, callerID, req)

	if err == nil {
		t.Fatal("CreateShareToFeed should reject hidden (moderated) request")
	}
	if repo.createCalls != 0 {
		t.Fatalf("CreateShareToFeed write count = %d, want 0 for hidden request", repo.createCalls)
	}
	if post != nil {
		t.Fatal("expected no content to be created for hidden request")
	}
}

// SLICE A2 — Caption optional for share_to_feed.
//
// Owner decision: caption is optional for Share. An empty caption must not
// cause an error on the share path. Regular content create (nil occurrence)
// and direct_commerce_insert_post still require a non-empty caption.
func TestCreateShareToFeed_EmptyCaption_Allowed(t *testing.T) {
	ctx := context.Background()
	callerID := uuid.New()
	originalPostID := uuid.New()
	originalAuthorID := uuid.New()
	tx := &repostGateTx{
		authorStatus: map[uuid.UUID]string{originalAuthorID: "active"},
	}

	service, repo := newRepostGateService(&entity.Post{
		ID:         originalPostID,
		AuthorID:   originalAuthorID,
		Status:     entity.StatusActive,
		Visibility: entity.VisibilityPublic,
		Caption:    ptrString("original post"),
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	})

	req := &CreateShareToFeedRequest{
		TargetType: entity.ShareTargetTypePost,
		TargetID:   originalPostID,
		Caption:    "", // empty caption — owner decision: optional for Share
	}

	post, err := service.CreateShareToFeed(ctx, tx, callerID, req)

	if err != nil {
		t.Fatalf("CreateShareToFeed with empty caption should succeed (caption is optional for Share): %v", err)
	}
	if post == nil || !post.IsRepost() {
		t.Fatal("expected share content to be created with empty caption")
	}
	if repo.createCalls != 1 {
		t.Fatalf("CreateShareToFeed write count = %d, want 1", repo.createCalls)
	}
}

func TestCreatePostWithResourceOccurrence_EmptyCaption_ShareToFeed_Allowed(t *testing.T) {
	ctx := context.Background()
	callerID := uuid.New()
	targetID := uuid.New()
	targetAuthorID := uuid.New()
	tx := &repostGateTx{
		authorStatus: map[uuid.UUID]string{targetAuthorID: "active"},
	}

	service, repo := newRepostGateService(&entity.Post{
		ID:         targetID,
		AuthorID:   targetAuthorID,
		Status:     entity.StatusActive,
		Visibility: entity.VisibilityPublic,
		Caption:    ptrString("original"),
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	})

	occurrence := &entity.PostResourceOccurrenceIdentity{
		Operation:    entity.PostResourceOccurrenceOperationShareToFeed,
		ResourceType: entity.PostResourceOccurrenceResourceTypePost,
		ResourceID:   targetID,
	}

	post, err := service.CreatePostWithResourceOccurrence(
		ctx, tx, callerID, "", entity.VisibilityPublic, nil, nil, nil, occurrence, nil, nil,
	)

	if err != nil {
		t.Fatalf("share_to_feed with empty caption should succeed: %v", err)
	}
	if post == nil {
		t.Fatal("expected content to be created")
	}
	if repo.createCalls != 1 {
		t.Fatalf("write count = %d, want 1", repo.createCalls)
	}
}

func TestCreatePostWithResourceOccurrence_EmptyCaption_NilOccurrence_Rejected(t *testing.T) {
	ctx := context.Background()
	callerID := uuid.New()

	service, _ := newRepostGateService(nil)

	_, err := service.CreatePostWithResourceOccurrence(
		ctx, nil, callerID, "", entity.VisibilityPublic, nil, nil, nil, nil, nil, nil,
	)

	if err == nil {
		t.Fatal("regular content create (nil occurrence) with empty caption and no media must still be rejected")
	}
	if !strings.Contains(err.Error(), "post must contain text or media") {
		t.Fatalf("error = %v, want caption cannot be empty", err)
	}
}

func TestCreatePostWithResourceOccurrence_EmptyCaption_DirectCommerceInsert_Rejected(t *testing.T) {
	ctx := context.Background()
	callerID := uuid.New()
	targetID := uuid.New()

	service, _ := newRepostGateService(nil)

	occurrence := &entity.PostResourceOccurrenceIdentity{
		Operation:    entity.PostResourceOccurrenceOperationDirectCommerceInsertPost,
		ResourceType: entity.PostResourceOccurrenceResourceTypeForSale,
		ResourceID:   targetID,
	}

	_, err := service.CreatePostWithResourceOccurrence(
		ctx, nil, callerID, "", entity.VisibilityPublic, nil, nil, nil, occurrence, nil, nil,
	)

	if err == nil {
		t.Fatal("direct_commerce_insert_post with empty caption must still be rejected")
	}
	if !strings.Contains(err.Error(), "post must contain text or media") {
		t.Fatalf("error = %v, want caption cannot be empty", err)
	}
}

func TestCreatePostWithResourceOccurrence_NonEmptyCaption_ShareToFeed_StoresCaption(t *testing.T) {
	ctx := context.Background()
	callerID := uuid.New()
	targetID := uuid.New()
	targetAuthorID := uuid.New()
	tx := &repostGateTx{
		authorStatus: map[uuid.UUID]string{targetAuthorID: "active"},
	}

	service, repo := newRepostGateService(&entity.Post{
		ID:         targetID,
		AuthorID:   targetAuthorID,
		Status:     entity.StatusActive,
		Visibility: entity.VisibilityPublic,
		Caption:    ptrString("original"),
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	})

	occurrence := &entity.PostResourceOccurrenceIdentity{
		Operation:    entity.PostResourceOccurrenceOperationShareToFeed,
		ResourceType: entity.PostResourceOccurrenceResourceTypePost,
		ResourceID:   targetID,
	}

	post, err := service.CreatePostWithResourceOccurrence(
		ctx, tx, callerID, "my sharer caption", entity.VisibilityPublic, nil, nil, nil, occurrence, nil, nil,
	)

	if err != nil {
		t.Fatalf("share_to_feed with non-empty caption should succeed: %v", err)
	}
	if post == nil {
		t.Fatal("expected content to be created")
	}
	if post.Caption == nil || *post.Caption != "my sharer caption" {
		t.Fatalf("caption = %v, want %q", post.Caption, "my sharer caption")
	}
	// Attribution: server-derived original_author_id for content-type share.
	if post.OriginalAuthorID == nil || *post.OriginalAuthorID != targetAuthorID {
		t.Fatal("expected original_author_id to be server-derived from target author")
	}
	if repo.createCalls != 1 {
		t.Fatalf("write count = %d, want 1", repo.createCalls)
	}
}

// P1-P4 — the canonical public-only rule is enforced at the SERVICE layer.
// Being allowed to READ a source never authorizes distributing it publicly.
func TestCreateShareToFeed_PublicOnlyEligibility(t *testing.T) {
	cases := []struct {
		name               string
		visibility         entity.Visibility
		callerIsOwner      bool
		callerFollowsOwner bool
		wantAllowed        bool
		wantPublicOnlyErr  bool
	}{
		{name: "public original", visibility: entity.VisibilityPublic, wantAllowed: true},
		{name: "followers_only original, caller is follower", visibility: entity.VisibilityFollowersOnly, callerFollowsOwner: true, wantPublicOnlyErr: true},
		{name: "private original, caller is owner", visibility: entity.VisibilityPrivate, callerIsOwner: true, wantPublicOnlyErr: true},
		{name: "private original, caller is non-owner", visibility: entity.VisibilityPrivate},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			originalAuthorID := uuid.New()
			callerID := uuid.New()
			if tc.callerIsOwner {
				callerID = originalAuthorID
			}
			originalPostID := uuid.New()
			tx := &repostGateTx{
				authorStatus:  map[uuid.UUID]string{originalAuthorID: "active"},
				followsAuthor: tc.callerFollowsOwner,
			}
			service, repo := newRepostGateService(&entity.Post{
				ID:         originalPostID,
				AuthorID:   originalAuthorID,
				Status:     entity.StatusActive,
				Visibility: tc.visibility,
				Caption:    ptrString("original"),
				CreatedAt:  time.Now(),
				UpdatedAt:  time.Now(),
			})

			post, err := service.CreateShareToFeed(ctx, tx, callerID, &CreateShareToFeedRequest{
				TargetType: entity.ShareTargetTypePost,
				TargetID:   originalPostID,
				Caption:    "share caption",
			})

			if tc.wantAllowed {
				if err != nil {
					t.Fatalf("public original must be repostable: %v", err)
				}
				if post == nil || !post.IsRepost() {
					t.Fatal("expected a repost carrier")
				}
				if repo.createCalls != 1 {
					t.Fatalf("write count = %d, want 1", repo.createCalls)
				}
				return
			}

			if err == nil {
				t.Fatal("non-public original must not be repostable")
			}
			if tc.wantPublicOnlyErr && !errors.Is(err, ErrRepostOriginalNotPublic) {
				t.Fatalf("error = %v, want canonical ErrRepostOriginalNotPublic", err)
			}
			if repo.createCalls != 0 {
				t.Fatalf("write count = %d, want 0 for rejected repost", repo.createCalls)
			}
			if post != nil {
				t.Fatal("expected nil post on rejection")
			}
		})
	}
}

// P9 — an alternative service-level producer cannot bypass the rule.
func TestCreatePostWithResourceOccurrence_RejectsNonPublicRepostSource(t *testing.T) {
	for _, visibility := range []entity.Visibility{entity.VisibilityFollowersOnly, entity.VisibilityPrivate} {
		t.Run(string(visibility), func(t *testing.T) {
			ctx := context.Background()
			originalAuthorID := uuid.New()
			callerID := uuid.New() // non-owner: the access gate alone must not be the only defence
			targetID := uuid.New()
			tx := &repostGateTx{
				authorStatus:  map[uuid.UUID]string{originalAuthorID: "active"},
				followsAuthor: true, // follower of a followers_only source
			}
			service, repo := newRepostGateService(&entity.Post{
				ID:         targetID,
				AuthorID:   originalAuthorID,
				Status:     entity.StatusActive,
				Visibility: visibility,
				Caption:    ptrString("original"),
				CreatedAt:  time.Now(),
				UpdatedAt:  time.Now(),
			})

			_, err := service.CreatePostWithResourceOccurrence(
				ctx, tx, callerID, "caption", entity.VisibilityPublic, nil, nil, nil,
				&entity.PostResourceOccurrenceIdentity{
					Operation:    entity.PostResourceOccurrenceOperationShareToFeed,
					ResourceType: entity.PostResourceOccurrenceResourceTypePost,
					ResourceID:   targetID,
				}, nil, nil,
			)

			if err == nil {
				t.Fatal("alternative creation path accepted a non-public repost source")
			}
			if repo.createCalls != 0 {
				t.Fatalf("write count = %d, want 0", repo.createCalls)
			}
		})
	}
}

// P5-P7 — read lifecycle: a carrier whose original flipped to a non-public
// visibility, or was deleted, is no longer a publicly readable repost.
func TestGetPostPublic_RepostLifecycle_OriginalNotPublic(t *testing.T) {
	cases := []struct {
		name         string
		visibility   entity.Visibility
		deleted      bool
		wantReadable bool
	}{
		{name: "original stays public", visibility: entity.VisibilityPublic, wantReadable: true},
		{name: "original flipped to followers_only", visibility: entity.VisibilityFollowersOnly},
		{name: "original flipped to private", visibility: entity.VisibilityPrivate},
		{name: "original deleted", deleted: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			carrierID := uuid.New()
			originalID := uuid.New()
			carrierAuthorID := uuid.New()
			originalAuthorID := uuid.New()

			original := &entity.Post{
				ID:         originalID,
				AuthorID:   originalAuthorID,
				Status:     entity.StatusActive,
				Visibility: entity.VisibilityPublic,
				Caption:    ptrString("original"),
				CreatedAt:  time.Now(),
				UpdatedAt:  time.Now(),
			}
			if tc.deleted {
				original.Status = entity.StatusDeleted
				original.DeletedAt = ptrTime(time.Now())
			} else {
				original.Visibility = tc.visibility
			}
			carrier := &entity.Post{
				ID:               carrierID,
				AuthorID:         carrierAuthorID,
				Status:           entity.StatusActive,
				Visibility:       entity.VisibilityPublic,
				OriginalAuthorID: &originalAuthorID,
				CreatedAt:        time.Now(),
				UpdatedAt:        time.Now(),
			}
			repo := &repostGateRepo{
				postByID: map[uuid.UUID]*entity.Post{
					carrierID:  carrier,
					originalID: original,
				},
				occurrences: map[uuid.UUID]*entity.PostResourceOccurrence{
					carrierID: entity.NewPostResourceOccurrence(carrierID, carrierAuthorID, &entity.PostResourceOccurrenceIdentity{
						Operation:    entity.PostResourceOccurrenceOperationShareToFeed,
						ResourceType: entity.PostResourceOccurrenceResourceTypePost,
						ResourceID:   originalID,
					}),
				},
			}
			service := newRepostGateServiceWithRepo(repo)
			tx := &repostGateTx{authorStatus: map[uuid.UUID]string{
				carrierAuthorID:  "active",
				originalAuthorID: "active",
			}}

			got, err := service.GetPostPublic(ctx, tx, carrierID)
			if tc.wantReadable {
				if err != nil {
					t.Fatalf("public repost must stay readable while original is public: %v", err)
				}
				if got == nil || got.ID != carrierID {
					t.Fatalf("GetPostPublic returned %#v, want carrier", got)
				}
				return
			}
			if err == nil {
				t.Fatal("carrier must not be publicly readable once original is non-public/deleted")
			}
			if !errors.Is(err, entity.ErrPostNotFound) {
				t.Fatalf("error = %v, want ErrPostNotFound", err)
			}
			if got != nil {
				t.Fatalf("GetPostPublic returned %#v, want nil", got)
			}
		})
	}
}

// Convergence lock: both producers call the same canonical rule, and the
// obsolete duplicate "shareable" loader is gone.
func TestRepostCreationPaths_ConvergeOnCanonicalRule(t *testing.T) {
	_, thisFile, _, _ := runtime.Caller(0)
	implPath := filepath.Join(filepath.Dir(thisFile), "post_service.go")
	b, err := os.ReadFile(implPath)
	if err != nil {
		t.Fatalf("cannot read post_service.go: %v", err)
	}
	src := string(b)

	call := "s.validatePublicOnlyRepostTarget(ctx, tx, occurrence.ResourceID)"
	if count := strings.Count(src, call); count < 2 {
		t.Fatalf("canonical public-only rule called %d time(s), want >=2 (CreatePostWithResourceOccurrence + Idempotent)", count)
	}
	if strings.Contains(src, "loadShareablePostTarget") {
		t.Fatal("obsolete duplicate share-target loader still present")
	}
}

func ptrString(v string) *string {
	return &v
}

func ptrTime(v time.Time) *time.Time {
	return &v
}

func contains(s, substr string) bool {
	return len(substr) == 0 || (len(s) >= len(substr) && (func() bool {
		for i := 0; i+len(substr) <= len(s); i++ {
			if s[i:i+len(substr)] == substr {
				return true
			}
		}
		return false
	})())
}
