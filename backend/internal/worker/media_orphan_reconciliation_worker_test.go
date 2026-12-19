package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hishumi/backend/internal/platform/s3presign"
)

// TestShouldDeleteMediaOrphan locks the cleanup decision:
//   - referenced objects are NEVER deleted (valid entity media safety);
//   - young objects are NEVER deleted (in-flight creation intent safety);
//   - only OLD + UNREFERENCED objects are reclaimable.
func TestShouldDeleteMediaOrphan(t *testing.T) {
	now := time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)
	minAge := 48 * time.Hour

	tests := []struct {
		name       string
		lastMod    time.Time
		referenced bool
		want       bool
	}{
		{
			name:       "referenced object is never deleted regardless of age",
			lastMod:    now.Add(-30 * 24 * time.Hour),
			referenced: true,
			want:       false,
		},
		{
			name:       "young unreferenced object is kept (in-flight intent)",
			lastMod:    now.Add(-1 * time.Hour),
			referenced: false,
			want:       false,
		},
		{
			name:       "boundary: exactly minAge unreferenced is deleted",
			lastMod:    now.Add(-minAge),
			referenced: false,
			want:       true,
		},
		{
			name:       "old unreferenced orphan is deleted",
			lastMod:    now.Add(-72 * time.Hour),
			referenced: false,
			want:       true,
		},
		{
			name:       "zero LastModified is never deleted (defensive)",
			lastMod:    time.Time{},
			referenced: false,
			want:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldDeleteMediaOrphan(tt.lastMod, now, minAge, tt.referenced); got != tt.want {
				t.Fatalf("shouldDeleteMediaOrphan = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestShouldConsiderMediaOrphan is the cheap age pre-filter only — the REAL
// reclaim authority is the expired media_staging claim (see runOnce).
func TestShouldConsiderMediaOrphan(t *testing.T) {
	now := time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)
	if shouldConsiderMediaOrphan(now.Add(-time.Hour), now, 48*time.Hour) {
		t.Fatal("young object must not even be considered")
	}
	if !shouldConsiderMediaOrphan(now.Add(-72*time.Hour), now, 48*time.Hour) {
		t.Fatal("old object should be considered (staging claim still required)")
	}
	if shouldConsiderMediaOrphan(time.Time{}, now, 48*time.Hour) {
		t.Fatal("zero LastModified must never be considered")
	}
}

// TestMediaOrphanPrefixes_LockedToCreationLifecycleFolders proves the worker
// only scans the folders the mobile creation lifecycle uploads into — it can
// never touch chat/evidence/identity media.
func TestMediaOrphanPrefixes_LockedToCreationLifecycleFolders(t *testing.T) {
	want := map[string]bool{
		"images/content/":  true,
		"videos/content/":  true,
		"images/commerce/": true,
		"videos/commerce/": true,
	}
	if len(mediaOrphanPrefixes) != len(want) {
		t.Fatalf("prefix count = %d, want %d", len(mediaOrphanPrefixes), len(want))
	}
	for _, p := range mediaOrphanPrefixes {
		if !want[p] {
			t.Fatalf("unexpected prefix %q — worker must stay scoped to creation-lifecycle folders", p)
		}
	}
	for _, forbidden := range []string{"images/chat/", "images/evidence/", "images/identity/", "images/stores/", "images/avatars/"} {
		for _, p := range mediaOrphanPrefixes {
			if p == forbidden {
				t.Fatalf("prefix %q must not be scanned by the media orphan worker", forbidden)
			}
		}
	}
}

type fakePostRefs struct {
	referenced bool
	err        error
}

func (f fakePostRefs) IsMediaReferenced(context.Context, string) (bool, error) {
	return f.referenced, f.err
}

type fakeProductRefs struct {
	referenced bool
	err        error
}

func (f fakeProductRefs) IsProductMediaReferenced(context.Context, string) (bool, error) {
	return f.referenced, f.err
}

type fakeCreativeRefs struct {
	referenced bool
	err        error
}

func (f fakeCreativeRefs) IsCreativeMediaReferenced(context.Context, string) (bool, error) {
	return f.referenced, f.err
}

// TestMediaOrphanReferenceContractFailClosed proves the worker never treats a
// missing or failing owner-domain reference contract as "unreferenced".
func TestMediaOrphanReferenceContractFailClosed(t *testing.T) {
	ctx := context.Background()
	key := "images/content/check.jpg"

	w := NewMediaOrphanReconciliationWorker(nil, MediaReferenceSources{}, zeroPresignCfg(), nil)
	if _, err := w.isReferenced(ctx, key); err == nil {
		t.Fatal("missing owner-domain contracts must fail closed with an error")
	}

	w = NewMediaOrphanReconciliationWorker(nil, MediaReferenceSources{
		Posts:     fakePostRefs{referenced: false},
		Products:  fakeProductRefs{referenced: false},
		Creatives: fakeCreativeRefs{referenced: true},
	}, zeroPresignCfg(), nil)
	got, err := w.isReferenced(ctx, key)
	if err != nil || !got {
		t.Fatalf("isReferenced = (%v, %v), want (true, nil) when any owner references key", got, err)
	}

	for name, refs := range map[string]MediaReferenceSources{
		"post query error": {
			Posts: fakePostRefs{err: errors.New("boom")}, Products: fakeProductRefs{}, Creatives: fakeCreativeRefs{},
		},
		"product query error": {
			Posts: fakePostRefs{}, Products: fakeProductRefs{err: errors.New("boom")}, Creatives: fakeCreativeRefs{},
		},
		"creative query error": {
			Posts: fakePostRefs{}, Products: fakeProductRefs{}, Creatives: fakeCreativeRefs{err: errors.New("boom")},
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := NewMediaOrphanReconciliationWorker(nil, refs, zeroPresignCfg(), nil)
			if _, err := w.isReferenced(ctx, key); err == nil {
				t.Fatal("owner-domain query error must fail closed")
			}
		})
	}
}

func zeroPresignCfg() s3presign.Config { return s3presign.Config{} }
