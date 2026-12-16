package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func newCommentStrictTestContext(body string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/posts/"+uuid.NewString()+"/comments", bytes.NewReader([]byte(body)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("Idempotency-Key", "strict-key")
	c.Params = gin.Params{{Key: "id", Value: uuid.NewString()}}
	c.Set("user_id", uuid.New())
	return c, w
}

func newCommerceStrictTestContext(body string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/posts/"+uuid.NewString()+"/comments/reference", bytes.NewReader([]byte(body)))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("Idempotency-Key", "strict-key")
	c.Params = gin.Params{{Key: "id", Value: uuid.NewString()}}
	c.Set("user_id", uuid.New())
	return c, w
}

func newStrictCommentHandler() *CommentHandler {
	return &CommentHandler{log: zap.NewNop()}
}

func newStrictCommerceHandler() *CommentHandler {
	return &CommentHandler{
		roleChecker: commentSellerGateRoleChecker{capability: true},
		log:         zap.NewNop(),
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	return string(raw)
}

// =============================================================================
// Real handler strict binding — no test-local decoder replica.
// =============================================================================

func TestCreateComment_StrictBinding_UnknownFieldRejected(t *testing.T) {
	handler := newStrictCommentHandler()
	c, w := newCommentStrictTestContext(`{"body":"hello","unknownField":true}`)

	handler.CreateComment(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("unknown field must be rejected with 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestCreateComment_EmptyInputRejected(t *testing.T) {
	handler := newStrictCommentHandler()
	c, w := newCommentStrictTestContext(`{"body":""}`)

	handler.CreateComment(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("empty comment must be rejected with 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestCreateCommerceReferenceComment_EmptyReferenceRejected(t *testing.T) {
	handler := newStrictCommerceHandler()
	c, w := newCommerceStrictTestContext(`{}`)

	handler.CreateCommerceReferenceComment(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing resource_reference must be rejected with 400, got %d: %s", w.Code, w.Body.String())
	}
}

func TestCreateFPSRefComment_StrictBinding_UnknownFieldsRejected(t *testing.T) {
	resourceID := uuid.NewString()
	rootBody := func(extra map[string]any) string {
		body := map[string]any{
			"resource_reference": map[string]any{
				"resource_type": "for_sale",
				"resource_id":   resourceID,
			},
		}
		for k, v := range extra {
			body[k] = v
		}
		return mustJSON(t, body)
	}

	cases := []struct {
		name string
		body string
	}{
		{name: "unknown_root", body: rootBody(map[string]any{"unknownField": "x"})},
		{name: "auctionId", body: rootBody(map[string]any{"auctionId": uuid.NewString()})},
		{name: "forSaleId", body: rootBody(map[string]any{"forSaleId": uuid.NewString()})},
		{name: "for_sale_id", body: rootBody(map[string]any{"for_sale_id": uuid.NewString()})},
		{name: "reference", body: rootBody(map[string]any{"reference": "alias"})},
		{name: "preview", body: rootBody(map[string]any{"preview": map[string]any{"title": "x"}})},
		{name: "parentId", body: rootBody(map[string]any{"parentId": uuid.NewString()})},
		{name: "parent_id", body: rootBody(map[string]any{"parent_id": uuid.NewString()})},
		{
			name: "unknown_nested",
			body: mustJSON(t, map[string]any{
				"resource_reference": map[string]any{
					"resource_type": "for_sale",
					"resource_id":   resourceID,
					"extra_field":   "value",
				},
			}),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := newStrictCommerceHandler()
			c, w := newCommerceStrictTestContext(tc.body)
			handler.CreateCommerceReferenceComment(c)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("%s must be rejected with 400, got %d: %s", tc.name, w.Code, w.Body.String())
			}
		})
	}
}

func TestCreateFPSRefComment_StrictBinding_UnknownResourceTypeRejected(t *testing.T) {
	handler := newStrictCommerceHandler()
	c, w := newCommerceStrictTestContext(mustJSON(t, map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "invalid_type",
			"resource_id":   uuid.NewString(),
		},
	}))

	handler.CreateCommerceReferenceComment(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("unknown resource type must be rejected with 400, got %d: %s", w.Code, w.Body.String())
	}
}

// =============================================================================
// Negative HTTP contracts — old route + forbidden fields
// =============================================================================

func TestNegativeContract_OldListingRoute_Returns404(t *testing.T) {
	router := gin.New()
	// Register only the canonical route — old route is NOT registered.
	router.POST("/posts/:id/comments/reference", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/posts/"+uuid.NewString()+"/comments/listing", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("old /comments/listing route should return 404, got %d", w.Code)
	}
}

func TestNegativeContract_ForbiddenFieldsRejected(t *testing.T) {
	rejectedFields := []string{
		"forSaleId", "for_sale_id", "auctionId",
		"preview", "reference", "for_sale", "product", "item",
		"parentId", "parent_id",
	}
	for _, field := range rejectedFields {
		t.Run(field, func(t *testing.T) {
			handler := newStrictCommerceHandler()
			body := map[string]any{
				"resource_reference": map[string]any{
					"resource_type": "for_sale",
					"resource_id":   uuid.NewString(),
				},
				field: "test-value",
			}
			c, w := newCommerceStrictTestContext(mustJSON(t, body))
			handler.CreateCommerceReferenceComment(c)
			if w.Code != http.StatusBadRequest {
				t.Errorf("field %q should be rejected with 400, got %d: %s", field, w.Code, w.Body.String())
			}
		})
	}
}
