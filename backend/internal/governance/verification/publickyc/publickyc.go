// Package publickyc is the ONE canonical public projection of the global user
// KYC authority.
//
// BUSINESS TRUTH: KYC is a global user-identity authority stored in
// `user_verifications` (owner column `user_id`). Public surfaces may expose
// exactly one fact about it: whether the user's canonical lifecycle status is
// `approved`, projected as `is_kyc_verified` (bool).
//
// PUBLIC BOUNDARY: nothing else from `user_verifications` ever crosses this
// package. NIK ciphertext/nonce/fingerprint/last4, review metadata, reasons,
// and the eight-state lifecycle itself are not public.
//
// The predicate lives here once: `IsApprovedStatus`. Every public consumer
// batch-loads through `LoadVerified`, so no endpoint re-implements the status
// rule and no batch path performs a per-user query.
package publickyc

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/jackc/pgx/v5"
)

// ApprovedStatus is the canonical verified lifecycle state.
const ApprovedStatus = string(entity.StatusApproved)

// Querier is the minimal query seam shared by *pgxpool.Pool and db.Tx. It keeps
// the loader usable from both transactional and pooled read paths without
// introducing a second authority or a concrete database dependency.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// IsApprovedStatus maps one canonical user_verifications.status value to the
// public KYC boolean.
//
// Only `approved` is true. Every other lifecycle state — not_submitted,
// pending_review, needs_resubmission, rejected, suspended, revoked,
// under_investigation — is false. The empty string represents "no verification
// row" and is also false.
func IsApprovedStatus(status string) bool {
	return status == ApprovedStatus
}

// LoadVerified batch-loads the canonical public KYC indicator for the given
// user IDs from `user_verifications`.
//
// The returned map contains an entry ONLY for users whose canonical status is
// `approved`. Callers read a missing key as false, which is the correct public
// value for every non-approved state and for users without a verification row.
//
// This is the single KYC read used by public projections. It is always called
// once per batch page, so adding it never introduces an N+1 query.
func LoadVerified(ctx context.Context, q Querier, userIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool, len(userIDs))
	if q == nil || len(userIDs) == 0 {
		return out, nil
	}

	seen := make(map[uuid.UUID]struct{}, len(userIDs))
	deduped := make([]uuid.UUID, 0, len(userIDs))
	for _, id := range userIDs {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		deduped = append(deduped, id)
	}
	if len(deduped) == 0 {
		return out, nil
	}

	const query = `
		SELECT user_id, status::text
		FROM user_verifications
		WHERE user_id = ANY($1)
	`
	rows, err := q.Query(ctx, query, deduped)
	if err != nil {
		return nil, fmt.Errorf("public KYC projection: query failed: %w", err)
	}
	if rows == nil {
		// Defensive: a nil row handle means "no KYC rows" for DB-free test
		// seams. Every real pgx query returns a non-nil handle.
		return out, nil
	}
	defer rows.Close()

	for rows.Next() {
		var (
			userID uuid.UUID
			status string
		)
		if err := rows.Scan(&userID, &status); err != nil {
			return nil, fmt.Errorf("public KYC projection: scan failed: %w", err)
		}
		if IsApprovedStatus(status) {
			out[userID] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("public KYC projection: rows iteration failed: %w", err)
	}
	return out, nil
}
