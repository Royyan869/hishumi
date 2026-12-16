package worker

import midtransPayout "github.com/hishumi/backend/pkg/midtrans"

// webhookStatusFromCanonical is the single canonical-to-callback mapping used by
// webhook parsing and reconciliation.
//
// Unknown statuses never become success or failure; callers must leave the
// payout in its current non-final state and surface the unknown for review.
func webhookStatusFromCanonical(status midtransPayout.PayoutStatus) WebhookStatus {
	switch status {
	case midtransPayout.PayoutStatusCompleted:
		return WebhookStatusSuccess
	case midtransPayout.PayoutStatusProcessed:
		return WebhookStatusPending
	case midtransPayout.PayoutStatusQueued:
		return WebhookStatusQueued
	case midtransPayout.PayoutStatusApproved:
		return WebhookStatusApproved
	case midtransPayout.PayoutStatusFailed:
		return WebhookStatusFailed
	case midtransPayout.PayoutStatusRejected:
		return WebhookStatusRejected
	default:
		return WebhookStatusUnknown
	}
}
