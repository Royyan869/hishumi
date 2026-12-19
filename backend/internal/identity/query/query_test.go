package query

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestGetUsersLifecycleFacts_EmptyInputReturnsEmptyMap(t *testing.T) {
	reader := NewPostgresReader(nil)
	got, err := reader.GetUsersLifecycleFacts(context.Background(), nil, nil)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestGetUsersLifecycleFacts_MissingDatabaseFailsClosed(t *testing.T) {
	reader := NewPostgresReader(nil)
	var got map[uuid.UUID]UserLifecycleFacts
	var err error
	require.NotPanics(t, func() {
		got, err = reader.GetUsersLifecycleFacts(context.Background(), nil, []uuid.UUID{uuid.New()})
	})
	require.Error(t, err)
	require.Nil(t, got)
}
