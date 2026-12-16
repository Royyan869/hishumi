package worker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/s3presign"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// rewriteTransport redirects every request to the fake S3 server while
// preserving method, path, query, and headers. Presigned bucket URLs are
// host-rewritten; signatures are not verified by the fake.
type rewriteTransport struct{ target *url.URL }

func (t *rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req.URL.Scheme = t.target.Scheme
	req.URL.Host = t.target.Host
	return http.DefaultTransport.RoundTrip(req)
}

// newRunOnceWorker wires a worker against the pass-through tx runner, the
// in-package fake repo, and a fake S3 server, so a full RunOnce pass can run
// without a real database.
func newRunOnceWorker(t *testing.T, srv *httptest.Server, repo *fakeSellerRepo) *SellerStoreImageReconciliationWorker {
	t.Helper()
	target, err := url.Parse(srv.URL)
	require.NoError(t, err)

	w := NewSellerStoreImageReconciliationWorker(
		func(ctx context.Context, fn func(tx dbpkg.Tx) error) error { return fn(nil) },
		zap.NewNop(),
		s3presign.Config{
			Region: "test-region", AccessKey: "a", SecretKey: "s", Bucket: "test-bucket",
		},
		repo,
	)
	w.SetHTTPClient(&http.Client{Transport: &rewriteTransport{target: target}})
	return w
}

func storeKey(userID uuid.UUID) string {
	return "images/stores/" + userID.String() + ".jpg"
}

// 1. Normal flow: an old inactive orphan is deleted and the claim released.
func TestRunOnce_DeletesOldOrphan(t *testing.T) {
	repo := newFakeSellerRepo()
	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	userID := uuid.New()
	key := storeKey(userID)
	s3.addObject(key, time.Now().Add(-48*time.Hour))

	newRunOnceWorker(t, srv, repo).RunOnce(context.Background())

	assert.False(t, s3.hasObject(key), "old orphan must be deleted")
	assert.False(t, repo.isClaimed(key), "claim must be released after a confirmed delete")
}

// 2. Orphan discovery: an object with no active row at all (a never-persisted
// upload) is discovered and deleted once it is older than the grace period.
func TestRunOnce_DiscoversOrphanNeverPatched(t *testing.T) {
	repo := newFakeSellerRepo()
	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	key := storeKey(uuid.New())
	s3.addObject(key, time.Now().Add(-25*time.Hour))

	newRunOnceWorker(t, srv, repo).RunOnce(context.Background())

	assert.False(t, s3.hasObject(key))
}

// 3. Grace: a freshly created object is never a candidate.
func TestRunOnce_ProtectsFreshUploadByGrace(t *testing.T) {
	repo := newFakeSellerRepo()
	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	key := storeKey(uuid.New())
	s3.addObject(key, time.Now().Add(-1*time.Minute))

	newRunOnceWorker(t, srv, repo).RunOnce(context.Background())

	assert.True(t, s3.hasObject(key), "fresh upload must be protected by grace")
}

// 4. Active key is never claimed or deleted.
func TestRunOnce_ProtectsActiveKey(t *testing.T) {
	repo := newFakeSellerRepo()
	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	userID := uuid.New()
	key := storeKey(userID)
	repo.setActive(key, userID)
	s3.addObject(key, time.Now().Add(-48*time.Hour))

	newRunOnceWorker(t, srv, repo).RunOnce(context.Background())

	assert.True(t, s3.hasObject(key), "active photo must never be deleted")
}

// 5. Upload interleaving: a re-upload that lands AFTER the list snapshot is
// caught by the live HEAD (fresh Last-Modified) and the object is protected.
func TestRunOnce_ReuploadAfterListIsProtectedByLiveHead(t *testing.T) {
	repo := newFakeSellerRepo()
	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	userID := uuid.New()
	key := storeKey(userID)
	s3.addObject(key, time.Now().Add(-48*time.Hour))
	// After the list snapshot is taken, simulate a re-upload landing.
	s3.onAfterList = func() {
		s3.setHeadLastModified(key, time.Now())
	}

	newRunOnceWorker(t, srv, repo).RunOnce(context.Background())

	assert.True(t, s3.hasObject(key),
		"an object re-uploaded after the snapshot must be protected by the live HEAD")
	assert.False(t, repo.isClaimed(key), "claim must be released when the candidate is skipped")
}

// 6. PATCH interleaving: a PATCH that activates the key after the active-key
// snapshot but before the claim must cause the claim to be refused (the
// worker must not delete a key that just became active).
func TestRunOnce_PatchActivatesAfterSnapshotIsProtectedByLiveClaim(t *testing.T) {
	repo := newFakeSellerRepo()
	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	userID := uuid.New()
	key := storeKey(userID)
	s3.addObject(key, time.Now().Add(-48*time.Hour))
	// The snapshot is copied, THEN the row becomes active — exactly the
	// "stale snapshot" case. The live claim must still refuse.
	repo.onAfterGetActiveKeys = func() {
		repo.setActive(key, userID)
	}

	newRunOnceWorker(t, srv, repo).RunOnce(context.Background())

	assert.True(t, s3.hasObject(key),
		"the live claim must refuse a key that became active after the snapshot")
}

// 7. DELETE failure: the claim is released so a later run retries; the object
// is never assumed gone.
func TestRunOnce_DeleteFailureReleasesClaim(t *testing.T) {
	repo := newFakeSellerRepo()
	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	key := storeKey(uuid.New())
	s3.addObject(key, time.Now().Add(-48*time.Hour))
	s3.deleteFailures[key] = true

	newRunOnceWorker(t, srv, repo).RunOnce(context.Background())

	assert.True(t, s3.hasObject(key), "object must remain after a failed DELETE")
	assert.False(t, repo.isClaimed(key), "claim must be released for a later retry")
}

// 8. Uncertain result: DELETE succeeds but the verifying HEAD errors — the
// worker must NOT assume success; it releases the claim and retries later.
func TestRunOnce_UncertainVerifyReleasesClaim(t *testing.T) {
	repo := newFakeSellerRepo()
	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	key := storeKey(uuid.New())
	s3.addObject(key, time.Now().Add(-48*time.Hour))
	// The live pre-delete HEAD must succeed; make only the post-delete HEAD
	// fail by arming the failure from within the DELETE hook.
	s3.onBeforeDelete = func(k string) {
		s3.headFailures[k] = http.StatusServiceUnavailable
	}

	newRunOnceWorker(t, srv, repo).RunOnce(context.Background())

	assert.False(t, repo.isClaimed(key),
		"an unverifiable DELETE must release the claim (never assumed gone)")
}

// 9. Crash recovery: a claim left set by a crashed pass whose object is
// already gone is released, so the key is usable by a future PATCH again.
func TestRunOnce_RecoversGoneObjectClaim(t *testing.T) {
	repo := newFakeSellerRepo()
	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	userID := uuid.New()
	key := storeKey(userID)
	// Simulate: worker claimed, DELETE succeeded, then crashed before release.
	repo.setClaimed(key, userID)
	// Object is gone (no S3 object).

	newRunOnceWorker(t, srv, repo).RunOnce(context.Background())

	assert.False(t, repo.isClaimed(key),
		"a claim for an already-gone object must be recovered (released)")
}

// 10. Two workers concurrently: an active key survives, and an orphan is
// deleted without error.
func TestRunOnce_TwoWorkers_ActiveKeySurvivesOrphanDeleted(t *testing.T) {
	repo := newFakeSellerRepo()
	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	activeUser := uuid.New()
	activeKey := storeKey(activeUser)
	repo.setActive(activeKey, activeUser)
	s3.addObject(activeKey, time.Now().Add(-48*time.Hour))

	orphanKey := storeKey(uuid.New())
	s3.addObject(orphanKey, time.Now().Add(-48*time.Hour))

	w1 := newRunOnceWorker(t, srv, repo)
	w2 := newRunOnceWorker(t, srv, repo)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); w1.RunOnce(context.Background()) }()
	go func() { defer wg.Done(); w2.RunOnce(context.Background()) }()
	wg.Wait()

	assert.True(t, s3.hasObject(activeKey), "active photo must survive two concurrent workers")
	assert.False(t, s3.hasObject(orphanKey), "orphan must be deleted")
	assert.False(t, repo.isClaimed(orphanKey), "claim must be released")
}

// 11. A malformed key is skipped without touching S3.
func TestRunOnce_InvalidKeySkipped(t *testing.T) {
	repo := newFakeSellerRepo()
	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	key := "images/stores/not-a-uuid.jpg"
	s3.addObject(key, time.Now().Add(-48*time.Hour))

	newRunOnceWorker(t, srv, repo).RunOnce(context.Background())

	assert.True(t, s3.hasObject(key), "a non-canonical key must never be deleted")
}

// 12. Adversarial: with many active keys and many orphans, every active
// object survives the pass.
func TestRunOnce_Adversarial_ActivePhotosNeverDeleted(t *testing.T) {
	repo := newFakeSellerRepo()
	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	activeKeys := make([]string, 0, 20)
	for i := 0; i < 20; i++ {
		uid := uuid.New()
		key := storeKey(uid)
		repo.setActive(key, uid)
		s3.addObject(key, time.Now().Add(-72*time.Hour))
		activeKeys = append(activeKeys, key)
	}
	for i := 0; i < 20; i++ {
		s3.addObject(storeKey(uuid.New()), time.Now().Add(-72*time.Hour))
	}

	newRunOnceWorker(t, srv, repo).RunOnce(context.Background())

	for _, key := range activeKeys {
		assert.True(t, s3.hasObject(key), "active photo deleted under adversarial load: %s", key)
	}
}

// 13. Adversarial: a re-upload that lands in the HEAD→DELETE window is not
// destroyed. The conditional delete (If-Match on the ETag captured by the
// HEAD) is refused with 412, so the fresh object — the seller's in-flight,
// not-yet-persisted photo — survives. This is the last active-photo-loss
// race and the reason the delete must be conditional.
func TestRunOnce_ConcurrentReuploadDuringDeleteIsProtected(t *testing.T) {
	repo := newFakeSellerRepo()
	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	userID := uuid.New()
	key := storeKey(userID)
	s3.addObject(key, time.Now().Add(-48*time.Hour))
	// Simulate a PUT landing between the worker's live HEAD and its DELETE:
	// the object is replaced with a fresh one, changing its ETag.
	s3.onBeforeDelete = func(k string) {
		s3.objects[k] = time.Now()
	}

	newRunOnceWorker(t, srv, repo).RunOnce(context.Background())

	assert.True(t, s3.hasObject(key),
		"a re-upload racing the DELETE must survive (conditional delete refused)")
	assert.False(t, repo.isClaimed(key), "claim must be released after the refused delete")
}
