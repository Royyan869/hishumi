//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/pkg/testdb"
)

// TestPostMentionedUsersLegacyIsGone proves the actual schema
// in the canonical baseline: the legacy table is absent while the one
// Mention authority and Tag People remain.
func TestPostMentionedUsersLegacyIsGone(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	pool := tdb.Pool()

	var legacyExists bool
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = 'post_mentioned_users'
		)
	`).Scan(&legacyExists))
	require.False(t, legacyExists, "legacy post_mentioned_users must not exist")

	for _, required := range []string{"mention_occurrences", "post_tagged_users"} {
		var exists bool
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = 'public' AND table_name = $1
			)
		`, required).Scan(&exists))
		require.True(t, exists, "%s must remain", required)
	}
}
