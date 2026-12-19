// Package promotionlock provides the durable per-contract lease shared by
// Promotion lifecycle orchestration (approval, funding settlement,
// finalization) and Promotion delivery qualification/charging. It only
// serializes multi-step processes; every step still commits in its owning
// domain's local transaction.
package promotionlock

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// ErrBusy means another process currently holds the contract lease.
var ErrBusy = errors.New("promotion lifecycle process is busy")

// Acquire claims the per-contract lease for kind. It returns the unique owner
// token used to release the lease, or ErrBusy when wait is exhausted.
func Acquire(
	ctx context.Context,
	database *db.DB,
	contractID uuid.UUID,
	kind string,
	wait time.Duration,
) (uuid.UUID, error) {
	if database == nil {
		return uuid.Nil, errors.New("promotion lock database is not configured")
	}
	if contractID == uuid.Nil {
		return uuid.Nil, errors.New("promotion lock contract_id required")
	}
	owner := uuid.New()
	deadline := time.Now().Add(wait)
	for {
		var got uuid.UUID
		err := database.WithTx(ctx, func(tx db.Tx) error {
			err := tx.QueryRow(ctx, `
				INSERT INTO promotion_contract_locks (contract_id, owner_id, kind, lease_until, updated_at)
				VALUES ($1, $2, $3, clock_timestamp() + INTERVAL '30 seconds', clock_timestamp())
				ON CONFLICT (contract_id) DO UPDATE
				SET owner_id = EXCLUDED.owner_id,
				    kind = EXCLUDED.kind,
				    lease_until = EXCLUDED.lease_until,
				    updated_at = clock_timestamp()
				WHERE promotion_contract_locks.lease_until < clock_timestamp()
				RETURNING owner_id
			`, contractID, owner, kind).Scan(&got)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrBusy
			}
			return err
		})
		if err == nil && got == owner {
			return owner, nil
		}
		if err != nil && !errors.Is(err, ErrBusy) {
			return uuid.Nil, fmt.Errorf("acquire promotion contract lock: %w", err)
		}
		if !time.Now().Before(deadline) {
			return uuid.Nil, ErrBusy
		}
		select {
		case <-ctx.Done():
			return uuid.Nil, ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
}

// Release removes the lease only when the caller still owns it.
func Release(ctx context.Context, database *db.DB, contractID, owner uuid.UUID) {
	if database == nil || contractID == uuid.Nil || owner == uuid.Nil {
		return
	}
	_ = database.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			DELETE FROM promotion_contract_locks WHERE contract_id = $1 AND owner_id = $2
		`, contractID, owner)
		return err
	})
}
