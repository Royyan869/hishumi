package http

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/discovery/search/entity"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	capabilityctx "github.com/hishumi/backend/internal/platform/capability"
	capabilityentity "github.com/hishumi/backend/internal/platform/capability/entity"
	graphquery "github.com/hishumi/backend/internal/social/graph/query"
	postquery "github.com/hishumi/backend/internal/social/post/query"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ============================================================================
// Test helpers
// ============================================================================

func newTestGinContext(setKeys map[string]interface{}) *gin.Context {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	for k, v := range setKeys {
		c.Set(k, v)
	}
	return c
}

// fakeTx is a non-nil db.Tx placeholder proving the Identity query contract
// (not the handler) owns the lifecycle read.
type fakeTx struct{}

func (fakeTx) QueryRow(context.Context, string, ...any) pgx.Row { return nil }
func (fakeTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("handler must not issue SQL directly")
}
func (fakeTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (fakeTx) Commit(context.Context) error   { return nil }
func (fakeTx) Rollback(context.Context) error { return nil }

var _ db.Tx = fakeTx{}

type fakeIdentityReader struct {
	lifecycle map[uuid.UUID]identityquery.UserLifecycleFacts
	err       error
	calls     int
}

func (f *fakeIdentityReader) GetUsersLifecycleFacts(
	_ context.Context,
	_ db.Tx,
	userIDs []uuid.UUID,
) (map[uuid.UUID]identityquery.UserLifecycleFacts, error) {
	f.calls++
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

func (f *fakeIdentityReader) GetUserFacts(context.Context, db.Tx, uuid.UUID) (*identityquery.UserFacts, error) {
	return nil, nil
}
func (f *fakeIdentityReader) GetUsersFacts(context.Context, []uuid.UUID) (map[uuid.UUID]identityquery.UserFacts, error) {
	return map[uuid.UUID]identityquery.UserFacts{}, nil
}
func (f *fakeIdentityReader) GetPrimaryCheckoutCity(context.Context, db.Tx, uuid.UUID) (string, bool, error) {
	return "", false, nil
}
func (f *fakeIdentityReader) GetPrimaryAddressGeography(context.Context, db.Tx, uuid.UUID) (*identityquery.PrimaryAddressGeography, error) {
	return nil, nil
}

var _ identityquery.Reader = (*fakeIdentityReader)(nil)

func readerWithLifecycle(facts map[uuid.UUID]identityquery.UserLifecycleFacts) *fakeIdentityReader {
	return &fakeIdentityReader{lifecycle: facts}
}

func activeMockReader(userID uuid.UUID) *fakeIdentityReader {
	return readerWithLifecycle(map[uuid.UUID]identityquery.UserLifecycleFacts{
		userID: {AccountStatus: "active", IsDeleted: false},
	})
}

func sellerActor() *capabilityentity.Actor {
	status := string(capabilityentity.SellerStatusActive)
	return &capabilityentity.Actor{
		Role:          "user",
		AccountStatus: "active",
		EmailVerified: true,
		SellerStatus:  &status,
	}
}

// ============================================================================
// ViewerContext construction tests
// ============================================================================

// TestConstructSearchPostViewerContext_Anonymous verifies that absent
// user_id in the gin context produces an explicit AnonymousViewer.
func TestConstructSearchPostViewerContext_Anonymous(t *testing.T) {
	c := newTestGinContext(nil)

	vc := constructSearchPostViewerContext(c, nil, nil)
	if vc == nil {
		t.Fatal("constructSearchPostViewerContext returned nil — viewer-context-contract.md §8.1 violated")
	}
	if !vc.IsAnonymous() {
		t.Error("Anonymous request did not produce AnonymousViewer")
	}
	if vc.Surface() != viewercontext.SurfacePublicDiscovery {
		t.Errorf("Surface = %q; want %q", vc.Surface(), viewercontext.SurfacePublicDiscovery)
	}
	if vc.Origin() != viewercontext.RequestOriginREST {
		t.Errorf("Origin = %q; want %q", vc.Origin(), viewercontext.RequestOriginREST)
	}
	rel := vc.Relationship()
	if !rel.IsAnonymousEmpty() {
		t.Error("AnonymousViewer relationship overlay must be hydrated-as-anonymous-empty per §3.1")
	}
	if !vc.Lifecycle().IsHydrated() {
		t.Error("AnonymousViewer lifecycle must be IsHydrated()=true (active by topology)")
	}
	if vc.Lifecycle().State != viewercontext.PublicLifecycleStateActive {
		t.Errorf("AnonymousViewer lifecycle.State = %q; want %q", vc.Lifecycle().State, viewercontext.PublicLifecycleStateActive)
	}
}

// TestConstructSearchPostViewerContext_NilUUID verifies the fallback to
// AnonymousViewer when user_id is uuid.Nil.
func TestConstructSearchPostViewerContext_NilUUID(t *testing.T) {
	c := newTestGinContext(map[string]interface{}{
		"user_id": uuid.Nil,
	})

	vc := constructSearchPostViewerContext(c, nil, nil)
	if !vc.IsAnonymous() {
		t.Error("uuid.Nil user_id did not fall back to AnonymousViewer")
	}
}

// TestConstructSearchPostViewerContext_WrongType verifies the fallback
// to AnonymousViewer when user_id is not a uuid.UUID.
func TestConstructSearchPostViewerContext_WrongType(t *testing.T) {
	c := newTestGinContext(map[string]interface{}{
		"user_id": "not-a-uuid",
	})

	vc := constructSearchPostViewerContext(c, nil, nil)
	if !vc.IsAnonymous() {
		t.Error("user_id of wrong type did not fall back to AnonymousViewer")
	}
}

// TestConstructSearchPostViewerContext_Authenticated verifies that a
// resolvable user_id produces an AuthenticatedViewer with the canonical
// identity overlay shape.
func TestConstructSearchPostViewerContext_Authenticated(t *testing.T) {
	userID := uuid.New()
	c := newTestGinContext(map[string]interface{}{
		"user_id":      userID,
		"firebase_uid": "firebase-test-uid",
	})
	c.Request = httptest.NewRequest("GET", "/search/posts", nil)
	c.Request = c.Request.WithContext(capabilityctx.WithActor(c.Request.Context(), sellerActor()))
	reader := activeMockReader(userID)

	vc := constructSearchPostViewerContext(c, fakeTx{}, reader)
	if vc.IsAnonymous() {
		t.Fatal("Authenticated request produced AnonymousViewer")
	}
	if vc.Identity().CanonicalUserID != userID {
		t.Errorf("CanonicalUserID = %v; want %v", vc.Identity().CanonicalUserID, userID)
	}
	if vc.Identity().FirebaseUID != "firebase-test-uid" {
		t.Errorf("FirebaseUID = %q; want %q", vc.Identity().FirebaseUID, "firebase-test-uid")
	}
	if !vc.Capability().IsSeller {
		t.Error("Capability.IsSeller was lost during construction")
	}
	if vc.Capability().IsAdmin {
		t.Error("Capability.IsAdmin was set despite no is_admin in gin context")
	}
	if !vc.Lifecycle().IsHydrated() {
		t.Error("authenticated viewer lifecycle must be hydrated through Identity query contract")
	}
	if reader.calls != 1 {
		t.Errorf("identity reader calls = %d; want 1", reader.calls)
	}
	rel := vc.Relationship()
	if rel.IsHydrated() {
		t.Error("AuthenticatedViewer relationship must be unhydrated until WithRelationship attaches a resolved set")
	}
}

// TestConstructSearchPostViewerContext_LegacyKeyRejected verifies that a
// legacy "userID" key alone does NOT authenticate.
func TestConstructSearchPostViewerContext_LegacyKeyRejected(t *testing.T) {
	userID := uuid.New()
	c := newTestGinContext(map[string]interface{}{
		"userID": userID,
	})

	vc := constructSearchPostViewerContext(c, fakeTx{}, activeMockReader(userID))
	if !vc.IsAnonymous() {
		t.Fatal("Legacy userID key alone must produce AnonymousViewer")
	}
}

// TestConstructSearchPostViewerContext_Immutable verifies that the
// returned ViewerContext does not capture the gin context.
func TestConstructSearchPostViewerContext_Immutable(t *testing.T) {
	userID := uuid.New()
	c := newTestGinContext(map[string]interface{}{
		"user_id": userID,
	})

	vc := constructSearchPostViewerContext(c, fakeTx{}, activeMockReader(userID))

	c.Set("user_id", uuid.New())
	c.Set("is_admin", true)

	if vc.Identity().CanonicalUserID != userID {
		t.Error("ViewerContext mutated by post-construction gin context change — violates §8.3")
	}
	if vc.Capability().IsAdmin {
		t.Error("Capability.IsAdmin was added by post-construction gin context change — violates §8.3")
	}
}

// ============================================================================
// Lifecycle hydration tests
// ============================================================================

func TestViewerLifecycle_ActiveViewer(t *testing.T) {
	userID := uuid.New()
	c := newTestGinContext(map[string]interface{}{"user_id": userID})
	reader := readerWithLifecycle(map[uuid.UUID]identityquery.UserLifecycleFacts{
		userID: {AccountStatus: "active"},
	})

	vc := constructSearchPostViewerContext(c, fakeTx{}, reader)

	if vc.IsAnonymous() {
		t.Fatal("Active viewer produced AnonymousViewer")
	}
	if !vc.Lifecycle().IsHydrated() {
		t.Error("Active viewer lifecycle: IsHydrated()=false; want true")
	}
	if vc.Lifecycle().State != viewercontext.PublicLifecycleStateActive {
		t.Errorf("Active viewer lifecycle.State = %q; want %q", vc.Lifecycle().State, viewercontext.PublicLifecycleStateActive)
	}
}

func TestViewerLifecycle_SuspendedViewer(t *testing.T) {
	userID := uuid.New()
	c := newTestGinContext(map[string]interface{}{"user_id": userID})
	reader := readerWithLifecycle(map[uuid.UUID]identityquery.UserLifecycleFacts{
		userID: {AccountStatus: "suspended"},
	})

	vc := constructSearchPostViewerContext(c, fakeTx{}, reader)

	if !vc.Lifecycle().IsHydrated() {
		t.Error("Suspended viewer lifecycle: IsHydrated()=false; want true")
	}
	if vc.Lifecycle().State != viewercontext.PublicLifecycleStateUnavailable {
		t.Errorf("Suspended viewer lifecycle.State = %q; want %q", vc.Lifecycle().State, viewercontext.PublicLifecycleStateUnavailable)
	}
}

func TestViewerLifecycle_BannedViewer(t *testing.T) {
	userID := uuid.New()
	c := newTestGinContext(map[string]interface{}{"user_id": userID})
	reader := readerWithLifecycle(map[uuid.UUID]identityquery.UserLifecycleFacts{
		userID: {AccountStatus: "banned"},
	})

	vc := constructSearchPostViewerContext(c, fakeTx{}, reader)

	if !vc.Lifecycle().IsHydrated() {
		t.Error("Banned viewer lifecycle: IsHydrated()=false; want true")
	}
	if vc.Lifecycle().State != viewercontext.PublicLifecycleStateUnavailable {
		t.Errorf("Banned viewer lifecycle.State = %q; want %q", vc.Lifecycle().State, viewercontext.PublicLifecycleStateUnavailable)
	}
}

func TestViewerLifecycle_DeletedAtPresent(t *testing.T) {
	userID := uuid.New()
	c := newTestGinContext(map[string]interface{}{"user_id": userID})
	reader := readerWithLifecycle(map[uuid.UUID]identityquery.UserLifecycleFacts{
		userID: {AccountStatus: "active", IsDeleted: true},
	})

	vc := constructSearchPostViewerContext(c, fakeTx{}, reader)

	if !vc.Lifecycle().IsHydrated() {
		t.Error("Soft-deleted viewer lifecycle: IsHydrated()=false; want true")
	}
	if vc.Lifecycle().State != viewercontext.PublicLifecycleStateRemoved {
		t.Errorf("Soft-deleted viewer lifecycle.State = %q; want %q", vc.Lifecycle().State, viewercontext.PublicLifecycleStateRemoved)
	}
}

func TestViewerLifecycle_IdentityQueryError(t *testing.T) {
	userID := uuid.New()
	c := newTestGinContext(map[string]interface{}{"user_id": userID})
	reader := &fakeIdentityReader{err: errors.New("simulated identity query error")}

	vc := constructSearchPostViewerContext(c, fakeTx{}, reader)

	if vc == nil {
		t.Fatal("constructSearchPostViewerContext returned nil on DB error — must continue without HTTP failure")
	}
	if vc.IsAnonymous() {
		t.Error("DB error must not degrade to AnonymousViewer — caller is authenticated")
	}
	if vc.Lifecycle().IsHydrated() {
		t.Error("DB error lifecycle: IsHydrated()=true; want false")
	}
}

func TestViewerLifecycle_MissingRow(t *testing.T) {
	userID := uuid.New()
	c := newTestGinContext(map[string]interface{}{"user_id": userID})
	reader := readerWithLifecycle(map[uuid.UUID]identityquery.UserLifecycleFacts{})

	vc := constructSearchPostViewerContext(c, fakeTx{}, reader)

	if vc == nil {
		t.Fatal("constructSearchPostViewerContext returned nil on missing row")
	}
	if vc.IsAnonymous() {
		t.Error("Missing row must not degrade to AnonymousViewer — caller is authenticated")
	}
	if vc.Lifecycle().IsHydrated() {
		t.Error("Missing row lifecycle: IsHydrated()=true; want false")
	}
}

func TestViewerLifecycle_AnonymousIsHydrated(t *testing.T) {
	c := newTestGinContext(nil)

	vc := constructSearchPostViewerContext(c, nil, nil)

	if !vc.IsAnonymous() {
		t.Fatal("Expected AnonymousViewer")
	}
	if !vc.Lifecycle().IsHydrated() {
		t.Error("AnonymousViewer lifecycle: IsHydrated()=false; want true (active by topology)")
	}
	if vc.Lifecycle().State != viewercontext.PublicLifecycleStateActive {
		t.Errorf("AnonymousViewer lifecycle.State = %q; want active", vc.Lifecycle().State)
	}
}

func TestViewerLifecycle_NilTxOrReader(t *testing.T) {
	userID := uuid.New()
	c := newTestGinContext(map[string]interface{}{"user_id": userID})

	vc := constructSearchPostViewerContext(c, nil, activeMockReader(userID))
	if vc == nil || vc.IsAnonymous() {
		t.Fatal("nil tx must keep authenticated viewer and return non-nil context")
	}
	if vc.Lifecycle().IsHydrated() {
		t.Error("nil tx lifecycle: IsHydrated()=true; want false")
	}

	vc = constructSearchPostViewerContext(c, fakeTx{}, nil)
	if vc == nil || vc.IsAnonymous() {
		t.Fatal("nil identity reader must keep authenticated viewer and return non-nil context")
	}
	if vc.Lifecycle().IsHydrated() {
		t.Error("nil reader lifecycle: IsHydrated()=true; want false")
	}
}

func TestHydrateSearchPostTargetContext_UsesIdentityQueryContract(t *testing.T) {
	authorID := uuid.New()
	postID := uuid.New()
	reader := readerWithLifecycle(map[uuid.UUID]identityquery.UserLifecycleFacts{
		authorID: {AccountStatus: "suspended"},
	})
	tc := hydrateSearchPostTargetContext(context.Background(), nil, reader, nil, nil)
	if tc == nil || !tc.AuthorLifecycleHydrated() || !tc.PostModerationHydrated() {
		t.Fatal("empty candidate hydration must remain hydrated-empty")
	}

	out := batchHydrateAuthorLifecycle(
		context.Background(),
		fakeTx{},
		reader,
		[]uuid.UUID{authorID, uuid.New()},
	)
	if out[authorID] != viewercontext.PublicLifecycleStateUnavailable {
		t.Errorf("author lifecycle = %q; want unavailable", out[authorID])
	}
	if _, ok := out[postID]; ok {
		t.Error("unknown author must not appear in lifecycle map")
	}
}

func TestHydratePostAuthorLifecycle_UsesIdentityQueryContract(t *testing.T) {
	authorID := uuid.New()
	reader := readerWithLifecycle(map[uuid.UUID]identityquery.UserLifecycleFacts{
		authorID: {AccountStatus: "active", IsDeleted: true},
	})
	posts := []*entity.PostPreview{{
		ID:       uuid.New(),
		AuthorID: authorID,
	}}

	out := hydratePostAuthorLifecycle(context.Background(), fakeTx{}, reader, posts)
	if out[authorID] != string(viewercontext.PublicLifecycleStateRemoved) {
		t.Fatalf("author lifecycle = %q; want removed", out[authorID])
	}
	if got := hydratePostAuthorLifecycle(context.Background(), fakeTx{}, nil, posts); len(got) != 0 {
		t.Fatal("nil identity reader must fail open with empty lifecycle map")
	}
}

type fakePostModerationReader struct {
	moderation map[uuid.UUID]bool
	err        error
	calls      int
}

func (f *fakePostModerationReader) IsMediaReferenced(context.Context, string) (bool, error) {
	return false, nil
}

func (f *fakePostModerationReader) GetPostModerationFacts(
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

var _ postquery.Reader = (*fakePostModerationReader)(nil)

type fakeGraphReader struct {
	blocked map[uuid.UUID]bool
	err     error
	calls   int
	viewer  uuid.UUID
}

func (f *fakeGraphReader) GetBidirectionalBlockedUserIDs(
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

var _ graphquery.Reader = (*fakeGraphReader)(nil)

func TestHydrateSearchPostTargetContext_UsesPostModerationContract(t *testing.T) {
	authorID := uuid.New()
	visibleID, hiddenID := uuid.New(), uuid.New()
	identityReader := readerWithLifecycle(map[uuid.UUID]identityquery.UserLifecycleFacts{
		authorID: {AccountStatus: "active"},
	})
	postReader := &fakePostModerationReader{moderation: map[uuid.UUID]bool{
		visibleID: false,
		hiddenID:  true,
	}}
	posts := []*entity.PostPreview{
		{ID: visibleID, AuthorID: authorID},
		{ID: hiddenID, AuthorID: authorID},
	}

	tc := hydrateSearchPostTargetContext(context.Background(), fakeTx{}, identityReader, postReader, posts)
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

	// Query failure preserves the fail-open empty overlay behavior.
	failed := &fakePostModerationReader{err: errors.New("db failure")}
	tc = hydrateSearchPostTargetContext(context.Background(), fakeTx{}, identityReader, failed, posts)
	if _, ok := tc.PostModeration(visibleID); ok {
		t.Fatal("query failure must produce empty moderation map")
	}
}

func TestHydrateSearchPostRelationship_UsesGraphQueryContract(t *testing.T) {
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
	posts := []*entity.PostPreview{
		{ID: uuid.New(), AuthorID: blockedID},
		{ID: uuid.New(), AuthorID: allowedID},
	}
	graphReader := &fakeGraphReader{blocked: map[uuid.UUID]bool{blockedID: true}}

	got := hydrateSearchPostRelationship(context.Background(), fakeTx{}, graphReader, vc, posts)
	if graphReader.calls != 1 || graphReader.viewer != viewerID {
		t.Fatalf("graph query calls=%d viewer=%v", graphReader.calls, graphReader.viewer)
	}
	if !got.Relationship().IsHydrated() {
		t.Fatal("relationship overlay must be hydrated")
	}
	if !got.Relationship().IsBlocked(blockedID) || got.Relationship().IsBlocked(allowedID) {
		t.Fatal("relationship overlay does not match bidirectional block facts")
	}

	failed := &fakeGraphReader{err: errors.New("graph failure")}
	if got := hydrateSearchPostRelationship(context.Background(), fakeTx{}, failed, vc, posts); got.Relationship().IsHydrated() {
		t.Fatal("graph query failure must leave relationship unhydrated")
	}
	if got := hydrateSearchPostRelationship(context.Background(), fakeTx{}, nil, vc, posts); got.Relationship().IsHydrated() {
		t.Fatal("nil graph reader must leave relationship unhydrated")
	}
}
