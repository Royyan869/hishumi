//go:build integration

package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/stretchr/testify/require"
)

type selectionContractSnapshot struct {
	status       string
	plannedStart time.Time
	plannedEnd   time.Time
	finalizedAt  *time.Time
	allocBalance int64
	ticketCount  int
	qiCount      int
	ledgerCount  int
}

func snapshotSelectionContract(t *testing.T, h *contractHarness, contractID, sellerID uuid.UUID) selectionContractSnapshot {
	t.Helper()
	ctx := context.Background()
	var snap selectionContractSnapshot

	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT status, planned_start, planned_finish, finalized_at
		FROM promotion_contracts WHERE id = $1
	`, contractID).Scan(&snap.status, &snap.plannedStart, &snap.plannedEnd, &snap.finalizedAt))

	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT COALESCE(balance, 0) FROM financial_accounts
		WHERE account_type = $1 AND user_id = $2 AND holder_id = $3
	`, finance.AccountPromotionAllocation, sellerID, contractID).Scan(&snap.allocBalance))

	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM promotion_delivery_tickets WHERE contract_id = $1`, contractID).Scan(&snap.ticketCount))
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM promotion_qualified_impressions WHERE contract_id = $1`, contractID).Scan(&snap.qiCount))
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions`).Scan(&snap.ledgerCount))

	return snap
}

// TestSelectionGate_DisabledIsExpectedSkipWithNoLifecycleMutation proves the
// intentional Disabled switch is a normal selection skip: no candidates, no
// ticket/QVI/ledger movement, and no contract lifecycle change.
func TestSelectionGate_DisabledIsExpectedSkipWithNoLifecycleMutation(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7_500, 10_000) // delivery enabled
	ctx := context.Background()

	seller := h.newSeller(t, 100_000)
	contract := createSelectionContract(t, h, seller, uuid.New())

	before := snapshotSelectionContract(t, h, contract.ID, seller)

	_, err := h.tdb.Pool().Exec(ctx,
		`UPDATE platform_configs SET value_text = 'disabled' WHERE key = 'promotion_delivery_enabled'`)
	require.NoError(t, err)

	handoff := newSelectionHandoff(h, &selectionOperability{})
	got, err := handoff.SelectForDelivery(ctx, 10)

	require.ErrorIs(t, err, application.ErrDeliveryDisabled)
	require.Empty(t, got, "disabled delivery must select no candidates")

	after := snapshotSelectionContract(t, h, contract.ID, seller)
	require.Equal(t, before.status, after.status)
	require.True(t, before.plannedStart.Equal(after.plannedStart))
	require.True(t, before.plannedEnd.Equal(after.plannedEnd))
	require.Equal(t, before.finalizedAt, after.finalizedAt)
	require.Equal(t, before.allocBalance, after.allocBalance, "allocation must not move")
	require.Equal(t, before.ticketCount, after.ticketCount, "no ticket may be issued")
	require.Equal(t, before.qiCount, after.qiCount, "no QVI may be created")
	require.Equal(t, before.ledgerCount, after.ledgerCount, "no ledger transaction may be written")
	require.Equal(t, "active", after.status)
	require.Zero(t, after.ticketCount)
	require.Zero(t, after.qiCount)
	require.Nil(t, after.finalizedAt)
}

// TestSelectionGate_MissingConfigFailsClosedNotEnabled proves an unreadable
// switch is NOT interpreted as Enabled: an active contract is not selected and
// the failure is distinguishable from the intentional Disabled state.
func TestSelectionGate_MissingConfigFailsClosedNotEnabled(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	ctx := context.Background()

	seller := h.newSeller(t, 100_000)
	contract := createSelectionContract(t, h, seller, uuid.New())
	before := snapshotSelectionContract(t, h, contract.ID, seller)

	_, err := h.tdb.Pool().Exec(ctx,
		`DELETE FROM platform_configs WHERE key = 'promotion_delivery_enabled'`)
	require.NoError(t, err)

	handoff := newSelectionHandoff(h, &selectionOperability{})
	got, err := handoff.SelectForDelivery(ctx, 10)

	require.Error(t, err, "missing config must be an observable failure")
	require.NotErrorIs(t, err, application.ErrDeliveryDisabled,
		"config failure must stay distinguishable from intentional Disabled")
	require.Empty(t, got, "missing config must fail closed, never Enabled")

	after := snapshotSelectionContract(t, h, contract.ID, seller)
	require.Equal(t, before.status, after.status)
	require.True(t, before.plannedStart.Equal(after.plannedStart))
	require.True(t, before.plannedEnd.Equal(after.plannedEnd))
	require.Equal(t, before.finalizedAt, after.finalizedAt)
	require.Equal(t, before.allocBalance, after.allocBalance)
	require.Equal(t, before.ticketCount, after.ticketCount)
	require.Equal(t, before.qiCount, after.qiCount)
	require.Equal(t, before.ledgerCount, after.ledgerCount)
}

// TestSelectionGate_EnabledStillReturnsCandidates proves the normal switch
// keeps the canonical handoff working.
func TestSelectionGate_EnabledStillReturnsCandidates(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	ctx := context.Background()

	seller := h.newSeller(t, 100_000)
	contract := createSelectionContract(t, h, seller, uuid.New())

	handoff := newSelectionHandoff(h, &selectionOperability{})
	got, err := handoff.SelectForDelivery(ctx, 10)

	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, contract.ID, got[0].ContractID)
	require.Equal(t, seller, got[0].SellerID)
}
