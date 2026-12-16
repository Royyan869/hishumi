package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	userApp "github.com/hishumi/backend/internal/identity/user/application"
	userEntity "github.com/hishumi/backend/internal/identity/user/domain/entity"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// handlerRestrictionRepoStub is the canonical commercegov.Repository at the
// handler seam. It records the user id the endpoint asked about.
type handlerRestrictionRepoStub struct {
	restriction *commercegov.Restriction
	err         error
	gotUserID   uuid.UUID
	calls       int
}

func (s *handlerRestrictionRepoStub) InsertViolation(context.Context, db.Tx, *commercegov.Violation) error {
	return nil
}

func (s *handlerRestrictionRepoStub) GetRestriction(_ context.Context, _ db.Tx, userID uuid.UUID) (*commercegov.Restriction, error) {
	s.calls++
	s.gotUserID = userID
	return s.restriction, s.err
}

func (s *handlerRestrictionRepoStub) GetRestrictionForUpdate(_ context.Context, _ db.Tx, userID uuid.UUID) (*commercegov.Restriction, error) {
	s.calls++
	s.gotUserID = userID
	return s.restriction, s.err
}

func (s *handlerRestrictionRepoStub) UpsertRestriction(context.Context, db.Tx, *commercegov.Restriction) error {
	return nil
}

func selfProfileFixture(userID uuid.UUID) *userEntity.MyProfileResponse {
	email := "self@example.com"
	username := "selfuser"
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return &userEntity.MyProfileResponse{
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
}

func newSelfProfileHandler(repo *profileUserRepoStub, restriction commercegov.Repository) *UserHandler {
	svc := userApp.NewUserProfileService(
		repo,
		profileSellerRepoStub{},
		profileSubRepoStub{},
		nil,
		nil,
		&profileDBStub{},
	)
	svc.SetCommerceGovRepository(restriction)
	return NewUserHandler(svc, nil, zap.NewNop())
}

type selfProfileEnvelope struct {
	Success bool `json:"success"`
	Data    struct {
		User struct {
			ID                  string `json:"id"`
			CommerceRestriction *struct {
				Status          string     `json:"status"`
				RestrictedUntil *time.Time `json:"restricted_until"`
			} `json:"commerce_restriction"`
		} `json:"user"`
	} `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func getMyProfile(t *testing.T, h *UserHandler, userID uuid.UUID, query string) (*httptest.ResponseRecorder, selfProfileEnvelope) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/users/me"+query, nil)
	c.Set("user_id", userID)

	h.GetMyProfile(c)

	var env selfProfileEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("response is not JSON: %v (body=%s)", err, w.Body.String())
	}
	return w, env
}

func TestGetMyProfile_ActiveRestriction_ReturnsSelfStatus(t *testing.T) {
	userID := uuid.New()
	until := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	repo := &handlerRestrictionRepoStub{
		restriction: &commercegov.Restriction{UserID: userID, RestrictedUntil: until},
	}
	h := newSelfProfileHandler(&profileUserRepoStub{myProfile: selfProfileFixture(userID)}, repo)

	w, env := getMyProfile(t, h, userID, "")

	if w.Code != http.StatusOK || !env.Success {
		t.Fatalf("status=%d body=%s, want 200 success", w.Code, w.Body.String())
	}
	if env.Data.User.CommerceRestriction == nil {
		t.Fatalf("commerce_restriction missing: %s", w.Body.String())
	}
	if env.Data.User.CommerceRestriction.Status != "active" {
		t.Fatalf("status=%q, want active: %s", env.Data.User.CommerceRestriction.Status, w.Body.String())
	}
	if env.Data.User.CommerceRestriction.RestrictedUntil == nil ||
		!env.Data.User.CommerceRestriction.RestrictedUntil.Equal(until) {
		t.Fatalf("restricted_until=%v, want %v", env.Data.User.CommerceRestriction.RestrictedUntil, until)
	}
}

func TestGetMyProfile_ExpiredRestriction_ReturnsInactiveHistoricalDeadline(t *testing.T) {
	userID := uuid.New()
	until := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	repo := &handlerRestrictionRepoStub{
		restriction: &commercegov.Restriction{UserID: userID, RestrictedUntil: until},
	}
	h := newSelfProfileHandler(&profileUserRepoStub{myProfile: selfProfileFixture(userID)}, repo)

	w, env := getMyProfile(t, h, userID, "")

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", w.Code, w.Body.String())
	}
	if env.Data.User.CommerceRestriction == nil {
		t.Fatalf("expired row must still be projected: %s", w.Body.String())
	}
	if env.Data.User.CommerceRestriction.Status != "inactive" {
		t.Fatalf("status=%q, want inactive: %s", env.Data.User.CommerceRestriction.Status, w.Body.String())
	}
	if env.Data.User.CommerceRestriction.RestrictedUntil == nil ||
		!env.Data.User.CommerceRestriction.RestrictedUntil.Equal(until) {
		t.Fatalf("historical deadline lost: %v", env.Data.User.CommerceRestriction.RestrictedUntil)
	}
}

func TestGetMyProfile_NoRestrictionRow_ReturnsNull(t *testing.T) {
	userID := uuid.New()
	repo := &handlerRestrictionRepoStub{}
	h := newSelfProfileHandler(&profileUserRepoStub{myProfile: selfProfileFixture(userID)}, repo)

	w, env := getMyProfile(t, h, userID, "")

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", w.Code, w.Body.String())
	}
	if env.Data.User.CommerceRestriction != nil {
		t.Fatalf("commerce_restriction must be null: %s", w.Body.String())
	}
	var raw struct {
		Data struct {
			User struct {
				CommerceRestriction json.RawMessage `json:"commerce_restriction"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if string(raw.Data.User.CommerceRestriction) != "null" {
		t.Fatalf("commerce_restriction must be null, got %s", raw.Data.User.CommerceRestriction)
	}
}

// A failed restriction read must NOT fail /users/me and must NOT be projected
// as inactive. It is an explicit "unknown" with no claimed deadline.
func TestGetMyProfile_RestrictionReadFailure_ReturnsUnknownWithoutFailingProfile(t *testing.T) {
	userID := uuid.New()
	repo := &handlerRestrictionRepoStub{err: errors.New("connection reset")}
	h := newSelfProfileHandler(&profileUserRepoStub{myProfile: selfProfileFixture(userID)}, repo)

	w, env := getMyProfile(t, h, userID, "")

	if w.Code != http.StatusOK || !env.Success {
		t.Fatalf("status=%d body=%s, want 200 success", w.Code, w.Body.String())
	}
	if env.Data.User.CommerceRestriction == nil {
		t.Fatalf("commerce_restriction missing: %s", w.Body.String())
	}
	if env.Data.User.CommerceRestriction.Status != "unknown" {
		t.Fatalf("status=%q, want unknown: %s", env.Data.User.CommerceRestriction.Status, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "restricted_until") {
		t.Fatalf("unknown status must not claim a deadline: %s", w.Body.String())
	}
}

// Main-profile errors keep their previous behavior: HTTP 500.
func TestGetMyProfile_MainProfileFailure_Returns500(t *testing.T) {
	userID := uuid.New()
	repo := &handlerRestrictionRepoStub{}
	h := newSelfProfileHandler(&profileUserRepoStub{myProfileErr: errors.New("profile read failed")}, repo)

	w, env := getMyProfile(t, h, userID, "")

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s, want 500", w.Code, w.Body.String())
	}
	if env.Error == nil || env.Error.Code != "INTERNAL_SERVER_ERROR" {
		t.Fatalf("error=%v, want INTERNAL_SERVER_ERROR", env.Error)
	}
	if repo.calls != 0 {
		t.Fatalf("restriction read calls=%d, want 0 on main-profile failure", repo.calls)
	}
}

// The restriction is scoped to the authenticated identity in context. A
// client-supplied user id in the query must never change whose status is read.
func TestGetMyProfile_RestrictionIsScopedToAuthenticatedUser(t *testing.T) {
	authUserID := uuid.New()
	otherUserID := uuid.New()
	repo := &handlerRestrictionRepoStub{
		restriction: &commercegov.Restriction{UserID: authUserID, RestrictedUntil: time.Now().Add(time.Hour)},
	}
	h := newSelfProfileHandler(&profileUserRepoStub{myProfile: selfProfileFixture(authUserID)}, repo)

	w, _ := getMyProfile(t, h, authUserID, "?user_id="+otherUserID.String())

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", w.Code, w.Body.String())
	}
	if repo.calls != 1 {
		t.Fatalf("restriction read calls=%d, want 1", repo.calls)
	}
	if repo.gotUserID != authUserID {
		t.Fatalf("restriction read for %v, want authenticated %v", repo.gotUserID, authUserID)
	}
}

// Negative boundary: the public profile endpoint must not expose restriction.
func TestGetPublicUser_DoesNotExposeCommerceRestriction(t *testing.T) {
	userID := uuid.New()
	h := newPublicUserHandler(&profileUserRepoStub{
		publicInfo: &userEntity.UserPublicInfo{
			UserID:        userID,
			Username:      "alice",
			AccountStatus: "active",
			CreatedAt:     "2026-07-24T00:00:00Z",
		},
	})

	w, _ := getPublicUser(t, h, userID.String())

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "commerce_restriction") {
		t.Fatalf("public profile leaked commerce_restriction: %s", w.Body.String())
	}
}
