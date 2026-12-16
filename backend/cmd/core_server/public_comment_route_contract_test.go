package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	contentHTTP "github.com/hishumi/backend/internal/social/post/delivery/http"
)

// S3 — public comment read route contract.
//
// The comment LIST is a public read: it must be registered in the anonymous
// browse group (v1Browse) and no longer in the authenticated v1 group, while
// every comment MUTATION stays in the authenticated group.

func TestPublicCommentList_RegisteredInAnonymousBrowseGroup(t *testing.T) {
	src, err := os.ReadFile("routes_core.go")
	if err != nil {
		t.Fatalf("read routes_core.go: %v", err)
	}
	code := string(src)

	const publicRegistration = `v1Browse.GET("/posts/:id/comments", deps.CommentHandler.ListComments)`
	if !strings.Contains(code, publicRegistration) {
		t.Fatalf("regression: public comment list must be registered in the anonymous browse group:\n  %s", publicRegistration)
	}

	// Negative contract: the auth-gated read must NOT remain (one read authority).
	if strings.Contains(code, `contentRoutes.GET("/:id/comments"`) {
		t.Fatal("the comment list must not also be registered in the authenticated group (duplicate read authority)")
	}
}

func TestCommentMutations_RemainRegisteredInAuthenticatedGroup(t *testing.T) {
	src, err := os.ReadFile("routes_core.go")
	if err != nil {
		t.Fatalf("read routes_core.go: %v", err)
	}
	code := string(src)

	for _, registration := range []string{
		`contentRoutes.POST("/:id/comments", middleware.RequireActiveAccount(db.Pgx()), deps.CommentHandler.CreateComment)`,
		`contentRoutes.POST("/:id/comments/reference", middleware.RequireActiveAccount(db.Pgx()), deps.CommentHandler.CreateCommerceReferenceComment)`,
		`v1.DELETE("/comments/:id", middleware.RequireActiveAccount(db.Pgx()), deps.CommentHandler.DeleteComment)`,
		`v1.PUT("/comments/:id", middleware.RequireActiveAccount(db.Pgx()), deps.CommentHandler.UpdateComment)`,
	} {
		if !strings.Contains(code, registration) {
			t.Fatalf("comment mutation must stay authenticated and registered:\n  %s", registration)
		}
	}
}

// The public GET route must not have opened the write surface: creating a
// comment without an authenticated user is rejected before any service call.
func TestCreateComment_WithoutAuthenticatedUser_Rejected(t *testing.T) {
	gin.SetMode(gin.TestMode)

	handler := contentHTTP.NewCommentHandler(nil, nil)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(
		http.MethodPost,
		"/api/v1/posts/"+uuid.NewString()+"/comments",
		strings.NewReader(`{"body":"x"}`),
	)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("Idempotency-Key", uuid.NewString())
	c.Params = gin.Params{{Key: "id", Value: uuid.NewString()}}
	// No userID in context — anonymous caller.

	handler.CreateComment(c)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous comment create status=%d, want 401 (body=%s)", w.Code, w.Body.String())
	}
}
