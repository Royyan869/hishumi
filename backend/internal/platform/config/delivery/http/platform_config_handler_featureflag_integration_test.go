//go:build integration

package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	platformconfigEntity "github.com/hishumi/backend/internal/platform/config/entity"
	platformconfigRepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/featureflag"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

type featureFlagErrorStore struct{ err error }

func (s featureFlagErrorStore) Get(context.Context, db.Tx, string) (*platformconfigEntity.Config, error) {
	return nil, s.err
}

type featureFlagResponse struct {
	Success bool `json:"success"`
	Data    struct {
		Key     string `json:"key"`
		Enabled bool   `json:"enabled"`
	} `json:"data"`
	Error *struct {
		Code string `json:"code"`
	} `json:"error"`
}

func callFeatureFlagEndpoint(t *testing.T, h *PlatformConfigHandler, key string) (int, featureFlagResponse, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/config/feature/"+key, nil)
	c.Request = req
	c.Params = gin.Params{{Key: "key", Value: key}}
	h.GetFeatureFlag(c)

	var resp featureFlagResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return w.Code, resp, w.Body.String()
}

func seedFeatureFlagRow(t *testing.T, tdb *testdb.TestDB, key, valueText string, valueNumeric any) {
	t.Helper()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO platform_configs (key, value_numeric, value_text, updated_by, updated_at)
		VALUES ($1, $2, $3, NULL, EXTRACT(EPOCH FROM NOW())::BIGINT)
		ON CONFLICT (key) DO UPDATE
			SET value_numeric = EXCLUDED.value_numeric,
			    value_text = EXCLUDED.value_text,
			    updated_at = EXCLUDED.updated_at
	`, key, valueNumeric, valueText)
	require.NoError(t, err)
}

func TestPlatformConfigFeatureFlagHTTP_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	cfgRepo := platformconfigRepo.NewPlatformConfigRepository()
	cfgSvc := platformconfigApp.NewConfigService(cfgRepo)
	appDB := db.NewFromPool(tdb.Pool())
	handler := NewPlatformConfigHandler(cfgSvc, featureflag.NewService(cfgRepo), appDB, zap.NewNop())

	t.Run("enabled flag returns true", func(t *testing.T) {
		seedFeatureFlagRow(t, tdb, featureflag.FlagPromotionDeliveryEnabled, "enabled", nil)
		code, resp, body := callFeatureFlagEndpoint(t, handler, featureflag.FlagPromotionDeliveryEnabled)
		require.Equal(t, http.StatusOK, code, body)
		require.True(t, resp.Data.Enabled)
		require.Equal(t, featureflag.FlagPromotionDeliveryEnabled, resp.Data.Key)
	})

	t.Run("disabled flag returns explicit false", func(t *testing.T) {
		seedFeatureFlagRow(t, tdb, featureflag.FlagPromotionDeliveryEnabled, "disabled", nil)
		code, resp, body := callFeatureFlagEndpoint(t, handler, featureflag.FlagPromotionDeliveryEnabled)
		require.Equal(t, http.StatusOK, code, body)
		require.False(t, resp.Data.Enabled)
	})

	t.Run("missing config fails closed unavailable", func(t *testing.T) {
		_, err := tdb.Pool().Exec(context.Background(),
			`DELETE FROM platform_configs WHERE key = $1`, featureflag.FlagPromotionDeliveryEnabled)
		require.NoError(t, err)
		code, resp, body := callFeatureFlagEndpoint(t, handler, featureflag.FlagPromotionDeliveryEnabled)
		require.Equal(t, http.StatusServiceUnavailable, code, body)
		require.False(t, resp.Success)
		require.Equal(t, "FEATURE_FLAG_UNAVAILABLE", resp.Error.Code)
		require.False(t, resp.Data.Enabled)
	})

	t.Run("invalid enum value fails closed unavailable", func(t *testing.T) {
		seedFeatureFlagRow(t, tdb, featureflag.FlagPromotionDeliveryEnabled, "on", nil)
		code, resp, body := callFeatureFlagEndpoint(t, handler, featureflag.FlagPromotionDeliveryEnabled)
		require.Equal(t, http.StatusServiceUnavailable, code, body)
		require.Equal(t, "FEATURE_FLAG_UNAVAILABLE", resp.Error.Code)
		require.False(t, resp.Data.Enabled)
	})

	t.Run("numeric value is never interpreted as enabled", func(t *testing.T) {
		seedFeatureFlagRow(t, tdb, featureflag.FlagPromotionDeliveryEnabled, "", 1)
		code, resp, body := callFeatureFlagEndpoint(t, handler, featureflag.FlagPromotionDeliveryEnabled)
		require.Equal(t, http.StatusServiceUnavailable, code, body)
		require.Equal(t, "FEATURE_FLAG_UNAVAILABLE", resp.Error.Code)
		require.False(t, resp.Data.Enabled)
	})

	t.Run("financial and unknown keys are hidden behind 404", func(t *testing.T) {
		seedFeatureFlagRow(t, tdb, "promotion_cpm", "", 7500)
		for _, key := range []string{"promotion_cpm", "seller_withdrawal_fee_rupiah", "unknown_flag", "BAD-NAME"} {
			code, resp, body := callFeatureFlagEndpoint(t, handler, key)
			require.Equal(t, http.StatusNotFound, code, "%s: %s", key, body)
			require.Equal(t, "FEATURE_FLAG_NOT_FOUND", resp.Error.Code, key)
			require.NotContains(t, body, "7500")
			require.NotContains(t, body, `"enabled"`)
		}
	})

	t.Run("storage failure is the same unavailable fail-closed outcome", func(t *testing.T) {
		broken := NewPlatformConfigHandler(
			cfgSvc,
			featureflag.NewService(featureFlagErrorStore{err: errors.New("db unavailable")}),
			appDB,
			zap.NewNop(),
		)
		code, resp, body := callFeatureFlagEndpoint(t, broken, featureflag.FlagPromotionDeliveryEnabled)
		require.Equal(t, http.StatusServiceUnavailable, code, body)
		require.Equal(t, "FEATURE_FLAG_UNAVAILABLE", resp.Error.Code)
	})

	t.Run("read-through reflects config change without cache invalidation", func(t *testing.T) {
		seedFeatureFlagRow(t, tdb, featureflag.FlagPromotionDeliveryEnabled, "disabled", nil)
		code, resp, body := callFeatureFlagEndpoint(t, handler, featureflag.FlagPromotionDeliveryEnabled)
		require.Equal(t, http.StatusOK, code, body)
		require.False(t, resp.Data.Enabled)

		seedFeatureFlagRow(t, tdb, featureflag.FlagPromotionDeliveryEnabled, "enabled", nil)
		code, resp, body = callFeatureFlagEndpoint(t, handler, featureflag.FlagPromotionDeliveryEnabled)
		require.Equal(t, http.StatusOK, code, body)
		require.True(t, resp.Data.Enabled)
	})
}
