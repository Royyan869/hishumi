// Package capability provides the canonical capability string constants for the
// fine-grained authorization system.
//
// CAPABILITY NAMING CONVENTION:
//
//	{cluster}.{resource}.{action}
//
// RULES:
// - All capabilities are explicit string constants
// - No hierarchy or inheritance
// - No implied capabilities
// - Each capability must be explicitly granted
//
// DESIGN PHILOSOPHY:
// - MINIMAL: Only essential capabilities for current domain needs
// - EXPLICIT: No magic strings, all capabilities defined here
// - AUDITABLE: Every capability check is traceable to a constant
// - STRING-BASED: No types, no generics, simple string comparison
//
// DO NOT:
// - Add hierarchy/inheritance
// - Add implied capability logic
// - Add generic permission framework
// - Add policy engine
package capability

import "sync"

// Capability represents a fine-grained permission string.
// Format: {cluster}.{resource}.{action}
type Capability string

// String returns the capability string.
func (c Capability) String() string {
	return string(c)
}

// ============================================================
// FINANCE CLUSTER
// ============================================================

const (
	// CapFinanceWithdrawRead - Can view withdrawal requests
	CapFinanceWithdrawRead Capability = "finance.withdraw.read"

	// CapFinancePayoutWhitelistAuditRead - Read-only access to payout pilot
	// whitelist audit records in canonical audit_records. Deliberately
	// separate from CapFinanceWithdrawRead and does not grant whitelist
	// management, withdrawal, or payout authority.
	CapFinancePayoutWhitelistAuditRead Capability = "finance.payout_whitelist_audit.read"

	// CapFinanceWithdrawReview - Can review/approve/reject withdrawal requests
	CapFinanceWithdrawReview Capability = "finance.withdraw.review"

	// CapFinanceResolutionManage - Can manage financial resolution cases
	// (list/detail, decision, settlement retry). Single authority for the
	// canonical order-resolution scope; system-owned settlement execution
	// is separate and capability-free.
	CapFinanceResolutionManage Capability = "finance.resolution.manage"

	// CapFinancePaymentMethodView - Can view canonical payment methods and
	// their fee config (admin list/detail/preview). PASS_18W.
	CapFinancePaymentMethodView Capability = "finance.payment_method.view"

	// CapFinancePaymentMethodManage - Can edit a payment method's fee
	// formula, enabled status, display name, sort order, and Midtrans
	// channel mapping. Separate from CapFinancePaymentMethodView so an
	// operator can be granted read-only visibility without edit power.
	// Editing only affects payments created after the change â€” see
	// paymentmethod/infrastructure/repository.PaymentMethodRepository.Update.
	// PASS_18W.
	CapFinancePaymentMethodManage Capability = "finance.payment_method.manage"
)

// ============================================================
// GOVERNANCE CLUSTER
// ============================================================

const (
	// CapGovernanceDashboardView - Can view admin dashboard
	CapGovernanceDashboardView Capability = "governance.dashboard.view"

	// CapGovernanceNotificationReplay - Can manually replay a terminal
	// per-token push failure. Separate from read-only dashboard visibility.
	CapGovernanceNotificationReplay Capability = "governance.notification.replay"

	// CapGovernanceOutboxReplay - Can manually replay a dead-letter outbox
	// event back into the existing outbox worker. Dedicated operational
	// authority, separate from dashboard visibility and push replay.
	CapGovernanceOutboxReplay Capability = "governance.outbox.replay"

	// CapGovernanceAlertRead - Can view platform alerts (system health, SLA, fraud signals)
	CapGovernanceAlertRead Capability = "governance.alert.read"

	// CapGovernanceAlertResolve - Can acknowledge, resolve, or mark false-positive on alerts
	CapGovernanceAlertResolve Capability = "governance.alert.resolve"

	// CapGovernanceUserRead - Can view user details and lists
	CapGovernanceUserRead Capability = "governance.user.read"

	// CapGovernanceUserSuspend - Can suspend user accounts
	CapGovernanceUserSuspend Capability = "governance.user.suspend"

	// CapGovernanceUserBan - Can ban user accounts
	CapGovernanceUserBan Capability = "governance.user.ban"

	// CapGovernanceUserActivate - Can activate suspended user accounts.
	// NOTE: Cannot activate banned accounts â€” use CapGovernanceUserUnban.
	CapGovernanceUserActivate Capability = "governance.user.activate"

	// CapGovernanceUserUnban - Can explicitly unban a banned user account.
	// This is a separate, higher-privilege capability from activate.
	// Ban reversal requires explicit intent, not generic activation.
	CapGovernanceUserUnban Capability = "governance.user.unban"

	// CapGovernanceRoleAssign - Can assign roles to users
	CapGovernanceRoleAssign Capability = "governance.role.assign"

	// CapGovernanceCapabilityAssign - Can grant/revoke capabilities
	CapGovernanceCapabilityAssign Capability = "governance.capability.assign"

	// CapGovernanceAuditRead - Can view audit logs
	CapGovernanceAuditRead Capability = "governance.audit.read"

	// CapGovernanceAuctionCancel - Can emergency-cancel any seller's auction
	// under governance authority (unreachable/abusive seller, trust-and-safety
	// stop). Separate from seller-facing auction cancel; does not grant any
	// seller/selling authority.
	CapGovernanceAuctionCancel Capability = "governance.auction.cancel"
)

// ============================================================
// MODERATION CLUSTER
// ============================================================

const (
	// CapModerationCaseRead - Can view moderation cases and reports
	CapModerationCaseRead Capability = "moderation.case.read"

	// CapModerationContentView - Can view reported content
	CapModerationContentView Capability = "moderation.post.view"

	// CapModerationContentRemove - Can remove content
	CapModerationContentRemove Capability = "moderation.post.remove"

	// CapModerationCaseResolve - Can resolve moderation cases
	CapModerationCaseResolve Capability = "moderation.case.resolve"

	// CapModerationEvidenceRead - Can view original hidden moderation evidence
	CapModerationEvidenceRead Capability = "moderation.evidence.read"

	// CapModerationAppealRead - Can view moderation appeals (list/detail/pending).
	// Appeal content is escalation/governance content and requires appeal-specific
	// trust â€” it is NOT implied by CapModerationCaseRead, even though both are
	// "read" capabilities in the same cluster.
	CapModerationAppealRead Capability = "moderation.appeal.read"

	// CapModerationAppealReview - Can review moderation appeals (decide/resolve)
	CapModerationAppealReview Capability = "moderation.appeal.review"
)

// ============================================================
// PROMOTION CLUSTER
// ============================================================

const (

	// CapPromotionContractReview - Can review (approve/reject) submitted
	// promotion campaigns and govern External creative validity.
	CapPromotionContractReview Capability = "promotion.contract.review"

	// CapPromotionContractStop - Can stop a running promotion contract on the
	// platform's behalf. Deliberately separate from the creative-review
	// capability: reviewing material and terminating a live campaign are
	// different authorities.
	CapPromotionContractStop Capability = "promotion.contract.stop"
)

// ============================================================
// SELLER CLUSTER
// ============================================================

const (
	// CapUserVerificationReview - Can review global user KYC requests.
	// WIRE VALUE DEFERRED: the stored capability string remains
	// "seller.verification.review" because the protected notification worker
	// uses that literal for admin fanout. Rename only in coordination.
	CapUserVerificationReview Capability = "seller.verification.review"

	// CapSellerSubscriptionRecover - Can manually recover a settled subscription payment
	// that has no corresponding seller_subscriptions row (webhook miss scenario).
	// Gates: POST /admin/seller-subscriptions/recover/:payment_id
	CapSellerSubscriptionRecover Capability = "seller.subscription.recover"
)

// ============================================================
// ORDER CLUSTER
// ============================================================

const (
	// CapOrderRead - Can view all orders (admin)
	CapOrderRead Capability = "order.read"
)

// ============================================================
// CONFIG CLUSTER
// ============================================================

const (
	// CapConfigView - Can view platform configuration
	CapConfigView Capability = "config.view"

	// CapConfigUpdateGeneral - Can update general platform configuration
	CapConfigUpdateGeneral Capability = "config.update.general"

	// CapConfigUpdateFinancial - Can update financial platform configuration
	// Financial configs include: for_sale_commission_percent, auction_commission_percent,
	// min_withdrawal, max_withdrawal, withdrawal_threshold.
	CapConfigUpdateFinancial Capability = "config.update.financial"
)

// ============================================================
// SUPPORT CLUSTER
// ============================================================

const (
	// CapSupportTicketRead - Can view all support tickets
	CapSupportTicketRead Capability = "support.ticket.read"

	// CapSupportTicketRespond - Can respond to support tickets
	CapSupportTicketRespond Capability = "support.ticket.respond"

	// CapSupportTicketClaim - Can claim support tickets
	CapSupportTicketClaim Capability = "support.ticket.claim"

	// CapSupportTicketResolve - Can resolve support tickets
	CapSupportTicketResolve Capability = "support.ticket.resolve"

	// CapSupportAdminRead - Can view support admin statistics and lists
	CapSupportAdminRead Capability = "support.admin.read"
)

// ============================================================
// CANONICAL CAPABILITY UNIVERSE
// ============================================================

// canonicalCapabilities is the ONE AND ONLY canonical capability universe.
//
// Every consumer derives from this single list:
//   - IsValid / AllCapabilities / AllCapabilityStrings
//   - the governance capability catalog served to the admin dashboard
//   - capability assignment validation
//   - full-access derivation (see full_access.go)
//   - bootstrap-admin initial/recovery grant
//
// DO NOT create a second capability list anywhere. Adding a capability here
// must automatically surface it in the dashboard catalog and in the
// derived full-access universe. There is no separate catalog to maintain.
var canonicalCapabilities = []Capability{
	CapFinanceWithdrawRead,
	CapFinancePayoutWhitelistAuditRead,
	CapFinanceWithdrawReview,
	CapFinanceResolutionManage,
	CapFinancePaymentMethodView,
	CapFinancePaymentMethodManage,
	CapGovernanceDashboardView,
	CapGovernanceNotificationReplay,
	CapGovernanceOutboxReplay,
	CapGovernanceAlertRead,
	CapGovernanceAlertResolve,
	CapGovernanceUserRead,
	CapGovernanceUserSuspend,
	CapGovernanceUserBan,
	CapGovernanceUserActivate,
	CapGovernanceUserUnban,
	CapGovernanceRoleAssign,
	CapGovernanceCapabilityAssign,
	CapGovernanceAuditRead,
	CapGovernanceAuctionCancel,
	CapModerationCaseRead,
	CapModerationContentView,
	CapModerationContentRemove,
	CapModerationCaseResolve,
	CapModerationEvidenceRead,
	CapModerationAppealRead,
	CapModerationAppealReview,
	CapPromotionContractReview,
	CapPromotionContractStop,
	CapUserVerificationReview,
	CapSellerSubscriptionRecover,
	CapOrderRead,
	CapConfigView,
	CapConfigUpdateGeneral,
	CapConfigUpdateFinancial,
	CapSupportTicketRead,
	CapSupportTicketRespond,
	CapSupportTicketClaim,
	CapSupportTicketResolve,
	CapSupportAdminRead,
}

// AllCapabilities returns the canonical capability universe.
func AllCapabilities() []Capability {
	out := make([]Capability, len(canonicalCapabilities))
	copy(out, canonicalCapabilities)
	return out
}

// AllCapabilityStrings returns the canonical capability universe as strings.
func AllCapabilityStrings() []string {
	out := make([]string, 0, len(canonicalCapabilities))
	for _, c := range canonicalCapabilities {
		out = append(out, c.String())
	}
	return out
}

var (
	canonicalIndexOnce sync.Once
	canonicalIndex     map[string]Capability
)

// canonicalIndexMap lazily builds the string â†’ capability index of the
// canonical universe. Built once; the universe is a compile-time constant.
func canonicalIndexMap() map[string]Capability {
	canonicalIndexOnce.Do(func() {
		canonicalIndex = make(map[string]Capability, len(canonicalCapabilities))
		for _, c := range canonicalCapabilities {
			canonicalIndex[c.String()] = c
		}
	})
	return canonicalIndex
}

// IsValid checks if a string is a valid capability constant.
// This is used to ensure only known capabilities are granted.
func IsValid(cap string) bool {
	_, ok := canonicalIndexMap()[cap]
	return ok
}
