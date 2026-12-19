package mediastaging

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hishumi/backend/pkg/db"
)

// Meta is the platform-owned staging metadata for one storage key.
type Meta struct {
	UserID   uuid.UUID
	IntentID string
	Exists   bool
}

// Store is the owner-domain authority for all media_staging mutations and
// reads. Background workers call this contract instead of issuing SQL against
// the Platform staging table directly.
type Store struct {
	db *db.DB
}

// NewStore constructs the staging store from the db facade.
func NewStore(database *db.DB) *Store {
	return &Store{db: database}
}

// LoadMeta loads the staging metadata for a key. Missing rows report
// Exists=false with no error.
func (s *Store) LoadMeta(ctx context.Context, storageKey string) (Meta, error) {
	var meta Meta
	if s == nil || s.db == nil {
		return meta, errors.New("mediastaging: database is not configured")
	}
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT user_id, intent_id FROM media_staging WHERE storage_key = $1`,
			storageKey,
		).Scan(&meta.UserID, &meta.IntentID)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Meta{}, nil
		}
		return Meta{}, err
	}
	meta.Exists = true
	return meta, nil
}

// ClaimExpired atomically claims one expired, unclaimed (or stale-claimed)
// staging row for reclaim. Returns claimed=true only when THIS call took
// ownership of the row.
func (s *Store) ClaimExpired(ctx context.Context, storageKey string) (bool, error) {
	if s == nil || s.db == nil {
		return false, errors.New("mediastaging: database is not configured")
	}
	var claimed bool
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE media_staging
			SET claimed_at = now()
			WHERE storage_key = $1
			  AND expires_at < now()
			  AND (claimed_at IS NULL OR claimed_at < now() - INTERVAL '1 hour')
		`, storageKey)
		if err != nil {
			return err
		}
		claimed = tag.RowsAffected() > 0
		return nil
	})
	if err != nil {
		return false, err
	}
	return claimed, nil
}

// ReleaseClaim clears claimed_at after a failed S3 delete so the next run can
// retry immediately.
func (s *Store) ReleaseClaim(ctx context.Context, storageKey string) error {
	if s == nil || s.db == nil {
		return errors.New("mediastaging: database is not configured")
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx,
			`UPDATE media_staging SET claimed_at = NULL WHERE storage_key = $1`,
			storageKey,
		)
		return err
	})
}

// FinalizeClaim removes the staging row after a confirmed S3 delete.
func (s *Store) FinalizeClaim(ctx context.Context, storageKey string) error {
	if s == nil || s.db == nil {
		return errors.New("mediastaging: database is not configured")
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx,
			`DELETE FROM media_staging WHERE storage_key = $1`,
			storageKey,
		)
		return err
	})
}

// ListDeadClaimedKeys lists staging rows that are claimed and expired and
// whose claim is older than the retry timeout (crash recovery candidates).
func (s *Store) ListDeadClaimedKeys(ctx context.Context) ([]string, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("mediastaging: database is not configured")
	}
	var keys []string
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT storage_key FROM media_staging
			WHERE claimed_at IS NOT NULL
			  AND expires_at < now()
			  AND claimed_at < now() - INTERVAL '1 hour'
		`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err != nil {
				return err
			}
			keys = append(keys, k)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return keys, nil
}
