package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	"github.com/hishumi/backend/internal/commerce/auction/entity"
	"github.com/hishumi/backend/pkg/db"
)

// GET /api/v1/auctions/:id error classification (mapping unit test). It pins
// the classification predicate; the HTTP status the HANDLER actually sends is
// proven separately — 500 by TestGetAuction_InternalFailure_Returns500 below,
// and 404 (unknown id / hidden block) by the integration test.
func TestAuctionReadErrorIsNotFound_Contract(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"missing row sentinel -> 404", entity.ErrAuctionNotFound, true},
		{"wrapped missing row -> 404", fmt.Errorf("%w: %s", entity.ErrAuctionNotFound, uuid.NewString()), true},
		{"must-hide access (block) -> 404", errAuctionAccessHidden, true},
		{"wrapped must-hide access -> 404", fmt.Errorf("get auction: %w", errAuctionAccessHidden), true},
		{"storage failure -> 5xx", errors.New("connection refused"), false},
		{"wrapped storage failure -> 5xx", fmt.Errorf("get auction failed: %w", errors.New("no rows in result set")), false},
		// Negative contract: the old design string-matched a bare "blocked"
		// error. That literal must NOT be treated as a not-found any more.
		{"legacy bare \"blocked\" string is not a not-found", errors.New("blocked"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := auctionReadErrorIsNotFound(tc.err); got != tc.want {
				t.Fatalf("auctionReadErrorIsNotFound(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

// Handler-level proof: AuctionHandler.GetAuction itself must answer 500 (not a
// non-leaking 404) when the storage layer fails. A closed pool makes the read
// transaction fail deterministically with an internal error, so this exercises
// the real handler branch with no database.
func TestGetAuction_InternalFailure_Returns500(t *testing.T) {
	gin.SetMode(gin.TestMode)

	ctx := context.Background()
	// Lazily constructed, then closed: every Begin on it fails with an internal
	// error — exactly the storage-failure class under test.
	pool, err := pgxpool.New(ctx, "postgres://hishumi:hishumi@127.0.0.1:1/hishumi?sslmode=disable")
	if err != nil {
		t.Fatalf("build probe pool: %v", err)
	}
	pool.Close()

	handler := NewAuctionHandler(
		auctionApp.NewAuctionService(nil, nil, nil, nil, nil, nil, nil, nil, nil, zap.NewNop()),
		nil, // productRepo — not reached on the failure path
		nil, // pricingTokenService — not reached
		db.NewFromPool(pool),
		zap.NewNop(),
		nil, // productViews — not reached
	)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	auctionID := uuid.NewString()
	c.Params = gin.Params{{Key: "id", Value: auctionID}}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/auctions/"+auctionID, nil)
	// Anonymous caller: no userID in context.

	handler.GetAuction(c)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("internal failure: status = %d, want 500 (body=%s)", w.Code, w.Body.String())
	}

	var env struct {
		Success bool `json:"success"`
		Error   *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("response is not JSON: %v (body=%s)", err, w.Body.String())
	}
	if env.Success {
		t.Fatalf("500 envelope must not report success: %s", w.Body.String())
	}
	if env.Error == nil || env.Error.Code != "INTERNAL_SERVER_ERROR" {
		t.Fatalf("error.code=%v, want INTERNAL_SERVER_ERROR (body=%s)", env.Error, w.Body.String())
	}
	// Non-leaking: no storage detail may leak into the public body.
	if body := w.Body.String(); strings.Contains(body, "puddle") ||
		strings.Contains(body, "pool") ||
		strings.Contains(body, "postgres") {
		t.Fatalf("500 body leaked internal detail: %s", body)
	}
}
