// Package worker — media orphan reconciliation.
//
// Owner-locked constraint: there is NO client-facing /media/delete-url
// endpoint (STAGE 4F-1). Orphaned S3 objects under the general media
// prefixes (content + commerce) are therefore reclaimed SERVER-SIDE by this
// worker: list objects older than a safety TTL, keep every object still
// referenced by a valid entity (post_media, comment_media,
// products.media_urls, external_product_media), presigned-DELETE the rest.
//
// This NEVER deletes media owned by a valid entity: the reference check is
// an OR over every table that can legitimately cite those prefixes, and the
// min-age TTL keeps in-flight creation intents (which upload before create)
// safe even when their create has not landed yet.
package worker

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/platform/s3presign"
	"github.com/hishumi/backend/internal/pricing/promotion/cutover"
	"github.com/hishumi/backend/pkg/db"
)

// mediaOrphanPrefixes are the ONLY prefixes this worker scans — exactly the
// folders the mobile CreationLifecycleManager uploads into for Content and
// commerce creates. Chat/evidence/identity folders are out of scope.
var mediaOrphanPrefixes = []string{
	"images/content/",
	"videos/content/",
	"images/commerce/",
	"videos/commerce/",
}

const (
	mediaOrphanDefaultInterval = 6 * time.Hour
	// Safety TTL: a creation intent uploads then creates; 48h is far above
	// any legitimate in-flight window and covers app-kill + user-retry gaps.
	mediaOrphanDefaultMinAge = 48 * time.Hour
	mediaOrphanPresignTTL    = 15 * time.Minute
	// claimRetryTimeout: a claim older than this is treated as abandoned
	// (crashed worker) and may be re-claimed by the next run.
	claimRetryTimeout = 1 * time.Hour
)

// MediaOrphanReconciliationWorker periodically deletes S3 objects under the
// general media prefixes that are older than the safety TTL and referenced
// by NO valid entity row.
type MediaOrphanReconciliationWorker struct {
	db         *db.DB
	presignCfg s3presign.Config
	httpClient *http.Client
	log        *zap.Logger
	interval   time.Duration
	minAge     time.Duration

	mu      sync.Mutex
	running bool
	stopCh  chan struct{}
	stopped chan struct{}
}

// NewMediaOrphanReconciliationWorker constructs the worker. Zero cfg (no
// AccessKey) disables it — Start becomes a no-op.
func NewMediaOrphanReconciliationWorker(
	database *db.DB,
	presignCfg s3presign.Config,
	log *zap.Logger,
) *MediaOrphanReconciliationWorker {
	if log == nil {
		log = zap.NewNop()
	}
	return &MediaOrphanReconciliationWorker{
		db:         database,
		presignCfg: presignCfg,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		log:        log,
		interval:   mediaOrphanDefaultInterval,
		minAge:     mediaOrphanDefaultMinAge,
		stopCh:     make(chan struct{}),
		stopped:    make(chan struct{}),
	}
}

// Enabled reports whether storage is configured (same gate as the store
// photo reconciliation worker).
func (w *MediaOrphanReconciliationWorker) Enabled() bool {
	return w.presignCfg.AccessKey != "" && w.db != nil
}

// SetHTTPClient overrides the HTTP client used for S3 List/DELETE requests.
// Test seam: inject a client whose Transport redirects to a fake S3 server.
func (w *MediaOrphanReconciliationWorker) SetHTTPClient(c *http.Client) {
	if c != nil {
		w.httpClient = c
	}
}

// Start launches the periodic sweep. No-op when disabled. Safe to call
// repeatedly: only the first call while not running launches the loop, and
// channels are recreated on every (re)start so a previous Stop can never
// cause a close-of-closed-channel panic.
func (w *MediaOrphanReconciliationWorker) Start() {
	if !w.Enabled() {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running {
		return
	}
	w.running = true
	w.stopCh = make(chan struct{})
	w.stopped = make(chan struct{})
	go w.loop()
}

// Stop halts the periodic sweep and waits for the current run to finish.
// Idempotent: stopping a never-started or already-stopped worker returns
// immediately instead of closing channels no loop is draining. Bounded by a
// timeout so shutdown can never hang without a limit.
func (w *MediaOrphanReconciliationWorker) Stop() {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	w.running = false
	close(w.stopCh)
	stopped := w.stopped
	w.mu.Unlock()

	select {
	case <-stopped:
	case <-time.After(30 * time.Second):
		w.log.Warn("media orphan reconciliation shutdown timeout")
	}
}

// IsRunning reports whether the sweep loop is active.
func (w *MediaOrphanReconciliationWorker) IsRunning() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.running
}

func (w *MediaOrphanReconciliationWorker) loop() {
	defer close(w.stopped)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			deleted, err := w.runOnce(ctx)
			cancel()
			if err != nil {
				w.log.Warn("media orphan reconciliation failed", zap.Error(err))
			} else if deleted > 0 {
				w.log.Info("media orphan reconciliation deleted unreferenced objects",
					zap.Int("deleted", deleted))
			}
		}
	}
}

// runOnce sweeps every prefix once. The ONLY reclaimable objects are those
// with an EXPIRED media_staging row (positive abandonment authority).
// Unstaged objects are never deleted — their provenance is unknown.
//
// After the per-object sweep, a second pass recovers DEAD staging records:
// rows that are claimed and expired but whose S3 object is already gone
// (crash between S3 DELETE and staging finalize). These are cleaned up by
// simply removing the row — no S3 call needed.
func (w *MediaOrphanReconciliationWorker) runOnce(ctx context.Context) (int, error) {
	// Cutover freeze: full pause. Hold a session-level shared advisory lock
	// for the whole sweep so a freeze request waits for this sweep to finish
	// (drain), and skip the entire sweep when the freeze is already active.
	// No S3 delete and no staging mutation may run during freeze.
	sweepConn, err := w.db.Pool().Acquire(ctx)
	if err != nil {
		return 0, fmt.Errorf("orphan sweep freeze lock: acquire connection: %w", err)
	}
	defer sweepConn.Release()
	if err := cutover.AcquireSharedSession(ctx, sweepConn); err != nil {
		return 0, err
	}
	defer func() {
		_ = cutover.ReleaseSharedSession(context.Background(), sweepConn)
	}()
	var frozen bool
	if err := sweepConn.QueryRow(ctx,
		`SELECT frozen FROM public.promotion_cutover_freeze WHERE id = 1`,
	).Scan(&frozen); err != nil {
		return 0, fmt.Errorf("orphan sweep freeze check: %w", err)
	}
	if frozen {
		w.log.Info("media orphan reconciliation skipped: cutover freeze active")
		return 0, nil
	}

	deleted := 0
	// Track every S3 key we saw in this sweep so the dead-staging pass can
	// distinguish "object still exists" from "object already deleted".
	seenKeys := make(map[string]bool)
	for _, prefix := range mediaOrphanPrefixes {
		objects, err := w.listObjects(ctx, prefix)
		if err != nil {
			return deleted, fmt.Errorf("list %s: %w", prefix, err)
		}
		for _, obj := range objects {
			seenKeys[obj.Key] = true
			if !shouldConsiderMediaOrphan(obj.LastModified, time.Now().UTC(), w.minAge) {
				continue
			}
			referenced, err := w.isReferenced(ctx, obj.Key)
			if err != nil {
				w.log.Warn("media orphan: reference check failed, skipping",
					zap.String("key", obj.Key), zap.Error(err))
				continue
			}
			if referenced {
				continue
			}
			// Load staging meta BEFORE the claim mutates the row (for the
			// staged bool). Missing row → unknown provenance → keep.
			_, _, staged, err := w.loadStagingMeta(ctx, obj.Key)
			if err != nil {
				w.log.Warn("media orphan: staging meta failed, skipping",
					zap.String("key", obj.Key), zap.Error(err))
				continue
			}
			if !staged {
				// No positive abandonment authority — NEVER delete.
				continue
			}
			claimed, err := w.claimExpiredStaging(ctx, obj.Key)
			if err != nil {
				w.log.Warn("media orphan: staging claim failed, skipping",
					zap.String("key", obj.Key), zap.Error(err))
				continue
			}
			if !claimed {
				// Consumed by a concurrent create, or already claimed by
				// another worker — keep.
				continue
			}
			if err := w.deleteObject(ctx, obj.Key); err != nil {
				w.log.Warn("media orphan: delete failed, releasing staging claim",
					zap.String("key", obj.Key), zap.Error(err))
				if rerr := w.releaseStagingClaim(ctx, obj.Key); rerr != nil {
					w.log.Error("media orphan: staging release failed",
						zap.String("key", obj.Key), zap.Error(rerr))
				}
				continue
			}
			// S3 object confirmed gone — remove the staging row so the next
			// run never reconsiders this key.
			if ferr := w.finalizeStagingClaim(ctx, obj.Key); ferr != nil {
				w.log.Warn("media orphan: staging finalize failed (object already deleted)",
					zap.String("key", obj.Key), zap.Error(ferr))
			}
			deleted++
		}
	}
	// Dead-staging recovery: clean up claimed+expired staging rows whose S3
	// object no longer exists (crash between S3 DELETE and finalize).
	if cleaned, err := w.recoverDeadStaging(ctx, seenKeys); err != nil {
		w.log.Warn("media orphan: dead staging recovery failed", zap.Error(err))
	} else if cleaned > 0 {
		w.log.Info("media orphan: recovered dead staging records",
			zap.Int("cleaned", cleaned))
	}
	return deleted, nil
}

// recoverDeadStaging removes staging rows that are claimed and expired but
// whose S3 object is no longer listed (crash between S3 DELETE and finalize).
// These rows have no live object to protect and no future reclaim to perform.
func (w *MediaOrphanReconciliationWorker) recoverDeadStaging(ctx context.Context, seenKeys map[string]bool) (int, error) {
	var deadKeys []string
	err := w.db.WithTx(ctx, func(tx db.Tx) error {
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
			deadKeys = append(deadKeys, k)
		}
		return rows.Err()
	})
	if err != nil {
		return 0, err
	}
	cleaned := 0
	for _, key := range deadKeys {
		// If the object still exists in S3, it's NOT dead — leave it alone.
		if seenKeys[key] {
			continue
		}
		if err := w.finalizeStagingClaim(ctx, key); err != nil {
			w.log.Warn("media orphan: dead staging cleanup failed",
				zap.String("key", key), zap.Error(err))
			continue
		}
		cleaned++
	}
	return cleaned, nil
}

// shouldConsiderMediaOrphan is a cheap pre-filter on object age only. The
// REAL authority is the expired media_staging row (see claimExpiredStaging);
// age alone never authorizes a delete.
func shouldConsiderMediaOrphan(lastModified, now time.Time, minAge time.Duration) bool {
	if lastModified.IsZero() {
		return false
	}
	return now.Sub(lastModified) >= minAge
}

// shouldDeleteMediaOrphan is the pure decision used by unit tests: an object
// is reclaimable only when it is OLD enough AND referenced by no entity AND
// (caller-verified) covered by an EXPIRED media_staging claim.
func shouldDeleteMediaOrphan(lastModified, now time.Time, minAge time.Duration, referenced bool) bool {
	if referenced {
		return false
	}
	if lastModified.IsZero() {
		return false
	}
	return now.Sub(lastModified) >= minAge
}

// isReferenced reports whether ANY entity row still cites this storage key.
//
// Exact matching only, with NO SQL LIKE wildcard interpretation. A stored
// reference matches the key when it is either:
//
//   - the raw storage key itself, or
//   - an absolute URL whose path component ends with "/{key}" (no query), or
//   - an absolute URL whose path contains "/{key}?" (followed by query params).
//
// The matching uses PostgreSQL `right()` and `position()` — exact string
// operations that treat `%` and `_` in the key as literal characters, never
// as wildcards. This prevents both substring false-positives (key "abc" vs
// "xabc") AND wildcard false-positives (key "a%b.jpg" vs "axb.jpg").
//
// The four authorities are:
//   - post_media.media_url
//   - comment_media.media_url
//   - external_product_media.url
//   - products.media_urls (jsonb array of {type,url,blurhash,...})
func (w *MediaOrphanReconciliationWorker) isReferenced(ctx context.Context, key string) (bool, error) {
	if key == "" {
		return true, nil // never delete the empty key
	}
	var exists bool
	err := w.db.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM post_media
				WHERE media_url = $1
				   OR right(media_url, length($1) + 1) = '/' || $1
				   OR position('/' || $1 || '?' in media_url) > 0
				UNION ALL
				SELECT 1 FROM comment_media
				WHERE media_url = $1
				   OR right(media_url, length($1) + 1) = '/' || $1
				   OR position('/' || $1 || '?' in media_url) > 0
				UNION ALL
				SELECT 1 FROM promotion_creative_media_assets
				WHERE url = $1
				   OR right(url, length($1) + 1) = '/' || $1
				   OR position('/' || $1 || '?' in url) > 0
				UNION ALL
				SELECT 1 FROM external_product_media
				WHERE url = $1
				   OR right(url, length($1) + 1) = '/' || $1
				   OR position('/' || $1 || '?' in url) > 0
				UNION ALL
				SELECT 1 FROM products,
					LATERAL jsonb_array_elements(
						CASE WHEN jsonb_typeof(media_urls) = 'array'
							THEN media_urls ELSE '[]'::jsonb END
					) AS elem
				WHERE elem->>'url' = $1
				   OR right(elem->>'url', length($1) + 1) = '/' || $1
				   OR position('/' || $1 || '?' in elem->>'url') > 0
			)
		`, key).Scan(&exists)
	})
	if err != nil {
		return false, err
	}
	return exists, nil
}

// claimExpiredStaging atomically claims one staged key for reclaim.
//
// Returns claimed=true only when THIS call took ownership of an EXPIRED,
// UNCLAIMED media_staging row. The claim is an UPDATE (sets claimed_at), not
// a DELETE — so a crash between claim and S3 delete leaves the row claimed
// and the next run can retry after the claim timeout. The row is DELETEd
// only after the S3 object is confirmed gone.
//
// Concurrent create handlers lock the same rows FOR SHARE while publishing;
// if a create is mid-flight the UPDATE blocks until it commits — after a
// successful create the staging rows are gone, so this returns claimed=false
// and the object is kept. If the create aborts, the claim proceeds.
//
// A claim older than claimRetryTimeout is treated as abandoned (crashed
// worker) and may be re-claimed.
func (w *MediaOrphanReconciliationWorker) claimExpiredStaging(ctx context.Context, key string) (bool, error) {
	var claimed bool
	err := w.db.WithTx(ctx, func(tx db.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE media_staging
			SET claimed_at = now()
			WHERE storage_key = $1
			  AND expires_at < now()
			  AND (claimed_at IS NULL OR claimed_at < now() - INTERVAL '1 hour')
		`, key)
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

// releaseStagingClaim clears claimed_at after a failed S3 delete so the next
// run retries immediately — no silent orphan, no fake cleanup status.
func (w *MediaOrphanReconciliationWorker) releaseStagingClaim(ctx context.Context, key string) error {
	return w.db.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx,
			`UPDATE media_staging SET claimed_at = NULL WHERE storage_key = $1`,
			key,
		)
		return err
	})
}

// finalizeStagingClaim removes the staging row after a confirmed S3 delete.
func (w *MediaOrphanReconciliationWorker) finalizeStagingClaim(ctx context.Context, key string) error {
	return w.db.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx,
			`DELETE FROM media_staging WHERE storage_key = $1`,
			key,
		)
		return err
	})
}

// stagingRow loads the staging metadata needed before a claim (for
// restore-on-failure). Called BEFORE claimExpiredStaging mutates the row.
func (w *MediaOrphanReconciliationWorker) loadStagingMeta(ctx context.Context, key string) (uuid.UUID, string, bool, error) {
	var userID uuid.UUID
	var intentID string
	err := w.db.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT user_id, intent_id FROM media_staging WHERE storage_key = $1`,
			key,
		).Scan(&userID, &intentID)
	})
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return uuid.Nil, "", false, nil
		}
		return uuid.Nil, "", false, err
	}
	return userID, intentID, true, nil
}

type mediaOrphanS3Object struct {
	Key          string
	LastModified time.Time
}

type mediaOrphanListResult struct {
	Contents []struct {
		Key          string `xml:"Key"`
		LastModified string `xml:"LastModified"`
	} `xml:"Contents"`
	IsTruncated           bool   `xml:"IsTruncated"`
	NextContinuationToken string `xml:"NextContinuationToken"`
}

func (w *MediaOrphanReconciliationWorker) listObjects(ctx context.Context, prefix string) ([]mediaOrphanS3Object, error) {
	var all []mediaOrphanS3Object
	token := ""
	for {
		listURL, err := s3presign.PresignList(w.presignCfg, prefix, 1000, token, mediaOrphanPresignTTL)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
		if err != nil {
			return nil, err
		}
		resp, err := w.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
			resp.Body.Close()
			return nil, fmt.Errorf("list returned %d: %s", resp.StatusCode, string(body))
		}
		var result mediaOrphanListResult
		err = xml.NewDecoder(resp.Body).Decode(&result)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		for _, c := range result.Contents {
			t, perr := time.Parse(time.RFC3339, c.LastModified)
			if perr != nil {
				continue
			}
			all = append(all, mediaOrphanS3Object{Key: c.Key, LastModified: t.UTC()})
		}
		if !result.IsTruncated {
			break
		}
		// Truncated listing without a continuation token means we CANNOT
		// obtain a complete view of the prefix. Returning partial results
		// would let recoverDeadStaging treat unfetched objects as "gone"
		// and wrongly delete their staging rows — so this is an error.
		if result.NextContinuationToken == "" {
			return nil, fmt.Errorf("list %s: truncated but no continuation token", prefix)
		}
		token = result.NextContinuationToken
	}
	return all, nil
}

func (w *MediaOrphanReconciliationWorker) deleteObject(ctx context.Context, key string) error {
	deleteURL, err := s3presign.PresignDELETE(w.presignCfg, key, mediaOrphanPresignTTL)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, deleteURL, nil)
	if err != nil {
		return err
	}
	resp, err := w.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent, http.StatusNotFound:
		return nil
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("delete returned %d: %s", resp.StatusCode, string(body))
	}
}
