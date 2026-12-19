package http

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	feedentity "github.com/hishumi/backend/internal/social/feed/entity"
	graphquery "github.com/hishumi/backend/internal/social/graph/query"
	postquery "github.com/hishumi/backend/internal/social/post/query"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type feedTestTx struct{}

func (feedTestTx) QueryRow(context.Context, string, ...any) pgx.Row { return nil }
func (feedTestTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("feed viewercontext helper must not issue direct SQL")
}
func (feedTestTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (feedTestTx) Commit(context.Context) error   { return nil }
func (feedTestTx) Rollback(context.Context) error { return nil }

var _ db.Tx = feedTestTx{}

type feedFakeIdentityReader struct {
	lifecycle map[uuid.UUID]identityquery.UserLifecycleFacts
	err       error
	calls     int
	lastIDs   []uuid.UUID
	lastTx    db.Tx
}

func (f *feedFakeIdentityReader) GetUsersLifecycleFacts(
	_ context.Context,
	tx db.Tx,
	userIDs []uuid.UUID,
) (map[uuid.UUID]identityquery.UserLifecycleFacts, error) {
	f.calls++
	f.lastTx = tx
	f.lastIDs = append([]uuid.UUID(nil), userIDs...)
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[uuid.UUID]identityquery.UserLifecycleFacts, len(userIDs))
	for _, id := range userIDs {
		if facts, ok := f.lifecycle[id]; ok {
			out[id] = facts
		}
	}
	return out, nil
}

func (f *feedFakeIdentityReader) GetUserFacts(context.Context, db.Tx, uuid.UUID) (*identityquery.UserFacts, error) {
	return nil, nil
}
func (f *feedFakeIdentityReader) GetUsersFacts(context.Context, []uuid.UUID) (map[uuid.UUID]identityquery.UserFacts, error) {
	return map[uuid.UUID]identityquery.UserFacts{}, nil
}
func (f *feedFakeIdentityReader) GetPrimaryCheckoutCity(context.Context, db.Tx, uuid.UUID) (string, bool, error) {
	return "", false, nil
}
func (f *feedFakeIdentityReader) GetPrimaryAddressGeography(context.Context, db.Tx, uuid.UUID) (*identityquery.PrimaryAddressGeography, error) {
	return nil, nil
}

var _ identityquery.Reader = (*feedFakeIdentityReader)(nil)

func newFeedViewerContextGin(uid uuid.UUID) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/api/v1/feed", nil)
	c.Set("user_id", uid)
	return c
}

func TestFeedViewerContext_HydratesLifecycleThroughIdentityContract(t *testing.T) {
	uid := uuid.New()
	reader := &feedFakeIdentityReader{lifecycle: map[uuid.UUID]identityquery.UserLifecycleFacts{
		uid: {AccountStatus: "active"},
	}}

	vc := constructFeedViewerContext(newFeedViewerContextGin(uid), feedTestTx{}, reader)
	if vc.IsAnonymous() {
		t.Fatal("authenticated viewer must not be anonymous")
	}
	if !vc.Lifecycle().IsHydrated() {
		t.Fatal("lifecycle must be hydrated from Identity query contract")
	}
	if vc.Lifecycle().State != viewercontext.PublicLifecycleStateActive {
		t.Fatalf("lifecycle state = %q, want active", vc.Lifecycle().State)
	}
	if reader.calls != 1 {
		t.Fatalf("identity query calls = %d, want 1", reader.calls)
	}
	if reader.lastTx == nil {
		t.Fatal("identity query must receive caller tx")
	}
	if len(reader.lastIDs) != 1 || reader.lastIDs[0] != uid {
		t.Fatalf("identity query requested IDs = %v, want [%v]", reader.lastIDs, uid)
	}
}

func TestFeedViewerContext_CoarsensSuspendedAndDeleted(t *testing.T) {
	activeID := uuid.New()
	deletedID := uuid.New()
	suspendedID := uuid.New()
	reader := &feedFakeIdentityReader{lifecycle: map[uuid.UUID]identityquery.UserLifecycleFacts{
		activeID:    {AccountStatus: "active"},
		deletedID:   {AccountStatus: "active", IsDeleted: true},
		suspendedID: {AccountStatus: "suspended"},
	}}

	lcs := batchHydrateFeedAuthorLifecycle(
		context.Background(), feedTestTx{}, reader,
		[]uuid.UUID{activeID, deletedID, suspendedID, uuid.New()},
	)
	if lcs[activeID] != viewercontext.PublicLifecycleStateActive {
		t.Errorf("active author lifecycle = %q", lcs[activeID])
	}
	if lcs[deletedID] != viewercontext.PublicLifecycleStateRemoved {
		t.Errorf("deleted author lifecycle = %q", lcs[deletedID])
	}
	if lcs[suspendedID] != viewercontext.PublicLifecycleStateUnavailable {
		t.Errorf("suspended author lifecycle = %q", lcs[suspendedID])
	}
	if len(lcs) != 3 {
		t.Errorf("lifecycle map entries = %d, want 3 (missing user omitted)", len(lcs))
	}
}

func TestFeedViewerContext_QueryFailureFailsOpenUnhydrated(t *testing.T) {
	uid := uuid.New()
	reader := &feedFakeIdentityReader{err: errors.New("identity unavailable")}

	lc := hydrateFeedViewerLifecycle(context.Background(), feedTestTx{}, reader, uid)
	if lc.IsHydrated() {
		t.Fatal("query failure must produce hydrated=false")
	}
	if lc.State != viewercontext.PublicLifecycleStateActive {
		t.Fatalf("failure state = %q, want active default unhydrated", lc.State)
	}

	vc := constructFeedViewerContext(newFeedViewerContextGin(uid), feedTestTx{}, reader)
	if vc.IsAnonymous() {
		t.Fatal("query failure must not downgrade authenticated viewer")
	}
	if vc.Lifecycle().IsHydrated() {
		t.Fatal("construct must fail open with unhydrated lifecycle on query failure")
	}
}

func TestFeedViewerContext_MissingRowAndNilInputs(t *testing.T) {
	uid := uuid.New()
	reader := &feedFakeIdentityReader{lifecycle: map[uuid.UUID]identityquery.UserLifecycleFacts{}}

	if lc := hydrateFeedViewerLifecycle(context.Background(), feedTestTx{}, reader, uid); lc.IsHydrated() {
		t.Fatal("missing row must produce hydrated=false")
	}
	if lc := hydrateFeedViewerLifecycle(context.Background(), nil, reader, uid); lc.IsHydrated() {
		t.Fatal("nil tx must produce hydrated=false")
	}
	if lc := hydrateFeedViewerLifecycle(context.Background(), feedTestTx{}, nil, uid); lc.IsHydrated() {
		t.Fatal("nil reader must produce hydrated=false")
	}
	if lcs := batchHydrateFeedAuthorLifecycle(context.Background(), feedTestTx{}, nil, []uuid.UUID{uid}); len(lcs) != 0 {
		t.Fatal("nil reader must produce empty author lifecycle map")
	}
}

func TestFeedOriginalAuthorLifecycle_UsesIdentityContract(t *testing.T) {
	origID := uuid.New()
	reader := &feedFakeIdentityReader{lifecycle: map[uuid.UUID]identityquery.UserLifecycleFacts{
		origID: {AccountStatus: "suspended"},
	}}
	items := []*feedentity.FeedItem{{
		ID:               uuid.New(),
		AuthorID:         uuid.New(),
		Status:           "active",
		OriginalAuthorID: &origID,
	}}

	got := hydrateOriginalAuthorLifecycles(context.Background(), feedTestTx{}, reader, items)
	if got[origID] != string(viewercontext.PublicLifecycleStateUnavailable) {
		t.Fatalf("original author lifecycle = %q, want unavailable", got[origID])
	}
	if reader.calls != 1 {
		t.Fatalf("identity query calls = %d, want 1", reader.calls)
	}
}

func TestFeedTargetContext_UsesIdentityContractForAuthors(t *testing.T) {
	authorID := uuid.New()
	itemID := uuid.New()
	reader := &feedFakeIdentityReader{lifecycle: map[uuid.UUID]identityquery.UserLifecycleFacts{
		authorID: {AccountStatus: "active"},
	}}
	items := []*feedentity.FeedItem{{
		ID:       itemID,
		AuthorID: authorID,
		Status:   "active",
	}}

	tc := hydrateFeedTargetContext(context.Background(), feedTestTx{}, reader, nil, items)
	if !tc.AuthorLifecycleHydrated() {
		t.Fatal("author lifecycle overlay must be hydrated")
	}
	state, ok := tc.AuthorLifecycle(authorID)
	if !ok || state != viewercontext.PublicLifecycleStateActive {
		t.Fatalf("author lifecycle = (%q, %v), want (active, true)", state, ok)
	}
	if reader.calls != 1 {
		t.Fatalf("identity query calls = %d, want 1", reader.calls)
	}
}

type feedFakePostModerationReader struct {
	moderation map[uuid.UUID]bool
	err        error
	calls      int
}

func (f *feedFakePostModerationReader) IsMediaReferenced(context.Context, string) (bool, error) {
	return false, nil
}

func (f *feedFakePostModerationReader) GetPostModerationFacts(
	_ context.Context,
	_ db.Tx,
	postIDs []uuid.UUID,
) (map[uuid.UUID]bool, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[uuid.UUID]bool, len(postIDs))
	for _, id := range postIDs {
		if hidden, ok := f.moderation[id]; ok {
			out[id] = hidden
		}
	}
	return out, nil
}

var _ postquery.Reader = (*feedFakePostModerationReader)(nil)

type feedFakeGraphReader struct {
	blocked map[uuid.UUID]bool
	err     error
	calls   int
	viewer  uuid.UUID
}

func (f *feedFakeGraphReader) GetBidirectionalBlockedUserIDs(
	_ context.Context,
	_ db.Tx,
	viewerID uuid.UUID,
	candidateIDs []uuid.UUID,
) (map[uuid.UUID]bool, error) {
	f.calls++
	f.viewer = viewerID
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[uuid.UUID]bool, len(candidateIDs))
	for _, id := range candidateIDs {
		if f.blocked[id] {
			out[id] = true
		}
	}
	return out, nil
}

var _ graphquery.Reader = (*feedFakeGraphReader)(nil)

func TestFeedTargetContext_UsesPostModerationContract(t *testing.T) {
	authorID := uuid.New()
	visibleID, hiddenID := uuid.New(), uuid.New()
	identityReader := &feedFakeIdentityReader{lifecycle: map[uuid.UUID]identityquery.UserLifecycleFacts{
		authorID: {AccountStatus: "active"},
	}}
	postReader := &feedFakePostModerationReader{moderation: map[uuid.UUID]bool{
		visibleID: false,
		hiddenID:  true,
	}}
	items := []*feedentity.FeedItem{
		{ID: visibleID, AuthorID: authorID, Status: "active"},
		{ID: hiddenID, AuthorID: authorID, Status: "active"},
	}

	tc := hydrateFeedTargetContext(context.Background(), feedTestTx{}, identityReader, postReader, items)
	if postReader.calls != 1 {
		t.Fatalf("post moderation query calls = %d, want 1", postReader.calls)
	}
	visible, ok := tc.PostModeration(visibleID)
	if !ok || visible != viewercontext.PostModerationStateVisible {
		t.Fatalf("visible moderation = (%q, %v)", visible, ok)
	}
	hidden, ok := tc.PostModeration(hiddenID)
	if !ok || hidden != viewercontext.PostModerationStateHidden {
		t.Fatalf("hidden moderation = (%q, %v)", hidden, ok)
	}

	failed := &feedFakePostModerationReader{err: errors.New("db failure")}
	tc = hydrateFeedTargetContext(context.Background(), feedTestTx{}, identityReader, failed, items)
	if _, ok := tc.PostModeration(visibleID); ok {
		t.Fatal("query failure must produce empty moderation map")
	}
	if tc := hydrateFeedTargetContext(context.Background(), feedTestTx{}, identityReader, nil, items); tc.PostModerationHydrated() != true {
		t.Fatal("nil post reader must remain hydrated-empty")
	}
}

func TestFeedRelationship_UsesGraphQueryContract(t *testing.T) {
	viewerID := uuid.New()
	blockedID, allowedID := uuid.New(), uuid.New()
	vc := viewercontext.NewAuthenticated(
		viewercontext.SurfacePublicDiscovery,
		viewercontext.RequestOriginREST,
		viewercontext.IdentityOverlay{CanonicalUserID: viewerID},
		viewercontext.NewLifecycleOverlay(viewercontext.PublicLifecycleStateActive, true),
		viewercontext.CapabilityOverlay{},
		viewercontext.ModerationOverlay{},
	)
	items := []*feedentity.FeedItem{
		{ID: uuid.New(), AuthorID: blockedID, Status: "active"},
		{ID: uuid.New(), AuthorID: allowedID, Status: "active"},
	}
	graphReader := &feedFakeGraphReader{blocked: map[uuid.UUID]bool{blockedID: true}}

	got := hydrateFeedRelationship(context.Background(), feedTestTx{}, graphReader, vc, items)
	if graphReader.calls != 1 || graphReader.viewer != viewerID {
		t.Fatalf("graph query calls=%d viewer=%v", graphReader.calls, graphReader.viewer)
	}
	if !got.Relationship().IsHydrated() {
		t.Fatal("relationship overlay must be hydrated")
	}
	if !got.Relationship().IsBlocked(blockedID) || got.Relationship().IsBlocked(allowedID) {
		t.Fatal("relationship overlay does not match bidirectional block facts")
	}

	failed := &feedFakeGraphReader{err: errors.New("graph failure")}
	if got := hydrateFeedRelationship(context.Background(), feedTestTx{}, failed, vc, items); got.Relationship().IsHydrated() {
		t.Fatal("graph query failure must leave relationship unhydrated")
	}
	if got := hydrateFeedRelationship(context.Background(), feedTestTx{}, nil, vc, items); got.Relationship().IsHydrated() {
		t.Fatal("nil graph reader must leave relationship unhydrated")
	}
}
