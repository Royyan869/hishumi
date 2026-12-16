package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hishumi/backend/internal/platform/capability"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
)

// Canonical rule: seller acceptance is ALWAYS a full refund. A Product-Only
// (or any legacy partial) acceptance is impossible at the HTTP boundary and
// is rejected before reaching the service.
func TestSellerRespond_RejectsProductPriceAcceptance(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, body := range []string{
		`{"decision":"accepted","refund_type":"product_price_refund"}`,
		`{"decision":"accepted","refund_type":"refund_partial","amount":50000}`,
	} {
		router := gin.New()
		router.POST("/seller", func(c *gin.Context) {
			c.Set("user_id", uuid.New())
			c.Next()
		}, (&Handler{}).SellerRespond)
		req := httptest.NewRequest(http.MethodPost, "/seller", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s: status=%d, want 400", body, rec.Code)
		}
	}
}

// Canonical rule: a seller rejection requires a reason. The boundary rejects
// a reason-less rejection before reaching the service.
func TestSellerRespond_RejectsRejectionWithoutReason(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, body := range []string{
		`{"decision":"rejected"}`,
		`{"decision":"rejected","notes":""}`,
	} {
		router := gin.New()
		router.POST("/seller", func(c *gin.Context) {
			c.Set("user_id", uuid.New())
			c.Next()
		}, (&Handler{}).SellerRespond)
		req := httptest.NewRequest(http.MethodPost, "/seller", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s: status=%d, want 400", body, rec.Code)
		}
	}
}

// Canonical rule: a buyer submission requires at least one evidence media
// item. The boundary rejects an evidence-less submission before reaching
// the service.
func TestCreate_RejectsSubmissionWithoutEvidence(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, body := range []string{
		`{"reason_code":"item_damaged"}`,
		`{"reason_code":"item_damaged","evidence_urls":[]}`,
	} {
		router := gin.New()
		router.POST("/create/:id", func(c *gin.Context) {
			c.Set("user_id", uuid.New())
			c.Next()
		}, (&Handler{}).Create)
		req := httptest.NewRequest(http.MethodPost, "/create/"+uuid.NewString(), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", uuid.NewString())
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %s: status=%d, want 400", body, rec.Code)
		}
	}
}

func TestAdminDecide_RejectsLegacyPartialDecision(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/admin", func(c *gin.Context) {
		c.Set("user_id", uuid.New())
		actor := &capabilityEntity.Actor{
			ID:           uuid.New(),
			Role:         "admin",
			Capabilities: []string{"finance.resolution.manage"},
		}
		c.Request = c.Request.WithContext(capability.WithActor(c.Request.Context(), actor))
		c.Next()
	}, (&AdminHandler{}).Decide)
	req := httptest.NewRequest(http.MethodPost, "/admin",
		strings.NewReader(`{"decision":"refund_partial","amount":50000}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
}

// The handler is the second enforcement layer: without the route middleware,
// an actor lacking finance.resolution.manage must still be rejected before any
// service is touched (nil service here proves the guard precedes the call).
func TestAdminHandlers_EnforceDisputeCapabilityWithoutMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	incapable := &capabilityEntity.Actor{
		ID:           uuid.New(),
		Role:         "admin",
		Capabilities: []string{"governance.alert.read"},
	}

	cases := []struct {
		name   string
		actor  *capabilityEntity.Actor
		method string
		path   string
		body   string
		want   int
	}{
		{"decide without actor is unauthorized", nil, http.MethodPost, "/decision/" + uuid.NewString(), `{"decision":"release"}`, http.StatusUnauthorized},
		{"decide without capability is forbidden", incapable, http.MethodPost, "/decision/" + uuid.NewString(), `{"decision":"release"}`, http.StatusForbidden},
		{"retry without actor is unauthorized", nil, http.MethodPost, "/retry/" + uuid.NewString(), ``, http.StatusUnauthorized},
		{"retry without capability is forbidden", incapable, http.MethodPost, "/retry/" + uuid.NewString(), ``, http.StatusForbidden},
		// The capable-actor success path is proven at the service boundary
		// (resolution_service_authorization_integration_test.go) and at the
		// route contract (admin_resolution_route_contract_test.go); with a nil
		// service here the guard passing would only prove a nil dereference.
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.POST("/decision/:id", func(c *gin.Context) {
				c.Set("user_id", uuid.New())
				if tc.actor != nil {
					c.Request = c.Request.WithContext(capability.WithActor(c.Request.Context(), tc.actor))
				}
				c.Next()
			}, (&AdminHandler{}).Decide)
			router.POST("/retry/:id", func(c *gin.Context) {
				c.Set("user_id", uuid.New())
				if tc.actor != nil {
					c.Request = c.Request.WithContext(capability.WithActor(c.Request.Context(), tc.actor))
				}
				c.Next()
			}, (&AdminHandler{}).RetrySettlement)

			var reader *strings.Reader
			if tc.body == "" {
				reader = strings.NewReader("")
			} else {
				reader = strings.NewReader(tc.body)
			}
			req := httptest.NewRequest(tc.method, tc.path, reader)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("status=%d, want %d (body=%s)", rec.Code, tc.want, rec.Body.String())
			}
			if tc.want == http.StatusForbidden && !contains(rec.Body.String(), "finance.resolution.manage") {
				t.Fatalf("body=%q, want finance.resolution.manage denial", rec.Body.String())
			}
		})
	}
}
