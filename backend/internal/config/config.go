package config

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds all configuration for the application
type Config struct {
	Server    ServerConfig
	Database  DatabaseConfig
	Redis     RedisConfig
	Firebase  FirebaseConfig
	JWT       JWTConfig
	AWS       AWSConfig
	KYC       KYCConfig
	Logging   LoggingConfig
	CORS      CORSConfig
	RateLimit RateLimitConfig
	App       AppConfig
	Midtrans  MidtransConfig
	Dev       DevConfig
	Pricing   PricingConfig // P8: Price Authority configuration
	Outbox    OutboxConfig  // Outbox archival configuration
	// CommissionPercent removed - now managed by PlatformConfigService (see platformconfig domain)
	Payout        PayoutConfig        // Payout gateway configuration for sandbox integration
	FeatureFlags  FeatureFlagsConfig  // Feature flags for controlled rollout/disable
	Elasticsearch ElasticsearchConfig // Search text-matching engine
}

// ElasticsearchConfig configures the single Elasticsearch integration
// behind Search. URL points at the cluster HTTP endpoint; the
// development stack runs a single-node instance from docker-compose
// with security disabled (no credentials in the repository).
// Username and Password enable HTTP Basic Authentication for clusters
// with security enabled (managed/staging). Both empty means no auth.
type ElasticsearchConfig struct {
	URL      string
	Username string
	Password string
}

type ServerConfig struct {
	Port         string
	GinMode      string
	Env          string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

type DatabaseConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string

	// MaxConnections is the pgxpool ceiling (MaxConns) for any process using
	// this config. It MUST stay well below the PostgreSQL server's
	// max_connections so that CLI tools, migrations, and admin clients keep
	// connection headroom.
	MaxConnections int

	// MinConnections is the pgxpool floor (MinConns) the pool maintains even
	// while idle. It is NOT a cap on idle connections — the previous name
	// (MaxIdle) implied the opposite of what it did. Keep it small.
	MinConnections int

	ConnMaxLifetime time.Duration
	// Test database configuration (used when TEST_MODE=true)
	TestName     string
	TestHost     string
	TestPort     string
	TestUser     string
	TestPassword string
	TestSSLMode  string
}

type RedisConfig struct {
	Host       string
	Port       string
	Password   string
	DB         int
	MaxRetries int
	PoolSize   int
	// TLS enables TLS for the Redis connection. Required by managed Redis
	// services that terminate TLS (e.g. Railway Redis with rediss://).
	TLS bool
}

type FirebaseConfig struct {
	ProjectID             string
	ServiceAccountKeyPath string
}

type JWTConfig struct {
	Secret     string
	Expiration time.Duration
}

type AWSConfig struct {
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	// S3BucketName is the private media bucket (canonical: hishumi-uploads).
	// Fronted by CloudFront via OAC; Block Public Access stays enabled.
	S3BucketName string
	// S3BucketRegion is the media/KYC bucket region (canonical: ap-southeast-1).
	S3BucketRegion string
	// S3KYCBucketName is the private KYC document bucket (canonical: hishumi-kyc).
	// NEVER an origin of the media CloudFront distribution: KYC reads are
	// admin-only presigned GET URLs minted from storage keys. When empty,
	// KYC presign routes return 503 (no fallback to the media bucket).
	S3KYCBucketName string
	// CDNBaseURL is the CloudFront prefix for public media read URLs.
	// Single authority: storage keys resolve to <CDNBaseURL>/<key>; when
	// empty, mediaresolve falls back to short-lived presigned GET URLs.
	// Set per environment once the Hishumi distribution exists — no
	// hardcoded distribution domain in source.
	CDNBaseURL string
}

// KYCConfig holds the two independent keys used for global KYC NIK
// protection. Both values are base64-encoded 32-byte keys.
//
// This is deliberately separate from JWT/media secrets: rotating a KYC key
// must never silently change authentication or storage credentials.
type KYCConfig struct {
	// NIKEncryptionKey is used for AES-256-GCM encryption at rest.
	NIKEncryptionKey string
	// NIKFingerprintKey is used for deterministic HMAC-SHA256 duplicate
	// detection. It MUST differ from NIKEncryptionKey.
	NIKFingerprintKey string
}

// Validate fails closed when either KYC key is missing, malformed, not 32
// bytes, or identical to the other key. It never prints key material.
func (c KYCConfig) Validate() error {
	enc, err := decodeKYCKey(c.NIKEncryptionKey, "KYC_NIK_ENCRYPTION_KEY")
	if err != nil {
		return err
	}
	fp, err := decodeKYCKey(c.NIKFingerprintKey, "KYC_NIK_FINGERPRINT_KEY")
	if err != nil {
		return err
	}
	if bytes.Equal(enc, fp) {
		return fmt.Errorf("KYC_NIK_ENCRYPTION_KEY and KYC_NIK_FINGERPRINT_KEY must differ")
	}
	return nil
}

func decodeKYCKey(raw, name string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("%s is required", name)
	}
	key, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%s must be base64-encoded (generate with: openssl rand -base64 32)", name)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("%s must decode to exactly 32 bytes", name)
	}
	allSame := len(key) > 0
	for i := 1; i < len(key); i++ {
		if key[i] != key[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return nil, fmt.Errorf("%s must be a high-entropy key, not a repeated byte", name)
	}
	return key, nil
}

type LoggingConfig struct {
	Level  string
	Format string
	Output string
}

type CORSConfig struct {
	AllowedOrigins []string
	AllowedMethods []string
	AllowedHeaders []string
	MaxAge         int
}

type AppConfig struct {
	Name        string
	Version     string
	FrontendURL string
}

// DevConfig holds development-mode settings for testing
type DevConfig struct {
	SkipPaymentGateway bool // Skip actual payment gateway calls in dev mode
	MockFirebaseAuth   bool // Use mock Firebase auth for testing
}

type RateLimitConfig struct {
	Enabled           bool
	RequestsPerSecond float64
	Burst             int
}

type MidtransConfig struct {
	ServerKey       string
	ClientKey       string
	Environment     string // "sandbox" or "production"
	NotificationURL string
}

// PricingConfig holds P8 Price Authority settings
// P8 Phase 3: Legacy mode flags removed - strict mode is always ON
type PricingConfig struct {
	// P8 Phase 3: Strict price authority is always enabled
	// - All payments MUST have price_snapshot_id
	// - Client-provided amounts are rejected with 400
	// - No legacy mode support
}

// OutboxConfig holds outbox archival configuration
type OutboxConfig struct {
	// RetentionDays is how many days to keep succeeded events before archiving
	RetentionDays int
	// ArchiveBatchSize is the max number of events to archive per batch
	ArchiveBatchSize int
}

// PayoutConfig holds payout gateway configuration.
//
// PAYMENT PROVIDER ARCHITECTURE:
// ┌─────────────────────────────────────────────────────────────────────────────┐
// │ INCOMING PAYMENTS (buyer → platform): Midtrans Core/Snap                    │
// │ PAYOUTS (platform → seller): Midtrans Iris (separate product + credentials) │
// └─────────────────────────────────────────────────────────────────────────────┘
//
// Midtrans Iris credentials are SEPARATE from Core API / Snap keys.
// Mid-server-* keys are rejected by Iris with HTTP 401 (proven TASK 58).
// Iris keys are obtained from the Iris dashboard independently.
//
// Production payout is DISABLED by default. Requires PAYOUT_ENABLE_PRODUCTION=true.
type PayoutConfig struct {
	// Environment is "sandbox" or "production"
	Environment string

	// EnableProduction enables real production payouts. Default: FALSE.
	EnableProduction bool

	// GatewayProvider selects the payout backend.
	// VALID VALUES: "sandbox" (internal mock), "midtrans_payout" (Midtrans Iris)
	GatewayProvider string

	// SecretKey is the INTERNAL/sandbox HMAC secret for X-Webhook-Signature.
	// It is NOT the Midtrans Iris Merchant Key.
	SecretKey string

	// IrisOperatorKey is the Midtrans Iris Creator API key for creating payouts.
	// Obtained from the Iris dashboard. NOT the same as MIDTRANS_SERVER_KEY.
	// Required when GatewayProvider=midtrans_payout.
	IrisOperatorKey string

	// IrisApproverKey is the Midtrans Iris Approver API key. It is only used by
	// the explicit provider-approval endpoint; dashboard approval does not use it.
	IrisApproverKey string

	// IrisMerchantKey is the Iris Merchant Key used to verify the
	// Iris-Signature header on payout notifications. Separate from SecretKey.
	IrisMerchantKey string

	// IrisAccountScheme is "aggregator" or "facilitator". It is validated for
	// configuration clarity; it does NOT change the payout request. Midtrans
	// Iris Sandbox currently supports the aggregator scheme only, yet
	// POST /payouts still requires bank_account_id for both schemes.
	IrisAccountScheme string

	// IrisBankAccountID is the ID of the platform's bank account registered in
	// Iris (the bank_account_id returned when the account is registered, and
	// readable via GET /bank_accounts). It is the disbursement SOURCE account
	// sent as the payout item's bank_account_id — NOT the seller's bank account
	// number and NOT the seller ID. Never synthesize it.
	//
	// It is required for every actual midtrans_payout submission but is NOT a
	// startup-fatal requirement: the platform account may still be under
	// Midtrans verification while staging must remain bootable. When unset,
	// startup only logs a warning (see IrisPayoutConfigWarning) and the gateway
	// refuses to send any HTTP request (fail-closed).
	IrisBankAccountID string

	// IrisNotificationURL is the public HTTPS URL registered manually in the
	// Iris portal for payout notifications. It is NOT the sandbox gateway URL.
	IrisNotificationURL string

	// WebhookURL is retained for the internal sandbox gateway only. It is NOT
	// the Midtrans Iris callback URL.
	WebhookURL string

	// StuckThresholdMinutes is how long a payout can be in SUBMITTED/SETTLING before flagged as stuck
	StuckThresholdMinutes int

	// ReconciliationIntervalMinutes is how often to run reconciliation checks
	ReconciliationIntervalMinutes int

	// EnableWorker controls whether the payout worker goroutine is started. Default FALSE.
	EnableWorker bool

	// EnableReconciliation controls whether the read-only reconciliation worker starts.
	EnableReconciliation bool

	// EnablePilotMode: when true, only whitelisted sellers can process payouts
	EnablePilotMode bool

	// PilotWhitelist is a comma-separated list of seller IDs allowed in pilot mode
	PilotWhitelist string
}

// FeatureFlagsConfig holds feature flags for controlled rollout/disable
type FeatureFlagsConfig struct {
	// UseUnifiedWithdrawal asserts that the canonical unified withdrawal path is active.
	// Default TRUE. Setting to false is forbidden in staging/production — startup guard enforces this.
	// The route already unconditionally calls WithdrawService.RequestWithdrawal; this flag provides an
	// explicit config-level signal and a staging fail-fast if someone tries to disable it.
	UseUnifiedWithdrawal bool
}

// Load reads configuration from environment variables
func Load() (*Config, error) {
	// Load .env file if exists (ignore error in production)
	_ = godotenv.Load()

	config := &Config{
		Server: ServerConfig{
			Port:    getEnv("PORT", "8080"),
			GinMode: getEnv("GIN_MODE", "debug"),
			// FAIL-CLOSED: unset ENV must never silently behave as
			// development (which mounts dev-only admin/debug routes).
			// ENV must be explicit; an unset environment defaults to
			// "production" so it is caught by ValidateProductionSafety
			// instead of quietly running with development conveniences.
			Env:          getEnv("ENV", "production"),
			ReadTimeout:  getDurationEnv("SERVER_READ_TIMEOUT", 30) * time.Second,
			WriteTimeout: getDurationEnv("SERVER_WRITE_TIMEOUT", 30) * time.Second,
		},
		Database: DatabaseConfig{
			Host: getEnv("DB_HOST", "localhost"),
			Port: getEnv("DB_PORT", "5432"),
			User: getEnv("DB_USER", "hishumi"),
			// No silent weak default: DB_PASSWORD must be set explicitly per
			// environment (H.4.4-B). Load() fails closed when it is missing or
			// still a well-known insecure placeholder.
			Password: getEnv("DB_PASSWORD", ""),
			Name:     getEnv("DB_NAME", ""), // No default - MUST be set
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
			// Pool sizing. Defaults leave headroom below a typical local
			// PostgreSQL max_connections (50): the pool may grow to 10 while
			// holding a 2-connection floor, so a second legitimate client
			// (bootstrap-admin, migrate, DBeaver, psql) can always connect.
			MaxConnections:  getIntEnv("DB_MAX_CONNECTIONS", 10),
			MinConnections:  getIntEnv("DB_MIN_CONNECTIONS", 2),
			ConnMaxLifetime: getDurationEnv("DB_CONN_MAX_LIFETIME", 1800) * time.Second,
			// Test database defaults to same host with different database name
			TestName:     getEnv("DB_TEST_NAME", "hishumi_test"),
			TestHost:     getEnv("DB_TEST_HOST", ""),
			TestPort:     getEnv("DB_TEST_PORT", ""),
			TestUser:     getEnv("DB_TEST_USER", ""),
			TestPassword: getEnv("DB_TEST_PASSWORD", ""),
			TestSSLMode:  getEnv("DB_TEST_SSLMODE", ""),
		},
		Redis: RedisConfig{
			Host:       getEnv("REDIS_HOST", "localhost"),
			Port:       getEnv("REDIS_PORT", "6379"),
			Password:   getEnv("REDIS_PASSWORD", ""),
			DB:         getIntEnv("REDIS_DB", 0),
			MaxRetries: getIntEnv("REDIS_MAX_RETRIES", 3),
			PoolSize:   getIntEnv("REDIS_POOL_SIZE", 10),
			TLS:        getBoolEnv("REDIS_TLS", false),
		},
		Firebase: FirebaseConfig{
			ProjectID:             getEnv("FIREBASE_PROJECT_ID", ""),
			ServiceAccountKeyPath: getEnv("FIREBASE_SERVICE_ACCOUNT_KEY_PATH", "./configs/firebase-service-account.json"),
		},
		JWT: JWTConfig{
			Secret:     getEnv("JWT_SECRET", "change-me-in-production"),
			Expiration: getDurationEnv("JWT_EXPIRATION", 86400) * time.Second,
		},
		AWS: AWSConfig{
			Region:          getEnv("AWS_REGION", "ap-southeast-1"),
			AccessKeyID:     getEnv("AWS_ACCESS_KEY_ID", ""),
			SecretAccessKey: getEnv("AWS_SECRET_ACCESS_KEY", ""),
			S3BucketName:    getEnv("S3_BUCKET_NAME", ""),
			S3BucketRegion:  getEnv("S3_BUCKET_REGION", "ap-southeast-1"),
			S3KYCBucketName: getEnv("S3_KYC_BUCKET_NAME", ""),
			CDNBaseURL:      getEnv("CDN_BASE_URL", ""),
		},
		KYC: KYCConfig{
			NIKEncryptionKey:  getEnv("KYC_NIK_ENCRYPTION_KEY", ""),
			NIKFingerprintKey: getEnv("KYC_NIK_FINGERPRINT_KEY", ""),
		},
		Logging: LoggingConfig{
			Level:  getEnv("LOG_LEVEL", "debug"),
			Format: getEnv("LOG_FORMAT", "json"),
			Output: getEnv("LOG_OUTPUT", "stdout"),
		},
		CORS: CORSConfig{
			AllowedOrigins: getSliceEnv("CORS_ALLOWED_ORIGINS", []string{"*"}),
			AllowedMethods: getSliceEnv("CORS_ALLOWED_METHODS", []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}),
			AllowedHeaders: getSliceEnv("CORS_ALLOWED_HEADERS", []string{"Origin", "Content-Type", "Accept", "Authorization"}),
			MaxAge:         getIntEnv("CORS_MAX_AGE", 86400),
		},
		RateLimit: RateLimitConfig{
			Enabled:           getBoolEnv("RATE_LIMIT_ENABLED", true),
			RequestsPerSecond: getFloatEnv("RATE_LIMIT_REQUESTS_PER_SECOND", 100),
			Burst:             getIntEnv("RATE_LIMIT_BURST", 200),
		},
		App: AppConfig{
			Name:        getEnv("APP_NAME", "HiShumi Backend"),
			Version:     getEnv("APP_VERSION", "0.1.0"),
			FrontendURL: getEnv("FRONTEND_URL", "http://localhost:3000"),
		},
		Midtrans: MidtransConfig{
			ServerKey:       getEnv("MIDTRANS_SERVER_KEY", ""),
			ClientKey:       getEnv("MIDTRANS_CLIENT_KEY", ""),
			Environment:     getEnv("MIDTRANS_ENVIRONMENT", "sandbox"),
			NotificationURL: getEnv("MIDTRANS_NOTIFICATION_URL", ""),
		},
		Dev: DevConfig{
			SkipPaymentGateway: getBoolEnv("DEV_SKIP_PAYMENT_GATEWAY", false),
			MockFirebaseAuth:   getBoolEnv("DEV_MOCK_FIREBASE_AUTH", false),
		},
		Pricing: PricingConfig{
			// P8 Phase 3: Strict price authority is always enabled
			// Environment variables PRICING_STRICT_MODE and PRICING_LEGACY_MODE_ALLOWED are ignored
		},
		Outbox: OutboxConfig{
			RetentionDays:    getIntEnv("OUTBOX_RETENTION_DAYS", 30),      // Archive events older than 30 days
			ArchiveBatchSize: getIntEnv("OUTBOX_ARCHIVE_BATCH_SIZE", 500), // Max 500 events per batch
		},
		// CommissionPercent removed - now managed by PlatformConfigService (see platformconfig domain)
		Payout: PayoutConfig{
			Environment:      getEnv("PAYOUT_ENVIRONMENT", "sandbox"),
			EnableProduction: getBoolEnv("PAYOUT_ENABLE_PRODUCTION", false),
			GatewayProvider:  getEnv("PAYOUT_GATEWAY_PROVIDER", "sandbox"),
			SecretKey:        getEnv("PAYOUT_SECRET_KEY", ""),
			// Midtrans Iris credentials — separate from Core API / Snap keys (TASK 59)
			IrisOperatorKey:               getEnv("MIDTRANS_IRIS_OPERATOR_KEY", ""),
			IrisApproverKey:               getEnv("MIDTRANS_IRIS_APPROVER_KEY", ""),
			IrisMerchantKey:               getEnv("MIDTRANS_IRIS_MERCHANT_KEY", ""),
			IrisAccountScheme:             getEnv("MIDTRANS_IRIS_ACCOUNT_SCHEME", ""),
			IrisBankAccountID:             getEnv("MIDTRANS_IRIS_BANK_ACCOUNT_ID", ""),
			IrisNotificationURL:           getEnv("MIDTRANS_IRIS_NOTIFICATION_URL", ""),
			WebhookURL:                    getEnv("PAYOUT_WEBHOOK_URL", ""),
			StuckThresholdMinutes:         getIntEnv("PAYOUT_STUCK_THRESHOLD_MINUTES", 30),
			ReconciliationIntervalMinutes: getIntEnv("PAYOUT_RECONCILIATION_INTERVAL_MINUTES", 10),
			EnableWorker:                  getBoolEnv("PAYOUT_ENABLE_WORKER", false),
			EnableReconciliation:          getBoolEnv("PAYOUT_ENABLE_RECONCILIATION", false),
			EnablePilotMode:               getBoolEnv("PAYOUT_ENABLE_PILOT_MODE", true),
			PilotWhitelist:                getEnv("PAYOUT_PILOT_WHITELIST", ""),
		},
		FeatureFlags: FeatureFlagsConfig{
			// Canonical unified withdrawal path assertion. Default TRUE.
			// Must remain true in staging/production — enforced by ValidateStagingActivation.
			UseUnifiedWithdrawal: getBoolEnv("USE_UNIFIED_WITHDRAWAL", true),
		},
		Elasticsearch: ElasticsearchConfig{
			URL:      getEnv("ELASTICSEARCH_URL", "http://localhost:9200"),
			Username: getEnv("ELASTICSEARCH_USERNAME", ""),
			Password: getEnv("ELASTICSEARCH_PASSWORD", ""),
		},
	}

	// FAIL-FAST VALIDATION: Database name is required
	if config.Database.Name == "" {
		return nil, fmt.Errorf("DB_NAME is required but not set. Please set DB_NAME environment variable")
	}

	// FAIL-CLOSED VALIDATION (H.4.4-B): database password must be explicit.
	// There is no silent weak default: a missing password or a well-known
	// insecure placeholder refuses to boot instead of connecting with a
	// guessable credential.
	if err := validateDatabasePassword(config.Database.Password); err != nil {
		return nil, err
	}

	// DATABASE_URL (Railway / managed Postgres convention): when set, it is
	// the connection authority and overrides the discrete DB_* fields. When
	// unset, the discrete DB_* fields remain the sole authority (local dev).
	if dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL")); dbURL != "" {
		if err := applyDatabaseURL(&config.Database, dbURL); err != nil {
			return nil, fmt.Errorf("DATABASE_URL is set but invalid: %w", err)
		}
		// Re-validate password after URL override (URL may carry a placeholder).
		if err := validateDatabasePassword(config.Database.Password); err != nil {
			return nil, err
		}
	}

	// REDIS_URL (Railway / managed Redis convention): when set, overrides the
	// discrete REDIS_* fields. A rediss:// scheme enables TLS automatically.
	if redisURL := strings.TrimSpace(os.Getenv("REDIS_URL")); redisURL != "" {
		if err := applyRedisURL(&config.Redis, redisURL); err != nil {
			return nil, fmt.Errorf("REDIS_URL is set but invalid: %w", err)
		}
	}

	return config, nil
}

// applyDatabaseURL parses a postgres:// URL into the discrete DatabaseConfig
// fields. Query parameters are honoured for sslmode; other query keys are
// ignored. The password component is URL-unescaped.
func applyDatabaseURL(db *DatabaseConfig, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return fmt.Errorf("unsupported scheme %q (want postgres:// or postgresql://)", u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("missing host")
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("missing host")
	}
	port := u.Port()
	if port == "" {
		port = "5432"
	}
	user := ""
	if u.User != nil {
		user = u.User.Username()
	}
	password := ""
	if u.User != nil {
		password, _ = u.User.Password()
	}
	name := strings.TrimPrefix(u.Path, "/")
	if name == "" {
		return fmt.Errorf("missing database name in path")
	}
	sslmode := db.SSLMode
	if q := u.Query().Get("sslmode"); q != "" {
		sslmode = q
	}
	db.Host = host
	db.Port = port
	db.User = user
	db.Password = password
	db.Name = name
	db.SSLMode = sslmode
	return nil
}

// applyRedisURL parses a redis:// or rediss:// URL into RedisConfig.
// rediss:// sets TLS=true. A path component of /N selects the logical DB.
func applyRedisURL(r *RedisConfig, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	switch u.Scheme {
	case "redis":
		// plain
	case "rediss":
		r.TLS = true
	default:
		return fmt.Errorf("unsupported scheme %q (want redis:// or rediss://)", u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("missing host")
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("missing host")
	}
	port := u.Port()
	if port == "" {
		port = "6379"
	}
	r.Host = host
	r.Port = port
	if u.User != nil {
		if pw, ok := u.User.Password(); ok {
			r.Password = pw
		}
	}
	if p := strings.TrimPrefix(u.Path, "/"); p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			r.DB = n
		}
	}
	return nil
}

// insecureDatabasePasswordPlaceholders are well-known insecure values that
// must never be accepted as an explicit DB_PASSWORD (case-insensitive).
// Explicitly configured values (including credentials already deployed to an
// existing local database) keep working; rotation to a strong value happens
// when the operator recreates the development/test databases.
var insecureDatabasePasswordPlaceholders = map[string]struct{}{
	"changeme":                     {},
	"change_me":                    {},
	"change-me":                    {},
	"change me":                    {},
	"change_me_this_is_not_secure": {},
	"password":                     {},
	"postgres":                     {},
}

// validateDatabasePassword rejects a missing or placeholder database
// password. The offending value is never included in the error so secrets
// cannot leak through logs.
func validateDatabasePassword(password string) error {
	trimmed := strings.TrimSpace(password)
	if trimmed == "" {
		return fmt.Errorf("DB_PASSWORD is required but not set. Please set DB_PASSWORD environment variable explicitly per environment")
	}
	if _, blocked := insecureDatabasePasswordPlaceholders[strings.ToLower(trimmed)]; blocked {
		return fmt.Errorf("DB_PASSWORD uses a well-known insecure placeholder. Set an explicit per-environment DB_PASSWORD (see backend/.env.example)")
	}
	return nil
}

// IsDevelopment returns true if running in development environment
func (c *Config) IsDevelopment() bool {
	return c.Server.Env == "development"
}

// IsProduction returns true if running in production environment
func (c *Config) IsProduction() bool {
	return c.Server.Env == "production"
}

// IsStaging returns true if running in staging environment
func (c *Config) IsStaging() bool {
	return c.Server.Env == "staging"
}

// ValidateStagingActivation enforces staging-safe invariants.
// Must be called after Load() and ValidateProductionSafety().
// Only runs when ENV=staging; no-ops in development and production.
//
// Guards:
//   - Unified withdrawal must be enabled (USE_UNIFIED_WITHDRAWAL=true)
//   - Payout worker must NOT start with pilot mode on but an empty whitelist
//   - Payout worker must NOT start without pilot mode in staging
func (c *Config) ValidateStagingActivation() error {
	if !c.IsStaging() {
		return nil
	}

	// Guard 1: canonical withdrawal path must be active in staging
	if !c.FeatureFlags.UseUnifiedWithdrawal {
		return fmt.Errorf(
			"STAGING ACTIVATION BLOCKED: USE_UNIFIED_WITHDRAWAL=false. " +
				"The legacy withdrawal path is not permitted in staging. " +
				"Set USE_UNIFIED_WITHDRAWAL=true or leave unset (defaults to true)",
		)
	}

	// Guard 2: payout worker must have pilot mode enabled in staging
	if c.Payout.EnableWorker && !c.Payout.EnablePilotMode {
		return fmt.Errorf(
			"STAGING ACTIVATION BLOCKED: PAYOUT_ENABLE_WORKER=true but PAYOUT_ENABLE_PILOT_MODE=false. " +
				"Payout worker must run in pilot mode in staging to limit blast radius",
		)
	}

	// Guard 3: pilot mode must have a non-empty whitelist
	if c.Payout.EnableWorker && c.Payout.EnablePilotMode && strings.TrimSpace(c.Payout.PilotWhitelist) == "" {
		return fmt.Errorf(
			"STAGING ACTIVATION BLOCKED: PAYOUT_ENABLE_WORKER=true and PAYOUT_ENABLE_PILOT_MODE=true " +
				"but PAYOUT_PILOT_WHITELIST is empty. Populate PAYOUT_PILOT_WHITELIST with comma-separated seller UUIDs",
		)
	}

	// Guard 4: JWT secret must not be a placeholder or trivially weak value.
	// Staging is a production-like environment; a predictable signing key
	// lets anyone forge access/refresh tokens against staging users.
	if err := validateJWTSecret(c.JWT.Secret); err != nil {
		return fmt.Errorf("STAGING ACTIVATION BLOCKED: %w", err)
	}

	return nil
}

// GetDSN returns the PostgreSQL connection string (key=value format for GORM/sqlx)
func (c *DatabaseConfig) GetDSN() string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		c.Host, c.Port, c.User, c.Password, c.Name, c.SSLMode,
	)
}

// GetDatabaseURL returns the PostgreSQL connection URL (DSN URL form).
func (c *DatabaseConfig) GetDatabaseURL() string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=%s",
		c.User, c.Password, c.Host, c.Port, c.Name, c.SSLMode,
	)
}

// GetTestDSN returns the PostgreSQL connection string for TEST database
// Falls back to main DB config if test-specific values are not set
func (c *DatabaseConfig) GetTestDSN() string {
	host := c.TestHost
	if host == "" {
		host = c.Host
	}
	port := c.TestPort
	if port == "" {
		port = c.Port
	}
	user := c.TestUser
	if user == "" {
		user = c.User
	}
	password := c.TestPassword
	if password == "" {
		password = c.Password
	}
	sslmode := c.TestSSLMode
	if sslmode == "" {
		sslmode = c.SSLMode
	}
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		host, port, user, password, c.TestName, sslmode,
	)
}

// GetTestDatabaseURL returns the PostgreSQL connection URL for the TEST database (DSN URL form).
// Falls back to main DB config if test-specific values are not set
func (c *DatabaseConfig) GetTestDatabaseURL() string {
	host := c.TestHost
	if host == "" {
		host = c.Host
	}
	port := c.TestPort
	if port == "" {
		port = c.Port
	}
	user := c.TestUser
	if user == "" {
		user = c.User
	}
	password := c.TestPassword
	if password == "" {
		password = c.Password
	}
	sslmode := c.TestSSLMode
	if sslmode == "" {
		sslmode = c.SSLMode
	}
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=%s",
		user, password, host, port, c.TestName, sslmode,
	)
}

// GetRedisAddr returns the Redis address
func (c *RedisConfig) GetRedisAddr() string {
	return fmt.Sprintf("%s:%s", c.Host, c.Port)
}

// ValidateProductionSafety validates critical security settings for production.
// PANICS if unsafe configuration is detected in production mode.
// This must be called immediately after config.Load() in main().
//
// FAIL-CLOSED: this also validates ENV itself, unconditionally (not just
// when Env=="production"). An invalid or empty environment string is never
// safe to boot with — it must not silently fall back to development or
// production behavior. Load() defaults an unset ENV to "production", so
// this only fires for a genuinely garbled ENV value (e.g. a typo).
func (c *Config) ValidateProductionSafety() {
	switch c.Server.Env {
	case "development", "staging", "production":
		// valid — continue.
	default:
		panic("CONFIG ERROR: ENV must be 'development', 'staging', or 'production'. Got: '" + c.Server.Env + "'. Set ENV explicitly.")
	}

	if c.Server.Env != "production" {
		return
	}

	// STEP 1: Validate DB SSL Mode
	if c.Database.SSLMode != "require" && c.Database.SSLMode != "verify-full" && c.Database.SSLMode != "verify-ca" {
		panic("CONFIG ERROR: DB_SSLMODE must be 'require', 'verify-ca', or 'verify-full' in production. Current: " + c.Database.SSLMode)
	}

	// STEP 2: Validate Gin Mode (must be release, not debug or test)
	if c.Server.GinMode != "release" {
		panic("CONFIG ERROR: GIN_MODE must be 'release' in production. Current: " + c.Server.GinMode)
	}

	// STEP 3: Validate CORS - no wildcard allowed in production
	for _, origin := range c.CORS.AllowedOrigins {
		if origin == "*" {
			panic("CONFIG ERROR: CORS wildcard (*) not allowed in production. Set specific origins via CORS_ALLOWED_ORIGINS")
		}
	}

	// STEP 3.5: Validate Dev flags — must never be active in production
	if c.Dev.MockFirebaseAuth {
		panic("CONFIG ERROR: DEV_MOCK_FIREBASE_AUTH must not be enabled in production. This bypasses all Firebase authentication.")
	}
	if c.Dev.SkipPaymentGateway {
		panic("CONFIG ERROR: DEV_SKIP_PAYMENT_GATEWAY must not be enabled in production. This skips real payment processing.")
	}

	// STEP 4: Validate Payout Configuration
	// Production payouts require explicit enable flag AND webhook secret
	if c.Payout.Environment == "production" && !c.Payout.EnableProduction {
		panic("CONFIG ERROR: PAYOUT_ENVIRONMENT=production requires PAYOUT_ENABLE_PRODUCTION=true for safety. Production payouts are disabled by default.")
	}
	if c.Payout.Environment == "production" {
		provider := strings.ToLower(strings.TrimSpace(c.Payout.GatewayProvider))
		if provider == "midtrans_payout" {
			if strings.TrimSpace(c.Payout.IrisMerchantKey) == "" {
				panic("CONFIG ERROR: MIDTRANS_IRIS_MERCHANT_KEY must be set in production for Iris-Signature verification")
			}
		} else if c.Payout.SecretKey == "" {
			panic("CONFIG ERROR: PAYOUT_SECRET_KEY must be set in production for webhook signature verification")
		}
	}

	// STEP 5: JWT secret must not be a placeholder or trivially weak value.
	// A predictable signing key lets anyone forge access/refresh tokens.
	if err := validateJWTSecret(c.JWT.Secret); err != nil {
		panic("CONFIG ERROR: " + err.Error())
	}
}

// insecureJWTSecretPlaceholders are well-known insecure JWT_SECRET values
// (case-insensitive) that must never be accepted outside development.
var insecureJWTSecretPlaceholders = map[string]struct{}{
	"change-me-in-production":         {},
	"change_me_generate_with_openssl": {},
	"changeme":                        {},
	"change-me":                       {},
	"change_me":                       {},
	"change me":                       {},
	"secret":                          {},
	"jwt-secret":                      {},
	"jwt_secret":                      {},
}

// validateJWTSecret rejects an empty, placeholder, or trivially weak JWT
// secret. The offending value is never included in the error so secrets
// cannot leak through logs.
//
// Development may boot with the Load() default ("change-me-in-production")
// so local `make run` stays frictionless; staging and production must set
// an explicit high-entropy secret.
func validateJWTSecret(secret string) error {
	trimmed := strings.TrimSpace(secret)
	if trimmed == "" {
		return fmt.Errorf("JWT_SECRET is required but not set. Set an explicit high-entropy secret per environment (e.g. openssl rand -base64 48)")
	}
	lower := strings.ToLower(trimmed)
	if _, blocked := insecureJWTSecretPlaceholders[lower]; blocked {
		return fmt.Errorf("JWT_SECRET uses a well-known insecure placeholder. Set an explicit high-entropy secret per environment (e.g. openssl rand -base64 48)")
	}
	// Reject placeholder-style values that embed change/production phrasing
	// even when not an exact map hit (e.g. "hishumi-secret-key-change-in-production").
	if strings.Contains(lower, "change-me") ||
		strings.Contains(lower, "change_me") ||
		strings.Contains(lower, "changeme") ||
		strings.Contains(lower, "change-in-production") ||
		strings.Contains(lower, "change_in_production") ||
		strings.Contains(lower, "generate_with_openssl") ||
		strings.Contains(lower, "generate-with-openssl") {
		return fmt.Errorf("JWT_SECRET looks like a placeholder. Set an explicit high-entropy secret per environment (e.g. openssl rand -base64 48)")
	}
	if len(trimmed) < 32 {
		return fmt.Errorf("JWT_SECRET must be at least 32 characters in non-development environments (got %d). Generate one with: openssl rand -base64 48", len(trimmed))
	}
	return nil
}

// ValidatePayoutGatewayProvider validates the payout gateway provider configuration.
// This must be called immediately after config.Load() in main().
//
// CRITICAL: This FAILS FAST on unknown provider names to prevent silent
// fallback to sandbox mode which could lead to production payouts running
// in sandbox mode unintentionally.
//
// PASS_18S: an EMPTY provider is only allowed to silently default to
// "sandbox" in development. In staging/production, an unset
// PAYOUT_GATEWAY_PROVIDER now fails fast — a production-like deployment
// must explicitly choose its payout gateway, never fall into the fake
// AlwaysSucceed sandbox gateway by omission.
func (c *Config) ValidatePayoutGatewayProvider() {
	provider := strings.ToLower(strings.TrimSpace(c.Payout.GatewayProvider))

	// Valid providers
	// "sandbox" - mock/simulation gateway for testing
	// "midtrans_payout" - real Midtrans disbursement API
	validProviders := map[string]bool{
		"sandbox":         true,
		"midtrans_payout": true,
		// Future: "xendit": true,
		// Future: "doku": true,
	}

	if provider == "" {
		if c.Server.Env != "development" {
			// FAIL FAST - a production-like environment must never silently
			// fall back to the fake sandbox gateway just because the
			// provider was left unset.
			panic("CONFIG ERROR: PAYOUT_GATEWAY_PROVIDER is unset in a non-development environment (ENV=" +
				c.Server.Env + "). An explicit provider (sandbox or midtrans_payout) is required outside " +
				"development to prevent payout extraction silently running against the fake sandbox gateway.")
		}
		// Empty provider defaults to sandbox in development only.
		c.Payout.GatewayProvider = "sandbox"
		return
	}

	if !validProviders[provider] {
		// FAIL FAST - do not silently default to sandbox
		// This prevents production from accidentally running in sandbox mode
		panic(fmt.Sprintf("CONFIG ERROR: Unknown PAYOUT_GATEWAY_PROVIDER '%s'. Valid values: sandbox, midtrans_payout. "+
			"Unknown provider configuration will not be silently defaulted to prevent production accidents.",
			c.Payout.GatewayProvider))
	}

	// Provider is valid
	c.Payout.GatewayProvider = provider
}

// IsPayoutEnabled returns true if payout processing is enabled.
// Production requires both Environment=production AND EnableProduction=true.
func (c *Config) IsPayoutEnabled() bool {
	if c.Payout.Environment == "production" {
		return c.Payout.EnableProduction
	}
	return c.Payout.Environment == "sandbox"
}

// IsPayoutProduction returns true if running in production payout mode.
func (c *Config) IsPayoutProduction() bool {
	return c.Payout.Environment == "production" && c.Payout.EnableProduction
}

// IsPayoutSandbox returns true if running in sandbox payout mode.
func (c *Config) IsPayoutSandbox() bool {
	return c.Payout.Environment == "sandbox" || c.Payout.GatewayProvider == "sandbox"
}

// reconciliationProvidesCompletion is TRUE because PayoutReconciliationService
// now genuinely queries the Midtrans Iris gateway and applies canonical
// transitions via WebhookHandler.HandleCallback().
//
// PAYOUT-03: Reconciliation is now a real completion path that can resolve
// stuck payouts without manual intervention. The worker queries gateway status,
// maps it to WebhookCallback, and calls the same canonical transition authority
// as the webhook handler.
const reconciliationProvidesCompletion = true

// PayoutCompletionSafety describes whether a genuine completion path exists
// for the currently configured payout worker (PASS_18S). A "completion
// path" is a mechanism by which a submitted payout can reach a confirmed
// terminal state (settled or failed) without manual DB intervention: either
// a verifiable signed webhook, or a reconciliation worker that actually
// polls the gateway (see reconciliationProvidesCompletion above).
type PayoutCompletionSafety struct {
	PayoutWorkerEnabled         bool   `json:"payout_worker_enabled"`
	PayoutReconciliationEnabled bool   `json:"payout_reconciliation_enabled"`
	PayoutWebhookConfigured     bool   `json:"payout_webhook_configured"`
	PayoutGatewayProvider       string `json:"payout_gateway_provider"`
	PayoutEnvironment           string `json:"payout_environment"`
	CompletionPathAvailable     bool   `json:"completion_path_available"`
	SafeForRealMoney            bool   `json:"safe_for_real_money"`
	Degraded                    bool   `json:"degraded"`
	Reason                      string `json:"reason"`
}

// EvaluatePayoutCompletionSafety computes the current payout completion-loop
// safety state. It is derived entirely from Config fields already loaded
// from the environment, so it can never drift from what dependencies.go
// actually wires up, and can be unit tested without touching the gateway or
// database.
func (c *Config) payoutWebhookConfigured() bool {
	switch strings.ToLower(strings.TrimSpace(c.Payout.GatewayProvider)) {
	case "midtrans_payout":
		return strings.TrimSpace(c.Payout.IrisMerchantKey) != ""
	default:
		return strings.TrimSpace(c.Payout.SecretKey) != ""
	}
}

func (c *Config) EvaluatePayoutCompletionSafety() PayoutCompletionSafety {
	webhookConfigured := c.payoutWebhookConfigured()
	reconciliationEnabled := c.Payout.EnableReconciliation
	completionPathAvailable := webhookConfigured || (reconciliationEnabled && reconciliationProvidesCompletion)

	safety := PayoutCompletionSafety{
		PayoutWorkerEnabled:         c.Payout.EnableWorker,
		PayoutReconciliationEnabled: reconciliationEnabled,
		PayoutWebhookConfigured:     webhookConfigured,
		PayoutGatewayProvider:       c.Payout.GatewayProvider,
		PayoutEnvironment:           c.Payout.Environment,
		CompletionPathAvailable:     completionPathAvailable,
	}

	if !safety.PayoutWorkerEnabled {
		safety.Reason = "payout worker is disabled — no payout submission loop is running"
		return safety
	}

	if completionPathAvailable {
		safety.SafeForRealMoney = webhookConfigured && c.Payout.GatewayProvider != "sandbox"
		safety.Reason = "payout worker enabled with a configured completion path"
		return safety
	}

	safety.Degraded = true
	safety.Reason = "payout worker is enabled but no completion path is configured " +
		"(provider webhook verification key is unset and reconciliation is not a functional completion path) " +
		"— payouts can be submitted but may never reach a confirmed terminal state"
	return safety
}

// ValidateIrisConfiguration validates the Midtrans Iris configuration that is
// required to construct a working Iris gateway. It is fatal in staging/
// production (caller decides how to handle the returned error in development).
//
// MIDTRANS_IRIS_BANK_ACCOUNT_ID is deliberately NOT validated here: the
// platform's registered Iris source account may still be under verification
// while staging must remain bootable. A missing ID does not weaken the
// fail-closed guarantee — see IrisPayoutConfigWarning and
// MidtransPayoutGateway.SubmitPayout, which refuses to send any HTTP request
// without it. Every other Iris field required for a real payout flow is still
// validated strictly, including the account scheme.
//
// The notification URL is validated structurally only. Registration in the
// Iris portal is a manual owner action and cannot be proven from configuration.
func (c *Config) ValidateIrisConfiguration() error {
	if strings.ToLower(strings.TrimSpace(c.Payout.GatewayProvider)) != "midtrans_payout" {
		return nil
	}

	var missing []string
	if strings.TrimSpace(c.Payout.IrisOperatorKey) == "" {
		missing = append(missing, "MIDTRANS_IRIS_OPERATOR_KEY")
	}
	if strings.TrimSpace(c.Payout.IrisMerchantKey) == "" {
		missing = append(missing, "MIDTRANS_IRIS_MERCHANT_KEY")
	}
	if strings.TrimSpace(c.Payout.IrisNotificationURL) == "" {
		missing = append(missing, "MIDTRANS_IRIS_NOTIFICATION_URL")
	}

	scheme := strings.ToLower(strings.TrimSpace(c.Payout.IrisAccountScheme))
	if scheme == "" {
		missing = append(missing, "MIDTRANS_IRIS_ACCOUNT_SCHEME")
	} else if scheme != "aggregator" && scheme != "facilitator" {
		return fmt.Errorf("MIDTRANS_IRIS_ACCOUNT_SCHEME must be aggregator or facilitator (got %q)", c.Payout.IrisAccountScheme)
	}

	if len(missing) > 0 {
		return fmt.Errorf("missing required Iris config: %s", strings.Join(missing, ", "))
	}

	u, err := url.Parse(c.Payout.IrisNotificationURL)
	if err != nil {
		return fmt.Errorf("MIDTRANS_IRIS_NOTIFICATION_URL is invalid: %w", err)
	}
	if u.Scheme != "https" {
		return fmt.Errorf("MIDTRANS_IRIS_NOTIFICATION_URL must use https")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return fmt.Errorf("MIDTRANS_IRIS_NOTIFICATION_URL must include a host")
	}
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return fmt.Errorf("MIDTRANS_IRIS_NOTIFICATION_URL must be a public HTTPS URL, not localhost")
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		return fmt.Errorf("MIDTRANS_IRIS_NOTIFICATION_URL must be a public HTTPS URL, not a private/loopback address")
	}

	return nil
}

// IrisPayoutConfigWarning returns a non-empty, secret-free warning when the
// Iris payout configuration is valid enough for the process to start but is
// not yet able to disburse because the platform's registered bank account ID
// has not been configured.
//
// It is informational only: startup must not be blocked (the account may still
// be under Midtrans verification), and the payout gateway independently refuses
// to send any HTTP request without the ID (fail-closed). It returns "" when the
// configured provider is not Iris or the ID is present. It never includes the
// value of any configuration field.
func (c *Config) IrisPayoutConfigWarning() string {
	if strings.ToLower(strings.TrimSpace(c.Payout.GatewayProvider)) != "midtrans_payout" {
		return ""
	}
	if strings.TrimSpace(c.Payout.IrisBankAccountID) != "" {
		return ""
	}
	return "Midtrans Iris payout configuration is incomplete: MIDTRANS_IRIS_BANK_ACCOUNT_ID " +
		"is not set. Payouts remain fail-closed (no request is sent to Iris) until the " +
		"registered bank account ID is configured."
}

// ValidatePayoutCompletionPath enforces PASS_18S payout completion-loop
// safety in staging/production. No-ops in development (an unsafe payout
// loop there must only degrade readiness, not block boot — see
// EvaluatePayoutCompletionSafety and /health/ready).
//
// Must be called immediately after config.Load() (and after
// ValidatePayoutGatewayProvider, which normalizes GatewayProvider) in
// main().
func (c *Config) ValidatePayoutCompletionPath() error {
	if c.Server.Env == "development" {
		return nil
	}

	safety := c.EvaluatePayoutCompletionSafety()
	if safety.Degraded {
		return fmt.Errorf(
			"PAYOUT COMPLETION LOOP UNSAFE: PAYOUT_ENABLE_WORKER=true in ENV=%s but no completion path is "+
				"configured (provider webhook verification key unset and reconciliation is not a functional completion path). "+
				"Payouts would be submitted with no way to reach a confirmed terminal state. "+
				"Set MIDTRANS_IRIS_MERCHANT_KEY for midtrans_payout (or PAYOUT_SECRET_KEY for sandbox), "+
				"or disable PAYOUT_ENABLE_WORKER",
			c.Server.Env,
		)
	}
	return nil
}

// Helper functions

func getEnv(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}

func getIntEnv(key string, defaultValue int) int {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue
	}
	value, err := strconv.Atoi(valueStr)
	if err != nil {
		return defaultValue
	}
	return value
}

func getInt64Env(key string, defaultValue int64) int64 {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue
	}
	value, err := strconv.ParseInt(valueStr, 10, 64)
	if err != nil {
		return defaultValue
	}
	return value
}

func getDurationEnv(key string, defaultValue int) time.Duration {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return time.Duration(defaultValue)
	}
	value, err := strconv.Atoi(valueStr)
	if err != nil {
		return time.Duration(defaultValue)
	}
	return time.Duration(value)
}

func getBoolEnv(key string, defaultValue bool) bool {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue
	}
	value, err := strconv.ParseBool(valueStr)
	if err != nil {
		return defaultValue
	}
	return value
}

func getFloatEnv(key string, defaultValue float64) float64 {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue
	}
	value, err := strconv.ParseFloat(valueStr, 64)
	if err != nil {
		return defaultValue
	}
	return value
}

func getSliceEnv(key string, defaultValue []string) []string {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue
	}
	// Simple split by comma (can be enhanced with proper parsing)
	var result []string
	for i := 0; i < len(valueStr); {
		j := i
		for j < len(valueStr) && valueStr[j] != ',' {
			j++
		}
		result = append(result, valueStr[i:j])
		i = j + 1
	}
	return result
}
