package serverboot

import (
	"testing"
	"time"

	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/s3presign"
)

// testPostMediaCDNBase is the CDN base installed by
// configurePostMediaResolver.
//
// A configured CDN base makes resolution DETERMINISTIC: a persisted storage key
// resolves to `<CDNBaseURL>/<key>`. That determinism is what makes the
// "resolved URL differs from the persisted reference" proof meaningful — under
// the zero config an absolute URL passes through unchanged, so a projection that
// silently skipped resolution would still look green.
const testPostMediaCDNBase = "https://cdn.example.test/content-media"

// configurePostMediaResolver installs the canonical mediaresolve authority
// for the projection media proofs and restores the neutral zero config
// afterwards.
//
// Shared (untagged) test infrastructure: it was previously owned by a media
// proof file that tested the deleted chat-package media helper; the helper is
// gone, the config seam is not.
func configurePostMediaResolver(t *testing.T) {
	t.Helper()

	mediaresolve.SetDefaultConfig(mediaresolve.Config{
		PresignCfg: s3presign.Config{
			Region:    "ap-southeast-1",
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
			Bucket:    "hishumi-media",
		},
		CDNBaseURL: testPostMediaCDNBase,
		ReadTTL:    time.Minute,
	})
	t.Cleanup(func() {
		mediaresolve.SetDefaultConfig(mediaresolve.Config{})
	})
}
