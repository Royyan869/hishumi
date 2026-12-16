// Package s3presign generates AWS Signature V4 pre-signed URLs for private
// S3 operations without requiring the AWS SDK.
//
// Two operations are supported:
//   - PresignPUT  — short-lived upload URL for a specific content-type.
//   - PresignGET  — short-lived read URL for a private object.
//
// The caller supplies the Config (bucket, region, credentials) and a TTL.
// No network calls are made; the URL is assembled and signed locally.
//
// Signing algorithm: AWS Signature Version 4 (SigV4), presigned-URL variant.
// Reference: https://docs.aws.amazon.com/AmazonS3/latest/API/sigv4-query-string-auth.html
package s3presign

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Config holds S3 bucket coordinates and credentials for URL signing.
type Config struct {
	Region    string
	AccessKey string
	SecretKey string
	Bucket    string
}

// Validate returns a descriptive error when a required field is missing.
func (c Config) Validate() error {
	switch {
	case c.Region == "":
		return fmt.Errorf("s3presign: Region required")
	case c.AccessKey == "":
		return fmt.Errorf("s3presign: AccessKey required")
	case c.SecretKey == "":
		return fmt.Errorf("s3presign: SecretKey required")
	case c.Bucket == "":
		return fmt.Errorf("s3presign: Bucket required")
	}
	return nil
}

// PresignPUT returns a pre-signed PUT URL for uploading a private S3 object.
//
// The PUT request MUST include the header Content-Type: <contentType>.
// The content-type is embedded in the signature so any mismatch will be
// rejected by AWS.
//
// ttl must be positive; AWS caps SigV4 presigned URL lifetime at 7 days.
func PresignPUT(cfg Config, key, contentType string, ttl time.Duration) (string, error) {
	return presignAt(cfg, "PUT", key, contentType, ttl, time.Now().UTC())
}

// PresignPUTIfNoneMatch returns a pre-signed PUT URL that can only CREATE the
// object. Reusing this URL can never replace the object it created.
//
// The caller MUST send the header `If-None-Match: *` with the PUT. The header
// is part of the signature, so omitting or altering it is rejected by S3 with
// 403 SignatureDoesNotMatch. The first PUT succeeds; every later PUT to the
// same key — including a retry with this same URL — is rejected by S3 with
// 412 PreconditionFailed. That makes the key create-once at the storage layer,
// which is the shared protection for media that is later validated and served
// under the same key.
//
// Do NOT use this for keys that intentionally support replacement (the fixed
// store photo key is the canonical example).
//
// ttl must be positive; AWS caps SigV4 presigned URL lifetime at 7 days.
func PresignPUTIfNoneMatch(cfg Config, key, contentType string, ttl time.Duration) (string, error) {
	return presignAtWithExtraSignedHeaders(cfg, "PUT", key, contentType, ttl, time.Now().UTC(), map[string]string{
		"if-none-match": "*",
	})
}

// PresignGET returns a pre-signed GET URL for reading a private S3 object.
//
// ttl must be positive; AWS caps SigV4 presigned URL lifetime at 7 days.
func PresignGET(cfg Config, key string, ttl time.Duration) (string, error) {
	return presignAt(cfg, "GET", key, "", ttl, time.Now().UTC())
}

// PresignDELETE returns a pre-signed DELETE URL for removing a private S3
// object. The caller executes an HTTP DELETE against the returned URL.
//
// ttl must be positive; AWS caps SigV4 presigned URL lifetime at 7 days.
func PresignDELETE(cfg Config, key string, ttl time.Duration) (string, error) {
	return presignAt(cfg, "DELETE", key, "", ttl, time.Now().UTC())
}

// PresignDELETEIfMatch returns a pre-signed CONDITIONAL DELETE URL. The caller
// MUST send the header `If-Match: <etag>` (exactly the value passed here) with
// the request. S3 deletes the object only if its current ETag equals [etag];
// otherwise it returns 412 Precondition Failed and the object is left intact.
//
// This makes the delete atomic with respect to a concurrent PUT on the same
// key: a writer that replaces the object between the caller's HEAD (which
// yielded [etag]) and the DELETE changes the ETag, so the delete is refused
// and the fresh object survives. Closing this race is what guarantees an
// active store photo is never destroyed by reconciliation.
//
// Requires the s3:GetObject and s3:DeleteObject permissions on the object
// (the same credentials already used for the read-presign path).
//
// ttl must be positive; AWS caps SigV4 presigned URL lifetime at 7 days.
func PresignDELETEIfMatch(cfg Config, key, etag string, ttl time.Duration) (string, error) {
	return presignDeleteIfMatchAt(cfg, key, etag, ttl, time.Now().UTC())
}

// presignDeleteIfMatchAt is the testable core for conditional DELETE. The
// if-match header is included in the signed headers and canonical headers so
// S3 enforces the precondition.
func presignDeleteIfMatchAt(cfg Config, key, etag string, ttl time.Duration, now time.Time) (string, error) {
	if err := cfg.Validate(); err != nil {
		return "", err
	}
	if key == "" {
		return "", fmt.Errorf("s3presign: key required")
	}
	if etag == "" {
		return "", fmt.Errorf("s3presign: etag required for conditional DELETE")
	}
	seconds := int64(ttl.Seconds())
	if seconds <= 0 {
		return "", fmt.Errorf("s3presign: ttl must be positive")
	}

	host := cfg.Bucket + ".s3." + cfg.Region + ".amazonaws.com"
	datetime := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	credential := cfg.AccessKey + "/" + date + "/" + cfg.Region + "/s3/aws4_request"

	// Signed headers sorted alphabetically: host before if-match.
	signedHeaders := "host;if-match"
	canonicalHeaders := "host:" + host + "\nif-match:" + etag + "\n"

	cqs := "X-Amz-Algorithm=AWS4-HMAC-SHA256" +
		"&X-Amz-Credential=" + awsEncode(credential) +
		"&X-Amz-Date=" + datetime +
		"&X-Amz-Expires=" + fmt.Sprintf("%d", seconds) +
		"&X-Amz-SignedHeaders=" + awsEncode(signedHeaders)

	canonicalURI := "/" + encodePathSegments(key)
	canonicalReq := strings.Join([]string{
		"DELETE",
		canonicalURI,
		cqs,
		canonicalHeaders,
		signedHeaders,
		"UNSIGNED-PAYLOAD",
	}, "\n")

	scope := date + "/" + cfg.Region + "/s3/aws4_request"
	stringToSign := "AWS4-HMAC-SHA256\n" + datetime + "\n" + scope + "\n" + hexSHA256(canonicalReq)

	signingKey := deriveSigningKey(cfg.SecretKey, date, cfg.Region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))

	url := "https://" + host + canonicalURI + "?" + cqs + "&X-Amz-Signature=" + signature
	return url, nil
}

// PresignHEAD returns a pre-signed HEAD URL for checking object existence
// without downloading the body. The caller executes an HTTP HEAD against
// the returned URL; a 404 response means the object does not exist.
//
// ttl must be positive; AWS caps SigV4 presigned URL lifetime at 7 days.
func PresignHEAD(cfg Config, key string, ttl time.Duration) (string, error) {
	return presignAt(cfg, "HEAD", key, "", ttl, time.Now().UTC())
}

// PresignList returns a pre-signed GET URL for ListObjectsV2. The caller
// executes an HTTP GET against the returned URL and parses the XML response.
// The prefix, max-keys, and continuation-token are encoded as query params
// that are included in the signature.
//
// ttl must be positive; AWS caps SigV4 presigned URL lifetime at 7 days.
func PresignList(cfg Config, prefix string, maxKeys int, continuationToken string, ttl time.Duration) (string, error) {
	return presignListAt(cfg, prefix, maxKeys, continuationToken, ttl, time.Now().UTC())
}

// presignAt is the testable core — callers supply an explicit timestamp so
// tests can assert on URL content without caring about wall-clock values.
func presignAt(cfg Config, method, key, contentType string, ttl time.Duration, now time.Time) (string, error) {
	return presignAtWithExtraSignedHeaders(cfg, method, key, contentType, ttl, now, nil)
}

// presignAtWithExtraSignedHeaders signs the canonical operation plus any
// caller-supplied headers. Extra header names MUST be lowercase HTTP header
// names; values are included verbatim in the canonical request, exactly as the
// client must send them. The host and PUT content-type headers are always
// signed; a caller cannot remove them.
func presignAtWithExtraSignedHeaders(
	cfg Config,
	method, key, contentType string,
	ttl time.Duration,
	now time.Time,
	extra map[string]string,
) (string, error) {
	if err := cfg.Validate(); err != nil {
		return "", err
	}
	if key == "" {
		return "", fmt.Errorf("s3presign: key required")
	}
	if method == "PUT" && contentType == "" {
		return "", fmt.Errorf("s3presign: contentType required for PUT")
	}
	seconds := int64(ttl.Seconds())
	if seconds <= 0 {
		return "", fmt.Errorf("s3presign: ttl must be positive")
	}

	host := cfg.Bucket + ".s3." + cfg.Region + ".amazonaws.com"
	datetime := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	credential := cfg.AccessKey + "/" + date + "/" + cfg.Region + "/s3/aws4_request"

	// Signed headers:
	//   PUT — "content-type;host" (alphabetical; client must send Content-Type)
	//   GET — "host"
	// Extra headers are sorted into the same set, so adding
	// `if-none-match` produces "content-type;host;if-none-match".
	headers := map[string]string{"host": host}
	if method == "PUT" {
		headers["content-type"] = contentType
	}
	for name, value := range extra {
		headers[strings.ToLower(name)] = value
	}
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)

	var canonicalHeadersBuilder strings.Builder
	for _, name := range names {
		canonicalHeadersBuilder.WriteString(name)
		canonicalHeadersBuilder.WriteByte(':')
		canonicalHeadersBuilder.WriteString(headers[name])
		canonicalHeadersBuilder.WriteByte('\n')
	}
	signedHeaders := strings.Join(names, ";")
	canonicalHeaders := canonicalHeadersBuilder.String()

	// Canonical query string (sorted alphabetically by encoded key name).
	// Parameter order: Algorithm < Credential < Date < Expires < SignedHeaders.
	cqs := "X-Amz-Algorithm=AWS4-HMAC-SHA256" +
		"&X-Amz-Credential=" + awsEncode(credential) +
		"&X-Amz-Date=" + datetime + // datetime is unreserved; no encoding needed
		"&X-Amz-Expires=" + fmt.Sprintf("%d", seconds) +
		"&X-Amz-SignedHeaders=" + awsEncode(signedHeaders)

	canonicalURI := "/" + encodePathSegments(key)

	// Canonical request:
	//   METHOD\nURI\nQueryString\nHeaders\n\nSignedHeaders\nUNSIGNED-PAYLOAD
	canonicalReq := strings.Join([]string{
		method,
		canonicalURI,
		cqs,
		canonicalHeaders, // already ends with \n; blank line separates headers from signed-headers
		signedHeaders,
		"UNSIGNED-PAYLOAD",
	}, "\n")

	// String to sign.
	scope := date + "/" + cfg.Region + "/s3/aws4_request"
	stringToSign := "AWS4-HMAC-SHA256\n" + datetime + "\n" + scope + "\n" + hexSHA256(canonicalReq)

	// Derive signing key and compute hex signature.
	signingKey := deriveSigningKey(cfg.SecretKey, date, cfg.Region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))

	url := "https://" + host + canonicalURI + "?" + cqs + "&X-Amz-Signature=" + signature
	return url, nil
}

// presignListAt is the testable core for PresignList — signs a GET for
// ListObjectsV2 with list-type=2 plus prefix, max-keys, and
// continuation-token when provided.
func presignListAt(cfg Config, prefix string, maxKeys int, continuationToken string, ttl time.Duration, now time.Time) (string, error) {
	if err := cfg.Validate(); err != nil {
		return "", err
	}
	seconds := int64(ttl.Seconds())
	if seconds <= 0 {
		return "", fmt.Errorf("s3presign: ttl must be positive")
	}

	host := cfg.Bucket + ".s3." + cfg.Region + ".amazonaws.com"
	datetime := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	credential := cfg.AccessKey + "/" + date + "/" + cfg.Region + "/s3/aws4_request"

	signedHeaders := "host"
	canonicalHeaders := "host:" + host + "\n"

	// Build list-specific query params. These are merged with the X-Amz
	// params below and the combined set is sorted by parameter name, as AWS
	// SigV4 requires the canonical query string to be ordered by (encoded)
	// parameter name. All other presign paths carry only X-Amz-* params,
	// which are already in sorted order.
	var listParams []string
	listParams = append(listParams, "list-type=2")
	if continuationToken != "" {
		listParams = append(listParams, "continuation-token="+awsEncode(continuationToken))
	}
	if maxKeys > 0 {
		listParams = append(listParams, fmt.Sprintf("max-keys=%d", maxKeys))
	}
	if prefix != "" {
		listParams = append(listParams, "prefix="+awsEncode(prefix))
	}

	// X-Amz params.
	amzParams := []string{
		"X-Amz-Algorithm=AWS4-HMAC-SHA256",
		"X-Amz-Credential=" + awsEncode(credential),
		"X-Amz-Date=" + datetime,
		"X-Amz-Expires=" + fmt.Sprintf("%d", seconds),
		"X-Amz-SignedHeaders=" + awsEncode(signedHeaders),
	}

	// AWS SigV4 canonical query string: parameters sorted by encoded name
	// (byte order, ascending). Parameter names here contain no reserved
	// characters, so sorting the "name=value" entries by their name prefix is
	// equivalent to sorting the encoded names.
	allParams := append(listParams, amzParams...)
	sort.SliceStable(allParams, func(i, j int) bool {
		return paramName(allParams[i]) < paramName(allParams[j])
	})
	cqs := strings.Join(allParams, "&")

	canonicalURI := "/"
	canonicalReq := strings.Join([]string{
		"GET",
		canonicalURI,
		cqs,
		canonicalHeaders,
		signedHeaders,
		"UNSIGNED-PAYLOAD",
	}, "\n")

	scope := date + "/" + cfg.Region + "/s3/aws4_request"
	stringToSign := "AWS4-HMAC-SHA256\n" + datetime + "\n" + scope + "\n" + hexSHA256(canonicalReq)

	signingKey := deriveSigningKey(cfg.SecretKey, date, cfg.Region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))

	url := "https://" + host + "/?" + cqs + "&X-Amz-Signature=" + signature
	return url, nil
}

// buildPresignQuery is exposed for tests that need to assert on individual params.
// Production code uses presignAt which builds the query inline.
func buildPresignQuery(credential, datetime, expiresStr, signedHeaders string) string {
	return "X-Amz-Algorithm=AWS4-HMAC-SHA256" +
		"&X-Amz-Credential=" + awsEncode(credential) +
		"&X-Amz-Date=" + datetime +
		"&X-Amz-Expires=" + expiresStr +
		"&X-Amz-SignedHeaders=" + awsEncode(signedHeaders)
}

// encodePathSegments encodes each path segment independently with awsEncode
// and re-joins them with '/'. This preserves path separators while encoding
// all other special characters within a segment.
func encodePathSegments(key string) string {
	segments := strings.Split(key, "/")
	for i, s := range segments {
		segments[i] = awsEncode(s)
	}
	return strings.Join(segments, "/")
}

// paramName returns the name portion of a "name=value" query parameter.
// Values produced by this package are percent-encoded, so the first '=' is
// always the name/value separator.
func paramName(param string) string {
	if i := strings.IndexByte(param, '='); i >= 0 {
		return param[:i]
	}
	return param
}

// awsEncode applies the AWS percent-encoding rules:
//   - Unreserved characters (A-Z a-z 0-9 - _ . ~) are passed through unchanged.
//   - All other bytes are encoded as %XX with uppercase hex digits.
//
// This differs from url.QueryEscape which encodes spaces as '+' and does not
// encode characters such as '*'.
func awsEncode(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	const hexChars = "0123456789ABCDEF"
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isUnreserved(c) {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexChars[c>>4])
			b.WriteByte(hexChars[c&0xf])
		}
	}
	return b.String()
}

func isUnreserved(c byte) bool {
	return (c >= 'A' && c <= 'Z') ||
		(c >= 'a' && c <= 'z') ||
		(c >= '0' && c <= '9') ||
		c == '-' || c == '_' || c == '.' || c == '~'
}

// deriveSigningKey computes the AWS Sig V4 signing key via the HMAC-SHA256
// derivation chain: "AWS4"+secret → date → region → service → "aws4_request".
func deriveSigningKey(secret, date, region, service string) []byte {
	k1 := hmacSHA256([]byte("AWS4"+secret), []byte(date))
	k2 := hmacSHA256(k1, []byte(region))
	k3 := hmacSHA256(k2, []byte(service))
	return hmacSHA256(k3, []byte("aws4_request"))
}

func hmacSHA256(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

func hexSHA256(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
