package dto

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// The self envelope carries the restriction; the public profile contract must
// never carry it. These are wire-level assertions (JSON keys), not just field
// existence, so a future field added to the public DTO is caught.
func TestUserResponse_ProjectsActiveRestrictionSelfOnly(t *testing.T) {
	until := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	resp := UserResponse{
		User: UserDTO{
			ID: uuid.New(),
			CommerceRestriction: &CommerceRestrictionDTO{
				Status:          CommerceRestrictionStatusActive,
				RestrictedUntil: &until,
			},
		},
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded struct {
		User struct {
			CommerceRestriction *struct {
				Status          string     `json:"status"`
				RestrictedUntil *time.Time `json:"restricted_until"`
			} `json:"commerce_restriction"`
		} `json:"user"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.User.CommerceRestriction == nil {
		t.Fatalf("self response must carry commerce_restriction: %s", raw)
	}
	if decoded.User.CommerceRestriction.Status != "active" {
		t.Fatalf("status=%q, want active: %s", decoded.User.CommerceRestriction.Status, raw)
	}
	if decoded.User.CommerceRestriction.RestrictedUntil == nil ||
		!decoded.User.CommerceRestriction.RestrictedUntil.Equal(until) {
		t.Fatalf("restricted_until=%v, want %v", decoded.User.CommerceRestriction.RestrictedUntil, until)
	}
}

func TestUserResponse_ProjectsInactiveWithHistoricalDeadline(t *testing.T) {
	until := time.Date(2026, 1, 15, 8, 0, 0, 0, time.UTC)
	resp := UserResponse{
		User: UserDTO{
			ID: uuid.New(),
			CommerceRestriction: &CommerceRestrictionDTO{
				Status:          CommerceRestrictionStatusInactive,
				RestrictedUntil: &until,
			},
		},
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded struct {
		User struct {
			CommerceRestriction *struct {
				Status          string     `json:"status"`
				RestrictedUntil *time.Time `json:"restricted_until"`
			} `json:"commerce_restriction"`
		} `json:"user"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.User.CommerceRestriction == nil {
		t.Fatalf("inactive row must still be projected: %s", raw)
	}
	if decoded.User.CommerceRestriction.Status != "inactive" {
		t.Fatalf("status=%q, want inactive: %s", decoded.User.CommerceRestriction.Status, raw)
	}
	if decoded.User.CommerceRestriction.RestrictedUntil == nil ||
		!decoded.User.CommerceRestriction.RestrictedUntil.Equal(until) {
		t.Fatalf("historical deadline lost: %v", decoded.User.CommerceRestriction.RestrictedUntil)
	}
}

// Unknown is neither "active" nor "inactive" and must not claim a deadline.
func TestUserResponse_UnknownStatusOmitsDeadline(t *testing.T) {
	resp := UserResponse{
		User: UserDTO{
			ID: uuid.New(),
			CommerceRestriction: &CommerceRestrictionDTO{
				Status: CommerceRestrictionStatusUnknown,
			},
		},
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"status":"unknown"`) {
		t.Fatalf("unknown status missing: %s", raw)
	}
	if strings.Contains(string(raw), "restricted_until") {
		t.Fatalf("unknown status must not claim a deadline: %s", raw)
	}
}

func TestUserResponse_NoRowSerializesAsExplicitNull(t *testing.T) {
	raw, err := json.Marshal(UserResponse{User: UserDTO{ID: uuid.New()}})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded struct {
		User struct {
			CommerceRestriction json.RawMessage `json:"commerce_restriction"`
		} `json:"user"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if string(decoded.User.CommerceRestriction) != "null" {
		t.Fatalf("absent restriction must serialize as null, got %s: %s",
			decoded.User.CommerceRestriction, raw)
	}
}

func TestPublicUserResponse_NeverCarriesCommerceRestriction(t *testing.T) {
	raw, err := json.Marshal(PublicUserResponse{
		UserID:   uuid.New(),
		Username: "alice",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), "commerce_restriction") {
		t.Fatalf("public profile must never expose commerce_restriction: %s", raw)
	}
}
