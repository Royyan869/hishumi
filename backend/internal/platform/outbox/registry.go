package outbox

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/sensitive"
)

// EventStatus is the lifecycle status of a registered event contract.
type EventStatus string

const (
	EventActive     EventStatus = "active"
	EventDeprecated EventStatus = "deprecated"
	EventRetired    EventStatus = "retired"
)

var eventTypePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// Definition is one registered event type contract.
type Definition struct {
	Name            string
	Owner           string
	AggregateType   string
	Versions        []int
	Status          EventStatus
	ValidatePayload func(json.RawMessage) error
}

// Registry is the canonical event-type/version/validation authority.
type Registry struct {
	mu   sync.RWMutex
	defs map[string]Definition
}

// NewRegistry creates an empty registry.
func NewRegistry() *Registry {
	return &Registry{defs: make(map[string]Definition)}
}

// Register adds a new event definition. Duplicate registration is an error.
func (r *Registry) Register(def Definition) error {
	if !eventTypePattern.MatchString(def.Name) {
		return fmt.Errorf("invalid event type name %q", def.Name)
	}
	if strings.TrimSpace(def.Owner) == "" {
		return fmt.Errorf("event %s must declare an owner/producer", def.Name)
	}
	if len(def.Versions) == 0 {
		def.Versions = []int{1}
	}
	if def.Status == "" {
		def.Status = EventActive
	}
	if def.AggregateType == "" {
		def.AggregateType = strings.SplitN(def.Name, ".", 2)[0]
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.defs[def.Name]; exists {
		return fmt.Errorf("event %s is already registered", def.Name)
	}
	r.defs[def.Name] = def
	return nil
}

// MustRegister panics when a definition is invalid/duplicate.
func (r *Registry) MustRegister(def Definition) {
	if err := r.Register(def); err != nil {
		panic(err)
	}
}

// Lookup returns a registered event definition.
func (r *Registry) Lookup(name string) (Definition, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	def, ok := r.defs[name]
	return def, ok
}

// Validate normalizes and validates an envelope against the registry.
func (r *Registry) Validate(env Envelope) (Envelope, json.RawMessage, error) {
	def, ok := r.Lookup(env.EventType)
	if !ok {
		return env, nil, fmt.Errorf("outbox event type %q is not registered", env.EventType)
	}
	if def.Status == EventRetired {
		return env, nil, fmt.Errorf("outbox event type %q is retired", env.EventType)
	}
	if env.EventVersion == 0 {
		env.EventVersion = latestVersion(def.Versions)
	}
	if !supportsVersion(def.Versions, env.EventVersion) {
		return env, nil, fmt.Errorf("outbox event %s version %d is unsupported", env.EventType, env.EventVersion)
	}
	if env.Producer == "" {
		env.Producer = def.Owner
	}
	if env.Producer != def.Owner {
		return env, nil, fmt.Errorf("outbox event %s producer %q does not match registered owner %q", env.EventType, env.Producer, def.Owner)
	}
	if env.ID == uuid.Nil {
		env.ID = uuid.New()
	}
	if env.AggregateType == "" {
		env.AggregateType = def.AggregateType
	}
	if strings.TrimSpace(env.AggregateType) == "" {
		return env, nil, fmt.Errorf("outbox event %s requires aggregate_type", env.EventType)
	}
	if env.IdempotencyKey == "" || strings.TrimSpace(env.IdempotencyKey) == "" {
		return env, nil, fmt.Errorf("outbox event %s requires idempotency_key", env.EventType)
	}
	if env.OccurredAt.IsZero() {
		env.OccurredAt = time.Now().UTC()
	} else {
		env.OccurredAt = env.OccurredAt.UTC()
	}
	payload, err := MarshalPayload(env.Payload)
	if err != nil {
		return env, nil, err
	}
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return env, nil, fmt.Errorf("outbox payload for %s must be a JSON object: %w", env.EventType, err)
	}
	if err := sensitive.ValidateJSON(decoded, "payload"); err != nil {
		return env, nil, err
	}
	if err := sensitive.ValidateText("correlation_id", env.CorrelationID); err != nil {
		return env, nil, err
	}
	if err := sensitive.ValidateText("causation_id", env.CausationID); err != nil {
		return env, nil, err
	}
	if def.ValidatePayload != nil {
		if err := def.ValidatePayload(payload); err != nil {
			return env, nil, fmt.Errorf("outbox payload for %s is invalid: %w", env.EventType, err)
		}
	}
	return env, payload, nil
}

func latestVersion(versions []int) int {
	max := 0
	for _, v := range versions {
		if v > max {
			max = v
		}
	}
	return max
}

func supportsVersion(versions []int, version int) bool {
	for _, v := range versions {
		if v == version {
			return true
		}
	}
	return false
}

var (
	defaultRegistryOnce sync.Once
	defaultRegistry     *Registry
)

// DefaultRegistry returns the process-wide canonical registry. Every event type
// emitted by producers must be registered here.
func DefaultRegistry() *Registry {
	defaultRegistryOnce.Do(func() {
		defaultRegistry = buildDefaultRegistry()
	})
	return defaultRegistry
}

func buildDefaultRegistry() *Registry {
	r := NewRegistry()
	for _, eventType := range defaultEventTypes {
		owner := strings.SplitN(eventType, ".", 2)[0]
		r.MustRegister(Definition{
			Name:     eventType,
			Owner:    owner,
			Versions: []int{1},
			Status:   EventActive,
		})
	}
	return r
}

// ValidateEnvelope validates against the canonical process registry.
func ValidateEnvelope(env Envelope) (Envelope, json.RawMessage, error) {
	return DefaultRegistry().Validate(env)
}

// defaultEventTypes is the registered catalog of event types already produced
// by the system at P0-A. Domain catalogs may extend this registry; unknown
// event types are rejected at append time.
var defaultEventTypes = []string{
	"auction.created",
	"auction.scheduled",
	"auction.cancelled",
	"auction.bid.placed",
	"auction.bid.updated",
	"auction.ended",
	"auction.waiting_settlement",
	"auction.claimed",
	"auction.activated",
	"auction.order.created",
	"auction.extended",
	"auction.settlement_failed",
	"for_sale.created",
	"for_sale.updated",
	"for_sale.published",
	"for_sale.withdrawn",
	"for_sale.sold",
	"order.created",
	"order.paid",
	"order.shipped",
	"order.completed",
	"order.cancelled",
	"order.cancelled_timeout",
	"order.expired",
	"order.refunded",
	"order.partially_refunded",
	"order.confirmation_extended",
	"order.chat_link_requested",
	"order.overdue_reminder.seller",
	"order.overdue_reminder.buyer",
	"negotiation.started",
	"negotiation.message_sent",
	"negotiation.accepted",
	"negotiation.cancelled",
	"negotiation.expired",
	"negotiation.for_sale_closed_message",
	"money.released",
	"money.refunded",
	"money.refund_requested",
	"money.refund_pending",
	"money.refund_succeeded",
	"money.refund_failed",
	"money.partial_refund",
	"money.partial_release",
	"withdrawal.requested",
	"withdrawal.approved",
	"withdrawal.rejected",
	"withdrawal.completed",
	"withdrawal.failed",
	"resolution.opened",
	"resolution.seller_responded",
	"resolution.admin_review",
	"resolution.admin_decided",
	"resolution.settled",
	"resolution.settlement_pending",
	"resolution.settlement_failed",
	"refund.opened",
	"refund.approved",
	"refund.rejected",
	"refund.admin_refunded",
	"refund.admin_released",
	"seller.subscription.activated",
	"seller.subscription.expired",
	"seller.subscription.expiring",
	"identity.address.changed",
	"seller.verification.submitted",
	"seller.verification.approved",
	"seller.verification.rejected",
	"seller.verification.needs_resubmission",
	"seller.verification.suspended",
	"seller.verification.revoked",
	"seller.verification.under_investigation",
	"seller.verification.restored",
	"moderation.post.removed",
	"moderation.comment.removed",
	"moderation.for_sale.removed",
	"moderation.auction.removed",
	"moderation.user.suspended",
	"moderation.post.restored",
	"moderation.comment.restored",
	"moderation.for_sale.restored",
	"moderation.auction.restored",
	"moderation.user.restored",
	"moderation.warning.issued",
	"moderation.report.submitted",
	"moderation.appeal.submitted",
	"appeal.reversed",
	"support.ticket.created",
	"support.ticket.resolved",
	"support.ticket.closed",
	"support.ticket_waiting_user",
	"support.ticket.user_responded",
	"support.user_replied",
	"user.followed",
	"user.unfollowed",
	"user.blocked",
	"post.liked",
	"post.unliked",
	"post.mentioned",
	"post.tagged",
	"comment.created",
	"comment.reply",
	"comment.mentioned",
	"seller.response",
	"auction.response",
	"chat.room.created",
	"chat.room.updated",
	"chat.message.notification",
	"notification.created",
	"notification.updated",
	"presence.last_seen_record",
	"pricing.token.consumed",
	"pricing.token.released",
	"seller.tier.upgraded",
	"seller.tier.downgraded",
	"promotion.campaign.submitted",
	"promotion.campaign.approved",
	"promotion.campaign.rejected",
	"promotion.campaign.activated",
	"promotion.campaign.funding_expired",
	"promotion.campaign.admin_stopped",
	"promotion.campaign.completed",
	"promotion.campaign.auto_paused",
	"promotion.qualified_impression.recorded",
	"promotion.delivery.included",
	"promotion.delivery.impression",
	"promotion.delivery.click",
	"user.banned",
	"user.deleted",
	"payment.completed",
	"payment.expired",
	"payment.failed",
	"user.created",
	"user.role_changed",
}
