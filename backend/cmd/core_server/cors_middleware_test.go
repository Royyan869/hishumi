package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/hishumi/backend/internal/config"
)

// newCORSTestRouter builds a minimal Gin engine wired with CORSMiddleware only,
// plus read and write probe routes. No auth middleware is attached: these tests
// exercise the CORS boundary in isolation.
func newCORSTestRouter(env string, allowedOrigins []string) *gin.Engine {
	gin.SetMode(gin.TestMode)

	cfg := &config.Config{
		Server: config.ServerConfig{Env: env},
		CORS: config.CORSConfig{
			AllowedOrigins: allowedOrigins,
			AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
			AllowedHeaders: []string{"Origin", "Content-Type", "Accept", "Authorization"},
			MaxAge:         86400,
		},
	}

	r := gin.New()
	r.Use(CORSMiddleware(cfg))
	handler := func(c *gin.Context) { c.String(http.StatusOK, "ok") }
	r.GET("/probe", handler)
	r.HEAD("/probe", handler)
	r.POST("/probe", handler)
	r.PUT("/probe", handler)
	r.PATCH("/probe", handler)
	r.DELETE("/probe", handler)
	r.OPTIONS("/probe", handler)
	return r
}

// doCORS issues a request. A non-empty origin sets the Origin header; an empty
// origin leaves it absent (a non-browser request).
func doCORS(r *gin.Engine, method, path, origin string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// --- Browser cross-origin requests (Origin present) ---

func TestCORSMiddleware_Production_AllowsExactMatchOrigin(t *testing.T) {
	r := newCORSTestRouter("production", []string{"https://hishumi.com"})
	w := doCORS(r, http.MethodGet, "/probe", "https://hishumi.com")

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "https://hishumi.com" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want the exact allowed origin", got)
	}
}

func TestCORSMiddleware_Production_RejectsUnlistedOrigin(t *testing.T) {
	r := newCORSTestRouter("production", []string{"https://hishumi.com"})
	w := doCORS(r, http.MethodGet, "/probe", "https://evil.example")

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want empty on rejection", got)
	}
}

func TestCORSMiddleware_Production_RejectsOriginWhenOnlyWildcardConfigured(t *testing.T) {
	// A production config should never contain "*" (ValidateProductionSafety
	// panics), but if it did, wildcard must NOT be honored for a browser origin.
	r := newCORSTestRouter("production", []string{"*"})
	w := doCORS(r, http.MethodGet, "/probe", "https://hishumi.com")

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (wildcard never honored in production)", w.Code)
	}
}

func TestCORSMiddleware_Preflight_AllowedOriginReturnsNoPost(t *testing.T) {
	r := newCORSTestRouter("production", []string{"https://hishumi.com"})
	w := doCORS(r, http.MethodOptions, "/probe", "https://hishumi.com")

	if w.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "https://hishumi.com" {
		t.Fatalf("preflight Access-Control-Allow-Origin = %q", got)
	}
}

func TestCORSMiddleware_Preflight_UnlistedOriginRejected(t *testing.T) {
	r := newCORSTestRouter("production", []string{"https://hishumi.com"})
	w := doCORS(r, http.MethodOptions, "/probe", "https://evil.example")

	if w.Code != http.StatusForbidden {
		t.Fatalf("preflight status = %d, want 403", w.Code)
	}
}

// --- Non-browser requests (Origin absent) are never blocked by CORS ---

func TestCORSMiddleware_Production_AdmitsNoOriginReadMethods(t *testing.T) {
	r := newCORSTestRouter("production", []string{"https://hishumi.com"})

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		w := doCORS(r, method, "/probe", "")
		if w.Code != http.StatusOK {
			t.Fatalf("%s without Origin: status = %d, want 200 (server-side/SSR read admitted)", method, w.Code)
		}
	}
}

// TestCORSMiddleware_Production_AdmitsNoOriginUnsafeMethods proves CORS no
// longer drops non-browser mutations in production: mobile POST/PUT/PATCH/DELETE
// carry no Origin and must reach the downstream chain (their own auth decides).
func TestCORSMiddleware_Production_AdmitsNoOriginUnsafeMethods(t *testing.T) {
	r := newCORSTestRouter("production", []string{"https://hishumi.com"})

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		w := doCORS(r, method, "/probe", "")
		if w.Code != http.StatusOK {
			t.Fatalf("%s without Origin: status = %d, want 200 (non-browser mutation admitted to downstream)", method, w.Code)
		}
	}
}

// TestCORSMiddleware_NoOriginEmitsNoCORSHeaders proves a request without Origin
// receives no CORS response headers (it is not a CORS context), for reads and
// writes alike.
func TestCORSMiddleware_NoOriginEmitsNoCORSHeaders(t *testing.T) {
	r := newCORSTestRouter("production", []string{"https://hishumi.com"})

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		w := doCORS(r, method, "/probe", "")
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("%s without Origin: Access-Control-Allow-Origin = %q, want empty", method, got)
		}
		if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "" {
			t.Fatalf("%s without Origin: Access-Control-Allow-Credentials = %q, want empty", method, got)
		}
		if got := w.Header().Get("Access-Control-Allow-Methods"); got != "" {
			t.Fatalf("%s without Origin: Access-Control-Allow-Methods = %q, want empty", method, got)
		}
	}
}

// --- Downstream chain still runs (CORS is not an authorization boundary) ---

func TestCORSMiddleware_NoOriginReadStillReachesDownstreamAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cfg := &config.Config{
		Server: config.ServerConfig{Env: "production"},
		CORS:   config.CORSConfig{AllowedOrigins: []string{"https://hishumi.com"}},
	}

	downstreamRan := false
	r := gin.New()
	r.Use(CORSMiddleware(cfg))
	r.Use(func(c *gin.Context) {
		downstreamRan = true
		c.Next()
	})
	r.GET("/protected", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	w := doCORS(r, http.MethodGet, "/protected", "")
	if w.Code != http.StatusOK || !downstreamRan {
		t.Fatalf("downstream chain must still run for no-Origin reads: status=%d ran=%v", w.Code, downstreamRan)
	}
}

// TestCORSMiddleware_NoOriginMutationStillReachesDownstreamAuth proves a
// no-Origin POST is admitted by CORS and then governed by the route's auth
// middleware: with no valid credential it is rejected by auth (401), NOT by CORS
// (403). This is the negative proof that dropping Origin grants no access.
func TestCORSMiddleware_NoOriginMutationStillReachesDownstreamAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cfg := &config.Config{
		Server: config.ServerConfig{Env: "production"},
		CORS:   config.CORSConfig{AllowedOrigins: []string{"https://hishumi.com"}},
	}

	authRan := false
	r := gin.New()
	r.Use(CORSMiddleware(cfg))
	// Stand-in for the protected-route auth middleware: rejects without a bearer token.
	r.Use(func(c *gin.Context) {
		authRan = true
		if c.GetHeader("Authorization") == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.Next()
	})
	r.POST("/protected", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	w := doCORS(r, http.MethodPost, "/protected", "")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (downstream auth decides, CORS must not block)", w.Code)
	}
	if !authRan {
		t.Fatal("downstream auth middleware must run for a no-Origin mutation")
	}
}

// TestCORSMiddleware_WebhookRoute_NoOriginPostReachesVerification proves the
// payment webhook path is not blocked by CORS and that its existing signature
// verification still runs — CORS introduces no bypass. This is an ordering proof,
// not an end-to-end Midtrans delivery test.
func TestCORSMiddleware_WebhookRoute_NoOriginPostReachesVerification(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cfg := &config.Config{
		Server: config.ServerConfig{Env: "production"},
		CORS:   config.CORSConfig{AllowedOrigins: []string{"https://hishumi.com"}},
	}

	verificationRan := false
	r := gin.New()
	r.Use(CORSMiddleware(cfg))
	// Stand-in for the webhook's signature-verification step.
	r.Use(func(c *gin.Context) {
		verificationRan = true
		if c.GetHeader("X-Webhook-Signature") == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid signature"})
			return
		}
		c.Next()
	})
	r.POST("/webhooks/payment/midtrans", func(c *gin.Context) { c.String(http.StatusOK, "received") })

	// No Origin and no signature: CORS must NOT block; verification must reject.
	w := doCORS(r, http.MethodPost, "/webhooks/payment/midtrans", "")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 from webhook verification (not 403 from CORS)", w.Code)
	}
	if !verificationRan {
		t.Fatal("webhook signature verification must run; CORS must not bypass it")
	}
}

// --- Non-production environments are unchanged ---

func TestCORSMiddleware_Development_AllowsAnyOrigin(t *testing.T) {
	r := newCORSTestRouter("development", []string{"http://localhost:3000"})
	w := doCORS(r, http.MethodGet, "/probe", "https://anything.example")

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (dev fallback)", w.Code)
	}
	// Dev fallback echoes the request origin (never "*": a wildcard is
	// ignored by browsers when Allow-Credentials is true, which would
	// silently break credentialed dev clients).
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "https://anything.example" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want echoed request origin in development", got)
	}
}

func TestCORSMiddleware_Development_AllowsNoOriginRead(t *testing.T) {
	r := newCORSTestRouter("development", []string{"http://localhost:3000"})
	w := doCORS(r, http.MethodGet, "/probe", "")

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

func TestCORSMiddleware_Development_AdmitsNoOriginMutation(t *testing.T) {
	r := newCORSTestRouter("development", []string{"http://localhost:3000"})
	w := doCORS(r, http.MethodPost, "/probe", "")

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (non-browser mutation admitted in development)", w.Code)
	}
}

func TestCORSMiddleware_Staging_DoesNotEnforceAllowlist(t *testing.T) {
	// Only production enforces the origin allowlist; staging keeps the existing
	// permissive behavior for browser origins. This pins that Scope B is bounded.
	r := newCORSTestRouter("staging", []string{"https://hishumi.com"})
	w := doCORS(r, http.MethodGet, "/probe", "https://other.example")

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (allowlist enforced only in production)", w.Code)
	}
}

func TestCORSMiddleware_Staging_AdmitsNoOriginMutation(t *testing.T) {
	r := newCORSTestRouter("staging", []string{"https://hishumi.com"})
	w := doCORS(r, http.MethodPost, "/probe", "")

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (non-browser mutation admitted in staging)", w.Code)
	}
}
