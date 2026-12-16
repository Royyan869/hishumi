//go:build integration

package http

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// B5.1-B Stage 2 — HTTP contract for locale CAS over PATCH /users/me/profile.
//
// Covers: GET exposes preferred_lang + locale_version; correct token → 200
// with exact +1 bump; same value → 200 without bump; missing/stale token →
// 409 LOCALE_CONFLICT with current values and no side effects; invalid
// locale → 400; locale-less PATCH unaffected; combined locale+field PATCH is
// atomic (no partial success).
//
// Reuses setupLocaleHTTPFixture / doLocaleRequest / preferredLangOf from
// user_preferred_lang_integration_test.go (same package).

func localeVersionOf(t *testing.T, data json.RawMessage) int64 {
	t.Helper()

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &raw))
	profRaw, ok := raw["profile"]
	require.True(t, ok, "GET /users/me must carry a profile object")
	var prof struct {
		LocaleVersion *int64 `json:"locale_version"`
	}
	require.NoError(t, json.Unmarshal(profRaw, &prof))
	require.NotNil(t, prof.LocaleVersion, "profile must carry locale_version")
	return *prof.LocaleVersion
}

func conflictDetailsOf(t *testing.T, env localeEnvelope) (string, int64) {
	t.Helper()

	require.NotNil(t, env.Error)
	require.Equal(t, "LOCALE_CONFLICT", env.Error.Code)
	require.NotNil(t, env.Error.Details, "409 must carry current preferred_lang + locale_version")
	raw, err := json.Marshal(env.Error.Details)
	require.NoError(t, err)
	var details struct {
		PreferredLang *string `json:"preferred_lang"`
		LocaleVersion int64   `json:"locale_version"`
	}
	require.NoError(t, json.Unmarshal(raw, &details))
	lang := ""
	if details.PreferredLang != nil {
		lang = *details.PreferredLang
	}
	return lang, details.LocaleVersion
}

// GET exposes both fields: absent lang + version 0 on a fresh profile,
// lang + bumped version after sync.
func TestLocaleCASHTTP_GetExposesVersion(t *testing.T) {
	f := setupLocaleHTTPFixture(t)
	userID := f.seedUser(t, "locale-cas-get", "bio")
	router := f.router(userID)

	code, env := doLocaleRequest(t, router, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusOK, code)
	_, present := preferredLangOf(t, env.Data)
	require.False(t, present, "fresh profile must not report a preference")
	require.Equal(t, int64(0), localeVersionOf(t, env.Data), "fresh profile starts at baseline 0")

	code, _ = doLocaleRequest(t, router, http.MethodPost, "/api/v1/users/me/profile/locale/sync",
		map[string]string{"preferred_lang": "en"})
	require.Equal(t, http.StatusOK, code)

	code, env = doLocaleRequest(t, router, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusOK, code)
	lang, present := preferredLangOf(t, env.Data)
	require.True(t, present)
	require.Equal(t, "en", lang)
	require.Equal(t, int64(1), localeVersionOf(t, env.Data), "sync fill must bump to 1")
}

// Correct token + changed value → 200 with exactly +1.
func TestLocaleCASHTTP_CorrectTokenBumpsOnce(t *testing.T) {
	f := setupLocaleHTTPFixture(t)
	userID := f.seedUser(t, "locale-cas-bump", "bio")
	router := f.router(userID)

	code, env := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "en", "expected_locale_version": 0})
	require.Equal(t, http.StatusOK, code, "body: %s", string(env.Data))
	require.Equal(t, int64(1), localeVersionOf(t, env.Data))

	code, env = doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "id", "expected_locale_version": 1})
	require.Equal(t, http.StatusOK, code, "body: %s", string(env.Data))
	lang, present := preferredLangOf(t, env.Data)
	require.True(t, present)
	require.Equal(t, "id", lang)
	require.Equal(t, int64(2), localeVersionOf(t, env.Data))
}

// Correct token + same value → 200 without a bump (idempotent).
func TestLocaleCASHTTP_SameValueNoBump(t *testing.T) {
	f := setupLocaleHTTPFixture(t)
	userID := f.seedUser(t, "locale-cas-same", "bio")
	router := f.router(userID)

	code, _ := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "en", "expected_locale_version": 0})
	require.Equal(t, http.StatusOK, code)

	code, env := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "en", "expected_locale_version": 1})
	require.Equal(t, http.StatusOK, code, "body: %s", string(env.Data))
	require.Equal(t, int64(1), localeVersionOf(t, env.Data), "idempotent write must not bump")
}

// Missing token → 409 with current values, no side effects.
func TestLocaleCASHTTP_MissingTokenConflicts(t *testing.T) {
	f := setupLocaleHTTPFixture(t)
	userID := f.seedUser(t, "locale-cas-missing", "bio")
	router := f.router(userID)

	code, _ := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "en", "expected_locale_version": 0})
	require.Equal(t, http.StatusOK, code)

	code, env := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]string{"preferred_lang": "id"})
	require.Equal(t, http.StatusConflict, code)
	lang, ver := conflictDetailsOf(t, env)
	require.Equal(t, "en", lang, "409 must report the current language")
	require.Equal(t, int64(1), ver, "409 must report the current version")

	code, env = doLocaleRequest(t, router, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusOK, code)
	got, _ := preferredLangOf(t, env.Data)
	require.Equal(t, "en", got, "token-less PATCH must not change anything")
	require.Equal(t, int64(1), localeVersionOf(t, env.Data))
}

// Stale token → 409 with current values, no side effects.
func TestLocaleCASHTTP_StaleTokenConflicts(t *testing.T) {
	f := setupLocaleHTTPFixture(t)
	userID := f.seedUser(t, "locale-cas-stale", "bio")
	router := f.router(userID)

	code, _ := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "en", "expected_locale_version": 0})
	require.Equal(t, http.StatusOK, code)
	code, _ = doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "id", "expected_locale_version": 1})
	require.Equal(t, http.StatusOK, code)

	code, env := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "en", "expected_locale_version": 0})
	require.Equal(t, http.StatusConflict, code)
	lang, ver := conflictDetailsOf(t, env)
	require.Equal(t, "id", lang)
	require.Equal(t, int64(2), ver)

	code, env = doLocaleRequest(t, router, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusOK, code)
	got, _ := preferredLangOf(t, env.Data)
	require.Equal(t, "id", got, "stale PATCH must not change anything")
	require.Equal(t, int64(2), localeVersionOf(t, env.Data))
}

// Invalid locale → 400 INVALID_LOCALE (before any CAS logic), no side effects.
func TestLocaleCASHTTP_InvalidLocaleRejected(t *testing.T) {
	f := setupLocaleHTTPFixture(t)
	userID := f.seedUser(t, "locale-cas-invalid", "bio")
	router := f.router(userID)

	code, env := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "xx", "expected_locale_version": 0})
	require.Equal(t, http.StatusBadRequest, code)
	require.NotNil(t, env.Error)
	require.Equal(t, "INVALID_LOCALE", env.Error.Code)

	code, env = doLocaleRequest(t, router, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusOK, code)
	_, present := preferredLangOf(t, env.Data)
	require.False(t, present)
	require.Equal(t, int64(0), localeVersionOf(t, env.Data))
}

// Locale-less PATCH works without any token and never touches the version.
func TestLocaleCASHTTP_NonLocalePatchUnaffected(t *testing.T) {
	f := setupLocaleHTTPFixture(t)
	userID := f.seedUser(t, "locale-cas-nonlocale", "old bio")
	router := f.router(userID)

	code, _ := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "en", "expected_locale_version": 0})
	require.Equal(t, http.StatusOK, code)

	code, env := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]string{"bio": "new bio"})
	require.Equal(t, http.StatusOK, code, "body: %s", string(env.Data))

	var bio struct {
		Profile struct {
			Bio *string `json:"bio"`
		} `json:"profile"`
	}
	require.NoError(t, json.Unmarshal(env.Data, &bio))
	require.NotNil(t, bio.Profile.Bio)
	require.Equal(t, "new bio", *bio.Profile.Bio)
	lang, present := preferredLangOf(t, env.Data)
	require.True(t, present)
	require.Equal(t, "en", lang)
	require.Equal(t, int64(1), localeVersionOf(t, env.Data), "non-locale PATCH must not touch the version")
}

// Combined locale + field PATCH is atomic: stale token rejects the whole
// request (bio untouched); correct token applies both together.
func TestLocaleCASHTTP_CombinedPatchAtomic(t *testing.T) {
	f := setupLocaleHTTPFixture(t)
	userID := f.seedUser(t, "locale-cas-combined", "old bio")
	router := f.router(userID)

	code, _ := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "en", "expected_locale_version": 0})
	require.Equal(t, http.StatusOK, code)

	// Stale token: neither the locale nor the bio may change.
	code, env := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "id", "bio": "sneaky bio", "expected_locale_version": 0})
	require.Equal(t, http.StatusConflict, code)
	lang, ver := conflictDetailsOf(t, env)
	require.Equal(t, "en", lang)
	require.Equal(t, int64(1), ver)

	code, env = doLocaleRequest(t, router, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusOK, code)
	got, _ := preferredLangOf(t, env.Data)
	require.Equal(t, "en", got, "no partial success: locale must be unchanged")
	require.Equal(t, int64(1), localeVersionOf(t, env.Data))
	var bio struct {
		Profile struct {
			Bio *string `json:"bio"`
		} `json:"profile"`
	}
	require.NoError(t, json.Unmarshal(env.Data, &bio))
	require.NotNil(t, bio.Profile.Bio)
	require.Equal(t, "old bio", *bio.Profile.Bio, "no partial success: bio must be unchanged")

	// Correct token: both apply in one commit.
	code, env = doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "id", "bio": "new bio", "expected_locale_version": 1})
	require.Equal(t, http.StatusOK, code, "body: %s", string(env.Data))
	got, _ = preferredLangOf(t, env.Data)
	require.Equal(t, "id", got)
	require.Equal(t, int64(2), localeVersionOf(t, env.Data))
	require.NoError(t, json.Unmarshal(env.Data, &bio))
	require.Equal(t, "new bio", *bio.Profile.Bio)
}

// Validation failure on another field blocks the locale write too: invalid
// phone + valid locale token → 400, locale untouched (no partial success).
func TestLocaleCASHTTP_OtherFieldValidationBlocksLocale(t *testing.T) {
	f := setupLocaleHTTPFixture(t)
	userID := f.seedUser(t, "locale-cas-validblock", "bio")
	router := f.router(userID)

	code, env := doLocaleRequest(t, router, http.MethodPatch, "/api/v1/users/me/profile",
		map[string]any{"preferred_lang": "en", "phone_number": "not-a-phone", "expected_locale_version": 0})
	require.Equal(t, http.StatusBadRequest, code)

	code, env = doLocaleRequest(t, router, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusOK, code)
	_, present := preferredLangOf(t, env.Data)
	require.False(t, present, "locale must not be written when another field fails validation")
	require.Equal(t, int64(0), localeVersionOf(t, env.Data))
}
