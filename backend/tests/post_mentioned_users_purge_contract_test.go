package tests

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPostMentionedUsersPurgedFromProductionCode proves the legacy authority
// has no production Go reader/writer left. The migrations directory (canonical
// baseline only) is excluded from the sweep. Test files are excluded because
// negative proof fixtures may need to name the forbidden identifier.
func TestPostMentionedUsersPurgedFromProductionCode(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatalf("resolve backend root: %v", err)
	}

	var offenders []string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			name := entry.Name()
			if name == ".git" || name == "vendor" || name == "migrations" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(data), "post_mentioned_users") {
			rel, _ := filepath.Rel(root, path)
			offenders = append(offenders, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk backend sources: %v", err)
	}
	if len(offenders) > 0 {
		t.Fatalf("legacy post_mentioned_users still referenced by production code: %v", offenders)
	}
}
