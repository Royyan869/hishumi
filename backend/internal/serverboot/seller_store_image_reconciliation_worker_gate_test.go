package serverboot

import (
	"os"
	"testing"

	"github.com/hishumi/backend/internal/platform/s3presign"
	"go.uber.org/zap/zaptest"
)

// TestSellerStoreImageReconciliationWorker_DefaultOn verifies the worker is
// default-ON once storage config is valid (hygiene layer; deletions are
// guarded by grace period + row-level cleanup claim + HEAD verification).
func TestSellerStoreImageReconciliationWorker_DefaultOn(t *testing.T) {
	log := zaptest.NewLogger(t)
	os.Unsetenv("DISABLE_SELLER_STORE_IMAGE_RECONCILIATION_WORKER")

	if !workerEnabled("SELLER_STORE_IMAGE_RECONCILIATION_WORKER", true, log) {
		t.Fatal("SELLER_STORE_IMAGE_RECONCILIATION_WORKER should be enabled by default")
	}
}

// TestSellerStoreImageReconciliationWorker_DisabledByEnv verifies explicit
// disable via DISABLE_SELLER_STORE_IMAGE_RECONCILIATION_WORKER=true.
func TestSellerStoreImageReconciliationWorker_DisabledByEnv(t *testing.T) {
	log := zaptest.NewLogger(t)
	os.Setenv("DISABLE_SELLER_STORE_IMAGE_RECONCILIATION_WORKER", "true")
	defer os.Unsetenv("DISABLE_SELLER_STORE_IMAGE_RECONCILIATION_WORKER")

	if workerEnabled("SELLER_STORE_IMAGE_RECONCILIATION_WORKER", true, log) {
		t.Fatal("worker should be disabled when DISABLE_SELLER_STORE_IMAGE_RECONCILIATION_WORKER=true")
	}
}

// TestSellerStoreImageReconciliationWorker_EnabledByEnv verifies explicit
// enable override via DISABLE_...=false.
func TestSellerStoreImageReconciliationWorker_EnabledByEnv(t *testing.T) {
	log := zaptest.NewLogger(t)
	os.Setenv("DISABLE_SELLER_STORE_IMAGE_RECONCILIATION_WORKER", "false")
	defer os.Unsetenv("DISABLE_SELLER_STORE_IMAGE_RECONCILIATION_WORKER")

	if !workerEnabled("SELLER_STORE_IMAGE_RECONCILIATION_WORKER", true, log) {
		t.Fatal("worker should be enabled when DISABLE_SELLER_STORE_IMAGE_RECONCILIATION_WORKER=false")
	}
}

// TestSellerStoreImageReconciliationWorker_NotInDangerousRegistry verifies
// this worker does not require ACK_DANGEROUS_* (it deletes only orphaned
// grace-period-expired S3 objects behind a cleanup claim — no money, no
// user-state mutation).
func TestSellerStoreImageReconciliationWorker_NotInDangerousRegistry(t *testing.T) {
	_, err := CheckDangerousDormantGuard("SELLER_STORE_IMAGE_RECONCILIATION_WORKER")
	if err != nil {
		t.Fatalf("worker should not be in dangerous registry, got error: %v", err)
	}
}

// TestSellerStoreImageReconciliation_InvalidStorageConfigBlocksRegistration
// proves invalid storage configuration is handled explicitly: the start
// gate withholds registration entirely (instead of starting a worker whose
// every presign call would fail) even when the env gate would allow it.
func TestSellerStoreImageReconciliation_InvalidStorageConfigBlocksRegistration(t *testing.T) {
	log := zaptest.NewLogger(t)
	os.Unsetenv("DISABLE_SELLER_STORE_IMAGE_RECONCILIATION_WORKER")

	if sellerStoreImageReconciliationStartAllowed(s3presign.Config{}, log) {
		t.Fatal("empty storage config must block worker registration")
	}

	partial := s3presign.Config{Region: "ap-southeast-1"}
	if sellerStoreImageReconciliationStartAllowed(partial, log) {
		t.Fatal("partial storage config (missing keys/bucket) must block worker registration")
	}
}

// TestSellerStoreImageReconciliation_ValidStorageConfigAllowsRegistration
// proves a complete media-bucket presign config passes the explicit storage
// gate and flows into the standard env gate (default ON → registration).
func TestSellerStoreImageReconciliation_ValidStorageConfigAllowsRegistration(t *testing.T) {
	log := zaptest.NewLogger(t)
	os.Unsetenv("DISABLE_SELLER_STORE_IMAGE_RECONCILIATION_WORKER")

	valid := s3presign.Config{
		Region:    "ap-southeast-1",
		AccessKey: "test-access",
		SecretKey: "test-secret",
		Bucket:    "test-bucket",
	}
	if !sellerStoreImageReconciliationStartAllowed(valid, log) {
		t.Fatal("valid storage config should allow worker registration")
	}
}

// TestSellerStoreImageReconciliation_StartWorkersIdempotent_NoDuplicateLoop
// proves the lifecycle cannot double-start the worker: each lifecycle entry
// records whether it already started, so a second invocation is a no-op
// rather than a second goroutine loop. Records remain retained for StopWorkers.
func TestSellerStoreImageReconciliation_StartWorkersIdempotent_NoDuplicateLoop(t *testing.T) {
	starts := 0
	deps := &Dependencies{
		workerLifecycle: []workerLifecycleEntry{
			{
				worker:    &noopWorker{},
				start:     func() { starts++ },
				stopOrder: 1,
			},
		},
	}
	StartWorkers(deps)
	StartWorkers(deps)
	if starts != 1 {
		t.Fatalf("expected exactly 1 startup invocation, got %d", starts)
	}
}
