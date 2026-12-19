package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hishumi/backend/internal/config"
	financeApp "github.com/hishumi/backend/internal/finance/application"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/logger"
	"github.com/hishumi/backend/internal/serverboot"
	"github.com/hishumi/backend/pkg/database"
	"github.com/hishumi/backend/pkg/firebase"
	"github.com/hishumi/backend/pkg/midtrans"
	"github.com/hishumi/backend/pkg/migration"
	pkgRedis "github.com/hishumi/backend/pkg/redis"
	"go.uber.org/zap"
)

// @title           HiShumi Core Backend API
// @version         1.0
// @description     HiShumi Financial Core Backend API - Clean Architecture with DDD
// @termsOfService  https://hishumi.com/terms

// @contact.name   HiShumi Support
// @contact.url    https://hishumi.com/support
// @contact.email  support@hishumi.com

// @license.name  MIT
// @license.url   https://opensource.org/licenses/MIT

// @host      localhost:8080
// @BasePath  /api/v1

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description HiShumi Access Token (Bearer token). Format: "Bearer <token>". Obtain token from POST /api/v1/auth/firebase/exchange (or /auth/refresh) after sign-in. The HiShumi access JWT is validated on each protected request; Firebase ID tokens are accepted ONLY by the exchange endpoint.

// @tag.name health
// @tag.description Health check endpoints

// @tag.name payments
// @tag.description Payment processing with Midtrans

// @tag.name users
// @tag.description User management operations

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Printf("Failed to load config: %v\n", err)
		os.Exit(1)
	}

	// GLOBAL KYC NIK PROTECTION: fail closed before any infrastructure is
	// touched. There is intentionally no default/fallback key.
	if err := cfg.KYC.Validate(); err != nil {
		fmt.Printf("KYC NIK key configuration invalid: %v\n", err)
		os.Exit(1)
	}

	// PAYOUT GATEWAY SAFETY: normalize/validate the provider first so the
	// production safety checks below can apply provider-specific requirements.
	cfg.ValidatePayoutGatewayProvider()

	// PRODUCTION SAFETY: Validate critical security settings
	// PANICS immediately if unsafe config detected in production
	cfg.ValidateProductionSafety()

	// MIDTRANS IRIS END-TO-END SAFETY: require the provider contract fields in
	// staging/production. In development, print a warning instead of blocking.
	if err := cfg.ValidateIrisConfiguration(); err != nil {
		if cfg.IsDevelopment() {
			fmt.Printf("WARNING: Midtrans Iris config incomplete: %v\n", err)
		} else {
			fmt.Printf("Iris config invalid: %v\n", err)
			os.Exit(1)
		}
	}

	// MIDTRANS IRIS PAYOUT READINESS: a missing MIDTRANS_IRIS_BANK_ACCOUNT_ID
	// must NOT block startup (the platform account may still be under Midtrans
	// verification). Surface a clear, secret-free warning instead; the payout
	// gateway stays fail-closed and sends no request to Iris until it is set.
	if warning := cfg.IrisPayoutConfigWarning(); warning != "" {
		fmt.Printf("WARNING: %s\n", warning)
	}

	// PAYOUT COMPLETION LOOP SAFETY (PASS_18S): refuses to boot in
	// staging/production if PayoutWorker is enabled with no completion path
	// (no webhook secret, no functional reconciliation). No-ops in development.
	if err := cfg.ValidatePayoutCompletionPath(); err != nil {
		fmt.Printf("Payout completion path invalid: %v\n", err)
		os.Exit(1)
	}

	// STAGING ACTIVATION GUARD: Enforces invariants required before staging workers run.
	// No-ops in development; fatal in staging if guards fail.
	if err := cfg.ValidateStagingActivation(); err != nil {
		fmt.Printf("Staging activation blocked: %v\n", err)
		os.Exit(1)
	}

	// MIDTRANS PROVIDER ACTIVATION (STEP B): fail-fast guards.
	// Refuses to boot if Midtrans config is malformed or production-activated
	// before the production-unlock follow-up has landed.
	if err := validateMidtransConfig(cfg); err != nil {
		fmt.Printf("Midtrans config invalid: %v\n", err)
		os.Exit(1)
	}

	// Validate production environment configuration
	if err := validateProductionConfig(cfg); err != nil {
		os.Exit(1)
	}

	// FAIL-FAST: the listen port must be a real TCP port before any
	// infrastructure is touched.
	//
	// Without this guard a PORT of "0" boots the whole server (migrations,
	// workers, routes) onto a RANDOM free port: no error, no warning, and
	// every client waiting on :8080 times out — a failure that surfaces
	// "server unreachable" on the client, far from its cause.
	if err := validateServerPort(cfg.Server.Port); err != nil {
		fmt.Printf("Invalid PORT: %v\n", err)
		os.Exit(1)
	}

	// Initialize logger
	log, err := logger.New(cfg.Logging.Level, cfg.Logging.Format, cfg.Logging.Output)
	if err != nil {
		fmt.Printf("Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer log.Sync()

	log.Info("Starting HiShumi Core Backend",
		zap.String("version", cfg.App.Version),
		zap.String("environment", cfg.Server.Env),
		zap.String("port", cfg.Server.Port),
	)

	// Initialize infrastructure
	db, redisClient, firebaseClient, midtransClient := initInfrastructure(cfg, log)
	defer database.CloseDB(db, log)
	defer redisClient.Close()

	appCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// SCHEMA AUTHORITY: the migration chain is the single authority for the
	// expected schema and pkg/migration is the single executor that applies it.
	// A database behind the chain must not serve: every drifted column becomes
	// a runtime 500 or an outbox retry storm far from its cause (the missing
	// notifications.actor_kind column was exactly this class of failure).
	//
	// The returned source is also the ONE schema authority used by
	// /health/ready; it carries the chain head resolved from pkg/migration.
	schemaSource := assertSchemaCurrentOrFatal(db, log)

	// FINANCE RESURRECTION PR-C: activate canonical finance runtime.
	// The finance ledger is the canonical accounting authority and silent
	// degradation is not acceptable — missing schema or failed bootstrap
	// must halt boot. This must run AFTER migrations and BEFORE any
	// dependency wiring or worker startup.
	bootstrapFinanceOrFatal(db, log)

	// PAYMENT METHOD CATALOG: ensure every provider-supported method exists.
	// Payment method rows were previously seeded only by migrations, which the
	// ledger never replays — so a removed row left every payment surface
	// silently reporting "no methods available" with no recovery path.
	//
	// Unlike the finance bootstrap this does NOT halt boot: a missing method
	// degrades a payment entry point, it does not corrupt the ledger. The
	// failure is surfaced through /health/ready (payment_catalog) instead, so
	// the defect is visible rather than fatal. Ensure is non-destructive: it
	// only creates MISSING entries and never rewrites an admin-managed row.
	ensurePaymentMethodCatalog(db, log)

	// The boot guard above already proved the canonical migration ledger is at
	// the chain head. Workers start under that same guarantee; there is no
	// second table-probe authority here.
	schemaReady := true

	// Initialize all dependencies
	// PHASE 1B SPLIT: InitServices builds the canonical service graph
	// without starting any worker goroutines; StartWorkers then invokes the
	// deferred startup closures recorded during InitServices. Production
	// behavior remains identical to the prior single-step InitDependencies
	// because the two calls are paired here unconditionally.
	deps := serverboot.InitServices(appCtx, db, firebaseClient, midtransClient, redisClient, log, cfg, schemaReady)
	serverboot.StartWorkers(deps)

	// Setup Gin router with rate limiter
	router, rateLimiter := setupRouter(cfg, log)

	// Setup all routes
	SetupRoutes(router, cfg, deps, firebaseClient, db, redisClient, schemaProbeFor(db, schemaSource), log)

	// Start server
	startServer(appCtx, cfg, router, deps, rateLimiter, log)
}

// validateProductionConfig validates configuration for production environment.
//
// JWT_SECRET placeholder/weak-value rejection lives in
// config.ValidateProductionSafety (STEP 5) — do not duplicate it here.
// DB_PASSWORD placeholder rejection lives in config.Load (H.4.4-B).
// This function only re-checks production-only secrets that Load() cannot
// see (Midtrans server key presence, Firebase project id).
func validateProductionConfig(cfg *config.Config) error {
	if cfg.Server.Env != "production" {
		return nil
	}

	fmt.Println("Running production environment validation...")

	// Required secrets that MUST be set in production
	requiredSecrets := []struct {
		name  string
		value string
	}{
		{"MIDTRANS_SERVER_KEY", cfg.Midtrans.ServerKey},
		{"FIREBASE_PROJECT_ID", cfg.Firebase.ProjectID},
	}

	hasError := false
	for _, check := range requiredSecrets {
		if check.value == "" {
			fmt.Printf("CONFIG ERROR: %s is required in production but not set\n", check.name)
			fmt.Printf("   Please set %s environment variable\n", check.name)
			hasError = true
		}
	}

	if hasError {
		fmt.Println("\nProduction deployment blocked due to insecure configuration")
		fmt.Println("   Set proper environment variables before running in production")
		fmt.Println("   For development, set ENV=development to skip this check")
		return fmt.Errorf("production validation failed")
	}

	fmt.Println("Production environment validation passed")
	return nil
}

// bootstrapFinanceOrFatal activates the canonical finance runtime.
//
// Behavior contract (FAIL-FAST — silent degradation forbidden):
//   - finance schema missing  -> log.Fatal (BOOT FAIL)
//   - bootstrap returns error -> log.Fatal (BOOT FAIL)
//   - bootstrap succeeds      -> structured info log with created_count
//
// Idempotent: rerun on every boot is safe. The bootstrap uses a partial-
// unique-index-aware ON CONFLICT and a SELECT-then-INSERT-then-verify
// pattern, so concurrent boots / restarts cannot create duplicate rows.
//
// Scope (PR-C): system accounts only (user_id IS NULL). User-level
// accounts such as SELLER_PAYABLE[seller] remain lazy-created on first
// release via ledgerRepo.GetOrCreateUserAccount, which is race-safe via
// the partial unique index uniq_financial_accounts_user_account_type.
func bootstrapFinanceOrFatal(db *database.DB, log *logger.Logger) {
	ctx := context.Background()

	// Step 1 - assert the finance ledger tables exist. Missing tables mean
	// the DB has not been migrated yet, so fail loudly and point the
	// operator at the explicit migration command.
	requiredTables := []string{
		"financial_accounts",
		"ledger_transactions",
		"ledger_entries",
	}
	for _, table := range requiredTables {
		var exists bool
		err := db.Pool().QueryRow(ctx, `
			SELECT EXISTS (
				SELECT FROM information_schema.tables
				WHERE table_schema = 'public'
				AND table_name = $1
			)
		`, table).Scan(&exists)

		if err != nil {
			log.Fatal("finance_bootstrap_failed",
				zap.String("phase", "schema_check"),
				zap.String("table", table),
				zap.Error(err),
			)
		}
		if !exists {
			log.Fatal("finance_bootstrap_failed: required finance table missing - run `go run ./cmd/migrate` from backend/ before starting the server",
				zap.String("phase", "schema_check"),
				zap.String("table", table),
			)
		}
	}

	// Step 2 — bootstrap canonical system accounts. Idempotent.
	log.Info("finance_bootstrap_started",
		zap.Strings("required_tables", requiredTables),
	)

	bootstrap := financeApp.NewSystemAccountBootstrap(db)
	createdCount, err := bootstrap.EnsureSystemAccounts(ctx)
	if err != nil {
		log.Fatal("finance_bootstrap_failed",
			zap.String("phase", "ensure_system_accounts"),
			zap.Error(err),
		)
	}

	log.Info("finance_bootstrap_completed",
		zap.Int("created_count", createdCount),
	)
}

// schemaVersionGate is the ONE comparison rule between the applied migration
// ledger and the migration chain. Both the boot guard and /health/ready
// evaluate schema readiness through this rule.
func schemaVersionGate(migrations []migration.Migration, applied []migration.AppliedMigration) error {
	return migration.ValidateApplied(migrations, applied)
}

// schemaStatus is the schema half of readiness. It is derived ONLY from the
// canonical migration authority: the chain on disk (pkg/migration) and the
// applied ledger in PostgreSQL. No table probes, no second version store.
type schemaStatus struct {
	Applied int    `json:"applied_version"`
	Head    int    `json:"chain_head"`
	Ready   bool   `json:"ready"`
	Reason  string `json:"reason"`
}

const (
	schemaReasonCurrent             = "current"
	schemaReasonChainUnavailable    = "migration_chain_unavailable"
	schemaReasonLedgerUnavailable   = "migration_ledger_unavailable"
	schemaReasonProbeUnavailable    = "schema_probe_unavailable"
	schemaReasonDatabaseUnavailable = "database_unavailable"
	schemaReasonBehind              = "schema_behind"
	schemaReasonMismatch            = "schema_mismatch"
)

// schemaVersionSource is the migration chain resolved once from pkg/migration
// at process start. The chain is an artifact of the binary, not runtime state;
// the applied ledger is re-read on every readiness probe.
type schemaVersionSource struct {
	migrations []migration.Migration
	head       int
	err        error
}

func loadSchemaVersionSource() schemaVersionSource {
	dir, err := migration.ResolveDir(".")
	if err != nil {
		return schemaVersionSource{err: fmt.Errorf("resolve migration chain: %w", err)}
	}
	migrations, err := migration.LoadMigrations(dir)
	if err != nil {
		return schemaVersionSource{err: fmt.Errorf("load migration chain: %w", err)}
	}
	if len(migrations) == 0 {
		return schemaVersionSource{err: fmt.Errorf("migration chain is empty")}
	}
	return schemaVersionSource{
		migrations: migrations,
		head:       migrations[len(migrations)-1].Version,
	}
}

// evaluate is the SINGLE schema-readiness decision used by both the boot guard
// (assertSchemaCurrentOrFatal) and /health/ready. A missing ledger is never
// "current"; an exact ledger match is required. A higher, unknown, renamed, or
// out-of-order ledger entry is rejected as schema_mismatch rather than accepted.
func (s schemaVersionSource) evaluate(applied []migration.AppliedMigration, ledgerErr error) schemaStatus {
	status := schemaStatus{Head: s.head}
	for _, row := range applied {
		if row.Version > status.Applied {
			status.Applied = row.Version
		}
	}
	switch {
	case s.err != nil:
		status.Reason = schemaReasonChainUnavailable
	case len(s.migrations) == 0 || s.head <= 0:
		status.Reason = schemaReasonChainUnavailable
	case ledgerErr != nil:
		status.Reason = schemaReasonLedgerUnavailable
	case schemaVersionGate(s.migrations, applied) != nil:
		if status.Applied < s.head {
			status.Reason = schemaReasonBehind
		} else {
			status.Reason = schemaReasonMismatch
		}
	default:
		status.Ready = true
		status.Reason = schemaReasonCurrent
	}
	return status
}

// schemaProbeFor adapts the canonical source to the readiness endpoint. It is
// the ONLY production caller that reads the applied ledger at request time.
func schemaProbeFor(db *database.DB, source schemaVersionSource) readinessSchemaProbe {
	return func(ctx context.Context) schemaStatus {
		if db == nil {
			return schemaStatus{Ready: false, Reason: schemaReasonDatabaseUnavailable, Head: source.head}
		}
		applied, err := migration.LoadApplied(ctx, db.Pool())
		return source.evaluate(applied, err)
	}
}

// assertSchemaCurrentOrFatal halts boot unless the applied migration ledger
// matches the canonical migration chain exactly. It returns the same
// schemaVersionSource that /health/ready uses, so startup and readiness can
// never disagree about the expected chain.
func assertSchemaCurrentOrFatal(db *database.DB, log *logger.Logger) schemaVersionSource {
	source := loadSchemaVersionSource()
	if source.err != nil {
		log.Fatal("schema_chain_unavailable: migration chain not found - run the server from backend/ or ship the migrations directory",
			zap.String("phase", "schema_version_check"),
			zap.Error(source.err),
		)
	}

	applied, ledgerErr := migration.LoadApplied(context.Background(), db.Pool())
	status := source.evaluate(applied, ledgerErr)
	if !status.Ready {
		log.Fatal("schema_version_mismatch: database schema does not match the migration chain - run `go run ./cmd/migrate` from backend/ before starting the server",
			zap.String("phase", "schema_version_check"),
			zap.String("reason", status.Reason),
			zap.Int("applied_version", status.Applied),
			zap.Int("chain_head", status.Head),
			zap.Error(ledgerErr),
		)
	}

	log.Info("schema_version_current",
		zap.Int("applied_version", status.Applied),
		zap.Int("chain_head", status.Head),
	)
	return source
}

// initInfrastructure initializes all infrastructure components
func initInfrastructure(cfg *config.Config, log *logger.Logger) (
	*database.DB,
	*pkgRedis.Client,
	*firebase.Client,
	*midtrans.Client,
) {
	// Initialize database
	db, err := database.NewPostgresDB(&cfg.Database, log)
	if err != nil {
		log.Fatal("Failed to connect to database", zap.Error(err))
	}

	log.Info("Database migrations are not applied automatically; run `go run ./cmd/migrate` from backend/ before starting the server")

	// Initialize Redis
	redis, err := pkgRedis.NewRedisClient(&cfg.Redis, log)
	if err != nil {
		log.Fatal("Failed to connect to Redis", zap.Error(err))
	}

	// Initialize Firebase - REQUIRED for authentication
	var fb *firebase.Client
	if cfg.Dev.MockFirebaseAuth {
		log.Warn("Firebase MOCK mode enabled - authentication will bypass Firebase")
		fb = firebase.NewMockClient(log)
	} else {
		if cfg.Firebase.ProjectID == "" {
			log.Fatal("FIREBASE_PROJECT_ID is required - set this environment variable or enable DEV_MOCK_FIREBASE_AUTH")
		}
		if cfg.Firebase.ServiceAccountKeyPath == "" {
			log.Fatal("FIREBASE_SERVICE_ACCOUNT_KEY_PATH is required - set this environment variable or enable DEV_MOCK_FIREBASE_AUTH")
		}

		fb, err = firebase.NewFirebaseClient(&cfg.Firebase, log)
		if err != nil {
			log.Fatal("Failed to initialize Firebase Admin SDK", zap.Error(err))
		}
		log.Info("Firebase Admin SDK initialized successfully", zap.String("project_id", cfg.Firebase.ProjectID))
	}

	// Initialize Midtrans client
	mt := midtrans.NewClient(&cfg.Midtrans, log)
	log.Info("Midtrans provider configured",
		zap.String("environment", cfg.Midtrans.Environment),
		zap.Bool("notification_url_configured", cfg.Midtrans.NotificationURL != ""),
		zap.Bool("is_production", mt.IsProduction()),
	)

	return db, redis, fb, mt
}

// validateMidtransNotificationURL enforces the INFRA-1 callback-target
// authority.
//
// THE INVARIANT: the per-transaction `Notification-Url` header HiShumi sends on
// every Snap create-transaction call is the ONLY callback authority this
// repository can control. Before INFRA-1 an empty value silently delegated the
// callback target to the Midtrans dashboard — a second, unmanaged authority that
// nothing in the repository configures or verifies. That fallback is now
// FORBIDDEN.
//
// SCOPE NOTE (deliberate): this validates CONFIGURATION VALIDITY ONLY. It does
// NOT probe reachability — DNS/uptime death is a runtime condition and belongs
// to the readiness plane (INFRA-2), not to boot. Requiring reachability here
// would make boot depend on an external host and would make legitimate local
// development impossible.
//
// Rules:
//   - Required: an empty value is a hard boot failure (no dashboard fallback).
//   - Must be an absolute https:// URL (Midtrans only delivers to HTTPS).
//   - Host must be a real, publicly routable DNS name. Loopback, private,
//     link-local and unspecified addresses are rejected because the gateway
//     cannot reach them from the public internet — this is the exact class of
//     target that produced the PAY-INFRA-01 silent callback loss.
//   - Path must be the canonical mounted callback path, so the configured
//     target cannot point at a route that does not exist.
func validateMidtransNotificationURL(raw string) error {
	const key = "MIDTRANS_NOTIFICATION_URL"

	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fmt.Errorf("%s is required: an empty value would delegate the payment callback "+
			"target to the Midtrans dashboard, which is not a repository-controlled authority. "+
			"Set it to the stable public callback endpoint, e.g. https://<host>%s",
			key, canonicalPaymentWebhookPath)
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("%s is not a valid URL: %w", key, err)
	}
	if !parsed.IsAbs() || parsed.Host == "" {
		return fmt.Errorf("%s must be an absolute URL including scheme and host (got %q)", key, trimmed)
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return fmt.Errorf("%s must use https (got scheme %q); Midtrans will not deliver to a non-TLS callback", key, parsed.Scheme)
	}

	host := parsed.Hostname()
	if host == "" {
		return fmt.Errorf("%s has no host component (got %q)", key, trimmed)
	}
	if strings.EqualFold(host, "localhost") {
		return fmt.Errorf("%s host %q is not reachable by the payment gateway; a localhost target "+
			"silently loses every callback", key, host)
	}
	if ip := net.ParseIP(host); ip != nil {
		return fmt.Errorf("%s host %q is an IP literal; the callback requires a public DNS hostname", key, host)
	}
	if !strings.Contains(host, ".") {
		return fmt.Errorf("%s host %q is not a fully-qualified public DNS name; the payment gateway "+
			"cannot resolve it", key, host)
	}

	// Normalize a trailing slash so "…/path/" and "…/path" are equivalent.
	path := strings.TrimRight(parsed.Path, "/")
	if path != canonicalPaymentWebhookPath {
		return fmt.Errorf("%s path must be %q (the mounted payment callback route); got %q",
			key, canonicalPaymentWebhookPath, parsed.Path)
	}

	return nil
}

// validateMidtransConfig enforces the STEP B fail-fast contract for the Midtrans
// provider. The simulator stub has been removed; the server must refuse to boot
// rather than silently fall back to a fake URL.
//
// Rules:
//   - Environment must be "sandbox" or "production".
//   - Production is FORBIDDEN until the production-unlock follow-up lands.
//   - ServerKey and ClientKey must be non-empty.
//   - STEP C (INFRA-1): the callback target must be a valid, publicly routable,
//     canonical-path HTTPS URL. See validateMidtransNotificationURL.
//
// KEY PREFIX NOTE: MIDTRANS_ENVIRONMENT alone selects the integration
// environment (sandbox vs production Snap endpoints — see pkg/midtrans).
// Key prefixes are NOT a reliable environment signal: the Midtrans Sandbox
// dashboard issues keys with the "Mid-server-"/"Mid-client-" prefixes, and
// real sandbox transactions with those keys have been proven to work
// (Owner testing + TASK 58 midtrans_sandbox_validation). No prefix-based
// rejection or warning is applied.
func validateMidtransConfig(cfg *config.Config) error {
	env := cfg.Midtrans.Environment
	switch env {
	case "sandbox":
		// allowed
	case "production":
		return fmt.Errorf("MIDTRANS_ENVIRONMENT=production is forbidden in this build (sandbox-only activation)")
	case "":
		return fmt.Errorf("MIDTRANS_ENVIRONMENT is required (got empty); set to \"sandbox\"")
	default:
		return fmt.Errorf("MIDTRANS_ENVIRONMENT must be \"sandbox\" or \"production\"; got %q", env)
	}

	if cfg.Midtrans.ServerKey == "" {
		return fmt.Errorf("MIDTRANS_SERVER_KEY is required for sandbox payment activation")
	}
	if cfg.Midtrans.ClientKey == "" {
		return fmt.Errorf("MIDTRANS_CLIENT_KEY is required for sandbox payment activation")
	}

	// STEP C (INFRA-1): callback target authority. The target must be a stable,
	// publicly routable, canonical-path HTTPS URL so a sandbox deployment cannot
	// silently run with a callback that dies on restart.
	if err := validateMidtransNotificationURL(cfg.Midtrans.NotificationURL); err != nil {
		return err
	}

	return nil
}

// validateServerPort is the boot guard for the listen port.
//
// THE INVARIANT: main hands ":" + cfg.Server.Port to the HTTP server verbatim,
// and net/http treats ":0" as "ask the OS for any free port". That is the one
// invalid value that never fails: the server boots, workers run, nothing is
// logged, and the port every client expects stays closed. Reject anything that
// is not a usable TCP port so the break happens here, loudly, at boot.
func validateServerPort(raw string) error {
	if raw == "" {
		return fmt.Errorf("PORT is empty; set PORT=8080")
	}
	port, err := strconv.Atoi(raw)
	if err != nil {
		return fmt.Errorf("PORT %q is not a number; set PORT=8080", raw)
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("PORT %q is out of range 1-65535 (0 binds a random free port and breaks every client silently); set PORT=8080", raw)
	}
	return nil
}

// setupRouter creates and configures the Gin router
func setupRouter(cfg *config.Config, log *logger.Logger) (*gin.Engine, *middleware.ManagedRateLimiter) {
	gin.SetMode(cfg.Server.GinMode)

	router := gin.New()

	// Add middleware in order:
	// 1. Recovery - must be first
	// 2. Request ID - must be before logger for tracing
	// 3. Logger - uses request_id from context
	// 4. CORS
	// 5. Rate limiting (optional)
	router.Use(gin.Recovery())
	router.Use(middleware.RequestIDMiddleware())
	router.Use(LoggerMiddleware(log))
	router.Use(CORSMiddleware(cfg))

	// Add rate limiting middleware
	var rateLimiter *middleware.ManagedRateLimiter
	if cfg.RateLimit.Enabled {
		log.Info("Rate limiting enabled",
			zap.Float64("requests_per_second", cfg.RateLimit.RequestsPerSecond),
			zap.Int("burst", cfg.RateLimit.Burst),
		)
		rateLimiter = middleware.RateLimitMiddlewareWithConfig(middleware.RateLimitConfig{
			RequestsPerSecond: cfg.RateLimit.RequestsPerSecond,
			Burst:             cfg.RateLimit.Burst,
			Enabled:           cfg.RateLimit.Enabled,
		})
		router.Use(rateLimiter.Middleware())
	} else {
		log.Warn("Rate limiting disabled - not recommended for production")
		rateLimiter = middleware.RateLimitMiddlewareWithConfig(middleware.RateLimitConfig{
			Enabled: false,
		})
	}

	return router, rateLimiter
}

// startServer starts the HTTP server with graceful shutdown
func startServer(appCtx context.Context, cfg *config.Config, router *gin.Engine, deps *serverboot.Dependencies, rateLimiter *middleware.ManagedRateLimiter, log *logger.Logger) {
	addr := ":" + cfg.Server.Port

	// BIND FIRST, THEN LOG THE ADDRESS WE ACTUALLY GOT.
	//
	// `ListenAndServe` on a ":0" address would bind a random free port while
	// logging the configured one, so a healthy-looking log line could coexist
	// with a closed :8080. Binding explicitly makes the logged address the
	// bound address, and a bind failure (port already taken) is fatal here
	// instead of being reported from inside a goroutine.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal("Failed to bind listener", zap.String("address", addr), zap.Error(err))
	}
	log.Info("Server listening", zap.String("address", ln.Addr().String()))

	srv := &http.Server{
		Addr:         addr,
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	// Serve on the listener that was already bound and logged.
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatal("Failed to start server", zap.Error(err))
		}
	}()

	// Wait for interrupt signal to gracefully shutdown the server.
	<-appCtx.Done()

	log.Info("Shutting down server...")

	// ===== WORKER SHUTDOWN =====
	// Worker lifecycle membership and shutdown order are owned by serverboot.
	// The manual per-worker stop list was removed (ARC-BE-002).
	serverboot.StopWorkers(deps)
	// ===== END WORKER SHUTDOWN =====

	// Stop rate limiter cleanup goroutine
	if rateLimiter != nil {
		rateLimiter.Stop()
		log.Info("Rate limiter stopped")
	}

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatal("Server forced to shutdown", zap.Error(err))
	}

	log.Info("Server exited")
}
