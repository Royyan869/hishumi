package worker

// Startup contract for notification recipient-policy dependencies.
//
// blockChecker, accountStatusChecker, and mutePolicy are REQUIRED in
// production: a nil dependency silently disables its filter. These tests
// prove actual behavior (validation outcomes), plus pin the production
// wiring order: setup → install → ValidatePolicyFilters → worker startup.

import (
	"os"
	"strings"
	"testing"

	"github.com/hishumi/backend/internal/interaction/notification/policy"
	"go.uber.org/zap/zaptest"
)

// fullyWiredPolicyHandler builds a handler the way production does:
// non-nil block checker, account status checker, and mute policy.
func fullyWiredPolicyHandler(t *testing.T) *NotificationEventHandler {
	t.Helper()
	h := NewNotificationEventHandler(
		&mockDBForNotification{},
		&mockBlockCheckerForNotification{},
		nil,
		nil,
		&mockAccountStatusControlled{},
		zaptest.NewLogger(t),
	)
	h.SetMutePolicy(policy.NewMutePolicy(&mockMuteCheckerChat{}))
	return h
}

// All three dependencies present → validation succeeds.
func TestPolicyFilters_AllWired_ValidateSucceeds(t *testing.T) {
	if err := fullyWiredPolicyHandler(t).ValidatePolicyFilters(); err != nil {
		t.Fatalf("ValidatePolicyFilters with all deps must succeed, got %v", err)
	}
}

// Each missing dependency fails validation with an error naming it.
func TestPolicyFilters_MissingDeps_ValidateFails(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(h *NotificationEventHandler)
		wantErr string
	}{
		{"blockChecker nil", func(h *NotificationEventHandler) { h.policyBlock = nil }, "blockChecker"},
		{"accountStatusChecker nil", func(h *NotificationEventHandler) { h.policyFilter = nil }, "accountStatusChecker"},
		{"mutePolicy nil", func(h *NotificationEventHandler) { h.policyMute = nil }, "mutePolicy"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := fullyWiredPolicyHandler(t)
			tc.mutate(h)
			err := h.ValidatePolicyFilters()
			if err == nil {
				t.Fatalf("ValidatePolicyFilters must fail when %s, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error %q must identify missing dependency %q", err.Error(), tc.wantErr)
			}
		})
	}
}

// Constructor-level proof: omitting a dependency at construction fails
// validation too (derived policy objects are what the worker consults).
func TestPolicyFilters_ConstructorNil_ValidateFails(t *testing.T) {
	newHandler := func(block BlockChecker, status AccountStatusChecker, mute *policy.MutePolicy) *NotificationEventHandler {
		h := NewNotificationEventHandler(
			&mockDBForNotification{}, block, nil, nil, status, zaptest.NewLogger(t),
		)
		h.SetMutePolicy(mute)
		return h
	}
	mute := policy.NewMutePolicy(&mockMuteCheckerChat{})
	if err := newHandler(nil, &mockAccountStatusControlled{}, mute).ValidatePolicyFilters(); err == nil {
		t.Error("nil blockChecker at construction must fail validation")
	}
	if err := newHandler(&mockBlockCheckerForNotification{}, nil, mute).ValidatePolicyFilters(); err == nil {
		t.Error("nil accountStatusChecker at construction must fail validation")
	}
	if err := newHandler(&mockBlockCheckerForNotification{}, &mockAccountStatusControlled{}, nil).ValidatePolicyFilters(); err == nil {
		t.Error("nil mutePolicy at construction must fail validation")
	}
}

// Production wiring installs all three policy dependencies, and the startup
// gate runs after setup but before any worker startup. Pins the invariant
// next to the code it protects (repo precedent: source-ordering assertions).
func TestPolicyFilters_ProductionWiringAndStartupOrder(t *testing.T) {
	source, err := os.ReadFile("../serverboot/dependencies.go")
	if err != nil {
		t.Fatalf("failed to read dependencies.go: %v", err)
	}
	text := strings.ReplaceAll(string(source), "\r\n", "\n")

	setupIdx := strings.Index(text, "SetupNotificationHandlers(db.Pgx(), notifBlockChecker, pushSender, accountStatusChecker, chatMutePolicy)")
	if setupIdx < 0 {
		t.Fatal("production must pass blockChecker, accountStatusChecker, and mutePolicy to SetupNotificationHandlers")
	}
	gateIdx := strings.Index(text, `notifEventHandler.ValidatePolicyFilters()`)
	if gateIdx < 0 {
		t.Fatal("production startup must call ValidatePolicyFilters")
	}
	if gateIdx < setupIdx {
		t.Fatal("ValidatePolicyFilters must run after SetupNotificationHandlers installs the policy dependencies")
	}
	labelIdx := strings.Index(text, `"NOTIFICATION-POLICY-INTEGRITY"`)
	if labelIdx < 0 {
		t.Fatal("startup gate must carry the NOTIFICATION-POLICY-INTEGRITY label")
	}
	if labelIdx < gateIdx {
		t.Fatal("gate label must annotate the ValidatePolicyFilters result")
	}
	startIdx := strings.Index(text, "func StartWorkers(")
	if startIdx < 0 {
		t.Fatal("expected StartWorkers in dependencies.go")
	}
	if !(gateIdx < startIdx) {
		t.Fatal("ValidatePolicyFilters gate must execute before worker startup (StartWorkers)")
	}
}
