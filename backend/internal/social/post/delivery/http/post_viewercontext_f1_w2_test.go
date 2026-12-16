package http

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/governance/viewercontext"
)

// F1-W2 — Content surface ViewerContext constructor behavior pin.
// Both /posts/:id and /users/:id/posts share buildContentSurfaceViewerContext;
// the per-symbol tests exercise the public entry points so future
// divergence between the two constructors fails loudly.

func newPostTestGinContext(t *testing.T, path string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", path, nil)
	return c
}

// ---- /posts/:id ----

func TestConstructPostDetailViewerContext_AnonymousOnMissingUserID(t *testing.T) {
	c := newPostTestGinContext(t, "/api/v1/posts/abc")
	vc := constructPostDetailViewerContext(c, nil, zap.NewNop())
	if vc == nil {
		t.Fatal("expected non-nil ViewerContext")
	}
	if !vc.IsAnonymous() {
		t.Fatal("/posts/:id is anonymous-permissive; missing userID must yield AnonymousViewer")
	}
	if vc.Identity().CanonicalUserID != uuid.Nil {
		t.Fatalf("anonymous derived userID = %v, want uuid.Nil (preserves handler semantics)", vc.Identity().CanonicalUserID)
	}
}

func TestConstructPostDetailViewerContext_AnonymousOnNilUUID(t *testing.T) {
	c := newPostTestGinContext(t, "/api/v1/posts/abc")
	c.Set("user_id", uuid.Nil)
	vc := constructPostDetailViewerContext(c, nil, zap.NewNop())
	if !vc.IsAnonymous() {
		t.Fatal("nil UUID must yield AnonymousViewer per F6")
	}
}

func TestConstructPostDetailViewerContext_AuthenticatedOnValidUUID(t *testing.T) {
	c := newPostTestGinContext(t, "/api/v1/posts/abc")
	uid := uuid.New()
	c.Set("user_id", uid)
	c.Set("is_admin", true)
	vc := constructPostDetailViewerContext(c, nil, zap.NewNop())
	if vc.IsAnonymous() {
		t.Fatal("expected AuthenticatedViewer when valid UUID in gin context")
	}
	if vc.Identity().CanonicalUserID != uid {
		t.Fatalf("CanonicalUserID = %v, want %v", vc.Identity().CanonicalUserID, uid)
	}
	if !vc.Capability().IsAdmin {
		t.Fatal("is_admin capability did not propagate")
	}
}

// ---- /users/:id/posts ----

func TestConstructUserPostViewerContext_AnonymousOnMissingUserID(t *testing.T) {
	c := newPostTestGinContext(t, "/api/v1/users/abc/posts")
	vc := constructUserPostViewerContext(c, nil, zap.NewNop())
	if !vc.IsAnonymous() {
		t.Fatal("/users/:id/posts is anonymous-permissive; missing userID must yield AnonymousViewer")
	}
	if vc.Identity().CanonicalUserID != uuid.Nil {
		t.Fatalf("anonymous derived userID = %v, want uuid.Nil (preserves block-skip semantics)", vc.Identity().CanonicalUserID)
	}
}

func TestConstructUserPostViewerContext_AuthenticatedOnValidUUID(t *testing.T) {
	c := newPostTestGinContext(t, "/api/v1/users/abc/posts")
	uid := uuid.New()
	c.Set("user_id", uid)
	vc := constructUserPostViewerContext(c, nil, zap.NewNop())
	if vc.IsAnonymous() {
		t.Fatal("expected AuthenticatedViewer when valid UUID in gin context")
	}
	if vc.Identity().CanonicalUserID != uid {
		t.Fatalf("CanonicalUserID = %v, want %v", vc.Identity().CanonicalUserID, uid)
	}
}

// ---- Shared invariants ----

func TestPostConstructors_LifecycleHydratedFalseOnNilTx(t *testing.T) {
	for _, tc := range []struct {
		name string
		ctor func(*gin.Context, interface{}) *viewercontext.ViewerContext
	}{
		{"posts/:id", func(c *gin.Context, _ interface{}) *viewercontext.ViewerContext {
			return constructPostDetailViewerContext(c, nil, zap.NewNop())
		}},
		{"users/:id/posts", func(c *gin.Context, _ interface{}) *viewercontext.ViewerContext {
			return constructUserPostViewerContext(c, nil, zap.NewNop())
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newPostTestGinContext(t, "/api/v1/test")
			c.Set("user_id", uuid.New())
			vc := tc.ctor(c, nil)
			// F1-W3B contract: viewer lifecycle IS hydrated inline, but
			// hydratePostDetailViewerLifecycle returns hydrated=false
			// when tx is nil (the pre-WithTx anonymous-permissive
			// construction path and unit tests with no DB). The
			// evaluator + fail-CLOSED detail adapter then 404 in enforce
			// mode per doctrine §8.5 — semantically equivalent to the
			// pre-W3B state at this construction site.
			if vc.Lifecycle().IsHydrated() {
				t.Fatal("nil tx must yield hydrated=false lifecycle overlay")
			}
		})
	}
}

func TestPostConstructors_SurfaceIsPublicDiscovery(t *testing.T) {
	c := newPostTestGinContext(t, "/api/v1/test")
	c.Set("user_id", uuid.New())
	for name, vc := range map[string]*viewercontext.ViewerContext{
		"posts/:id":       constructPostDetailViewerContext(c, nil, zap.NewNop()),
		"users/:id/posts": constructUserPostViewerContext(c, nil, zap.NewNop()),
	} {
		if vc.Surface() != viewercontext.SurfacePublicDiscovery {
			t.Fatalf("%s surface = %v, want %v", name, vc.Surface(), viewercontext.SurfacePublicDiscovery)
		}
	}
}

func TestPostConstructors_RejectLegacyUserIDKey(t *testing.T) {
	// TASK04 canonical contract: user_id is the sole identity key.
	// A gin context carrying ONLY the legacy "userID" key must yield
	// AnonymousViewer — the legacy key is ignored.
	for _, tc := range []struct {
		name string
		ctor func(*gin.Context) *viewercontext.ViewerContext
	}{
		{"posts/:id", func(c *gin.Context) *viewercontext.ViewerContext {
			return constructPostDetailViewerContext(c, nil, zap.NewNop())
		}},
		{"users/:id/posts", func(c *gin.Context) *viewercontext.ViewerContext {
			return constructUserPostViewerContext(c, nil, zap.NewNop())
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newPostTestGinContext(t, "/api/v1/test")
			uid := uuid.New()
			c.Set("userID", uid) // legacy key only; must be ignored
			vc := tc.ctor(c)
			if !vc.IsAnonymous() {
				t.Fatal("constructor must reject legacy 'userID' key (AnonymousViewer expected)")
			}
		})
	}
}
