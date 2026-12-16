package policy

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// stubStatusChecker implements AccountStatusChecker for filter tests.
type stubStatusChecker struct {
	status string
	err    error
}

func (s *stubStatusChecker) GetStatus(_ context.Context, _ uuid.UUID) (string, error) {
	return s.status, s.err
}

// --- Active ---

func TestShouldDeliver_Active_CommerceCritical_AllowsAll(t *testing.T) {
	f := NewAccountStatusFilter(&stubStatusChecker{status: "active"})
	d, err := f.ShouldDeliver(context.Background(), uuid.New(), CommerceCritical, "order.completed")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !d.AllowDB {
		t.Error("AllowDB = false, want true for active user")
	}
}

// --- Suspended ---

func TestShouldDeliver_Suspended_CommerceCritical_AllowsDB(t *testing.T) {
	f := NewAccountStatusFilter(&stubStatusChecker{status: "suspended"})
	d, err := f.ShouldDeliver(context.Background(), uuid.New(), CommerceCritical, "order.completed")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !d.AllowDB {
		t.Error("AllowDB = false, want true for suspended+CommerceCritical")
	}
}

func TestShouldDeliver_Suspended_Social_BlocksAll(t *testing.T) {
	f := NewAccountStatusFilter(&stubStatusChecker{status: "suspended"})
	d, err := f.ShouldDeliver(context.Background(), uuid.New(), Social, "post.liked")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.AllowDB || d.AllowPush {
		t.Errorf("AllowDB=%v AllowPush=%v, want both false for suspended+Social", d.AllowDB, d.AllowPush)
	}
}

// --- Banned ---

func TestShouldDeliver_Banned_CommerceCritical_AllowsDB(t *testing.T) {
	f := NewAccountStatusFilter(&stubStatusChecker{status: "banned"})
	d, err := f.ShouldDeliver(context.Background(), uuid.New(), CommerceCritical, "withdrawal.completed")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !d.AllowDB {
		t.Error("AllowDB = false, want true for banned+CommerceCritical")
	}
}

func TestShouldDeliver_Banned_Marketing_BlocksAll(t *testing.T) {
	f := NewAccountStatusFilter(&stubStatusChecker{status: "banned"})
	d, err := f.ShouldDeliver(context.Background(), uuid.New(), Marketing, "promo.offer")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.AllowDB || d.AllowPush {
		t.Errorf("AllowDB=%v AllowPush=%v, want both false for banned+Marketing", d.AllowDB, d.AllowPush)
	}
}

// --- Removed (soft-deleted) — L-8 regression lock ---

func TestShouldDeliver_Removed_CommerceCritical_BlocksAll(t *testing.T) {
	f := NewAccountStatusFilter(&stubStatusChecker{status: "removed"})
	d, err := f.ShouldDeliver(context.Background(), uuid.New(), CommerceCritical, "order.completed")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.AllowDB || d.AllowPush {
		t.Errorf("AllowDB=%v AllowPush=%v, want both false for removed+CommerceCritical", d.AllowDB, d.AllowPush)
	}
	if d.Reason != "deleted_user" {
		t.Errorf("Reason = %q, want %q", d.Reason, "deleted_user")
	}
}

func TestShouldDeliver_Removed_Social_BlocksAll(t *testing.T) {
	f := NewAccountStatusFilter(&stubStatusChecker{status: "removed"})
	d, err := f.ShouldDeliver(context.Background(), uuid.New(), Social, "post.liked")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.AllowDB || d.AllowPush {
		t.Errorf("AllowDB=%v AllowPush=%v, want both false for removed+Social", d.AllowDB, d.AllowPush)
	}
}

func TestShouldDeliver_Removed_Moderation_BlocksAll(t *testing.T) {
	f := NewAccountStatusFilter(&stubStatusChecker{status: "removed"})
	d, err := f.ShouldDeliver(context.Background(), uuid.New(), Moderation, "moderation.banned")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.AllowDB || d.AllowPush {
		t.Errorf("AllowDB=%v AllowPush=%v, want both false for removed+Moderation", d.AllowDB, d.AllowPush)
	}
}

// --- Error path ---

func TestShouldDeliver_StatusError_PropagatesError(t *testing.T) {
	f := NewAccountStatusFilter(&stubStatusChecker{err: context.DeadlineExceeded})
	_, err := f.ShouldDeliver(context.Background(), uuid.New(), CommerceCritical, "order.completed")
	if err == nil {
		t.Fatal("expected lookup error to propagate, got nil (must retry via outbox)")
	}
}
