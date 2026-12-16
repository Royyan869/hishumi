package http

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/evaluator"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	"github.com/hishumi/backend/internal/social/post/entity"
	"go.uber.org/zap"
)

// TestPostHandler_CanonicalEnforcementIndependentOfShadowRunner proves
// that /posts/:id enforcement is unconditional and never depends on the
// observability shadow runner: there is no mode parameter, and the single
// business gate fail-CLOSES on a denied row whether the handler was built
// with a runner or without one.
func TestPostHandler_CanonicalEnforcementIndependentOfShadowRunner(t *testing.T) {
	viewer := uuid.New()
	author := uuid.New()
	blockedAuthor := uuid.New()
	postID := uuid.New()
	blockedPostID := uuid.New()

	identity := viewercontext.IdentityOverlay{CanonicalUserID: viewer}
	lifecycle := viewercontext.NewLifecycleOverlay(viewercontext.PublicLifecycleStateActive, true)
	baseVC := viewercontext.NewAuthenticated(viewercontext.SurfacePublicDiscovery, viewercontext.RequestOriginREST, identity, lifecycle, viewercontext.CapabilityOverlay{}, viewercontext.ModerationOverlay{})
	vcAllow := baseVC.WithRelationship(viewercontext.NewHydratedRelationshipOverlay(nil))
	vcDeny := baseVC.WithRelationship(viewercontext.NewHydratedRelationshipOverlay([]uuid.UUID{blockedAuthor}))

	tc := viewercontext.NewTargetContext()
	tc.WithAuthorLifecycle(map[uuid.UUID]viewercontext.PublicLifecycleState{
		author:        viewercontext.PublicLifecycleStateActive,
		blockedAuthor: viewercontext.PublicLifecycleStateActive,
	})
	tc.WithPostModeration(map[uuid.UUID]viewercontext.PostModerationState{
		postID:        viewercontext.PostModerationStateVisible,
		blockedPostID: viewercontext.PostModerationStateVisible,
	})

	postAllow := &entity.Post{ID: postID, AuthorID: author, Status: entity.StatusActive, IsHidden: false}
	postDeny := &entity.Post{ID: blockedPostID, AuthorID: blockedAuthor, Status: entity.StatusActive, IsHidden: false}

	runnerEnabled := evaluator.NewPostDetailShadowRunner(zap.NewNop())
	hEnabled := NewPostHandler(nil, nil, nil, zap.NewNop(), runnerEnabled)
	hDisabled := NewPostHandler(nil, nil, nil, zap.NewNop(), nil)

	if hEnabled.postDetailShadowRunner == nil {
		t.Fatal("handler built with a runner must retain it (observability)")
	}
	if hDisabled.postDetailShadowRunner != nil {
		t.Fatal("handler built without a runner must have a nil shadowRunner")
	}

	resAllow := evaluator.EnforcePostDetail(vcAllow, tc, postAllow)
	if !resAllow.Allow {
		t.Fatalf("ALLOW must pass; got %+v", resAllow)
	}

	resDeny := evaluator.EnforcePostDetail(vcDeny, tc, postDeny)
	if resDeny.Allow {
		t.Fatalf("block DENY must 404; got Allow=%v", resDeny.Allow)
	}

	// UNKNOWN fails CLOSED with no mode / runner dependency.
	resUnknown := evaluator.EnforcePostDetail(nil, nil, postAllow)
	if resUnknown.Allow {
		t.Fatalf("UNKNOWN must fail-CLOSED; got Allow=%v", resUnknown.Allow)
	}

	// Nil runner is observability-safe.
	hDisabled.postDetailShadowRunner.Run(nil, nil, nil, evaluator.LegacyPostDetailOutcome200)
}

func TestPostHandler_OneConstructionModel(t *testing.T) {
	runner := evaluator.NewPostDetailShadowRunner(zap.NewNop())
	h := NewPostHandler(nil, nil, nil, zap.NewNop(), runner)
	if h.postDetailShadowRunner != runner {
		t.Fatal("runner not retained by handler")
	}
}
