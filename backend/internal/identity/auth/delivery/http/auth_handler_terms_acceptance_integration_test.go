//go:build integration

package http_test

// Stage 3A — Canonical Terms acceptance authority.
//
// Proves that the BACKEND (not the Flutter checkbox) is the single
// authority for Terms acceptance on POST /api/v1/auth/firebase/exchange
// and POST /api/v1/auth/terms/accept:
//
//  1. NEW USER + active version + matching version → 200, created, row
//     recorded with a SERVER timestamp.
//  2. Dormant (no active version) + new user without version → 200.
//  3. Dormant + client-sent version → 200 and recorded as history.
//  4. NEW USER + active version + missing version → 422
//     TERMS_ACCEPTANCE_REQUIRED and NO user row (no half-registration).
//  5. NEW USER + active version + stale version → 422
//     TERMS_VERSION_MISMATCH and NO user row.
//  6. NEW USER + malformed version → treated as missing (422 REQUIRED).
//  7. EXISTING USER login without version (active configured) → 200,
//     never blocked.
//  8. EXISTING USER login with the active version → 200 and recorded.
//  9. EXISTING USER login with a stale version → 200, ignored, no row.
//  10. Retry with the same version → exactly one row (idempotent).
//  11. Client cannot forge the timestamp: accepted_at falls inside the
//      server-side window around the request.
//  12. terms/accept endpoint: valid → 200 + row; stale → 422 MISMATCH;
//      dormant → 422 NOT_CONFIGURED; unauthenticated → 401.
//
// All tests go through the real database path (testdb + canonical
// migrations), so the UNIQUE(user_id, doc_type, doc_version) authority
// and the platform_configs gate are exercised for real.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	authhttp "github.com/hishumi/backend/internal/identity/auth/delivery/http"
	"github.com/hishumi/backend/pkg/testdb"
)

const termsTestActiveVersion = "2026-01-05"
const termsTestStaleVersion = "2025-01-01"

// callExchangeWithTerms performs the Firebase exchange with an optional
// registration username and an optional terms version, matching the
// mobile request shape exactly.
func callExchangeWithTerms(t *testing.T, h *authhttp.AuthHandler, token string, username, termsVersion *string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)

	fields := []string{fmt.Sprintf(`"firebase_id_token":%q`, token)}
	if username != nil {
		fields = append(fields, fmt.Sprintf(`"username":%q`, *username))
	}
	if termsVersion != nil {
		fields = append(fields, fmt.Sprintf(`"terms_accepted_version":%q`, *termsVersion))
	}
	body := "{" + strings.Join(fields, ",") + "}"

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req, err := http.NewRequest(http.MethodPost, "/api/v1/auth/firebase/exchange", bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	c.Request = req

	h.FirebaseExchange(c)
	return w
}

func setActiveTermsVersion(t *testing.T, tdb *testdb.TestDB, version string) {
	t.Helper()
	if _, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO platform_configs (key, value_numeric, value_text, updated_by, updated_at)
		VALUES ('terms_active_version', NULL, $1, NULL, EXTRACT(EPOCH FROM NOW())::BIGINT)
		ON CONFLICT (key) DO UPDATE SET value_text = EXCLUDED.value_text, updated_at = EXCLUDED.updated_at
	`, version); err != nil {
		t.Fatalf("seed active terms version: %v", err)
	}
}

func clearActiveTermsVersion(t *testing.T, tdb *testdb.TestDB) {
	t.Helper()
	if _, err := tdb.Pool().Exec(context.Background(), `DELETE FROM platform_configs WHERE key = 'terms_active_version'`); err != nil {
		t.Fatalf("clear active terms version: %v", err)
	}
}

func termsExchangeErrorCode(t *testing.T, w *httptest.ResponseRecorder) (int, string) {
	t.Helper()
	var resp exchangeResponseEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal exchange response: %v", err)
	}
	code, _ := resp.Error["code"].(string)
	return w.Code, code
}

func termsExchangeUserID(t *testing.T, w *httptest.ResponseRecorder) uuid.UUID {
	t.Helper()
	data := exchangeUsernameData(t, w)
	raw, ok := data["user_id"].(string)
	if !ok || raw == "" {
		t.Fatalf("user_id missing: %v", data)
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		t.Fatalf("parse user_id: %v", err)
	}
	return id
}

func countTermsAcceptances(t *testing.T, tdb *testdb.TestDB, userID uuid.UUID) int {
	t.Helper()
	var count int
	if err := tdb.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM terms_acceptances WHERE user_id = $1`, userID).Scan(&count); err != nil {
		t.Fatalf("count acceptances: %v", err)
	}
	return count
}

func readTermsAcceptedAt(t *testing.T, tdb *testdb.TestDB, userID uuid.UUID, version string) time.Time {
	t.Helper()
	var acceptedAt time.Time
	if err := tdb.Pool().QueryRow(context.Background(), `
		SELECT accepted_at FROM terms_acceptances
		WHERE user_id = $1 AND doc_type = 'terms' AND doc_version = $2
	`, userID, version).Scan(&acceptedAt); err != nil {
		t.Fatalf("read accepted_at: %v", err)
	}
	return acceptedAt
}

func countAllUsers(t *testing.T, tdb *testdb.TestDB) int {
	t.Helper()
	var count int
	if err := tdb.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE deleted_at IS NULL`).Scan(&count); err != nil {
		t.Fatalf("count users: %v", err)
	}
	return count
}

// callAcceptTerms invokes POST /api/v1/auth/terms/accept as an
// authenticated user (middleware context seeded directly, the same
// "user_id" key the auth middleware writes).
func callAcceptTerms(t *testing.T, h *authhttp.AuthHandler, userID *uuid.UUID, version *string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)

	var body string
	if version == nil {
		body = `{}`
	} else {
		body = fmt.Sprintf(`{"version":%q}`, *version)
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req, err := http.NewRequest(http.MethodPost, "/api/v1/auth/terms/accept", bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	if userID != nil {
		c.Set("user_id", *userID)
	}

	h.AcceptTerms(c)
	return w
}

func acceptTermsErrorCode(t *testing.T, w *httptest.ResponseRecorder) (int, string) {
	t.Helper()
	var resp exchangeResponseEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal accept response: %v", err)
	}
	code, _ := resp.Error["code"].(string)
	return w.Code, code
}

func strPtr(s string) *string { return &s }

func TestTermsAcceptance_NewUserMatchingVersionRecorded(t *testing.T) {
	tdb, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()
	setActiveTermsVersion(t, tdb, termsTestActiveVersion)

	runPrefix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	token := "verified-ta-new-" + runPrefix
	before := time.Now()

	w := callExchangeWithTerms(t, handler, token, nil, strPtr(termsTestActiveVersion))
	if w.Code != http.StatusOK {
		t.Fatalf("exchange status = %d, body=%s", w.Code, w.Body.String())
	}

	userID := termsExchangeUserID(t, w)
	if got := countTermsAcceptances(t, tdb, userID); got != 1 {
		t.Fatalf("acceptance rows = %d, want 1", got)
	}
	acceptedAt := readTermsAcceptedAt(t, tdb, userID, termsTestActiveVersion)
	if acceptedAt.Before(before.Add(-time.Minute)) || acceptedAt.After(time.Now().Add(time.Minute)) {
		t.Fatalf("accepted_at %v is not server-generated around the request", acceptedAt)
	}
}

func TestTermsAcceptance_DormantNewUserWithoutVersionAllowed(t *testing.T) {
	tdb, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()
	clearActiveTermsVersion(t, tdb)

	runPrefix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	token := "verified-ta-dormant-" + runPrefix

	w := callExchangeWithTerms(t, handler, token, nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("exchange status = %d, body=%s", w.Code, w.Body.String())
	}

	userID := termsExchangeUserID(t, w)
	if got := countTermsAcceptances(t, tdb, userID); got != 0 {
		t.Fatalf("acceptance rows = %d, want 0 (nothing presented)", got)
	}
}

func TestTermsAcceptance_DormantClientVersionRecordedAsHistory(t *testing.T) {
	tdb, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()
	clearActiveTermsVersion(t, tdb)

	runPrefix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	token := "verified-ta-hist-" + runPrefix

	w := callExchangeWithTerms(t, handler, token, nil, strPtr(termsTestActiveVersion))
	if w.Code != http.StatusOK {
		t.Fatalf("exchange status = %d, body=%s", w.Code, w.Body.String())
	}

	userID := termsExchangeUserID(t, w)
	if got := countTermsAcceptances(t, tdb, userID); got != 1 {
		t.Fatalf("acceptance rows = %d, want 1 (best-effort history)", got)
	}
}

func TestTermsAcceptance_NewUserMissingVersionRejectedWithoutUserRow(t *testing.T) {
	tdb, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()
	setActiveTermsVersion(t, tdb, termsTestActiveVersion)

	runPrefix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	token := "verified-ta-missing-" + runPrefix

	before := countAllUsers(t, tdb)
	w := callExchangeWithTerms(t, handler, token, nil, nil)
	if status, code := termsExchangeErrorCode(t, w); status != http.StatusUnprocessableEntity || code != "TERMS_ACCEPTANCE_REQUIRED" {
		t.Fatalf("status,code = %d,%q; want 422 TERMS_ACCEPTANCE_REQUIRED, body=%s", status, code, w.Body.String())
	}

	// No half-registration: no user row may be left behind.
	if got := countAllUsers(t, tdb); got != before {
		t.Fatalf("user count changed %d -> %d after rejected registration", before, got)
	}
}

func TestTermsAcceptance_NewUserStaleVersionRejectedWithoutUserRow(t *testing.T) {
	tdb, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()
	setActiveTermsVersion(t, tdb, termsTestActiveVersion)

	runPrefix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	token := "verified-ta-stale-" + runPrefix

	before := countAllUsers(t, tdb)
	w := callExchangeWithTerms(t, handler, token, nil, strPtr(termsTestStaleVersion))
	if status, code := termsExchangeErrorCode(t, w); status != http.StatusUnprocessableEntity || code != "TERMS_VERSION_MISMATCH" {
		t.Fatalf("status,code = %d,%q; want 422 TERMS_VERSION_MISMATCH, body=%s", status, code, w.Body.String())
	}
	if got := countAllUsers(t, tdb); got != before {
		t.Fatalf("user count changed %d -> %d after rejected registration", before, got)
	}
}

func TestTermsAcceptance_NewUserMalformedVersionTreatedAsMissing(t *testing.T) {
	tdb, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()
	setActiveTermsVersion(t, tdb, termsTestActiveVersion)

	runPrefix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	token := "verified-ta-malformed-" + runPrefix

	w := callExchangeWithTerms(t, handler, token, nil, strPtr("!! not a version !!"))
	if status, code := termsExchangeErrorCode(t, w); status != http.StatusUnprocessableEntity || code != "TERMS_ACCEPTANCE_REQUIRED" {
		t.Fatalf("status,code = %d,%q; want 422 TERMS_ACCEPTANCE_REQUIRED, body=%s", status, code, w.Body.String())
	}
}

func TestTermsAcceptance_ExistingUserLoginWithoutVersionNeverBlocked(t *testing.T) {
	tdb, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()
	setActiveTermsVersion(t, tdb, termsTestActiveVersion)

	runPrefix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	token := "verified-ta-existing-" + runPrefix

	// First exchange creates the user (dormant-style: version presented
	// while dormant is recorded, then activation happens).
	clearActiveTermsVersion(t, tdb)
	w := callExchangeWithTerms(t, handler, token, nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("first exchange status = %d, body=%s", w.Code, w.Body.String())
	}
	firstUserID := termsExchangeUserID(t, w)

	// Owner activates a Terms version afterwards; the old user's login
	// without a version must still succeed.
	setActiveTermsVersion(t, tdb, termsTestActiveVersion)
	w2 := callExchangeWithTerms(t, handler, token, nil, nil)
	if w2.Code != http.StatusOK {
		t.Fatalf("login without version status = %d, body=%s", w2.Code, w2.Body.String())
	}
	if got := termsExchangeUserID(t, w2); got != firstUserID {
		t.Fatalf("login resolved to a different user: %v vs %v", got, firstUserID)
	}
	if got := countTermsAcceptances(t, tdb, firstUserID); got != 0 {
		t.Fatalf("acceptance rows = %d, want 0 (no version ever presented)", got)
	}
}

func TestTermsAcceptance_ExistingUserLoginWithActiveVersionRecorded(t *testing.T) {
	tdb, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()

	runPrefix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	token := "verified-ta-oldaccept-" + runPrefix

	clearActiveTermsVersion(t, tdb)
	w := callExchangeWithTerms(t, handler, token, nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("first exchange status = %d, body=%s", w.Code, w.Body.String())
	}
	userID := termsExchangeUserID(t, w)

	setActiveTermsVersion(t, tdb, termsTestActiveVersion)
	w2 := callExchangeWithTerms(t, handler, token, nil, strPtr(termsTestActiveVersion))
	if w2.Code != http.StatusOK {
		t.Fatalf("login with version status = %d, body=%s", w2.Code, w2.Body.String())
	}
	if got := countTermsAcceptances(t, tdb, userID); got != 1 {
		t.Fatalf("acceptance rows = %d, want 1", got)
	}
}

func TestTermsAcceptance_ExistingUserLoginWithStaleVersionIgnored(t *testing.T) {
	tdb, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()

	runPrefix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	token := "verified-ta-staleignore-" + runPrefix

	clearActiveTermsVersion(t, tdb)
	w := callExchangeWithTerms(t, handler, token, nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("first exchange status = %d, body=%s", w.Code, w.Body.String())
	}
	userID := termsExchangeUserID(t, w)

	setActiveTermsVersion(t, tdb, termsTestActiveVersion)
	w2 := callExchangeWithTerms(t, handler, token, nil, strPtr(termsTestStaleVersion))
	if w2.Code != http.StatusOK {
		t.Fatalf("login with stale version status = %d, body=%s", w2.Code, w2.Body.String())
	}
	if got := countTermsAcceptances(t, tdb, userID); got != 0 {
		t.Fatalf("acceptance rows = %d, want 0 (stale version ignored)", got)
	}
}

func TestTermsAcceptance_RetryIsIdempotentSingleRow(t *testing.T) {
	tdb, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()
	setActiveTermsVersion(t, tdb, termsTestActiveVersion)

	runPrefix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	token := "verified-ta-retry-" + runPrefix

	w := callExchangeWithTerms(t, handler, token, nil, strPtr(termsTestActiveVersion))
	if w.Code != http.StatusOK {
		t.Fatalf("first exchange status = %d, body=%s", w.Code, w.Body.String())
	}
	userID := termsExchangeUserID(t, w)

	w2 := callExchangeWithTerms(t, handler, token, nil, strPtr(termsTestActiveVersion))
	if w2.Code != http.StatusOK {
		t.Fatalf("retry exchange status = %d, body=%s", w2.Code, w2.Body.String())
	}
	if got := termsExchangeUserID(t, w2); got != userID {
		t.Fatalf("retry resolved to a different user: %v vs %v", got, userID)
	}
	if got := countTermsAcceptances(t, tdb, userID); got != 1 {
		t.Fatalf("acceptance rows = %d, want exactly 1 after retry", got)
	}
}

func TestTermsAcceptEndpoint_ValidVersionAccepted(t *testing.T) {
	tdb, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()
	setActiveTermsVersion(t, tdb, termsTestActiveVersion)

	runPrefix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	token := "verified-ta-endpoint-" + runPrefix

	clearActiveTermsVersion(t, tdb)
	w := callExchangeWithTerms(t, handler, token, nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("exchange status = %d, body=%s", w.Code, w.Body.String())
	}
	userID := termsExchangeUserID(t, w)
	setActiveTermsVersion(t, tdb, termsTestActiveVersion)

	before := time.Now()
	w2 := callAcceptTerms(t, handler, &userID, strPtr(termsTestActiveVersion))
	if w2.Code != http.StatusOK {
		t.Fatalf("accept status = %d, body=%s", w2.Code, w2.Body.String())
	}
	if got := countTermsAcceptances(t, tdb, userID); got != 1 {
		t.Fatalf("acceptance rows = %d, want 1", got)
	}
	if acceptedAt := readTermsAcceptedAt(t, tdb, userID, termsTestActiveVersion); acceptedAt.Before(before.Add(-time.Minute)) || acceptedAt.After(time.Now().Add(time.Minute)) {
		t.Fatalf("accepted_at %v is not server-generated around the request", acceptedAt)
	}

	// Idempotent re-acceptance of the same version.
	w3 := callAcceptTerms(t, handler, &userID, strPtr(termsTestActiveVersion))
	if w3.Code != http.StatusOK {
		t.Fatalf("re-accept status = %d, body=%s", w3.Code, w3.Body.String())
	}
	if got := countTermsAcceptances(t, tdb, userID); got != 1 {
		t.Fatalf("acceptance rows = %d, want exactly 1 after re-accept", got)
	}
}

func TestTermsAcceptEndpoint_StaleVersionRejected(t *testing.T) {
	tdb, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()
	setActiveTermsVersion(t, tdb, termsTestActiveVersion)

	runPrefix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	token := "verified-ta-endpointstale-" + runPrefix

	clearActiveTermsVersion(t, tdb)
	w := callExchangeWithTerms(t, handler, token, nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("exchange status = %d, body=%s", w.Code, w.Body.String())
	}
	userID := termsExchangeUserID(t, w)
	setActiveTermsVersion(t, tdb, termsTestActiveVersion)

	w2 := callAcceptTerms(t, handler, &userID, strPtr(termsTestStaleVersion))
	if status, code := acceptTermsErrorCode(t, w2); status != http.StatusUnprocessableEntity || code != "TERMS_VERSION_MISMATCH" {
		t.Fatalf("status,code = %d,%q; want 422 TERMS_VERSION_MISMATCH, body=%s", status, code, w2.Body.String())
	}
}

func TestTermsAcceptEndpoint_DormantNotConfigured(t *testing.T) {
	tdb, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()
	clearActiveTermsVersion(t, tdb)

	runPrefix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	token := "verified-ta-endpointdorm-" + runPrefix

	w := callExchangeWithTerms(t, handler, token, nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("exchange status = %d, body=%s", w.Code, w.Body.String())
	}
	userID := termsExchangeUserID(t, w)

	w2 := callAcceptTerms(t, handler, &userID, strPtr(termsTestActiveVersion))
	if status, code := acceptTermsErrorCode(t, w2); status != http.StatusUnprocessableEntity || code != "TERMS_VERSION_NOT_CONFIGURED" {
		t.Fatalf("status,code = %d,%q; want 422 TERMS_VERSION_NOT_CONFIGURED, body=%s", status, code, w2.Body.String())
	}
}

func TestTermsAcceptEndpoint_UnauthenticatedRejected(t *testing.T) {
	_, handler, _, cleanup := setupEmailIdentityHandlerTest(t)
	defer cleanup()

	w := callAcceptTerms(t, handler, nil, strPtr(termsTestActiveVersion))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body=%s", w.Code, w.Body.String())
	}
}
