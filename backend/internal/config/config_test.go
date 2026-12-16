// Tests for P5-03: environment fail-closed defaults.
//
// These pin down two invariants:
//  1. An unset/empty ENV must never behave as "development" — it must
//     default to a safe non-development value so dev-only routes
//     (gated by cfg.IsDevelopment() at the router layer) stay unmounted.
//  2. ValidateProductionSafety must reject any ENV value outside
//     {development, staging, production}, unconditionally — not just
//     when Env=="production".
package config

import (
	"os"
	"strings"
	"testing"
)

// withEnv sets key=value for the duration of the test and restores the
// prior value (or unsets it if it wasn't set) afterward.
func withEnv(t *testing.T, key, value string) {
	t.Helper()
	prev, existed := os.LookupEnv(key)
	if err := os.Setenv(key, value); err != nil {
		t.Fatalf("failed to set %s: %v", key, err)
	}
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(key, prev)
		} else {
			_ = os.Unsetenv(key)
		}
	})
}

// withUnsetEnv ensures key is unset for the duration of the test and
// restores the prior value afterward.
func withUnsetEnv(t *testing.T, key string) {
	t.Helper()
	prev, existed := os.LookupEnv(key)
	_ = os.Unsetenv(key)
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(key, prev)
		}
	})
}

// baseRequiredEnv sets the env vars Load() hard-requires (DB_NAME plus an
// explicit non-placeholder DB_PASSWORD) so these tests can isolate ENV
// behavior without a real database.
func baseRequiredEnv(t *testing.T) {
	t.Helper()
	withEnv(t, "DB_NAME", "hishumi_test_config")
	withEnv(t, "DB_PASSWORD", "hishumi_test_cfg_pw")
}

func TestLoad_UnsetEnv_DoesNotBehaveAsDevelopment(t *testing.T) {
	baseRequiredEnv(t)
	withUnsetEnv(t, "ENV")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}

	if cfg.IsDevelopment() {
		t.Fatal("unset ENV must not behave as development — dev-only routes would mount unintentionally")
	}
	if cfg.Server.Env != "production" {
		t.Fatalf("expected unset ENV to fail-closed default to 'production', got %q", cfg.Server.Env)
	}
}

func TestLoad_EmptyEnv_DoesNotBehaveAsDevelopment(t *testing.T) {
	baseRequiredEnv(t)
	withEnv(t, "ENV", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}

	if cfg.IsDevelopment() {
		t.Fatal("empty ENV must not behave as development")
	}
}

func TestLoad_ExplicitDevelopment_MountsDevRoutes(t *testing.T) {
	baseRequiredEnv(t)
	withEnv(t, "ENV", "development")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}

	if !cfg.IsDevelopment() {
		t.Fatal("explicit ENV=development must mount dev-only routes (IsDevelopment() must be true)")
	}
}

func TestLoad_ExplicitProduction_DoesNotMountDevRoutes(t *testing.T) {
	baseRequiredEnv(t)
	withEnv(t, "ENV", "production")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}

	if cfg.IsDevelopment() {
		t.Fatal("explicit ENV=production must not mount dev-only routes")
	}
	if !cfg.IsProduction() {
		t.Fatal("explicit ENV=production must report IsProduction()=true")
	}
}

func TestValidateProductionSafety_InvalidEnv_Panics(t *testing.T) {
	cfg := &Config{Server: ServerConfig{Env: "protuction"}} // typo, not a valid value

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected ValidateProductionSafety to panic on an invalid ENV value")
		}
	}()
	cfg.ValidateProductionSafety()
}

func TestValidateProductionSafety_EmptyEnv_Panics(t *testing.T) {
	cfg := &Config{Server: ServerConfig{Env: ""}}

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected ValidateProductionSafety to panic on an empty ENV value")
		}
	}()
	cfg.ValidateProductionSafety()
}

func TestValidateProductionSafety_Development_DoesNotPanicOnEnvCheck(t *testing.T) {
	// Development is a valid ENV value; ValidateProductionSafety must pass
	// the ENV-validity switch and then no-op (production-only checks below
	// it must not run for a development environment).
	cfg := &Config{Server: ServerConfig{Env: "development"}}
	cfg.ValidateProductionSafety() // must not panic
}

func TestValidateProductionSafety_Staging_DoesNotPanicOnEnvCheck(t *testing.T) {
	cfg := &Config{Server: ServerConfig{Env: "staging"}}
	cfg.ValidateProductionSafety() // must not panic
}

// PASS_SECURITY: Dev flags must never be active in production.

func TestValidateProductionSafety_MockFirebaseAuth_PanicsInProduction(t *testing.T) {
	cfg := &Config{
		Server:   ServerConfig{Env: "production", GinMode: "release"},
		Database: DatabaseConfig{SSLMode: "require"},
		Dev:      DevConfig{MockFirebaseAuth: true},
	}
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic when DEV_MOCK_FIREBASE_AUTH=true in production")
		}
	}()
	cfg.ValidateProductionSafety()
}

func TestValidateProductionSafety_SkipPaymentGateway_PanicsInProduction(t *testing.T) {
	cfg := &Config{
		Server:   ServerConfig{Env: "production", GinMode: "release"},
		Database: DatabaseConfig{SSLMode: "require"},
		Dev:      DevConfig{SkipPaymentGateway: true},
	}
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic when DEV_SKIP_PAYMENT_GATEWAY=true in production")
		}
	}()
	cfg.ValidateProductionSafety()
}

func TestValidateProductionSafety_DevFlagsFalse_DoesNotPanic(t *testing.T) {
	// Dev flags false (default) should not trigger production guard
	cfg := &Config{
		Server:   ServerConfig{Env: "production", GinMode: "release"},
		Database: DatabaseConfig{SSLMode: "require"},
		Dev:      DevConfig{MockFirebaseAuth: false, SkipPaymentGateway: false},
		JWT:      JWTConfig{Secret: "aJ9xQ2mR5tV8wY1zB4cD7eF0gH3jK6lN9pS2uV5xA8bC"},
		CORS:     CORSConfig{AllowedOrigins: []string{"https://hishumi.com"}},
	}
	// This may still panic on other production checks (payout),
	// but should NOT panic on Dev flag or JWT checks
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Dev flags false should not cause panic, got: %v", r)
		}
	}()
	cfg.ValidateProductionSafety()
}

// H.4.4-B: DB_PASSWORD is required and fail-closed. There is no silent weak
// default: Load() must reject a missing password and well-known insecure
// placeholders instead of booting with a guessable credential.

func TestLoad_MissingDBPassword_FailsClosed(t *testing.T) {
	withEnv(t, "DB_NAME", "hishumi_test_config")
	withUnsetEnv(t, "DB_PASSWORD")

	if _, err := Load(); err == nil {
		t.Fatal("Load() must fail when DB_PASSWORD is not set")
	}
}

func TestLoad_PlaceholderDBPassword_FailsClosed(t *testing.T) {
	withEnv(t, "DB_NAME", "hishumi_test_config")

	for _, placeholder := range []string{"changeme", "change_me", "CHANGE_ME_THIS_IS_NOT_SECURE", "password", "postgres"} {
		withEnv(t, "DB_PASSWORD", placeholder)
		if _, err := Load(); err == nil {
			t.Fatalf("Load() must fail when DB_PASSWORD is the insecure placeholder %q", placeholder)
		}
	}
}

func TestLoad_ExplicitDBPassword_Passes(t *testing.T) {
	withEnv(t, "DB_NAME", "hishumi_test_config")
	withEnv(t, "DB_PASSWORD", "hishumi_test_cfg_pw")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed with explicit DB_PASSWORD: %v", err)
	}
	if cfg.Database.Password == "" {
		t.Fatal("explicit DB_PASSWORD must be retained in config")
	}
}

// JWT_SECRET must not be a placeholder or trivially weak value outside
// development. Development never calls validateJWTSecret (neither
// ValidateProductionSafety's production path nor ValidateStagingActivation
// runs in development), so the Load() default keeps `make run` frictionless;
// staging and production guards reject it.

func TestValidateJWTSecret_Placeholder_Rejected(t *testing.T) {
	// validateJWTSecret is a pure validator: it rejects placeholders in every
	// environment. Development tolerance comes from the call sites (production
	// and staging guards only), not from a development bypass inside the
	// validator itself.
	for _, placeholder := range []string{
		"change-me-in-production",
		"hishumi-secret-key-change-in-production",
		"CHANGE_ME_GENERATE_WITH_OPENSSL",
		"changeme",
		"short",
		"",
	} {
		if err := validateJWTSecret(placeholder); err == nil {
			t.Fatalf("validateJWTSecret(%q) = nil, want error", placeholder)
		}
	}
}

func TestValidateJWTSecret_StrongSecret_Accepted(t *testing.T) {
	strong := "aJ9xQ2mR5tV8wY1zB4cD7eF0gH3jK6lN9pS2uV5xA8bC"
	if err := validateJWTSecret(strong); err != nil {
		t.Fatalf("validateJWTSecret(strong) = %v, want nil", err)
	}
}

func TestValidateProductionSafety_PlaceholderJWTSecret_Panics(t *testing.T) {
	cfg := &Config{
		Server:   ServerConfig{Env: "production", GinMode: "release"},
		Database: DatabaseConfig{SSLMode: "require"},
		JWT:      JWTConfig{Secret: "change-me-in-production"},
	}
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected ValidateProductionSafety to panic on placeholder JWT_SECRET in production")
		}
	}()
	cfg.ValidateProductionSafety()
}

func TestValidateProductionSafety_EmbeddedPlaceholderJWTSecret_Panics(t *testing.T) {
	// The historical local .env value embeds "change-in-production" and must
	// be rejected even though it is not an exact map hit.
	cfg := &Config{
		Server:   ServerConfig{Env: "production", GinMode: "release"},
		Database: DatabaseConfig{SSLMode: "require"},
		JWT:      JWTConfig{Secret: "hishumi-secret-key-change-in-production"},
	}
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected ValidateProductionSafety to panic on embedded-placeholder JWT_SECRET in production")
		}
	}()
	cfg.ValidateProductionSafety()
}

func TestValidateProductionSafety_ShortJWTSecret_Panics(t *testing.T) {
	cfg := &Config{
		Server:   ServerConfig{Env: "production", GinMode: "release"},
		Database: DatabaseConfig{SSLMode: "require"},
		JWT:      JWTConfig{Secret: "short-secret"},
	}
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected ValidateProductionSafety to panic on short JWT_SECRET in production")
		}
	}()
	cfg.ValidateProductionSafety()
}

func TestValidateProductionSafety_StrongJWTSecret_Passes(t *testing.T) {
	strong := "aJ9xQ2mR5tV8wY1zB4cD7eF0gH3jK6lN9pS2uV5xA8bC"
	cfg := &Config{
		Server:   ServerConfig{Env: "production", GinMode: "release"},
		Database: DatabaseConfig{SSLMode: "require"},
		JWT:      JWTConfig{Secret: strong},
	}
	// May still panic on CORS wildcard / payout checks — but NOT on JWT.
	cfg.CORS.AllowedOrigins = []string{"https://hishumi.com"}
	cfg.ValidateProductionSafety() // must not panic on JWT
}

func TestValidateProductionSafety_CORSWildcard_PanicsInProduction(t *testing.T) {
	cfg := &Config{
		Server:   ServerConfig{Env: "production", GinMode: "release"},
		Database: DatabaseConfig{SSLMode: "require"},
		JWT:      JWTConfig{Secret: "aJ9xQ2mR5tV8wY1zB4cD7eF0gH3jK6lN9pS2uV5xA8bC"},
		CORS:     CORSConfig{AllowedOrigins: []string{"*"}},
	}
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected ValidateProductionSafety to panic on CORS wildcard (*) in production")
		}
	}()
	cfg.ValidateProductionSafety()
}

func TestValidateStagingActivation_PlaceholderJWTSecret_Blocked(t *testing.T) {
	cfg := &Config{
		Server:       ServerConfig{Env: "staging"},
		FeatureFlags: FeatureFlagsConfig{UseUnifiedWithdrawal: true},
		JWT:          JWTConfig{Secret: "hishumi-secret-key-change-in-production"},
	}
	err := cfg.ValidateStagingActivation()
	if err == nil {
		t.Fatal("expected ValidateStagingActivation to reject placeholder JWT_SECRET")
	}
	if !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Errorf("error should name JWT_SECRET, got %v", err)
	}
}

func TestValidateStagingActivation_StrongJWTSecret_Passes(t *testing.T) {
	cfg := &Config{
		Server:       ServerConfig{Env: "staging"},
		FeatureFlags: FeatureFlagsConfig{UseUnifiedWithdrawal: true},
		JWT:          JWTConfig{Secret: "aJ9xQ2mR5tV8wY1zB4cD7eF0gH3jK6lN9pS2uV5xA8bC"},
	}
	if err := cfg.ValidateStagingActivation(); err != nil {
		t.Fatalf("strong JWT_SECRET must pass staging activation, got %v", err)
	}
}

// DATABASE_URL and REDIS_URL: when set they are the connection authority
// (Railway / managed-service convention). When unset, discrete DB_* /
// REDIS_* fields remain the sole authority (local docker-compose).

func TestLoad_DatabaseURL_OverridesDiscreteFields(t *testing.T) {
	baseRequiredEnv(t)
	withEnv(t, "DATABASE_URL", "postgres://railuser:railpw@db.internal.railway:5432/hishumi_staging?sslmode=require")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed with DATABASE_URL: %v", err)
	}
	if cfg.Database.Host != "db.internal.railway" {
		t.Errorf("Host = %q, want db.internal.railway", cfg.Database.Host)
	}
	if cfg.Database.Port != "5432" {
		t.Errorf("Port = %q, want 5432", cfg.Database.Port)
	}
	if cfg.Database.User != "railuser" {
		t.Errorf("User = %q, want railuser", cfg.Database.User)
	}
	if cfg.Database.Password != "railpw" {
		t.Errorf("Password was not parsed from DATABASE_URL")
	}
	if cfg.Database.Name != "hishumi_staging" {
		t.Errorf("Name = %q, want hishumi_staging", cfg.Database.Name)
	}
	if cfg.Database.SSLMode != "require" {
		t.Errorf("SSLMode = %q, want require (from URL query)", cfg.Database.SSLMode)
	}
}

func TestLoad_DatabaseURL_InvalidScheme_FailsClosed(t *testing.T) {
	baseRequiredEnv(t)
	withEnv(t, "DATABASE_URL", "mysql://user:pass@host:3306/db")
	if _, err := Load(); err == nil {
		t.Fatal("Load() must fail on non-postgres DATABASE_URL scheme")
	}
}

func TestLoad_DatabaseURL_PlaceholderPassword_FailsClosed(t *testing.T) {
	baseRequiredEnv(t)
	withEnv(t, "DATABASE_URL", "postgres://user:changeme@host:5432/db")
	if _, err := Load(); err == nil {
		t.Fatal("Load() must fail when DATABASE_URL carries a placeholder password")
	}
}

func TestLoad_RedisURL_OverridesDiscreteFields(t *testing.T) {
	baseRequiredEnv(t)
	withEnv(t, "REDIS_URL", "rediss://:redispw@redis.internal.railway:6380/2")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed with REDIS_URL: %v", err)
	}
	if cfg.Redis.Host != "redis.internal.railway" {
		t.Errorf("Host = %q, want redis.internal.railway", cfg.Redis.Host)
	}
	if cfg.Redis.Port != "6380" {
		t.Errorf("Port = %q, want 6380", cfg.Redis.Port)
	}
	if cfg.Redis.Password != "redispw" {
		t.Errorf("Password was not parsed from REDIS_URL")
	}
	if cfg.Redis.DB != 2 {
		t.Errorf("DB = %d, want 2 (from URL path)", cfg.Redis.DB)
	}
	if !cfg.Redis.TLS {
		t.Error("rediss:// scheme must enable TLS")
	}
}

func TestLoad_RedisURL_PlainScheme_LeavesTLSDisabled(t *testing.T) {
	baseRequiredEnv(t)
	withEnv(t, "REDIS_URL", "redis://localhost:6379/0")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed with REDIS_URL: %v", err)
	}
	if cfg.Redis.TLS {
		t.Error("redis:// scheme must not enable TLS")
	}
}
