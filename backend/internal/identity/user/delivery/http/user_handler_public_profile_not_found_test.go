package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	sellerEntity "github.com/hishumi/backend/internal/commerce/seller/entity"
	sellerRepo "github.com/hishumi/backend/internal/commerce/seller/repository"
	subscriptionEntity "github.com/hishumi/backend/internal/commerce/subscription/entity"
	subscriptionRepo "github.com/hishumi/backend/internal/commerce/subscription/repository"
	userApp "github.com/hishumi/backend/internal/identity/user/application"
	userEntity "github.com/hishumi/backend/internal/identity/user/domain/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

// ============================================================================
// GET /api/v1/users/:id — public profile error contract
// ============================================================================
// Canonical truth:
//   - displayable profile                 -> 200
//   - unknown id / soft-deleted account    -> 404, non-leaking
//   - genuine repository/infra failure     -> 5xx
//
// These tests execute the real handler -> real service -> fake repositories
// over the canonical db.WithTx seam (no database, no panic).

type profileTxStub struct{}

func (profileTxStub) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (profileTxStub) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &profileEmptyRows{}, nil
}
func (profileTxStub) QueryRow(context.Context, string, ...any) pgx.Row { return profileEmptyRow{} }
func (profileTxStub) Commit(context.Context) error                     { return nil }
func (profileTxStub) Rollback(context.Context) error                   { return nil }

// profileEmptyRows / profileEmptyRow: DB-free reads resolve to "no rows"
// instead of a nil pgx value.
type profileEmptyRows struct{}

func (*profileEmptyRows) Next() bool                                   { return false }
func (*profileEmptyRows) Err() error                                   { return nil }
func (*profileEmptyRows) Close()                                       {}
func (*profileEmptyRows) Scan(...any) error                            { return pgx.ErrNoRows }
func (*profileEmptyRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (*profileEmptyRows) Fields() []pgconn.FieldDescription            { return nil }
func (*profileEmptyRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (*profileEmptyRows) Values() ([]any, error)                       { return nil, nil }
func (*profileEmptyRows) RawValues() [][]byte                          { return nil }
func (*profileEmptyRows) Conn() *pgx.Conn                              { return nil }

type profileEmptyRow struct{}

func (profileEmptyRow) Scan(...any) error { return pgx.ErrNoRows }

type profileDBStub struct{}

func (*profileDBStub) WithTx(ctx context.Context, fn func(tx db.Tx) error) error {
	return fn(profileTxStub{})
}
func (*profileDBStub) Pool() *pgxpool.Pool { return nil }

type profileUserRepoStub struct {
	publicInfo   *userEntity.UserPublicInfo
	myProfile    *userEntity.MyProfileResponse
	myProfileErr error
	err          error
}

func (r *profileUserRepoStub) SoftDeleteUser(context.Context, db.Tx, uuid.UUID) (bool, error) {
	return false, nil
}
func (r *profileUserRepoStub) GetPublicInfo(context.Context, db.Tx, uuid.UUID, bool) (*userEntity.UserPublicInfo, error) {
	return r.publicInfo, r.err
}
func (r *profileUserRepoStub) GetMyProfile(context.Context, db.Tx, uuid.UUID) (*userEntity.MyProfileResponse, error) {
	return r.myProfile, r.myProfileErr
}
func (r *profileUserRepoStub) GetByIDForUpdate(context.Context, db.Tx, uuid.UUID) (*userEntity.User, error) {
	return nil, nil
}
func (r *profileUserRepoStub) Update(context.Context, db.Tx, *userEntity.User) error { return nil }

// Seller / subscription stubs: the public profile read only calls GetByUserID,
// GetLatestByUserID and GetMostRecentByUserID. Embedding the interfaces keeps
// the unused surface out of this test.
type profileSellerRepoStub struct{ sellerRepo.SellerRepository }

func (profileSellerRepoStub) GetByUserID(context.Context, db.Tx, uuid.UUID) (*sellerEntity.SellerProfile, error) {
	return nil, nil
}

type profileSubRepoStub struct {
	subscriptionRepo.SellerSubscriptionRepository
}

func (profileSubRepoStub) GetLatestByUserID(context.Context, db.Tx, uuid.UUID) (*subscriptionEntity.SellerSubscription, error) {
	return nil, nil
}
func (profileSubRepoStub) GetMostRecentByUserID(context.Context, db.Tx, uuid.UUID) (*subscriptionEntity.SellerSubscription, error) {
	return nil, nil
}

func newPublicUserHandler(repo *profileUserRepoStub) *UserHandler {
	svc := userApp.NewUserProfileService(
		repo,
		profileSellerRepoStub{},
		profileSubRepoStub{},
		nil,
		nil,
		&profileDBStub{},
	)
	return NewUserHandler(svc, nil, zap.NewNop())
}

type publicProfileEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func getPublicUser(t *testing.T, h *UserHandler, id string) (*httptest.ResponseRecorder, publicProfileEnvelope) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/users/"+id, nil)
	c.Params = gin.Params{{Key: "id", Value: id}}

	h.GetPublicUser(c)

	var env publicProfileEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("response is not JSON: %v (body=%s)", err, w.Body.String())
	}
	return w, env
}

func TestGetPublicUser_MissingProfile_Returns404NonLeaking(t *testing.T) {
	h := newPublicUserHandler(&profileUserRepoStub{publicInfo: nil})

	w, env := getPublicUser(t, h, uuid.NewString())

	if w.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404 (body=%s)", w.Code, w.Body.String())
	}
	if env.Success {
		t.Fatalf("404 envelope must not report success: %s", w.Body.String())
	}
	if env.Error == nil || env.Error.Code != "NOT_FOUND" {
		t.Fatalf("error.code=%v, want NOT_FOUND (body=%s)", env.Error, w.Body.String())
	}
	if len(env.Data) != 0 {
		t.Fatalf("404 must not carry a data payload: %s", string(env.Data))
	}
	// Non-leaking: no account/identity facts may appear in the 404 body.
	for _, forbidden := range []string{"account_status", "email", "phone_number", "username"} {
		if containsToken(w.Body.String(), forbidden) {
			t.Fatalf("404 body leaked %q: %s", forbidden, w.Body.String())
		}
	}
}

func TestGetPublicUser_InternalFailure_Returns500(t *testing.T) {
	h := newPublicUserHandler(&profileUserRepoStub{err: errors.New("connection reset by peer")})

	w, env := getPublicUser(t, h, uuid.NewString())

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d, want 500 (body=%s)", w.Code, w.Body.String())
	}
	if env.Error == nil || env.Error.Code != "INTERNAL_SERVER_ERROR" {
		t.Fatalf("error.code=%v, want INTERNAL_SERVER_ERROR (body=%s)", env.Error, w.Body.String())
	}
	if env.Error != nil && env.Error.Code == "NOT_FOUND" {
		t.Fatalf("internal failure must not be reported as NOT_FOUND")
	}
}

func TestGetPublicUser_ValidProfile_Returns200PublicOnly(t *testing.T) {
	userID := uuid.New()
	avatar := "https://cdn.example.com/avatar.jpg"
	h := newPublicUserHandler(&profileUserRepoStub{publicInfo: &userEntity.UserPublicInfo{
		UserID:          userID,
		Username:        "alice",
		AvatarURL:       &avatar,
		AccountStatus:   "active",
		CreatedAt:       "2026-07-24T00:00:00Z",
		IsEmailVerified: true,
	}})

	w, env := getPublicUser(t, h, userID.String())

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200 (body=%s)", w.Code, w.Body.String())
	}
	if !env.Success {
		t.Fatalf("200 envelope must report success: %s", w.Body.String())
	}
	if !containsToken(string(env.Data), `"username":"alice"`) {
		t.Fatalf("data missing public username: %s", string(env.Data))
	}
	for _, forbidden := range []string{
		"is_id_verified",
		"is_farm_verified",
		"is_email_verified",
		"account_status",
		"email",
		"phone_number",
	} {
		if containsToken(w.Body.String(), forbidden) {
			t.Fatalf("public response leaked private field %q: %s", forbidden, w.Body.String())
		}
	}
}

func containsToken(haystack, needle string) bool {
	return strings.Contains(haystack, needle)
}
