package application_test

import (
	"testing"
	"time"

	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/stretchr/testify/require"
)

// P1 — A never-paused contract produces EXACTLY the pre-pause envelope.
// This is the backward-compatibility proof: Internal behaviour cannot change.
func TestPacing_NeverPausedMatchesLegacyEnvelope(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	total := 72 * time.Hour

	// Mirror of the ORIGINAL formula the codebase shipped before pause support.
	legacy := func(elapsed time.Duration, spent int64, budget int64) bool {
		expected := int64(float64(budget) * float64(elapsed) / float64(total))
		tolerance := expected + expected/3
		return spent > tolerance && float64(elapsed)/float64(total) < 0.8
	}

	cases := []struct {
		name    string
		elapsed time.Duration
		spent   int64
	}{
		{"over envelope at 12h", 12 * time.Hour, 20_000},
		{"under envelope at 12h", 12 * time.Hour, 1_000},
		{"past 80% never throttles", 60 * time.Hour, 29_000},
		{"nothing spent", 24 * time.Hour, 0},
		{"exact tolerance boundary", 24 * time.Hour, 10_000},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := application.EvaluatePacing(application.PacingInput{
				BudgetRupiah:         30_000,
				CPMRupiah:            7_500,
				PlannedStart:         start,
				PlannedFinish:        start.Add(total),
				Now:                  start.Add(tc.elapsed),
				QualifiedImpressions: impressionsForSpend(tc.spent, 7_500),
			})
			require.True(t, ok, "window must be usable")
			require.Equal(t, legacy(tc.elapsed, tc.spent, 30_000), got.Throttle,
				"never-paused pacing must match the legacy formula exactly")
		})
	}
}

// P2 — paused time is excluded from BOTH elapsed and total.
// 10-day window, paused day 3→5 (2 days). At day 7 the contract has delivered
// for 5 of its 10 purchased days → fraction 0.5, NOT 0.7.
func TestPacing_PausedTimeIsExcluded(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	plannedFinish := start.Add(10 * day).Add(2 * day) // resume shifted it

	got, ok := application.EvaluatePacing(application.PacingInput{
		BudgetRupiah:         100_000,
		CPMRupiah:            7_500,
		PlannedStart:         start,
		PlannedFinish:        plannedFinish,
		TotalPaused:          2 * day,
		Now:                  start.Add(7 * day),
		QualifiedImpressions: 0,
	})
	require.True(t, ok)
	require.InDelta(t, 0.5, got.Fraction, 0.0001,
		"5 delivered days out of 10 purchased days")
	require.Equal(t, int64(50_000), got.Expected)
}

// P3 — two pauses accumulate correctly.
// 10-day window; paused 3→5 then 7→8 (3 days total). At day 9:
// delivered = 9 − 3 = 6 days of 10 → 0.6.
func TestPacing_MultiplePausesAccumulate(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	day := 24 * time.Hour

	got, ok := application.EvaluatePacing(application.PacingInput{
		BudgetRupiah:         100_000,
		CPMRupiah:            7_500,
		PlannedStart:         start,
		PlannedFinish:        start.Add(10 * day).Add(3 * day),
		TotalPaused:          3 * day,
		Now:                  start.Add(9 * day),
		QualifiedImpressions: 0,
	})
	require.True(t, ok)
	require.InDelta(t, 0.6, got.Fraction, 0.0001)
}

// P4 — a currently-paused contract accrues live paused time, so the envelope
// does not advance while suspended (D2: no throttling judgement mid-pause).
func TestPacing_CurrentlyPausedAccruesLivePauseTime(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	pausedAt := start.Add(2 * day)

	got, ok := application.EvaluatePacing(application.PacingInput{
		BudgetRupiah:         100_000,
		CPMRupiah:            7_500,
		PlannedStart:         start,
		PlannedFinish:        start.Add(10 * day), // not yet shifted
		TotalPaused:          0,
		PausedAt:             &pausedAt,
		Now:                  start.Add(5 * day), // 3 days suspended
		QualifiedImpressions: 0,
	})
	require.True(t, ok)
	// effectiveElapsed = 5 − 3 = 2, effectiveTotal = 10 − 3 = 7 → 0.2857…
	require.InDelta(t, 2.0/7.0, got.Fraction, 0.0001,
		"live pause time must not count as delivered time")
}

// P5 — a window that is entirely beyond its finish is not usable.
func TestPacing_PastFinishIsNotUsable(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	_, ok := application.EvaluatePacing(application.PacingInput{
		BudgetRupiah:  30_000,
		CPMRupiah:     7_500,
		PlannedStart:  start,
		PlannedFinish: start.Add(24 * time.Hour),
		Now:           start.Add(48 * time.Hour),
	})
	require.False(t, ok, "past-finish contracts must not issue")
}

// P6 — an unset window is not usable.
func TestPacing_UnsetWindowIsNotUsable(t *testing.T) {
	_, ok := application.EvaluatePacing(application.PacingInput{BudgetRupiah: 1})
	require.False(t, ok)
}

// P7 — spending is derived from the SAME cumulative CPM authority the billing
// path uses (one arithmetic, no second formula).
func TestPacing_SpendUsesCumulativeCPM(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	day := 24 * time.Hour

	got, _ := application.EvaluatePacing(application.PacingInput{
		BudgetRupiah:         100_000,
		CPMRupiah:            7_500,
		PlannedStart:         start,
		PlannedFinish:        start.Add(10 * day),
		Now:                  start.Add(5 * day),
		QualifiedImpressions: 3,
	})
	// S(3) = floor(3*7500/1000) = 22
	require.Equal(t, int64(22), got.Spent)
}

// impressionsForSpend returns the impression count whose cumulative CPM spend
// equals (or nearly equals) want. Used so the legacy-parity test drives pacing
// with the SAME spend definition the production path uses.
func impressionsForSpend(want, cpm int64) int64 {
	if cpm <= 0 || want <= 0 {
		return 0
	}
	return want * 1000 / cpm
}
