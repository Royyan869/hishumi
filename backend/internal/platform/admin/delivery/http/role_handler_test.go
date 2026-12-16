package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/middleware"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
)

type fakeRoleSetter struct {
	calls    int
	callerID uuid.UUID
	targetID uuid.UUID
	role     string
	err      error
}

func (f *fakeRoleSetter) SetRole(_ context.Context, callerID, userID uuid.UUID, role string) error {
	f.calls++
	f.callerID = callerID
	f.targetID = userID
	f.role = role
	return f.err
}

type roleTestResponse struct {
	Success bool `json:"success"`
	Data    struct {
		UserID  string `json:"user_id"`
		Role    string `json:"role"`
		Message string `json:"message"`
	} `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type roleTestRequest struct {
	actor     *capabilityEntity.Actor
	userID    *uuid.UUID
	targetID  uuid.UUID
	role      string
	rawBody   *string
	omitActor bool
}

func newRoleTestContext(t *testing.T, req roleTestRequest) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()

	if req.role == "" && req.rawBody == nil {
		req.role = "admin"
	}
	body := `{"role":"` + req.role + `"}`
	if req.rawBody != nil {
		body = *req.rawBody
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(
		http.MethodPut,
		"/api/v1/admin/users/"+req.targetID.String()+"/role",
		nil,
	)
	if !req.omitActor && req.actor != nil {
		c.Request = c.Request.WithContext(middleware.WithActor(context.Background(), req.actor))
	}
	if req.userID != nil {
		c.Set("user_id", *req.userID)
	}
	c.Params = gin.Params{{Key: "id", Value: req.targetID.String()}}
	c.Request.Body = io.NopCloser(strings.NewReader(body))
	return c, w
}

func decodeRoleTestResponse(t *testing.T, w *httptest.ResponseRecorder) roleTestResponse {
	t.Helper()

	var resp roleTestResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v; body=%s", err, w.Body.String())
	}
	return resp
}

func adminActorWithRoleCapability(userID uuid.UUID) *capabilityEntity.Actor {
	return &capabilityEntity.Actor{
		ID:           userID,
		Role:         capabilityEntity.AdminRole,
		Capabilities: []string{"governance.role.assign"},
	}
}

func assertRoleErrorResponse(t *testing.T, w *httptest.ResponseRecorder, status int, code, message string) {
	t.Helper()

	if w.Code != status {
		t.Fatalf("status=%d want %d, body=%s", w.Code, status, w.Body.String())
	}
	resp := decodeRoleTestResponse(t, w)
	if resp.Success {
		t.Fatalf("success=true want false, body=%s", w.Body.String())
	}
	if resp.Error == nil {
		t.Fatalf("error payload missing, body=%s", w.Body.String())
	}
	if resp.Error.Code != code {
		t.Fatalf("error.code=%q want %q", resp.Error.Code, code)
	}
	if resp.Error.Message != message {
		t.Fatalf("error.message=%q want %q", resp.Error.Message, message)
	}
}

func TestRoleHandler_SetRole_ValidRoleChange(t *testing.T) {
	callerID := uuid.New()
	targetID := uuid.New()
	setter := &fakeRoleSetter{}
	handler := NewRoleHandler(setter, nil)

	c, w := newRoleTestContext(t, roleTestRequest{
		actor:    adminActorWithRoleCapability(callerID),
		userID:   &callerID,
		targetID: targetID,
		role:     capabilityEntity.AdminRole,
	})

	handler.SetRole(c)

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want 200, body=%s", w.Code, w.Body.String())
	}
	resp := decodeRoleTestResponse(t, w)
	if !resp.Success {
		t.Fatalf("success=false, body=%s", w.Body.String())
	}
	if resp.Data.UserID != targetID.String() {
		t.Fatalf("data.user_id=%q want %q", resp.Data.UserID, targetID.String())
	}
	if resp.Data.Role != capabilityEntity.AdminRole {
		t.Fatalf("data.role=%q want %q", resp.Data.Role, capabilityEntity.AdminRole)
	}
	if resp.Data.Message != "User role updated to admin" {
		t.Fatalf("data.message=%q want %q", resp.Data.Message, "User role updated to admin")
	}
	if setter.calls != 1 {
		t.Fatalf("SetRole calls=%d want 1", setter.calls)
	}
	if setter.callerID != callerID || setter.targetID != targetID || setter.role != capabilityEntity.AdminRole {
		t.Fatalf("SetRole args=(%s,%s,%q) want (%s,%s,%q)",
			setter.callerID, setter.targetID, setter.role, callerID, targetID, capabilityEntity.AdminRole)
	}
}

func TestRoleHandler_SetRole_InvalidRoleRejectedWithStableBadRequest(t *testing.T) {
	handler := NewRoleHandler(&auth.RoleCheckerDB{}, nil)

	for _, role := range []string{"seller", "superadmin"} {
		t.Run(role, func(t *testing.T) {
			callerID := uuid.New()
			targetID := uuid.New()
			c, w := newRoleTestContext(t, roleTestRequest{
				actor:    adminActorWithRoleCapability(callerID),
				userID:   &callerID,
				targetID: targetID,
				role:     role,
			})

			handler.SetRole(c)

			assertRoleErrorResponse(t, w, http.StatusBadRequest, "BAD_REQUEST", "Invalid role: "+role)
		})
	}
}

func TestRoleHandler_SetRole_SelfEscalationForbidden(t *testing.T) {
	adminID := uuid.New()
	handler := NewRoleHandler(&auth.RoleCheckerDB{}, nil)

	c, w := newRoleTestContext(t, roleTestRequest{
		actor:    adminActorWithRoleCapability(adminID),
		userID:   &adminID,
		targetID: adminID,
		role:     capabilityEntity.AdminRole,
	})

	handler.SetRole(c)

	assertRoleErrorResponse(t, w, http.StatusForbidden, "FORBIDDEN", "Cannot assign elevated role to yourself")
}

func TestRoleHandler_SetRole_CapabilityDenied(t *testing.T) {
	adminID := uuid.New()
	targetID := uuid.New()
	setter := &fakeRoleSetter{}
	handler := NewRoleHandler(setter, nil)
	actor := &capabilityEntity.Actor{
		ID:           adminID,
		Role:         capabilityEntity.AdminRole,
		Capabilities: []string{"governance.capability.assign"},
	}

	c, w := newRoleTestContext(t, roleTestRequest{
		actor:    actor,
		userID:   &adminID,
		targetID: targetID,
		role:     capabilityEntity.AdminRole,
	})

	handler.SetRole(c)

	assertRoleErrorResponse(t, w, http.StatusForbidden, "FORBIDDEN", "Insufficient permissions: governance.role.assign required")
	if setter.calls != 0 {
		t.Fatalf("SetRole calls=%d want 0", setter.calls)
	}
}

func TestRoleHandler_SetRole_MissingActor(t *testing.T) {
	callerID := uuid.New()
	targetID := uuid.New()
	setter := &fakeRoleSetter{}
	handler := NewRoleHandler(setter, nil)

	c, w := newRoleTestContext(t, roleTestRequest{
		userID:    &callerID,
		targetID:  targetID,
		role:      capabilityEntity.AdminRole,
		omitActor: true,
	})

	handler.SetRole(c)

	assertRoleErrorResponse(t, w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
	if setter.calls != 0 {
		t.Fatalf("SetRole calls=%d want 0", setter.calls)
	}
}

func TestRoleHandler_SetRole_MissingIdentity(t *testing.T) {
	callerID := uuid.New()
	targetID := uuid.New()
	setter := &fakeRoleSetter{}
	handler := NewRoleHandler(setter, nil)

	c, w := newRoleTestContext(t, roleTestRequest{
		actor:    adminActorWithRoleCapability(callerID),
		targetID: targetID,
		role:     capabilityEntity.AdminRole,
	})

	handler.SetRole(c)

	assertRoleErrorResponse(t, w, http.StatusUnauthorized, "UNAUTHORIZED", "User not authenticated")
	if setter.calls != 0 {
		t.Fatalf("SetRole calls=%d want 0", setter.calls)
	}
}

func TestRoleHandler_SetRole_MutationFailureMappedToInternalServerError(t *testing.T) {
	callerID := uuid.New()
	targetID := uuid.New()
	mutationErr := errors.New("database unavailable")
	setter := &fakeRoleSetter{err: mutationErr}
	handler := NewRoleHandler(setter, nil)

	c, w := newRoleTestContext(t, roleTestRequest{
		actor:    adminActorWithRoleCapability(callerID),
		userID:   &callerID,
		targetID: targetID,
		role:     "user",
	})

	handler.SetRole(c)

	assertRoleErrorResponse(t, w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "Failed to update user role")
	if setter.calls != 1 {
		t.Fatalf("SetRole calls=%d want 1", setter.calls)
	}
}
