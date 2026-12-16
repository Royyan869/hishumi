package entity

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPlaceBid_AntiSniping_OutsideWindow_NoExtension proves a bid landing
// well before the closing window leaves EndAt untouched.
func TestPlaceBid_AntiSniping_OutsideWindow_NoExtension(t *testing.T) {
	auction := createTestAuction()
	auction.Status = StatusActive
	now := time.Now()
	auction.EndAt = now.Add(10 * time.Minute) // outside the 5-minute window

	originalEnd := auction.EndAt
	err := auction.PlaceBid(uuid.New(), auction.StartPrice, now)
	require.NoError(t, err)

	assert.Equal(t, originalEnd, auction.EndAt, "bid outside the closing window must not extend EndAt")
	assert.Equal(t, time.Duration(0), auction.AntiSnipeExtensionTotal)
}

// TestPlaceBid_AntiSniping_InsideWindow_Extends proves a bid landing inside
// the final 5 minutes extends EndAt by exactly 5 minutes.
func TestPlaceBid_AntiSniping_InsideWindow_Extends(t *testing.T) {
	auction := createTestAuction()
	auction.Status = StatusActive
	now := time.Now()
	auction.EndAt = now.Add(2 * time.Minute) // inside the 5-minute window

	originalEnd := auction.EndAt
	err := auction.PlaceBid(uuid.New(), auction.StartPrice, now)
	require.NoError(t, err)

	assert.Equal(t, originalEnd.Add(AntiSnipingExtension), auction.EndAt)
	assert.Equal(t, AntiSnipingExtension, auction.AntiSnipeExtensionTotal)
}

// TestPlaceBid_AntiSniping_AtExactWindowBoundary_Extends proves the window is
// inclusive: a bid exactly AntiSnipingWindow before EndAt still extends.
func TestPlaceBid_AntiSniping_AtExactWindowBoundary_Extends(t *testing.T) {
	auction := createTestAuction()
	auction.Status = StatusActive
	now := time.Now()
	auction.EndAt = now.Add(AntiSnipingWindow)

	err := auction.PlaceBid(uuid.New(), auction.StartPrice, now)
	require.NoError(t, err)
	assert.Equal(t, AntiSnipingExtension, auction.AntiSnipeExtensionTotal)
}

// TestPlaceBid_AntiSniping_CapEnforced proves the cumulative extension never
// exceeds MaxAntiSnipingTotalExtension, regardless of how many late bids land.
func TestPlaceBid_AntiSniping_CapEnforced(t *testing.T) {
	auction := createTestAuction()
	auction.Status = StatusActive
	auction.StartPrice = 10000
	auction.BidIncrement = 1000
	now := time.Now()
	auction.EndAt = now.Add(1 * time.Minute) // inside window

	bidAmount := auction.StartPrice
	extensionsApplied := 0
	maxPossibleExtensions := int(MaxAntiSnipingTotalExtension/AntiSnipingExtension) + 2 // deliberately overshoot the cap

	for i := 0; i < maxPossibleExtensions; i++ {
		// Keep re-arming the closing window so every bid in the loop lands
		// inside it (simulates a sustained sniping war), isolating the cap
		// as the only thing that should stop further extension.
		auction.EndAt = now.Add(1 * time.Minute)

		err := auction.PlaceBid(uuid.New(), bidAmount, now)
		require.NoError(t, err)
		bidAmount += auction.BidIncrement

		if auction.AntiSnipeExtensionTotal < MaxAntiSnipingTotalExtension {
			extensionsApplied++
		}
	}

	assert.Equal(t, MaxAntiSnipingTotalExtension, auction.AntiSnipeExtensionTotal,
		"cumulative extension must be capped at MaxAntiSnipingTotalExtension")
	assert.Greater(t, extensionsApplied, 0, "at least one extension should have been applied before the cap")
}

// TestPlaceBid_AntiSniping_BidAfterEnd_StillRejected proves the anti-sniping
// feature does not create a loophole around the hard end-time cutoff — a bid
// at/after the current EndAt is rejected exactly as before.
func TestPlaceBid_AntiSniping_BidAfterEnd_StillRejected(t *testing.T) {
	auction := createTestAuction()
	auction.Status = StatusActive
	now := time.Now()
	auction.EndAt = now.Add(-1 * time.Minute) // already ended

	err := auction.PlaceBid(uuid.New(), auction.StartPrice, now)
	assert.Error(t, err)
	assert.IsType(t, &AuctionEndedError{}, err)
	assert.Equal(t, time.Duration(0), auction.AntiSnipeExtensionTotal)
}

// TestPlaceBid_AntiSniping_FullExtensionWhenFitsAbsoluteCap proves a bid
// inside the window on a run far from the absolute cap still extends by the
// full per-bid amount.
func TestPlaceBid_AntiSniping_FullExtensionWhenFitsAbsoluteCap(t *testing.T) {
	auction := createTestAuction()
	auction.Status = StatusActive
	auction.StartPrice = 10000
	auction.BidIncrement = 1000
	now := time.Now()

	// 24-hour run with 1 minute left: far from StartAt + 96h.
	auction.StartAt = now.Add(-(24*time.Hour - time.Minute))
	auction.EndAt = now.Add(1 * time.Minute)
	require.NoError(t, ValidateAuctionTiming(auction.StartAt, auction.EndAt))

	originalEnd := auction.EndAt
	err := auction.PlaceBid(uuid.New(), auction.StartPrice, now)
	require.NoError(t, err)

	assert.Equal(t, originalEnd.Add(AntiSnipingExtension), auction.EndAt)
	assert.Equal(t, AntiSnipingExtension, auction.AntiSnipeExtensionTotal)
	assert.LessOrEqual(t, auction.EndAt.Sub(auction.StartAt), MaxAuctionDuration)
}

// TestPlaceBid_AntiSniping_PartialExtensionAtAbsoluteCap proves the extension
// is trimmed to the absolute remainder when a full 5 minutes would cross
// StartAt + 96 hours. The recorded total tracks the ACTUAL granted time.
func TestPlaceBid_AntiSniping_PartialExtensionAtAbsoluteCap(t *testing.T) {
	auction := createTestAuction()
	auction.Status = StatusActive
	auction.StartPrice = 10000
	auction.BidIncrement = 1000
	now := time.Now()

	// Duration 96h - 2m with 1 minute left: only 2m of absolute headroom.
	auction.EndAt = now.Add(1 * time.Minute)
	auction.StartAt = auction.EndAt.Add(-(MaxAuctionDuration - 2*time.Minute))
	require.NoError(t, ValidateAuctionTiming(auction.StartAt, auction.EndAt))

	err := auction.PlaceBid(uuid.New(), auction.StartPrice, now)
	require.NoError(t, err)

	assert.Equal(t, auction.StartAt.Add(MaxAuctionDuration), auction.EndAt,
		"the extension must stop exactly at the absolute cap")
	assert.Equal(t, 2*time.Minute, auction.AntiSnipeExtensionTotal,
		"the total must record the partial grant, not the full 5 minutes")
}

// TestPlaceBid_AntiSniping_NoExtensionAtAbsoluteCap proves that once the
// actual end has reached StartAt + 96h, a late bid still succeeds (bidding
// rules unchanged) but no longer moves EndAt.
func TestPlaceBid_AntiSniping_NoExtensionAtAbsoluteCap(t *testing.T) {
	auction := createTestAuction()
	auction.Status = StatusActive
	auction.StartPrice = 10000
	auction.BidIncrement = 1000
	now := time.Now()

	auction.StartAt = now.Add(-(MaxAuctionDuration - time.Minute))
	auction.EndAt = auction.StartAt.Add(MaxAuctionDuration)
	auction.AntiSnipeExtensionTotal = 0
	endBeforeBid := auction.EndAt

	err := auction.PlaceBid(uuid.New(), auction.StartPrice, now)
	require.NoError(t, err, "bidding must still succeed once the absolute cap is reached")
	assert.Equal(t, endBeforeBid, auction.EndAt, "EndAt must not cross StartAt + 96h")
	assert.Zero(t, auction.AntiSnipeExtensionTotal)
}

// TestPlaceBid_AntiSniping_RepeatedExtensionsNeverExceedAbsoluteCap proves a
// sustained sniping war can never push the actual end past StartAt + 96h:
// full grants shrink to a partial grant, then to no-ops.
func TestPlaceBid_AntiSniping_RepeatedExtensionsNeverExceedAbsoluteCap(t *testing.T) {
	auction := createTestAuction()
	auction.Status = StatusActive
	auction.StartPrice = 10000
	auction.BidIncrement = 1000

	start := time.Now().Add(-(MaxAuctionDuration - 11*time.Minute))
	auction.StartAt = start
	auction.EndAt = start.Add(MaxAuctionDuration - 10*time.Minute)

	bidAmount := auction.StartPrice
	now := auction.EndAt.Add(-1 * time.Minute) // inside the window
	for i := 0; i < 5; i++ {
		err := auction.PlaceBid(uuid.New(), bidAmount, now)
		require.NoError(t, err)
		bidAmount += auction.BidIncrement
		assert.LessOrEqual(t, auction.EndAt.Sub(auction.StartAt), MaxAuctionDuration,
			"no single extension may cross the absolute cap (iteration %d)", i)
		// Re-arm the closing window for the next bid without moving StartAt.
		now = auction.EndAt.Add(-1 * time.Minute)
	}

	assert.Equal(t, start.Add(MaxAuctionDuration), auction.EndAt)
	assert.Equal(t, 10*time.Minute, auction.AntiSnipeExtensionTotal,
		"two full 5-minute grants reach the cap; the rest are no-ops")
}

// TestPlaceBid_AntiSniping_ExtendsPastCap_NoOp proves that once the cap is
// reached, further late bids succeed (bidding itself is unaffected) but stop
// extending EndAt — the auction still ends normally.
func TestPlaceBid_AntiSniping_ExtendsPastCap_NoOp(t *testing.T) {
	auction := createTestAuction()
	auction.Status = StatusActive
	auction.StartPrice = 10000
	auction.BidIncrement = 1000
	auction.AntiSnipeExtensionTotal = MaxAntiSnipingTotalExtension // already at the cap
	now := time.Now()
	auction.EndAt = now.Add(1 * time.Minute)
	endBeforeBid := auction.EndAt

	err := auction.PlaceBid(uuid.New(), auction.StartPrice, now)
	require.NoError(t, err, "bidding must still succeed even once the anti-sniping cap is reached")
	assert.Equal(t, endBeforeBid, auction.EndAt, "EndAt must not move once the cap is reached")
	assert.Equal(t, MaxAntiSnipingTotalExtension, auction.AntiSnipeExtensionTotal)
}
