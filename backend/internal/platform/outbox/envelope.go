// Package outbox defines the canonical outbox event envelope, registry, and
// validation contract (P0-A / DC-12).
package outbox

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Envelope is the canonical event envelope written atomically with domain
// state. ID, EventVersion, Producer, AggregateType, OccurredAt are normalized
// by the Producer/Registry before persistence.
type Envelope struct {
	ID             uuid.UUID
	EventType      string
	EventVersion   int
	Producer       string
	AggregateType  string
	AggregateID    uuid.UUID
	OccurredAt     time.Time
	Payload        any
	IdempotencyKey string
	CorrelationID  string
	CausationID    string
}

// Event is the persisted, immutable envelope returned to consumers/operators.
type Event struct {
	ID             uuid.UUID
	EventType      string
	EventVersion   int
	Producer       string
	AggregateType  string
	AggregateID    uuid.UUID
	OccurredAt     time.Time
	RecordedAt     time.Time
	Payload        json.RawMessage
	IdempotencyKey string
	CorrelationID  string
	CausationID    string
}

// NewEnvelope builds an envelope using the canonical deterministic producer
// idempotency key strategy: "<eventType>.<aggregateID>".
func NewEnvelope(eventType string, aggregateID uuid.UUID, payload any) Envelope {
	return Envelope{
		EventType:      eventType,
		AggregateID:    aggregateID,
		Payload:        payload,
		IdempotencyKey: KeyForAggregate(eventType, aggregateID),
	}
}

// NewEnvelopeWithKey builds an envelope with an explicit method-scoped
// idempotency key (the key is namespaced by event type).
func NewEnvelopeWithKey(eventType string, aggregateID uuid.UUID, payload any, idempotencyKey string) Envelope {
	return Envelope{
		EventType:      eventType,
		AggregateID:    aggregateID,
		Payload:        payload,
		IdempotencyKey: KeyForExplicit(eventType, idempotencyKey),
	}
}

// NewEnvelopeWithSuffix builds an envelope for an event that legitimately
// repeats on the same aggregate: "<eventType>.<aggregateID>.<suffix>".
func NewEnvelopeWithSuffix(eventType string, aggregateID uuid.UUID, payload any, suffix string) Envelope {
	return Envelope{
		EventType:      eventType,
		AggregateID:    aggregateID,
		Payload:        payload,
		IdempotencyKey: KeyForSuffix(eventType, aggregateID, suffix),
	}
}

// KeyForAggregate is the canonical per-aggregate idempotency key.
func KeyForAggregate(eventType string, aggregateID uuid.UUID) string {
	return fmt.Sprintf("%s.%s", eventType, aggregateID.String())
}

// KeyForSuffix is the canonical per-aggregate occurrence idempotency key.
func KeyForSuffix(eventType string, aggregateID uuid.UUID, suffix string) string {
	return fmt.Sprintf("%s.%s.%s", eventType, aggregateID.String(), suffix)
}

// KeyForExplicit namespaces a producer-supplied key with the event type unless
// the producer already supplied a key namespaced by that event type.
func KeyForExplicit(eventType, idempotencyKey string) string {
	if idempotencyKey == eventType || strings.HasPrefix(idempotencyKey, eventType+".") {
		return idempotencyKey
	}
	return fmt.Sprintf("%s.%s", eventType, idempotencyKey)
}

// PayloadBytes returns the JSON payload bytes of an envelope.
func PayloadBytes(env Envelope) []byte {
	b, err := MarshalPayload(env.Payload)
	if err != nil {
		return nil
	}
	return []byte(b)
}

// SuffixFromEnvelope extracts the suffix portion from a suffix-keyed envelope
// idempotency key. It is primarily useful for test spies and diagnostics.
func SuffixFromEnvelope(env Envelope) string {
	prefix := fmt.Sprintf("%s.%s.", env.EventType, env.AggregateID.String())
	if len(env.IdempotencyKey) >= len(prefix) && env.IdempotencyKey[:len(prefix)] == prefix {
		return env.IdempotencyKey[len(prefix):]
	}
	return ""
}

// MarshalPayload serializes an envelope payload to canonical JSON bytes.
func MarshalPayload(payload any) (json.RawMessage, error) {
	switch p := payload.(type) {
	case nil:
		return nil, fmt.Errorf("outbox payload is required")
	case json.RawMessage:
		if len(p) == 0 {
			return nil, fmt.Errorf("outbox payload is required")
		}
		return p, nil
	case []byte:
		if len(p) == 0 {
			return nil, fmt.Errorf("outbox payload is required")
		}
		return json.RawMessage(append([]byte(nil), p...)), nil
	default:
		b, err := json.Marshal(p)
		if err != nil {
			return nil, fmt.Errorf("marshal outbox payload: %w", err)
		}
		return json.RawMessage(b), nil
	}
}
