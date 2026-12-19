// Package worker — media orphan reconciliation.
//
// Owner-locked constraint: there is NO client-facing /media/delete-url
// endpoint (STAGE 4F-1). Orphaned S3 objects under the general media
// prefixes (content + commerce) are therefore reclaimed SERVER-SIDE by this
// worker: list objects older than a safety TTL, keep every object still
// referenced by a valid entity (post_media, comment_media,
// products.media_urls, promotion_creative_media_assets), presigned-DELETE the rest.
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
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/platform/mediastaging"
	"github.com/hishumi/backend/internal/platform/s3presign"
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

// MediaStagingAuthority is the Platform staging contract used by this worker.
// All media_staging reads/mutations stay behind the platform/mediastaging owner.
type MediaStagingAuthority interface {
	LoadMeta(ctx context.Context, storageKey string) (mediastaging.Meta, error)
	ClaimExpired(ctx context.Context, storageKey string) (bool, error)
	ReleaseClaim(ctx context.Context, storageKey string) error
	FinalizeClaim(ctx context.Context, storageKey string) error
	ListDeadClaimedKeys(ctx context.Context) ([]string, error)
}

// PostMediaReferenceReader is the Social/Content owner-domain contract.
type PostMediaReferenceReader interface {
	IsMediaReferenced(ctx context.Context, storageKey string) (bool, error)
}

// ProductMediaReferenceReader is the Commerce owner-domain contract.
type ProductMediaReferenceReader interface {
	IsProductMediaReferenced(ctx context.Context, storageKey string) (bool, error)
}

// CreativeMediaReferenceReader is the Pricing/Promotion owner-domain contract.
type CreativeMediaReferenceReader interface {
	IsCreativeMediaReferenced(ctx context.Context, storageKey string) (bool, error)
}

// MediaReferenceSources bundles the owner-domain metadata contracts consulted
// before an object may be reclaimed. Platform owns storage/staging only; it
// never reads business metadata tables directly.
type MediaReferenceSources struct {
	Posts     PostMediaReferenceReader
	Products  ProductMediaReferenceReader
	Creatives CreativeMediaReferenceReader
}

// MediaOrphanReconciliationWorker periodically deletes S3 objects under the
// general media prefixes that are older than the safety TTL, covered by an
// expired staging row, and referenced by NO owner-domain entity.
type MediaOrphanReconciliationWorker struct {
	staging    MediaStagingAuthority
	references MediaReferenceSources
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
// AccessKey) disables it — Start becomes a no-op. The owner-domain reference
// contracts are required for cleanup; a missing contract fails closed (no
// object is ever deleted without proof from every owner domain).
func NewMediaOrphanReconciliationWorker(
	staging MediaStagingAuthority,
	references MediaReferenceSources,
	presignCfg s3presign.Config,
	log *zap.Logger,
) *MediaOrphanReconciliationWorker {
	if log == nil {
		log = zap.NewNop()
	}
	return &MediaOrphanReconciliationWorker{
		staging:    staging,
		references: references,
		presignCfg: presignCfg,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		log:        log,
		interval:   mediaOrphanDefaultInterval,
		minAge:     mediaOrphanDefaultMinAge,
		stopCh:     make(chan struct{}),
		stopped:    make(chan struct{}),
	}
}

// Validate reports whether every owner-domain dependency needed for safe
// cleanup is wired. Callers must fail startup instead of running a partially
// configured worker.
func (w *MediaOrphanReconciliationWorker) Validate() error {
	if w.staging == nil {
		return fmt.Errorf("media orphan worker: staging authority is required")
	}
	if w.references.Posts == nil {
		return fmt.Errorf("media orphan worker: post media reference contract is required")
	}
	if w.references.Products == nil {
		return fmt.Errorf("media orphan worker: product media reference contract is required")
	}
	if w.references.Creatives == nil {
		return fmt.Errorf("media orphan worker: creative media reference contract is required")
	}
	return nil
}

// Enabled reports whether storage is configured (same gate as the store
// photo reconciliation worker).
func (w *MediaOrphanReconciliationWorker) Enabled() bool {
	return w.presignCfg.AccessKey != "" && w.staging != nil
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
			meta, err := w.loadStagingMeta(ctx, obj.Key)
			if err != nil {
				w.log.Warn("media orphan: staging meta failed, skipping",
					zap.String("key", obj.Key), zap.Error(err))
				continue
			}
			if !meta.Exists {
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
	if w.staging == nil {
		return 0, fmt.Errorf("staging authority is not configured")
	}
	deadKeys, err := w.staging.ListDeadClaimedKeys(ctx)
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

// isReferenced reports whether ANY owner-domain entity row still cites this
// storage key. It calls the explicit owner-domain query contracts; any missing
// contract or query error fails closed (returns an error so the object is kept).
func (w *MediaOrphanReconciliationWorker) isReferenced(ctx context.Context, key string) (bool, error) {
	if key == "" {
		return true, nil // never delete the empty key
	}
	if w.references.Posts == nil || w.references.Products == nil || w.references.Creatives == nil {
		return false, fmt.Errorf("media reference contracts are not fully configured")
	}
	referenced, err := w.references.Posts.IsMediaReferenced(ctx, key)
	if err != nil {
		return false, fmt.Errorf("post/comment media reference check: %w", err)
	}
	if referenced {
		return true, nil
	}
	referenced, err = w.references.Products.IsProductMediaReferenced(ctx, key)
	if err != nil {
		return false, fmt.Errorf("product media reference check: %w", err)
	}
	if referenced {
		return true, nil
	}
	referenced, err = w.references.Creatives.IsCreativeMediaReferenced(ctx, key)
	if err != nil {
		return false, fmt.Errorf("creative media reference check: %w", err)
	}
	return referenced, nil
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
	if w.staging == nil {
		return false, fmt.Errorf("staging authority is not configured")
	}
	return w.staging.ClaimExpired(ctx, key)
}

// releaseStagingClaim clears claimed_at after a failed S3 delete so the next
// run retries immediately — no silent orphan, no fake cleanup status.
func (w *MediaOrphanReconciliationWorker) releaseStagingClaim(ctx context.Context, key string) error {
	if w.staging == nil {
		return fmt.Errorf("staging authority is not configured")
	}
	return w.staging.ReleaseClaim(ctx, key)
}

// finalizeStagingClaim removes the staging row after a confirmed S3 delete.
func (w *MediaOrphanReconciliationWorker) finalizeStagingClaim(ctx context.Context, key string) error {
	if w.staging == nil {
		return fmt.Errorf("staging authority is not configured")
	}
	return w.staging.FinalizeClaim(ctx, key)
}

// loadStagingMeta loads the staging metadata needed before a claim.
func (w *MediaOrphanReconciliationWorker) loadStagingMeta(ctx context.Context, key string) (mediastaging.Meta, error) {
	if w.staging == nil {
		return mediastaging.Meta{}, fmt.Errorf("staging authority is not configured")
	}
	return w.staging.LoadMeta(ctx, key)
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
