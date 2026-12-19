package mediaupload

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/internal/platform/s3presign"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TestMain configures the shared mediaresolve authority with the canonical
// test CDN base before any handler runs: read_url is resolved by
// mediaresolve (CDN when configured, presigned GET otherwise), exactly like
// every production read surface.
func TestMain(m *testing.M) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{
		PresignCfg: s3presign.Config{
			Region:    "ap-southeast-1",
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
			Bucket:    "hishumi-uploads",
		},
		CDNBaseURL: "https://cdn.example.com/media",
	})
	os.Exit(m.Run())
}

func TestRequestUploadURL_UsesFixedSellerStoreKey(t *testing.T) {
	gin.SetMode(gin.TestMode)

	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")
	handler := NewHandler(
		s3presign.Config{
			Region:    "ap-southeast-1",
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
			Bucket:    "hishumi-uploads",
		},
		zap.NewNop(),
	)
	unattachedCheckerForTest(handler)

	router := gin.New()
	router.POST("/media/upload-url", func(c *gin.Context) {
		c.Set("user_id", userID)
		handler.RequestUploadURL(c)
	})

	body, err := json.Marshal(UploadURLRequest{
		ContentType: "image/jpeg",
		Folder:      "images/content",
		StorageKey:  "images/stores/" + userID.String() + ".jpg",
	})
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
	}

	var resp response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	data, ok := resp.Data.(map[string]any)
	if !ok {
		t.Fatalf("data type = %T; want map", resp.Data)
	}

	if got := data["storage_key"]; got != "images/stores/"+userID.String()+".jpg" {
		t.Fatalf("storage_key = %v; want canonical seller key", got)
	}
	if got := data["read_url"]; got != "https://cdn.example.com/media/images/stores/"+userID.String()+".jpg" {
		t.Fatalf("read_url = %v; want stable CDN URL", got)
	}
	if _, exists := data["public_url"]; exists {
		t.Fatalf("public_url must NOT be present — converged to read_url only, got %v", data["public_url"])
	}
}

func TestRequestUploadURL_UsesOwnedVersionedProfileCoverKey(t *testing.T) {
	gin.SetMode(gin.TestMode)

	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")
	handler := NewHandler(
		s3presign.Config{
			Region:    "ap-southeast-1",
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
			Bucket:    "hishumi-uploads",
		},
		zap.NewNop(),
	)
	unattachedCheckerForTest(handler)

	router := gin.New()
	router.POST("/media/upload-url", func(c *gin.Context) {
		c.Set("user_id", userID)
		handler.RequestUploadURL(c)
	})

	body, err := json.Marshal(UploadURLRequest{
		ContentType: "image/jpeg",
		Folder:      "images/content",
		StorageKey:  "images/profile-covers/" + userID.String() + "/1699999999999.jpg",
	})
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
	}

	var resp response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	data, ok := resp.Data.(map[string]any)
	if !ok {
		t.Fatalf("data type = %T; want map", resp.Data)
	}

	if got := data["storage_key"]; got != "images/profile-covers/"+userID.String()+"/1699999999999.jpg" {
		t.Fatalf("storage_key = %v; want versioned profile cover key", got)
	}
	if got := data["read_url"]; got != "https://cdn.example.com/media/images/profile-covers/"+userID.String()+"/1699999999999.jpg" {
		t.Fatalf("read_url = %v; want stable CDN URL", got)
	}
	if _, exists := data["public_url"]; exists {
		t.Fatalf("public_url must NOT be present — converged to read_url only, got %v", data["public_url"])
	}
}

func TestRequestUploadURL_RejectsUnauthenticatedRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)

	handler := NewHandler(
		s3presign.Config{
			Region:    "ap-southeast-1",
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
			Bucket:    "hishumi-uploads",
		},
		zap.NewNop(),
	)
	unattachedCheckerForTest(handler)

	router := gin.New()
	router.POST("/media/upload-url", handler.RequestUploadURL)

	body, err := json.Marshal(UploadURLRequest{
		ContentType: "image/jpeg",
		Folder:      "images/content",
		StorageKey:  "images/stores/test-user.jpg",
	})
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
	}
}

func TestRequestUploadURL_RejectsInvalidOwnedIdentityAndCommerceKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)

	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")
	handler := NewHandler(
		s3presign.Config{
			Region:    "ap-southeast-1",
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
			Bucket:    "hishumi-uploads",
		},
		zap.NewNop(),
	)
	unattachedCheckerForTest(handler)

	cases := []struct {
		name        string
		storageKey  string
		contentType string
		wantCode    string
		wantMessage string
	}{
		{
			name:        "store key owned by another user",
			storageKey:  "images/stores/another-user.jpg",
			contentType: "image/jpeg",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
		{
			name:        "cover key owned by another user",
			storageKey:  "images/profile-covers/another-user.jpg",
			contentType: "image/jpeg",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
		{
			name:        "avatar key owned by another user",
			storageKey:  "images/avatars/another-user.jpg",
			contentType: "image/jpeg",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
		{
			name:        "legacy cover path",
			storageKey:  "images/covers/" + userID.String() + ".jpg",
			contentType: "image/jpeg",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
		{
			name:        "traversal-like path",
			storageKey:  "images/stores/../secrets.jpg",
			contentType: "image/jpeg",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
		{
			name:        "non-store prefix",
			storageKey:  "stores/" + userID.String() + ".jpg",
			contentType: "image/jpeg",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
		{
			name:        "avatar key with unsupported mime",
			storageKey:  "images/avatars/" + userID.String() + "/1699999999999.jpg",
			contentType: "application/pdf",
			wantCode:    "INVALID_CONTENT_TYPE",
			wantMessage: "content_type must be image/jpeg, image/png, image/webp, image/gif, or video/mp4",
		},
		{
			name:        "store key cannot use png mime",
			storageKey:  "images/stores/" + userID.String() + ".jpg",
			contentType: "image/png",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "fixed image uploads must use image/jpeg",
		},
		{
			name:        "cover key cannot use avatar metadata mime",
			storageKey:  "images/profile-covers/" + userID.String() + "/1699999999999.jpg",
			contentType: "image/png",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "identity cover uploads must use image/jpeg",
		},
		{
			name:        "avatar key owned by another user (versioned)",
			storageKey:  "images/avatars/another-user/1699999999999.jpg",
			contentType: "image/jpeg",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
		{
			name:        "avatar key traversal escape",
			storageKey:  "images/avatars/" + userID.String() + "/../../etc/passwd.jpg",
			contentType: "image/jpeg",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
		{
			name:        "cover key with png extension",
			storageKey:  "images/profile-covers/" + userID.String() + "/1699999999999.png",
			contentType: "image/png",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
		{
			name:        "avatar key with nested path",
			storageKey:  "images/avatars/" + userID.String() + "/subdir/1699999999999.jpg",
			contentType: "image/jpeg",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
		{
			name:        "legacy fixed avatar key is rejected on write",
			storageKey:  "images/avatars/" + userID.String() + ".jpg",
			contentType: "image/jpeg",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
		{
			name:        "legacy fixed cover key is rejected on write",
			storageKey:  "images/profile-covers/" + userID.String() + ".jpg",
			contentType: "image/jpeg",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
		{
			name:        "commerce image key owned by another user",
			storageKey:  "images/commerce/1712345678901_" + uuid.New().String() + ".jpg",
			contentType: "image/jpeg",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
		{
			name:        "commerce video key owned by another user",
			storageKey:  "videos/commerce/1712345678901_" + uuid.New().String() + ".mp4",
			contentType: "video/mp4",
			wantCode:    "INVALID_STORAGE_KEY",
			wantMessage: "storage_key must match images/avatars/{user_id}/{version}.jpg or .png, images/stores/{user_id}.jpg, images/profile-covers/{user_id}/{version}.jpg, or an owned commerce media key",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.POST("/media/upload-url", func(c *gin.Context) {
				c.Set("user_id", userID)
				handler.RequestUploadURL(c)
			})

			body, err := json.Marshal(UploadURLRequest{
				ContentType: tc.contentType,
				Folder:      "images/content",
				StorageKey:  tc.storageKey,
			})
			if err != nil {
				t.Fatalf("failed to marshal request: %v", err)
			}

			req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
			}

			var resp response.Response
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("failed to parse response: %v", err)
			}
			if resp.Error == nil || resp.Error.Code != tc.wantCode {
				t.Fatalf("error code = %v; want %s", resp.Error, tc.wantCode)
			}
			if resp.Error.Message != tc.wantMessage {
				t.Fatalf("error message = %q; want %q", resp.Error.Message, tc.wantMessage)
			}
		})
	}
}

func TestRequestUploadURL_UsesOwnedVersionedIdentityKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)

	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")
	handler := NewHandler(
		s3presign.Config{
			Region:    "ap-southeast-1",
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
			Bucket:    "hishumi-uploads",
		},
		zap.NewNop(),
	)
	unattachedCheckerForTest(handler)

	cases := []struct {
		name       string
		storageKey string
	}{
		{
			name:       "jpeg avatar key",
			storageKey: "images/avatars/" + userID.String() + "/1699999999999.jpg",
		},
		{
			name:       "png avatar key",
			storageKey: "images/avatars/" + userID.String() + "/1699999999999.png",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.POST("/media/upload-url", func(c *gin.Context) {
				c.Set("user_id", userID)
				handler.RequestUploadURL(c)
			})

			body, err := json.Marshal(UploadURLRequest{
				ContentType: "image/png",
				Folder:      "images/content",
				StorageKey:  tc.storageKey,
			})
			if err != nil {
				t.Fatalf("failed to marshal request: %v", err)
			}

			req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			router.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
			}

			var resp response.Response
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("failed to parse response: %v", err)
			}
			data, ok := resp.Data.(map[string]any)
			if !ok {
				t.Fatalf("data type = %T; want map", resp.Data)
			}
			if got := data["storage_key"]; got != tc.storageKey {
				t.Fatalf("storage_key = %v; want %s", got, tc.storageKey)
			}
		})
	}
}

func TestRequestUploadURL_UsesOwnedCommercePosterKey(t *testing.T) {
	gin.SetMode(gin.TestMode)

	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")
	handler := NewHandler(
		s3presign.Config{
			Region:    "ap-southeast-1",
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
			Bucket:    "hishumi-uploads",
		},
		zap.NewNop(),
	)
	unattachedCheckerForTest(handler)

	router := gin.New()
	router.POST("/media/upload-url", func(c *gin.Context) {
		c.Set("user_id", userID)
		handler.RequestUploadURL(c)
	})

	storageKey := "videos/commerce/1712345678901_" + userID.String() + ".mp4_poster.jpg"
	body, err := json.Marshal(UploadURLRequest{
		ContentType: "image/jpeg",
		Folder:      "images/content",
		StorageKey:  storageKey,
	})
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
	}

	var resp response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	data, ok := resp.Data.(map[string]any)
	if !ok {
		t.Fatalf("data type = %T; want map", resp.Data)
	}
	if got := data["storage_key"]; got != storageKey {
		t.Fatalf("storage_key = %v; want %s", got, storageKey)
	}
}

func TestRequestUploadURL_GenericImageAndVideoKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")
	handler := NewHandler(
		s3presign.Config{Region: "ap-southeast-1", AccessKey: "test-access-key", SecretKey: "test-secret-key", Bucket: "hishumi-uploads"},
		zap.NewNop(),
	)
	unattachedCheckerForTest(handler)
	cases := []struct {
		name        string
		folder      string
		contentType string
	}{
		{name: "generic image jpeg", folder: "images/content", contentType: "image/jpeg"},
		{name: "generic image png", folder: "images/content", contentType: "image/png"},
		{name: "generic video mp4", folder: "videos/commerce", contentType: "video/mp4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.POST("/media/upload-url", func(c *gin.Context) {
				c.Set("user_id", userID)
				handler.RequestUploadURL(c)
			})
			body, _ := json.Marshal(UploadURLRequest{ContentType: tc.contentType, Folder: tc.folder})
			req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
			}
			var resp response.Response
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("parse: %v", err)
			}
			data := resp.Data.(map[string]any)
			if got := data["storage_key"]; got == nil || !strings.HasPrefix(got.(string), tc.folder+"/") {
				t.Fatalf("storage_key = %v; want prefix %s/", got, tc.folder)
			}
			if got := data["read_url"]; got == nil || !strings.Contains(got.(string), "cdn.example.com/media/") {
				t.Fatalf("read_url = %v; want CDN", got)
			}
			if _, exists := data["public_url"]; exists {
				t.Fatalf("public_url must NOT be present")
			}
			if _, exists := data["upload_url"]; !exists {
				t.Fatalf("upload_url missing")
			}
			if _, exists := data["expires_at"]; !exists {
				t.Fatalf("expires_at missing")
			}
		})
	}
}

func TestRequestUploadURL_ReadURLCanonical_NoPublicURL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")
	handler := NewHandler(
		s3presign.Config{Region: "ap-southeast-1", AccessKey: "test-access-key", SecretKey: "test-secret-key", Bucket: "hishumi-uploads"},
		zap.NewNop(),
	)
	unattachedCheckerForTest(handler)
	router := gin.New()
	router.POST("/media/upload-url", func(c *gin.Context) {
		c.Set("user_id", userID)
		handler.RequestUploadURL(c)
	})
	body, _ := json.Marshal(UploadURLRequest{ContentType: "image/jpeg", Folder: "images/content"})
	req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	var resp response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse: %v", err)
	}
	raw := w.Body.String()
	if strings.Contains(raw, "public_url") {
		t.Fatalf("response must NOT contain public_url; got %s", raw)
	}
	if !strings.Contains(raw, "read_url") {
		t.Fatalf("response must contain read_url; got %s", raw)
	}
	data := resp.Data.(map[string]any)
	if _, ok := data["read_url"]; !ok {
		t.Fatalf("read_url missing")
	}
}

// TestNoDeleteMediaEndpoint_OwnerDecisionLocked documents the locked owner
// decision from STAGE 4F-1: cover (and general media) REMOVAL clears the
// database reference only. No /media/delete-url endpoint is implemented and
// no presigned DELETE is minted. This test replaces the earlier delete-url
// contract tests (which described a design that was explicitly rejected) and
// locks the decision so a future implementation cannot silently reintroduce
// the endpoint without revisiting it.
func TestValidateOwnedCreativeMediaKey(t *testing.T) {
	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")
	imageKey := "images/commerce/1712345678901_" + userID.String() + ".jpg"
	videoKey := "videos/commerce/1712345678901_" + userID.String() + ".mp4"

	require.NoError(t, ValidateOwnedCreativeMediaKey(imageKey, userID, "image"))
	require.NoError(t, ValidateOwnedCreativeMediaKey(videoKey, userID, "video"))

	cases := []struct {
		name      string
		key       string
		mediaType string
	}{
		{"other user's image", "images/commerce/1712345678901_" + uuid.New().String() + ".jpg", "image"},
		{"content folder", "images/content/1712345678901_" + userID.String() + ".jpg", "image"},
		{"wrong extension", "images/commerce/1712345678901_" + userID.String() + ".mp4", "image"},
		{"video in image folder", "images/commerce/1712345678901_" + userID.String() + ".mp4", "video"},
		{"traversal", "images/commerce/../1712345678901_" + userID.String() + ".jpg", "image"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateOwnedCreativeMediaKey(tc.key, userID, tc.mediaType); err == nil {
				t.Fatalf("expected rejection for %q (%s)", tc.key, tc.mediaType)
			}
		})
	}
}

func TestRequestUploadURL_RejectsReuploadOfAttachedExternalProductKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")
	handler := NewHandler(
		s3presign.Config{Region: "ap-southeast-1", AccessKey: "test-access-key", SecretKey: "test-secret-key", Bucket: "hishumi-uploads"},
		zap.NewNop(),
	)
	unattachedCheckerForTest(handler)
	handler.SetAttachedCreativeMediaKeyChecker(func(context.Context, string) (bool, error) {
		return true, nil
	})
	router := gin.New()
	router.POST("/media/upload-url", func(c *gin.Context) {
		c.Set("user_id", userID)
		handler.RequestUploadURL(c)
	})
	storageKey := "images/commerce/1712345678901_" + userID.String() + ".jpg"
	body, _ := json.Marshal(UploadURLRequest{
		ContentType: "image/jpeg",
		Folder:      "images/commerce",
		StorageKey:  storageKey,
	})
	req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
	}
	var resp response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if resp.Error == nil || resp.Error.Code != "STORAGE_KEY_IMMUTABLE" {
		t.Fatalf("error = %#v; want STORAGE_KEY_IMMUTABLE", resp.Error)
	}
}

func TestRequestUploadURL_AttachedKeyCheckFailureFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")
	handler := NewHandler(
		s3presign.Config{Region: "ap-southeast-1", AccessKey: "test-access-key", SecretKey: "test-secret-key", Bucket: "hishumi-uploads"},
		zap.NewNop(),
	)
	unattachedCheckerForTest(handler)
	handler.SetAttachedCreativeMediaKeyChecker(func(context.Context, string) (bool, error) {
		return false, context.DeadlineExceeded
	})
	router := gin.New()
	router.POST("/media/upload-url", func(c *gin.Context) {
		c.Set("user_id", userID)
		handler.RequestUploadURL(c)
	})
	body, _ := json.Marshal(UploadURLRequest{
		ContentType: "image/jpeg",
		Folder:      "images/commerce",
		StorageKey:  "images/commerce/1712345678901_" + userID.String() + ".jpg",
	})
	req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
	}
}

func TestNoDeleteMediaEndpoint_OwnerDecisionLocked(t *testing.T) {
	source, err := os.ReadFile("../../../cmd/core_server/routes_core.go")
	if err != nil {
		t.Fatalf("failed to read routes_core.go: %v", err)
	}
	text := strings.ReplaceAll(string(source), "\r\n", "\n")

	if strings.Contains(text, `"/media/delete-url"`) {
		t.Fatal("delete-url route must NOT be registered per locked owner decision (STAGE 4F-1)")
	}

	handlerSource, err := os.ReadFile("handler.go")
	if err != nil {
		t.Fatalf("failed to read handler.go: %v", err)
	}
	handlerText := strings.ReplaceAll(string(handlerSource), "\r\n", "\n")
	if strings.Contains(handlerText, "RequestDeleteURL") || strings.Contains(handlerText, "PresignDELETE") {
		t.Fatal("handler must NOT expose delete-url logic per locked owner decision (STAGE 4F-1)")
	}
}

// ----------------------------------------------------------------------------
// Shared create-once upload contract (Conditional PUT)
// ----------------------------------------------------------------------------

// unattachedCheckerForTest explicitly establishes "not attached" for
// fixed-key upload tests. A missing checker must never be read as
// unattached, so every fixed-key success path installs this fake instead
// of relying on the nil default.
func unattachedCheckerForTest(h *Handler) {
	h.SetAttachedCreativeMediaKeyChecker(func(context.Context, string) (bool, error) {
		return false, nil
	})
}

func postUploadURLForTest(t *testing.T, userID uuid.UUID, body map[string]any) (int, map[string]any) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	handler := NewHandler(
		s3presign.Config{Region: "ap-southeast-1", AccessKey: "test-access-key", SecretKey: "test-secret-key", Bucket: "hishumi-uploads"},
		zap.NewNop(),
	)
	unattachedCheckerForTest(handler)
	router := gin.New()
	router.POST("/media/upload-url", func(c *gin.Context) {
		c.Set("user_id", userID)
		handler.RequestUploadURL(c)
	})

	raw, err := json.Marshal(body)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	var resp response.Response
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	if w.Code != http.StatusOK {
		return w.Code, nil
	}
	data, ok := resp.Data.(map[string]any)
	require.True(t, ok, "data type = %T", resp.Data)
	return w.Code, data
}

func TestRequestUploadURL_CreateOnceKeysRequireConditionalPut(t *testing.T) {
	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")

	cases := []struct {
		name        string
		contentType string
		folder      string
		storageKey  string
	}{
		{name: "post image", contentType: "image/jpeg", folder: "images/content"},
		{name: "commerce image", contentType: "image/jpeg", folder: "images/commerce"},
		{name: "commerce video", contentType: "video/mp4", folder: "videos/commerce"},
		{name: "chat image", contentType: "image/jpeg", folder: "images/chat"},
		{name: "versioned avatar key", contentType: "image/png", folder: "images/content", storageKey: "images/avatars/" + userID.String() + "/1699999999999.png"},
		{name: "versioned cover key", contentType: "image/jpeg", folder: "images/content", storageKey: "images/profile-covers/" + userID.String() + "/1699999999999.jpg"},
		{name: "owned commerce key", contentType: "image/jpeg", folder: "images/commerce", storageKey: "images/commerce/1712345678901_" + userID.String() + ".jpg"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"content_type": tc.contentType, "folder": tc.folder}
			if tc.storageKey != "" {
				body["storage_key"] = tc.storageKey
			}
			code, data := postUploadURLForTest(t, userID, body)
			require.Equal(t, http.StatusOK, code)

			required, ok := data["required_headers"].(map[string]any)
			require.True(t, ok, "required_headers missing: %#v", data)
			require.Equal(t, "*", required["If-None-Match"])

			uploadURL, _ := data["upload_url"].(string)
			require.Contains(t, uploadURL, "if-none-match",
				"the signed URL must include the conditional header")
		})
	}
}

func TestRequestUploadURL_StorePhotoKeepsReplacementUpload(t *testing.T) {
	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")

	code, data := postUploadURLForTest(t, userID, map[string]any{
		"content_type": "image/jpeg",
		"folder":       "images/content",
		"storage_key":  "images/stores/" + userID.String() + ".jpg",
	})
	require.Equal(t, http.StatusOK, code)

	_, hasRequired := data["required_headers"]
	require.False(t, hasRequired, "store photo replacement must not require conditional headers: %#v", data)

	uploadURL, _ := data["upload_url"].(string)
	require.NotContains(t, uploadURL, "if-none-match",
		"store photo replacement must keep the plain PUT contract")
}

func TestRequestUploadURL_ClientCannotOptOutOfConditionalPut(t *testing.T) {
	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")

	// Unknown JSON fields are client wishes, not authority. The server still
	// derives create-once from the key and signs the condition.
	code, data := postUploadURLForTest(t, userID, map[string]any{
		"content_type":     "image/jpeg",
		"folder":           "images/commerce",
		"conditional":      false,
		"required_headers": map[string]any{},
		"create_once":      false,
	})
	require.Equal(t, http.StatusOK, code)

	required, ok := data["required_headers"].(map[string]any)
	require.True(t, ok, "required_headers missing: %#v", data)
	require.Equal(t, "*", required["If-None-Match"])
}

func TestCreateOnceStorageKeyRule(t *testing.T) {
	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")

	require.False(t, isCreateOnceStorageKey("images/stores/"+userID.String()+".jpg"))
	require.True(t, isCreateOnceStorageKey("images/commerce/1712345678901_"+userID.String()+".jpg"))
	require.True(t, isCreateOnceStorageKey("images/content/1712345678901_"+userID.String()+".jpg"))
	require.True(t, isCreateOnceStorageKey("images/avatars/"+userID.String()+"/1699999999999.jpg"))
}

// TestRequestUploadURL_RejectsProhibitedAndUnknownFolders locks F-P1A-08:
// generic uploads must never mint URLs for KYC/private evidence namespaces or
// unknown folders while their ownership/access policy is undefined.
func TestRequestUploadURL_RejectsProhibitedAndUnknownFolders(t *testing.T) {
	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")
	handler := NewHandler(
		s3presign.Config{Region: "ap-southeast-1", AccessKey: "test-access-key", SecretKey: "test-secret-key", Bucket: "hishumi-uploads"},
		zap.NewNop(),
	)
	unattachedCheckerForTest(handler)
	router := gin.New()
	router.POST("/media/upload-url", func(c *gin.Context) {
		c.Set("user_id", userID)
		handler.RequestUploadURL(c)
	})

	folders := []string{
		"images/evidence",
		"videos/evidence",
		"images/evidence/nested",
		"kyc",
		"kyc/" + userID.String() + "/identity_ktp",
		"evidence",
		"images/unknown",
		"videos/unknown",
		"",
	}
	for _, folder := range folders {
		t.Run(folder, func(t *testing.T) {
			body, _ := json.Marshal(UploadURLRequest{ContentType: "image/jpeg", Folder: folder})
			req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
			}
			if strings.Contains(w.Body.String(), "upload_url") || strings.Contains(w.Body.String(), "read_url") {
				t.Fatalf("prohibited/unknown folder must not receive a URL; body = %s", w.Body.String())
			}
			var resp response.Response
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err == nil && resp.Error != nil {
				if folder != "" && resp.Error.Code != "INVALID_FOLDER" {
					t.Fatalf("error code = %q; want INVALID_FOLDER", resp.Error.Code)
				}
			}
		})
	}
}

// TestRequestUploadURL_RejectsKYCAndEvidenceStorageKeys locks the fixed-key
// allowlist against cross-namespace presigning of KYC/evidence objects.
func TestRequestUploadURL_RejectsKYCAndEvidenceStorageKeys(t *testing.T) {
	userID := uuid.MustParse("62d7e998-f5d8-4486-be84-63d81f9c0e6f")
	handler := NewHandler(
		s3presign.Config{Region: "ap-southeast-1", AccessKey: "test-access-key", SecretKey: "test-secret-key", Bucket: "hishumi-uploads"},
		zap.NewNop(),
	)
	unattachedCheckerForTest(handler)
	router := gin.New()
	router.POST("/media/upload-url", func(c *gin.Context) {
		c.Set("user_id", userID)
		handler.RequestUploadURL(c)
	})

	keys := []string{
		"kyc/" + userID.String() + "/identity_ktp/1699999999999.jpg",
		"images/evidence/1699999999999_" + userID.String() + ".jpg",
		"videos/evidence/1699999999999_" + userID.String() + ".mp4",
		"evidence/case-1.jpg",
	}
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			body, _ := json.Marshal(UploadURLRequest{ContentType: "image/jpeg", Folder: "images/content", StorageKey: key})
			req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
			}
			var resp response.Response
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("parse: %v", err)
			}
			if resp.Error == nil || resp.Error.Code != "INVALID_STORAGE_KEY" {
				t.Fatalf("error = %#v; want INVALID_STORAGE_KEY", resp.Error)
			}
			if strings.Contains(w.Body.String(), "upload_url") || strings.Contains(w.Body.String(), "read_url") {
				t.Fatalf("prohibited key must not receive a URL; body = %s", w.Body.String())
			}
		})
	}
}
