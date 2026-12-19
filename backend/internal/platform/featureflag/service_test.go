package featureflag

import (
	"context"
	"errors"
	"testing"

	configentity "github.com/hishumi/backend/internal/platform/config/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

type stubStore struct {
	configs map[string]*configentity.Config
	err     error
	gets    int
}

func (s *stubStore) Get(_ context.Context, _ db.Tx, key string) (*configentity.Config, error) {
	s.gets++
	if s.err != nil {
		return nil, s.err
	}
	cfg, ok := s.configs[key]
	if !ok {
		return nil, &configentity.ConfigNotFoundError{Key: key}
	}
	return cfg, nil
}

func textConfig(key, value string) *configentity.Config {
	return &configentity.Config{Key: key, ValueText: &value}
}

func TestEvaluate_EnabledAndDisabled(t *testing.T) {
	ctx := context.Background()

	enabled, err := NewService(&stubStore{configs: map[string]*configentity.Config{
		FlagPromotionDeliveryEnabled: textConfig(FlagPromotionDeliveryEnabled, "enabled"),
	}}).Evaluate(ctx, nil, FlagPromotionDeliveryEnabled)
	require.NoError(t, err)
	require.True(t, enabled)

	disabled, err := NewService(&stubStore{configs: map[string]*configentity.Config{
		FlagPromotionDeliveryEnabled: textConfig(FlagPromotionDeliveryEnabled, "disabled"),
	}}).Evaluate(ctx, nil, FlagPromotionDeliveryEnabled)
	require.NoError(t, err)
	require.False(t, disabled)
}

func TestEvaluate_FailsClosedOnConfigAndStorageFailures(t *testing.T) {
	ctx := context.Background()
	numeric := decimal.NewFromInt(1)

	cases := []struct {
		name   string
		store  *stubStore
		assert func(t *testing.T, err error)
	}{
		{
			name:  "missing row",
			store: &stubStore{configs: map[string]*configentity.Config{}},
			assert: func(t *testing.T, err error) {
				require.ErrorIs(t, err, ErrFlagNotConfigured)
			},
		},
		{
			name: "wrong type",
			store: &stubStore{configs: map[string]*configentity.Config{
				FlagPromotionDeliveryEnabled: {Key: FlagPromotionDeliveryEnabled, ValueNum: &numeric},
			}},
			assert: func(t *testing.T, err error) {
				require.ErrorIs(t, err, ErrInvalidFlagConfig)
			},
		},
		{
			name: "unknown enum value",
			store: &stubStore{configs: map[string]*configentity.Config{
				FlagPromotionDeliveryEnabled: textConfig(FlagPromotionDeliveryEnabled, "on"),
			}},
			assert: func(t *testing.T, err error) {
				require.ErrorIs(t, err, ErrInvalidFlagConfig)
			},
		},
		{
			name:  "storage failure",
			store: &stubStore{err: errors.New("connection refused")},
			assert: func(t *testing.T, err error) {
				require.Error(t, err)
				require.NotErrorIs(t, err, ErrUnknownFlag)
				require.NotErrorIs(t, err, ErrFlagNotConfigured)
				require.NotErrorIs(t, err, ErrInvalidFlagConfig)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var enabled bool
			var err error
			require.NotPanics(t, func() {
				enabled, err = NewService(tc.store).Evaluate(ctx, nil, FlagPromotionDeliveryEnabled)
			})
			require.False(t, enabled, "every failure must fail closed")
			require.Error(t, err)
			tc.assert(t, err)
		})
	}
}

func TestEvaluate_UnknownNameAndNormalConfigKeyRejectedBeforeStoreRead(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{"", "unknown_flag", "promotion_cpm", "Promotion_Delivery_Enabled"} {
		store := &stubStore{configs: map[string]*configentity.Config{}}
		enabled, err := NewService(store).Evaluate(ctx, nil, name)
		require.False(t, enabled, name)
		require.ErrorIs(t, err, ErrUnknownFlag, name)
		require.Zero(t, store.gets, "unknown/invalid flag %q must not touch storage", name)
	}
}

func TestEvaluate_NilStoreFailsClosed(t *testing.T) {
	var svc *Service
	enabled, err := svc.Evaluate(context.Background(), nil, FlagPromotionDeliveryEnabled)
	require.False(t, enabled)
	require.ErrorIs(t, err, ErrFlagNotConfigured)

	enabled, err = NewService(nil).Evaluate(context.Background(), nil, FlagPromotionDeliveryEnabled)
	require.False(t, enabled)
	require.ErrorIs(t, err, ErrFlagNotConfigured)
}

func TestEvaluatePublic_PublicAllowlistOnly(t *testing.T) {
	ctx := context.Background()
	store := &stubStore{configs: map[string]*configentity.Config{
		FlagPromotionDeliveryEnabled: textConfig(FlagPromotionDeliveryEnabled, "disabled"),
	}}
	svc := NewService(store)

	enabled, err := svc.EvaluatePublic(ctx, nil, FlagPromotionDeliveryEnabled)
	require.NoError(t, err)
	require.False(t, enabled)
	require.Equal(t, 1, store.gets)

	for _, name := range []string{"promotion_cpm", "seller_withdrawal_fee_rupiah", "unknown"} {
		before := store.gets
		enabled, err := svc.EvaluatePublic(ctx, nil, name)
		require.False(t, enabled, name)
		require.ErrorIs(t, err, ErrUnknownFlag, name)
		require.Equal(t, before, store.gets, "non-allowlisted key %q must not touch storage", name)
	}
}

// TestEvaluate_ReadThroughNoCacheLock proves evaluation reads the current
// stored value each call; no process cache or invalidation hook exists while
// OQ-P1A-13 cache policy remains open.
func TestEvaluate_ReadThroughNoCacheLock(t *testing.T) {
	ctx := context.Background()
	store := &stubStore{configs: map[string]*configentity.Config{
		FlagPromotionDeliveryEnabled: textConfig(FlagPromotionDeliveryEnabled, "disabled"),
	}}
	svc := NewService(store)

	first, err := svc.Evaluate(ctx, nil, FlagPromotionDeliveryEnabled)
	require.NoError(t, err)
	require.False(t, first)

	enabledValue := "enabled"
	store.configs[FlagPromotionDeliveryEnabled] = textConfig(FlagPromotionDeliveryEnabled, enabledValue)
	second, err := svc.Evaluate(ctx, nil, FlagPromotionDeliveryEnabled)
	require.NoError(t, err)
	require.True(t, second)
	require.Equal(t, 2, store.gets)
}
