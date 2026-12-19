//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// TestArchiveBatch_PreservesDeadLetterMetadata proves migration 000181's new
// outbox columns survive archival instead of being silently dropped when a
// replayed event eventually succeeds and ages out.
func TestArchiveBatch_PreservesDeadLetterMetadata(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	appDB := db.NewFromPool(tdb.Pool())
	repo := NewOutboxArchiveRepository(appDB)

	eventID := uuid.New()
	deadLetterAt := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Microsecond)
	oldCreatedAt := time.Now().UTC().AddDate(0, 0, -31)
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO outbox (
			id, aggregate_type, aggregate_id, event_type, event_version, producer, payload,
			status, retry_count, next_attempt_at, idempotency_key,
			last_error, dead_letter_at, created_at, updated_at
		) VALUES ($1, 'test', $1, 'test.archived', 1, 'test', '{"x":1}', 'succeeded', 5, NULL, $2,
		          'prior dead-letter error', $3, $4, $4)
	`, eventID, "test.archived."+eventID.String(), deadLetterAt, oldCreatedAt)
	require.NoError(t, err)

	var archived int
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		var archiveErr error
		archived, archiveErr = repo.ArchiveBatch(ctx, tx, 30, 10)
		return archiveErr
	}))
	require.Equal(t, 1, archived)

	var storedError string
	var storedDeadLetterAt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COALESCE(last_error, ''), dead_letter_at
		FROM outbox_archive WHERE id = $1
	`, eventID).Scan(&storedError, &storedDeadLetterAt))
	require.Equal(t, "prior dead-letter error", storedError)
	require.NotNil(t, storedDeadLetterAt)
	require.WithinDuration(t, deadLetterAt, *storedDeadLetterAt, time.Microsecond)
}
