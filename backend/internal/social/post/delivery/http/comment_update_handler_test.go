package http

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/social/post/entity"
	"go.uber.org/zap"
)

// TestClassifyCommentUpdateError locks the update error → HTTP status contract.
// Classification is by error IDENTITY (typed errors via errors.As, sentinels
// via errors.Is); it must survive %w wrapping at any depth and must NEVER
// depend on the error text.
func TestClassifyCommentUpdateError(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{
			name:       "invalid_empty_direct",
			err:        &entity.ErrInvalidComment{Reason: "body cannot be empty"},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid_too_long_wrapped",
			err:        fmt.Errorf("update comment failed: %w", &entity.ErrInvalidComment{Reason: "body too long"}),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid_caller",
			err:        fmt.Errorf("validate: %w", auth.ErrInvalidCaller),
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "owner_required_wrapped",
			err:        fmt.Errorf("only the author may edit: %w", auth.ErrOwnerRequired),
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "not_found_wrapped",
			err:        fmt.Errorf("get comment failed: %w", entity.ErrCommentNotFound),
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "unknown_infrastructure",
			err:        errors.New("connection reset by peer"),
			wantStatus: http.StatusInternalServerError,
		},
		{
			// Regression guard: the old handler matched this exact literal, a
			// string the service no longer returns. It must NOT be classified
			// specially — text matching is dead.
			name:       "legacy_text_is_not_special",
			err:        errors.New("only comment author can edit comment"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, message := classifyCommentUpdateError(tc.err)
			if status != tc.wantStatus {
				t.Fatalf("status = %d, want %d (message=%q)", status, tc.wantStatus, message)
			}
			if message == "" {
				t.Fatal("a client-safe message must always be returned")
			}
		})
	}
}

func newUpdateTestContext(
	commentID string,
	userID *uuid.UUID,
	body string,
) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(
		http.MethodPut,
		"/comments/"+commentID,
		strings.NewReader(body),
	)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: commentID}}
	if userID != nil {
		c.Set("user_id", *userID)
	}
	return c, w
}

// These exercise the request-shape guards that run before the transaction, so
// they need neither a database nor a wired CommentService.

func TestUpdateComment_InvalidCommentID_400(t *testing.T) {
	handler := &CommentHandler{log: zap.NewNop()}
	uid := uuid.New()
	c, w := newUpdateTestContext("not-a-uuid", &uid, `{"body":"hello"}`)

	handler.UpdateComment(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid comment id must be 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestUpdateComment_MissingUserID_401(t *testing.T) {
	handler := &CommentHandler{log: zap.NewNop()}
	c, w := newUpdateTestContext(uuid.NewString(), nil, `{"body":"hello"}`)

	handler.UpdateComment(c)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("missing auth identity must be 401, got %d: %s", w.Code, w.Body.String())
	}
}

func TestUpdateComment_MissingBody_400(t *testing.T) {
	handler := &CommentHandler{log: zap.NewNop()}
	uid := uuid.New()
	c, w := newUpdateTestContext(uuid.NewString(), &uid, `{}`)

	handler.UpdateComment(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing required body must be 400, got %d: %s", w.Code, w.Body.String())
	}
}
