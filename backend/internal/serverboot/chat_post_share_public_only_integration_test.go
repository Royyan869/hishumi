//go:build integration

package serverboot

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	postEntity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/stretchr/testify/require"
)

// TASK 4 — backend authority at the HTTP write boundary. A Post that is not
// public must never become a chat share reference, regardless of who sends it
// and regardless of whether that sender may READ the Post.
func TestChatSharePost_PublicOnlyRealDB(t *testing.T) {
	fixture := newChatProjectionHTTPFixture(t)

	cases := []struct {
		name          string
		visibility    postEntity.Visibility
		senderIsOwner bool
	}{
		{name: "public, non-owner", visibility: postEntity.VisibilityPublic},
		{name: "followers_only, non-owner", visibility: postEntity.VisibilityFollowersOnly},
		{name: "private, sender owns the Post", visibility: postEntity.VisibilityPrivate, senderIsOwner: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// The author is always a distinct room participant; the "owner"
			// case means the SENDER owns the Post (the original author), who
			// may read it but still must not distribute it.
			sender := fixture.seedUser(t, "active", nil, uniqueUsername("sh-gate-sender"), nil, nil, nil)
			peer := fixture.seedUser(t, "active", nil, uniqueUsername("sh-gate-peer"), nil, nil, nil)
			room := fixture.seedRoom(t, sender, peer)
			postAuthor := peer
			if tc.senderIsOwner {
				postAuthor = sender
			}
			postID := fixture.seedPost(t, postAuthor, uniqueUsername("sh-gate-post"), tc.visibility)

			status, resp := fixture.doJSON(t, fixture.routerFor(sender), http.MethodPost,
				"/api/v1/chat/rooms/"+room.String()+"/messages",
				map[string]any{
					"message_type":    "text",
					"body":            "sharing this post",
					"idempotency_key": uniqueUsername("sh-gate-idem"),
					"resource_occurrence": map[string]any{
						"operation":     "share_to_chat",
						"resource_type": "post",
						"resource_id":   postID.String(),
					},
				},
			)

			if tc.visibility == postEntity.VisibilityPublic {
				require.Equal(t, http.StatusOK, status)
				msg, ok := resp["data"].(map[string]any)
				require.True(t, ok)
				occ := fixture.occurrenceForMessage(t, uuidMustParse(t, msg["id"].(string)))
				require.Equal(t, postID.String(), occ.Sources["post"])
				return
			}

			require.Equal(t, http.StatusForbidden, status)
			code, _ := resp["error"].(map[string]any)["code"].(string)
			require.Equal(t, "SHARE_ORIGINAL_NOT_PUBLIC", code)
		})
	}
}

func uuidMustParse(t *testing.T, s string) (u uuid.UUID) {
	t.Helper()
	var err error
	u, err = uuid.Parse(s)
	require.NoError(t, err)
	return u
}
