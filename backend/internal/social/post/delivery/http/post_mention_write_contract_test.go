package http

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestCreatePostBinderUsesCanonicalMentionOccurrenceContract(t *testing.T) {
	t.Parallel()

	makeContext := func(body string) *gin.Context {
		t.Helper()

		w := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(w)
		ctx.Request = httptest.NewRequest(http.MethodPost, "/api/v1/posts", strings.NewReader(body))
		ctx.Request.Header.Set("Content-Type", "application/json")
		return ctx
	}

	t.Run("accepts canonical occurrence payload", func(t *testing.T) {
		t.Parallel()

		userID := uuid.New()
		ctx := makeContext(`{
			"caption":"hello @user",
			"visibility":"public",
			"mentions":[
				{"user_id":"` + userID.String() + `","start_offset":6,"end_offset":11}
			]
		}`)

		var req CreatePostRequest
		if err := bindStrictPostJSON(ctx, &req); err != nil {
			t.Fatalf("expected canonical mention payload to bind: %v", err)
		}
		if len(req.Mentions) != 1 {
			t.Fatalf("expected one mention occurrence, got %d", len(req.Mentions))
		}
		if req.Mentions[0].UserID != userID || req.Mentions[0].StartOffset != 6 || req.Mentions[0].EndOffset != 11 {
			t.Fatalf("unexpected mention occurrence: %+v", req.Mentions[0])
		}
	})

	t.Run("rejects legacy mentioned_user_ids contract", func(t *testing.T) {
		t.Parallel()

		ctx := makeContext(`{
			"caption":"hello",
			"visibility":"public",
			"mentioned_user_ids":["` + uuid.NewString() + `"]
		}`)

		var req CreatePostRequest
		err := bindStrictPostJSON(ctx, &req)
		if err == nil {
			t.Fatal("expected legacy mentioned_user_ids to be rejected")
		}
		if !strings.Contains(err.Error(), "unknown field") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestPostCreationUsesCanonicalMentionAuthorityOnly(t *testing.T) {
	t.Parallel()

	serviceSrc, err := os.ReadFile(filepath.Join("..", "..", "application", "post_service.go"))
	if err != nil {
		t.Fatalf("read post_service.go: %v", err)
	}
	if strings.Contains(string(serviceSrc), "InsertMentionedUsers") {
		t.Fatal("Post creation still calls the legacy InsertMentionedUsers write path")
	}

	handlerSrc, err := os.ReadFile("post_handler.go")
	if err != nil {
		t.Fatalf("read post_handler.go: %v", err)
	}
	if strings.Contains(string(handlerSrc), "MentionedUserIDs   []string") {
		t.Fatal("Post creation request contract still exposes legacy mentioned_user_ids")
	}
}

func TestPostReadPathUsesCanonicalMentionOccurrencesOnly(t *testing.T) {
	t.Parallel()

	for _, path := range []string{
		"post_handler.go",
		filepath.Join("..", "..", "application", "post_service.go"),
		filepath.Join("..", "..", "infrastructure", "repository", "post_repository_impl.go"),
	} {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if strings.Contains(string(src), "post_mentioned_users") {
			t.Fatalf("%s still depends on the legacy post_mentioned_users read path", path)
		}
		if strings.Contains(string(src), "GetMentionedUserIDs") {
			t.Fatalf("%s still exposes the legacy GetMentionedUserIDs read path", path)
		}
	}

	handlerSrc, err := os.ReadFile("post_handler.go")
	if err != nil {
		t.Fatalf("read post_handler.go: %v", err)
	}
	if strings.Contains(string(handlerSrc), "MentionedUserIDs") {
		t.Fatal("Post response still exposes the legacy mentioned_user_ids field")
	}
	if !strings.Contains(string(handlerSrc), "loadMentionOccurrenceViews") {
		t.Fatal("Post Detail/list response does not hydrate canonical mention occurrences")
	}
}
