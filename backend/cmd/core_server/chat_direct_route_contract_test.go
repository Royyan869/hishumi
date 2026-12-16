package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestChatDirectRoutes_Registered pins the direct-conversation lifecycle
// route table:
//   - GET  /chat/direct/:user_id            → read-only room resolution
//     (opening a conversation never persists anything)
//   - POST /chat/direct/:user_id/messages   → atomic first-message path
//     (the ONLY way a chat opened by user id becomes persistent)
func TestChatDirectRoutes_Registered(t *testing.T) {
	src, err := os.ReadFile("routes_core.go")
	if err != nil {
		t.Fatalf("read routes_core.go: %v", err)
	}

	code := string(src)

	if !strings.Contains(code, `chatRoutes.GET("/direct/:user_id", deps.ChatHandler.GetDirectRoom)`) {
		t.Fatal("regression: read-only GET /chat/direct/:user_id must be registered")
	}
	if !strings.Contains(code, `chatRoutes.POST("/direct/:user_id/messages", middleware.RequireActiveAccount(db.Pgx()), deps.ChatHandler.SendDirectMessage)`) {
		t.Fatal("regression: atomic POST /chat/direct/:user_id/messages must be registered behind RequireActiveAccount")
	}
}

// TestChatDirectRoutes_MethodSiblingsResolve proves gin dispatches the three
// /chat/direct/* siblings to their own handlers: GET resolution, explicit
// get-or-create POST, and atomic first-message POST must never shadow each
// other (gin panics at boot on an unresolved conflict).
func TestChatDirectRoutes_MethodSiblingsResolve(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var getSeen, postRoomSeen, postMessagesSeen string

	router := gin.New()
	router.GET("/api/v1/chat/direct/:user_id", func(c *gin.Context) {
		getSeen = c.Param("user_id")
		c.Status(http.StatusOK)
	})
	router.POST("/api/v1/chat/direct/:user_id", func(c *gin.Context) {
		postRoomSeen = c.Param("user_id")
		c.Status(http.StatusOK)
	})
	router.POST("/api/v1/chat/direct/:user_id/messages", func(c *gin.Context) {
		postMessagesSeen = c.Param("user_id")
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/direct/user-1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK || getSeen != "user-1" {
		t.Fatalf("GET direct: status=%d user_id=%q (want 200/\"user-1\")", w.Code, getSeen)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/chat/direct/user-1", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK || postRoomSeen != "user-1" {
		t.Fatalf("POST direct: status=%d user_id=%q (want 200/\"user-1\")", w.Code, postRoomSeen)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/chat/direct/user-1/messages", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK || postMessagesSeen != "user-1" {
		t.Fatalf("POST direct messages: status=%d user_id=%q (want 200/\"user-1\")", w.Code, postMessagesSeen)
	}

	if getSeen == "" || postRoomSeen == "" || postMessagesSeen == "" {
		t.Fatal("one of the direct siblings did not dispatch")
	}
}
