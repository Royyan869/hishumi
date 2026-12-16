package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
)

// TicketWorkState is the minimal canonical support-ticket state needed for
// Admin Work Inbox projection: the ticket status plus the raw assignee for
// server-side assignment classification. The assignee UUID never leaves the
// backend — the projection layer maps it to unassigned/assigned_to_me/
// assigned_to_other.
type TicketWorkState struct {
	Status          string
	AssignedAdminID *uuid.UUID
}

// ResolutionWorkState is the minimal canonical resolution-case state. The two
// lifecycle axes stay separate: Status is the business decision axis,
// SettlementStatus is the financial-execution axis, and Closed reports the
// canonical closed_at marker (a closed case never reopens).
type ResolutionWorkState struct {
	Status           string
	SettlementStatus string
	Closed           bool
}

// WorkStatusStore performs batched, read-only lookups of canonical domain
// state for Admin Work Inbox status projection. One method per domain, each
// issuing at most ONE query with WHERE <key> = ANY($1) — never N+1, never a
// JOIN against notifications, never a full-table scan. Empty input performs
// no query at all.
//
// All reads are snapshots inside the caller's transaction; a domain row that
// changes after the read is reflected only on the next inbox request.
type WorkStatusStore struct{}

// NewWorkStatusStore creates a WorkStatusStore. It holds no state.
func NewWorkStatusStore() *WorkStatusStore {
	return &WorkStatusStore{}
}

// BatchVerificationStatus maps user IDs to their current user_verifications
// status. The verification table holds one row per user (UNIQUE(user_id)), so
// the lookup key is the notification's sellerId (the global user ID) — the
// projection always shows the CURRENT status, never the status at notify time.
func (s *WorkStatusStore) BatchVerificationStatus(ctx context.Context, tx db.Tx, userIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	if len(userIDs) == 0 {
		return map[uuid.UUID]string{}, nil
	}
	rows, err := tx.Query(ctx, `SELECT user_id, status::text FROM user_verifications WHERE user_id = ANY($1)`, userIDs)
	if err != nil {
		return nil, fmt.Errorf("batch verification status: %w", err)
	}
	defer rows.Close()
	out := make(map[uuid.UUID]string, len(userIDs))
	for rows.Next() {
		var id uuid.UUID
		var status string
		if err := rows.Scan(&id, &status); err != nil {
			return nil, fmt.Errorf("scan verification status: %w", err)
		}
		out[id] = status
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("collect verification status: %w", err)
	}
	return out, nil
}

// BatchModerationCaseStatus maps moderation case IDs to their current status
// (open/resolved). The key is the notification's data.caseId — never the
// entity_id, which carries the report ID.
func (s *WorkStatusStore) BatchModerationCaseStatus(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]string{}, nil
	}
	rows, err := tx.Query(ctx, `SELECT id, status::text FROM cases WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("batch moderation case status: %w", err)
	}
	defer rows.Close()
	out := make(map[uuid.UUID]string, len(ids))
	for rows.Next() {
		var id uuid.UUID
		var status string
		if err := rows.Scan(&id, &status); err != nil {
			return nil, fmt.Errorf("scan moderation case status: %w", err)
		}
		out[id] = status
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("collect moderation case status: %w", err)
	}
	return out, nil
}

// BatchAppealStatus maps appeal IDs to their current status
// (pending/approved/rejected). Appeal outcome is never substituted with the
// separate Decision outcome axis.
func (s *WorkStatusStore) BatchAppealStatus(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]string{}, nil
	}
	rows, err := tx.Query(ctx, `SELECT id, status FROM appeals WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("batch appeal status: %w", err)
	}
	defer rows.Close()
	out := make(map[uuid.UUID]string, len(ids))
	for rows.Next() {
		var id uuid.UUID
		var status string
		if err := rows.Scan(&id, &status); err != nil {
			return nil, fmt.Errorf("scan appeal status: %w", err)
		}
		out[id] = status
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("collect appeal status: %w", err)
	}
	return out, nil
}

// BatchSupportTicketState maps ticket IDs to their current status plus raw
// assignee. Assignment classification (unassigned/assigned_to_me/
// assigned_to_other) happens in the projection layer; no admin identity
// besides the requesting admin's own ID is ever compared here.
func (s *WorkStatusStore) BatchSupportTicketState(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]TicketWorkState, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]TicketWorkState{}, nil
	}
	rows, err := tx.Query(ctx, `SELECT id, status::text, assigned_admin_id FROM support_tickets WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("batch support ticket state: %w", err)
	}
	defer rows.Close()
	out := make(map[uuid.UUID]TicketWorkState, len(ids))
	for rows.Next() {
		var id uuid.UUID
		var st TicketWorkState
		if err := rows.Scan(&id, &st.Status, &st.AssignedAdminID); err != nil {
			return nil, fmt.Errorf("scan support ticket state: %w", err)
		}
		out[id] = st
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("collect support ticket state: %w", err)
	}
	return out, nil
}

// BatchResolutionCaseState maps resolution case IDs to their dual-axis state.
// The key MUST be the notification's data.caseId — settlement notifications
// carry a per-attempt UUID as entity_id, which is never a case identity.
func (s *WorkStatusStore) BatchResolutionCaseState(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]ResolutionWorkState, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]ResolutionWorkState{}, nil
	}
	rows, err := tx.Query(ctx, `SELECT id, status, settlement_status, closed_at FROM resolution_cases WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("batch resolution case state: %w", err)
	}
	defer rows.Close()
	out := make(map[uuid.UUID]ResolutionWorkState, len(ids))
	for rows.Next() {
		var id uuid.UUID
		var st ResolutionWorkState
		var closedAt *time.Time
		if err := rows.Scan(&id, &st.Status, &st.SettlementStatus, &closedAt); err != nil {
			return nil, fmt.Errorf("scan resolution case state: %w", err)
		}
		st.Closed = closedAt != nil
		out[id] = st
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("collect resolution case state: %w", err)
	}
	return out, nil
}

// BatchWithdrawalStatus maps withdrawal IDs to their current status. The
// canonical string is preserved verbatim (SETTLED and COMPLETED stay
// distinct); terminal detection follows the canonical IsFinal set.
func (s *WorkStatusStore) BatchWithdrawalStatus(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]string{}, nil
	}
	rows, err := tx.Query(ctx, `SELECT id, status::text FROM withdrawals WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("batch withdrawal status: %w", err)
	}
	defer rows.Close()
	out := make(map[uuid.UUID]string, len(ids))
	for rows.Next() {
		var id uuid.UUID
		var status string
		if err := rows.Scan(&id, &status); err != nil {
			return nil, fmt.Errorf("scan withdrawal status: %w", err)
		}
		out[id] = status
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("collect withdrawal status: %w", err)
	}
	return out, nil
}
