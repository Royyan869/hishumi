package main

import (
	"os"
	"strings"
	"testing"
)

// TestChatUnreadSummaryRoute_RegisteredWithCanonicalHandler asserts the chat
// badge projection is registered on the canonical chat namespace and bound to
// the canonical summary handler — not to the room-list handler.
func TestChatUnreadSummaryRoute_RegisteredWithCanonicalHandler(t *testing.T) {
	src, err := os.ReadFile("routes_core.go")
	if err != nil {
		t.Fatalf("read routes_core.go: %v", err)
	}

	code := string(src)

	if !strings.Contains(code, `chatRoutes.GET("/unread-summary", deps.ChatHandler.GetUnreadSummary)`) {
		t.Fatal("regression: GET /chat/unread-summary must be registered with ChatHandler.GetUnreadSummary")
	}

	// Negative proof: the badge must never be a client fold of one room page,
	// so this route must not be an alias for the room-list handler.
	if strings.Contains(code, `chatRoutes.GET("/unread-summary", deps.ChatHandler.ListRooms)`) {
		t.Fatal("unread-summary must not be bound to the room-list handler")
	}
}
