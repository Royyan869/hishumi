package event

import (
	"time"

	"github.com/google/uuid"
)

// OutboxEvent is the canonical event envelope delivered to consumers.
type OutboxEvent struct {
	ID             uuid.UUID
	AggregateType  string
	AggregateID    uuid.UUID
	EventType      string
	EventVersion   int
	Producer       string
	OccurredAt     time.Time
	RecordedAt     time.Time
	Payload        []byte
	CorrelationID  string
	CausationID    string
	IdempotencyKey string
}
