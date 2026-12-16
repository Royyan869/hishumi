package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/platform/capability"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

// recoverTestAuditLogger is a no-op audit logger for handler validation tests.
type recoverTestAuditLogger struct{}

func (recoverTestAuditLogger) Log(context.Context, uuid.UUID, string, string, uuid.UUID, map[string]interface{}) error {
	return nil
}

func (recoverTestAuditLogger) LogSafe(context.Context, uuid.UUID, string, string, uuid.UUID, map[string]interface{}) {
}

func (recoverTestAuditLogger) LogTx(context.Context, db.Tx, uuid.UUID, string, string, uuid.UUID, map[string]interface{}) error {
	return nil
}

var _ audit.AdminAuditLogger = recoverTestAuditLogger{}

// newRecoverTestHandler builds a handler with no service wired. Only the paths
// that return before delegating to the service are exercised here.
func newRecoverTestHandler() *AdminPayoutHandler {
	return NewAdminPayoutHandler(nil, nil, recoverTestAuditLogger{}, zap.NewNop(), nil)
}

func injectRecoverActor(c *gin.Context, id uuid.UUID, caps []string) {
	actor := &capabilityEntity.Actor{ID: id, Role: "admin", Capabilities: caps}
	ctx := capability.WithActor(c.Request.Context(), actor)
	c.Request = c.Request.WithContext(ctx)
	c.Set("user_id", id)
	c.Set("user_id", id)
}

func postRecover(h *AdminPayoutHandler, withActor bool, body map[string]interface{}) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	if withActor {
		router.Use(func(c *gin.Context) {
			injectRecoverActor(c, uuid.New(), []string{"finance.withdraw.review"})
			c.Next()
		})
	}
	router.POST("/admin/payouts/withdrawals/:id/recover", h.RecoverWithdrawal)

	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost,
		"/admin/payouts/withdrawals/"+uuid.New().String()+"/recover", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestRecoverWithdrawal_NoActor_Unauthorized(t *testing.T) {
	w := postRecover(newRecoverTestHandler(), false, map[string]interface{}{
		"action": "retry",
		"reason": "operator requeue",
	})
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestRecoverWithdrawal_WithoutCapability_Forbidden(t *testing.T) {
	h := newRecoverTestHandler()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		injectRecoverActor(c, uuid.New(), []string{"finance.withdraw.read"})
		c.Next()
	})
	router.POST("/admin/payouts/withdrawals/:id/recover", h.RecoverWithdrawal)

	raw, _ := json.Marshal(map[string]interface{}{"action": "retry", "reason": "operator requeue"})
	req, _ := http.NewRequest(http.MethodPost,
		"/admin/payouts/withdrawals/"+uuid.New().String()+"/recover", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestRecoverWithdrawal_InvalidAction_BadRequest(t *testing.T) {
	w := postRecover(newRecoverTestHandler(), true, map[string]interface{}{
		"action": "explode",
		"reason": "nonsense action",
	})
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRecoverWithdrawal_MissingReason_BadRequest(t *testing.T) {
	w := postRecover(newRecoverTestHandler(), true, map[string]interface{}{
		"action": "refund",
	})
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// TestRecoverWithdrawal_VerifyProvider_NotConfigured_ServiceUnavailable proves
// the provider-verified recovery action fails closed when no submission
// resolver is wired. It also proves `verify_provider` is accepted by request
// validation (otherwise it would be a 400).
func TestRecoverWithdrawal_VerifyProvider_NotConfigured_ServiceUnavailable(t *testing.T) {
	w := postRecover(newRecoverTestHandler(), true, map[string]interface{}{
		"action": "verify_provider",
		"reason": "ambiguous submission review",
	})
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
}
