package http

import (
	"strings"
	"testing"
	"time"

	resolutionEntity "github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/s3presign"
)

func TestResolveAdminEvidenceURLs_RefreshesExpiredPresignedReadURL(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{
		PresignCfg: s3presign.Config{
			Region:    "ap-southeast-1",
			Bucket:    "hishumi-uploads",
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
		},
		ReadTTL: 5 * time.Minute,
	})
	t.Cleanup(func() {
		mediaresolve.SetDefaultConfig(mediaresolve.Config{})
	})

	expired := "https://hishumi-uploads.s3.ap-southeast-1.amazonaws.com/evidence/case-1.jpg?X-Amz-Signature=expired"
	external := "https://cdn.example.test/evidence/external.jpg"

	cs := &resolutionEntity.Case{
		EvidenceURLs:       []string{expired},
		SellerEvidenceURLs: []string{external},
	}
	resolveAdminEvidenceURLs(cs)

	if cs.EvidenceURLs[0] == expired {
		t.Fatal("presigned evidence URL must be refreshed, not reused")
	}
	if !strings.Contains(cs.EvidenceURLs[0], "X-Amz-Signature=") {
		t.Fatalf("refreshed evidence URL = %q, want a fresh presigned GET URL", cs.EvidenceURLs[0])
	}
	if !strings.Contains(cs.EvidenceURLs[0], "/evidence/case-1.jpg") {
		t.Fatalf("refreshed evidence URL = %q, want the original object key", cs.EvidenceURLs[0])
	}
	if cs.SellerEvidenceURLs[0] != external {
		t.Fatalf("external evidence URL = %q, want pass-through unchanged", cs.SellerEvidenceURLs[0])
	}
}

// TestResolveAdminEvidenceURLs_SensitiveFailsClosed locks the sensitive
// evidence path: KYC/private keys never become public/CDN URLs and resolution
// failures never fall back to the raw persisted key or expired presigned URL.
func TestResolveAdminEvidenceURLs_SensitiveFailsClosed(t *testing.T) {
	// Invalid/empty presign config forces resolution failure.
	mediaresolve.SetDefaultConfig(mediaresolve.Config{})
	t.Cleanup(func() {
		mediaresolve.SetDefaultConfig(mediaresolve.Config{})
	})

	rawKey := "evidence/case-1.jpg"
	expired := "https://hishumi-uploads.s3.ap-southeast-1.amazonaws.com/evidence/case-1.jpg?X-Amz-Signature=expired"
	kycKey := "kyc/user-1/identity_ktp/ktp.jpg"
	cs := &resolutionEntity.Case{
		EvidenceURLs:       []string{rawKey, expired},
		SellerEvidenceURLs: []string{kycKey},
	}
	resolveAdminEvidenceURLs(cs)

	for _, got := range append(append([]string{}, cs.EvidenceURLs...), cs.SellerEvidenceURLs...) {
		if got != "" {
			t.Fatalf("sensitive evidence must fail closed to empty on resolution error, got %q", got)
		}
	}
}
