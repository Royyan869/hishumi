package repository

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestPostRepository_EveryLocationLabelPathIsWired proves the post PLACE
// authority — the label plus its optional map pin — survives every write and
// read path. The old `city, province` second text channel is gone; a path that
// forgets `location_label`, `latitude`, or `longitude` would silently drop the
// author's place, so each path is checked by name.
func TestPostRepository_EveryLocationLabelPathIsWired(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "post_repository_impl.go"))
	if err != nil {
		t.Fatalf("read post_repository_impl.go: %v", err)
	}
	src := string(data)

	cases := []struct {
		name     string
		start    string
		end      string
		required []string
	}{
		{
			name:  "Create",
			start: "func (r *PostRepositoryImpl) Create(",
			end:   "func (r *PostRepositoryImpl) CreateMedia(",
			required: []string{
				"location_label, latitude, longitude",
				"post.LocationLabel",
				"post.Latitude",
				"post.Longitude",
			},
		},
		{
			name:  "Update",
			start: "func (r *PostRepositoryImpl) Update(",
			end:   "func (r *PostRepositoryImpl) ListByAuthor(",
			required: []string{
				"location_label = $3",
				"latitude = $4, longitude = $5",
				"post.LocationLabel",
				"post.Latitude",
			},
		},
		{
			name:  "GetByID",
			start: "func (r *PostRepositoryImpl) GetByID(",
			end:   "func (r *PostRepositoryImpl) GetForUpdate(",
			required: []string{
				"location_label, latitude, longitude",
				"LocationLabel:    locationLabel",
				"Latitude:         latitude",
			},
		},
		{
			name:  "GetForUpdate",
			start: "func (r *PostRepositoryImpl) GetForUpdate(",
			end:   "func (r *PostRepositoryImpl) Update(",
			required: []string{
				"location_label, latitude, longitude",
				"LocationLabel:    locationLabel",
				"Latitude:         latitude",
			},
		},
		{
			name:  "ListByAuthor",
			start: "func (r *PostRepositoryImpl) ListByAuthor(",
			end:   "func (r *PostRepositoryImpl) ListDeletedByAuthor(",
			required: []string{
				"c.location_label, c.latitude, c.longitude",
				"LocationLabel:    locationLabel",
				"Latitude:         latitude",
			},
		},
		{
			name:  "ListDeletedByAuthor",
			start: "func (r *PostRepositoryImpl) ListDeletedByAuthor(",
			end:   "func (r *PostRepositoryImpl) ListPurgeableIDs(",
			required: []string{
				"c.location_label, c.latitude, c.longitude",
				"LocationLabel:    locationLabel",
				"Latitude:         latitude",
			},
		},
		{
			name:  "ListTrending",
			start: "func (r *PostRepositoryImpl) ListTrending(",
			end:   "func (r *PostRepositoryImpl) GetMedia(",
			required: []string{
				"c.location_label, c.latitude, c.longitude",
				"&p.LocationLabel",
				"&p.Latitude",
				"&p.Longitude",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start := strings.Index(src, tc.start)
			if start < 0 {
				t.Fatalf("function start not found: %q", tc.start)
			}
			end := strings.Index(src[start:], tc.end)
			if end < 0 {
				t.Fatalf("function end not found after %q: %q", tc.start, tc.end)
			}
			block := src[start : start+end]
			// NEGATIVE: the obsolete duplicate text channel must never return.
			if strings.Contains(block, "c.city, c.province") || strings.Contains(block, "city, province, location_label") {
				t.Fatalf("%s still carries the purged city/province text channel", tc.name)
			}
			for _, token := range tc.required {
				if !strings.Contains(block, token) {
					t.Fatalf("%s missing place token %q", tc.name, token)
				}
			}
		})
	}
}
