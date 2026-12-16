//go:build integration

package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/internal/pricing/promotion/cutover"
)

func setFreeze(t *testing.T, h *contractHarness, frozen bool) {
	t.Helper()
	_, err := h.tdb.Pool().Exec(context.Background(),
		`UPDATE public.promotion_cutover_freeze SET frozen = $1, generation = generation + 1, frozen_at = CASE WHEN $1 THEN clock_timestamp() ELSE NULL END, updated_at = clock_timestamp() WHERE id = 1`,
		frozen,
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = h.tdb.Pool().Exec(context.Background(),
			`UPDATE public.promotion_cutover_freeze SET frozen = false, frozen_at = NULL, updated_at = clock_timestamp() WHERE id = 1`,
		)
	})
}

func countRows(t *testing.T, h *contractHarness, table string) int {
	t.Helper()
	var n int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM `+table).Scan(&n))
	return n
}

func TestFreeze_SubmitRejected(t *testing.T) {
	h := newContractHarness(t)
	ctx := context.Background()
	h.seedConfig(t, 7500, 10000)
	seller := h.newSeller(t, 500_000)
	setFreeze(t, h, true)

	beforeContracts := countRows(t, h, "promotion_contracts")
	beforeBilling := countRows(t, h, "billing_transactions")
	beforeLedger := countRows(t, h, "ledger_transactions")

	_, err := h.svc.Submit(ctx, application.CreatePromotionInput{
		SellerID:       seller,
		Kind:           entity.KindInternal,
		BudgetRupiah:   30_000,
		DurationDays:   3,
		Nationwide:     true,
		Targets:        []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		IdempotencyKey: uuid.New().String(),
	})
	require.ErrorIs(t, err, cutover.ErrPromotionFrozen)
	require.Equal(t, beforeContracts, countRows(t, h, "promotion_contracts"), "no contract row")
	require.Equal(t, beforeBilling, countRows(t, h, "billing_transactions"), "no billing row")
	require.Equal(t, beforeLedger, countRows(t, h, "ledger_transactions"), "no ledger row")
}

func TestFreeze_ApproveAndRejectRejected(t *testing.T) {
	h := newContractHarness(t)
	ctx := context.Background()
	h.seedConfig(t, 7500, 10000)
	seller := h.newSeller(t, 500_000)

	res, err := h.svc.Submit(ctx, application.CreatePromotionInput{
		SellerID:       seller,
		Kind:           entity.KindInternal,
		BudgetRupiah:   30_000,
		DurationDays:   3,
		Nationwide:     true,
		Targets:        []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		IdempotencyKey: uuid.New().String(),
	})
	require.NoError(t, err)
	pendingID := res.Contract.ID

	setFreeze(t, h, true)
	admin := ensureTestAdmin(t, h.tdb)

	_, err = h.svc.Approve(ctx, admin, pendingID)
	require.ErrorIs(t, err, cutover.ErrPromotionFrozen)

	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM billing_transactions`).Scan(new(int)))
	var status string
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT status::text FROM promotion_contracts WHERE id = $1`, pendingID).Scan(&status))
	require.Equal(t, "pending_review", status, "approval must not commit")

	_, err = h.svc.Reject(ctx, admin, pendingID, "not relevant")
	require.ErrorIs(t, err, cutover.ErrPromotionFrozen)
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT status::text FROM promotion_contracts WHERE id = $1`, pendingID).Scan(&status))
	require.Equal(t, "pending_review", status, "rejection must not commit")
}

func TestFreeze_FinalizeAndTargetMutationRejected(t *testing.T) {
	h := newContractHarness(t)
	ctx := context.Background()
	h.seedConfig(t, 7500, 10000)
	seller := h.newSeller(t, 500_000)

	// Full-credit approval activates immediately.
	active, err := h.submitApproved(t, application.CreatePromotionInput{
		SellerID:       seller,
		Kind:           entity.KindInternal,
		BudgetRupiah:   30_000,
		DurationDays:   3,
		Nationwide:     true,
		Targets:        []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		IdempotencyKey: uuid.New().String(),
	})
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)

	setFreeze(t, h, true)

	err = h.svc.Finalize(ctx, application.FinalizePromotionInput{
		SellerID: seller, ContractID: active.ID,
	})
	require.ErrorIs(t, err, cutover.ErrPromotionFrozen)

	err = h.svc.Pause(ctx, application.PauseInput{SellerID: seller, ContractID: active.ID})
	require.ErrorIs(t, err, cutover.ErrPromotionFrozen)

	_, err = h.svc.AddTarget(ctx, application.AddTargetInput{
		SellerID: seller, ContractID: active.ID,
		TargetType: "for_sale", TargetID: uuid.New(),
	})
	require.ErrorIs(t, err, cutover.ErrPromotionFrozen)

	// Guard fires before any state or finance mutation: the campaign is
	// still active with its allocation intact.
	var status string
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT status::text FROM promotion_contracts WHERE id = $1`, active.ID).Scan(&status))
	require.Equal(t, "active", status)
	var releases int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1`,
		"promotion_allocation_release_"+active.ID.String()).Scan(&releases))
	require.Equal(t, 0, releases, "no release ledger may exist")
}
