package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/platform/config/entity"
	"github.com/hishumi/backend/pkg/db"
)

// stubConfigRepo is a minimal in-memory repository.Repository for getter tests.
type stubConfigRepo struct {
	repo map[string]*entity.Config
}

func (s *stubConfigRepo) Get(_ context.Context, _ db.Tx, key string) (*entity.Config, error) {
	if c, ok := s.repo[key]; ok {
		return c, nil
	}
	return nil, &entity.ConfigNotFoundError{Key: key}
}

func (s *stubConfigRepo) GetAll(context.Context, db.Tx) ([]*entity.Config, error) { return nil, nil }

func (s *stubConfigRepo) SetNumeric(context.Context, db.Tx, string, decimal.Decimal, uuid.UUID) error {
	return nil
}

func (s *stubConfigRepo) SetText(context.Context, db.Tx, string, string, uuid.UUID) error {
	return nil
}

func numericConfig(key string, v int64) *entity.Config {
	d := decimal.NewFromInt(v)
	return &entity.Config{Key: key, ValueNum: &d}
}

func textConfig(key, v string) *entity.Config {
	return &entity.Config{Key: key, ValueText: &v}
}

func fractionalConfig(key, v string) *entity.Config {
	d := decimal.RequireFromString(v)
	return &entity.Config{Key: key, ValueNum: &d}
}

// TestGetSellerWithdrawalFee_ReadsConfiguredValue proves the configured
// baseline (5000) is returned as-is.
func TestGetSellerWithdrawalFee_ReadsConfiguredValue(t *testing.T) {
	svc := NewConfigService(&stubConfigRepo{repo: map[string]*entity.Config{
		KeySellerWithdrawalFeeRupiah: numericConfig(KeySellerWithdrawalFeeRupiah, 5_000),
	}})
	require.Equal(t, int64(5_000), svc.GetSellerWithdrawalFee(context.Background(), nil))
}

// TestGetSellerWithdrawalFee_ZeroIsValid proves Rp0 (free withdrawal) is
// accepted by the runtime config authority.
func TestGetSellerWithdrawalFee_ZeroIsValid(t *testing.T) {
	svc := NewConfigService(&stubConfigRepo{repo: map[string]*entity.Config{
		KeySellerWithdrawalFeeRupiah: numericConfig(KeySellerWithdrawalFeeRupiah, 0),
	}})
	require.Equal(t, int64(0), svc.GetSellerWithdrawalFee(context.Background(), nil))
}

// TestGetSellerWithdrawalFee_NegativePanics proves negative values fail fast
// (no silent fallback to a hardcoded fee).
func TestGetSellerWithdrawalFee_NegativePanics(t *testing.T) {
	svc := NewConfigService(&stubConfigRepo{repo: map[string]*entity.Config{
		KeySellerWithdrawalFeeRupiah: numericConfig(KeySellerWithdrawalFeeRupiah, -1),
	}})
	require.Panics(t, func() { svc.GetSellerWithdrawalFee(context.Background(), nil) })
}

// TestGetSellerWithdrawalFee_MissingPanics proves a missing key fails fast
// (canonical fail-fast behavior; migration guarantees the key exists).
func TestGetSellerWithdrawalFee_MissingPanics(t *testing.T) {
	svc := NewConfigService(&stubConfigRepo{repo: map[string]*entity.Config{}})
	require.Panics(t, func() { svc.GetSellerWithdrawalFee(context.Background(), nil) })
}

// ============================================================================
// Promotion config getters — controlled errors, never panic (F4)
// ============================================================================

func TestGetPromotionCPM_Valid(t *testing.T) {
	svc := NewConfigService(&stubConfigRepo{repo: map[string]*entity.Config{
		KeyPromotionCPM: numericConfig(KeyPromotionCPM, 7_500),
	}})

	got, err := svc.GetPromotionCPM(context.Background(), nil)
	require.NoError(t, err)
	require.Equal(t, int64(7_500), got)
}

func TestGetPromotionCPM_InvalidReturnsErrorNotPanic(t *testing.T) {
	cases := map[string]*entity.Config{
		"zero":       numericConfig(KeyPromotionCPM, 0),
		"negative":   numericConfig(KeyPromotionCPM, -1),
		"fractional": fractionalConfig(KeyPromotionCPM, "1.5"),
		"wrong_type": textConfig(KeyPromotionCPM, "7500"),
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			svc := NewConfigService(&stubConfigRepo{
				repo: map[string]*entity.Config{KeyPromotionCPM: cfg},
			})
			var got int64
			var err error
			require.NotPanics(t, func() {
				got, err = svc.GetPromotionCPM(context.Background(), nil)
			})
			require.Error(t, err)
			require.Zero(t, got)
		})
	}
}

func TestGetPromotionCPM_MissingReturnsErrorNotPanic(t *testing.T) {
	svc := NewConfigService(&stubConfigRepo{repo: map[string]*entity.Config{}})

	require.NotPanics(t, func() {
		_, err := svc.GetPromotionCPM(context.Background(), nil)
		require.Error(t, err)
	})
}

func TestGetPromotionMinDailyBudget_Valid(t *testing.T) {
	svc := NewConfigService(&stubConfigRepo{repo: map[string]*entity.Config{
		KeyPromotionMinDailyBudget: numericConfig(KeyPromotionMinDailyBudget, 10_000),
	}})

	got, err := svc.GetPromotionMinDailyBudget(context.Background(), nil)
	require.NoError(t, err)
	require.Equal(t, int64(10_000), got)
}

func TestGetPromotionMinDailyBudget_InvalidReturnsErrorNotPanic(t *testing.T) {
	cases := map[string]*entity.Config{
		"zero":       numericConfig(KeyPromotionMinDailyBudget, 0),
		"negative":   numericConfig(KeyPromotionMinDailyBudget, -1),
		"fractional": fractionalConfig(KeyPromotionMinDailyBudget, "10000.5"),
		"wrong_type": textConfig(KeyPromotionMinDailyBudget, "10000"),
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			svc := NewConfigService(&stubConfigRepo{
				repo: map[string]*entity.Config{KeyPromotionMinDailyBudget: cfg},
			})
			var got int64
			var err error
			require.NotPanics(t, func() {
				got, err = svc.GetPromotionMinDailyBudget(context.Background(), nil)
			})
			require.Error(t, err)
			require.Zero(t, got)
		})
	}
}

func TestGetPromotionMinDailyBudget_MissingReturnsErrorNotPanic(t *testing.T) {
	svc := NewConfigService(&stubConfigRepo{repo: map[string]*entity.Config{}})

	require.NotPanics(t, func() {
		_, err := svc.GetPromotionMinDailyBudget(context.Background(), nil)
		require.Error(t, err)
	})
}

// ============================================================================
// Terms active version — Platform Config owner contract
// ============================================================================

func TestGetActiveTermsVersion_ConfiguredAndDormant(t *testing.T) {
	ctx := context.Background()

	configured, err := NewConfigService(&stubConfigRepo{
		repo: map[string]*entity.Config{
			KeyTermsActiveVersion: textConfig(KeyTermsActiveVersion, "  2026-01-05  "),
		},
	}).GetActiveTermsVersion(ctx, nil)
	require.NoError(t, err)
	require.Equal(t, "2026-01-05", configured)

	for name, repo := range map[string]map[string]*entity.Config{
		"missing": {},
		"null":    {KeyTermsActiveVersion: {Key: KeyTermsActiveVersion}},
		"blank":   {KeyTermsActiveVersion: textConfig(KeyTermsActiveVersion, "   ")},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := NewConfigService(&stubConfigRepo{repo: repo}).GetActiveTermsVersion(ctx, nil)
			require.NoError(t, err)
			require.Equal(t, "", got)
		})
	}
}

type failingConfigRepo struct{ err error }

func (f failingConfigRepo) Get(context.Context, db.Tx, string) (*entity.Config, error) {
	return nil, f.err
}
func (f failingConfigRepo) GetAll(context.Context, db.Tx) ([]*entity.Config, error) {
	return nil, f.err
}
func (f failingConfigRepo) SetNumeric(context.Context, db.Tx, string, decimal.Decimal, uuid.UUID) error {
	return f.err
}
func (f failingConfigRepo) SetText(context.Context, db.Tx, string, string, uuid.UUID) error {
	return f.err
}

func TestGetActiveTermsVersion_StorageErrorIsControlled(t *testing.T) {
	svc := NewConfigService(failingConfigRepo{err: context.DeadlineExceeded})
	var got string
	var err error
	require.NotPanics(t, func() {
		got, err = svc.GetActiveTermsVersion(context.Background(), nil)
	})
	require.Error(t, err)
	require.Equal(t, "", got)
}
