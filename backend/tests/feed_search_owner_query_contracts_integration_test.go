//go:build integration

package tests

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	graphquery "github.com/hishumi/backend/internal/social/graph/query"
	postquery "github.com/hishumi/backend/internal/social/post/query"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func TestFeedSearchOwnerQueryContracts_PostModerationAndGraphBlocks(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	seedUser := func() uuid.UUID {
		id := uuid.New()
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
			VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')
		`, id, "fb-"+id.String()[:8], id.String()+"@owner-query.test")
		require.NoError(t, err)
		return id
	}
	author := seedUser()
	viewer := seedUser()
	blockedAuthor := seedUser()
	otherUser := seedUser()

	visiblePost, hiddenPost := uuid.New(), uuid.New()
	now := time.Now()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO posts (id, author_id, status, caption, is_hidden, visibility, created_at, updated_at)
		VALUES
			($1, $3, 'active', 'visible', false, 'public', $4, $4),
			($2, $3, 'active', 'hidden', true, 'public', $4, $4)
	`, visiblePost, hiddenPost, author, now)
	require.NoError(t, err)

	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
		VALUES ($1, $2, NOW())
	`, blockedAuthor, viewer)
	require.NoError(t, err)

	dbConn := db.NewFromPool(tdb.Pool())
	postReader := postquery.NewPostgresReader(dbConn)
	graphReader := graphquery.NewPostgresReader(dbConn)
	missingPost, missingUser := uuid.New(), uuid.New()

	// Post moderation facts: owner-domain read-only projection.
	moderation, err := postReader.GetPostModerationFacts(ctx, nil, []uuid.UUID{visiblePost, hiddenPost, missingPost})
	require.NoError(t, err)
	visibleHidden, ok := moderation[visiblePost]
	require.True(t, ok)
	require.False(t, visibleHidden)
	hiddenHidden, ok := moderation[hiddenPost]
	require.True(t, ok)
	require.True(t, hiddenHidden)
	_, exists := moderation[missingPost]
	require.False(t, exists)

	tx, err := tdb.Pool().Begin(ctx)
	require.NoError(t, err)
	defer tx.Rollback(ctx) //nolint:errcheck
	moderationTx, err := postReader.GetPostModerationFacts(ctx, tx, []uuid.UUID{hiddenPost})
	require.NoError(t, err)
	require.True(t, moderationTx[hiddenPost])

	// Bidirectional block graph facts: candidate blocked viewer and viewer
	// blocked candidate are both returned; unrelated users are excluded.
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
		VALUES ($1, $2, NOW())
	`, viewer, otherUser)
	require.NoError(t, err)
	blocked, err := graphReader.GetBidirectionalBlockedUserIDs(
		ctx, nil, viewer, []uuid.UUID{blockedAuthor, otherUser, missingUser},
	)
	require.NoError(t, err)
	require.True(t, blocked[blockedAuthor], "candidate blocking viewer must be included")
	require.True(t, blocked[otherUser], "viewer blocking candidate must be included")
	_, exists = blocked[missingUser]
	require.False(t, exists)

	blockedTx, err := graphReader.GetBidirectionalBlockedUserIDs(ctx, tx, viewer, []uuid.UUID{blockedAuthor})
	require.NoError(t, err)
	require.True(t, blockedTx[blockedAuthor])

	// Existing Identity lifecycle contract remains the owner for user facts.
	identityReader := identityquery.NewPostgresReader(dbConn)
	lifecycle, err := identityReader.GetUsersLifecycleFacts(ctx, tx, []uuid.UUID{author})
	require.NoError(t, err)
	require.Equal(t, "active", lifecycle[author].AccountStatus)
}
