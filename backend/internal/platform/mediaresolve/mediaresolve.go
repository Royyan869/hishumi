package mediaresolve

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hishumi/backend/internal/platform/s3presign"
)

// ErrSensitiveMediaReference marks a reference in a private/sensitive
// namespace (KYC or private evidence). The general media resolver must never
// turn such a reference into a public/CDN URL or pass it through as a fallback.
var ErrSensitiveMediaReference = errors.New("sensitive media reference")

var sensitiveStorageKeyPrefixes = []string{
	"kyc/",
	"evidence/",
	"images/evidence/",
	"videos/evidence/",
}

// IsSensitiveStorageKey reports whether key is in a private KYC or evidence
// namespace. Matching is case-insensitive and requires a namespace boundary.
func IsSensitiveStorageKey(key string) bool {
	k := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(key)), "/")
	if k == "" {
		return false
	}
	for _, prefix := range sensitiveStorageKeyPrefixes {
		base := strings.TrimSuffix(prefix, "/")
		if k == base || strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

// IsSensitiveMediaReference reports whether a persisted reference (storage key,
// bucket URL, CDN URL, or external URL path) points at a private namespace.
func IsSensitiveMediaReference(reference string) bool {
	trimmed := strings.TrimSpace(reference)
	if trimmed == "" {
		return false
	}
	if u, err := url.Parse(trimmed); err == nil && u.IsAbs() {
		return sensitiveURLPath(u.Path)
	}
	return IsSensitiveStorageKey(trimmed)
}

func sensitiveURLPath(rawPath string) bool {
	p := strings.TrimPrefix(strings.TrimSpace(rawPath), "/")
	lower := strings.ToLower(p)
	if strings.HasPrefix(lower, "media/") {
		p = p[len("media/"):]
	}
	return IsSensitiveStorageKey(p)
}

// Config controls how media references are projected for read paths.
//
// Canonical resolution order:
//   - key or bucket URL -> CloudFront CDN URL (single read authority)
//   - key or bucket URL -> fresh presigned GET URL only when CDN is unset
//   - valid external absolute URL -> passed through unchanged
//
// Invalid inputs return a MediaReferenceError.
type Config struct {
	PresignCfg s3presign.Config
	CDNBaseURL string
	ReadTTL    time.Duration
}

// MediaReferenceError reports a malformed or unsupported media reference.
type MediaReferenceError struct {
	Reference string
	Reason    string
}

func (e *MediaReferenceError) Error() string {
	// Never echo the raw reference: it can be a storage key or a presigned URL
	// carrying credentials/signatures that must not reach logs or public errors.
	return fmt.Sprintf("invalid media reference: %s", e.Reason)
}

var (
	defaultMu  sync.RWMutex
	defaultCfg Config
)

// SetDefaultConfig configures the package-level resolver used by helper
// functions. Call once during bootstrap.
func SetDefaultConfig(cfg Config) {
	cfg.CDNBaseURL = strings.TrimRight(strings.TrimSpace(cfg.CDNBaseURL), "/")
	if cfg.ReadTTL <= 0 {
		cfg.ReadTTL = 5 * time.Minute
	}

	defaultMu.Lock()
	defaultCfg = cfg
	defaultMu.Unlock()
}

// ResolveMediaReadURL resolves a media reference using the package default
// configuration.
func ResolveMediaReadURL(reference string) (string, error) {
	defaultMu.RLock()
	cfg := defaultCfg
	defaultMu.RUnlock()
	return ResolveMediaReadURLWithConfig(reference, cfg)
}

// ResolveMediaReadURLWithConfig resolves a reference to the canonical readable
// projection for read surfaces.
func ResolveMediaReadURLWithConfig(reference string, cfg Config) (string, error) {
	ref := strings.TrimSpace(reference)
	if ref == "" {
		return "", &MediaReferenceError{Reason: "empty reference"}
	}
	if IsSensitiveMediaReference(ref) {
		return "", fmt.Errorf("%w", ErrSensitiveMediaReference)
	}

	if u, err := url.Parse(ref); err == nil && u.IsAbs() {
		if key, ok := extractStorageKeyFromURL(u, cfg); ok {
			return resolveStorageKey(key, cfg)
		}
		if isAbsoluteCDNURL(u, cfg.CDNBaseURL) {
			return ref, nil
		}
		return ref, nil
	}

	if looksLikeStorageKey(ref) {
		return resolveStorageKey(ref, cfg)
	}

	return "", &MediaReferenceError{Reference: ref, Reason: "expected storage key or absolute URL"}
}

// ResolveOptionalValue is the string-typed convenience form of ResolveOptional:
// trims the reference, resolves it through the mediaresolve authority, and
// returns the canonical readable URL — or "" for empty input. On resolution
// failure the trimmed reference passes through unchanged (fail-open; a
// persisted reference is never erased).
func ResolveOptionalValue(s string) string {
	if resolved := ResolveOptional(&s); resolved != nil {
		return *resolved
	}
	return ""
}

// ResolveOptional projects an optional persisted media reference onto its
// canonical readable URL — the nil-safe companion to ResolveMediaReadURL used
// by every identity/media projection that receives a *string reference.
//
//   - nil / empty / whitespace-only -> nil (field omitted from the wire)
//   - resolution succeeds            -> resolved CDN/presigned URL
//   - resolution fails               -> the trimmed reference passes through
//     unchanged (fail-open; a persisted reference is never erased, and valid
//     absolute URLs are never mangled)
func ResolveOptional(ref *string) *string {
	if ref == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*ref)
	if trimmed == "" {
		return nil
	}
	if IsSensitiveMediaReference(trimmed) {
		return nil
	}
	if resolved, err := ResolveMediaReadURL(trimmed); err == nil {
		return &resolved
	} else if errors.Is(err, ErrSensitiveMediaReference) {
		return nil
	}
	return &trimmed
}

// ResolvePrivateMediaReadURL resolves an owner-authorized private/sensitive
// evidence reference through the package default configuration. It never
// returns a CDN/public URL for a storage key: private objects resolve only to
// short-lived presigned GET URLs from the configured private bucket. KYC keys
// are rejected (they belong to a separate private bucket and authority).
func ResolvePrivateMediaReadURL(reference string) (string, error) {
	defaultMu.RLock()
	cfg := defaultCfg
	defaultMu.RUnlock()
	return ResolvePrivateMediaReadURLWithConfig(reference, cfg)
}

// ResolvePrivateMediaReadURLWithConfig resolves a private evidence reference.
// Resolution errors fail closed; external absolute URLs keep pass-through
// behavior, while storage keys/bucket/CDN URLs become fresh presigned GET URLs.
func ResolvePrivateMediaReadURLWithConfig(reference string, cfg Config) (string, error) {
	ref := strings.TrimSpace(reference)
	if ref == "" {
		return "", &MediaReferenceError{Reason: "empty reference"}
	}

	if u, err := url.Parse(ref); err == nil && u.IsAbs() {
		if key, ok := extractStorageKeyFromURL(u, cfg); ok {
			return resolvePrivateStorageKey(key, cfg)
		}
		if key, ok := cdnStorageKeyFromURL(u, cfg); ok {
			return resolvePrivateStorageKey(key, cfg)
		}
		// KYC keys belong to the separate private bucket authority.
		normalizedPath := strings.TrimPrefix(strings.ToLower(u.Path), "/")
		if normalizedPath == "kyc" || strings.HasPrefix(normalizedPath, "kyc/") {
			return "", fmt.Errorf("%w", ErrSensitiveMediaReference)
		}
		// Never pass through an S3/presigned URL that could not be parsed
		// against the configured private bucket: it may carry credentials or
		// stale signatures. Fail closed instead.
		if isAWSStorageURL(u) || u.Query().Get("X-Amz-Signature") != "" || u.Query().Get("X-Amz-Credential") != "" {
			return "", &MediaReferenceError{Reason: "unresolvable private storage reference"}
		}
		return ref, nil
	}

	if looksLikeStorageKey(ref) {
		return resolvePrivateStorageKey(ref, cfg)
	}

	return "", &MediaReferenceError{Reason: "expected storage key or absolute URL"}
}

// ResolvePrivateOptional is the nil-safe, fail-closed counterpart used by
// authorized private-evidence read surfaces. Unlike ResolveOptional it never
// falls back to the raw persisted reference on resolution failure.
func ResolvePrivateOptional(ref *string) *string {
	if ref == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*ref)
	if trimmed == "" {
		return nil
	}
	resolved, err := ResolvePrivateMediaReadURL(trimmed)
	if err != nil {
		return nil
	}
	return &resolved
}

// ResolvePrivateOptionalValue is the string-typed form of ResolvePrivateOptional.
func ResolvePrivateOptionalValue(s string) string {
	if resolved := ResolvePrivateOptional(&s); resolved != nil {
		return *resolved
	}
	return ""
}

func resolvePrivateStorageKey(key string, cfg Config) (string, error) {
	key = strings.TrimSpace(key)
	if !looksLikeStorageKey(key) {
		return "", &MediaReferenceError{Reason: "invalid storage key"}
	}
	// KYC objects live in a separate private bucket and authority; the general
	// media presigner must never mint URLs for them.
	normalized := strings.TrimPrefix(strings.ToLower(key), "/")
	if normalized == "kyc" || strings.HasPrefix(normalized, "kyc/") {
		return "", fmt.Errorf("%w", ErrSensitiveMediaReference)
	}
	if err := cfg.PresignCfg.Validate(); err != nil {
		return "", &MediaReferenceError{Reason: err.Error()}
	}
	return s3presign.PresignGET(cfg.PresignCfg, key, cfg.ReadTTL)
}

func isAWSStorageURL(u *url.URL) bool {
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return false
	}
	return strings.HasSuffix(host, ".amazonaws.com") ||
		(strings.HasPrefix(host, "s3.") && strings.HasSuffix(host, ".amazonaws.com"))
}

func cdnStorageKeyFromURL(u *url.URL, cfg Config) (string, bool) {
	if !isAbsoluteCDNURL(u, cfg.CDNBaseURL) {
		return "", false
	}
	cdn, err := url.Parse(strings.TrimSpace(cfg.CDNBaseURL))
	if err != nil {
		return "", false
	}
	basePath := strings.TrimRight(cdn.Path, "/")
	key := strings.TrimPrefix(u.Path, basePath)
	key = strings.TrimPrefix(key, "/")
	if key == "" {
		return "", false
	}
	return key, true
}

var versionedIdentityFileRE = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,127}\.(jpg|png)$`)

// IsOwnedVersionedIdentityKey reports whether ref is the versioned,
// caller-owned identity-media storage key for the given user:
//
//	avatar: images/avatars/{user_id}/{name}.jpg|.png
//	cover : images/profile-covers/{user_id}/{name}.jpg
//
// {name} is a single safe filename segment — never traversal (".." fails the
// first-character class), never a nested path — and the user-id segment must
// equal the caller's id, so no caller can claim another user's identity media
// or escape its own prefix. Cover is jpeg-only by design.
func IsOwnedVersionedIdentityKey(ref string, userID uuid.UUID, avatar bool) bool {
	parts := strings.Split(ref, "/")
	if len(parts) != 4 {
		return false
	}
	if parts[0] != "images" {
		return false
	}
	if avatar {
		if parts[1] != "avatars" {
			return false
		}
	} else {
		if parts[1] != "profile-covers" {
			return false
		}
		if !strings.HasSuffix(parts[3], ".jpg") {
			return false
		}
	}
	if parts[2] != userID.String() {
		return false
	}
	return versionedIdentityFileRE.MatchString(parts[3])
}

// NormalizeStorageReference converts legacy bucket URLs to storage keys while
// preserving valid external absolute URLs.
func NormalizeStorageReference(reference string) (string, error) {
	defaultMu.RLock()
	cfg := defaultCfg
	defaultMu.RUnlock()
	return NormalizeStorageReferenceWithConfig(reference, cfg)
}

// NormalizeStorageReferenceWithConfig normalizes a persisted reference to the
// canonical storage representation.
func NormalizeStorageReferenceWithConfig(reference string, cfg Config) (string, error) {
	ref := strings.TrimSpace(reference)
	if ref == "" {
		return "", &MediaReferenceError{Reason: "empty reference"}
	}
	if IsSensitiveMediaReference(ref) {
		return "", fmt.Errorf("%w", ErrSensitiveMediaReference)
	}

	if u, err := url.Parse(ref); err == nil && u.IsAbs() {
		if key, ok := extractStorageKeyFromURL(u, cfg); ok {
			return key, nil
		}
		if isAbsoluteCDNURL(u, cfg.CDNBaseURL) {
			key := strings.TrimPrefix(strings.TrimPrefix(u.Path, "/"), "/")
			if key == "" {
				return "", &MediaReferenceError{Reference: ref, Reason: "cdn URL missing object key"}
			}
			return key, nil
		}
		return ref, nil
	}

	if looksLikeStorageKey(ref) {
		return ref, nil
	}

	return "", &MediaReferenceError{Reference: ref, Reason: "expected storage key or absolute URL"}
}

func resolveStorageKey(key string, cfg Config) (string, error) {
	key = strings.TrimSpace(key)
	if !looksLikeStorageKey(key) {
		return "", &MediaReferenceError{Reference: key, Reason: "invalid storage key"}
	}
	if IsSensitiveStorageKey(key) {
		return "", fmt.Errorf("%w", ErrSensitiveMediaReference)
	}

	if cfg.CDNBaseURL != "" {
		return strings.TrimRight(cfg.CDNBaseURL, "/") + "/" + key, nil
	}
	if err := cfg.PresignCfg.Validate(); err != nil {
		return "", &MediaReferenceError{Reference: key, Reason: err.Error()}
	}
	return s3presign.PresignGET(cfg.PresignCfg, key, cfg.ReadTTL)
}

func extractStorageKeyFromURL(u *url.URL, cfg Config) (string, bool) {
	host := strings.ToLower(strings.TrimSpace(u.Host))
	if host == "" {
		return "", false
	}

	bucket := strings.ToLower(strings.TrimSpace(cfg.PresignCfg.Bucket))
	hostBucketPrefix := bucket + ".s3."
	hostLegacy := bucket + ".s3.amazonaws.com"
	pathStylePrefix := "s3."
	pathStyleLegacy := "s3.amazonaws.com"

	if strings.HasPrefix(host, hostBucketPrefix) && strings.HasSuffix(host, ".amazonaws.com") || host == hostLegacy {
		key := strings.TrimPrefix(u.Path, "/")
		if key == "" {
			return "", false
		}
		return key, true
	}

	if strings.HasPrefix(host, pathStylePrefix) && strings.HasSuffix(host, ".amazonaws.com") || host == pathStyleLegacy {
		segments := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
		if len(segments) < 2 || strings.TrimSpace(segments[0]) != bucket {
			return "", false
		}
		key := strings.Join(segments[1:], "/")
		if key == "" {
			return "", false
		}
		return key, true
	}

	return "", false
}

func isAbsoluteCDNURL(u *url.URL, cdnBaseURL string) bool {
	cdnBaseURL = strings.TrimRight(strings.TrimSpace(cdnBaseURL), "/")
	if cdnBaseURL == "" {
		return false
	}
	cdn, err := url.Parse(cdnBaseURL)
	if err != nil || !cdn.IsAbs() {
		return false
	}
	return strings.EqualFold(u.Scheme, cdn.Scheme) &&
		strings.EqualFold(u.Host, cdn.Host) &&
		strings.HasPrefix(u.Path, cdn.Path)
}

func looksLikeStorageKey(ref string) bool {
	if strings.Contains(ref, "://") {
		return false
	}
	if strings.HasPrefix(ref, "/") || strings.HasPrefix(ref, "\\") {
		return false
	}
	if strings.Contains(ref, `\`) {
		return false
	}
	if strings.Contains(ref, "..") {
		return false
	}
	cleaned := path.Clean(ref)
	return cleaned != "." && cleaned == ref
}
