package query

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestGetPostModerationFacts_EmptyInputReturnsEmptyMap(t *testing.T) {
	reader := NewPostgresReader(nil)
	got, err := reader.GetPostModerationFacts(context.Background(), nil, nil)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestGetPostModerationFacts_MissingDatabaseFailsClosed(t *testing.T) {
	reader := NewPostgresReader(nil)
	var got map[uuid.UUID]bool
	var err error
	require.NotPanics(t, func() {
		got, err = reader.GetPostModerationFacts(context.Background(), nil, []uuid.UUID{uuid.New()})
	})
	require.Error(t, err)
	require.Nil(t, got)
}
