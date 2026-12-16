package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/hishumi/backend/internal/discovery/search/entity"
)

func TestRespondSearchDomainError_MapsUnavailableToStructured503(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/search/users?q=johan", nil)

	err := errors.Join(errors.New("transport blew up"), entity.ErrSearchUnavailable)
	if !respondSearchDomainError(c, err) {
		t.Fatal("sentinel error must be handled")
	}
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d; want 503", rec.Code)
	}
	var body struct {
		Success bool `json:"success"`
		Error   struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Success {
		t.Error("success must be false")
	}
	if body.Error.Code != "SEARCH_UNAVAILABLE" {
		t.Errorf("error.code = %q; want SEARCH_UNAVAILABLE", body.Error.Code)
	}
}

func TestRespondSearchDomainError_MapsTooBroadToStructured400(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/search/users?q=a", nil)

	if !respondSearchDomainError(c, entity.ErrQueryTooBroad) {
		t.Fatal("too-broad sentinel must be handled")
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d; want 400", rec.Code)
	}
	var body struct {
		Success bool `json:"success"`
		Error   struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Error.Code != "QUERY_TOO_BROAD" {
		t.Errorf("error.code = %q; want QUERY_TOO_BROAD", body.Error.Code)
	}
}

func TestRespondSearchDomainError_IgnoresOtherErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	if respondSearchDomainError(c, errors.New("plain failure")) {
		t.Fatal("non-sentinel error must not be handled by the domain mapper")
	}
}
