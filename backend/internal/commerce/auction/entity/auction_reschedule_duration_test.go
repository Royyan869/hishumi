package entity

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// RESCHEDULE-AFTER-SETTLEMENT-FAILURE — ORIGINAL DURATION AUTHORITY
//
// Owner decision (corrected): a settlement-failure reschedule re-enters the
// market with the ORIGINAL duration the seller chose at schedule time, never
// the actual duration after an anti-sniping (soft-close) extension. Anti-sniping
// only ever moves EndAt forward, and AntiSnipeExtensionTotal records exactly how
// far, so the original duration is (EndAt - StartAt) - AntiSnipeExtensionTotal.
// These tests lock that rule and prove no path reconstructs the duration from an
// already-extended end_at.
// ============================================================================

func TestReschedule_OriginalDuration_OneMinuteStaysOneMinute(t *testing.T) {
	a := waitingAuction()
	now := time.Now()

	// Original schedule: exactly 1 minute. A late bid extended the actual end
	// by the per-bid soft-close window.
	a.StartAt = now.Add(-1 * time.Minute)
	a.EndAt = a.StartAt.Add(MinAuctionDuration + AntiSnipingExtension)
	a.AntiSnipeExtensionTotal = AntiSnipingExtension

	require.NoError(t, a.RescheduleAfterSettlementFailure())

	assert.Equal(t, MinAuctionDuration, a.EndAt.Sub(a.StartAt),
		"a 1-minute original schedule must reschedule at 1 minute, not 6")
	assert.Zero(t, a.AntiSnipeExtensionTotal)
}

func TestReschedule_OriginalDuration_FourDaysStaysFourDays(t *testing.T) {
	a := waitingAuction()
	now := time.Now()

	// Original schedule: exactly 96 hours (the canonical maximum). The
	// run recorded the full cumulative soft-close budget, so the actual span
	// is 96h + 30m. Recovery must still strip the recorded extension.
	a.StartAt = now.Add(-MaxAuctionDuration)
	a.EndAt = a.StartAt.Add(MaxAuctionDuration).Add(MaxAntiSnipingTotalExtension)
	a.AntiSnipeExtensionTotal = MaxAntiSnipingTotalExtension

	require.NoError(t, a.RescheduleAfterSettlementFailure())

	assert.Equal(t, MaxAuctionDuration, a.EndAt.Sub(a.StartAt),
		"a 96-hour original schedule must reschedule at exactly 96 hours, not 96h30m")
	assert.Zero(t, a.AntiSnipeExtensionTotal)
}

func TestReschedule_OriginalDuration_ExcludesFullExtensionBudget(t *testing.T) {
	a := waitingAuction()
	now := time.Now()

	const original = 2*24*time.Hour + 7*time.Hour + 13*time.Minute
	a.StartAt = now.Add(-original)
	a.EndAt = a.StartAt.Add(original).Add(MaxAntiSnipingTotalExtension)
	a.AntiSnipeExtensionTotal = MaxAntiSnipingTotalExtension

	// Counter-proof: the raw (already-extended) span is original + extension...
	rawExtended := a.EndAt.Sub(a.StartAt)
	require.Equal(t, original+MaxAntiSnipingTotalExtension, rawExtended)

	require.NoError(t, a.RescheduleAfterSettlementFailure())

	// ...but the new run is built from the ORIGINAL duration only.
	assert.Equal(t, original, a.EndAt.Sub(a.StartAt),
		"the new run must NOT be reconstructed from the extended end_at")
	assert.NotEqual(t, rawExtended, a.EndAt.Sub(a.StartAt))
}

func TestReschedule_OriginalDuration_ResetsSettlementContext(t *testing.T) {
	a := waitingAuction()
	now := time.Now()

	const original = 48 * time.Hour
	a.StartAt = now.Add(-original)
	a.EndAt = a.StartAt.Add(original).Add(AntiSnipingExtension)
	a.AntiSnipeExtensionTotal = AntiSnipingExtension

	orderID := uuid.New()
	a.OrderID = &orderID
	resolved := now
	a.ShippingResolvedAt = &resolved
	a.SellerActionRequired = true
	a.SellerQuoteProvided = true
	bid := int64(250_000)
	winner := uuid.New()
	a.CurrentBid = &bid
	a.CurrentWinnerID = &winner
	a.SettlementMethod = SettlementMethodBidWin

	require.NoError(t, a.RescheduleAfterSettlementFailure())

	assert.Equal(t, original, a.EndAt.Sub(a.StartAt))
	assert.Nil(t, a.OrderID)
	assert.Nil(t, a.ShippingResolvedAt)
	assert.False(t, a.SellerActionRequired)
	assert.False(t, a.SellerQuoteProvided)
	assert.Nil(t, a.CurrentBid)
	assert.Nil(t, a.CurrentWinnerID)
	assert.Empty(t, a.SettlementMethod)
	assert.Zero(t, a.AntiSnipeExtensionTotal)
}

func TestReschedule_OriginalDuration_StripsPartialAbsoluteCapExtension(t *testing.T) {
	a := waitingAuction()

	// Original 48h schedule that received a PARTIAL absolute-cap grant (2m):
	// recovery must subtract exactly what was granted, not a full 5m window.
	const original = 48 * time.Hour
	now := time.Now()
	a.StartAt = now.Add(-original)
	a.EndAt = a.StartAt.Add(original).Add(2 * time.Minute)
	a.AntiSnipeExtensionTotal = 2 * time.Minute

	require.NoError(t, a.RescheduleAfterSettlementFailure())

	assert.Equal(t, original, a.EndAt.Sub(a.StartAt),
		"recovery must restore the original duration after a partial extension")
	assert.Zero(t, a.AntiSnipeExtensionTotal)
}

func TestReschedule_RejectsOriginalDurationAbove96Hours(t *testing.T) {
	a := waitingAuction()
	now := time.Now()

	// No extension recorded, but the schedule itself exceeds the legal initial
	// maximum — a corrupt/inconsistent row. The reschedule must reject it rather
	// than silently clamp it to a length the seller never chose.
	a.StartAt = now.Add(-(MaxAuctionDuration + time.Hour))
	a.EndAt = now
	a.AntiSnipeExtensionTotal = 0

	err := a.RescheduleAfterSettlementFailure()
	var durErr *ErrAuctionDurationOutOfRange
	require.ErrorAs(t, err, &durErr)
	assert.Equal(t, StatusWaitingSettlement, a.Status,
		"a rejected reschedule must leave the status untouched")
}

func TestReschedule_RejectsFiveDayOriginalDuration(t *testing.T) {
	a := waitingAuction()
	now := time.Now()

	a.StartAt = now.Add(-(5 * 24 * time.Hour))
	a.EndAt = now
	a.AntiSnipeExtensionTotal = 0

	err := a.RescheduleAfterSettlementFailure()
	var durErr *ErrAuctionDurationOutOfRange
	require.ErrorAs(t, err, &durErr)
	assert.Equal(t, StatusWaitingSettlement, a.Status)
}

func TestReschedule_RejectsOriginalDurationBelowOneMinute(t *testing.T) {
	a := waitingAuction()
	now := time.Now()

	a.StartAt = now.Add(-30 * time.Second)
	a.EndAt = now
	a.AntiSnipeExtensionTotal = 0

	err := a.RescheduleAfterSettlementFailure()
	var durErr *ErrAuctionDurationOutOfRange
	require.ErrorAs(t, err, &durErr)
	assert.Equal(t, StatusWaitingSettlement, a.Status)
}
