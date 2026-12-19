package tests

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func readFP1A08Source(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

// TestFP1A08_MediaOwnershipBoundaryShape locks F-P1A-08:
//   - the orphan reconciliation worker performs no direct SQL against
//     business metadata or platform staging tables;
//   - metadata reference checks go through explicit owner-domain query
//     contracts;
//   - staging row mutations stay in platform/mediastaging;
//   - the generic upload allowlist no longer advertises evidence namespaces.
func TestFP1A08_MediaOwnershipBoundaryShape(t *testing.T) {
	workerSrc := readFP1A08Source(t, "../internal/worker/media_orphan_reconciliation_worker.go")

	directOwnerSQL := regexp.MustCompile(`(?i)\b(SELECT|UPDATE|DELETE\s+FROM|INSERT\s+INTO|FROM|JOIN)\b[^\n]*(post_media|comment_media|products|promotion_creative_media_assets|media_staging)\b`)
	if loc := directOwnerSQL.FindString(workerSrc); loc != "" {
		t.Errorf("media orphan worker still contains direct cross-domain/staging SQL: %q", loc)
	}
	if regexp.MustCompile(`(?i)\b(SELECT|UPDATE|DELETE|INSERT|FROM|JOIN)\b`).MatchString(workerSrc) &&
		strings.Contains(workerSrc, "QueryRow(") {
		t.Errorf("media orphan worker must not issue SQL directly; use owner-domain contracts")
	}
	for _, required := range []string{
		"MediaStagingAuthority",
		"PostMediaReferenceReader",
		"ProductMediaReferenceReader",
		"CreativeMediaReferenceReader",
		"MediaReferenceSources",
		"IsMediaReferenced(",
		"IsProductMediaReferenced(",
		"IsCreativeMediaReferenced(",
		"Validate() error",
	} {
		if !strings.Contains(workerSrc, required) {
			t.Errorf("media orphan worker missing owner-domain contract token %q", required)
		}
	}
	if strings.Contains(workerSrc, "func (w *MediaOrphanReconciliationWorker) isReferenced") &&
		strings.Contains(workerSrc, `FROM post_media`) {
		t.Error("worker isReferenced must not query post_media directly")
	}

	// Owner-domain read contracts keep their SQL in the owning packages and are
	// read-only (no writes/Exec).
	ownerQueries := map[string][]string{
		"../internal/social/post/query/query.go":       {"IsMediaReferenced", "post_media", "comment_media"},
		"../internal/commerce/query/query.go":          {"IsProductMediaReferenced", "products"},
		"../internal/pricing/promotion/query/query.go": {"IsCreativeMediaReferenced", "IsCreativeMediaAttached", "promotion_creative_media_assets"},
	}
	for rel, required := range ownerQueries {
		src := readFP1A08Source(t, rel)
		if !regexp.MustCompile(`(?i)\bSELECT\b`).MatchString(src) {
			t.Errorf("%s must contain its owner-domain SELECT reads", rel)
		}
		for _, token := range required {
			if !strings.Contains(src, token) {
				t.Errorf("%s missing required owner-domain token %q", rel, token)
			}
		}
		for _, pattern := range []*regexp.Regexp{
			regexp.MustCompile(`(?im)^\s*INSERT\s+INTO\b`),
			regexp.MustCompile(`(?im)^\s*UPDATE\s+[a-z_][a-z0-9_]*\b`),
			regexp.MustCompile(`(?im)^\s*DELETE\s+FROM\b`),
			regexp.MustCompile(`\.Exec\(`),
		} {
			if loc := pattern.FindString(src); loc != "" {
				t.Errorf("%s must be read-only, found %q", rel, strings.TrimSpace(loc))
			}
		}
	}

	// Platform staging authority owns media_staging mutations.
	stagingSrc := readFP1A08Source(t, "../internal/platform/mediastaging/store.go")
	for _, token := range []string{"ClaimExpired", "ReleaseClaim", "FinalizeClaim", "ListDeadClaimedKeys", "LoadMeta"} {
		if !strings.Contains(stagingSrc, token) {
			t.Errorf("platform mediastaging store missing staging authority method %q", token)
		}
	}

	// Generic upload allowlist rejects private evidence namespaces.
	handlerSrc := readFP1A08Source(t, "../internal/platform/mediaupload/handler.go")
	for _, forbidden := range []string{`"images/evidence"`, `"videos/evidence"`} {
		if strings.Contains(handlerSrc, forbidden) {
			t.Errorf("generic media upload allowlist still contains prohibited namespace %s", forbidden)
		}
	}

	// Composition root wires owner contracts explicitly.
	serverbootSrc := readFP1A08Source(t, "../internal/serverboot/dependencies.go")
	for _, required := range []string{
		"postQuery.NewPostgresReader",
		"mediastaging.NewStore",
		"IsCreativeMediaAttached",
		"MediaReferenceSources",
	} {
		if !strings.Contains(serverbootSrc, required) {
			t.Errorf("serverboot missing required media ownership wiring %q", required)
		}
	}
}
