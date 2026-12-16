//go:build integration

package worker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	sellerRepoImpl "github.com/hishumi/backend/internal/commerce/seller/infrastructure/repository"
	sellerrepoiface "github.com/hishumi/backend/internal/commerce/seller/repository"
	"github.com/hishumi/backend/internal/platform/s3presign"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// newIntegrationWorker wires a worker to the REAL test database and a fake S3
// server (via the injectable HTTP client), so a full RunOnce pass touches real
// SQL claim semantics.
func newIntegrationWorker(
	t *testing.T,
	testDB *testdb.TestDB,
	repo sellerrepoiface.SellerRepository,
	srv *httptest.Server,
) *SellerStoreImageReconciliationWorker {
	t.Helper()
	target, err := url.Parse(srv.URL)
	require.NoError(t, err)

	w := NewSellerStoreImageReconciliationWorker(
		testDB.WithTx,
		zap.NewNop(),
		s3presign.Config{Region: "test", AccessKey: "a", SecretKey: "s", Bucket: "b"},
		repo,
	)
	w.SetHTTPClient(&http.Client{Transport: &rewriteTransport{target: target}})
	return w
}

func queryClaim(t *testing.T, testDB *testdb.TestDB, userID uuid.UUID) (*string, *time.Time) {
	t.Helper()
	var claim *string
	var claimedAt *time.Time
	err := testDB.Pool().QueryRow(context.Background(), `
		SELECT store_image_cleanup_claim, store_image_cleanup_claim_at
		FROM seller_profiles WHERE user_id = $1
	`, userID).Scan(&claim, &claimedAt)
	require.NoError(t, err)
	return claim, claimedAt
}

// TestSellerStoreImageCleanupClaimLease proves the crash-recovery lease: a
// fresh claim is not stealable, but a claim older than the lease window can
// be re-acquired (a crashed worker's claim is recovered).
func TestSellerStoreImageCleanupClaimLease(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := sellerRepoImpl.NewSellerRepository()
	ctx := context.Background()

	userID := uuid.New()
	seedSellerWithoutImage(t, testDB, repo, userID)
	orphanKey := "images/stores/" + uuid.New().String() + ".jpg"

	claim := func() bool {
		var claimed bool
		require.NoError(t, testDB.WithTx(ctx, func(tx dbpkg.Tx) error {
			var innerErr error
			claimed, innerErr = repo.ClaimStoreImageCleanup(ctx, tx, userID, orphanKey)
			return innerErr
		}))
		return claimed
	}

	// Fresh claim succeeds.
	require.True(t, claim(), "first claim must succeed")
	// A second claim while the lease is fresh must be refused.
	assert.False(t, claim(), "a live (fresh) claim must not be stealable")

	// The recorded lease timestamp must be set.
	storedClaim, claimedAt := queryClaim(t, testDB, userID)
	require.NotNil(t, storedClaim)
	assert.Equal(t, orphanKey, *storedClaim)
	require.NotNil(t, claimedAt)

	// Age the lease beyond the window to simulate a crashed worker.
	_, err := testDB.Pool().Exec(ctx, `
		UPDATE seller_profiles
		SET store_image_cleanup_claim_at = NOW() - INTERVAL '2 hours'
		WHERE user_id = $1
	`, userID)
	require.NoError(t, err)

	// The stale claim is re-acquirable.
	assert.True(t, claim(), "a stale claim (crashed worker) must be recoverable")

	// Release clears both the claim and the lease.
	require.NoError(t, testDB.WithTx(ctx, func(tx dbpkg.Tx) error {
		return repo.ReleaseStoreImageCleanup(ctx, tx, userID, orphanKey)
	}))
	storedClaim, claimedAt = queryClaim(t, testDB, userID)
	assert.Nil(t, storedClaim, "release must clear the claim")
	assert.Nil(t, claimedAt, "release must clear the lease timestamp")
}

// TestSellerStoreImageRunOnce_ReleasesClaimForGoneObject proves crash
// recovery end-to-end against real SQL: a claim whose object is gone (DELETE
// succeeded, release never ran, worker crashed) is released on the next pass,
// so the key becomes PATCH-activatable again.
func TestSellerStoreImageRunOnce_ReleasesClaimForGoneObject(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := sellerRepoImpl.NewSellerRepository()
	ctx := context.Background()

	userID := uuid.New()
	seedSellerWithoutImage(t, testDB, repo, userID)
	key := "images/stores/" + userID.String() + ".jpg"

	// A claim with no S3 object = residue of a crash after a successful delete.
	require.NoError(t, testDB.WithTx(ctx, func(tx dbpkg.Tx) error {
		claimed, innerErr := repo.ClaimStoreImageCleanup(ctx, tx, userID, key)
		require.True(t, claimed)
		return innerErr
	}))

	s3 := newFakeS3Server()
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	newIntegrationWorker(t, testDB, repo, srv).RunOnce(ctx)

	claim, claimedAt := queryClaim(t, testDB, userID)
	assert.Nil(t, claim, "claim for a gone object must be released")
	assert.Nil(t, claimedAt)
}

// TestSellerStoreImageRunOnce_ActiveSurvivesOrphanDeleted proves the full
// pass against real SQL: the active key is protected and an old orphan is
// deleted with its claim released.
func TestSellerStoreImageRunOnce_ActiveSurvivesOrphanDeleted(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	repo := sellerRepoImpl.NewSellerRepository()
	ctx := context.Background()

	// Active seller (row points at its key).
	activeUser := uuid.New()
	activeKey := "images/stores/" + activeUser.String() + ".jpg"
	seedSellerWithImage(t, testDB, repo, activeUser, activeKey)

	// Orphan key belonging to a different, image-less seller.
	orphanUser := uuid.New()
	seedSellerWithoutImage(t, testDB, repo, orphanUser)
	orphanKey := "images/stores/" + orphanUser.String() + ".jpg"

	s3 := newFakeS3Server()
	s3.addObject(activeKey, time.Now().Add(-72*time.Hour))
	s3.addObject(orphanKey, time.Now().Add(-72*time.Hour))
	srv := httptest.NewServer(s3.handler())
	defer srv.Close()

	newIntegrationWorker(t, testDB, repo, srv).RunOnce(ctx)

	assert.True(t, s3.hasObject(activeKey), "active photo must survive")
	assert.False(t, s3.hasObject(orphanKey), "orphan must be deleted")
	orphanClaim, _ := queryClaim(t, testDB, orphanUser)
	assert.Nil(t, orphanClaim, "orphan claim must be released")
}
