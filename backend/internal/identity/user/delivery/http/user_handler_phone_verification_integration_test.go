//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	sellerrepository "github.com/hishumi/backend/internal/commerce/seller/infrastructure/repository"
	subscriptionrepository "github.com/hishumi/backend/internal/commerce/subscription/infrastructure/repository"
	"github.com/hishumi/backend/internal/config"
	userApp "github.com/hishumi/backend/internal/identity/user/application"
	userrepoimpl "github.com/hishumi/backend/internal/identity/user/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// PHONE VERIFICATION INTEGRITY — Owner canonical Batch 06.
//
// Real-DB proof that PATCH /users/me/profile:
//   - validates the stored phone format;
//   - clears phone_verified/phone_verified_at on every stored-number change;
//   - preserves a valid verified status when the number does not change;
//   - ignores client-supplied phone_verified/phone_verified_at;
//   - never requires phone verification for other profile updates.

func setupPhoneIntegrityTest(t *testing.T) (*testdb.TestDB, *UserHandler, func()) {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)

	cfg, err := config.Load()
	require.NoError(t, err)

	appDB, err := db.New(context.Background(), db.Config{
		ConnString: cfg.Database.GetTestDSN(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { appDB.Close() })

	userRepo := userrepoimpl.NewUserRepository(appDB)
	sellerRepo := sellerrepository.NewSellerRepository()
	subscriptionRepo := subscriptionrepository.NewSellerSubscriptionRepository()

	// UpdateMyProfile never reaches Firebase or the outbox: the verification
	// refresh path is covered separately with fakes.
	profileService := userApp.NewUserProfileService(userRepo, sellerRepo, subscriptionRepo, nil, nil, appDB)
	handler := NewUserHandler(profileService, appDB, zap.NewNop())
	return tdb, handler, cleanup
}

func insertPhoneIntegrityUser(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	phone *string,
	verified bool,
	verifiedAt *time.Time,
) uuid.UUID {
	t.Helper()
	uid := uuid.New()

	_, err := pool.Exec(ctx, `
		INSERT INTO users (
			id, firebase_uid, email, phone_number, phone_verified,
			phone_verified_at, account_status, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, 'active', NOW(), NOW())
	`, uid, uid.String(), uid.String()+"@test.invalid", phone, verified, verifiedAt)
	require.NoError(t, err)

	username := "phone_" + strings.ReplaceAll(uid.String(), "-", "")[:12]
	_, err = pool.Exec(ctx, `
		INSERT INTO user_profiles (user_id, username, followers_count, following_count, created_at, updated_at)
		VALUES ($1, $2, 0, 0, NOW(), NOW())
	`, uid, username)
	require.NoError(t, err)

	return uid
}

func callPhoneProfileUpdate(
	t *testing.T,
	h *UserHandler,
	userID uuid.UUID,
	body map[string]interface{},
) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)

	payload, err := json.Marshal(body)
	require.NoError(t, err)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req, err := http.NewRequest(http.MethodPatch, "/api/v1/users/me/profile", bytes.NewReader(payload))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	c.Set("user_id", userID)

	h.UpdateMyProfile(c)
	return w
}

func queryPhoneIntegrityState(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	userID uuid.UUID,
) (*string, bool, *time.Time) {
	t.Helper()
	var phone *string
	var verified bool
	var verifiedAt *time.Time
	err := pool.QueryRow(ctx, `
		SELECT phone_number, phone_verified, phone_verified_at
		FROM users
		WHERE id = $1
	`, userID).Scan(&phone, &verified, &verifiedAt)
	require.NoError(t, err)
	return phone, verified, verifiedAt
}

func TestUpdateMyProfile_PhoneChangeClearsVerification(t *testing.T) {
	tdb, handler, cleanup := setupPhoneIntegrityTest(t)
	defer cleanup()

	ctx := context.Background()
	stored := "+6281234567890"
	verifiedAt := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	userID := insertPhoneIntegrityUser(t, ctx, tdb.Pool(), &stored, true, &verifiedAt)

	w := callPhoneProfileUpdate(t, handler, userID, map[string]interface{}{
		"phone_number": "0812987654321",
	})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	phone, verified, at := queryPhoneIntegrityState(t, ctx, tdb.Pool(), userID)
	require.NotNil(t, phone)
	require.Equal(t, "0812987654321", *phone, "the new stored number must be persisted as submitted")
	require.False(t, verified, "a changed number must not remain verified")
	require.Nil(t, at, "a changed number must clear phone_verified_at")
}

func TestUpdateMyProfile_SamePhonePreservesVerification(t *testing.T) {
	tdb, handler, cleanup := setupPhoneIntegrityTest(t)
	defer cleanup()

	ctx := context.Background()
	stored := "+6281234567890"
	verifiedAt := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	userID := insertPhoneIntegrityUser(t, ctx, tdb.Pool(), &stored, true, &verifiedAt)

	w := callPhoneProfileUpdate(t, handler, userID, map[string]interface{}{
		// Same number, different canonical representation.
		"phone_number": "081234567890",
	})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	phone, verified, at := queryPhoneIntegrityState(t, ctx, tdb.Pool(), userID)
	require.NotNil(t, phone)
	require.Equal(t, stored, *phone, "an unchanged number must not be silently rewritten")
	require.True(t, verified, "an unchanged verified number must stay verified")
	require.NotNil(t, at)
	require.True(t, at.Equal(verifiedAt), "an unchanged number must preserve phone_verified_at")
}

func TestUpdateMyProfile_UnverifiedNumberStaysUnverified(t *testing.T) {
	tdb, handler, cleanup := setupPhoneIntegrityTest(t)
	defer cleanup()

	ctx := context.Background()
	stored := "081111111111"
	userID := insertPhoneIntegrityUser(t, ctx, tdb.Pool(), &stored, false, nil)

	w := callPhoneProfileUpdate(t, handler, userID, map[string]interface{}{
		"phone_number": "081222222222",
	})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	phone, verified, at := queryPhoneIntegrityState(t, ctx, tdb.Pool(), userID)
	require.NotNil(t, phone)
	require.Equal(t, "081222222222", *phone)
	require.False(t, verified)
	require.Nil(t, at)
}

func TestUpdateMyProfile_ClearingPhoneClearsVerification(t *testing.T) {
	tdb, handler, cleanup := setupPhoneIntegrityTest(t)
	defer cleanup()

	ctx := context.Background()
	stored := "+6281234567890"
	verifiedAt := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	userID := insertPhoneIntegrityUser(t, ctx, tdb.Pool(), &stored, true, &verifiedAt)

	w := callPhoneProfileUpdate(t, handler, userID, map[string]interface{}{
		"phone_number": "",
	})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	phone, verified, at := queryPhoneIntegrityState(t, ctx, tdb.Pool(), userID)
	require.True(t, phone == nil || *phone == "", "cleared number must be stored as empty/null")
	require.False(t, verified)
	require.Nil(t, at)
}

func TestUpdateMyProfile_RejectsInvalidPhoneFormat(t *testing.T) {
	tdb, handler, cleanup := setupPhoneIntegrityTest(t)
	defer cleanup()

	ctx := context.Background()
	stored := "+6281234567890"
	verifiedAt := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	userID := insertPhoneIntegrityUser(t, ctx, tdb.Pool(), &stored, true, &verifiedAt)

	w := callPhoneProfileUpdate(t, handler, userID, map[string]interface{}{
		"phone_number": "0812",
	})
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())

	phone, verified, at := queryPhoneIntegrityState(t, ctx, tdb.Pool(), userID)
	require.NotNil(t, phone)
	require.Equal(t, stored, *phone, "a rejected change must not touch the stored number")
	require.True(t, verified, "a rejected change must not clear a valid verification")
	require.NotNil(t, at)
	require.True(t, at.Equal(verifiedAt))
}

func TestUpdateMyProfile_ClientCannotSetVerificationStatus(t *testing.T) {
	tdb, handler, cleanup := setupPhoneIntegrityTest(t)
	defer cleanup()

	ctx := context.Background()
	stored := "081111111111"
	userID := insertPhoneIntegrityUser(t, ctx, tdb.Pool(), &stored, false, nil)

	w := callPhoneProfileUpdate(t, handler, userID, map[string]interface{}{
		"phone_number":      "081222222222",
		"phone_verified":    true,
		"phone_verified_at": "2020-01-01T00:00:00Z",
	})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	phone, verified, at := queryPhoneIntegrityState(t, ctx, tdb.Pool(), userID)
	require.NotNil(t, phone)
	require.Equal(t, "081222222222", *phone)
	require.False(t, verified, "client-supplied phone_verified must be ignored")
	require.Nil(t, at, "client-supplied phone_verified_at must be ignored")
}

func TestUpdateMyProfile_ClientVerificationOnlyBodyIsIgnored(t *testing.T) {
	tdb, handler, cleanup := setupPhoneIntegrityTest(t)
	defer cleanup()

	ctx := context.Background()
	stored := "081111111111"
	userID := insertPhoneIntegrityUser(t, ctx, tdb.Pool(), &stored, false, nil)

	w := callPhoneProfileUpdate(t, handler, userID, map[string]interface{}{
		"phone_verified":    true,
		"phone_verified_at": "2020-01-01T00:00:00Z",
	})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	phone, verified, at := queryPhoneIntegrityState(t, ctx, tdb.Pool(), userID)
	require.NotNil(t, phone)
	require.Equal(t, stored, *phone)
	require.False(t, verified)
	require.Nil(t, at)
}

func TestUpdateMyProfile_NoPhoneVerificationRequiredForOtherUpdates(t *testing.T) {
	tdb, handler, cleanup := setupPhoneIntegrityTest(t)
	defer cleanup()

	ctx := context.Background()
	stored := "081111111111"
	userID := insertPhoneIntegrityUser(t, ctx, tdb.Pool(), &stored, false, nil)

	w := callPhoneProfileUpdate(t, handler, userID, map[string]interface{}{
		"bio": "tetap bisa memakai aplikasi tanpa verifikasi nomor",
	})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	phone, verified, at := queryPhoneIntegrityState(t, ctx, tdb.Pool(), userID)
	require.NotNil(t, phone)
	require.Equal(t, stored, *phone)
	require.False(t, verified, "an unverified user must remain fully usable")
	require.Nil(t, at)
}
