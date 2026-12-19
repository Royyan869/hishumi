package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepo "github.com/hishumi/backend/internal/pricing/promotion/contract/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// ContractRepositoryImpl persists canonical promotion contract rows.
type ContractRepositoryImpl struct{}

// NewContractRepository creates a new ContractRepositoryImpl.
func NewContractRepository() *ContractRepositoryImpl {
	return &ContractRepositoryImpl{}
}

var _ contractRepo.Repository = (*ContractRepositoryImpl)(nil)

// GetDBTime returns the current database clock. Contract approval needs the
// statement/transaction instant AFTER the contract row lock; PostgreSQL NOW()
// is transaction-start time and can predate a long lock wait, so the review
// lifecycle uses clock_timestamp().
func (r *ContractRepositoryImpl) GetDBTime(ctx context.Context, tx db.Tx) (time.Time, error) {
	var dbTime time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&dbTime); err != nil {
		return time.Time{}, fmt.Errorf("get database time: %w", err)
	}
	return dbTime, nil
}

const contractColumns = `
	id, seller_id, kind, status, budget_rupiah, cpm_rupiah,
	duration_days, credit_applied_rupiah, amount_due_rupiah,
	COALESCE(funding_expires_at, '0001-01-01T00:00:00Z'::timestamptz) AS funding_expires_at,
	planned_start, planned_finish, allocation_account_id,
	finalized_at, paused_at, total_paused_seconds, pause_reason, terminal_reason,
	submitted_at, approved_at, rejected_at, reviewed_at,
	approved_by, rejected_by, review_reason, approval_source,
	COALESCE(placement, '') AS placement,
	created_at, updated_at`

func (r *ContractRepositoryImpl) Create(ctx context.Context, tx db.Tx, c *entity.Contract) error {
	if c == nil {
		return fmt.Errorf("promotion contract is nil")
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO promotion_contracts (
			id, seller_id, kind, status, budget_rupiah, cpm_rupiah,
			duration_days, credit_applied_rupiah, amount_due_rupiah, funding_expires_at,
			planned_start, planned_finish, allocation_account_id,
			finalized_at, paused_at, total_paused_seconds, pause_reason, terminal_reason,
			submitted_at, approved_at, rejected_at, reviewed_at,
			approved_by, rejected_by, review_reason, approval_source,
			placement, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18,
		        $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29)
	`,
		c.ID,
		c.SellerID,
		string(c.Kind),
		string(c.Status),
		c.BudgetRupiah,
		c.CPMRupiah,
		c.DurationDays,
		c.CreditAppliedRupiah,
		c.AmountDueRupiah,
		nullableTime(c.FundingExpiresAt),
		nullableTime(c.PlannedStart),
		nullableTime(c.PlannedFinish),
		c.AllocationAccountID,
		c.FinalizedAt,
		c.PausedAt,
		c.TotalPausedSeconds,
		nullablePauseReason(c.PauseReason),
		nullableTerminalReason(c.TerminalReason),
		c.SubmittedAt,
		c.ApprovedAt,
		c.RejectedAt,
		c.ReviewedAt,
		c.ApprovedBy,
		c.RejectedBy,
		c.ReviewReason,
		nullableApprovalSource(c.ApprovalSource),
		nullableText(c.Placement),
		c.CreatedAt,
		c.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create promotion contract failed: %w", err)
	}
	return nil
}

func (r *ContractRepositoryImpl) GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Contract, error) {
	return r.scanContract(ctx, tx, id, false)
}

func (r *ContractRepositoryImpl) ListBySeller(ctx context.Context, tx db.Tx, sellerID uuid.UUID) ([]*entity.Contract, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+contractColumns+`
		FROM promotion_contracts
		WHERE seller_id = $1
		ORDER BY created_at DESC
	`, sellerID)
	if err != nil {
		return nil, fmt.Errorf("list promotion contracts failed: %w", err)
	}
	defer rows.Close()

	var out []*entity.Contract
	for rows.Next() {
		var c entity.Contract
		var kind, status string
		var plannedStart, plannedFinish *time.Time
		var pauseReason, terminalReason, approvalSource *string
		if err := rows.Scan(
			&c.ID, &c.SellerID, &kind, &status,
			&c.BudgetRupiah, &c.CPMRupiah,
			&c.DurationDays, &c.CreditAppliedRupiah, &c.AmountDueRupiah, &c.FundingExpiresAt,
			&plannedStart, &plannedFinish, &c.AllocationAccountID,
			&c.FinalizedAt, &c.PausedAt, &c.TotalPausedSeconds, &pauseReason, &terminalReason,
			&c.SubmittedAt, &c.ApprovedAt, &c.RejectedAt, &c.ReviewedAt,
			&c.ApprovedBy, &c.RejectedBy, &c.ReviewReason, &approvalSource,
			&c.Placement,
			&c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan promotion contract failed: %w", err)
		}
		c.Kind = entity.Kind(kind)
		c.Status = entity.Status(status)
		c.PlannedStart = timeOrZero(plannedStart)
		c.PlannedFinish = timeOrZero(plannedFinish)
		c.PauseReason = pauseReasonValue(pauseReason)
		c.TerminalReason = terminalReasonValue(terminalReason)
		c.ApprovalSource = approvalSourceValue(approvalSource)
		out = append(out, &c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate promotion contracts failed: %w", err)
	}
	return out, nil
}

func (r *ContractRepositoryImpl) GetForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Contract, error) {
	return r.scanContract(ctx, tx, id, true)
}

func (r *ContractRepositoryImpl) scanContract(ctx context.Context, tx db.Tx, id uuid.UUID, forUpdate bool) (*entity.Contract, error) {
	query := `
		SELECT ` + contractColumns + `
		FROM promotion_contracts
		WHERE id = $1
	`
	if forUpdate {
		query += ` FOR UPDATE`
	}

	var c entity.Contract
	var kind, status string
	var plannedStart, plannedFinish *time.Time
	var pauseReason, terminalReason, approvalSource *string
	err := tx.QueryRow(ctx, query, id).Scan(
		&c.ID, &c.SellerID, &kind, &status,
		&c.BudgetRupiah, &c.CPMRupiah,
		&c.DurationDays, &c.CreditAppliedRupiah, &c.AmountDueRupiah, &c.FundingExpiresAt,
		&plannedStart, &plannedFinish, &c.AllocationAccountID,
		&c.FinalizedAt, &c.PausedAt, &c.TotalPausedSeconds, &pauseReason, &terminalReason,
		&c.SubmittedAt, &c.ApprovedAt, &c.RejectedAt, &c.ReviewedAt,
		&c.ApprovedBy, &c.RejectedBy, &c.ReviewReason, &approvalSource,
		&c.Placement,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows || err.Error() == "no rows in result set" {
			return nil, contractRepo.ErrContractNotFound
		}
		return nil, fmt.Errorf("get promotion contract failed: %w", err)
	}

	c.Kind = entity.Kind(kind)
	c.Status = entity.Status(status)
	c.PlannedStart = timeOrZero(plannedStart)
	c.PlannedFinish = timeOrZero(plannedFinish)
	c.PauseReason = pauseReasonValue(pauseReason)
	c.TerminalReason = terminalReasonValue(terminalReason)
	c.ApprovalSource = approvalSourceValue(approvalSource)
	return &c, nil
}

// nullablePauseReason renders the empty reason as SQL NULL so the DB CHECK
// (which only validates non-null values) stays satisfied for contracts that
// are not paused (or a historical paused row with no recorded cause).
func nullablePauseReason(r entity.PauseReason) *string {
	if r == "" {
		return nil
	}
	s := string(r)
	return &s
}

// pauseReasonValue reverses nullablePauseReason.
func pauseReasonValue(r *string) entity.PauseReason {
	if r == nil {
		return ""
	}
	return entity.PauseReason(*r)
}

// nullableTerminalReason renders the empty reason as SQL NULL so the DB CHECK
// (which only validates non-null values) stays satisfied for contracts that
// have not terminated.
func nullableTerminalReason(r entity.TerminalReason) *string {
	if r == "" {
		return nil
	}
	s := string(r)
	return &s
}

// terminalReasonValue reverses nullableTerminalReason.
func terminalReasonValue(r *string) entity.TerminalReason {
	if r == nil {
		return ""
	}
	return entity.TerminalReason(*r)
}

// Update persists ONLY the mutable lifecycle fields. budget_rupiah,
// cpm_rupiah, duration_days, credit_applied_rupiah, amount_due_rupiah,
// funding_expires_at, kind and allocation_account_id are immutable and
// deliberately absent from the SET clause — a pricing snapshot can never be
// silently repriced.
//
// planned_start/planned_finish are written at activation (funding complete)
// and are NULL while the contract is prepared. Resume rewrites planned_finish
// (shifted by the paused duration) through this same path.
//
// paused_at / total_paused_seconds / pause_reason / terminal_reason are
// lifecycle state and therefore belong here: pause records paused_at and
// pause_reason, resume clears both and accrues total_paused_seconds,
// finalization records terminal_reason (and retains pause_reason as audit
// history when the campaign had been paused).
func (r *ContractRepositoryImpl) Update(ctx context.Context, tx db.Tx, c *entity.Contract) error {
	if c == nil {
		return fmt.Errorf("promotion contract is nil")
	}
	_, err := tx.Exec(ctx, `
		UPDATE promotion_contracts
		SET status = $2,
		    planned_start = $3,
		    planned_finish = $4,
		    finalized_at = $5,
		    paused_at = $6,
		    total_paused_seconds = $7,
		    pause_reason = $8,
		    terminal_reason = $9,
		    updated_at = NOW()
		WHERE id = $1
	`,
		c.ID,
		string(c.Status),
		nullableTime(c.PlannedStart),
		nullableTime(c.PlannedFinish),
		c.FinalizedAt,
		c.PausedAt,
		c.TotalPausedSeconds,
		nullablePauseReason(c.PauseReason),
		nullableTerminalReason(c.TerminalReason),
	)
	if err != nil {
		return fmt.Errorf("update promotion contract failed: %w", err)
	}
	return nil
}

// Approve persists the ONE canonical approval decision + funding snapshot.
// It is deliberately separate from Update (which must never silently rewrite
// immutable approval/funding columns). The status guard makes a duplicate
// approval a no-op conflict rather than a second snapshot.
func (r *ContractRepositoryImpl) Approve(ctx context.Context, tx db.Tx, c *entity.Contract) error {
	if c == nil {
		return fmt.Errorf("promotion contract is nil")
	}
	tag, err := tx.Exec(ctx, `
		UPDATE promotion_contracts
		SET status = $2,
		    approved_at = $3,
		    approved_by = $4,
		    reviewed_at = $5,
		    approval_source = $6,
		    credit_applied_rupiah = $7,
		    amount_due_rupiah = $8,
		    funding_expires_at = $9,
		    planned_start = $10,
		    planned_finish = $11,
		    allocation_account_id = COALESCE(NULLIF($12::uuid, '00000000-0000-0000-0000-000000000000'::uuid), allocation_account_id),
		    updated_at = clock_timestamp()
		WHERE id = $1
		  AND status = 'pending_review'
	`,
		c.ID,
		string(c.Status),
		c.ApprovedAt,
		c.ApprovedBy,
		c.ReviewedAt,
		string(c.ApprovalSource),
		c.CreditAppliedRupiah,
		c.AmountDueRupiah,
		nullableTime(c.FundingExpiresAt),
		nullableTime(c.PlannedStart),
		nullableTime(c.PlannedFinish),
		c.AllocationAccountID,
	)
	if err != nil {
		return fmt.Errorf("approve promotion contract failed: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("approve promotion contract: contract is no longer pending_review")
	}
	return nil
}

// Reject persists the terminal Admin rejection. It only succeeds from
// pending_review; a repeated decision is a conflict, never a second write.
func (r *ContractRepositoryImpl) Reject(ctx context.Context, tx db.Tx, c *entity.Contract) error {
	if c == nil {
		return fmt.Errorf("promotion contract is nil")
	}
	tag, err := tx.Exec(ctx, `
		UPDATE promotion_contracts
		SET status = 'rejected',
		    rejected_at = $2,
		    rejected_by = $3,
		    reviewed_at = $4,
		    review_reason = $5,
		    updated_at = clock_timestamp()
		WHERE id = $1
		  AND status = 'pending_review'
	`,
		c.ID,
		c.RejectedAt,
		c.RejectedBy,
		c.ReviewedAt,
		c.ReviewReason,
	)
	if err != nil {
		return fmt.Errorf("reject promotion contract failed: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("reject promotion contract: contract is no longer pending_review")
	}
	return nil
}

// SetAllocationAccountID binds the Finance-owned allocation account id after
// the Finance local command created it. Replaying the same id is a no-op and
// never rewrites an already-bound account.
func (r *ContractRepositoryImpl) SetAllocationAccountID(ctx context.Context, tx db.Tx, id, allocationAccountID uuid.UUID) error {
	if id == uuid.Nil || allocationAccountID == uuid.Nil {
		return fmt.Errorf("set promotion allocation account: id and account_id required")
	}
	_, err := tx.Exec(ctx, `
		UPDATE promotion_contracts
		SET allocation_account_id = $2, updated_at = clock_timestamp()
		WHERE id = $1 AND allocation_account_id = '00000000-0000-0000-0000-000000000000'::uuid
	`, id, allocationAccountID)
	if err != nil {
		return fmt.Errorf("set promotion allocation account failed: %w", err)
	}
	return nil
}

// ListByStatus returns contracts in the requested status, newest submission
// first. It is a read-only projection for the Admin review queue.
func (r *ContractRepositoryImpl) ListByStatus(
	ctx context.Context,
	tx db.Tx,
	status entity.Status,
	limit, offset int,
) ([]*entity.Contract, error) {
	if limit <= 0 {
		return nil, nil
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := tx.Query(ctx, `
		SELECT `+contractColumns+`
		FROM promotion_contracts
		WHERE status = $1
		ORDER BY submitted_at ASC, created_at ASC
		LIMIT $2 OFFSET $3
	`, string(status), limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list promotion contracts by status failed: %w", err)
	}
	defer rows.Close()

	var out []*entity.Contract
	for rows.Next() {
		var c entity.Contract
		var kind, status string
		var plannedStart, plannedFinish *time.Time
		var pauseReason, terminalReason, approvalSource *string
		if err := rows.Scan(
			&c.ID, &c.SellerID, &kind, &status,
			&c.BudgetRupiah, &c.CPMRupiah,
			&c.DurationDays, &c.CreditAppliedRupiah, &c.AmountDueRupiah, &c.FundingExpiresAt,
			&plannedStart, &plannedFinish, &c.AllocationAccountID,
			&c.FinalizedAt, &c.PausedAt, &c.TotalPausedSeconds, &pauseReason, &terminalReason,
			&c.SubmittedAt, &c.ApprovedAt, &c.RejectedAt, &c.ReviewedAt,
			&c.ApprovedBy, &c.RejectedBy, &c.ReviewReason, &approvalSource,
			&c.Placement,
			&c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan promotion contract failed: %w", err)
		}
		c.Kind = entity.Kind(kind)
		c.Status = entity.Status(status)
		c.PlannedStart = timeOrZero(plannedStart)
		c.PlannedFinish = timeOrZero(plannedFinish)
		c.PauseReason = pauseReasonValue(pauseReason)
		c.TerminalReason = terminalReasonValue(terminalReason)
		c.ApprovalSource = approvalSourceValue(approvalSource)
		out = append(out, &c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate promotion contracts failed: %w", err)
	}
	return out, nil
}

// ListDueForFinalization returns contract ids whose finalization trigger has
// arrived:
//   - prepared contracts whose 24h funding window expired;
//   - active contracts whose planned delivery window finished.
//
// One worker handles both; there is no second promotion worker.
//
// PAUSED CONTRACTS ARE NEVER DUE. A paused campaign has not consumed its
// purchased duration (resume extends planned_finish), so the clock must not
// terminate it while it is suspended. Only an explicit Stop finalizes a paused
// contract.
func (r *ContractRepositoryImpl) ListDueForFinalization(
	ctx context.Context,
	tx db.Tx,
	now time.Time,
	limit int,
) ([]uuid.UUID, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id
		FROM promotion_contracts
		WHERE ((status = 'prepared' AND funding_expires_at <= $1)
		   OR (status = 'active' AND planned_finish IS NOT NULL AND planned_finish <= $1))
		ORDER BY CASE WHEN status = 'prepared' THEN funding_expires_at ELSE planned_finish END ASC
		LIMIT $2
	`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("list promotion contracts due for finalization: %w", err)
	}
	defer rows.Close()

	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan promotion contract due id: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate promotion contracts due for finalization: %w", err)
	}
	return out, nil
}

// ListActiveContractIDsAfter returns active contract ids greater than after,
// ordered by id. Keyset pagination lets the operability safety sweep walk
// every active contract across cycles without a mutable SQL offset.
func (r *ContractRepositoryImpl) ListActiveContractIDsAfter(
	ctx context.Context,
	tx db.Tx,
	after uuid.UUID,
	limit int,
) ([]uuid.UUID, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id
		FROM promotion_contracts
		WHERE status = 'active' AND id > $1
		ORDER BY id ASC
		LIMIT $2
	`, after, limit)
	if err != nil {
		return nil, fmt.Errorf("list active promotion contract ids: %w", err)
	}
	defer rows.Close()

	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan active promotion contract id: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active promotion contract ids: %w", err)
	}
	return out, nil
}

func nullableText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// nullableApprovalSource renders the empty source as SQL NULL (pending rows).
func nullableApprovalSource(a entity.ApprovalSource) *string {
	if a == "" {
		return nil
	}
	s := string(a)
	return &s
}

// approvalSourceValue reverses nullableApprovalSource.
func approvalSourceValue(a *string) entity.ApprovalSource {
	if a == nil {
		return ""
	}
	return entity.ApprovalSource(*a)
}

// nullableTime maps the in-process zero time (prepared delivery window) to a
// database NULL. The zero value is the single sentinel for "not started".
func nullableTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func timeOrZero(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}
