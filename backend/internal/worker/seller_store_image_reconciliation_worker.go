package worker

// SellerStoreImageReconciliationWorker cleans up orphan store-photo objects
// in S3 that are no longer referenced by seller_profiles.store_image_url.
//
// Store photos live at a FIXED key per user: images/stores/{userID}.jpg.
// "Replacing" a photo overwrites the same key (the DB reference never
// changes key), so the only orphan source is a key whose row is inactive:
// a removed photo, or an upload that was never persisted.
//
// Safety protocol (layered; no single layer is trusted alone):
//  1. List S3 objects under images/stores/ (paginated ListObjectsV2).
//  2. Read all active store_image_url values from the database.
//  3. CANDIDATES = objects not active and older than the grace period
//     (per the list snapshot) — the snapshot alone never authorises a
//     delete.
//  4. Recover claims left by a crashed pass: for every existing cleanup
//     claim, HEAD the object; if it is already gone (delete succeeded but
//     the release never ran), release the claim so it cannot block PATCH
//     activation of that key forever.
//  5. For each candidate:
//     a. Atomically CLAIM the key against the LIVE database (row lock;
//        rejects the active key and any live claim; a stale claim — older
//        than the lease window — is re-acquired). PATCH refuses to
//        activate a claimed key, so claim + row lock serialize the worker
//        against persistence.
//     b. LIVE HEAD the object again and read its Last-Modified. If the
//        object is gone, or was modified within the grace period, the
//        snapshot is stale (e.g. a re-upload): release the claim and skip.
//        This coordinates the upload lifecycle — an in-flight upload is
//        protected by its own (live) timestamp, not just the list snapshot.
//     c. Execute presigned DELETE.
//     d. Verify with HEAD: 404 = confirmed gone; 200 = still present ->
//        treat as failure and release the claim for a later retry. An
//        uncertain result is NEVER assumed to be success.
//     e. Release the claim.
//  6. Each candidate is processed independently; one failure does not stop
//     the rest.
//
// Recovery: a claim left by a crash is re-examined on the next run —
// released if its object is gone (step 4), or re-acquired once its lease
// expires and retried (step 5a).
//
// Lifecycle: Start() / Stop() / IsRunning() satisfy serverboot.Worker.
// The worker can also be invoked directly via RunOnce() for explicit
// triggering (e.g. from an admin endpoint or a scheduled job).

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	sellerRepo "github.com/hishumi/backend/internal/commerce/seller/repository"
	"github.com/hishumi/backend/internal/platform/s3presign"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

const (
	// DefaultStoreImageGracePeriod is how long an object must be inactive
	// before the reconciliation worker considers it an orphan. This
	// protects in-flight uploads (presigned PUT TTL is 15 minutes; retries
	// complete well within 24 hours).
	DefaultStoreImageGracePeriod = 24 * time.Hour

	// DefaultStoreImageReconcileInterval is how often the worker runs.
	DefaultStoreImageReconcileInterval = 24 * time.Hour

	// storeImagePrefix is the S3 key prefix for seller store photos.
	storeImagePrefix = "images/stores/"

	// presignTTL is the TTL for presigned DELETE/HEAD/List URLs.
	presignTTL = 15 * time.Minute
)

// listObjectsV2Result represents the S3 ListObjectsV2 XML response.
type listObjectsV2Result struct {
	XMLName               xml.Name `xml:"ListBucketResult"`
	IsTruncated           bool     `xml:"IsTruncated"`
	NextContinuationToken string   `xml:"NextContinuationToken"`
	Contents              []struct {
		Key          string `xml:"Key"`
		LastModified string `xml:"LastModified"`
	} `xml:"Contents"`
}

// S3Object represents a single S3 object returned by ListObjectsV2.
type S3Object struct {
	Key          string
	LastModified time.Time
}

// WithTxFunc is a minimal interface for running a function inside a
// database transaction. Both *db.DB and *testdb.TestDB satisfy this.
type WithTxFunc func(ctx context.Context, fn func(tx dbpkg.Tx) error) error

// SellerStoreImageReconciliationWorker reconciles orphan store-photo objects.
type SellerStoreImageReconciliationWorker struct {
	withTx     WithTxFunc
	log        *zap.Logger
	presignCfg s3presign.Config
	sellerRepo sellerRepo.SellerRepository
	// httpClient performs the S3 List/HEAD/DELETE requests. Production uses
	// http.DefaultClient; tests inject a client whose Transport redirects the
	// presigned bucket URLs to a local fake S3 server.
	httpClient *http.Client

	gracePeriod time.Duration
	interval    time.Duration

	mu          sync.RWMutex
	running     bool
	shutdownCtx context.Context
	cancelFn    context.CancelFunc
	wg          sync.WaitGroup
}

// NewSellerStoreImageReconciliationWorker creates a new worker with default
// grace period (24h) and interval (24h).
func NewSellerStoreImageReconciliationWorker(
	withTx WithTxFunc,
	log *zap.Logger,
	presignCfg s3presign.Config,
	sellerRepo sellerRepo.SellerRepository,
) *SellerStoreImageReconciliationWorker {
	if log == nil {
		log = zap.NewNop()
	}
	return &SellerStoreImageReconciliationWorker{
		withTx:      withTx,
		log:         log,
		presignCfg:  presignCfg,
		sellerRepo:  sellerRepo,
		httpClient:  http.DefaultClient,
		gracePeriod: DefaultStoreImageGracePeriod,
		interval:    DefaultStoreImageReconcileInterval,
	}
}

// SetHTTPClient overrides the HTTP client used for S3 List/HEAD/DELETE.
// Intended for tests that redirect presigned URLs to a local fake S3 server;
// production never calls it and uses http.DefaultClient.
func (w *SellerStoreImageReconciliationWorker) SetHTTPClient(c *http.Client) {
	if c != nil {
		w.httpClient = c
	}
}

// SetGracePeriod overrides the grace period. Call before Start.
func (w *SellerStoreImageReconciliationWorker) SetGracePeriod(d time.Duration) {
	w.gracePeriod = d
}

// SetInterval overrides how often the worker runs. Call before Start.
func (w *SellerStoreImageReconciliationWorker) SetInterval(d time.Duration) {
	w.interval = d
}

// Start begins the worker loop in the background.
func (w *SellerStoreImageReconciliationWorker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.running {
		w.log.Warn("SellerStoreImageReconciliationWorker already running")
		return
	}

	w.running = true
	w.shutdownCtx, w.cancelFn = context.WithCancel(context.Background())
	w.wg.Add(1)
	go w.run()

	w.log.Info("SellerStoreImageReconciliationWorker started",
		zap.Duration("grace_period", w.gracePeriod),
		zap.Duration("interval", w.interval),
	)
}

// Stop signals the worker to stop and waits for the current cycle to finish.
func (w *SellerStoreImageReconciliationWorker) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.running {
		return
	}

	w.cancelFn()
	w.wg.Wait()
	w.running = false

	w.log.Info("SellerStoreImageReconciliationWorker stopped")
}

// IsRunning returns true if the worker loop is active.
func (w *SellerStoreImageReconciliationWorker) IsRunning() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.running
}

func (w *SellerStoreImageReconciliationWorker) run() {
	defer w.wg.Done()

	// Run once immediately on startup.
	w.RunOnce(w.shutdownCtx)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-w.shutdownCtx.Done():
			return
		case <-ticker.C:
			w.RunOnce(w.shutdownCtx)
		}
	}
}

// RunOnce executes a single reconciliation pass. It is safe to call
// directly (e.g. from an admin endpoint or scheduled job) and is idempotent:
// after a crash, the next call re-lists S3 and recovers any remaining
// orphans.
func (w *SellerStoreImageReconciliationWorker) RunOnce(ctx context.Context) {
	start := time.Now()

	// Step 1: List all S3 objects under images/stores/.
	objects, err := w.listStorePhotoObjects(ctx)
	if err != nil {
		w.log.Error("store image reconciliation: failed to list S3 objects",
			zap.Error(err))
		return
	}

	// Step 2: Recover claims left behind by a crashed pass. This MUST run
	// even when the bucket listing is empty: a claim whose object is already
	// gone (a previous DELETE succeeded but the release never ran) leaves no
	// S3 object to discover, yet the lingering claim would reject PATCH
	// activation of that key forever. A claim whose object still exists is
	// left for the candidate loop, which re-acquires it only once its lease
	// expires.
	w.recoverStaleClaims(ctx)

	if len(objects) == 0 {
		w.log.Debug("store image reconciliation: no objects found")
		return
	}

	// Step 3: Read all active store_image_url values from the database.
	var activeKeys map[string]uuid.UUID
	err = w.withTx(ctx, func(tx dbpkg.Tx) error {
		var innerErr error
		activeKeys, innerErr = w.sellerRepo.GetAllActiveStoreImageKeys(ctx, tx)
		return innerErr
	})
	if err != nil {
		w.log.Error("store image reconciliation: failed to read active keys",
			zap.Error(err))
		return
	}

	// Step 4: Identify candidates (not active) that are older than the
	// grace period.
	now := time.Now()
	cutoff := now.Add(-w.gracePeriod)
	var candidates []S3Object
	for _, obj := range objects {
		if _, isActive := activeKeys[obj.Key]; isActive {
			continue
		}
		if obj.LastModified.After(cutoff) {
			// Within grace period — protect in-flight uploads.
			continue
		}
		candidates = append(candidates, obj)
	}

	if len(candidates) == 0 {
		w.log.Debug("store image reconciliation: no orphan candidates",
			zap.Int("total_objects", len(objects)),
			zap.Int("active_keys", len(activeKeys)))
		return
	}

	// Step 4: Process each candidate independently.
	var deleted, failed, skipped int
	for _, cand := range candidates {
		if ctx.Err() != nil {
			w.log.Warn("store image reconciliation: context cancelled, stopping",
				zap.Int("deleted", deleted),
				zap.Int("failed", failed),
				zap.Int("skipped", skipped))
			return
		}
		result := w.processCandidate(ctx, cand)
		switch result {
		case reconcileDeleted:
			deleted++
		case reconcileFailed:
			failed++
		case reconcileSkipped:
			skipped++
		}
	}

	w.log.Info("store image reconciliation complete",
		zap.Int("total_objects", len(objects)),
		zap.Int("active_keys", len(activeKeys)),
		zap.Int("candidates", len(candidates)),
		zap.Int("deleted", deleted),
		zap.Int("failed", failed),
		zap.Int("skipped", skipped),
		zap.Duration("elapsed", time.Since(start)),
	)
}

type reconcileResult int

const (
	reconcileDeleted reconcileResult = iota
	reconcileFailed
	reconcileSkipped
)

// processCandidate handles a single orphan candidate. It is independent of
// other candidates: a failure here does not stop the rest.
func (w *SellerStoreImageReconciliationWorker) processCandidate(
	ctx context.Context,
	obj S3Object,
) reconcileResult {
	// Extract userID from the key: images/stores/{userID}.jpg
	userID, ok := parseStorePhotoUserID(obj.Key)
	if !ok {
		w.log.Warn("store image reconciliation: invalid store photo key, skipping",
			zap.String("key", obj.Key))
		return reconcileSkipped
	}

	// Step 5a: Atomically claim the key against the LIVE database.
	var claimed bool
	err := w.withTx(ctx, func(tx dbpkg.Tx) error {
		var innerErr error
		claimed, innerErr = w.sellerRepo.ClaimStoreImageCleanup(ctx, tx, userID, obj.Key)
		return innerErr
	})
	if err != nil {
		w.log.Error("store image reconciliation: claim failed",
			zap.String("key", obj.Key),
			zap.String("user_id", userID.String()),
			zap.Error(err))
		return reconcileFailed
	}
	if !claimed {
		w.log.Debug("store image reconciliation: claim not acquired (active or live claim held)",
			zap.String("key", obj.Key))
		return reconcileSkipped
	}

	// Step 5b: LIVE re-verification. The list snapshot may be stale; the
	// object's own Last-Modified is the upload timestamp. Refuse to delete an
	// object that is already gone (nothing to do) or was modified within the
	// grace period (a re-upload / unpersisted upload — an active photo must
	// never be sacrificed for a stale snapshot). Capture the ETag for the
	// conditional delete below.
	exists, lastModified, etag, headErr := w.headObject(ctx, obj.Key)
	if headErr != nil {
		w.log.Error("store image reconciliation: live HEAD verification failed",
			zap.String("key", obj.Key),
			zap.Error(headErr))
		w.releaseClaim(ctx, userID, obj.Key)
		return reconcileFailed
	}
	if !exists {
		w.log.Info("store image reconciliation: object already gone, releasing claim",
			zap.String("key", obj.Key))
		w.releaseClaim(ctx, userID, obj.Key)
		return reconcileSkipped
	}
	if lastModified.After(time.Now().Add(-w.gracePeriod)) {
		w.log.Info("store image reconciliation: object modified within grace, protected",
			zap.String("key", obj.Key),
			zap.Time("last_modified", lastModified))
		w.releaseClaim(ctx, userID, obj.Key)
		return reconcileSkipped
	}
	if etag == "" {
		// Without an ETag the delete cannot be made conditional; refusing is
		// the safe direction (retry later rather than risk a live photo).
		w.log.Warn("store image reconciliation: no ETag, skipping conditional delete",
			zap.String("key", obj.Key))
		w.releaseClaim(ctx, userID, obj.Key)
		return reconcileFailed
	}

	// Step 5c: Conditional DELETE — S3 removes the object only if it is still
	// the exact version we just HEADed. A concurrent PUT (re-upload) changes
	// the ETag, so the delete is refused with 412 and the fresh object — the
	// seller's in-flight/unpersisted photo — survives.
	deleteStatus, deleteErr := w.executeConditionalDelete(ctx, obj.Key, etag)
	if deleteErr != nil {
		w.log.Error("store image reconciliation: conditional DELETE failed",
			zap.String("key", obj.Key),
			zap.Error(deleteErr))
		w.releaseClaim(ctx, userID, obj.Key)
		return reconcileFailed
	}
	if deleteStatus == http.StatusPreconditionFailed {
		w.log.Info("store image reconciliation: object changed since HEAD, protected (412)",
			zap.String("key", obj.Key))
		w.releaseClaim(ctx, userID, obj.Key)
		return reconcileSkipped
	}

	// Step 5d: Verify with HEAD.
	existsAfter, _, _, verifyErr := w.headObject(ctx, obj.Key)
	if verifyErr != nil {
		// Cannot verify — release claim so next run can retry.
		w.log.Error("store image reconciliation: HEAD verification failed",
			zap.String("key", obj.Key),
			zap.Error(verifyErr))
		w.releaseClaim(ctx, userID, obj.Key)
		return reconcileFailed
	}
	if existsAfter {
		// A PUT landed after our delete — the object is present (fresh). Treat
		// as a skip (it is now effectively a new upload) and let the next run
		// re-evaluate it under grace.
		w.log.Info("store image reconciliation: object present after delete (concurrent PUT), skipped",
			zap.String("key", obj.Key))
		w.releaseClaim(ctx, userID, obj.Key)
		return reconcileSkipped
	}

	// Step 5e: Confirmed gone — release claim.
	w.releaseClaim(ctx, userID, obj.Key)
	w.log.Info("store image reconciliation: orphan deleted",
		zap.String("key", obj.Key),
		zap.String("user_id", userID.String()))
	return reconcileDeleted
}

// recoverStaleClaims releases cleanup claims whose object no longer exists.
// Such a claim is the residue of a crash between a successful DELETE and the
// claim release; leaving it set would block PATCH activation of that key
// forever. Claims whose object still exists are left in place: the candidate
// loop re-acquires them only after the lease window, so a live worker's
// in-flight claim is never stolen.
func (w *SellerStoreImageReconciliationWorker) recoverStaleClaims(ctx context.Context) {
	var claims []sellerRepo.StoreImageClaim
	err := w.withTx(ctx, func(tx dbpkg.Tx) error {
		var innerErr error
		claims, innerErr = w.sellerRepo.GetClaimedStoreImageKeys(ctx, tx)
		return innerErr
	})
	if err != nil {
		w.log.Error("store image reconciliation: failed to read cleanup claims",
			zap.Error(err))
		return
	}

	for _, claim := range claims {
		if ctx.Err() != nil {
			return
		}
		exists, _, _, headErr := w.headObject(ctx, claim.Key)
		if headErr != nil {
			w.log.Warn("store image reconciliation: claim recovery HEAD failed",
				zap.String("key", claim.Key),
				zap.Error(headErr))
			continue
		}
		if exists {
			// A live-or-recent claim; the candidate loop governs it.
			continue
		}
		w.log.Info("store image reconciliation: recovering claim for a gone object",
			zap.String("key", claim.Key),
			zap.String("user_id", claim.UserID.String()))
		w.releaseClaim(ctx, claim.UserID, claim.Key)
	}
}

// releaseClaim clears the cleanup claim. Errors are logged but not fatal —
// the next run will recover via HEAD verification.
func (w *SellerStoreImageReconciliationWorker) releaseClaim(
	ctx context.Context,
	userID uuid.UUID,
	key string,
) {
	err := w.withTx(ctx, func(tx dbpkg.Tx) error {
		return w.sellerRepo.ReleaseStoreImageCleanup(ctx, tx, userID, key)
	})
	if err != nil {
		w.log.Error("store image reconciliation: release claim failed",
			zap.String("key", key),
			zap.String("user_id", userID.String()),
			zap.Error(err))
	}
}

// listStorePhotoObjects lists all S3 objects under images/stores/ using
// paginated ListObjectsV2.
func (w *SellerStoreImageReconciliationWorker) listStorePhotoObjects(
	ctx context.Context,
) ([]S3Object, error) {
	var allObjects []S3Object
	continuationToken := ""

	for {
		listURL, err := s3presign.PresignList(
			w.presignCfg, storeImagePrefix, 1000, continuationToken, presignTTL,
		)
		if err != nil {
			return nil, fmt.Errorf("presign list failed: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, "GET", listURL, nil)
		if err != nil {
			return nil, fmt.Errorf("create list request failed: %w", err)
		}

		resp, err := w.httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("execute list request failed: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
			return nil, fmt.Errorf("list request returned %d: %s", resp.StatusCode, string(body))
		}

		var result listObjectsV2Result
		if err := xml.NewDecoder(resp.Body).Decode(&result); err != nil {
			return nil, fmt.Errorf("decode list response failed: %w", err)
		}

		for _, content := range result.Contents {
			lastMod, err := time.Parse(time.RFC3339, content.LastModified)
			if err != nil {
				w.log.Warn("store image reconciliation: invalid LastModified, skipping",
					zap.String("key", content.Key),
					zap.String("last_modified", content.LastModified))
				continue
			}
			allObjects = append(allObjects, S3Object{
				Key:          content.Key,
				LastModified: lastMod,
			})
		}

		if !result.IsTruncated || result.NextContinuationToken == "" {
			break
		}
		continuationToken = result.NextContinuationToken
	}

	return allObjects, nil
}

// headObject performs a presigned HEAD against S3. Returns exists=true with
// the object's Last-Modified and ETag when present (200), exists=false
// otherwise (404). Any other status is an error. Last-Modified may be the
// zero time and etag empty if the server omits the headers.
func (w *SellerStoreImageReconciliationWorker) headObject(
	ctx context.Context,
	key string,
) (bool, time.Time, string, error) {
	headURL, err := s3presign.PresignHEAD(w.presignCfg, key, presignTTL)
	if err != nil {
		return false, time.Time{}, "", fmt.Errorf("presign head failed: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "HEAD", headURL, nil)
	if err != nil {
		return false, time.Time{}, "", fmt.Errorf("create head request failed: %w", err)
	}

	resp, err := w.httpClient.Do(req)
	if err != nil {
		return false, time.Time{}, "", fmt.Errorf("execute head request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var lastModified time.Time
		if raw := resp.Header.Get("Last-Modified"); raw != "" {
			if parsed, perr := http.ParseTime(raw); perr == nil {
				lastModified = parsed
			}
		}
		return true, lastModified, resp.Header.Get("ETag"), nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return false, time.Time{}, "", nil
	}
	return false, time.Time{}, "", fmt.Errorf("head request returned %d", resp.StatusCode)
}

// executeConditionalDelete performs a presigned conditional DELETE against S3
// with `If-Match: <etag>`. It returns the HTTP status code: 204/404 mean the
// object is (now) absent, 412 means the object changed since the HEAD that
// produced [etag] and was NOT deleted. Any other status is a transport-level
// error.
func (w *SellerStoreImageReconciliationWorker) executeConditionalDelete(
	ctx context.Context,
	key string,
	etag string,
) (int, error) {
	deleteURL, err := s3presign.PresignDELETEIfMatch(w.presignCfg, key, etag, presignTTL)
	if err != nil {
		return 0, fmt.Errorf("presign delete failed: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "DELETE", deleteURL, nil)
	if err != nil {
		return 0, fmt.Errorf("create delete request failed: %w", err)
	}
	req.Header.Set("If-Match", etag)

	resp, err := w.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("execute delete request failed: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusNoContent, http.StatusNotFound, http.StatusPreconditionFailed:
		return resp.StatusCode, nil
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return resp.StatusCode, fmt.Errorf("delete request returned %d: %s", resp.StatusCode, string(body))
	}
}

// parseStorePhotoUserID extracts the userID from a store photo key.
// Expected format: images/stores/{userID}.jpg
func parseStorePhotoUserID(key string) (uuid.UUID, bool) {
	if len(key) <= len(storeImagePrefix)+len(".jpg") {
		return uuid.Nil, false
	}
	if key[:len(storeImagePrefix)] != storeImagePrefix {
		return uuid.Nil, false
	}
	if key[len(key)-len(".jpg"):] != ".jpg" {
		return uuid.Nil, false
	}
	idStr := key[len(storeImagePrefix) : len(key)-len(".jpg")]
	id, err := uuid.Parse(idStr)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}
