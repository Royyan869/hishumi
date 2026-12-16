package s3presign

import (
	"strings"
	"testing"
	"time"
)

// testCfg is a valid Config used across all tests.
var testCfg = Config{
	Region:    "ap-southeast-1",
	AccessKey: "AKIAIOSFODNN7EXAMPLE",
	SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	Bucket:    "my-private-bucket",
}

var testNow = time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)

// ─── Config.Validate ───────────────────────────────────────────────────────

func TestValidate_MissingRegion(t *testing.T) {
	c := testCfg
	c.Region = ""
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for empty Region")
	}
}

func TestValidate_MissingAccessKey(t *testing.T) {
	c := testCfg
	c.AccessKey = ""
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for empty AccessKey")
	}
}

func TestValidate_MissingSecretKey(t *testing.T) {
	c := testCfg
	c.SecretKey = ""
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for empty SecretKey")
	}
}

func TestValidate_MissingBucket(t *testing.T) {
	c := testCfg
	c.Bucket = ""
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for empty Bucket")
	}
}

func TestValidate_OK(t *testing.T) {
	if err := testCfg.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// ─── PresignPUT ────────────────────────────────────────────────────────────

func TestPresignPUT_ReturnsHTTPS(t *testing.T) {
	url, err := presignAt(testCfg, "PUT", "images/test.jpg", "image/jpeg", time.Hour, testNow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(url, "https://") {
		t.Errorf("expected https:// prefix, got: %s", url)
	}
}

func TestPresignPUT_CorrectHost(t *testing.T) {
	url, err := presignAt(testCfg, "PUT", "images/test.jpg", "image/jpeg", time.Hour, testNow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := "https://my-private-bucket.s3.ap-southeast-1.amazonaws.com/"
	if !strings.HasPrefix(url, expected) {
		t.Errorf("expected host prefix %q, got: %s", expected, url)
	}
}

func TestPresignPUT_ContainsKey(t *testing.T) {
	url, err := presignAt(testCfg, "PUT", "kyc/user123/identity_ktp/photo.jpg", "image/jpeg", time.Hour, testNow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(url, "/kyc/user123/identity_ktp/photo.jpg?") {
		t.Errorf("key not found in URL: %s", url)
	}
}

func TestPresignPUT_SignedHeadersIncludesContentType(t *testing.T) {
	url, err := presignAt(testCfg, "PUT", "images/test.jpg", "image/jpeg", time.Hour, testNow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// content-type;host encoded: ; → %3B
	if !strings.Contains(url, "X-Amz-SignedHeaders=content-type%3Bhost") {
		t.Errorf("expected SignedHeaders=content-type%%3Bhost in URL: %s", url)
	}
}

func TestPresignPUT_ExpiresEncodedCorrectly(t *testing.T) {
	url, err := presignAt(testCfg, "PUT", "images/test.jpg", "image/jpeg", 30*time.Minute, testNow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(url, "X-Amz-Expires=1800") {
		t.Errorf("expected X-Amz-Expires=1800 in URL: %s", url)
	}
}

func TestPresignPUT_ContainsSignature(t *testing.T) {
	url, err := presignAt(testCfg, "PUT", "images/test.jpg", "image/jpeg", time.Hour, testNow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(url, "X-Amz-Signature=") {
		t.Errorf("missing X-Amz-Signature in URL: %s", url)
	}
	// Signature should be 64 hex chars (SHA256 output)
	sigIdx := strings.Index(url, "X-Amz-Signature=") + len("X-Amz-Signature=")
	sig := url[sigIdx:]
	if len(sig) != 64 {
		t.Errorf("expected 64-char hex signature, got %d chars: %s", len(sig), sig)
	}
}

func TestPresignPUT_EmptyKey_Error(t *testing.T) {
	_, err := presignAt(testCfg, "PUT", "", "image/jpeg", time.Hour, testNow)
	if err == nil {
		t.Fatal("expected error for empty key")
	}
}

func TestPresignPUT_EmptyContentType_Error(t *testing.T) {
	_, err := presignAt(testCfg, "PUT", "images/test.jpg", "", time.Hour, testNow)
	if err == nil {
		t.Fatal("expected error for empty contentType on PUT")
	}
}

func TestPresignPUT_NegativeTTL_Error(t *testing.T) {
	_, err := presignAt(testCfg, "PUT", "images/test.jpg", "image/jpeg", -time.Hour, testNow)
	if err == nil {
		t.Fatal("expected error for negative TTL")
	}
}

func TestPresignPUT_ZeroTTL_Error(t *testing.T) {
	_, err := presignAt(testCfg, "PUT", "images/test.jpg", "image/jpeg", 0, testNow)
	if err == nil {
		t.Fatal("expected error for zero TTL")
	}
}

// ─── PresignGET ────────────────────────────────────────────────────────────

func TestPresignGET_SignedHeadersHostOnly(t *testing.T) {
	url, err := presignAt(testCfg, "GET", "kyc/user123/ktp.jpg", "", 5*time.Minute, testNow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(url, "X-Amz-SignedHeaders=host") {
		t.Errorf("expected SignedHeaders=host in URL: %s", url)
	}
	// Must NOT include content-type in signed headers for GET
	if strings.Contains(url, "content-type") {
		t.Errorf("content-type must not appear in GET signed headers: %s", url)
	}
}

func TestPresignGET_EmptyKey_Error(t *testing.T) {
	_, err := presignAt(testCfg, "GET", "", "", 5*time.Minute, testNow)
	if err == nil {
		t.Fatal("expected error for empty key")
	}
}

func TestPresignGET_5MinExpiry(t *testing.T) {
	url, err := presignAt(testCfg, "GET", "kyc/doc.jpg", "", 5*time.Minute, testNow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(url, "X-Amz-Expires=300") {
		t.Errorf("expected X-Amz-Expires=300 in URL: %s", url)
	}
}

func TestPresignGET_AlgorithmParam(t *testing.T) {
	url, err := presignAt(testCfg, "GET", "kyc/doc.jpg", "", 5*time.Minute, testNow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(url, "X-Amz-Algorithm=AWS4-HMAC-SHA256") {
		t.Errorf("expected X-Amz-Algorithm=AWS4-HMAC-SHA256 in URL: %s", url)
	}
}

// ─── awsEncode ─────────────────────────────────────────────────────────────

func TestAwsEncode_UnreservedPassThrough(t *testing.T) {
	input := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.~"
	if got := awsEncode(input); got != input {
		t.Errorf("expected unreserved chars unchanged, got: %s", got)
	}
}

func TestAwsEncode_SpaceEncodedAs20(t *testing.T) {
	if got := awsEncode("hello world"); got != "hello%20world" {
		t.Errorf("expected 'hello%%20world', got: %s", got)
	}
}

func TestAwsEncode_SlashEncodedAs2F(t *testing.T) {
	if got := awsEncode("a/b"); got != "a%2Fb" {
		t.Errorf("expected 'a%%2Fb', got: %s", got)
	}
}

func TestAwsEncode_SemicolonEncodedAs3B(t *testing.T) {
	if got := awsEncode("content-type;host"); got != "content-type%3Bhost" {
		t.Errorf("expected 'content-type%%3Bhost', got: %s", got)
	}
}

// ─── encodePathSegments ────────────────────────────────────────────────────

func TestEncodePathSegments_PreservesSlashes(t *testing.T) {
	if got := encodePathSegments("kyc/user123/ktp.jpg"); got != "kyc/user123/ktp.jpg" {
		t.Errorf("expected path unchanged, got: %s", got)
	}
}

func TestEncodePathSegments_EncodesSpacesInSegment(t *testing.T) {
	if got := encodePathSegments("kyc/my file.jpg"); got != "kyc/my%20file.jpg" {
		t.Errorf("expected 'kyc/my%%20file.jpg', got: %s", got)
	}
}

// ─── Credential encoding ──────────────────────────────────────────────────

func TestPresignPUT_CredentialSlashesEncoded(t *testing.T) {
	url, err := presignAt(testCfg, "PUT", "test.jpg", "image/jpeg", time.Hour, testNow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Credential contains slashes which should be %2F-encoded
	if !strings.Contains(url, "X-Amz-Credential=AKIAIOSFODNN7EXAMPLE%2F") {
		t.Errorf("expected %%-encoded credential slashes in URL: %s", url)
	}
}

// ─── Conditional PUT (If-None-Match) ────────────────────────────────────────

func TestPresignPUTIfNoneMatch_SignsIfNoneMatchHeader(t *testing.T) {
	url, err := presignAtWithExtraSignedHeaders(
		testCfg, "PUT", "images/commerce/file.jpg", "image/jpeg", time.Hour, testNow,
		map[string]string{"if-none-match": "*"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Signed headers are alphabetical and encoded: ; → %3B.
	if !strings.Contains(url, "X-Amz-SignedHeaders=content-type%3Bhost%3Bif-none-match") {
		t.Errorf("expected content-type;host;if-none-match in SignedHeaders: %s", url)
	}
	if !strings.Contains(url, "X-Amz-Signature=") {
		t.Errorf("expected a signature: %s", url)
	}
}

func TestPresignPUTIfNoneMatch_DifferentSignatureFromPlainPUT(t *testing.T) {
	plain, err := presignAt(testCfg, "PUT", "images/commerce/file.jpg", "image/jpeg", time.Hour, testNow)
	if err != nil {
		t.Fatalf("plain presign: %v", err)
	}
	conditional, err := presignAtWithExtraSignedHeaders(
		testCfg, "PUT", "images/commerce/file.jpg", "image/jpeg", time.Hour, testNow,
		map[string]string{"if-none-match": "*"},
	)
	if err != nil {
		t.Fatalf("conditional presign: %v", err)
	}
	if plain == conditional {
		t.Fatal("conditional PUT must have a different signature from plain PUT")
	}
}

func TestPresignPUTIfNoneMatch_ConditionValueAffectsSignature(t *testing.T) {
	star, err := presignAtWithExtraSignedHeaders(
		testCfg, "PUT", "images/commerce/file.jpg", "image/jpeg", time.Hour, testNow,
		map[string]string{"if-none-match": "*"},
	)
	if err != nil {
		t.Fatalf("star presign: %v", err)
	}
	etag, err := presignAtWithExtraSignedHeaders(
		testCfg, "PUT", "images/commerce/file.jpg", "image/jpeg", time.Hour, testNow,
		map[string]string{"if-none-match": "\"abc\""},
	)
	if err != nil {
		t.Fatalf("etag presign: %v", err)
	}
	if star == etag {
		t.Fatal("the If-None-Match value must be part of the signature")
	}
}

// ─── Determinism ──────────────────────────────────────────────────────────

func TestPresignPUT_SameInputSameOutput(t *testing.T) {
	url1, _ := presignAt(testCfg, "PUT", "test.jpg", "image/jpeg", time.Hour, testNow)
	url2, _ := presignAt(testCfg, "PUT", "test.jpg", "image/jpeg", time.Hour, testNow)
	if url1 != url2 {
		t.Errorf("presignAt must be deterministic for same inputs\n  url1=%s\n  url2=%s", url1, url2)
	}
}

func TestPresignGET_DifferentKeyDifferentURL(t *testing.T) {
	url1, _ := presignAt(testCfg, "GET", "kyc/ktp.jpg", "", 5*time.Minute, testNow)
	url2, _ := presignAt(testCfg, "GET", "kyc/selfie.jpg", "", 5*time.Minute, testNow)
	if url1 == url2 {
		t.Error("different keys must produce different presigned URLs")
	}
}

// ─── Conditional DELETE (If-Match) ────────────────────────────────────────

func TestPresignDELETEIfMatch_SignsIfMatchHeader(t *testing.T) {
	etag := "\"5d41402abc4b2a76b9719d911017c592\""
	url, err := presignDeleteIfMatchAt(testCfg, "images/stores/u.jpg", etag, 15*time.Minute, testNow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// The if-match header must be part of SignedHeaders so S3 enforces it.
	if !strings.Contains(url, "X-Amz-SignedHeaders=host%3Bif-match") {
		t.Errorf("expected host;if-match in SignedHeaders: %s", url)
	}
	if !strings.Contains(url, "X-Amz-Signature=") {
		t.Errorf("expected a signature: %s", url)
	}
}

func TestPresignDELETEIfMatch_EmptyETag_Error(t *testing.T) {
	if _, err := presignDeleteIfMatchAt(testCfg, "images/stores/u.jpg", "", time.Hour, testNow); err == nil {
		t.Error("empty etag must be rejected")
	}
}

func TestPresignDELETEIfMatch_DifferentETagDifferentSignature(t *testing.T) {
	url1, _ := presignDeleteIfMatchAt(testCfg, "images/stores/u.jpg", "\"aaa\"", time.Hour, testNow)
	url2, _ := presignDeleteIfMatchAt(testCfg, "images/stores/u.jpg", "\"bbb\"", time.Hour, testNow)
	if url1 == url2 {
		t.Error("a different If-Match ETag must produce a different signature")
	}
}

// ─── PresignList canonical query ordering (regression) ─────────────────────
//
// AWS SigV4 requires the canonical query string to be sorted by parameter
// name. presignListAt mixes lowercase list params with the X-Amz-* params, so
// the combined set MUST be sorted; otherwise AWS reconstructs a different
// canonical query and rejects the request with 403 SignatureDoesNotMatch.

// canonicalQueryOf extracts the signed canonical query string from a presigned
// URL. X-Amz-Signature is appended last and is excluded from the canonical
// query string (AWS ignores it when reconstructing the canonical request).
func canonicalQueryOf(t *testing.T, rawURL string) string {
	t.Helper()
	idx := strings.IndexByte(rawURL, '?')
	if idx < 0 {
		t.Fatalf("no query string in URL: %s", rawURL)
	}
	q := rawURL[idx+1:]
	if i := strings.Index(q, "&X-Amz-Signature="); i >= 0 {
		q = q[:i]
	}
	return q
}

// queryParamNames returns parameter names in the order they appear.
func queryParamNames(cqs string) []string {
	parts := strings.Split(cqs, "&")
	names := make([]string, 0, len(parts))
	for _, p := range parts {
		if i := strings.IndexByte(p, '='); i >= 0 {
			names = append(names, p[:i])
		} else {
			names = append(names, p)
		}
	}
	return names
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestPresignList_CanonicalQuerySorted(t *testing.T) {
	url, err := presignListAt(testCfg, "images/stores/", 1000, "", 15*time.Minute, testNow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	credential := "AKIAIOSFODNN7EXAMPLE/20260616/ap-southeast-1/s3/aws4_request"
	expected := "X-Amz-Algorithm=AWS4-HMAC-SHA256" +
		"&X-Amz-Credential=" + awsEncode(credential) +
		"&X-Amz-Date=20260616T120000Z" +
		"&X-Amz-Expires=900" +
		"&X-Amz-SignedHeaders=host" +
		"&list-type=2" +
		"&max-keys=1000" +
		"&prefix=" + awsEncode("images/stores/")

	got := canonicalQueryOf(t, url)
	if got != expected {
		t.Fatalf("canonical query string not correctly ordered/sorted\n got: %s\nwant: %s", got, expected)
	}

	wantNames := []string{
		"X-Amz-Algorithm", "X-Amz-Credential", "X-Amz-Date", "X-Amz-Expires",
		"X-Amz-SignedHeaders", "list-type", "max-keys", "prefix",
	}
	if gotNames := queryParamNames(got); !equalStringSlices(gotNames, wantNames) {
		t.Errorf("parameter order mismatch\n got: %v\nwant: %v", gotNames, wantNames)
	}
}

func TestPresignList_CanonicalQuerySortedWithContinuationToken(t *testing.T) {
	// A token and prefix that require percent-encoding: '/', '+', '=', ' '.
	token := "1/abc+def== ghi"
	prefix := "images/stores/a b/"

	url, err := presignListAt(testCfg, prefix, 2, token, 15*time.Minute, testNow)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := canonicalQueryOf(t, url)

	// Encoded values must be preserved verbatim inside the canonical query.
	if want := "continuation-token=" + awsEncode(token); !strings.Contains(got, want) {
		t.Errorf("expected encoded continuation token %q in canonical query: %s", want, got)
	}
	if want := "prefix=" + awsEncode(prefix); !strings.Contains(got, want) {
		t.Errorf("expected encoded prefix %q in canonical query: %s", want, got)
	}
	// Sanity-check the encoder for the characters the token exercises.
	if enc := awsEncode(token); enc != "1%2Fabc%2Bdef%3D%3D%20ghi" {
		t.Fatalf("unexpected encoding for token: %s", enc)
	}

	// Sorted by name: X-Amz-* (uppercase) precede lowercase params, and
	// continuation-token < list-type < max-keys < prefix.
	wantNames := []string{
		"X-Amz-Algorithm", "X-Amz-Credential", "X-Amz-Date", "X-Amz-Expires",
		"X-Amz-SignedHeaders", "continuation-token", "list-type", "max-keys", "prefix",
	}
	if gotNames := queryParamNames(got); !equalStringSlices(gotNames, wantNames) {
		t.Errorf("parameter order mismatch\n got: %v\nwant: %v", gotNames, wantNames)
	}
}
