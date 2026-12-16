//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	sellerrepository "github.com/hishumi/backend/internal/commerce/seller/infrastructure/repository"
	subscriptionrepository "github.com/hishumi/backend/internal/commerce/subscription/infrastructure/repository"
	userapp "github.com/hishumi/backend/internal/identity/user/application"
	userrepoimpl "github.com/hishumi/backend/internal/identity/user/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// B5.1-A — account locale persistence over HTTP (real PostgreSQL).
//
// Proves the two distinct semantics end to end:
//   - PATCH /users/me/profile with preferred_lang = explicit change
//     (replaces, validates, 400 on garbage).
//   - POST /users/me/profile/locale/sync = initial sync (conditional set
//     only when NULL, never overwrites, single winner under concurrency).

type localeHTTPFixture struct {
	tdb     *testdb.TestDB
	appDB   *db.DB
	handler *UserHandler
}

func setupLocaleHTTPFixture(t *testing.T) *localeHTTPFixture {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	appDB := db.NewFromPool(tdb.Pool())

	userRepo := userrepoimpl.NewUserRepository(appDB)
	sellerRepo := sellerrepository.NewSellerRepository()
	subscriptionRepo := subscriptionrepository.NewSellerSubscriptionRepository()
	profileService := userapp.NewUserProfileService(userRepo, sellerRepo, subscriptionRepo, nil, nil, appDB)
	handler := NewUserHandler(profileService, appDB, zap.NewNop())

	return &localeHTTPFixture{tdb: tdb, appDB: appDB, handler: handler}
}

func (f *localeHTTPFixture) seedUser(t *testing.T, username, bio string) uuid.UUID {
	t.Helper()

	userID := uuid.New()
	ctx := context.Background()
	require.NoError(t, f.tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, 'active', NOW(), NOW())
		`, userID, "firebase-"+userID.String(), username+"@example.com"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO user_profiles (user_id, username, bio, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), NOW())
		`, userID, username, bio)
		return err
	}))
	return userID
}

func (f *localeHTTPFixture) seedBareUser(t *testing.T, username string) uuid.UUID {
	t.Helper()

	userID := uuid.New()
	require.NoError(t, f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, 'active', NOW(), NOW())
		`, userID, "firebase-"+userID.String(), username+"@example.com")
		return err
	}))
	return userID
}

func (f *localeHTTPFixture) router(userID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Next()
	})
	router.GET("/api/v1/users/me", f.handler.GetMyProfile)
	router.PATCH("/api/v1/users/me/profile", f.handler.UpdateMyProfile)
	router.POST("/api/v1/users/me/profile/locale/sync", f.handler.SyncMyProfileLocale)
	return router
}

type localeEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code    string          `json:"code"`
		Message string          `json:"message"`
		Details json.RawMessage `json:"details,omitempty"`
	} `json:"error"`
}

func doLocaleRequest(t *testing.T, router *gin.Engine, method, path string, body any) (int, localeEnvelope) {
	t.Helper()

	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	var env localeEnvelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), "body: %s", w.Body.String())
	return w.Code, env
}

func preferredLangOf(t *testing.T, data json.RawMessage) (string, bool) {
	t.Helper()

	// GetMyProfile returns the full user response; preferred_lang lives
	// under profile. Absent key → ("", false).
	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &raw))
	profRaw, ok := raw["profile"]
	if !ok {
		return "", false
	}
	var prof struct {
		PreferredLang *string `json:"preferred_lang"`
	}
	require.NoError(t, json.Unmarshal(profRaw, &prof))
	if prof.PreferredLang == nil {
		return "", false
	}
	return *prof.PreferredLang, true
}

// TestLocaleHTTP_NullPreservedEndToEnd proves a fresh profile reports no
// server preference (key absent) until any sync occurs.
func TestLocaleHTTP_NullPreservedEndToEnd(t *testing.T) {
	f := setupLocaleHTTPFixture(t)
	userID := f.seedUser(t, "locale-http-null", "bio here")
	router := f.router(userID)

	code, env := doLocaleRequest(t, router, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusOK, code)
	require.True(t, env.Success)
	lang, present := preferredLangOf(t, env.Data)
	require.False(t, present, "fresh profile must not report a preference, got %q", lang)
}

// TestLocaleHTTP_ExplicitUpdateValidatesPersistsAndReplaces proves PATCH
// CAS semantics: 400 on garbage with NULL preserved; 409 without a version
// token; persist on valid input with the correct token; replace on explicit
// change with the fresh token; unrelated fields intact.
func TestLocaleHTTP_ExplicitUpdateValidatesPersistsAndReplaces(t *testing.T) {
	f := setupLocaleHTTPFixture(t)
	userID := f.seedUser(t, "locale-http-patch", "keep this bio")
	router := f.router(userID)

	// Garbage is rejected with 400 even without a version token (validation
	// precedes CAS), and nothing is persisted.
	code, env := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]string{"preferred_lang": "xx"})
	require.Equal(t, http.StatusBadRequest, code)
	require.NotNil(t, env.Error)
	require.Equal(t, "INVALID_LOCALE", env.Error.Code)

	code, env = doLocaleRequest(t, router, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusOK, code)
	_, present := preferredLangOf(t, env.Data)
	require.False(t, present, "rejected update must not persist anything")

	// Valid locale WITHOUT a version token is rejected with 409 — the old
	// last-write-wins path is closed.
	code, env = doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]string{"preferred_lang": "en"})
	require.Equal(t, http.StatusConflict, code)
	require.NotNil(t, env.Error)
	require.Equal(t, "LOCALE_CONFLICT", env.Error.Code)

	code, env = doLocaleRequest(t, router, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusOK, code)
	_, present = preferredLangOf(t, env.Data)
	require.False(t, present, "token-less update must not persist anything")

	// Valid explicit update with the baseline token persists, bumps to 1.
	code, env = doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "en", "expected_locale_version": 0})
	require.Equal(t, http.StatusOK, code, "body: %s", string(env.Data))
	lang, present := preferredLangOf(t, env.Data)
	require.True(t, present)
	require.Equal(t, "en", lang)

	// Explicit change replaces the established value with the fresh token;
	// unrelated fields intact.
	code, env = doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "id", "expected_locale_version": 1})
	require.Equal(t, http.StatusOK, code)
	lang, present = preferredLangOf(t, env.Data)
	require.True(t, present)
	require.Equal(t, "id", lang)

	var bio struct {
		Profile struct {
			Bio *string `json:"bio"`
		} `json:"profile"`
	}
	require.NoError(t, json.Unmarshal(env.Data, &bio))
	require.NotNil(t, bio.Profile.Bio)
	require.Equal(t, "keep this bio", *bio.Profile.Bio)
}

// TestLocaleHTTP_InitialSyncSetsOnlyWhenNull proves sync semantics: first
// sync establishes, second sync with a different value preserves and
// reports the established one, invalid input is rejected without effect.
func TestLocaleHTTP_InitialSyncSetsOnlyWhenNull(t *testing.T) {
	f := setupLocaleHTTPFixture(t)
	userID := f.seedUser(t, "locale-http-sync", "bio")
	router := f.router(userID)

	code, env := doLocaleRequest(t, router, http.MethodPost, "/api/v1/users/me/profile/locale/sync",
		map[string]string{"preferred_lang": "en"})
	require.Equal(t, http.StatusOK, code, "body: %s", string(env.Data))
	var payload struct {
		PreferredLang string `json:"preferred_lang"`
	}
	require.NoError(t, json.Unmarshal(env.Data, &payload))
	require.Equal(t, "en", payload.PreferredLang)

	// Established preference survives a competing sync.
	code, env = doLocaleRequest(t, router, http.MethodPost, "/api/v1/users/me/profile/locale/sync",
		map[string]string{"preferred_lang": "id"})
	require.Equal(t, http.StatusOK, code)
	require.NoError(t, json.Unmarshal(env.Data, &payload))
	require.Equal(t, "en", payload.PreferredLang, "sync must report the established value")

	code, env = doLocaleRequest(t, router, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusOK, code)
	lang, present := preferredLangOf(t, env.Data)
	require.True(t, present)
	require.Equal(t, "en", lang)

	// Invalid sync input is rejected and changes nothing.
	code, env = doLocaleRequest(t, router, http.MethodPost, "/api/v1/users/me/profile/locale/sync",
		map[string]string{"preferred_lang": "xx"})
	require.Equal(t, http.StatusBadRequest, code)
	require.NotNil(t, env.Error)
	require.Equal(t, "INVALID_LOCALE", env.Error.Code)

	code, env = doLocaleRequest(t, router, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusOK, code)
	lang, _ = preferredLangOf(t, env.Data)
	require.Equal(t, "en", lang)
}

// TestLocaleHTTP_ConcurrentSyncSingleWinner proves parallel initial syncs
// with different locales converge on exactly one persisted value and every
// response reports that same winner. Real HTTP + real PostgreSQL.
func TestLocaleHTTP_ConcurrentSyncSingleWinner(t *testing.T) {
	f := setupLocaleHTTPFixture(t)
	userID := f.seedUser(t, "locale-http-race", "bio")
	router := f.router(userID)

	const racers = 8
	type outcome struct {
		code int
		lang string
		err  error
	}
	outcomes := make([]outcome, racers)
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			lang := "id"
			if i%2 == 1 {
				lang = "en"
			}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/users/me/profile/locale/sync",
				bytes.NewReader([]byte(fmt.Sprintf(`{"preferred_lang":%q}`, lang))))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			var env localeEnvelope
			if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
				outcomes[i] = outcome{code: w.Code, err: err}
				return
			}
			var payload struct {
				PreferredLang string `json:"preferred_lang"`
			}
			if err := json.Unmarshal(env.Data, &payload); err != nil {
				outcomes[i] = outcome{code: w.Code, err: err}
				return
			}
			outcomes[i] = outcome{code: w.Code, lang: payload.PreferredLang}
		}(i)
	}
	wg.Wait()

	for i := 0; i < racers; i++ {
		require.NoError(t, outcomes[i].err, "racer %d", i)
		require.Equal(t, http.StatusOK, outcomes[i].code, "racer %d", i)
		require.NotEmpty(t, outcomes[i].lang, "racer %d", i)
	}
	winner := outcomes[0].lang
	for i := 1; i < racers; i++ {
		require.Equal(t, winner, outcomes[i].lang, "every racer must observe the single winner")
	}

	code, env := doLocaleRequest(t, router, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusOK, code)
	lang, present := preferredLangOf(t, env.Data)
	require.True(t, present)
	require.Equal(t, winner, lang, "persisted value must equal the observed winner")
}

// TestLocaleHTTP_MixedExplicitVsSyncOnMissingRow proves an explicit PATCH
// (with the baseline version token) racing initial syncs on a profile-less
// user never surfaces an HTTP 500 from a user_id unique violation. A PATCH
// that loses the insert race observes 409 with the winner's values and
// converges with one versioned retry; the explicit value wins regardless of
// commit order (sync preserves established values, explicit replaces).
//
// The barrier guarantees simultaneous release, not a specific statement
// interleaving; combined with several rounds it exercises the fallback
// conflict path with high confidence.
func TestLocaleHTTP_MixedExplicitVsSyncOnMissingRow(t *testing.T) {
	f := setupLocaleHTTPFixture(t)

	const rounds = 3
	const racers = 8
	for round := 0; round < rounds; round++ {
		userID := f.seedBareUser(t, fmt.Sprintf("locale-http-mixed-%d", round))
		r := f.router(userID)

		start := make(chan struct{})
		var ready sync.WaitGroup
		ready.Add(racers)
		outcomes := make([]int, racers)
		var wg sync.WaitGroup
		for i := 0; i < racers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				ready.Done()
				<-start
				var req *http.Request
				if i%2 == 0 {
					req = httptest.NewRequest(http.MethodPost, "/api/v1/users/me/profile/locale/sync",
						bytes.NewReader([]byte(`{"preferred_lang":"id"}`)))
				} else {
					req = httptest.NewRequest(http.MethodPatch, "/api/v1/users/me/profile",
						bytes.NewReader([]byte(`{"preferred_lang":"en","expected_locale_version":0}`)))
				}
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)
				outcomes[i] = w.Code
			}(i)
		}
		ready.Wait()
		close(start)
		wg.Wait()

		for i := 0; i < racers; i++ {
			if i%2 == 0 {
				require.Equal(t, http.StatusOK, outcomes[i], "round %d sync racer %d must succeed", round, i)
				continue
			}
			require.Contains(t, []int{http.StatusOK, http.StatusConflict}, outcomes[i],
				"round %d PATCH racer %d: only 200 (won insert) or 409 (lost to sync) allowed", round, i)
		}

		// Converge losers: a 409 PATCH retries once with the current version.
		code, env := doLocaleRequest(t, r, http.MethodGet, "/api/v1/users/me", nil)
		require.Equal(t, http.StatusOK, code, "round %d", round)
		lang, present := preferredLangOf(t, env.Data)
		require.True(t, present, "round %d", round)
		if lang != "en" {
			ver := localeVersionOf(t, env.Data)
			code, env = doLocaleRequest(t, r, http.MethodPatch, "/api/v1/users/me/profile",
				map[string]any{"preferred_lang": "en", "expected_locale_version": ver})
			require.Equal(t, http.StatusOK, code, "round %d: versioned retry must succeed", round)
		}

		code, env = doLocaleRequest(t, r, http.MethodGet, "/api/v1/users/me", nil)
		require.Equal(t, http.StatusOK, code, "round %d", round)
		lang, present = preferredLangOf(t, env.Data)
		require.True(t, present, "round %d", round)
		require.Equal(t, "en", lang, "round %d: explicit value must win regardless of commit order", round)
	}
}
