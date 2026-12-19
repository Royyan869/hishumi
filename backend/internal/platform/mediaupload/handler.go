// Package mediaupload provides the general-purpose presigned S3 upload-URL
// endpoint for non-KYC media (avatars, content images, product photos, videos).
//
// KYC documents use a separate endpoint in the governance/verification domain
// that applies stricter validation (doc-type allow-list, kyc/ key prefix,
// shorter TTL, private bucket).
package mediaupload

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/internal/platform/s3presign"
	"github.com/hishumi/backend/pkg/db"
)

// MediaUploadTTL is the lifetime of a general presigned PUT URL.
const MediaUploadTTL = 15 * time.Minute

// allowedContentTypes maps supported MIME types to their file extensions.
var allowedContentTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
	"video/mp4":  ".mp4",
}

// allowedFolders is the exact set of domain-namespaced S3 key prefixes the
// mobile client may request. One prefix per domain owned the objects under
// it; flat images//videos roots are rejected. Prevents path traversal via
// unexpected folder values.
//
// KYC and private evidence namespaces are intentionally absent: KYC uploads
// go through the dedicated Verification endpoint, and the evidence namespaces
// remain closed until an ownership/access policy exists. Unknown namespaces
// fail closed.
var allowedFolders = map[string]bool{
	"images/content":  true,
	"images/commerce": true,
	"images/chat":     true,
	"videos/content":  true,
	"videos/commerce": true,
	"videos/chat":     true,
}

const allowedFoldersMessage = "folder must be one of images/content, images/commerce, images/chat, videos/content, videos/commerce, or videos/chat"

// UploadURLRequest is the request body for POST /api/v1/media/upload-url.
type UploadURLRequest struct {
	// ContentType is the MIME type of the file being uploaded.
	ContentType string `json:"content_type" binding:"required"`
	// Folder is the domain-namespaced S3 key prefix, e.g.
	// "images/content" or "videos/commerce".
	Folder string `json:"folder" binding:"required"`
	// StorageKey, when provided, must be a canonical owned key (versioned
	// identity keys images/avatars/{user_id}/{version}.jpg|.png and
	// images/profile-covers/{user_id}/{version}.jpg, fixed
	// images/stores/{user_id}.jpg, or an owned commerce media key).
	// When omitted, a timestamped key is minted server-side.
	StorageKey string `json:"storage_key"`
	// CreationIntentID, when provided, records a media_staging row so the
	// orphan reconciliation worker treats this object as LIVE until the
	// staging row expires or the matching create consumes it. The mobile
	// CreationLifecycleManager always sends its intent id here.
	CreationIntentID string `json:"creation_intent_id"`
}

// UploadURLResponse is returned by the upload-url endpoint.
type UploadURLResponse struct {
	// StorageKey is the S3 object key. Store this in the DB.
	StorageKey string `json:"storage_key"`
	// UploadURL is the presigned PUT URL. PUT the file bytes here.
	UploadURL string `json:"upload_url"`
	// RequiredHeaders are the headers the client MUST send with the PUT.
	// The server decides them from the key namespace; the client cannot opt
	// out. For create-once keys this carries {"If-None-Match":"*"}. It is
	// omitted for replacement uploads (the fixed store key).
	RequiredHeaders map[string]string `json:"required_headers,omitempty"`
	// ExpiresAt is the presigned URL expiry.
	ExpiresAt time.Time `json:"expires_at"`
	// ReadURL is the canonical media read URL resolved by mediaresolve:
	// the CloudFront CDN URL when configured, otherwise a presigned GET.
	ReadURL string `json:"read_url"`
}

// Handler handles the general media upload-url endpoint.
type Handler struct {
	presignCfg s3presign.Config
	log        *zap.Logger
	// db is optional: when set AND creation_intent_id is supplied, the
	// handler records a media_staging row (orphan-worker live marker).
	db interface {
		WithTx(ctx context.Context, fn func(tx db.Tx) error) error
	}
	// attachedCreativeMediaKey makes attached creative media objects
	// immutable: a key already referenced by promotion_creative_media_assets
	// cannot be re-presigned. This is defense in depth on top of the
	// create-once conditional PUT. REQUIRED in production (see Validate): a
	// fixed-key upload must never be treated as unattached merely because the
	// checker is missing. Unit tests that do not exercise the fixed-key path
	// may omit it; tests that do must install an explicit fake.
	attachedCreativeMediaKey func(ctx context.Context, storageKey string) (bool, error)
}

// MediaStagingTTL is how long a staged creation-media object stays protected
// from orphan reclaim. Generous on purpose: a retryable intent may sit on the
// status card for days; after expiry the create path rejects the stale URL
// (MEDIA_STAGING_EXPIRED) and the client re-uploads under a fresh staging row.
const MediaStagingTTL = 7 * 24 * time.Hour

// NewHandler creates a media upload handler. Read URLs are resolved by the
// shared mediaresolve authority (configured once at bootstrap) — the handler
// holds no CDN base of its own.
func NewHandler(cfg s3presign.Config, log *zap.Logger) *Handler {
	if log == nil {
		log = zap.NewNop()
	}
	return &Handler{
		presignCfg: cfg,
		log:        log,
	}
}

// SetDB wires the database used for media_staging claims. Optional: without
// it, creation_intent_id is accepted but not persisted (legacy behavior).
func (h *Handler) SetDB(database interface {
	WithTx(ctx context.Context, fn func(tx db.Tx) error) error
}) {
	h.db = database
}

// SetAttachedCreativeMediaKeyChecker wires the reference check that
// makes attached external-advertisement creative objects immutable. REQUIRED in
// production: Validate rejects a handler without it, and the fixed-key
// upload path fails closed (503) when it is missing. Tests that exercise
// the fixed-key path must install an explicit fake; tests for other paths
// may omit it.
func (h *Handler) SetAttachedCreativeMediaKeyChecker(
	checker func(ctx context.Context, storageKey string) (bool, error),
) {
	h.attachedCreativeMediaKey = checker
}

// Validate reports whether the handler is fully configured for production
// registration. The attached creative media checker is REQUIRED:
// without it a fixed-key upload could be treated as unattached. Callers
// must fail startup when this returns an error instead of registering a
// partially configured handler.
func (h *Handler) Validate() error {
	if h.attachedCreativeMediaKey == nil {
		return fmt.Errorf("mediaupload: attached creative media checker is required")
	}
	return nil
}

// upsertStaging records (or refreshes) the live marker for one staged key.
func (h *Handler) upsertStaging(ctx context.Context, userID uuid.UUID, intentID, storageKey string) error {
	if h.db == nil || intentID == "" {
		return nil
	}
	return h.db.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO media_staging (storage_key, user_id, intent_id, created_at, expires_at)
			VALUES ($1, $2, $3, NOW(), NOW() + $4::interval)
			ON CONFLICT (storage_key) DO UPDATE
			SET intent_id = EXCLUDED.intent_id,
			    user_id = EXCLUDED.user_id,
			    expires_at = EXCLUDED.expires_at
		`, storageKey, userID, intentID, fmt.Sprintf("%d hours", int(MediaStagingTTL.Hours())))
		return err
	})
}

// RequestUploadURL handles POST /api/v1/media/upload-url.
//
// Returns a presigned PUT URL the client can use to upload media directly to
// S3. AWS credentials never leave the server.
//
// Returns:
//   - 200: {storage_key, upload_url, expires_at, read_url}
//   - 400: invalid content_type or folder
//   - 503: AWS not configured
func (h *Handler) RequestUploadURL(c *gin.Context) {
	ctx := c.Request.Context()
	userID, ok := middleware.MustGetUserIDFromContext(c)
	if !ok {
		return
	}

	if h.presignCfg.AccessKey == "" {
		h.log.Error("media upload-url: AWS not configured")
		response.Error(c, 503, "UPLOAD_NOT_CONFIGURED", "Media upload service not configured")
		return
	}

	var req UploadURLRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}

	if _, ok := allowedContentTypes[req.ContentType]; !ok {
		response.Error(c, 400, "INVALID_CONTENT_TYPE",
			"content_type must be image/jpeg, image/png, image/webp, image/gif, or video/mp4")
		return
	}

	storageKey := req.StorageKey
	if storageKey != "" {
		// Fixed/versioned-key upload: validate ownership against the canonical
		// allowlist so a caller can never claim another user's identity or
		// store key. The folder hint is irrelevant here (no key is minted)
		// and is not validated — the supplied key itself is the authority.
		// KYC and private evidence keys are rejected by this allowlist.
		if err := validateFixedStorageKey(storageKey, req.ContentType, userID); err != nil {
			response.Error(c, 400, "INVALID_STORAGE_KEY", err.Error())
			return
		}
		if h.attachedCreativeMediaKey == nil {
			h.log.Error("media upload-url: attached-key checker not configured",
				zap.String("user_id", userID.String()))
			response.Error(c, 503, "UPLOAD_VALIDATION_UNAVAILABLE", "Media validation service unavailable")
			return
		}
		attached, checkErr := h.attachedCreativeMediaKey(ctx, storageKey)
		if checkErr != nil {
			h.log.Error("media upload-url: attached-key check failed",
				zap.String("user_id", userID.String()), zap.Error(checkErr))
			response.Error(c, 503, "UPLOAD_VALIDATION_UNAVAILABLE", "Media validation service unavailable")
			return
		}
		if attached {
			response.Error(c, 400, "STORAGE_KEY_IMMUTABLE",
				"This media object is already attached and cannot be re-uploaded")
			return
		}
	} else {
		if !allowedFolders[req.Folder] {
			response.Error(c, 400, "INVALID_FOLDER", allowedFoldersMessage)
			return
		}
		ts := time.Now().UnixMilli()
		ext := allowedContentTypes[req.ContentType]
		storageKey = fmt.Sprintf("%s/%d_%s%s", req.Folder, ts, userID, ext)
	}

	// Creation-lifecycle staging: positive live-marker for the orphan worker.
	// Failure here must not block the presign itself (upload still works; the
	// object simply stays unstaged and the worker will never delete it).
	if req.CreationIntentID != "" {
		if err := h.upsertStaging(ctx, userID, req.CreationIntentID, storageKey); err != nil {
			h.log.Warn("media upload-url: staging upsert failed",
				zap.String("storage_key", storageKey), zap.Error(err))
		}
	}

	// Create-once contract (shared media authority):
	//   - Server-minted content/commerce/chat keys and versioned identity
	//     keys are create-once. The presigned PUT is conditional on
	//     the object not existing, so a URL issued before attach cannot be
	//     reused to overwrite the validated object after attach.
	//   - The fixed store photo key intentionally supports replacement, so it
	//     keeps the plain PUT contract.
	// The server derives this from the key itself; there is no client field
	// that can opt out.
	var (
		uploadURL       string
		requiredHeaders map[string]string
		err             error
	)
	if isCreateOnceStorageKey(storageKey) {
		uploadURL, err = s3presign.PresignPUTIfNoneMatch(h.presignCfg, storageKey, req.ContentType, MediaUploadTTL)
		requiredHeaders = map[string]string{"If-None-Match": "*"}
	} else {
		uploadURL, err = s3presign.PresignPUT(h.presignCfg, storageKey, req.ContentType, MediaUploadTTL)
	}
	if err != nil {
		h.log.Error("media upload-url: presign failed",
			zap.String("user_id", userID.String()), zap.Error(err))
		response.InternalServerError(c, "Failed to generate upload URL")
		return
	}

	// ONE read-URL authority: mediaresolve projects the fresh storage key
	// onto the canonical read URL (CDN when configured, presigned GET
	// otherwise) — the same rule every read surface uses. Unreachable
	// error path: the 503 gate above plus a successful PresignPUT prove
	// the resolver config is complete for this key.
	readURL, resolveErr := mediaresolve.ResolveMediaReadURL(storageKey)
	if resolveErr != nil {
		h.log.Error("media upload-url: read url resolution failed",
			zap.String("user_id", userID.String()),
			zap.String("storage_key", storageKey), zap.Error(resolveErr))
		response.InternalServerError(c, "Failed to resolve read URL")
		return
	}

	response.Success(c, UploadURLResponse{
		StorageKey:      storageKey,
		UploadURL:       uploadURL,
		RequiredHeaders: requiredHeaders,
		ExpiresAt:       time.Now().Add(MediaUploadTTL),
		ReadURL:         readURL,
	})
}

// canonicalFixedKeyMessage is the shared rejection message pinned by the
// mediaupload contract tests.
const canonicalFixedKeyMessage = "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key"

// isCreateOnceStorageKey reports whether the canonical upload contract for the
// key is create-once. The fixed store photo key is the ONLY key that
// intentionally supports replacement ("auto-replace old file if exists"); every
// other key the endpoint can mint or accept is unique per upload (server-minted
// timestamped content/commerce/chat keys and versioned identity
// keys). The presign handler uses this to sign If-None-Match: * for create-once
// keys, so a client cannot replace the object after its first successful PUT
// (server-side processors such as the video Lambda are a separate authority).
//
// The key itself is the authority: the client has no field to disable the
// condition. Keys are validated by validateFixedStorageKey before this runs.
func isCreateOnceStorageKey(storageKey string) bool {
	return !isReplacementStorageKey(storageKey)
}

// isReplacementStorageKey is the exact replacement exception: the fixed store
// photo key images/stores/{user_id}.jpg. That key's product contract is
// "replace the existing photo", so it must keep the plain PUT contract.
func isReplacementStorageKey(storageKey string) bool {
	return strings.HasPrefix(storageKey, "images/stores/") && strings.HasSuffix(storageKey, ".jpg")
}

// validateFixedStorageKey enforces the canonical key contract:
//   - images/avatars/{user_id}/{version}.jpg|.png  — versioned immutable identity object, caller-owned
//   - images/stores/{user_id}.jpg                  — fixed jpeg only, caller-owned (store lifecycle)
//   - images/profile-covers/{user_id}/{version}.jpg — versioned immutable identity object, jpeg, caller-owned
//   - owned commerce media key                      — videos/{ts}_{user_id}.(mp4|ext) with
//     optional _poster.jpg suffix, caller-owned
//
// Identity media is deliberately versioned (an upload mints a new immutable
// object and URL), so CDN/browser caches can never serve stale bytes — the
// previous fixed avatars/{id}.jpg and profile-covers/{id}.jpg namespace is
// dead on write. Any other key (cross-user, legacy images/covers/, traversal,
// wrong prefix, wrong MIME for a fixed image) is rejected.
func validateFixedStorageKey(key, contentType string, userID uuid.UUID) error {
	id := userID.String()

	switch {
	case strings.HasPrefix(key, "images/avatars/"):
		if !mediaresolve.IsOwnedVersionedIdentityKey(key, userID, true) {
			return fmt.Errorf("%s", canonicalFixedKeyMessage)
		}
		if contentType != "image/jpeg" && contentType != "image/png" {
			return fmt.Errorf("identity avatar uploads must use image/jpeg or image/png")
		}
		return nil

	case strings.HasPrefix(key, "images/stores/") && strings.HasSuffix(key, ".jpg"):
		if key != "images/stores/"+id+".jpg" {
			return fmt.Errorf("%s", canonicalFixedKeyMessage)
		}
		if contentType != "image/jpeg" {
			return fmt.Errorf("fixed image uploads must use image/jpeg")
		}
		return nil

	case strings.HasPrefix(key, "images/profile-covers/"):
		if !mediaresolve.IsOwnedVersionedIdentityKey(key, userID, false) {
			return fmt.Errorf("%s", canonicalFixedKeyMessage)
		}
		if contentType != "image/jpeg" {
			return fmt.Errorf("identity cover uploads must use image/jpeg")
		}
		return nil

	case isOwnedCommerceMediaKey(key, id):
		return nil

	default:
		return fmt.Errorf("%s", canonicalFixedKeyMessage)
	}
}

// ValidateOwnedCreativeMediaKey enforces the exact creative namespace
// for External Advertisement media. The caller may only attach an object it owns,
// minted by the generic upload path in the matching commerce folder.
func ValidateOwnedCreativeMediaKey(key string, userID uuid.UUID, mediaType string) error {
	key = strings.TrimSpace(key)
	if key == "" || strings.Contains(key, "..") || strings.Contains(key, `\`) {
		return fmt.Errorf("invalid external advertisement storage_key")
	}
	if !isOwnedCommerceMediaKey(key, userID.String()) {
		return fmt.Errorf("storage_key must be an owned commerce media object")
	}
	lower := strings.ToLower(key)
	switch mediaType {
	case "image":
		if !strings.HasPrefix(key, "images/commerce/") {
			return fmt.Errorf("image storage_key must use the images/commerce namespace")
		}
		for _, ext := range []string{".jpg", ".png", ".webp", ".gif"} {
			if strings.HasSuffix(lower, ext) {
				return nil
			}
		}
		return fmt.Errorf("image storage_key must end with .jpg, .png, .webp, or .gif")
	case "video":
		if !strings.HasPrefix(key, "videos/commerce/") || !strings.HasSuffix(lower, ".mp4") {
			return fmt.Errorf("video storage_key must be an .mp4 object in the videos/commerce namespace")
		}
		return nil
	default:
		return fmt.Errorf("invalid media type")
	}
}

// isOwnedCommerceMediaKey matches owned COMMERCE media keys minted by the
// generic upload path: {folder}/{ts}_{userID}{ext} with an optional
// _poster.jpg suffix (video poster frame). Only the commerce namespace is
// accepted: content/chat/evidence/KYC keys are never attachable through the
// generic fixed-key path, so a crafted `kyc/...` key can never be presigned
// against the general media bucket.
func isOwnedCommerceMediaKey(key, userID string) bool {
	base := key
	if strings.HasSuffix(base, "_poster.jpg") {
		base = strings.TrimSuffix(base, "_poster.jpg")
	}
	if !strings.HasPrefix(base, "images/commerce/") && !strings.HasPrefix(base, "videos/commerce/") {
		return false
	}
	// {folder}/{millis}_{userID}{ext}
	idx := strings.LastIndex(base, "_")
	if idx <= 0 {
		return false
	}
	prefix := base[:idx]
	suffix := base[idx+1:]
	if !strings.HasPrefix(suffix, userID) {
		return false
	}
	if !strings.Contains(prefix, "/") {
		return false
	}
	// Extension must be one of the allowed media extensions.
	for _, ext := range []string{".jpg", ".png", ".webp", ".gif", ".mp4"} {
		if strings.HasSuffix(suffix, ext) {
			return true
		}
	}
	return false
}
