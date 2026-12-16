package http

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	notificationEntity "github.com/hishumi/backend/internal/interaction/notification/entity"
	notificationrepoimpl "github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	"github.com/hishumi/backend/internal/middleware"
	"github.com/hishumi/backend/internal/platform/capability"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// Admin Work Inbox status projection (Phase 2D.1B).
//
// The inbox remains a notification history: every row keeps its audience,
// is_read, pagination, and ordering semantics. This file adds a read-only,
// additive enrichment — WorkStatusProjection — resolved from the canonical
// domain entity of each row at request time (snapshot, not real-time).
//
// Capability gating uses the existing authority only: the Actor resolved
// per-request by ActorContextInject (routes v1 group) and read via
// middleware.HasCapability. No new capability, no second authorization
// system, no action-capability check. A domain whose read capability the
// current admin lacks (or that resolves to no actor at all) projects as
// `restricted` WITHOUT any domain lookup — not even a timing-visible one.

// Projection states. The frontend distinguishes all four; null/omission is
// never used to smuggle meaning.
const (
	// WorkStatusAvailable means the canonical domain status was read.
	WorkStatusAvailable = "available"
	// WorkStatusRestricted means the current admin lacks the domain's read
	// capability. No domain row was read.
	WorkStatusRestricted = "restricted"
	// WorkStatusMissing means the canonical domain row was not found.
	WorkStatusMissing = "missing"
	// WorkStatusUnavailable means the domain key was invalid or the stored
	// status is outside the canonical runtime vocabulary.
	WorkStatusUnavailable = "unavailable"
)

// Support assignment states. The assignee UUID (or any other admin identity)
// never leaves the backend.
const (
	AssignmentUnassigned      = "unassigned"
	AssignmentAssignedToMe    = "assigned_to_me"
	AssignmentAssignedToOther = "assigned_to_other"
)

// WorkStatusProjection is the additive per-item enrichment for Admin Work
// Inbox rows. Single-axis domains fill Status (+Terminal); resolution fills
// the dual-axis CaseStatus/SettlementStatus/Closed triple (+Terminal=Closed);
// support additionally fills Assignment. Restricted/missing/unavailable rows
// carry State (+Domain) only.
type WorkStatusProjection struct {
	State            string `json:"state"`
	Domain           string `json:"domain,omitempty"`
	Status           string `json:"status,omitempty"`
	Terminal         *bool  `json:"terminal,omitempty"`
	CaseStatus       string `json:"case_status,omitempty"`
	SettlementStatus string `json:"settlement_status,omitempty"`
	Closed           *bool  `json:"closed,omitempty"`
	Assignment       string `json:"assignment,omitempty"`
}

// workDomainCapabilities is the per-request read-capability verdict for the
// six inbox domains. Resolved once per request, before any domain lookup.
type workDomainCapabilities struct {
	verification bool
	moderation   bool
	appeal       bool
	support      bool
	resolution   bool
	withdrawal   bool
}

// has reports whether the domain's read capability is held.
func (c workDomainCapabilities) has(domain notificationEntity.AdminWorkCategory) bool {
	switch domain {
	case notificationEntity.AdminWorkCategoryVerification:
		return c.verification
	case notificationEntity.AdminWorkCategoryModeration:
		return c.moderation
	case notificationEntity.AdminWorkCategoryAppeal:
		return c.appeal
	case notificationEntity.AdminWorkCategorySupport:
		return c.support
	case notificationEntity.AdminWorkCategoryResolution:
		return c.resolution
	case notificationEntity.AdminWorkCategoryWithdrawal:
		return c.withdrawal
	default:
		return false
	}
}

// resolveWorkDomainCapabilities reads the current actor's read capabilities
// from the request context. No actor (or resolution failure upstream) yields
// all-false, which fail-closes every projection to restricted.
func resolveWorkDomainCapabilities(c *gin.Context) workDomainCapabilities {
	return workDomainCapabilities{
		verification: middleware.HasCapability(c, capability.CapUserVerificationReview.String()),
		moderation:   middleware.HasCapability(c, capability.CapModerationCaseRead.String()),
		appeal:       middleware.HasCapability(c, capability.CapModerationAppealRead.String()),
		support:      middleware.HasCapability(c, capability.CapSupportTicketRead.String()),
		resolution:   middleware.HasCapability(c, capability.CapFinanceResolutionManage.String()),
		withdrawal:   middleware.HasCapability(c, capability.CapFinanceWithdrawRead.String()),
	}
}

// workStatusBatchStore is the batch-lookup seam. Production wiring is
// *notificationrepoimpl.WorkStatusStore; tests inject fakes. Each method
// issues at most one query per call.
type workStatusBatchStore interface {
	BatchVerificationStatus(ctx context.Context, tx db.Tx, userIDs []uuid.UUID) (map[uuid.UUID]string, error)
	BatchModerationCaseStatus(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]string, error)
	BatchAppealStatus(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]string, error)
	BatchSupportTicketState(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]notificationrepoimpl.TicketWorkState, error)
	BatchResolutionCaseState(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]notificationrepoimpl.ResolutionWorkState, error)
	BatchWithdrawalStatus(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// workDomainForType maps an admin-work notification type to its inbox domain.
// Unknown types (including any future admin_work fanout not covered by this
// phase) yield ok=false and project as unavailable — never guessed.
func workDomainForType(t notificationEntity.NotificationType) (notificationEntity.AdminWorkCategory, bool) {
	switch t {
	case "seller.verification.submitted":
		return notificationEntity.AdminWorkCategoryVerification, true
	case "moderation.report.submitted":
		return notificationEntity.AdminWorkCategoryModeration, true
	case "moderation.appeal.submitted":
		return notificationEntity.AdminWorkCategoryAppeal, true
	case "support.ticket.created", "support.ticket.user_responded":
		return notificationEntity.AdminWorkCategorySupport, true
	case notificationEntity.TypeResolutionSellerRejected,
		notificationEntity.TypeResolutionAdminReview,
		notificationEntity.TypeResolutionSettlementPending,
		notificationEntity.TypeResolutionSettlementFailed:
		return notificationEntity.AdminWorkCategoryResolution, true
	case "withdrawal.requested":
		return notificationEntity.AdminWorkCategoryWithdrawal, true
	default:
		return "", false
	}
}

// projectionDataKey is the data-map key carrying the canonical domain
// identity for each domain. Moderation and resolution deliberately have no
// entity_id fallback: their entity_id carries the report ID / settlement
// attempt UUID, which must never be used as a case identity.
func projectionDataKey(domain notificationEntity.AdminWorkCategory) string {
	switch domain {
	case notificationEntity.AdminWorkCategoryVerification:
		return "sellerId"
	case notificationEntity.AdminWorkCategoryModeration:
		return "caseId"
	case notificationEntity.AdminWorkCategoryAppeal:
		return "appealId"
	case notificationEntity.AdminWorkCategorySupport:
		return "ticketId"
	case notificationEntity.AdminWorkCategoryResolution:
		return "caseId"
	case notificationEntity.AdminWorkCategoryWithdrawal:
		return "withdrawalId"
	default:
		return ""
	}
}

// projectionKey extracts the canonical domain key for a notification. The
// entity_id fallback applies only where the producer provably stores the
// canonical ID as entity_id (KYC user id, appeal id, ticket id, withdrawal
// id). It never applies to moderation (entity_id = report) or resolution
// (entity_id = attempt for settlement rows).
func projectionKey(n *notificationEntity.Notification, domain notificationEntity.AdminWorkCategory) (uuid.UUID, bool) {
	if key := projectionDataKey(domain); key != "" {
		if v, ok := n.Data[key]; ok {
			if s, ok := v.(string); ok {
				if id, err := uuid.Parse(s); err == nil && id != uuid.Nil {
					return id, true
				}
			}
		}
	}
	switch domain {
	case notificationEntity.AdminWorkCategoryVerification,
		notificationEntity.AdminWorkCategoryAppeal,
		notificationEntity.AdminWorkCategorySupport,
		notificationEntity.AdminWorkCategoryWithdrawal:
		if n.EntityID != uuid.Nil {
			return n.EntityID, true
		}
	default:
		// No fallback: a wrong-typed key is worse than unavailable.
	}
	return uuid.Nil, false
}

// Canonical runtime status vocabularies. Each set mirrors the domain entity
// constants (cited); anything outside the set projects as unavailable —
// unknown statuses are never silently treated as terminal or non-terminal.
//
//   - verification: governance/verification/entity/user_verification.go
//     (StatusNotSubmitted…StatusUnderInvestigation; terminal = revoked only)
//   - moderation: governance/moderation/entity/canonical_case.go
//     (open/resolved; terminal = resolved)
//   - appeal: governance/moderation/entity/appeal.go
//     (pending/approved/rejected; terminal = reviewed)
//   - support: governance/support/entity/ticket_status.go
//     (open/in_progress/waiting_user/resolved/closed; terminal = closed only —
//     resolved is reopenable)
//   - resolution: commerce/order/resolution/entity/resolution_case.go
//     (business + settlement axes; closed = closed_at IS NOT NULL)
//   - withdrawal: finance/infrastructure/repository/withdraw_repository.go
//     (IsFinal = SETTLED/COMPLETED/FAILED/FAILED_FINAL; SETTLED and COMPLETED
//     stay distinct)
var (
	verificationCanonicalStatuses = map[string]bool{
		"not_submitted": true, "pending_review": true, "needs_resubmission": true,
		"approved": true, "rejected": true, "suspended": true,
		"revoked": true, "under_investigation": true,
	}
	moderationCaseCanonicalStatuses = map[string]bool{"open": true, "resolved": true}
	appealCanonicalStatuses         = map[string]bool{"pending": true, "approved": true, "rejected": true}
	supportTicketCanonicalStatuses  = map[string]bool{
		"open": true, "in_progress": true, "waiting_user": true,
		"resolved": true, "closed": true,
	}
	resolutionCaseCanonicalStatuses = map[string]bool{
		"awaiting_seller": true, "admin_review": true, "resolved_refund": true,
		"resolved_product_refund": true, "resolved_release": true,
	}
	resolutionSettlementCanonicalStatuses = map[string]bool{
		"none": true, "pending": true, "succeeded": true, "failed": true,
	}
	withdrawalTerminalStatuses = map[string]bool{
		"SETTLED": true, "COMPLETED": true, "FAILED": true, "FAILED_FINAL": true,
	}
	withdrawalCanonicalStatuses = map[string]bool{
		"REQUESTED": true, "PROCESSING": true, "SUBMITTED": true, "SETTLING": true,
		"SETTLED": true, "COMPLETED": true, "FAILED": true, "FAILED_RETRYABLE": true,
		"FAILED_FINAL": true, "PILOT_BLOCKED": true, "SUBMISSION_UNCERTAIN": true,
		"AWAITING_APPROVAL": true,
	}
)

func boolPtr(b bool) *bool { return &b }

// fetchedWorkStates holds one page's batch-lookup results.
type fetchedWorkStates struct {
	verifications map[uuid.UUID]string
	cases         map[uuid.UUID]string
	appeals       map[uuid.UUID]string
	tickets       map[uuid.UUID]notificationrepoimpl.TicketWorkState
	resolutions   map[uuid.UUID]notificationrepoimpl.ResolutionWorkState
	withdrawals   map[uuid.UUID]string
	// failed marks domains whose batch lookup errored; their items project
	// as unavailable instead of failing the page.
	failed map[notificationEntity.AdminWorkCategory]bool
}

// projectWorkStatuses enriches one inbox page. It never returns an error:
// missing rows map to missing, invalid keys or unknown statuses to
// unavailable, store failures to unavailable for that domain, and capability
// gaps to restricted (with zero domain lookups).
func (h *NotificationHandler) projectWorkStatuses(
	ctx context.Context,
	tx db.Tx,
	adminID uuid.UUID,
	caps workDomainCapabilities,
	notifications []*notificationEntity.Notification,
) map[uuid.UUID]WorkStatusProjection {
	out := make(map[uuid.UUID]WorkStatusProjection, len(notifications))
	if len(notifications) == 0 {
		return out
	}

	// 1. Collect distinct keys per domain — only for held capabilities.
	keys := map[notificationEntity.AdminWorkCategory]map[uuid.UUID]struct{}{}
	keyOf := map[uuid.UUID]uuid.UUID{} // notification ID -> domain key
	domainOf := map[uuid.UUID]notificationEntity.AdminWorkCategory{}
	for _, n := range notifications {
		domain, ok := workDomainForType(n.Type)
		if !ok {
			out[n.ID] = WorkStatusProjection{State: WorkStatusUnavailable}
			continue
		}
		domainOf[n.ID] = domain
		if !caps.has(domain) {
			out[n.ID] = WorkStatusProjection{State: WorkStatusRestricted, Domain: string(domain)}
			continue
		}
		key, ok := projectionKey(n, domain)
		if !ok {
			out[n.ID] = WorkStatusProjection{State: WorkStatusUnavailable, Domain: string(domain)}
			continue
		}
		keyOf[n.ID] = key
		if keys[domain] == nil {
			keys[domain] = map[uuid.UUID]struct{}{}
		}
		keys[domain][key] = struct{}{}
	}

	// 2. Batch-fetch. One query per present domain, at most. A nil store
	// (or a store failure) degrades to unavailable — never to an error.
	fetched := &fetchedWorkStates{failed: map[notificationEntity.AdminWorkCategory]bool{}}
	if h.workStore != nil {
		fetch := func(domain notificationEntity.AdminWorkCategory, ids map[uuid.UUID]struct{}, do func([]uuid.UUID) error) {
			if len(ids) == 0 {
				return
			}
			list := make([]uuid.UUID, 0, len(ids))
			for id := range ids {
				list = append(list, id)
			}
			if err := do(list); err != nil {
				h.log.Warn("admin inbox: work status lookup failed; degrading to unavailable",
					zap.String("domain", string(domain)),
					zap.Error(err),
				)
				fetched.failed[domain] = true
			}
		}
		if ids, ok := keys[notificationEntity.AdminWorkCategoryVerification]; ok {
			fetch(notificationEntity.AdminWorkCategoryVerification, ids, func(list []uuid.UUID) error {
				m, err := h.workStore.BatchVerificationStatus(ctx, tx, list)
				if err == nil {
					fetched.verifications = m
				}
				return err
			})
		}
		if ids, ok := keys[notificationEntity.AdminWorkCategoryModeration]; ok {
			fetch(notificationEntity.AdminWorkCategoryModeration, ids, func(list []uuid.UUID) error {
				m, err := h.workStore.BatchModerationCaseStatus(ctx, tx, list)
				if err == nil {
					fetched.cases = m
				}
				return err
			})
		}
		if ids, ok := keys[notificationEntity.AdminWorkCategoryAppeal]; ok {
			fetch(notificationEntity.AdminWorkCategoryAppeal, ids, func(list []uuid.UUID) error {
				m, err := h.workStore.BatchAppealStatus(ctx, tx, list)
				if err == nil {
					fetched.appeals = m
				}
				return err
			})
		}
		if ids, ok := keys[notificationEntity.AdminWorkCategorySupport]; ok {
			fetch(notificationEntity.AdminWorkCategorySupport, ids, func(list []uuid.UUID) error {
				m, err := h.workStore.BatchSupportTicketState(ctx, tx, list)
				if err == nil {
					fetched.tickets = m
				}
				return err
			})
		}
		if ids, ok := keys[notificationEntity.AdminWorkCategoryResolution]; ok {
			fetch(notificationEntity.AdminWorkCategoryResolution, ids, func(list []uuid.UUID) error {
				m, err := h.workStore.BatchResolutionCaseState(ctx, tx, list)
				if err == nil {
					fetched.resolutions = m
				}
				return err
			})
		}
		if ids, ok := keys[notificationEntity.AdminWorkCategoryWithdrawal]; ok {
			fetch(notificationEntity.AdminWorkCategoryWithdrawal, ids, func(list []uuid.UUID) error {
				m, err := h.workStore.BatchWithdrawalStatus(ctx, tx, list)
				if err == nil {
					fetched.withdrawals = m
				}
				return err
			})
		}
	} else {
		for domain := range keys {
			fetched.failed[domain] = true
		}
	}

	// 3. Assemble per item.
	for _, n := range notifications {
		if _, done := out[n.ID]; done {
			continue
		}
		domain := domainOf[n.ID]
		key := keyOf[n.ID]
		out[n.ID] = assembleWorkProjection(domain, key, adminID, fetched)
	}
	return out
}

// assembleWorkProjection maps one fetched domain row to its projection.
// Unknown statuses fail closed to unavailable (never assumed terminal).
func assembleWorkProjection(
	domain notificationEntity.AdminWorkCategory,
	key uuid.UUID,
	adminID uuid.UUID,
	fetched *fetchedWorkStates,
) WorkStatusProjection {
	if fetched.failed[domain] {
		return WorkStatusProjection{State: WorkStatusUnavailable, Domain: string(domain)}
	}
	switch domain {
	case notificationEntity.AdminWorkCategoryVerification:
		status, ok := fetched.verifications[key]
		if !ok {
			return WorkStatusProjection{State: WorkStatusMissing, Domain: string(domain)}
		}
		if !verificationCanonicalStatuses[status] {
			return WorkStatusProjection{State: WorkStatusUnavailable, Domain: string(domain)}
		}
		return WorkStatusProjection{State: WorkStatusAvailable, Domain: string(domain),
			Status: status, Terminal: boolPtr(status == "revoked")}
	case notificationEntity.AdminWorkCategoryModeration:
		status, ok := fetched.cases[key]
		if !ok {
			return WorkStatusProjection{State: WorkStatusMissing, Domain: string(domain)}
		}
		if !moderationCaseCanonicalStatuses[status] {
			return WorkStatusProjection{State: WorkStatusUnavailable, Domain: string(domain)}
		}
		return WorkStatusProjection{State: WorkStatusAvailable, Domain: string(domain),
			Status: status, Terminal: boolPtr(status == "resolved")}
	case notificationEntity.AdminWorkCategoryAppeal:
		status, ok := fetched.appeals[key]
		if !ok {
			return WorkStatusProjection{State: WorkStatusMissing, Domain: string(domain)}
		}
		if !appealCanonicalStatuses[status] {
			return WorkStatusProjection{State: WorkStatusUnavailable, Domain: string(domain)}
		}
		return WorkStatusProjection{State: WorkStatusAvailable, Domain: string(domain),
			Status: status, Terminal: boolPtr(status != "pending")}
	case notificationEntity.AdminWorkCategorySupport:
		st, ok := fetched.tickets[key]
		if !ok {
			return WorkStatusProjection{State: WorkStatusMissing, Domain: string(domain)}
		}
		if !supportTicketCanonicalStatuses[st.Status] {
			return WorkStatusProjection{State: WorkStatusUnavailable, Domain: string(domain)}
		}
		assignment := AssignmentAssignedToOther
		switch {
		case st.AssignedAdminID == nil:
			assignment = AssignmentUnassigned
		case *st.AssignedAdminID == adminID:
			assignment = AssignmentAssignedToMe
		}
		return WorkStatusProjection{State: WorkStatusAvailable, Domain: string(domain),
			Status: st.Status, Terminal: boolPtr(st.Status == "closed"), Assignment: assignment}
	case notificationEntity.AdminWorkCategoryResolution:
		st, ok := fetched.resolutions[key]
		if !ok {
			return WorkStatusProjection{State: WorkStatusMissing, Domain: string(domain)}
		}
		if !resolutionCaseCanonicalStatuses[st.Status] ||
			!resolutionSettlementCanonicalStatuses[st.SettlementStatus] {
			return WorkStatusProjection{State: WorkStatusUnavailable, Domain: string(domain)}
		}
		return WorkStatusProjection{State: WorkStatusAvailable, Domain: string(domain),
			CaseStatus: st.Status, SettlementStatus: st.SettlementStatus,
			Closed: boolPtr(st.Closed), Terminal: boolPtr(st.Closed)}
	case notificationEntity.AdminWorkCategoryWithdrawal:
		status, ok := fetched.withdrawals[key]
		if !ok {
			return WorkStatusProjection{State: WorkStatusMissing, Domain: string(domain)}
		}
		if !withdrawalCanonicalStatuses[status] {
			return WorkStatusProjection{State: WorkStatusUnavailable, Domain: string(domain)}
		}
		return WorkStatusProjection{State: WorkStatusAvailable, Domain: string(domain),
			Status: status, Terminal: boolPtr(withdrawalTerminalStatuses[status])}
	default:
		return WorkStatusProjection{State: WorkStatusUnavailable}
	}
}
