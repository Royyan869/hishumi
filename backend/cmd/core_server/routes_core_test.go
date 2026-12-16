package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	goredis "github.com/redis/go-redis/v9"

	"github.com/hishumi/backend/internal/config"
	"github.com/hishumi/backend/internal/platform/logger"
	"github.com/hishumi/backend/pkg/database"
	pkgRedis "github.com/hishumi/backend/pkg/redis"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// loadEnvFromParents walks up from the test binary's working directory
// (backend/cmd/core_server) to find backend/.env, mirroring pkg/testdb's
// helper so `go test ./cmd/core_server/...` finds config the same way it
// would from backend/.
func loadEnvFromParents(t *testing.T) {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		return
	}
	for i := 0; i < 8; i++ {
		candidate := filepath.Join(dir, ".env")
		if _, statErr := os.Stat(candidate); statErr == nil {
			_ = godotenv.Load(candidate)
			return
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return
		}
		dir = parent
	}
}

// fixedPaymentCallbackHealth is the injected payment-callback readiness view
// used by handler tests: it keeps readiness deterministic and offline. The real
// probe (DNS + outbound HTTP) is exercised separately by
// payment_callback_health_test.go and by the runtime proof.
func fixedPaymentCallbackHealth() PaymentCallbackHealth {
	return PaymentCallbackHealth{
		State:           callbackStateReady,
		Degraded:        false,
		Configured:      true,
		Host:            "hishumi-dev.example.com",
		Path:            canonicalPaymentWebhookPath,
		RouteMounted:    true,
		DNSResolves:     true,
		OutboundProbe:   callbackOutboundReachable,
		OutboundDetail:  "http_status=404",
		PublicIngress:   notVerifiableFromProcess,
		GatewayDelivery: notVerifiableFromProcess,
	}
}

func currentSchemaStatus(t *testing.T) schemaStatus {
	t.Helper()
	source := loadSchemaVersionSource()
	if source.err != nil {
		t.Fatalf("loadSchemaVersionSource() error: %v", source.err)
	}
	return schemaStatus{Applied: source.head, Head: source.head, Ready: true, Reason: schemaReasonCurrent}
}

func performReadinessRequest(t *testing.T, db *database.DB, redisClient *pkgRedis.Client) (int, map[string]interface{}) {
	t.Helper()
	return performReadinessRequestWithSchema(t, db, redisClient, currentSchemaStatus(t), fixedPaymentCallbackHealth())
}

func performReadinessRequestWithSchema(
	t *testing.T,
	db *database.DB,
	redisClient *pkgRedis.Client,
	schema schemaStatus,
	callback PaymentCallbackHealth,
) (int, map[string]interface{}) {
	t.Helper()

	router := gin.New()
	router.GET("/health/ready", readinessHandler(
		&config.Config{},
		db,
		redisClient,
		func(_ context.Context) schemaStatus { return schema },
		func(_ context.Context, _ *config.Config) PaymentCallbackHealth { return callback },
		func(_ context.Context) PaymentCatalogHealth { return safeCatalogHealth() },
	))

	req := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode readiness response body: %v", err)
	}
	return rec.Code, body
}

// TestReadinessHandler_ReadyWhenDBAndRedisOK proves the happy path still
// reports ready=true/200 once a real Redis ping is performed (previously
// the Redis branch was a no-op that never influenced the result either way).
func TestReadinessHandler_ReadyWhenDBAndRedisOK(t *testing.T) {
	loadEnvFromParents(t)
	cfg, err := config.Load()
	if err != nil {
		t.Skipf("skipping: config load failed: %v", err)
	}
	log, err := logger.NewDevelopment()
	if err != nil {
		t.Fatalf("logger init failed: %v", err)
	}

	db, err := database.NewPostgresDB(&cfg.Database, log)
	if err != nil {
		t.Skipf("skipping: local Postgres unavailable: %v", err)
	}
	defer database.CloseDB(db, log)

	redisClient, err := pkgRedis.NewRedisClient(&cfg.Redis, log)
	if err != nil {
		t.Skipf("skipping: local Redis unavailable: %v", err)
	}
	defer redisClient.Client.Close()

	code, body := performReadinessRequest(t, db, redisClient)
	if code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d (body=%v)", code, body)
	}
	if ready, _ := body["ready"].(bool); !ready {
		t.Fatalf("expected ready=true, got body=%v", body)
	}
}

// TestReadinessHandler_NotReadyWhenRedisPingFails proves the fixed readiness
// handler actually fails closed when Redis is unreachable, instead of the
// prior no-op stub that always reported ready regardless of Redis state.
func TestReadinessHandler_NotReadyWhenRedisPingFails(t *testing.T) {
	loadEnvFromParents(t)
	cfg, err := config.Load()
	if err != nil {
		t.Skipf("skipping: config load failed: %v", err)
	}
	log, err := logger.NewDevelopment()
	if err != nil {
		t.Fatalf("logger init failed: %v", err)
	}

	db, err := database.NewPostgresDB(&cfg.Database, log)
	if err != nil {
		t.Skipf("skipping: local Postgres unavailable: %v", err)
	}
	defer database.CloseDB(db, log)

	// Point at a port nothing listens on so Ping fails fast and deterministically.
	unreachable := &pkgRedis.Client{Client: goredis.NewClient(&goredis.Options{
		Addr:        "127.0.0.1:1",
		DialTimeout: 200 * time.Millisecond,
	})}
	defer unreachable.Client.Close()

	code, body := performReadinessRequest(t, db, unreachable)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when Redis ping fails, got %d (body=%v)", code, body)
	}
	if ready, _ := body["ready"].(bool); ready {
		t.Fatalf("expected ready=false when Redis ping fails, got body=%v", body)
	}
}

// TestReadinessHandler_NotReadyWhenDatabaseUnavailable proves the HTTP contract
// for a failed database ping: 503 with ready=false and a safe schema reason.
func TestReadinessHandler_NotReadyWhenDatabaseUnavailable(t *testing.T) {
	loadEnvFromParents(t)
	cfg, err := config.Load()
	if err != nil {
		t.Skipf("skipping: config load failed: %v", err)
	}
	log, err := logger.NewDevelopment()
	if err != nil {
		t.Fatalf("logger init failed: %v", err)
	}

	db, err := database.NewPostgresDB(&cfg.Database, log)
	if err != nil {
		t.Skipf("skipping: local Postgres unavailable: %v", err)
	}
	database.CloseDB(db, log)

	code, body := performReadinessRequest(t, db, nil)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when the database is unavailable, got %d (body=%v)", code, body)
	}
	if ready, _ := body["ready"].(bool); ready {
		t.Fatalf("expected ready=false when the database is unavailable, got body=%v", body)
	}
	rawSchema, ok := body["schema"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected a schema object in the readiness body, got %v", body)
	}
	if rawSchema["reason"] != schemaReasonDatabaseUnavailable {
		t.Errorf("schema.reason = %v, want %q", rawSchema["reason"], schemaReasonDatabaseUnavailable)
	}
}

// TestReadinessHandler_NilRedisClientSkipsCheck proves the nil-client design
// (Redis not wired at all) is unchanged: the injected DB/schema views decide
// readiness.
func TestReadinessHandler_NilRedisClientSkipsCheck(t *testing.T) {
	code, body := performReadinessRequest(t, nil, nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 OK when db and redis are both nil, got %d (body=%v)", code, body)
	}
	if ready, _ := body["ready"].(bool); !ready {
		t.Fatalf("expected ready=true when checks are skipped, got body=%v", body)
	}
}

// TestReadinessHandler_SchemaNotReadyReturns503 proves the HTTP contract: a
// missing migration ledger or a version behind chain head is a hard 503 with a
// safe diagnostic reason, even when DB/Redis pings are skipped in this unit
// wiring.
func TestReadinessHandler_SchemaNotReadyReturns503(t *testing.T) {
	source := loadSchemaVersionSource()
	if source.err != nil {
		t.Fatalf("loadSchemaVersionSource() error: %v", source.err)
	}
	cases := []schemaStatus{
		{Applied: 0, Head: source.head, Ready: false, Reason: schemaReasonLedgerUnavailable},
		{Applied: source.head - 1, Head: source.head, Ready: false, Reason: schemaReasonBehind},
	}

	for _, schema := range cases {
		t.Run(schema.Reason, func(t *testing.T) {
			code, body := performReadinessRequestWithSchema(t, nil, nil, schema, fixedPaymentCallbackHealth())
			if code != http.StatusServiceUnavailable {
				t.Fatalf("expected 503 when schema is not ready, got %d (body=%v)", code, body)
			}
			if ready, _ := body["ready"].(bool); ready {
				t.Fatalf("expected ready=false, got body=%v", body)
			}
			rawSchema, ok := body["schema"].(map[string]interface{})
			if !ok {
				t.Fatalf("expected a schema object in the readiness body, got %v", body)
			}
			if rawSchema["reason"] != schema.Reason {
				t.Errorf("schema.reason = %v, want %q", rawSchema["reason"], schema.Reason)
			}
		})
	}
}

// TestReadinessHandler_SchemaCurrentReturns200 proves a schema at chain head
// keeps the readiness contract green.
func TestReadinessHandler_SchemaCurrentReturns200(t *testing.T) {
	code, body := performReadinessRequestWithSchema(t, nil, nil, currentSchemaStatus(t), fixedPaymentCallbackHealth())
	if code != http.StatusOK {
		t.Fatalf("expected 200 when schema is current, got %d (body=%v)", code, body)
	}
	if ready, _ := body["ready"].(bool); !ready {
		t.Fatalf("expected ready=true, got body=%v", body)
	}
	rawSchema, ok := body["schema"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected a schema object in the readiness body, got %v", body)
	}
	if rawSchema["ready"] != true || rawSchema["reason"] != schemaReasonCurrent {
		t.Errorf("unexpected schema view: %v", rawSchema)
	}
}

// TestReadinessHandler_NoSchemaAuthorityFailsClosed proves readiness never
// reports success merely because DB/Redis checks were skipped: without a schema
// probe there is no proof that the schema is current.
func TestReadinessHandler_NoSchemaAuthorityFailsClosed(t *testing.T) {
	router := gin.New()
	router.GET("/health/ready", readinessHandler(
		&config.Config{}, nil, nil, nil,
		func(_ context.Context, _ *config.Config) PaymentCallbackHealth { return fixedPaymentCallbackHealth() },
		func(_ context.Context) PaymentCatalogHealth { return safeCatalogHealth() }))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 without a schema authority, got %d (body=%s)", rec.Code, rec.Body.String())
	}

	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode readiness response body: %v", err)
	}
	if ready, _ := body["ready"].(bool); ready {
		t.Fatalf("expected ready=false without a schema authority, got body=%v", body)
	}
	rawSchema, ok := body["schema"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected a schema object in the readiness body, got %v", body)
	}
	if rawSchema["reason"] != schemaReasonProbeUnavailable {
		t.Errorf("schema.reason = %v, want %q", rawSchema["reason"], schemaReasonProbeUnavailable)
	}
}

// --- INFRA-2: payment callback readiness in the canonical readiness surface ---

// TestReadinessHandler_ExposesPaymentCallbackState proves the canonical
// readiness response carries the factual payment-callback view, and that the
// two facts this process cannot establish are labelled unverifiable rather than
// reported as healthy.
func TestReadinessHandler_ExposesPaymentCallbackState(t *testing.T) {
	code, body := performReadinessRequest(t, nil, nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d (body=%v)", code, body)
	}

	raw, ok := body["payment_callback"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected a payment_callback object in the readiness body, got %v", body)
	}
	if raw["state"] != callbackStateReady {
		t.Errorf("expected state=%s, got %v", callbackStateReady, raw["state"])
	}
	if raw["public_ingress"] != notVerifiableFromProcess {
		t.Errorf("public_ingress must stay explicitly unverifiable, got %v", raw["public_ingress"])
	}
	if raw["gateway_delivery"] != notVerifiableFromProcess {
		t.Errorf("gateway_delivery must stay explicitly unverifiable, got %v", raw["gateway_delivery"])
	}
}

// TestReadinessHandler_DegradedCallbackFailsReadinessOutsideDevelopment proves
// the fail-closed verdict reaches HTTP: a callback defect is 503 outside
// development, while development stays 200 with degraded=true so local work is
// never blocked.
func TestReadinessHandler_DegradedCallbackFailsReadinessOutsideDevelopment(t *testing.T) {
	degraded := fixedPaymentCallbackHealth()
	degraded.State = callbackStateHostUnresolved
	degraded.Degraded = true
	degraded.DNSResolves = false
	degraded.OutboundProbe = callbackOutboundSkipped
	degraded.Reason = "test: callback host does not resolve"
	schemaCurrent := currentSchemaStatus(t)

	render := func(env string, callback PaymentCallbackHealth) (int, map[string]interface{}) {
		t.Helper()
		router := gin.New()
		router.GET("/health/ready", readinessHandler(
			&config.Config{Server: config.ServerConfig{Env: env}}, nil, nil,
			func(_ context.Context) schemaStatus { return schemaCurrent },
			func(_ context.Context, _ *config.Config) PaymentCallbackHealth { return callback },
			func(_ context.Context) PaymentCatalogHealth { return safeCatalogHealth() }))

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

		var body map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("failed to decode readiness response body: %v", err)
		}
		return rec.Code, body
	}

	code, body := render("development", degraded)
	if code != http.StatusOK {
		t.Fatalf("development must stay 200, got %d (body=%v)", code, body)
	}
	if ready, _ := body["ready"].(bool); !ready {
		t.Errorf("development must stay ready=true, got body=%v", body)
	}
	if isDegraded, _ := body["degraded"].(bool); !isDegraded {
		t.Errorf("development must still report degraded=true, got body=%v", body)
	}

	for _, env := range []string{"staging", "production"} {
		code, body := render(env, degraded)
		if code != http.StatusServiceUnavailable {
			t.Errorf("env=%s: expected 503 when the payment callback is undeliverable, got %d (body=%v)", env, code, body)
		}
		if ready, _ := body["ready"].(bool); ready {
			t.Errorf("env=%s: expected ready=false, got body=%v", env, body)
		}
	}

	// A healthy callback view must keep non-development readiness green: this
	// bounds the fail-closed behavior to genuine defects.
	for _, env := range []string{"staging", "production"} {
		code, body := render(env, fixedPaymentCallbackHealth())
		if code != http.StatusOK {
			t.Errorf("env=%s: a healthy callback view must not fail readiness, got %d (body=%v)", env, code, body)
		}
	}
}
