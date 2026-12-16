// Package cutover is the canonical Promotion cutover write-freeze authority.
//
// Every Promotion mutating transaction must call AssertWritable as its first
// statement. The guard takes a transaction-scoped shared advisory lock and
// then reads the single freeze row (public.promotion_cutover_freeze, id=1):
//
//   - row missing / table missing  -> fail closed (authority unavailable).
//   - frozen = true                -> fail closed (409 PROMOTION_WRITE_FROZEN).
//   - frozen = false               -> proceed; the shared lock is held until
//     commit/rollback.
//
// The operator freeze and migration 000211 take the EXCLUSIVE advisory lock
// with the same key. Shared locks are mutually concurrent, so writers never
// serialize each other; the exclusive waiter drains in-flight writers by lock
// wait, and writers arriving afterwards observe frozen=true.
//
// Lock order: the guard is always the first lock in a transaction, before
// payment/billing/contract/creative/target/ticket/allocation locks. The two
// settlement paths (webhook, discovery) lock the payment row first because
// the immutable payment reference_type selects the branch; that ordering is
// safe because the freeze transaction never waits on row locks (it only
// waits on the advisory queue) and no writer ever takes a row lock on the
// freeze row itself.
//
// The freeze table is created ONLY by the standalone operator artifact
// ops/promotion-cutover/freeze-bootstrap-v1.sql. It is never created by a
// numbered migration.
package cutover

import (
	"context"
	"errors"
	"fmt"

	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AdvisoryLockKey is the canonical key shared by every writer (shared lock)
// and by the operator freeze/migration (exclusive lock). It must match the
// key in ops/promotion-cutover/freeze-bootstrap-v1.sql.
const AdvisoryLockKey = "promotion_cutover_freeze"

// ErrPromotionFrozen aborts a mutating transaction while the cutover freeze
// is active. Surfacing layers map it to 409 PROMOTION_WRITE_FROZEN: the
// caller may retry after unfreeze; nothing was written.
var ErrPromotionFrozen = errors.New("promotion writes are frozen for cutover")

// ErrFreezeAuthorityMissing aborts a mutating transaction when the freeze
// authority (table or seed row) is unavailable. This is fail-closed: without
// a readable freeze row no writer may assume the freeze is off. Surfacing
// layers map it to 503.
var ErrFreezeAuthorityMissing = errors.New("promotion freeze authority unavailable")

// execer is satisfied by db.Tx (guard inside a transaction) and by
// *pgxpool.Conn (session-level sweep lock in workers).
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// AcquireShared takes the transaction- or session-scoped shared advisory lock
// for the canonical key. Shared holders never block each other; the operator
// exclusive lock waits for all of them.
func AcquireShared(ctx context.Context, ex execer) error {
	if _, err := ex.Exec(ctx,
		`SELECT pg_advisory_xact_lock_shared(hashtextextended($1, 0))`,
		AdvisoryLockKey,
	); err != nil {
		return fmt.Errorf("acquire promotion cutover shared lock: %w", err)
	}
	return nil
}

// readFrozen reports the freeze flag. The caller must already hold the
// shared (writer/sweep) or exclusive (operator/migration) advisory lock.
func readFrozen(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}) (frozen bool, generation int64, err error) {
	err = q.QueryRow(ctx,
		`SELECT frozen, generation FROM public.promotion_cutover_freeze WHERE id = 1`,
	).Scan(&frozen, &generation)
	if err != nil {
		return false, 0, fmt.Errorf("%w: read freeze row: %v", ErrFreezeAuthorityMissing, err)
	}
	return frozen, generation, nil
}

// AssertWritable is the mandatory first statement of every Promotion
// mutating transaction. It holds the shared advisory lock until commit or
// rollback and rejects the mutation when the freeze is active.
func AssertWritable(ctx context.Context, tx db.Tx) error {
	if err := AcquireShared(ctx, tx); err != nil {
		return err
	}
	frozen, _, err := readFrozen(ctx, tx)
	if err != nil {
		return err
	}
	if frozen {
		return ErrPromotionFrozen
	}
	return nil
}

// AcquireSharedSession takes the session-scoped shared advisory lock on a
// dedicated connection. Unlike the transaction-scoped variant, it survives
// across the multiple transactions of a long sweep, so a freeze request
// waits for the in-flight sweep to finish (drain) instead of interleaving
// with it. The caller must call ReleaseSharedSession when done. Used by the
// media orphan reconciliation sweep, which performs S3 side effects outside
// any single database transaction.
func AcquireSharedSession(ctx context.Context, conn *pgxpool.Conn) error {
	if _, err := conn.Exec(ctx,
		`SELECT pg_advisory_lock_shared(hashtextextended($1, 0))`,
		AdvisoryLockKey,
	); err != nil {
		return fmt.Errorf("acquire promotion cutover session shared lock: %w", err)
	}
	return nil
}

// ReleaseSharedSession releases a lock taken by AcquireSharedSession.
func ReleaseSharedSession(ctx context.Context, conn *pgxpool.Conn) error {
	if _, err := conn.Exec(ctx,
		`SELECT pg_advisory_unlock_shared(hashtextextended($1, 0))`,
		AdvisoryLockKey,
	); err != nil {
		return fmt.Errorf("release promotion cutover session shared lock: %w", err)
	}
	return nil
}

// IsFrozen reports the current freeze flag without mutating anything. Used by
// worker skip-checks and operator tooling. It takes the shared lock so the
// read cannot interleave with a freeze commit in a way that hides it: either
// the read lands before the freeze (unfrozen, legal) or after (frozen).
func IsFrozen(ctx context.Context, database *db.DB) (bool, error) {
	var frozen bool
	err := database.WithTx(ctx, func(tx db.Tx) error {
		if err := AcquireShared(ctx, tx); err != nil {
			return err
		}
		f, _, err := readFrozen(ctx, tx)
		if err != nil {
			return err
		}
		frozen = f
		return nil
	})
	if err != nil {
		return false, err
	}
	return frozen, nil
}
