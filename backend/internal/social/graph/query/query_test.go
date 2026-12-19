package query

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestGetBidirectionalBlockedUserIDs_AnonymousOrEmptyReturnsEmptyWithoutDB(t *testing.T) {
	reader := NewPostgresReader(nil)
	got, err := reader.GetBidirectionalBlockedUserIDs(context.Background(), nil, uuid.Nil, []uuid.UUID{uuid.New()})
	require.NoError(t, err)
	require.Empty(t, got)

	got, err = reader.GetBidirectionalBlockedUserIDs(context.Background(), nil, uuid.New(), nil)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestGetBidirectionalBlockedUserIDs_MissingDatabaseFailsClosed(t *testing.T) {
	reader := NewPostgresReader(nil)
	var got map[uuid.UUID]bool
	var err error
	require.NotPanics(t, func() {
		got, err = reader.GetBidirectionalBlockedUserIDs(
			context.Background(), nil, uuid.New(), []uuid.UUID{uuid.New()},
		)
	})
	require.Error(t, err)
	require.Nil(t, got)
}
