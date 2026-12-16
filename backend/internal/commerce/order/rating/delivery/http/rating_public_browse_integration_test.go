//go:build integration

package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	ratingApp "github.com/hishumi/backend/internal/commerce/order/rating/application"
	"github.com/hishumi/backend/internal/config"
	"github.com/hishumi/backend/internal/identity/auth/application"
	"github.com/hishumi/backend/internal/middleware"
	platformlogger "github.com/hishumi/backend/internal/platform/logger"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// This is a focused production-middleware integration proof. It uses the real
// rating handler and the real browse auth/user-lookup middleware on the exact
// public rating paths. The full cmd/core_server SetupRoutes graph is not
// initialized because it requires unrelated production dependencies.
func TestPublicReceivedRatings_BrowseMiddlewareIntegration(t *testing.T) {
	_, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	cfg, err := config.Load()
	require.NoError(t, err)
	appDB, err := db.New(ctx, db.Config{ConnString: cfg.Database.GetTestDSN()})
	require.NoError(t, err)
	t.Cleanup(func() { appDB.Close() })

	targetID := uuid.New()
	viewerID := uuid.New()
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		seedRatingTestUser(t, ctx, tx, targetID, "user")
		seedRatingTestUser(t, ctx, tx, viewerID, "user")
		return nil
	}))

	// Use the actual browse middleware dependencies. The target has no ratings,
	// which deterministically proves the success envelope and zero summary
	// without requiring non-public fixture data in this middleware test.
	handler := NewRatingHandler(
		ratingApp.NewRatingService(),
		nil,
		appDB,
		zap.NewNop(),
	)
	tokenCfg := cfg.JWT
	tokenCfg.Secret = "public-ratings-integration-secret"
	tokenCfg.Expiration = 15 * time.Minute
	tokenService := application.NewTokenService(&tokenCfg, &platformlogger.Logger{Logger: zap.NewNop()})

	router := gin.New()
	router.Use(middleware.ErrorHandler(zap.NewNop()))
	browse := router.Group("/api/v1")
	browse.Use(middleware.StrictBrowseHiShumiAuthMiddleware(tokenService))
	browse.Use(middleware.UserLookupMiddleware(middleware.NewDBUserLookupService(appDB)))
	browse.GET("/users/:id/ratings", handler.ListRatingsReceived)
	browse.GET("/users/:id/ratings/summary", handler.GetRatingSummary)

	pair, err := tokenService.GenerateTokenPair(viewerID, []string{"user"}, nil)
	require.NoError(t, err)
	expiredCfg := tokenCfg
	expiredCfg.Expiration = -time.Minute
	expiredService := application.NewTokenService(&expiredCfg, &platformlogger.Logger{Logger: zap.NewNop()})
	expiredPair, err := expiredService.GenerateTokenPair(viewerID, []string{"user"}, nil)
	require.NoError(t, err)

	cases := []struct {
		name       string
		auth       string
		wantStatus int
	}{
		{name: "anonymous", wantStatus: http.StatusOK},
		{name: "valid access JWT", auth: "Bearer " + pair.AccessToken, wantStatus: http.StatusOK},
		{name: "malformed authorization", auth: "Basic not-a-bearer", wantStatus: http.StatusUnauthorized},
		{name: "invalid token", auth: "Bearer invalid-token", wantStatus: http.StatusUnauthorized},
		{name: "expired access JWT", auth: "Bearer " + expiredPair.AccessToken, wantStatus: http.StatusUnauthorized},
		{name: "refresh token wrong type", auth: "Bearer " + pair.RefreshToken, wantStatus: http.StatusUnauthorized},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, path := range []string{
				"/api/v1/users/" + targetID.String() + "/ratings",
				"/api/v1/users/" + targetID.String() + "/ratings/summary",
			} {
				req := httptest.NewRequest(http.MethodGet, path, nil)
				if tc.auth != "" {
					req.Header.Set("Authorization", tc.auth)
				}
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				require.Equal(t, tc.wantStatus, rec.Code, path)

				if tc.wantStatus != http.StatusOK {
					continue
				}
				var envelope struct {
					Success bool            `json:"success"`
					Data    json.RawMessage `json:"data"`
					Stamp   string          `json:"timestamp"`
				}
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope))
				require.True(t, envelope.Success)
				require.NotEmpty(t, envelope.Stamp)
				if path[len(path)-len("summary"):] == "summary" {
					var summary map[string]any
					require.NoError(t, json.Unmarshal(envelope.Data, &summary))
					for _, key := range []string{"total_ratings", "average_rating", "one_star_count", "two_star_count", "three_star_count", "four_star_count", "five_star_count"} {
						require.Contains(t, summary, key)
					}
				} else {
					var list []any
					require.NoError(t, json.Unmarshal(envelope.Data, &list))
					require.Empty(t, list)
				}
			}
		})
	}
}
