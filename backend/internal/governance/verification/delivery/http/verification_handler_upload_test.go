package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/response"
	"go.uber.org/zap"
)

type uploadCapturePresigner struct {
	putKey         string
	putContentType string
	putTTL         time.Duration
}

func (p *uploadCapturePresigner) PresignPUT(key, contentType string, ttl time.Duration) (string, error) {
	p.putKey = key
	p.putContentType = contentType
	p.putTTL = ttl
	return "https://kyc-bucket.example.com/presigned-put", nil
}

func (p *uploadCapturePresigner) PresignGET(key string, ttl time.Duration) (string, error) {
	return "https://kyc-bucket.example.com/presigned-get", nil
}

func postKYCUpload(t *testing.T, h *VerificationHandler, withUser bool, userID uuid.UUID, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/verification/documents/upload-url", func(c *gin.Context) {
		if withUser {
			c.Set("user_id", userID)
		}
		h.RequestUploadURL(c)
	})
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/verification/documents/upload-url", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

// TestVerificationUploadURL_DedicatedKYCUploadRemainsFunctional locks the
// dedicated Verification/KYC upload path: authenticated users still receive
// a private KYC namespace key and presigned PUT URL, while generic media
// upload rejects kyc/.
func TestVerificationUploadURL_DedicatedKYCUploadRemainsFunctional(t *testing.T) {
	userID := uuid.New()
	presigner := &uploadCapturePresigner{}
	h := NewVerificationHandler(nil, nil, zap.NewNop())
	h.SetPresigner(presigner)

	for _, tc := range []struct {
		docType     string
		contentType string
		ext         string
	}{
		{"identity_ktp", "image/jpeg", ".jpg"},
		{"identity_selfie", "image/png", ".png"},
	} {
		t.Run(tc.docType, func(t *testing.T) {
			w := postKYCUpload(t, h, true, userID, map[string]any{
				"document_type": tc.docType,
				"content_type":  tc.contentType,
			})
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
			}
			var resp response.Response
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("parse: %v", err)
			}
			data, ok := resp.Data.(map[string]any)
			if !ok {
				t.Fatalf("data type = %T", resp.Data)
			}
			storageKey, _ := data["storage_key"].(string)
			wantPrefix := "kyc/" + userID.String() + "/" + tc.docType + "/"
			if !strings.HasPrefix(storageKey, wantPrefix) {
				t.Fatalf("storage_key = %q; want prefix %q", storageKey, wantPrefix)
			}
			if !strings.HasSuffix(storageKey, tc.ext) {
				t.Fatalf("storage_key = %q; want suffix %q", storageKey, tc.ext)
			}
			if got := data["upload_url"]; got != "https://kyc-bucket.example.com/presigned-put" {
				t.Fatalf("upload_url = %v", got)
			}
			if presigner.putKey != storageKey {
				t.Fatalf("presigned key = %q; want %q", presigner.putKey, storageKey)
			}
			if presigner.putContentType != tc.contentType {
				t.Fatalf("presigned content type = %q; want %q", presigner.putContentType, tc.contentType)
			}
			if presigner.putTTL != KYCUploadTTL {
				t.Fatalf("presigned ttl = %v; want %v", presigner.putTTL, KYCUploadTTL)
			}
		})
	}
}

func TestVerificationUploadURL_AuthorizationAndValidation(t *testing.T) {
	userID := uuid.New()
	h := NewVerificationHandler(nil, nil, zap.NewNop())

	t.Run("unauthenticated rejected", func(t *testing.T) {
		h.SetPresigner(&uploadCapturePresigner{})
		w := postKYCUpload(t, h, false, userID, map[string]any{
			"document_type": "identity_ktp",
			"content_type":  "image/jpeg",
		})
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
		}
	})

	t.Run("missing presigner fails closed", func(t *testing.T) {
		h.SetPresigner(nil)
		w := postKYCUpload(t, h, true, userID, map[string]any{
			"document_type": "identity_ktp",
			"content_type":  "image/jpeg",
		})
		if w.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
		}
	})

	t.Run("invalid document type rejected", func(t *testing.T) {
		h.SetPresigner(&uploadCapturePresigner{})
		w := postKYCUpload(t, h, true, userID, map[string]any{
			"document_type": "identity_other",
			"content_type":  "image/jpeg",
		})
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
		}
	})

	t.Run("invalid content type rejected", func(t *testing.T) {
		h.SetPresigner(&uploadCapturePresigner{})
		w := postKYCUpload(t, h, true, userID, map[string]any{
			"document_type": "identity_ktp",
			"content_type":  "video/mp4",
		})
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d; body = %s", w.Code, w.Body.String())
		}
	})
}
