package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/repository"
	"github.com/hishumi/backend/pkg/db"
)

// ReviewHistoryRepositoryImpl persists promotion_contract_review_history rows.
type ReviewHistoryRepositoryImpl struct{}

// NewReviewHistoryRepository creates a review-history repository.
func NewReviewHistoryRepository() *ReviewHistoryRepositoryImpl {
	return &ReviewHistoryRepositoryImpl{}
}

var _ repository.ReviewHistoryRepository = (*ReviewHistoryRepositoryImpl)(nil)

func (r *ReviewHistoryRepositoryImpl) Insert(ctx context.Context, tx db.Tx, entry *repository.ReviewHistoryEntry) error {
	if entry == nil {
		return fmt.Errorf("review history entry is nil")
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO promotion_contract_review_history (
			id, contract_id, from_status, to_status, action,
			actor_type, actor_user_id, reason, metadata, created_at
		)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7, $8, $9, COALESCE($10, clock_timestamp()))
	`,
		entry.ID,
		entry.ContractID,
		entry.FromStatus,
		entry.ToStatus,
		entry.Action,
		entry.ActorType,
		entry.ActorUserID,
		entry.Reason,
		entry.Metadata,
		nullableTime(entry.CreatedAt),
	)
	if err != nil {
		return fmt.Errorf("insert promotion review history failed: %w", err)
	}
	return nil
}

func (r *ReviewHistoryRepositoryImpl) ListByContract(ctx context.Context, tx db.Tx, contractID uuid.UUID) ([]*repository.ReviewHistoryEntry, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, contract_id, COALESCE(from_status, ''), to_status, action,
		       actor_type, actor_user_id, reason, metadata, created_at
		FROM promotion_contract_review_history
		WHERE contract_id = $1
		ORDER BY created_at ASC, id ASC
	`, contractID)
	if err != nil {
		return nil, fmt.Errorf("list promotion review history failed: %w", err)
	}
	defer rows.Close()

	var out []*repository.ReviewHistoryEntry
	for rows.Next() {
		var e repository.ReviewHistoryEntry
		if err := rows.Scan(
			&e.ID, &e.ContractID, &e.FromStatus, &e.ToStatus, &e.Action,
			&e.ActorType, &e.ActorUserID, &e.Reason, &e.Metadata, &e.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan promotion review history failed: %w", err)
		}
		out = append(out, &e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate promotion review history failed: %w", err)
	}
	return out, nil
}
