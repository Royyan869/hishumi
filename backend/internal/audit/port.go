// Package audit is the canonical AuditPort (P0-A / DC-11).
//
// Every audit record is written append-only into audit_records, validated for
// required fields and forbidden sensitive data, and can participate in the
// caller's transaction via RecordTx. Mandatory audit failures are returned to
// the caller so commands fail closed.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/sensitive"
	"github.com/hishumi/backend/pkg/db"
)

// SystemCallerID is the reserved identity used for system-initiated internal
// operations. It is recorded (never silently skipped) by the AuditPort.
var SystemCallerID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

// IsSystemCaller returns true if the callerID is the reserved system caller.
func IsSystemCaller(callerID uuid.UUID) bool {
	return callerID == SystemCallerID
}

// ActorType identifies the kind of audit actor.
type ActorType string

const (
	ActorTypeAdmin   ActorType = "admin"
	ActorTypeUser    ActorType = "user"
	ActorTypeSystem  ActorType = "system"
	ActorTypeWorker  ActorType = "worker"
	ActorTypeService ActorType = "service"
)

// Entry is an audit write request.
type Entry struct {
	ID             uuid.UUID
	OccurredAt     time.Time
	RecordedAt     time.Time
	ActorType      ActorType
	ActorID        *uuid.UUID
	ActorRef       string
	Action         string
	TargetType     string
	TargetID       uuid.UUID
	Reason         string
	Outcome        string
	SourceDomain   string
	Metadata       map[string]any
	CorrelationID  string
	IdempotencyKey string
}

// Record is a persisted immutable audit record.
type Record struct {
	ID             uuid.UUID
	OccurredAt     time.Time
	RecordedAt     time.Time
	ActorType      ActorType
	ActorID        *uuid.UUID
	ActorRef       string
	Action         string
	TargetType     string
	TargetID       uuid.UUID
	Reason         string
	Outcome        string
	SourceDomain   string
	Metadata       map[string]any
	CorrelationID  string
	IdempotencyKey string
}

// Port is the canonical audit write contract.
type Port interface {
	// Record writes one immutable audit record in its own transaction.
	Record(ctx context.Context, entry Entry) error
	// RecordTx writes one immutable audit record in the caller's transaction.
	// Callers must return the error so command and audit commit atomically.
	RecordTx(ctx context.Context, tx db.Tx, entry Entry) error
}

// AdminEntry builds an entry for an admin action. The reserved SystemCallerID
// is recorded as actor_type=system rather than being skipped.
func AdminEntry(actorID uuid.UUID, action, targetType string, targetID uuid.UUID, metadata map[string]any) Entry {
	entry := Entry{
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Metadata:   metadata,
	}
	id := actorID
	entry.ActorID = &id
	entry.ActorType = ActorTypeAdmin
	if IsSystemCaller(actorID) {
		entry.ActorType = ActorTypeSystem
		entry.ActorRef = "system"
	}
	return entry
}

// UserEntry builds an entry for a user-initiated action.
func UserEntry(actorID uuid.UUID, action, targetType string, targetID uuid.UUID, metadata map[string]any) Entry {
	id := actorID
	return Entry{
		ActorType:  ActorTypeUser,
		ActorID:    &id,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Metadata:   metadata,
	}
}

// SystemEntry builds an entry for an internal system/worker/service action with
// an explicit service/worker identity reference.
func SystemEntry(actorType ActorType, actorRef, action, targetType string, targetID uuid.UUID, metadata map[string]any) Entry {
	if actorType == "" {
		actorType = ActorTypeSystem
	}
	return Entry{
		ActorType:  actorType,
		ActorRef:   actorRef,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Metadata:   metadata,
	}
}

// ErrValidation is returned when an audit entry violates the AuditPort contract.
var ErrValidation = errors.New("audit entry validation failed")

var (
	actionPattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]*$`)
	targetTypePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]*$`)
)

func validateEntry(entry Entry) (Entry, json.RawMessage, error) {
	if !validActorType(entry.ActorType) {
		return entry, nil, fmt.Errorf("%w: invalid actor_type %q", ErrValidation, entry.ActorType)
	}
	if (entry.ActorType == ActorTypeAdmin || entry.ActorType == ActorTypeUser) && entry.ActorID == nil {
		return entry, nil, fmt.Errorf("%w: actor_id is required for %s", ErrValidation, entry.ActorType)
	}
	if entry.ActorID == nil && strings.TrimSpace(entry.ActorRef) == "" {
		return entry, nil, fmt.Errorf("%w: actor identity is required", ErrValidation)
	}
	if entry.ActorID != nil && *entry.ActorID == uuid.Nil {
		return entry, nil, fmt.Errorf("%w: actor_id must not be nil UUID", ErrValidation)
	}
	if !actionPattern.MatchString(entry.Action) {
		return entry, nil, fmt.Errorf("%w: invalid action %q", ErrValidation, entry.Action)
	}
	if !targetTypePattern.MatchString(entry.TargetType) {
		return entry, nil, fmt.Errorf("%w: invalid target_type %q", ErrValidation, entry.TargetType)
	}
	if err := sensitive.ValidateText("actor_ref", entry.ActorRef); err != nil {
		return entry, nil, err
	}
	if err := sensitive.ValidateText("reason", entry.Reason); err != nil {
		return entry, nil, err
	}
	if err := sensitive.ValidateText("outcome", entry.Outcome); err != nil {
		return entry, nil, err
	}
	if err := sensitive.ValidateText("correlation_id", entry.CorrelationID); err != nil {
		return entry, nil, err
	}
	if len(entry.Metadata) > 0 {
		if err := sensitive.ValidateJSON(entry.Metadata, "metadata"); err != nil {
			return entry, nil, err
		}
	}
	var metadataJSON json.RawMessage
	if len(entry.Metadata) > 0 {
		b, err := json.Marshal(entry.Metadata)
		if err != nil {
			return entry, nil, fmt.Errorf("%w: metadata is not JSON-serializable: %v", ErrValidation, err)
		}
		metadataJSON = b
	}
	now := time.Now().UTC()
	if entry.OccurredAt.IsZero() {
		entry.OccurredAt = now
	} else {
		entry.OccurredAt = entry.OccurredAt.UTC()
	}
	if entry.RecordedAt.IsZero() {
		entry.RecordedAt = now
	} else {
		entry.RecordedAt = entry.RecordedAt.UTC()
	}
	if entry.ID == uuid.Nil {
		entry.ID = uuid.New()
	}
	if entry.IdempotencyKey != "" && strings.TrimSpace(entry.IdempotencyKey) == "" {
		return entry, nil, fmt.Errorf("%w: idempotency_key must not be blank", ErrValidation)
	}
	if len(entry.IdempotencyKey) > 256 {
		return entry, nil, fmt.Errorf("%w: idempotency_key is too long", ErrValidation)
	}
	return entry, metadataJSON, nil
}

func validActorType(t ActorType) bool {
	switch t {
	case ActorTypeAdmin, ActorTypeUser, ActorTypeSystem, ActorTypeWorker, ActorTypeService:
		return true
	default:
		return false
	}
}

// Action types for admin audit records.
const (
	ActionWithdrawApproved  = "withdraw_approved"
	ActionWithdrawRejected  = "withdraw_rejected"
	ActionWithdrawProcessed = "withdraw_processed"
	ActionWithdrawRecovered = "withdraw_recovered"

	ActionResolutionDecided           = "resolution_decided"
	ActionResolutionSettlementRetried = "resolution_settlement_retried"

	ActionRoleChanged          = "role_changed"
	ActionAccountStatusChanged = "account_status_changed"

	ActionRefundGatewayInitiated = "refund_gateway_initiated"

	ActionBankAccountApproved = "bank_account_approved"
	ActionBankAccountRejected = "bank_account_rejected"

	ActionAuctionAdminCancelled = "auction_admin_cancelled"

	ActionPromotionContractSubmitted         = "promotion_contract_submitted"
	ActionPromotionContractApproved          = "promotion_contract_approved"
	ActionPromotionContractRejected          = "promotion_contract_rejected"
	ActionPromotionContractAdminStopped      = "promotion_contract_admin_stopped"
	ActionPromotionContractFinalized         = "promotion_contract_finalized"
	ActionPromotionContractPaused            = "promotion_contract_paused"
	ActionPromotionContractResumed           = "promotion_contract_resumed"
	ActionPromotionCreativeInvalidated       = "promotion_creative_invalidated"
	ActionPromotionCreativeRestored          = "promotion_creative_restored"
	ActionPromotionContractFundingFailed     = "promotion_contract_funding_failed"
	ActionPromotionContractActivated         = "promotion_contract_activated"
	ActionPromotionContractAutoPaused        = "promotion_contract_auto_paused"
	ActionPromotionQualifiedImpressionRecord = "promotion_qualified_impression_recorded"
)

// Target types for admin audit records.
const (
	TargetTypeUser                         = "user"
	TargetTypeWithdrawal                   = "withdrawal"
	TargetTypeRefund                       = "refund"
	TargetTypeResolutionCase               = "resolution_case"
	TargetTypeAuction                      = "auction"
	TargetTypeBankAccount                  = "bank_account"
	TargetTypePromotionContract            = "promotion_contract"
	TargetTypePromotionCreative            = "promotion_creative"
	TargetTypePlatformConfig               = "platform_config"
	TargetTypeSubscriptionConfig           = "subscription_config"
	TargetTypePaymentMethod                = "payment_method"
	TargetTypePromotionQualifiedImpression = "promotion_qualified_impression"
)
