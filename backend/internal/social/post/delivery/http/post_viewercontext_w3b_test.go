package http

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/governance/viewercontext"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
)

// F1-W3B — handler-boundary hydrator unit tests for /posts/:id.
//
// These tests pin the nil-tx / empty-input / anonymous-viewer / self-
// authored failure-mode contract so the canonical hydrators stay safe
// when invoked outside an integration suite. DB-dependent paths are
// covered in the integration tests already.

func TestHydratePostDetailViewerLifecycle_NilTxReturnsUnhydrated(t *testing.T) {
	lc := hydratePostDetailViewerLifecycle(context.Background(), nil, uuid.New(), zap.NewNop())
	if lc.IsHydrated() {
		t.Error("nil tx must yield hydrated=false; the evaluator then UNKNOWNs and the fail-CLOSED adapter 404s")
	}
}

func TestHydratePostDetailViewerLifecycle_NilUUIDReturnsUnhydrated(t *testing.T) {
	lc := hydratePostDetailViewerLifecycle(context.Background(), nil, uuid.Nil, zap.NewNop())
	if lc.IsHydrated() {
		t.Error("nil viewer UUID must yield hydrated=false")
	}
}

func TestHydratePostDetailTargetContext_NilPostReturnsHydratedEmpty(t *testing.T) {
	tc := hydratePostDetailTargetContext(context.Background(), nil, nil, zap.NewNop())
	if tc == nil {
		t.Fatal("expected non-nil TC")
	}
	if !tc.AuthorLifecycleHydrated() {
		t.Error("nil-content TC must report AuthorLifecycle hydrated (empty)")
	}
	if !tc.PostModerationHydrated() {
		t.Error("nil-content TC must report PostModeration hydrated (empty)")
	}
}

func TestHydratePostDetailTargetContext_NilTxFallsBackToEntityHidden(t *testing.T) {
	post := &postentity.Post{
		ID:       uuid.New(),
		AuthorID: uuid.New(),
		Status:   postentity.StatusActive,
		IsHidden: true,
	}
	tc := hydratePostDetailTargetContext(context.Background(), nil, post, zap.NewNop())
	if !tc.PostModerationHydrated() {
		t.Fatal("PostModeration must be hydrated even on nil tx (fallback to entity flag)")
	}
	mod, ok := tc.PostModeration(post.ID)
	if !ok {
		t.Fatal("per-content lookup must succeed when entity-flag fallback is taken")
	}
	if mod != viewercontext.PostModerationStateHidden {
		t.Errorf("PostModeration = %q, want hidden (entity flag was IsHidden=true)", mod)
	}

	// Author lifecycle remains hydrated-empty (no DB to query).
	if !tc.AuthorLifecycleHydrated() {
		t.Error("AuthorLifecycle must report hydrated=true (empty map) when tx is nil")
	}
	if _, ok := tc.AuthorLifecycle(post.AuthorID); ok {
		t.Error("per-author lookup must be (_, false) when no DB was hit")
	}
}

func TestHydratePostDetailRelationship_AnonymousReturnsVCUnchanged(t *testing.T) {
	anon := viewercontext.NewAnonymous(viewercontext.SurfacePublicDiscovery, viewercontext.RequestOriginREST)
	post := &postentity.Post{ID: uuid.New(), AuthorID: uuid.New(), Status: postentity.StatusActive}
	got := hydratePostDetailRelationship(context.Background(), nil, anon, post, zap.NewNop())
	if got != anon {
		t.Error("anonymous VC must be returned unchanged (relationship is topology-empty)")
	}
}

func TestHydratePostDetailRelationship_NilVCReturnsNil(t *testing.T) {
	if got := hydratePostDetailRelationship(context.Background(), nil, nil, nil, zap.NewNop()); got != nil {
		t.Errorf("nil VC must return nil; got %v", got)
	}
}

func TestHydratePostDetailRelationship_NilPostAttachesEmptyHydratedSet(t *testing.T) {
	identity := viewercontext.IdentityOverlay{CanonicalUserID: uuid.New()}
	vc := viewercontext.NewAuthenticated(
		viewercontext.SurfacePublicDiscovery, viewercontext.RequestOriginREST,
		identity,
		viewercontext.NewLifecycleOverlay(viewercontext.PublicLifecycleStateActive, true),
		viewercontext.CapabilityOverlay{}, viewercontext.ModerationOverlay{},
	)
	got := hydratePostDetailRelationship(context.Background(), nil, vc, nil, zap.NewNop())
	if !got.Relationship().IsHydrated() {
		t.Error("nil-content hydration must yield IsHydrated()=true")
	}
}

func TestHydratePostDetailRelationship_SelfAuthoredShortCircuits(t *testing.T) {
	uid := uuid.New()
	identity := viewercontext.IdentityOverlay{CanonicalUserID: uid}
	vc := viewercontext.NewAuthenticated(
		viewercontext.SurfacePublicDiscovery, viewercontext.RequestOriginREST,
		identity,
		viewercontext.NewLifecycleOverlay(viewercontext.PublicLifecycleStateActive, true),
		viewercontext.CapabilityOverlay{}, viewercontext.ModerationOverlay{},
	)
	post := &postentity.Post{ID: uuid.New(), AuthorID: uid, Status: postentity.StatusActive}
	got := hydratePostDetailRelationship(context.Background(), nil, vc, post, zap.NewNop())
	if !got.Relationship().IsHydrated() {
		t.Error("self-authored hydration must yield IsHydrated()=true (cannot be blocked against self)")
	}
	if got.Relationship().IsBlocked(uid) {
		t.Error("self-authored must report IsBlocked(self)=false")
	}
}

func TestConstructPostDetailViewerContext_W3B_AuthenticatedWithNilTxStillHasIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/posts/abc", nil)
	uid := uuid.New()
	c.Set("user_id", uid)
	vc := constructPostDetailViewerContext(c, nil, zap.NewNop())
	if vc.IsAnonymous() {
		t.Fatal("auth path must yield AuthenticatedViewer even when tx is nil")
	}
	if vc.Identity().CanonicalUserID != uid {
		t.Errorf("CanonicalUserID = %v, want %v", vc.Identity().CanonicalUserID, uid)
	}
	if vc.Lifecycle().IsHydrated() {
		t.Error("nil-tx hydration must leave lifecycle unhydrated (fail-CLOSED trigger)")
	}
}

func TestConstructPostDetailViewerContext_W3B_CapabilityFallbackFromGin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/posts/abc", nil)
	c.Set("user_id", uuid.New())
	c.Set("is_admin", true)
	// No actor in context — falls back to gin-set capability flags.
	vc := constructPostDetailViewerContext(c, nil, zap.NewNop())
	if !vc.Capability().IsAdmin {
		t.Error("is_admin gin flag must propagate when actor middleware did not run")
	}
	// Block override has no gin fallback by design — must be false.
	if vc.Capability().HasBlockOverrideCapability {
		t.Error("HasBlockOverrideCapability must default false without actor capability binding")
	}
}
