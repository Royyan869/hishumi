//go:build integration

package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/stretchr/testify/require"
)

// configSafetyInput is a valid promotion request that reaches the CPM /
// minimum-daily-budget reads. Nationwide avoids the geography vocabulary path.
func configSafetyInput(seller uuid.UUID) application.CreatePromotionInput {
	return application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000,
		DurationDays: 3,
		Nationwide:   true,
	}
}

// TestPromotionConfigSafety_InvalidCPMReturnsControlledError proves an invalid
// CPM becomes a request error on both Create and PreviewFunding, never a panic.
func TestPromotionConfigSafety_InvalidCPMReturnsControlledError(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, -1, 10_000) // negative CPM, delivery enabled
	seller := h.newSeller(t, 100_000)

	var createErr error
	require.NotPanics(t, func() {
		_, createErr = h.svc.Create(context.Background(), configSafetyInput(seller))
	})
	require.Error(t, createErr)

	var previewErr error
	require.NotPanics(t, func() {
		_, previewErr = h.svc.PreviewFunding(context.Background(), configSafetyInput(seller))
	})
	require.Error(t, previewErr)
}

// TestPromotionConfigSafety_ZeroCPMReturnsControlledError proves the runtime
// getter rejects zero (positive integer required), not just negatives.
func TestPromotionConfigSafety_ZeroCPMReturnsControlledError(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 0, 10_000)
	seller := h.newSeller(t, 100_000)

	var createErr error
	require.NotPanics(t, func() {
		_, createErr = h.svc.Create(context.Background(), configSafetyInput(seller))
	})
	require.Error(t, createErr)
}

// TestPromotionConfigSafety_MissingCPMReturnsControlledError proves a missing
// config row fails closed without panicking.
func TestPromotionConfigSafety_MissingCPMReturnsControlledError(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	_, err := h.tdb.Pool().Exec(context.Background(), `DELETE FROM platform_configs WHERE key = 'promotion_cpm'`)
	require.NoError(t, err)
	seller := h.newSeller(t, 100_000)

	var createErr error
	require.NotPanics(t, func() {
		_, createErr = h.svc.Create(context.Background(), configSafetyInput(seller))
	})
	require.Error(t, createErr)

	var previewErr error
	require.NotPanics(t, func() {
		_, previewErr = h.svc.PreviewFunding(context.Background(), configSafetyInput(seller))
	})
	require.Error(t, previewErr)
}

// TestPromotionConfigSafety_MissingMinDailyBudgetReturnsControlledError proves
// a missing minimum-budget row fails closed without panicking.
func TestPromotionConfigSafety_MissingMinDailyBudgetReturnsControlledError(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	_, err := h.tdb.Pool().Exec(context.Background(), `DELETE FROM platform_configs WHERE key = 'promotion_min_daily_budget'`)
	require.NoError(t, err)
	seller := h.newSeller(t, 100_000)

	var createErr error
	require.NotPanics(t, func() {
		_, createErr = h.svc.Create(context.Background(), configSafetyInput(seller))
	})
	require.Error(t, createErr)

	var previewErr error
	require.NotPanics(t, func() {
		_, previewErr = h.svc.PreviewFunding(context.Background(), configSafetyInput(seller))
	})
	require.Error(t, previewErr)
}
