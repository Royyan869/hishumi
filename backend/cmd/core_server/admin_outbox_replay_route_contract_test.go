package main

import (
	"os"
	"strings"
	"testing"
)

// TestAdminOutboxReplayRoutes_UseDedicatedCapability pins the Step 7F operator
// boundary: both dead-letter read and replay are gated by the dedicated
// governance.outbox.replay capability, never by dashboard visibility.
func TestAdminOutboxReplayRoutes_UseDedicatedCapability(t *testing.T) {
	src, err := os.ReadFile("routes_core.go")
	if err != nil {
		t.Fatalf("read routes_core.go: %v", err)
	}
	code := string(src)

	getIdx := strings.Index(code, `adminRoutes.GET("/outbox/dead-letters",`)
	if getIdx < 0 {
		t.Fatal("MISSING: GET /admin/outbox/dead-letters route")
	}
	getBlock := code[getIdx : getIdx+400]
	if !strings.Contains(getBlock, `middleware.RequireCapability("governance.outbox.replay")`) {
		t.Fatal("GET /admin/outbox/dead-letters must require governance.outbox.replay")
	}
	if !strings.Contains(getBlock, "deps.AdminHandler.GetOutboxDeadLetters") {
		t.Fatal("GET /admin/outbox/dead-letters must route to AdminHandler.GetOutboxDeadLetters")
	}

	postIdx := strings.Index(code, `adminRoutes.POST("/outbox/dead-letters/:id/replay",`)
	if postIdx < 0 {
		t.Fatal("MISSING: POST /admin/outbox/dead-letters/:id/replay route")
	}
	postBlock := code[postIdx : postIdx+400]
	if !strings.Contains(postBlock, `middleware.RequireCapability("governance.outbox.replay")`) {
		t.Fatal("POST /admin/outbox/dead-letters/:id/replay must require governance.outbox.replay")
	}
	if !strings.Contains(postBlock, "deps.AdminHandler.ReplayOutboxDeadLetter") {
		t.Fatal("POST /admin/outbox/dead-letters/:id/replay must route to AdminHandler.ReplayOutboxDeadLetter")
	}
}
