//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// Displayability remains an independent gate. These tests use a seller who
// owns the referenced resource AND has active seller capability, so the only
// reason for rejection is the resource's status.
func TestCommentCommerceReference_RejectedForNonDisplayableForSale(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	postAuthor := seedCommentListHTTPUser(t, ctx, appDB, "nd-author")
	seller := seedCommentListHTTPUser(t, ctx, appDB, "nd-seller")
	seedCommentSellerAuthority(t, ctx, appDB, seller)

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, postAuthor)

	// Seed a WITHDRAWN ForSale owned by the caller — not displayable.
	withdrawnFPS := seedCommentCommerceFPS(t, ctx, appDB, seller, "withdrawn")

	router := gin.New()
	router.POST("/posts/:id/comments/reference", func(c *gin.Context) {
		c.Set("user_id", seller)
		handler.CreateCommerceReferenceComment(c)
	})

	reqBody := map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   withdrawnFPS.String(),
		},
	}
	raw, err := json.Marshal(reqBody)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/posts/"+postID.String()+"/comments/reference", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "nd-key-1")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code,
		"withdrawn ForSale MUST be rejected as not displayable; body=%s", w.Body.String())
	require.Equal(t, 0, countCommentsForPost(t, ctx, appDB, postID))
}

func TestCommentCommerceReference_RejectedForNonExistentForSale(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	postAuthor := seedCommentListHTTPUser(t, ctx, appDB, "ne-author")
	seller := seedCommentListHTTPUser(t, ctx, appDB, "ne-seller")
	seedCommentSellerAuthority(t, ctx, appDB, seller)

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, postAuthor)

	router := gin.New()
	router.POST("/posts/:id/comments/reference", func(c *gin.Context) {
		c.Set("user_id", seller)
		handler.CreateCommerceReferenceComment(c)
	})

	reqBody := map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   uuid.New().String(), // non-existent ID
		},
	}
	raw, err := json.Marshal(reqBody)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/posts/"+postID.String()+"/comments/reference", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "ne-key-1")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code,
		"non-existent ForSale MUST be rejected as invalid; body=%s", w.Body.String())
	require.Equal(t, 0, countCommentsForPost(t, ctx, appDB, postID))
}
