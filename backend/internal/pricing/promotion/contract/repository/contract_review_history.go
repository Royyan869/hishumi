package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
)

// ReviewHistoryEntry is one review/authority decision for a promotion
// contract. It records WHO decided WHAT and why; financial truth stays on the
// contract + ledger, not here.
type ReviewHistoryEntry struct {
	ID          uuid.UUID
	ContractID  uuid.UUID
	FromStatus  string
	ToStatus    string
	Action      string
	ActorType   string
	ActorUserID *uuid.UUID
	Reason      *string
	Metadata    []byte
	CreatedAt   time.Time
}

// ReviewHistoryRepository persists the canonical review decision history.
type ReviewHistoryRepository interface {
	Insert(ctx context.Context, tx db.Tx, entry *ReviewHistoryEntry) error
	ListByContract(ctx context.Context, tx db.Tx, contractID uuid.UUID) ([]*ReviewHistoryEntry, error)
}
