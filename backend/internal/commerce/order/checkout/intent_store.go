package checkout

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

const (
	IntentStatusPending      = "pending"
	IntentStatusCompensating = "compensating"
	IntentStatusCompleted    = "completed"
)

// Intent is the durable Order-owned checkout process record. It is the
// idempotency anchor and recovery journal for one checkout across the Order,
// PricingToken, Discount and Auction domains.
type Intent struct {
	ID                 uuid.UUID
	BuyerID            uuid.UUID
	IdempotencyKey     string
	RequestFingerprint string
	OrderID            uuid.UUID
	TokenID            uuid.UUID
	SourceType         string
	SourceID           uuid.UUID
	Payload            []byte
	Status             string
	Attempts           int
	LastError          string
	NextAttemptAt      time.Time
}

// IntentPayload contains only plain identifiers and frozen primitive values.
// Pricing money is always rebuilt from the persisted immutable token, never
// from this journal.
type IntentPayload struct {
	BuyerID            uuid.UUID  `json:"buyer_id"`
	ProductID          uuid.UUID  `json:"product_id"`
	SourceType         string     `json:"source_type"`
	SourceID           uuid.UUID  `json:"source_id"`
	Quantity           int        `json:"quantity"`
	AddressID          uuid.UUID  `json:"address_id"`
	ShippingSetupID    uuid.UUID  `json:"shipping_setup_id"`
	ShippingQuoteID    *uuid.UUID `json:"shipping_quote_id,omitempty"`
	NegotiationID      *uuid.UUID `json:"negotiation_id,omitempty"`
	PricingTokenID     uuid.UUID  `json:"pricing_token_id"`
	RecipientName      *string    `json:"recipient_name,omitempty"`
	RecipientPhone     *string    `json:"recipient_phone,omitempty"`
	PaymentMethodCode  *string    `json:"payment_method_code,omitempty"`
	PaymentMethodClass string     `json:"payment_method_class,omitempty"`
	ServiceFeeAmount   int64      `json:"service_fee_amount"`
	AuctionID          *uuid.UUID `json:"auction_id,omitempty"`
}

func insertIntentTx(ctx context.Context, tx db.Tx, in *Intent) (bool, error) {
	tag, err := tx.Exec(ctx, `
		INSERT INTO order_checkout_intents (
			buyer_id, idempotency_key, request_fingerprint, order_id, token_id,
			source_type, source_id, payload, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (buyer_id, idempotency_key) DO NOTHING
	`, in.BuyerID, in.IdempotencyKey, in.RequestFingerprint, in.OrderID, in.TokenID,
		in.SourceType, in.SourceID, in.Payload, in.Status)
	if err != nil {
		return false, fmt.Errorf("insert order checkout intent: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func scanIntent(row interface{ Scan(...any) error }) (*Intent, error) {
	var in Intent
	err := row.Scan(
		&in.ID, &in.BuyerID, &in.IdempotencyKey, &in.RequestFingerprint,
		&in.OrderID, &in.TokenID, &in.SourceType, &in.SourceID,
		&in.Payload, &in.Status, &in.Attempts, &in.LastError, &in.NextAttemptAt,
	)
	if err != nil {
		return nil, err
	}
	return &in, nil
}

const intentColumns = `id, buyer_id, idempotency_key, request_fingerprint, order_id, token_id,
	source_type, source_id, payload, status, attempts, COALESCE(last_error, ''), next_attempt_at`

func getIntentByBuyerKeyTx(ctx context.Context, tx db.Tx, buyerID uuid.UUID, key string) (*Intent, error) {
	in, err := scanIntent(tx.QueryRow(ctx, `
		SELECT `+intentColumns+`
		FROM order_checkout_intents
		WHERE buyer_id = $1 AND idempotency_key = $2
	`, buyerID, key))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get order checkout intent by key: %w", err)
	}
	return in, nil
}

func getIntentByIDTx(ctx context.Context, tx db.Tx, id uuid.UUID) (*Intent, error) {
	in, err := scanIntent(tx.QueryRow(ctx, `
		SELECT `+intentColumns+`
		FROM order_checkout_intents
		WHERE id = $1
	`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get order checkout intent by id: %w", err)
	}
	return in, nil
}

func claimCheckoutIntentTx(ctx context.Context, tx db.Tx, id, owner uuid.UUID) (bool, error) {
	tag, err := tx.Exec(ctx, `
		UPDATE order_checkout_intents
		SET lease_owner = $2,
		    lease_until = NOW() + INTERVAL '30 seconds',
		    updated_at = NOW()
		WHERE id = $1
		  AND status = $3
		  AND (lease_owner IS NULL OR lease_until < NOW())
	`, id, owner, IntentStatusPending)
	if err != nil {
		return false, fmt.Errorf("claim checkout intent: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func markIntentCompensatingTx(ctx context.Context, tx db.Tx, id uuid.UUID) (bool, error) {
	tag, err := tx.Exec(ctx, `
		UPDATE order_checkout_intents
		SET status = $2, lease_owner = NULL, lease_until = NULL,
		    updated_at = NOW(), next_attempt_at = NOW()
		WHERE id = $1 AND status = $3
	`, id, IntentStatusCompensating, IntentStatusPending)
	if err != nil {
		return false, fmt.Errorf("mark checkout intent compensating: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func markIntentCompletedTx(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `
		UPDATE order_checkout_intents
		SET status = $2, last_error = NULL, lease_owner = NULL, lease_until = NULL,
		    updated_at = NOW()
		WHERE id = $1 AND status IN ($3, $4)
	`, id, IntentStatusCompleted, IntentStatusPending, IntentStatusCompensating)
	if err != nil {
		return fmt.Errorf("mark checkout intent completed: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("checkout intent %s was not pending", id)
	}
	return nil
}

func deleteIntentTx(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM order_checkout_intents WHERE id = $1`, id); err != nil {
		return fmt.Errorf("delete checkout intent: %w", err)
	}
	return nil
}

func recordRetryTx(ctx context.Context, tx db.Tx, id uuid.UUID, cause error) error {
	var attempts int
	if err := tx.QueryRow(ctx, `
		UPDATE order_checkout_intents
		SET attempts = attempts + 1,
		    last_error = $2,
		    lease_owner = NULL,
		    lease_until = NULL,
		    updated_at = NOW(),
		    next_attempt_at = NOW() + (LEAST(60, power(2, LEAST(attempts, 6))) * INTERVAL '1 second')
		WHERE id = $1
		RETURNING attempts
	`, id, cause.Error()).Scan(&attempts); err != nil {
		return fmt.Errorf("record checkout retry: %w", err)
	}
	return nil
}

func listDueIntentIDs(ctx context.Context, tx db.Tx, limit int) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT id
		FROM order_checkout_intents
		WHERE status IN ($1, $2)
		  AND (lease_owner IS NULL OR lease_until < NOW())
		  AND next_attempt_at <= NOW()
		ORDER BY next_attempt_at ASC
		LIMIT $3
	`, IntentStatusPending, IntentStatusCompensating, limit)
	if err != nil {
		return nil, fmt.Errorf("list due checkout intents: %w", err)
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func encodeIntentPayload(p IntentPayload) ([]byte, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("marshal checkout intent payload: %w", err)
	}
	return b, nil
}

func decodeIntentPayload(raw []byte) (IntentPayload, error) {
	var p IntentPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, fmt.Errorf("decode checkout intent payload: %w", err)
	}
	return p, nil
}
