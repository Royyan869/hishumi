package audit

import (
	"testing"

	"github.com/google/uuid"
)

func TestAuditEntryValidation(t *testing.T) {
	actor := uuid.New()
	target := uuid.New()

	valid := func() Entry {
		return AdminEntry(actor, "user_suspended", "user", target, map[string]any{
			"reason": "policy",
			"count":  2,
		})
	}

	t.Run("valid admin entry normalizes", func(t *testing.T) {
		entry, metadata, err := validateEntry(valid())
		if err != nil {
			t.Fatalf("validate: %v", err)
		}
		if entry.ID == uuid.Nil || len(metadata) == 0 {
			t.Fatal("expected generated ID and metadata JSON")
		}
		if entry.ActorType != ActorTypeAdmin {
			t.Fatalf("actor type = %q", entry.ActorType)
		}
	})

	t.Run("system caller is recorded not skipped", func(t *testing.T) {
		e := AdminEntry(SystemCallerID, "role_changed", "user", target, nil)
		if e.ActorType != ActorTypeSystem || e.ActorRef != "system" || e.ActorID == nil {
			t.Fatalf("system caller must be recorded as system actor: %+v", e)
		}
	})

	cases := []struct {
		name string
		edit func(*Entry)
	}{
		{"invalid actor type", func(e *Entry) { e.ActorType = "api" }},
		{"admin without actor id", func(e *Entry) { e.ActorType = ActorTypeAdmin; e.ActorID = nil; e.ActorRef = "admin" }},
		{"missing actor identity", func(e *Entry) { e.ActorType = ActorTypeSystem; e.ActorID = nil; e.ActorRef = "" }},
		{"nil actor id", func(e *Entry) { id := uuid.Nil; e.ActorID = &id }},
		{"missing action", func(e *Entry) { e.Action = "" }},
		{"invalid action chars", func(e *Entry) { e.Action = "bad action!" }},
		{"missing target type", func(e *Entry) { e.TargetType = "" }},
		{"reason with password", func(e *Entry) { e.Reason = "password=hunter2" }},
		{"reason with token", func(e *Entry) { e.Reason = "Bearer abcdefghijklmnop" }},
		{"reason with NIK", func(e *Entry) { e.Reason = "NIK 1234567890123456" }},
		{"metadata password field", func(e *Entry) { e.Metadata = map[string]any{"password": "x"} }},
		{"metadata token field", func(e *Entry) { e.Metadata = map[string]any{"refresh_token": "x"} }},
		{"metadata nik field", func(e *Entry) { e.Metadata = map[string]any{"nik": "x"} }},
		{"metadata bank account field", func(e *Entry) { e.Metadata = map[string]any{"account_number": "1234567890"} }},
		{"metadata full bank value", func(e *Entry) { e.Metadata = map[string]any{"note": "1234567890123456"} }},
		{"metadata unserializable", func(e *Entry) { e.Metadata = map[string]any{"ch": make(chan int)} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := valid()
			tc.edit(&e)
			if _, _, err := validateEntry(e); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}

	t.Run("reference IDs and safe totals allowed", func(t *testing.T) {
		e := valid()
		e.Metadata = map[string]any{
			"bank_account_id": uuid.NewString(),
			"verification_id": uuid.NewString(),
			"amount":          1500000,
			"shipping_total":  10000,
		}
		if _, _, err := validateEntry(e); err != nil {
			t.Fatalf("safe metadata rejected: %v", err)
		}
	})
}
