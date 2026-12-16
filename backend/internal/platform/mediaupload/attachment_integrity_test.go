package mediaupload

// Attachment-integrity contract for the fixed-key upload path.
//
// The attached external product media checker is REQUIRED in production:
//   - Validate rejects a handler without it (serverboot fails startup).
//   - RequestUploadURL fails closed (503, no presigned URL) when it is
//     missing, instead of treating the key as unattached.
//
// These tests assert observable behavior, not error strings.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/response"
	"github.com/hishumi/backend/internal/platform/s3presign"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newBareHandlerForContract() *Handler {
	return NewHandler(
		s3presign.Config{
			Region:    "ap-southeast-1",
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
			Bucket:    "hishumi-uploads",
		},
		zap.NewNop(),
	)
}

func postFixedKeyForContract(t *testing.T, h *Handler, userID uuid.UUID, storageKey string) (int, map[string]any, *response.Response) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/media/upload-url", func(c *gin.Context) {
		c.Set("user_id", userID)
		h.RequestUploadURL(c)
	})
	body, err := json.Marshal(UploadURLRequest{
		ContentType: "image/jpeg",
		Folder:      "images/content",
		StorageKey:  storageKey,
	})
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	var resp response.Response
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	var data map[string]any
	if m, ok := resp.Data.(map[string]any); ok {
		data = m
	}
	return w.Code, data, &resp
}

// Production initialization rejects a missing checker.
func TestAttachmentIntegrity_ValidateRejectsMissingChecker(t *testing.T) {
	h := newBareHandlerForContract()
	require.Error(t, h.Validate(), "Validate must reject a handler without the checker")
}

// Correct production wiring (checker installed) validates.
func TestAttachmentIntegrity_ValidateAcceptsWiredChecker(t *testing.T) {
	h := newBareHandlerForContract()
	h.SetAttachedExternalProductMediaKeyChecker(func(context.Context, string) (bool, error) {
		return false, nil
	})
	require.NoError(t, h.Validate(), "Validate must accept a handler with the checker")
}

// Fixed-key upload with a missing checker fails closed: 503 with the
// existing service-unavailable code and no presigned URL.
func TestAttachmentIntegrity_FixedKeyMissingCheckerFailsClosed(t *testing.T) {
	userID := uuid.New()
	h := newBareHandlerForContract()
	code, data, resp := postFixedKeyForContract(t, h, userID, "images/stores/"+userID.String()+".jpg")
	require.Equal(t, http.StatusServiceUnavailable, code, "body = %v", data)
	require.Nil(t, data, "no response data must be issued without validation")
	require.NotNil(t, resp.Error)
	require.Equal(t, "UPLOAD_VALIDATION_UNAVAILABLE", resp.Error.Code)
}

// Checker error keeps the existing service-unavailable response.
func TestAttachmentIntegrity_CheckerErrorFailsClosed(t *testing.T) {
	userID := uuid.New()
	h := newBareHandlerForContract()
	h.SetAttachedExternalProductMediaKeyChecker(func(context.Context, string) (bool, error) {
		return false, context.DeadlineExceeded
	})
	code, _, resp := postFixedKeyForContract(t, h, userID, "images/commerce/1712345678901_"+userID.String()+".jpg")
	require.Equal(t, http.StatusServiceUnavailable, code)
	require.NotNil(t, resp.Error)
	require.Equal(t, "UPLOAD_VALIDATION_UNAVAILABLE", resp.Error.Code)
}

// Attached key is rejected; no presigned URL is issued.
func TestAttachmentIntegrity_AttachedKeyRejected(t *testing.T) {
	userID := uuid.New()
	h := newBareHandlerForContract()
	h.SetAttachedExternalProductMediaKeyChecker(func(context.Context, string) (bool, error) {
		return true, nil
	})
	code, data, resp := postFixedKeyForContract(t, h, userID, "images/commerce/1712345678901_"+userID.String()+".jpg")
	require.Equal(t, http.StatusBadRequest, code)
	require.Nil(t, data, "no presigned URL may be issued for an attached key")
	require.NotNil(t, resp.Error)
	require.Equal(t, "STORAGE_KEY_IMMUTABLE", resp.Error.Code)
}

// Unattached key proceeds normally and receives a presigned URL.
func TestAttachmentIntegrity_UnattachedKeyProceeds(t *testing.T) {
	userID := uuid.New()
	h := newBareHandlerForContract()
	h.SetAttachedExternalProductMediaKeyChecker(func(context.Context, string) (bool, error) {
		return false, nil
	})
	storageKey := "images/commerce/1712345678901_" + userID.String() + ".jpg"
	code, data, _ := postFixedKeyForContract(t, h, userID, storageKey)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, storageKey, data["storage_key"])
	require.NotEmpty(t, data["upload_url"], "presigned URL must be issued for an unattached key")
	require.NotEmpty(t, data["read_url"])
}

// Non-fixed-key (server-minted) uploads do not consult the checker and are
// unchanged when it is absent.
func TestAttachmentIntegrity_ServerMintedKeyUnaffectedByMissingChecker(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := uuid.New()
	h := newBareHandlerForContract()
	router := gin.New()
	router.POST("/media/upload-url", func(c *gin.Context) {
		c.Set("user_id", userID)
		h.RequestUploadURL(c)
	})
	body, err := json.Marshal(UploadURLRequest{ContentType: "image/jpeg", Folder: "images/content"})
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/media/upload-url", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, "body = %s", w.Body.String())
	var resp response.Response
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data, ok := resp.Data.(map[string]any)
	require.True(t, ok)
	require.NotEmpty(t, data["upload_url"])
}
