// Package mediastaging is the DB authority that separates
// creation-lifecycle media still needed by an active/retryable intent from
// media that is truly abandoned.
//
// Contract:
//   - Presign with creation_intent_id UPSERTs a row (live marker, TTL).
//   - Create handlers LOCK the intent's rows FOR SHARE inside the create
//     transaction (serializes against the orphan worker's expired claim)
//     and CONSUME them on success.
//   - The orphan worker deletes an S3 object ONLY after atomically claiming
//     (deleting) an EXPIRED staging row — a concurrent create that already
//     locked/consumed the row makes the claim a no-op.
package mediastaging

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/hishumi/backend/pkg/db"
)

// LockIntent share-locks every staging row for the intent so the worker's
// expired-claim DELETE blocks until this transaction commits or aborts.
func LockIntent(ctx context.Context, tx db.Tx, intentID string) error {
	if intentID == "" {
		return nil
	}
	_, err := tx.Exec(ctx,
		`SELECT storage_key FROM media_staging WHERE intent_id = $1 FOR SHARE`,
		intentID,
	)
	return err
}

// ConsumeIntent removes the intent's staging rows after a successful create —
// the media is now owned by a valid entity (or at least no longer protected
// as "in-flight"), and the worker can never claim it.
func ConsumeIntent(ctx context.Context, tx db.Tx, intentID string) error {
	if intentID == "" {
		return nil
	}
	_, err := tx.Exec(ctx,
		`DELETE FROM media_staging WHERE intent_id = $1`,
		intentID,
	)
	return err
}

// ErrStagingExpired reports media that was uploaded under an intent but the
// staging row has already expired (worker reclaimed it, or the intent sat
// longer than the staging TTL). The client must re-upload.
var ErrStagingExpired = errors.New("MEDIA_STAGING_EXPIRED")

// IsStagingExpired reports whether err is (or wraps) ErrStagingExpired.
func IsStagingExpired(err error) bool {
	return errors.Is(err, ErrStagingExpired)
}

// RequireKeysLive rejects a create when any storage key that belongs to the
// general creation-media prefixes has NO unexpired staging row for this
// intent. Keys outside those prefixes (external URLs, chat/evidence folders)
// are ignored — they are not managed by this lifecycle.
//
// This is the second half of the create/worker race guard: even if the worker
// claimed and deleted the object AFTER this request started but BEFORE the
// lock (impossible once LockIntent ran), or the object was reclaimed while
// the intent sat expired, the create fails with MEDIA_STAGING_EXPIRED instead
// of persisting an entity that points at a deleted object.
func RequireKeysLive(ctx context.Context, tx db.Tx, intentID string, keys []string) error {
	if intentID == "" {
		return nil
	}
	for _, key := range keys {
		if !isCreationMediaKey(key) {
			continue
		}
		var live bool
		err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM media_staging
				WHERE storage_key = $1 AND intent_id = $2 AND expires_at > now()
			)
		`, key, intentID).Scan(&live)
		if err != nil {
			return fmt.Errorf("staging check failed: %w", err)
		}
		if !live {
			return fmt.Errorf("%w: %s", ErrStagingExpired, key)
		}
	}
	return nil
}

// isCreationMediaKey reports whether the key lives under the general
// content/commerce creation prefixes the lifecycle manager uploads into.
func isCreationMediaKey(key string) bool {
	for _, p := range []string{
		"images/content/", "videos/content/",
		"images/commerce/", "videos/commerce/",
	} {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

// KeysFromReadURLs extracts storage keys from create-request media URLs.
// Unparseable/external URLs yield no key (they are not lifecycle-managed).
func KeysFromReadURLs(urls []string, cdnBase string, bucket string) []string {
	var keys []string
	for _, raw := range urls {
		u := strings.TrimSpace(raw)
		if u == "" {
			continue
		}
		if key, ok := extractKey(u, cdnBase, bucket); ok {
			keys = append(keys, key)
		}
	}
	return keys
}

func extractKey(ref, cdnBase, bucket string) (string, bool) {
	// Bare storage key.
	if isCreationMediaKey(ref) {
		return ref, true
	}
	// Absolute URL: take the path after /media/ or the last path segment chain.
	if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		path := ref
		if i := strings.Index(path, "://"); i >= 0 {
			rest := path[i+3:]
			if j := strings.Index(rest, "/"); j >= 0 {
				path = rest[j:]
			} else {
				return "", false
			}
		}
		path = strings.TrimPrefix(path, "/")
		if strings.HasPrefix(path, "media/") {
			path = strings.TrimPrefix(path, "media/")
		}
		if isCreationMediaKey(path) {
			return path, true
		}
		if cdnBase != "" {
			base := strings.TrimRight(cdnBase, "/") + "/"
			if strings.HasPrefix(ref, base) {
				key := strings.TrimPrefix(ref, base)
				if isCreationMediaKey(key) {
					return key, true
				}
			}
		}
		_ = bucket
	}
	return "", false
}
