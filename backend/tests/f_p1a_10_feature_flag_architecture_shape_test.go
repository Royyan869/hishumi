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
	fp1a10BlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	fp1a10LineComment  = regexp.MustCompile(`(?m)//.*$`)
	fp1a10PlatformSQL  = regexp.MustCompile(`(?i)\b(?:FROM|JOIN|INTO|UPDATE)\s+(?:public\.)?platform_configs\b`)
)

func readFP1A10Source(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func stripFP1A10Comments(src string) string {
	src = fp1a10BlockComment.ReplaceAllString(src, "")
	return fp1a10LineComment.ReplaceAllString(src, "")
}

// TestFP1A10_FeatureFlagOwnershipAndEvaluationShape locks the canonical
// Platform feature-flag architecture:
//   - platform_configs SQL is owned only by the Platform config repository;
//   - the HTTP handler delegates to the single featureflag evaluation boundary
//     and owns no local evaluator or allowlist;
//   - the key registry/validators/financial authority live only in the config
//     catalog, not duplicated in the HTTP handler;
//   - promotion consumers use the shared featureflag.Evaluator contract and
//     never the removed ConfigService evaluator;
//   - no cache/outbox machinery is introduced while OQ-P1A-13 is open;
//   - the composition root wires the evaluator explicitly to every consumer.
func TestFP1A10_FeatureFlagOwnershipAndEvaluationShape(t *testing.T) {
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
		src := stripFP1A10Comments(string(b))
		if strings.HasPrefix(rel, "../internal/platform/config/infrastructure/repository/") {
			return nil
		}
		if loc := fp1a10PlatformSQL.FindString(src); loc != "" {
			t.Errorf("%s contains direct platform_configs SQL %q; consume Platform Config/featureflag contracts", rel, loc)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk production sources: %v", err)
	}

	repo := readFP1A10Source(t, "../internal/platform/config/infrastructure/repository/platform_config_repository_impl.go")
	for _, required := range []string{"FROM platform_configs", "INSERT INTO platform_configs"} {
		if !strings.Contains(repo, required) {
			t.Errorf("platform config repository missing canonical SQL %q", required)
		}
	}

	handler := stripFP1A10Comments(readFP1A10Source(t, "../internal/platform/config/delivery/http/platform_config_handler.go"))
	for _, required := range []string{
		"featureFlags     featureflag.PublicEvaluator",
		"featureflag.IsPublicFlag(key)",
		"h.featureFlags.EvaluatePublic(ctx, tx, key)",
		"platformconfigCatalog.Lookup(key)",
		"platformconfigCatalog.ValidateValue(key, rawValue)",
	} {
		if !strings.Contains(handler, required) {
			t.Errorf("platform config handler missing canonical feature-flag/config token %q", required)
		}
	}
	for _, forbidden := range []string{
		"func (h *PlatformConfigHandler) isFeatureEnabled",
		"publicFeatureFlagKeys",
		"financialConfigKeys",
		"notEditableConfigKeys",
		"configValueValidators",
		"configTextValidators",
		"ValueText == \"enabled\"",
		"value_text == \"enabled\"",
		"promotion_delivery_enabled",
	} {
		if strings.Contains(handler, forbidden) {
			t.Errorf("platform config handler still owns duplicate allowlist/validator/evaluator token %q", forbidden)
		}
	}

	catalogSrc := stripFP1A10Comments(readFP1A10Source(t, "../internal/platform/config/catalog/catalog.go"))
	for _, required := range []string{
		"func ValidateKeyName",
		"func ValidateValue",
		"func FeatureFlagDefinition",
		"func IsPublicFeatureFlag",
		"func ParseFeatureFlagValue",
		"KeyPromotionDeliveryEnabled",
		"PublicFeatureFlag: true",
	} {
		if !strings.Contains(catalogSrc, required) {
			t.Errorf("config catalog missing single-registry token %q", required)
		}
	}
	if strings.Count(catalogSrc, "PublicFeatureFlag: true") != 1 {
		t.Errorf("public feature-flag allowlist must contain only the existing promotion_delivery_enabled entry (OQ-P1A-13 open)")
	}

	configService := stripFP1A10Comments(readFP1A10Source(t, "../internal/platform/config/application/config_service.go"))
	if strings.Contains(configService, "IsPromotionDeliveryEnabled") {
		t.Error("ConfigService must not retain the old duplicate feature-flag evaluator")
	}
	if !strings.Contains(configService, "GetActiveTermsVersion") {
		t.Error("ConfigService must expose the Platform config owner read for terms_active_version")
	}

	flagSrc := stripFP1A10Comments(readFP1A10Source(t, "../internal/platform/featureflag/service.go"))
	for _, required := range []string{
		"type Evaluator interface",
		"type PublicEvaluator interface",
		"func (s *Service) Evaluate(",
		"func (s *Service) EvaluatePublic(",
		"ErrUnknownFlag",
		"ErrFlagNotConfigured",
		"ErrInvalidFlagConfig",
		"configcatalog.ParseFeatureFlagValue(def.Key, value)",
	} {
		if !strings.Contains(flagSrc, required) {
			t.Errorf("featureflag service missing canonical boundary token %q", required)
		}
	}
	for _, forbidden := range []string{"sync.Map", "sync.RWMutex", "platform/outbox", "outbox.Envelope"} {
		if strings.Contains(flagSrc, forbidden) {
			t.Errorf("featureflag service must not add cache/outbox machinery while OQ-P1A-13 is open: found %q", forbidden)
		}
	}

	consumers := map[string]string{
		"../internal/pricing/promotion/contract/application/contract_service.go":  "s.featureFlags.Evaluate(ctx, tx, featureflag.FlagPromotionDeliveryEnabled)",
		"../internal/pricing/promotion/contract/application/selection_service.go": "s.featureFlags.Evaluate(ctx, tx, featureflag.FlagPromotionDeliveryEnabled)",
		"../internal/pricing/promotion/delivery/application/delivery_service.go":  "s.featureFlags.Evaluate(ctx, tx, featureflag.FlagPromotionDeliveryEnabled)",
	}
	for rel, required := range consumers {
		src := stripFP1A10Comments(readFP1A10Source(t, rel))
		if !strings.Contains(src, "featureflag.Evaluator") {
			t.Errorf("%s must consume the featureflag.Evaluator contract", rel)
		}
		if !strings.Contains(src, required) {
			t.Errorf("%s missing shared feature-flag evaluation call %q", rel, required)
		}
		if strings.Contains(src, "IsPromotionDeliveryEnabled") {
			t.Errorf("%s still calls the removed ConfigService feature-flag evaluator", rel)
		}
	}

	authHandler := stripFP1A10Comments(readFP1A10Source(t, "../internal/identity/auth/delivery/http/auth_handler.go"))
	for _, required := range []string{
		"type ActiveTermsVersionReader interface",
		"GetActiveTermsVersion(ctx context.Context, tx db.Tx)",
		"h.activeTermsVersionReader.GetActiveTermsVersion(ctx, tx)",
	} {
		if !strings.Contains(authHandler, required) {
			t.Errorf("auth handler missing Platform config owner contract token %q", required)
		}
	}
	if strings.Contains(authHandler, "FROM platform_configs") {
		t.Error("auth handler must not query platform_configs directly")
	}

	deps := readFP1A10Source(t, "../internal/serverboot/dependencies.go")
	for _, required := range []string{
		"featureFlagService := featureflag.NewService(platformConfigRepo)",
		"authHandler.SetActiveTermsVersionReader(configService)",
	} {
		if !strings.Contains(deps, required) {
			t.Errorf("composition root missing explicit feature-flag/config wiring %q", required)
		}
	}
	for _, window := range []struct {
		name     string
		contains string
	}{
		{"platformconfigHTTP.NewPlatformConfigHandler(", "featureFlagService"},
		{"contractApp.NewDeliveryHandoffService(", "featureFlagService"},
		{"deliveryApp.NewDeliveryService(", "featureFlagService"},
		{"contractApp.NewPromotionContractService(", "featureFlagService"},
	} {
		start := strings.Index(deps, window.name)
		if start < 0 {
			t.Fatalf("composition root missing constructor %q", window.name)
		}
		end := strings.Index(deps[start:], "\n\t)")
		if end < 0 {
			end = strings.Index(deps[start:], "\n)")
		}
		region := deps[start:]
		if end > 0 {
			region = deps[start : start+end]
		}
		if !strings.Contains(region, window.contains) {
			t.Errorf("composition root %s call must receive %s explicitly", window.name, window.contains)
		}
	}
}
