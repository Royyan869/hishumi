package entity

import (
	"fmt"
	"time"
)

const (
	// MinAuctionDuration is the minimum INITIAL auction duration (owner-approved):
	// exactly 1 minute. This bound applies to the initial schedule only.
	MinAuctionDuration = 1 * time.Minute
	// MaxAuctionDuration is the maximum auction duration (owner-approved):
	// exactly 96 hours (4 x 24 hours). This is the ABSOLUTE cap on the actual
	// end time measured from StartAt: the initial schedule must fit within it,
	// and a legitimate anti-sniping extension may NOT push end_at beyond it
	// (see applyAntiSnipingExtension, also bounded by MaxAntiSnipingTotalExtension).
	MaxAuctionDuration = 96 * time.Hour

	// AntiSnipingWindow is how close to EndAt a bid must land to trigger a
	// soft-close extension (owner-approved).
	AntiSnipingWindow = 5 * time.Minute
	// AntiSnipingExtension is how far EndAt is pushed back per triggering bid.
	AntiSnipingExtension = 5 * time.Minute
	// MaxAntiSnipingTotalExtension caps the cumulative soft-close extension an
	// auction may receive, regardless of how many late bids land.
	MaxAntiSnipingTotalExtension = 30 * time.Minute

	// scheduledStartClockSkewTolerance absorbs request/network latency so a
	// scheduled start requested for "now" isn't rejected for landing a few
	// hundred milliseconds in the past by the time it reaches the server.
	scheduledStartClockSkewTolerance = 1 * time.Minute

	// MaxScheduledStartHorizon is the maximum time in the future a scheduled
	// auction may be set to start, measured from the authoritative server time
	// supplied to the timing resolution path. Owner-approved: exactly 30 days
	// (720 hours). This is the single canonical domain authority for the
	// scheduled-start horizon — no handler, service, or worker may duplicate
	// this policy.
	MaxScheduledStartHorizon = 30 * 24 * time.Hour
)

// StartMode selects how a newly created auction begins its lifecycle.
type StartMode string

const (
	// StartModeNow starts the auction immediately using server time.
	StartModeNow StartMode = "now"
	// StartModeScheduled starts the auction at a seller-chosen future time.
	StartModeScheduled StartMode = "scheduled"
)

// ErrEndAtNotAfterStartAt is returned when end_at does not strictly follow start_at.
var ErrEndAtNotAfterStartAt = fmt.Errorf("end_at must be after start_at")

// ErrScheduledStartRequired is returned when start_mode=scheduled but no
// scheduled start time was provided.
var ErrScheduledStartRequired = fmt.Errorf("scheduled_start_at is required when start_mode is scheduled")

// ErrInvalidStartMode is returned for an unrecognized start_mode value.
var ErrInvalidStartMode = fmt.Errorf(`invalid start_mode: must be "now" or "scheduled"`)

// ErrAuctionDurationOutOfRange is returned when an auction's duration
// (end_at - start_at) falls outside the owner-approved bounds.
type ErrAuctionDurationOutOfRange struct {
	Duration time.Duration
	Min      time.Duration
	Max      time.Duration
}

func (e *ErrAuctionDurationOutOfRange) Error() string {
	return fmt.Sprintf("auction duration %s is out of range: must be between %s and %s", e.Duration, e.Min, e.Max)
}

// ErrScheduledStartMustBeFuture is returned when a scheduled auction start
// time is not in the future (beyond a small clock-skew tolerance).
type ErrScheduledStartMustBeFuture struct {
	ScheduledStartAt time.Time
	Now              time.Time
}

func (e *ErrScheduledStartMustBeFuture) Error() string {
	return fmt.Sprintf("scheduled start_at %s must be in the future (now: %s)",
		e.ScheduledStartAt.Format(time.RFC3339), e.Now.Format(time.RFC3339))
}

// ErrAuctionEndAlreadyPassed is returned when scheduling an auction whose
// end_at has already elapsed — such an auction would end the instant it starts.
type ErrAuctionEndAlreadyPassed struct {
	EndAt time.Time
	Now   time.Time
}

func (e *ErrAuctionEndAlreadyPassed) Error() string {
	return fmt.Sprintf("auction end_at %s must be in the future (now: %s)",
		e.EndAt.Format(time.RFC3339), e.Now.Format(time.RFC3339))
}

// ErrScheduledStartBeyondHorizon is returned when a scheduled auction start
// time exceeds the owner-approved maximum horizon (30 days from server now).
type ErrScheduledStartBeyondHorizon struct {
	ScheduledStartAt time.Time
	Now              time.Time
	MaxHorizon       time.Duration
}

func (e *ErrScheduledStartBeyondHorizon) Error() string {
	return fmt.Sprintf("scheduled start_at %s exceeds maximum horizon of %s from now (%s)",
		e.ScheduledStartAt.Format(time.RFC3339), e.MaxHorizon, e.Now.Format(time.RFC3339))
}

// ValidateAuctionTiming enforces the owner-approved INITIAL auction timing
// invariants that must hold for any create, relist, or scheduled update of
// start_at/end_at:
//   - end_at must be strictly after start_at;
//   - the resulting initial duration must be within
//     [MinAuctionDuration, MaxAuctionDuration] (1 minute .. 96 hours).
//
// This is the single source of truth for initial timing bounds — it is called
// from ResolveAuctionTiming (create/relist path) and directly from the
// UpdateScheduled entity method, so no path can bypass it. It is deliberately
// NOT called after an anti-sniping extension: the initial schedule was already
// validated, and the extension path enforces the same absolute cap directly
// (StartAt + MaxAuctionDuration) inside applyAntiSnipingExtension.
// UI validation is a convenience only.
func ValidateAuctionTiming(startAt, endAt time.Time) error {
	if !endAt.After(startAt) {
		return ErrEndAtNotAfterStartAt
	}
	duration := endAt.Sub(startAt)
	if duration < MinAuctionDuration || duration > MaxAuctionDuration {
		return &ErrAuctionDurationOutOfRange{Duration: duration, Min: MinAuctionDuration, Max: MaxAuctionDuration}
	}
	return nil
}

// RequireFutureScheduledStart validates that startAt is in the future (beyond
// a small clock-skew tolerance). Shared by ResolveAuctionTiming (create) and
// UpdateScheduled (entity method) so a scheduled auction's start can never be
// edited into the past.
func RequireFutureScheduledStart(startAt, now time.Time) error {
	if !startAt.After(now.Add(-scheduledStartClockSkewTolerance)) {
		return &ErrScheduledStartMustBeFuture{ScheduledStartAt: startAt, Now: now}
	}
	return nil
}

// RequireFutureAuctionEnd validates that endAt is still ahead of the
// authoritative clock (allowing the same schedule-time skew tolerance), so a
// schedule action can never commit an auction that is already over.
//
// Deliberately distinct from RequireFutureScheduledStart: a START may
// legitimately be now or already past — StartModeNow resolves start_at to the
// server clock and create schedules it in the same transaction. An END
// may not. This is the gate that stops a relisted auction, whose end_at
// elapsed during the finished run, from being scheduled straight into an
// instant end.
func RequireFutureAuctionEnd(endAt, now time.Time) error {
	if !endAt.After(now.Add(-scheduledStartClockSkewTolerance)) {
		return &ErrAuctionEndAlreadyPassed{EndAt: endAt, Now: now}
	}
	return nil
}

// RequireScheduledStartWithinHorizon validates that startAt does not exceed
// the owner-approved 30-day horizon from the authoritative server time.
func RequireScheduledStartWithinHorizon(startAt, now time.Time) error {
	if startAt.After(now.Add(MaxScheduledStartHorizon)) {
		return &ErrScheduledStartBeyondHorizon{ScheduledStartAt: startAt, Now: now, MaxHorizon: MaxScheduledStartHorizon}
	}
	return nil
}

// ResolveAuctionTiming resolves the authoritative start_at from the seller's
// chosen start mode, then validates the seller-chosen absolute end_at against
// the owner-approved initial duration bounds and (for scheduled starts) the
// future-start and 30-day horizon invariants.
//
// The seller chooses the END instant directly; duration is DERIVED as
// end_at - start_at and never accepted as a separate client authority.
//
// now must always be the server clock — never client-supplied — so an
// immediate-start request cannot be backdated by a client with a skewed
// clock, and the initial duration is always measured from a trustworthy origin.
func ResolveAuctionTiming(mode StartMode, scheduledStartAt *time.Time, endAt time.Time, now time.Time) (startAt, resolvedEndAt time.Time, err error) {
	var start time.Time
	switch mode {
	case StartModeNow:
		start = now
	case StartModeScheduled:
		if scheduledStartAt == nil {
			return time.Time{}, time.Time{}, ErrScheduledStartRequired
		}
		if err := RequireFutureScheduledStart(*scheduledStartAt, now); err != nil {
			return time.Time{}, time.Time{}, err
		}
		if err := RequireScheduledStartWithinHorizon(*scheduledStartAt, now); err != nil {
			return time.Time{}, time.Time{}, err
		}
		start = *scheduledStartAt
	default:
		return time.Time{}, time.Time{}, ErrInvalidStartMode
	}

	if endAt.IsZero() {
		return time.Time{}, time.Time{}, ErrEndAtNotAfterStartAt
	}
	if err := ValidateAuctionTiming(start, endAt); err != nil {
		return time.Time{}, time.Time{}, err
	}
	return start, endAt, nil
}
