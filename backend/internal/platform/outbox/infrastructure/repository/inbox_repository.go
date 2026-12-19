package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
)

// ConsumerInbox is the durable consumer-idempotency store. A consumer records
// (consumer_name, event_id) after it has processed an event. Redelivery of the
// same event ID to the same consumer is skipped.
//
// The transactional variants allow a domain consumer to commit its state change
// and the inbox marker in the same database transaction.
type ConsumerInbox struct {
	db *db.DB
}

// NewConsumerInbox creates a ConsumerInbox repository.
func NewConsumerInbox(database *db.DB) *ConsumerInbox {
	return &ConsumerInbox{db: database}
}

// IsProcessed reports whether the consumer already completed this event.
func (i *ConsumerInbox) IsProcessed(ctx context.Context, consumer string, eventID uuid.UUID) (bool, error) {
	if i == nil || i.db == nil {
		return false, nil
	}
	var exists bool
	err := i.db.Pool().QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM outbox_consumer_inbox
			WHERE consumer_name = $1 AND event_id = $2
		)
	`, consumer, eventID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check consumer inbox: %w", err)
	}
	return exists, nil
}

// MarkProcessed records successful consumption idempotently.
func (i *ConsumerInbox) MarkProcessed(ctx context.Context, consumer string, eventID uuid.UUID, eventType string) error {
	if i == nil || i.db == nil {
		return nil
	}
	_, err := i.db.Pool().Exec(ctx, `
		INSERT INTO outbox_consumer_inbox (consumer_name, event_id, event_type)
		VALUES ($1, $2, $3)
		ON CONFLICT (consumer_name, event_id) DO NOTHING
	`, consumer, eventID, eventType)
	if err != nil {
		return fmt.Errorf("mark consumer inbox processed: %w", err)
	}
	return nil
}

// IsProcessedTx is the transaction-scoped inbox check.
func (i *ConsumerInbox) IsProcessedTx(ctx context.Context, tx db.Tx, consumer string, eventID uuid.UUID) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM outbox_consumer_inbox
			WHERE consumer_name = $1 AND event_id = $2
		)
	`, consumer, eventID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check consumer inbox in tx: %w", err)
	}
	return exists, nil
}

// MarkProcessedTx records successful consumption in the caller's transaction.
// Domain consumers should call this in the same transaction as their state
// change to make duplicate delivery a no-op atomically.
func (i *ConsumerInbox) MarkProcessedTx(ctx context.Context, tx db.Tx, consumer string, eventID uuid.UUID, eventType string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO outbox_consumer_inbox (consumer_name, event_id, event_type)
		VALUES ($1, $2, $3)
		ON CONFLICT (consumer_name, event_id) DO NOTHING
	`, consumer, eventID, eventType)
	if err != nil {
		return fmt.Errorf("mark consumer inbox processed in tx: %w", err)
	}
	return nil
}
