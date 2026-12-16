package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCleanupScopeUsesAllPostsAndPostComments(t *testing.T) {
	queries := candidateQueries()
	require.Contains(t, queries["posts"], "cleanup_post_ids")
	require.Contains(t, queries["comments"], "cleanup_comment_ids")
	require.NotContains(t, queries["comments"], "users")

	steps := deleteSteps()
	require.NotEmpty(t, steps)
	for _, step := range steps {
		require.NotEmpty(t, step.table)
		require.NotEmpty(t, step.sql)
	}
	_ = context.Background()
}
