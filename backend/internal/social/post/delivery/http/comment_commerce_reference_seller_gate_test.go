package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type commentSellerGateRoleChecker struct {
	capability bool
	err        error
}

func (commentSellerGateRoleChecker) IsAdmin(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}

func (r commentSellerGateRoleChecker) HasActiveSellerCapability(context.Context, uuid.UUID) (bool, error) {
	return r.capability, r.err
}

func (commentSellerGateRoleChecker) IsSeller(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}

func newSellerGateContext(body string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/posts/"+uuid.NewString()+"/comments/reference", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("Idempotency-Key", "seller-gate-key")
	c.Params = gin.Params{{Key: "id", Value: uuid.NewString()}}
	c.Set("user_id", uuid.New())
	return c, w
}

func responseErrorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response: %v (body=%s)", err, w.Body.String())
	}
	if env.Error == nil {
		t.Fatalf("missing error envelope: %s", w.Body.String())
	}
	return env.Error.Code
}

// The seller-capability gate runs before any DB access, so this unit test can
// prove the endpoint maps a non-seller to the canonical 403 (not 500).
func TestCreateCommerceReferenceComment_NonSellerDeniedWith403(t *testing.T) {
	handler := &CommentHandler{
		roleChecker: commentSellerGateRoleChecker{capability: false},
		log:         zap.NewNop(),
	}
	c, w := newSellerGateContext(`{"resource_reference":{"resource_type":"for_sale","resource_id":"` + uuid.NewString() + `"}}`)

	handler.CreateCommerceReferenceComment(c)

	if w.Code != http.StatusForbidden {
		t.Fatalf("non-seller status = %d, want 403; body=%s", w.Code, w.Body.String())
	}
	if code := responseErrorCode(t, w); code != "MARKET_AUTHORITY_REQUIRED" {
		t.Fatalf("error code = %q, want MARKET_AUTHORITY_REQUIRED", code)
	}
}

func TestCreateCommerceReferenceComment_CapabilityCheckFailureIs500(t *testing.T) {
	handler := &CommentHandler{
		roleChecker: commentSellerGateRoleChecker{err: errors.New("db down")},
		log:         zap.NewNop(),
	}
	c, w := newSellerGateContext(`{"resource_reference":{"resource_type":"for_sale","resource_id":"` + uuid.NewString() + `"}}`)

	handler.CreateCommerceReferenceComment(c)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("capability-check failure status = %d, want 500; body=%s", w.Code, w.Body.String())
	}
}

func TestCreateCommerceReferenceComment_MissingCapabilityCheckerFailsClosed(t *testing.T) {
	handler := &CommentHandler{log: zap.NewNop()}
	c, w := newSellerGateContext(`{"resource_reference":{"resource_type":"for_sale","resource_id":"` + uuid.NewString() + `"}}`)

	handler.CreateCommerceReferenceComment(c)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("missing checker status = %d, want 500 (fail closed); body=%s", w.Code, w.Body.String())
	}
}
