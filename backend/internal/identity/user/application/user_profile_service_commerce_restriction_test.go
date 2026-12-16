package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	userEntity "github.com/hishumi/backend/internal/identity/user/domain/entity"
	"github.com/hishumi/backend/pkg/db"
)

// selfRestrictionRepoStub records which user the projection asked about and
// which read variant the service used.
type selfRestrictionRepoStub struct {
	restriction   *commercegov.Restriction
	err           error
	gotUserID     uuid.UUID
	calls         int
	nonLockingHit int
	lockingHit    int
}

func (s *selfRestrictionRepoStub) InsertViolation(context.Context, db.Tx, *commercegov.Violation) error {
	return nil
}

func (s *selfRestrictionRepoStub) GetRestriction(_ context.Context, _ db.Tx, userID uuid.UUID) (*commercegov.Restriction, error) {
	s.calls++
	s.gotUserID = userID
	s.nonLockingHit++
	return s.restriction, s.err
}

func (s *selfRestrictionRepoStub) GetRestrictionForUpdate(_ context.Context, _ db.Tx, userID uuid.UUID) (*commercegov.Restriction, error) {
	s.calls++
	s.gotUserID = userID
	s.lockingHit++
	return s.restriction, s.err
}

func (s *selfRestrictionRepoStub) UpsertRestriction(context.Context, db.Tx, *commercegov.Restriction) error {
	return nil
}

// countingDB proves the restriction read is a SEPARATE transaction from the
// auth-critical profile snapshot.
type countingDB struct {
	fakeDB
	calls int
}

func (d *countingDB) WithTx(ctx context.Context, fn func(tx db.Tx) error) error {
	d.calls++
	return d.fakeDB.WithTx(ctx, fn)
}

// failingProfileUserRepo fails the main profile read; the restriction read
// must never be attempted in that case.
type failingProfileUserRepo struct {
	userProfileRepository
}

func (failingProfileUserRepo) GetMyProfile(context.Context, db.Tx, uuid.UUID) (*userEntity.MyProfileResponse, error) {
	return nil, errors.New("profile read failed")
}

func newSelfProfileServiceWithDB(repo commercegov.Repository, database userProfileDB) (*UserProfileService, uuid.UUID) {
	userID := uuid.New()
	email := "self@example.com"
	username := "selfuser"
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	profile := &userEntity.MyProfileResponse{
		User: &userEntity.User{
			ID:            userID,
			Email:         &email,
			AccountStatus: "active",
			CreatedAt:     now,
			UpdatedAt:     now,
		},
		Profile: &userEntity.UserProfile{
			ID:       uuid.New(),
			UserID:   userID,
			Username: &username,
		},
		Roles: []string{"user"},
	}

	svc := NewUserProfileService(
		&profileMediaUserRepo{myProfile: profile},
		&profileMediaSellerRepo{},
		&profileMediaSubRepo{},
		nil,
		nil,
		database,
	)
	if repo != nil {
		svc.SetCommerceGovRepository(repo)
	}
	return svc, userID
}

func newSelfProfileServiceForRestriction(repo commercegov.Repository) (*UserProfileService, uuid.UUID) {
	return newSelfProfileServiceWithDB(repo, &fakeDB{})
}

func TestGetMyProfile_ActiveRestriction_ProjectsActiveStatus(t *testing.T) {
	until := time.Now().Add(72 * time.Hour)
	repo := &selfRestrictionRepoStub{}
	svc, userID := newSelfProfileServiceForRestriction(repo)
	repo.restriction = &commercegov.Restriction{UserID: userID, RestrictedUntil: until}

	resp, err := svc.GetMyProfile(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetMyProfile error: %v", err)
	}
	if resp.User.CommerceRestriction == nil {
		t.Fatal("active restriction must be projected")
	}
	if resp.User.CommerceRestriction.Status != "active" {
		t.Fatalf("status=%q, want active", resp.User.CommerceRestriction.Status)
	}
	if resp.User.CommerceRestriction.RestrictedUntil == nil ||
		!resp.User.CommerceRestriction.RestrictedUntil.Equal(until) {
		t.Fatalf("deadline=%v, want %v", resp.User.CommerceRestriction.RestrictedUntil, until)
	}
	if repo.gotUserID != userID || repo.calls != 1 {
		t.Fatalf("restriction must be read for the authenticated user only: got=%v calls=%d", repo.gotUserID, repo.calls)
	}
	if repo.nonLockingHit != 1 || repo.lockingHit != 0 {
		t.Fatalf("profile read must be non-locking: nonLocking=%d locking=%d", repo.nonLockingHit, repo.lockingHit)
	}
}

func TestGetMyProfile_ExpiredRestriction_ProjectsInactiveWithHistoricalDeadline(t *testing.T) {
	until := time.Now().Add(-time.Hour)
	repo := &selfRestrictionRepoStub{}
	svc, userID := newSelfProfileServiceForRestriction(repo)
	repo.restriction = &commercegov.Restriction{UserID: userID, RestrictedUntil: until}

	resp, err := svc.GetMyProfile(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetMyProfile error: %v", err)
	}
	if resp.User.CommerceRestriction == nil {
		t.Fatal("an existing (expired) row must still be projected")
	}
	if resp.User.CommerceRestriction.Status != "inactive" {
		t.Fatalf("status=%q, want inactive", resp.User.CommerceRestriction.Status)
	}
	if resp.User.CommerceRestriction.RestrictedUntil == nil ||
		!resp.User.CommerceRestriction.RestrictedUntil.Equal(until) {
		t.Fatalf("historical deadline lost: got=%v want=%v", resp.User.CommerceRestriction.RestrictedUntil, until)
	}
}

func TestGetMyProfile_NoRestrictionRow_OmitsObject(t *testing.T) {
	repo := &selfRestrictionRepoStub{}
	svc, userID := newSelfProfileServiceForRestriction(repo)

	resp, err := svc.GetMyProfile(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetMyProfile error: %v", err)
	}
	if resp.User.CommerceRestriction != nil {
		t.Fatalf("no row must omit commerce_restriction: %+v", resp.User.CommerceRestriction)
	}
}

// A restriction read failure must NOT fail the profile and must NOT be
// projected as inactive. It becomes an explicit "unknown".
func TestGetMyProfile_RestrictionReadFailure_ProjectsUnknownWithoutFailingProfile(t *testing.T) {
	repo := &selfRestrictionRepoStub{err: errors.New("connection reset")}
	svc, userID := newSelfProfileServiceForRestriction(repo)

	resp, err := svc.GetMyProfile(context.Background(), userID)
	if err != nil {
		t.Fatalf("restriction failure must not fail the profile: %v", err)
	}
	if resp == nil || resp.User.CommerceRestriction == nil {
		t.Fatal("unknown status must still be projected")
	}
	if resp.User.CommerceRestriction.Status != "unknown" {
		t.Fatalf("status=%q, want unknown", resp.User.CommerceRestriction.Status)
	}
	if resp.User.CommerceRestriction.RestrictedUntil != nil {
		t.Fatalf("unknown must not claim a deadline: %v", resp.User.CommerceRestriction.RestrictedUntil)
	}
}

// The isolated read is a SECOND transaction; the first (profile) transaction
// still commits and its response is returned.
func TestGetMyProfile_RestrictionReadFailure_IsIsolatedFromProfileTransaction(t *testing.T) {
	repo := &selfRestrictionRepoStub{err: errors.New("restriction table unavailable")}
	database := &countingDB{}
	svc, userID := newSelfProfileServiceWithDB(repo, database)

	resp, err := svc.GetMyProfile(context.Background(), userID)
	if err != nil {
		t.Fatalf("profile must survive an isolated restriction failure: %v", err)
	}
	if resp == nil || resp.User.CommerceRestriction == nil || resp.User.CommerceRestriction.Status != "unknown" {
		t.Fatalf("expected unknown restriction, got %+v", resp)
	}
	if database.calls != 2 {
		t.Fatalf("WithTx calls=%d, want 2 (profile + isolated restriction read)", database.calls)
	}
}

// A main-profile failure keeps the previous behavior and never attempts the
// supplemental restriction read.
func TestGetMyProfile_MainProfileFailure_StillReturnsErrorWithoutRestrictionRead(t *testing.T) {
	repo := &selfRestrictionRepoStub{}
	database := &countingDB{}
	svc := NewUserProfileService(
		failingProfileUserRepo{},
		&profileMediaSellerRepo{},
		&profileMediaSubRepo{},
		nil,
		nil,
		database,
	)
	svc.SetCommerceGovRepository(repo)

	resp, err := svc.GetMyProfile(context.Background(), uuid.New())
	if err == nil {
		t.Fatal("a main profile failure must still fail the request")
	}
	if !strings.Contains(err.Error(), "failed to get my profile") {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp != nil {
		t.Fatalf("no partial response on main-profile failure: %+v", resp)
	}
	if database.calls != 1 {
		t.Fatalf("WithTx calls=%d, want 1 (restriction read must not run)", database.calls)
	}
	if repo.calls != 0 {
		t.Fatalf("restriction read calls=%d, want 0", repo.calls)
	}
}

// When the authority is not wired (tests/hosts), the field is simply absent —
// the pre-Stage-3B contract. Production wiring always provides the repository.
func TestGetMyProfile_RestrictionNotWired_OmitsObject(t *testing.T) {
	svc, userID := newSelfProfileServiceForRestriction(nil)

	resp, err := svc.GetMyProfile(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetMyProfile error: %v", err)
	}
	if resp.User.CommerceRestriction != nil {
		t.Fatalf("unwired authority must omit commerce_restriction: %+v", resp.User.CommerceRestriction)
	}
}
