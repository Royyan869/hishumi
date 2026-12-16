package entity

import (
	"testing"

	"github.com/google/uuid"
)

// GEO-2.2A F2: the deferred terminal outcome must be valid, terminal, and
// never reprocessable. Pure entity tests — no DB.
func TestEnforcementStatus_DeferredIsValid(t *testing.T) {
	if !EnforcementStatusDeferred.IsValid() {
		t.Fatal("deferred must be a valid enforcement status")
	}
	for _, s := range []EnforcementStatus{
		EnforcementStatusPending,
		EnforcementStatusProcessing,
		EnforcementStatusSucceeded,
		EnforcementStatusFailed,
		EnforcementStatusDeferred,
	} {
		if !s.IsValid() {
			t.Fatalf("%q must be valid", s)
		}
	}
	if EnforcementStatus("bogus").IsValid() {
		t.Fatal("unknown status must be invalid")
	}
}

func TestEnforcement_IsTerminal_IncludesDeferred(t *testing.T) {
	for _, s := range []EnforcementStatus{
		EnforcementStatusSucceeded,
		EnforcementStatusFailed,
		EnforcementStatusDeferred,
	} {
		e := &Enforcement{ID: uuid.New(), Status: s}
		if !e.IsTerminal() {
			t.Fatalf("%q must be terminal", s)
		}
	}
	for _, s := range []EnforcementStatus{
		EnforcementStatusPending,
		EnforcementStatusProcessing,
	} {
		e := &Enforcement{ID: uuid.New(), Status: s}
		if e.IsTerminal() {
			t.Fatalf("%q must not be terminal", s)
		}
	}
}

func TestEnforcement_CanProcess_ExcludesDeferred(t *testing.T) {
	for _, s := range []EnforcementStatus{
		EnforcementStatusPending,
		EnforcementStatusFailed,
	} {
		e := &Enforcement{ID: uuid.New(), Status: s}
		if !e.CanProcess() {
			t.Fatalf("%q must be processable", s)
		}
	}
	for _, s := range []EnforcementStatus{
		EnforcementStatusProcessing,
		EnforcementStatusSucceeded,
		EnforcementStatusDeferred,
	} {
		e := &Enforcement{ID: uuid.New(), Status: s}
		if e.CanProcess() {
			t.Fatalf("%q must not be processable", s)
		}
	}
}
