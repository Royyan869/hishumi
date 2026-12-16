package midtrans

import "strings"

// PayoutStatus is the canonical payout status vocabulary shared by the Iris
// API client, the webhook parser, and the reconciliation mapper.
//
// Two verified input vocabularies are normalized here:
//   - Iris payout API: queued, processed, completed, failed
//   - Legacy disbursement callback: PENDING, SUCCESS, FAILED
//
// Unrecognized or empty input maps to PayoutStatusUnknown. Callers MUST NOT
// treat Unknown as success or failure.
type PayoutStatus string

const (
	// PayoutStatusQueued: created at Iris, waiting for approver/release.
	PayoutStatusQueued PayoutStatus = "queued"
	// PayoutStatusApproved: released by the Iris approver, not yet processed.
	PayoutStatusApproved PayoutStatus = "approved"
	// PayoutStatusRejected: rejected by the Iris approver (terminal failure).
	PayoutStatusRejected PayoutStatus = "rejected"
	// PayoutStatusProcessed: sent to the bank, not yet confirmed as received.
	PayoutStatusProcessed PayoutStatus = "processed"
	// PayoutStatusCompleted: confirmed received by the beneficiary (terminal success).
	PayoutStatusCompleted PayoutStatus = "completed"
	// PayoutStatusFailed: the payout failed (terminal failure).
	PayoutStatusFailed PayoutStatus = "failed"
	// PayoutStatusUnknown: unrecognized/empty status; no transition is implied.
	PayoutStatusUnknown PayoutStatus = "unknown"
)

// CanonicalPayoutStatus normalizes every supported raw status spelling
// (case-insensitive) into the canonical vocabulary. It deliberately does not
// accept internal withdrawal statuses such as SUBMITTED/SETTLING/SETTLED.
func CanonicalPayoutStatus(raw string) PayoutStatus {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "queued":
		return PayoutStatusQueued
	case "approved":
		return PayoutStatusApproved
	case "rejected":
		return PayoutStatusRejected
	case "processed", "pending":
		// Legacy callback PENDING and Iris processed are both non-terminal.
		return PayoutStatusProcessed
	case "completed", "success":
		// Legacy callback SUCCESS is terminal success.
		return PayoutStatusCompleted
	case "failed":
		return PayoutStatusFailed
	default:
		return PayoutStatusUnknown
	}
}

// IsTerminal reports whether the status is a final outcome.
func (s PayoutStatus) IsTerminal() bool {
	return s == PayoutStatusCompleted || s == PayoutStatusFailed || s == PayoutStatusRejected
}

// IsSuccess reports whether the status is terminal success.
func (s PayoutStatus) IsSuccess() bool {
	return s == PayoutStatusCompleted
}

// IsFailure reports whether the status is terminal failure.
func (s PayoutStatus) IsFailure() bool {
	return s == PayoutStatusFailed || s == PayoutStatusRejected
}

// IsPending reports whether the payout is still in flight or awaiting approval.
func (s PayoutStatus) IsPending() bool {
	return s == PayoutStatusQueued || s == PayoutStatusApproved || s == PayoutStatusProcessed
}
