package application

import (
	"time"

	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/internal/finance"
)

// ============================================================================
// CANONICAL PACING ENVELOPE — pure, shared by every promotion kind
// ============================================================================
//
// One formula, no second copy. The delivery service delegates here; the tests
// call it directly. This removes the historical drift risk where two test
// files hand-copied the arithmetic and could silently diverge from production.
//
// Pacing rule (unchanged from the original V1 envelope):
//
//	fraction = effectiveElapsed / effectiveTotal
//	expected = budget × fraction
//	tolerance = expected × 4/3     (the documented 1.33x envelope)
//	spent    = floor(qualifiedImpressions × cpm / 1000)
//	throttle ⟺ spent > tolerance ∧ fraction < 0.8
//
// PAUSE CORRECTION (Owner decisions D2/D3):
// A paused contract does not consume purchased duration, and resume already
// shifted planned_finish forward by the paused total. Both the elapsed and the
// total window must therefore have the SAME paused duration removed, otherwise
// the suspended time would look like delivery time and distort the envelope.
//
// When a contract has never been paused (totalPaused = 0, pausedAt = nil) the
// arithmetic reduces EXACTLY to the pre-pause formula, so Internal promotion
// behaviour is byte-identical.
// ============================================================================

// PacingInput is the neutral input of the pacing decision. It deliberately
// carries no repository or entity dependency so both kinds and both test
// suites can call it.
type PacingInput struct {
	BudgetRupiah      int64
	CPMRupiah         int64
	PlannedStart      time.Time
	PlannedFinish     time.Time
	TotalPaused       time.Duration
	PausedAt          *time.Time // non-nil only while currently paused
	Now               time.Time
	QualifiedImpressions int64
}

// PacingResult is the envelope evaluation.
type PacingResult struct {
	// Fraction is effectiveElapsed / effectiveTotal, clamped to [0, 1].
	Fraction float64
	// Expected is the budget that SHOULD have been spent by now.
	Expected int64
	// Tolerance is the allowed envelope (expected + 1/3).
	Tolerance int64
	// Spent is the approximate spend derived from qualified impressions.
	Spent int64
	// Throttle reports whether issuance must be refused.
	Throttle bool
}

// EvaluatePacing computes the pacing envelope for one contract.
//
// It returns ok=false when the window is unusable (zero/negative total or the
// contract is beyond its finish), which callers translate into
// ErrContractNotActive. A spend-count read failure is the caller's
// responsibility (fail-open) — this function takes the count as input.
func EvaluatePacing(in PacingInput) (PacingResult, bool) {
	if in.PlannedStart.IsZero() || in.PlannedFinish.IsZero() {
		return PacingResult{}, false
	}

	// Paused time still accumulating (currently paused) is added to the
	// completed total so the correction stays truthful mid-pause.
	paused := in.TotalPaused
	if in.PausedAt != nil {
		if d := in.Now.Sub(*in.PausedAt); d > 0 {
			paused += d
		}
	}

	rawTotal := in.PlannedFinish.Sub(in.PlannedStart)
	elapsed := in.Now.Sub(in.PlannedStart)
	if elapsed < 0 {
		elapsed = 0
	}
	if rawTotal <= 0 {
		// A window that cannot be measured imposes no envelope.
		return PacingResult{}, true
	}
	if elapsed > rawTotal {
		// Past planned finish — ordinary issuance must stop.
		return PacingResult{}, false
	}

	effectiveTotal := rawTotal - paused
	if effectiveTotal <= 0 {
		// Entire purchased window was paused away: nothing has been delivered
		// in "active" time, so no pacing constraint can be violated yet.
		return PacingResult{Fraction: 0}, true
	}
	effectiveElapsed := elapsed - paused
	if effectiveElapsed < 0 {
		effectiveElapsed = 0
	}
	if effectiveElapsed > effectiveTotal {
		effectiveElapsed = effectiveTotal
	}

	fraction := float64(effectiveElapsed) / float64(effectiveTotal)
	expected := int64(float64(in.BudgetRupiah) * fraction)
	tolerance := expected + expected/3

	spent, err := finance.PromotionCumulativeSpend(in.QualifiedImpressions, in.CPMRupiah)
	if err != nil {
		// Defensive: the arithmetic rejects only negative/overflow inputs,
		// which the caller already validated. Treat as "no spend known".
		spent = 0
	}

	return PacingResult{
		Fraction:  fraction,
		Expected:  expected,
		Tolerance: tolerance,
		Spent:     spent,
		Throttle:  spent > tolerance && fraction < 0.8,
	}, true
}

// PacingInputFromContract adapts a contract row to the neutral pacing input.
func PacingInputFromContract(c *entity.Contract, now time.Time, qualifiedImpressions int64) PacingInput {
	return PacingInput{
		BudgetRupiah:         c.BudgetRupiah,
		CPMRupiah:            c.CPMRupiah,
		PlannedStart:         c.PlannedStart,
		PlannedFinish:        c.PlannedFinish,
		TotalPaused:          time.Duration(c.TotalPausedSeconds) * time.Second,
		PausedAt:             c.PausedAt,
		Now:                  now,
		QualifiedImpressions: qualifiedImpressions,
	}
}
