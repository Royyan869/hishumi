package http

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/pkg/publiccard"
	postApp "github.com/hishumi/backend/internal/social/post/application"
)

func TestAttachTaggedUsersToResponseKeepsIndependentListAndCount(t *testing.T) {
	userID := uuid.New()
	views := []postApp.TaggedUserView{
		{
			User:     publiccard.NewWithLifecycle(userID, "gigi", nil, "active"),
			Position: 0,
		},
	}
	resp := PostResponse{}
	attachTaggedUsersToResponse(&resp, views, 4)

	require.Equal(t, 4, resp.TaggedUserCount)
	require.Len(t, resp.TaggedUsers, 1)
	require.Equal(t, userID, resp.TaggedUsers[0].UserID)
	require.Equal(t, "gigi", resp.TaggedUsers[0].Username)
	require.Equal(t, 0, resp.TaggedUsers[0].Position)
	require.NotNil(t, resp.TaggedUsers[0].Lifecycle)
	require.Equal(t, "active", *resp.TaggedUsers[0].Lifecycle)
	require.Empty(t, resp.Mentions)
}
