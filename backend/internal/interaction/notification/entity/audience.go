package entity

import "fmt"

// Audience is the canonical classification of who a notification row is FOR.
//
// It is written once at insert by the canonical insert authority and stored
// as row metadata. It is NEVER re-derived at read time from the notification
// type, actor kind, user role, or the caller's capability — the column is the
// authority, not a filter heuristic.
//
//	AudiencePersonal  — personal user notification (the default).
//	AudienceAdminWork — work that surfaces in the Admin Work Inbox
//	                    (KYC, moderation report, appeal, support,
//	                    resolution, withdrawal).
//	AudienceAdminAlert — operational notification tied to the Admin Alerts
//	                    mechanism (e.g. money.refund_failed); never shown in
//	                    the Work Inbox.
type Audience string

const (
	AudiencePersonal   Audience = "personal"
	AudienceAdminWork  Audience = "admin_work"
	AudienceAdminAlert Audience = "admin_alert"
)

// ErrInvalidAudience is returned when an audience value is not one of the
// three canonical values.
var ErrInvalidAudience = fmt.Errorf("notification: invalid audience")

// Validate reports whether the audience is one of the canonical values. The
// zero value is invalid: producers must write an explicit audience (the
// canonical insert authority defaults an unset audience to personal before
// persistence, and the schema default guards every other path).
func (a Audience) Validate() error {
	switch a {
	case AudiencePersonal, AudienceAdminWork, AudienceAdminAlert:
		return nil
	default:
		return fmt.Errorf("%w: %q", ErrInvalidAudience, string(a))
	}
}

// String renders the audience for logs.
func (a Audience) String() string { return string(a) }

// AdminWorkCategory is a server-side display filter applied AFTER the
// audience predicate. It is not a classification authority: a row appears in
// the inbox because audience = admin_work; the category only narrows which
// admin_work rows a query returns.
type AdminWorkCategory string

const (
	AdminWorkCategoryVerification AdminWorkCategory = "verification"
	AdminWorkCategoryModeration   AdminWorkCategory = "moderation"
	AdminWorkCategoryAppeal       AdminWorkCategory = "appeal"
	AdminWorkCategorySupport      AdminWorkCategory = "support"
	AdminWorkCategoryResolution   AdminWorkCategory = "resolution"
	AdminWorkCategoryWithdrawal   AdminWorkCategory = "withdrawal"
)

// adminWorkCategoryTypes is the single server-side mapping from inbox
// category to the admin-fanout notification types it narrows to. Personal
// rows that share one of these types (e.g. the seller copy of
// withdrawal.requested) never match because every scoped query also carries
// the audience = admin_work predicate.
var adminWorkCategoryTypes = map[AdminWorkCategory][]NotificationType{
	AdminWorkCategoryVerification: {"seller.verification.submitted"},
	AdminWorkCategoryModeration:   {"moderation.report.submitted"},
	AdminWorkCategoryAppeal:       {"moderation.appeal.submitted"},
	AdminWorkCategorySupport:      {"support.ticket.created", "support.ticket.user_responded"},
	AdminWorkCategoryResolution: {
		TypeResolutionSellerRejected,
		TypeResolutionAdminReview,
		TypeResolutionSettlementPending,
		TypeResolutionSettlementFailed,
	},
	AdminWorkCategoryWithdrawal: {"withdrawal.requested"},
}

// AdminWorkCategoryTypes resolves an inbox category filter to the admin-fanout
// notification types it narrows to. ok=false for unknown categories.
func AdminWorkCategoryTypes(category AdminWorkCategory) (types []NotificationType, ok bool) {
	types, ok = adminWorkCategoryTypes[category]
	return types, ok
}

// ValidAdminWorkCategory reports whether the category is a known inbox filter.
func ValidAdminWorkCategory(category AdminWorkCategory) bool {
	_, ok := adminWorkCategoryTypes[category]
	return ok
}
