package commercegov

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
)

// statusRepoStub proves WHICH read a caller performs: the profile projection
// must use the non-locking GetRestriction, while enforcement keeps
// GetRestrictionForUpdate.
type statusRepoStub struct {
	restriction   *Restriction
	err           error
	nonLockingHit int
	lockingHit    int
}

func (s *statusRepoStub) InsertViolation(context.Context, db.Tx, *Violation) error { return nil }

func (s *statusRepoStub) GetRestriction(context.Context, db.Tx, uuid.UUID) (*Restriction, error) {
	s.nonLockingHit++
	return s.restriction, s.err
}

func (s *statusRepoStub) GetRestrictionForUpdate(context.Context, db.Tx, uuid.UUID) (*Restriction, error) {
	s.lockingHit++
	return s.restriction, s.err
}

func (s *statusRepoStub) UpsertRestriction(context.Context, db.Tx, *Restriction) error { return nil }

func TestRestrictionIsActiveAt(t *testing.T) {
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		r    *Restriction
		want bool
	}{
		{name: "nil restriction is never active", r: nil, want: false},
		{name: "future deadline is active", r: &Restriction{RestrictedUntil: now.Add(time.Hour)}, want: true},
		{name: "past deadline is inactive even though the row exists", r: &Restriction{RestrictedUntil: now.Add(-time.Hour)}, want: false},
		{name: "deadline equal to now is not active", r: &Restriction{RestrictedUntil: now}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.IsActiveAt(now); got != tt.want {
				t.Fatalf("IsActiveAt=%v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetRestrictionStatus_ActiveRow_UsesNonLockingRead(t *testing.T) {
	userID := uuid.New()
	until := time.Now().Add(48 * time.Hour)
	repo := &statusRepoStub{restriction: &Restriction{UserID: userID, RestrictedUntil: until}}

	got, active, err := GetRestrictionStatus(context.Background(), stubTx{}, repo, userID)
	if err != nil {
		t.Fatalf("GetRestrictionStatus error: %v", err)
	}
	if !active {
		t.Fatal("active row must report active=true")
	}
	if got == nil || !got.RestrictedUntil.Equal(until) {
		t.Fatalf("restriction row not returned: %+v", got)
	}
	if repo.nonLockingHit != 1 || repo.lockingHit != 0 {
		t.Fatalf("read must be non-locking: nonLocking=%d locking=%d", repo.nonLockingHit, repo.lockingHit)
	}
}

func TestGetRestrictionStatus_ExpiredRow_StillReturnsHistoricalDeadline(t *testing.T) {
	userID := uuid.New()
	until := time.Now().Add(-time.Hour)
	repo := &statusRepoStub{restriction: &Restriction{UserID: userID, RestrictedUntil: until}}

	got, active, err := GetRestrictionStatus(context.Background(), stubTx{}, repo, userID)
	if err != nil {
		t.Fatalf("GetRestrictionStatus error: %v", err)
	}
	if active {
		t.Fatal("expired row must report active=false")
	}
	if got == nil || !got.RestrictedUntil.Equal(until) {
		t.Fatalf("historical deadline must remain available: %+v", got)
	}
}

func TestGetRestrictionStatus_NoRow_ReturnsNil(t *testing.T) {
	repo := &statusRepoStub{}

	got, active, err := GetRestrictionStatus(context.Background(), stubTx{}, repo, uuid.New())
	if err != nil {
		t.Fatalf("GetRestrictionStatus error: %v", err)
	}
	if got != nil || active {
		t.Fatalf("no row must be (nil,false): got=%+v active=%v", got, active)
	}
}

func TestGetRestrictionStatus_ReadFailureIsError(t *testing.T) {
	wantErr := errors.New("connection reset")
	repo := &statusRepoStub{err: wantErr}

	got, active, err := GetRestrictionStatus(context.Background(), stubTx{}, repo, uuid.New())
	if !errors.Is(err, wantErr) {
		t.Fatalf("err=%v, want %v", err, wantErr)
	}
	if got != nil || active {
		t.Fatalf("a failed read must not fabricate a status: got=%+v active=%v", got, active)
	}
}

func TestGetRestrictionStatus_NilRepository(t *testing.T) {
	_, _, err := GetRestrictionStatus(context.Background(), stubTx{}, nil, uuid.New())
	if !errors.Is(err, ErrRepositoryNotConfigured) {
		t.Fatalf("err=%v, want ErrRepositoryNotConfigured", err)
	}
}

// Enforcement must keep taking the locking read (TOCTOU safety); only the
// profile projection is non-locking.
func TestIsUserRestricted_UsesLockingRead(t *testing.T) {
	userID := uuid.New()
	repo := &statusRepoStub{restriction: &Restriction{UserID: userID, RestrictedUntil: time.Now().Add(time.Hour)}}

	restricted, _, err := IsUserRestricted(context.Background(), stubTx{}, repo, userID)
	if err != nil {
		t.Fatalf("IsUserRestricted error: %v", err)
	}
	if !restricted {
		t.Fatal("expected restricted")
	}
	if repo.lockingHit != 1 || repo.nonLockingHit != 0 {
		t.Fatalf("enforcement must use FOR UPDATE read: locking=%d nonLocking=%d", repo.lockingHit, repo.nonLockingHit)
	}
}
