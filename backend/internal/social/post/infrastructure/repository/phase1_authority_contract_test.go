package repository

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPhase1_PostLocationLabelWiring(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "post_repository_impl.go"))
	if err != nil {
		t.Fatalf("read post_repository_impl.go: %v", err)
	}
	src := string(data)

	for _, token := range []string{
		"location_label, latitude, longitude",
		"c.location_label, c.latitude, c.longitude",
		"post.LocationLabel",
		"LocationLabel:    locationLabel",
	} {
		if !strings.Contains(src, token) {
			t.Fatalf("post repository missing place wiring token: %q", token)
		}
	}

	// NEGATIVE: the purged duplicate text channel (posts.city/posts.province)
	// must never be reintroduced as a competing location authority.
	for _, forbidden := range []string{
		"city, province, location_label",
		"c.city, c.province, c.location_label",
	} {
		if strings.Contains(src, forbidden) {
			t.Fatalf("post repository must not read the purged city/province channel: %q", forbidden)
		}
	}
}

func TestPhase1_NewRepositoriesUseOnlyTheirOwnAuthority(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	dir := filepath.Dir(file)

	mention, err := os.ReadFile(filepath.Join(dir, "mention_repository_impl.go"))
	if err != nil {
		t.Fatalf("read mention repository: %v", err)
	}
	if !strings.Contains(string(mention), "mention_occurrences") {
		t.Fatal("mention repository must use mention_occurrences")
	}
	if strings.Contains(string(mention), "post_tagged_users") {
		t.Fatal("mention repository must not touch post_tagged_users")
	}
	if strings.Contains(string(mention), "post_mentioned_users") {
		t.Fatal("mention repository must not depend on the legacy post_mentioned_users table")
	}

	tagged, err := os.ReadFile(filepath.Join(dir, "tagged_user_repository_impl.go"))
	if err != nil {
		t.Fatalf("read tagged user repository: %v", err)
	}
	if !strings.Contains(string(tagged), "post_tagged_users") {
		t.Fatal("tagged user repository must use post_tagged_users")
	}
	if strings.Contains(string(tagged), "mention_occurrences") {
		t.Fatal("tagged user repository must not touch mention_occurrences")
	}
	if strings.Contains(string(tagged), "post_mentioned_users") {
		t.Fatal("tagged user repository must not depend on the legacy post_mentioned_users table")
	}
}
