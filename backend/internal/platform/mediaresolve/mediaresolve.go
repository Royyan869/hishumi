package mediaresolve

import (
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
	if e.Reference == "" {
		return fmt.Sprintf("invalid media reference: %s", e.Reason)
	}
	return fmt.Sprintf("invalid media reference %q: %s", e.Reference, e.Reason)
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
	if resolved, err := ResolveMediaReadURL(trimmed); err == nil {
		return &resolved
	}
	return &trimmed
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
