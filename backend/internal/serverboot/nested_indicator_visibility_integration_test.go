//go:build integration

package serverboot

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/stretchr/testify/require"
)

// TestNestedIndicatorVisibility_CanonicalBoundary proves the depth-1 nested
// indicator contract AT THE CANONICAL BOUNDARY: chat occurrence → the single
// message→identity adapter → the ONE canonical resolver.
//
// It replaces the deleted `unified_share_depth1_final_evidence_test.go`, which
// asserted the nested rule through internal seams of the removed chat content
// resolver. The rule itself is unchanged:
//
//   - a nested indicator is identity only (type + id), never a second envelope;
//   - it is emitted ONLY when the viewer may view the nested resource, evaluated
//     by the SAME authority the outer resource used (content visibility for
//     content; profile lifecycle+block for profile; the shared commerce
//     view-access evaluators for for_sale/auction);
//   - an unavailable or non-viewable nested target yields NO indicator — it is
//     omitted, so no private/deleted/blocked resource is ever leaked through a
//     nested badge.
//
// Every case goes through `fx.resolve` (the adapter), which is exactly what the
// chat HTTP surface uses.
func TestNestedIndicatorVisibility_CanonicalBoundary(t *testing.T) {
	fx := newPostProjectionFixture(t)
	ctx := context.Background()

	viewerID := fx.seedUser(t, "active", nil, "nested_viewer", nil)
	otherAuthorID := fx.seedUser(t, "active", nil, "nested_other_author", nil)

	// seedPrimary creates the OUTER content (public, active, authored by
	// otherAuthorID) whose canonical occurrence points at nestedTargetID.
	seedPrimary := func(t *testing.T, nestedTargetID uuid.UUID) uuid.UUID {
		t.Helper()
		ref := json.RawMessage(fmt.Sprintf(`{"targetType":"post","targetId":"%s"}`, nestedTargetID))
		return fx.seedPost(
			t, otherAuthorID, entity.VisibilityPublic, entity.StatusActive, false,
			nil, nil, time.Now().UTC(), ref, nil,
		)
	}

	// indicatorFor resolves the outer content through the chat adapter and
	// returns the nested indicator the payload carries (nil when omitted).
	indicatorFor := func(t *testing.T, primaryID uuid.UUID) *chatApp.NestedResourceIndicator {
		t.Helper()
		occurrences := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
			uuid.New(): newPostOccurrence(uuid.New(), primaryID),
		}
		projections, err := fx.resolve(ctx, viewerID, occurrences)
		require.NoError(t, err)
		require.Len(t, projections, 1)
		for _, proj := range projections {
			payload := requireLivePostProjection(t, proj)
			return payload.NestedResource
		}
		return nil
	}

	t.Run("public nested content is indicated", func(t *testing.T) {
		nested := fx.seedPost(t, otherAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, time.Now().UTC(), nil, nil)
		primary := seedPrimary(t, nested)

		requireNestedResourceIndicator(t, indicatorFor(t, primary), chatEntity.ResourceOccurrenceResourceTypePost, nested)
	})

	t.Run("owners own private nested content is indicated", func(t *testing.T) {
		// Viewer OWNs the nested content, so a private nested target is visible.
		nested := fx.seedPost(t, viewerID, entity.VisibilityPrivate, entity.StatusActive, false, nil, nil, time.Now().UTC(), nil, nil)
		primary := seedPrimary(t, nested)

		requireNestedResourceIndicator(t, indicatorFor(t, primary), chatEntity.ResourceOccurrenceResourceTypePost, nested)
	})

	t.Run("another authors private nested content is not indicated", func(t *testing.T) {
		nested := fx.seedPost(t, otherAuthorID, entity.VisibilityPrivate, entity.StatusActive, false, nil, nil, time.Now().UTC(), nil, nil)
		primary := seedPrimary(t, nested)

		require.Nil(t, indicatorFor(t, primary), "a private nested resource must never leak")
	})

	t.Run("followers_only nested content without follow is not indicated", func(t *testing.T) {
		nested := fx.seedPost(t, otherAuthorID, entity.VisibilityFollowersOnly, entity.StatusActive, false, nil, nil, time.Now().UTC(), nil, nil)
		primary := seedPrimary(t, nested)

		require.Nil(t, indicatorFor(t, primary))
	})

	t.Run("followers_only nested content with follow is indicated", func(t *testing.T) {
		authorID := fx.seedUser(t, "active", nil, "nested_followed_author", nil)
		nested := fx.seedPost(t, authorID, entity.VisibilityFollowersOnly, entity.StatusActive, false, nil, nil, time.Now().UTC(), nil, nil)
		primary := seedPrimary(t, nested)
		fx.seedFollow(t, viewerID, authorID)

		requireNestedResourceIndicator(t, indicatorFor(t, primary), chatEntity.ResourceOccurrenceResourceTypePost, nested)
	})

	t.Run("deleted nested content is not indicated", func(t *testing.T) {
		deletedAt := time.Now().UTC()
		nested := fx.seedPost(t, otherAuthorID, entity.VisibilityPublic, entity.StatusDeleted, false, &deletedAt, nil, time.Now().UTC(), nil, nil)
		primary := seedPrimary(t, nested)

		require.Nil(t, indicatorFor(t, primary))
	})

	t.Run("hidden nested content is not indicated", func(t *testing.T) {
		nested := fx.seedPost(t, otherAuthorID, entity.VisibilityPublic, entity.StatusActive, true, nil, nil, time.Now().UTC(), nil, nil)
		primary := seedPrimary(t, nested)

		require.Nil(t, indicatorFor(t, primary))
	})

	t.Run("inactive nested author lifecycle is not indicated", func(t *testing.T) {
		suspendedAuthorID := fx.seedUser(t, "suspended", nil, "nested_suspended_author", nil)
		nested := fx.seedPost(t, suspendedAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, time.Now().UTC(), nil, nil)
		primary := seedPrimary(t, nested)

		require.Nil(t, indicatorFor(t, primary))
	})

	t.Run("blocked nested author is not indicated", func(t *testing.T) {
		blockedAuthorID := fx.seedUser(t, "active", nil, "nested_blocked_author", nil)
		nested := fx.seedPost(t, blockedAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, time.Now().UTC(), nil, nil)
		primary := seedPrimary(t, nested)
		fx.seedBlock(t, viewerID, blockedAuthorID)

		require.Nil(t, indicatorFor(t, primary))
	})

	// NOTE: a "nested target row missing" case is deliberately NOT seeded here.
	// `post_resource_occurrences.post_source_id` is an FK with ON DELETE
	// RESTRICT, so an occurrence can never point at a non-existent content row —
	// the database makes the state unrepresentable. Unavailability is covered by
	// the deleted / hidden / inactive-lifecycle / blocked cases above, and the
	// missing-ROW tombstone path for the OUTER resource is covered by
	// TestContentProjectionResolver_MissingSourceRow_IsTombstone.
}
