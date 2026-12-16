package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	authentity "github.com/hishumi/backend/internal/identity/auth/entity"
	authrepo "github.com/hishumi/backend/internal/identity/auth/infrastructure/repository"
)

type recordedEviction struct {
	userID     uuid.UUID
	sessionIDs []uuid.UUID
	familyIDs  []uuid.UUID
	users      []uuid.UUID
}

type fakeSessionEvictor struct {
	events []recordedEviction
}

func (f *fakeSessionEvictor) EvictSession(userID, sessionID uuid.UUID) {
	f.events = append(f.events, recordedEviction{userID: userID, sessionIDs: []uuid.UUID{sessionID}})
}

func (f *fakeSessionEvictor) EvictFamily(userID, familyID uuid.UUID) {
	f.events = append(f.events, recordedEviction{userID: userID, familyIDs: []uuid.UUID{familyID}})
}

func (f *fakeSessionEvictor) EvictUser(userID uuid.UUID) {
	f.events = append(f.events, recordedEviction{userID: userID, users: []uuid.UUID{userID}})
}

func TestLogoutCurrentSession_EvictsRevokedFamilyAndSession(t *testing.T) {
	svc, _, repo, _, _, tokenService := newLogoutCoordinatorHarness(t)
	evictor := &fakeSessionEvictor{}
	svc.SetSessionEvictor(evictor)

	userID := uuid.New()
	pair := mintLogoutPair(t, tokenService, userID, nil)
	session := newStoredSession(t, userID, pair, authentity.RefreshSessionStatusActive)
	repo.seed(authrepo.HashRefreshToken(pair.RefreshToken), session)

	if err := svc.LogoutCurrentSession(context.Background(), userID, LogoutCurrentSessionRequest{
		RefreshToken: pair.RefreshToken,
	}); err != nil {
		t.Fatalf("LogoutCurrentSession: %v", err)
	}

	if len(evictor.events) != 2 {
		t.Fatalf("eviction calls = %d, want family + session", len(evictor.events))
	}
	if evictor.events[0].userID != userID || len(evictor.events[0].familyIDs) != 1 || evictor.events[0].familyIDs[0] != session.FamilyID {
		t.Fatalf("first eviction must be the revoked family: %+v", evictor.events[0])
	}
	if evictor.events[1].userID != userID || len(evictor.events[1].sessionIDs) != 1 || evictor.events[1].sessionIDs[0] != session.ID {
		t.Fatalf("second eviction must be the revoked session: %+v", evictor.events[1])
	}
}

func TestLogoutAllSessions_EvictsEveryConnectionForTheUser(t *testing.T) {
	svc, _, repo, _, _, tokenService := newLogoutCoordinatorHarness(t)
	evictor := &fakeSessionEvictor{}
	svc.SetSessionEvictor(evictor)

	userID := uuid.New()
	otherUser := uuid.New()
	pairA := mintLogoutPair(t, tokenService, userID, nil)
	pairB := mintLogoutPair(t, tokenService, userID, nil)
	pairOther := mintLogoutPair(t, tokenService, otherUser, nil)
	repo.seed(authrepo.HashRefreshToken(pairA.RefreshToken), newStoredSession(t, userID, pairA, authentity.RefreshSessionStatusActive))
	repo.seed(authrepo.HashRefreshToken(pairB.RefreshToken), newStoredSession(t, userID, pairB, authentity.RefreshSessionStatusActive))
	repo.seed(authrepo.HashRefreshToken(pairOther.RefreshToken), newStoredSession(t, otherUser, pairOther, authentity.RefreshSessionStatusActive))

	deactivate := false
	if _, err := svc.LogoutAllSessions(context.Background(), userID, LogoutAllSessionsRequest{
		DeactivateFCMTokens: &deactivate,
	}); err != nil {
		t.Fatalf("LogoutAllSessions: %v", err)
	}

	if len(evictor.events) != 1 {
		t.Fatalf("eviction calls = %d, want one user eviction", len(evictor.events))
	}
	got := evictor.events[0]
	if got.userID != userID || len(got.users) != 1 || got.users[0] != userID {
		t.Fatalf("logout-all must evict every connection for %s: %+v", userID, got)
	}
}

func TestRevokeSessionFamily_EvictsOnlyThatFamily(t *testing.T) {
	svc, _, repo, _, _, tokenService := newLogoutCoordinatorHarness(t)
	evictor := &fakeSessionEvictor{}
	svc.SetSessionEvictor(evictor)

	userID := uuid.New()
	otherUser := uuid.New()
	family := uuid.New()
	otherFamily := uuid.New()
	pairA := mintLogoutPair(t, tokenService, userID, &family)
	pairB := mintLogoutPair(t, tokenService, userID, &otherFamily)
	pairOther := mintLogoutPair(t, tokenService, otherUser, &otherFamily)
	repo.seed(authrepo.HashRefreshToken(pairA.RefreshToken), newStoredSession(t, userID, pairA, authentity.RefreshSessionStatusActive))
	repo.seed(authrepo.HashRefreshToken(pairB.RefreshToken), newStoredSession(t, userID, pairB, authentity.RefreshSessionStatusActive))
	repo.seed(authrepo.HashRefreshToken(pairOther.RefreshToken), newStoredSession(t, otherUser, pairOther, authentity.RefreshSessionStatusActive))

	if _, err := svc.RevokeSessionFamily(context.Background(), userID, family); err != nil {
		t.Fatalf("RevokeSessionFamily: %v", err)
	}

	if len(evictor.events) != 1 {
		t.Fatalf("eviction calls = %d, want one family eviction", len(evictor.events))
	}
	got := evictor.events[0]
	if got.userID != userID || len(got.familyIDs) != 1 || got.familyIDs[0] != family {
		t.Fatalf("targeted revoke must evict exactly the requested family: %+v", got)
	}
}
