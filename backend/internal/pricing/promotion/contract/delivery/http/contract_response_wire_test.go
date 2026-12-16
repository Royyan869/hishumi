package http

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	contractEntity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// ContractResponse wire contract — pause axis and terminal reason
//
// Owner decision D10 requires sellers to see a truthful end reason and the
// pause state. These tests pin the WIRE shape: pause_reason must appear
// separately from terminal_reason, and both must render as JSON null when they
// carry no meaning.
// ============================================================================

func baseContractForWire() *contractEntity.Contract {
	return &contractEntity.Contract{
		ID:                  uuid.New(),
		SellerID:            uuid.New(),
		Kind:                contractEntity.KindInternal,
		Status:              contractEntity.StatusActive,
		BudgetRupiah:        30_000,
		CPMRupiah:           7_500,
		DurationDays:        3,
		CreditAppliedRupiah: 30_000,
		AmountDueRupiah:     0,
		FundingExpiresAt:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PlannedStart:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PlannedFinish:       time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC),
		AllocationAccountID: uuid.New(),
		CreatedAt:           time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		UpdatedAt:           time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

func marshalResponse(t *testing.T, c *contractEntity.Contract) map[string]any {
	t.Helper()
	resp := toContractResponseWithGeography(c, []string{})
	raw, err := json.Marshal(resp)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

// An ACTIVE contract carries no pause timestamp and no terminal reason: both
// must be present as JSON null (not omitted, not empty string), and the paused
// counter must be present as 0.
func TestContractResponse_ActiveCarriesNullPauseAndReason(t *testing.T) {
	wire := marshalResponse(t, baseContractForWire())

	pausedAt, ok := wire["paused_at"]
	require.True(t, ok, "paused_at must be present on the wire")
	require.Nil(t, pausedAt, "an active contract has no pause timestamp")

	total, ok := wire["total_paused_seconds"]
	require.True(t, ok, "total_paused_seconds must be present on the wire")
	require.Equal(t, float64(0), total)

	reason, ok := wire["terminal_reason"]
	require.True(t, ok, "terminal_reason must be present on the wire")
	require.Nil(t, reason, "a non-terminal contract has no reason")

	pauseReason, ok := wire["pause_reason"]
	require.True(t, ok, "pause_reason must be present on the wire")
	require.Nil(t, pauseReason, "an active contract has no pause reason")
}

// A PAUSED contract exposes when the pause began and the accumulated total.
func TestContractResponse_PausedCarriesPauseState(t *testing.T) {
	c := baseContractForWire()
	c.Status = contractEntity.StatusPaused
	pausedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	c.PausedAt = &pausedAt
	c.TotalPausedSeconds = 7_200
	c.PauseReason = contractEntity.PauseSellerRequested

	wire := marshalResponse(t, c)

	require.Equal(t, "2026-01-02T03:04:05Z", wire["paused_at"])
	require.Equal(t, float64(7_200), wire["total_paused_seconds"])
	require.Equal(t, "SELLER_REQUESTED", wire["pause_reason"])
	require.Nil(t, wire["terminal_reason"], "paused is not terminal")
}

// A historical paused row with no recorded cause stays NULL; the API must not
// invent a reason from the status or terminal_reason.
func TestContractResponse_HistoricalPausedWithoutReasonStaysNull(t *testing.T) {
	c := baseContractForWire()
	c.Status = contractEntity.StatusPaused
	pausedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	c.PausedAt = &pausedAt

	wire := marshalResponse(t, c)

	require.Nil(t, wire["pause_reason"])
	require.Nil(t, wire["terminal_reason"])
}

// A FINALIZED contract exposes its truthful terminal reason.
func TestContractResponse_FinalizedCarriesTerminalReason(t *testing.T) {
	c := baseContractForWire()
	c.Status = contractEntity.StatusFinalized
	finalizedAt := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	c.FinalizedAt = &finalizedAt
	c.TerminalReason = contractEntity.TerminalSellerStopped
	c.PauseReason = contractEntity.PauseSellerRequested
	c.TotalPausedSeconds = 1_800

	wire := marshalResponse(t, c)

	require.Equal(t, "SELLER_STOPPED", wire["terminal_reason"])
	require.Equal(t, "SELLER_REQUESTED", wire["pause_reason"],
		"pause_reason is retained as audit history and is not overwritten by terminal_reason")
	require.Equal(t, float64(1_800), wire["total_paused_seconds"])
	require.Nil(t, wire["paused_at"], "a finalized contract is not paused")
}

// Each canonical reason survives the wire unchanged. This is the contract the
// Flutter layer will map to seller-friendly copy, so the raw vocabulary must
// never be silently rewritten.
func TestContractResponse_AllTerminalReasonsRoundTrip(t *testing.T) {
	reasons := []contractEntity.TerminalReason{
		contractEntity.TerminalPaymentExpired,
		contractEntity.TerminalFundingFailed,
		contractEntity.TerminalScheduleCompleted,
		contractEntity.TerminalSellerStopped,
		contractEntity.TerminalAdminStopped,
		contractEntity.TerminalTargetIneligible,
	}
	for _, reason := range reasons {
		t.Run(string(reason), func(t *testing.T) {
			c := baseContractForWire()
			c.Status = contractEntity.StatusFinalized
			c.TerminalReason = reason
			wire := marshalResponse(t, c)
			require.Equal(t, string(reason), wire["terminal_reason"])
		})
	}
}

// Each canonical pause reason survives the wire unchanged and never leaks into
// terminal_reason.
func TestContractResponse_AllPauseReasonsRoundTrip(t *testing.T) {
	reasons := []contractEntity.PauseReason{
		contractEntity.PauseSellerRequested,
		contractEntity.PauseTargetIneligible,
	}
	for _, reason := range reasons {
		t.Run(string(reason), func(t *testing.T) {
			c := baseContractForWire()
			c.Status = contractEntity.StatusPaused
			pausedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			c.PausedAt = &pausedAt
			c.PauseReason = reason
			wire := marshalResponse(t, c)
			require.Equal(t, string(reason), wire["pause_reason"])
			require.Nil(t, wire["terminal_reason"])
		})
	}
}
