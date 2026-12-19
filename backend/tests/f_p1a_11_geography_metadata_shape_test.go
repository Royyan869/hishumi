package tests

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	fp1a11GeographyWriteOrReadSQL = regexp.MustCompile(`(?i)\b(FROM|JOIN|INTO|UPDATE)\s+(public\.)?canonical_geographies\b`)
	fp1a11AddressReadSQL          = regexp.MustCompile(`(?i)\b(FROM|JOIN)\s+(public\.)?addresses\b`)
	fp1a11BlockComment            = regexp.MustCompile(`(?s)/\*.*?\*/`)
	fp1a11LineComment             = regexp.MustCompile(`(?m)//.*$`)
	fp1a11ReadOnlyWriteSQL        = []*regexp.Regexp{
		regexp.MustCompile(`(?im)^\s*INSERT\s+INTO\b`),
		regexp.MustCompile(`(?im)^\s*UPDATE\s+[a-z_][a-z0-9_]*\b`),
		regexp.MustCompile(`(?im)^\s*DELETE\s+FROM\b`),
		regexp.MustCompile(`\.Exec\(`),
	}
)

func readFP1A11Source(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func stripFP1A11Comments(src string) string {
	src = fp1a11BlockComment.ReplaceAllString(src, "")
	return fp1a11LineComment.ReplaceAllString(src, "")
}

// TestFP1A11_GeographyMetadataOwnershipShape locks F-P1A-11:
//   - canonical_geographies is read only through the Platform geography owner
//     query contract; no consumer contains direct SQL against it;
//   - addresses geography metadata is read only through the Identity owner
//     query contract (identity/query), not viewercontext or handlers;
//   - promotion contract receives the Platform geography contract explicitly
//     from the composition root.
func TestFP1A11_GeographyMetadataOwnershipShape(t *testing.T) {
	root := filepath.Join("..", "internal")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel := filepath.ToSlash(path)
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := stripFP1A11Comments(string(b))

		if !strings.HasPrefix(rel, "../internal/platform/geography/") {
			if loc := fp1a11GeographyWriteOrReadSQL.FindString(src); loc != "" {
				t.Errorf("%s contains direct canonical geography SQL %q; use the Platform geography owner query contract", rel, loc)
			}
		}
		if !strings.HasPrefix(rel, "../internal/identity/address/") &&
			!strings.HasPrefix(rel, "../internal/identity/query/") {
			if loc := fp1a11AddressReadSQL.FindString(src); loc != "" {
				t.Errorf("%s contains direct identity address SQL %q; use the Identity owner query contract", rel, loc)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk production sources: %v", err)
	}

	contractService := readFP1A11Source(t, "../internal/pricing/promotion/contract/application/contract_service.go")
	if strings.Contains(contractService, "canonical_geographies") {
		t.Error("promotion contract service must not reference canonical_geographies directly")
	}
	for _, required := range []string{
		"geographyPlatform.Repository",
		"canonicalGeography geographyPlatform.Repository",
		"canonicalGeography.GetByCode(ctx, tx, cid)",
	} {
		if !strings.Contains(contractService, required) {
			t.Errorf("promotion contract service missing Platform geography query contract token %q", required)
		}
	}

	geographyRepo := readFP1A11Source(t, "../internal/platform/geography/repository.go")
	if !strings.Contains(geographyRepo, "FROM canonical_geographies") {
		t.Error("Platform geography repository must remain the owner of canonical_geographies SELECT reads")
	}
	for _, pattern := range fp1a11ReadOnlyWriteSQL {
		if loc := pattern.FindString(geographyRepo); loc != "" {
			t.Errorf("Platform geography repository must be read-only, found %q", strings.TrimSpace(loc))
		}
	}

	identityQuery := readFP1A11Source(t, "../internal/identity/query/query.go")
	for _, required := range []string{"GetPrimaryAddressGeography(", "FROM addresses"} {
		if !strings.Contains(identityQuery, required) {
			t.Errorf("identity query contract missing %q", required)
		}
	}
	for _, pattern := range fp1a11ReadOnlyWriteSQL {
		if loc := pattern.FindString(identityQuery); loc != "" {
			t.Errorf("identity query contract must be read-only, found %q", strings.TrimSpace(loc))
		}
	}

	viewerGeo := readFP1A11Source(t, "../internal/governance/viewercontext/geography.go")
	for _, required := range []string{
		"identityquery.Reader",
		"GetPrimaryAddressGeography(ctx, tx, viewerID)",
	} {
		if !strings.Contains(viewerGeo, required) {
			t.Errorf("viewer geography resolver missing Identity query contract token %q", required)
		}
	}
	if fp1a11AddressReadSQL.MatchString(viewerGeo) {
		t.Error("viewer geography resolver must not issue direct addresses SQL")
	}

	handlers := map[string]string{
		"../internal/discovery/search/delivery/http/search_handler.go":   "h.identityQuery",
		"../internal/social/feed/delivery/http/feed_handler.go":          "h.identityQuery",
		"../internal/commerce/forsale/delivery/http/for_sale_handler.go": "h.identityQuery",
		"../internal/commerce/auction/delivery/http/auction_handler.go":  "h.identityQuery",
	}
	for rel, required := range handlers {
		src := readFP1A11Source(t, rel)
		if strings.Contains(src, "ResolveViewerGeography(ctx, h.db") {
			t.Errorf("%s still resolves viewer geography from a raw handler DB handle", rel)
		}
		if !strings.Contains(src, required) {
			t.Errorf("%s missing injected identity query reader token %q", rel, required)
		}
	}

	deps := readFP1A11Source(t, "../internal/serverboot/dependencies.go")
	start := strings.Index(deps, "contractApp.NewPromotionContractService(")
	if start < 0 {
		t.Fatal("serverboot missing canonical promotion contract service construction")
	}
	window := deps[start:]
	if end := strings.Index(window, "\n)\n"); end >= 0 {
		window = window[:end]
	}
	if !strings.Contains(window, "geographyRepo") {
		t.Error("composition root must inject the Platform geography repository into the promotion contract service")
	}
	for _, required := range []string{
		"geographyRepo := geographyPlatform.NewRepository",
		"identityQueryReader := identityQuery.NewPostgresReader",
		"forSaleHandler.SetIdentityQuery(identityQueryReader)",
		"auctionHandler.SetIdentityQuery(identityQueryReader)",
		"feedHandler.SetIdentityQuery(identityQueryReader)",
		"searchHandler.SetIdentityQuery(identityQueryReader)",
	} {
		if !strings.Contains(deps, required) {
			t.Errorf("composition root missing required geography/identity query wiring %q", required)
		}
	}
}
