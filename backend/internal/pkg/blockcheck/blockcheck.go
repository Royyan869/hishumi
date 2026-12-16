// Package blockcheck provides shared viewer relationship eligibility checks
// for handlers and delivery bridges.
//
// Pattern: inline SQL on the canonical relationship tables (user_blocks and
// user_mutes), matching the canonical approach used throughout the codebase
// (ContentHandler.checkBidirectionalBlock, feed repository SQL,
// auction_bids_viewercontext.hydrateBidsBlockedSet, etc.).
//
// Canonical semantics:
//   - Block is BIDIRECTIONAL: if A blocked B or B blocked A, both see the block.
//   - Mute is DIRECTIONAL: only the viewer muting the candidate is excluded;
//     the candidate muting the viewer has no effect.
//
// Anonymous viewers (uuid.Nil) are never excluded.
package blockcheck

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Querier is the minimal read surface required by the relationship checks.
// It is implemented by db.Tx and pgxpool.Pool, so callers can run the
// canonical query inside a transaction or directly on the pool.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// IsBidirectionallyBlocked checks if a block exists in either direction between
// viewerID and targetID. Returns false for anonymous viewers (uuid.Nil).
// Fail-open: returns false on infrastructure error (logged by caller).
func IsBidirectionallyBlocked(ctx context.Context, q Querier, viewerID, targetID uuid.UUID) (bool, error) {
	if viewerID == uuid.Nil {
		return false, nil
	}
	if targetID == uuid.Nil {
		return false, nil
	}
	const query = `
		SELECT EXISTS(
			SELECT 1 FROM user_blocks
			WHERE (blocker_id = $1 AND blocked_id = $2)
			   OR (blocker_id = $2 AND blocked_id = $1)
		)
	`
	rows, err := q.Query(ctx, query, viewerID, targetID)
	if err != nil {
		return false, fmt.Errorf("block check query failed: %w", err)
	}
	defer rows.Close()
	if rows.Next() {
		var blocked bool
		if err := rows.Scan(&blocked); err != nil {
			return false, fmt.Errorf("block check scan failed: %w", err)
		}
		return blocked, nil
	}
	return false, rows.Err()
}

// BlockedSet returns the set of target IDs (from candidates) that have a
// bidirectional block relationship with viewerID. Used for batch filtering
// in list/search endpoints. Returns empty set for anonymous viewers.
func BlockedSet(ctx context.Context, q Querier, viewerID uuid.UUID, candidates []uuid.UUID) (map[uuid.UUID]bool, error) {
	result := make(map[uuid.UUID]bool)
	if viewerID == uuid.Nil || len(candidates) == 0 {
		return result, nil
	}
	const query = `
		SELECT DISTINCT
			CASE
				WHEN blocker_id = $1 THEN blocked_id
				ELSE blocker_id
			END AS blocked_author
		FROM user_blocks
		WHERE (blocker_id = $1 AND blocked_id = ANY($2))
		   OR (blocker_id = ANY($2) AND blocked_id = $1)
	`
	rows, err := q.Query(ctx, query, viewerID, candidates)
	if err != nil {
		return result, fmt.Errorf("blocked set query failed: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return result, fmt.Errorf("blocked set scan failed: %w", err)
		}
		result[id] = true
	}
	return result, rows.Err()
}

// IneligibleSet returns the set of candidate user IDs that MUST NOT be shown
// to viewerID under the canonical viewer relationship rules:
//
//   - bidirectional block (user_blocks): viewer blocks candidate OR candidate
//     blocks viewer;
//   - directional mute (user_mutes): viewer mutes candidate.
//
// A candidate muting the viewer is NOT excluded by the mute clause (direction
// is authoritative); a candidate in the result is excluded by either rule.
// Returns an empty set for anonymous viewers.
//
// This is the single relationship eligibility authority consumed by the
// Promotion delivery bridges and the delivery ticket/qualification boundary.
// Promotion owns no block/mute rule of its own.
func IneligibleSet(ctx context.Context, q Querier, viewerID uuid.UUID, candidates []uuid.UUID) (map[uuid.UUID]bool, error) {
	result := make(map[uuid.UUID]bool)
	if viewerID == uuid.Nil || len(candidates) == 0 {
		return result, nil
	}
	const query = `
		SELECT DISTINCT candidate_id
		FROM (
			SELECT CASE
			           WHEN blocker_id = $1 THEN blocked_id
			           ELSE blocker_id
			       END AS candidate_id
			FROM user_blocks
			WHERE (blocker_id = $1 AND blocked_id = ANY($2))
			   OR (blocked_id = $1 AND blocker_id = ANY($2))
			UNION
			SELECT muted_id AS candidate_id
			FROM user_mutes
			WHERE muter_id = $1 AND muted_id = ANY($2)
		) relationship
	`
	rows, err := q.Query(ctx, query, viewerID, candidates)
	if err != nil {
		return result, fmt.Errorf("ineligible relationship set query failed: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return result, fmt.Errorf("ineligible relationship set scan failed: %w", err)
		}
		result[id] = true
	}
	return result, rows.Err()
}
