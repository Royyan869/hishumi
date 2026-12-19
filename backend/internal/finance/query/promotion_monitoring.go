// Package query is Finance/Ledger's read-only query contract for Promotion
// monitoring projections. Finance remains the sole authority for financial and
// ledger data; all SQL over financial_accounts, billing_transactions,
// ledger_transactions, and ledger_entries lives in this owner-domain package.
package query

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PromotionFundingFacts is the per-contract financial projection for promotion
// monitoring: latest funding obligation status plus ledger funding/release
// totals.
type PromotionFundingFacts struct {
	FundingStatus                 *string
	DirectFundedRupiah            int64
	CreditFundedRupiah            int64
	ReleasedToCreditRupiah        int64
	ReleasedToRefundPendingRupiah int64
}

// BillingInfo is the promotion contract funding obligation projection.
type BillingInfo struct {
	ID          uuid.UUID
	Status      string
	GrossAmount int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// PromotionMonitoringReader is the owner-domain Finance read contract consumed
// by Admin Promotion monitoring. It performs no mutations.
type PromotionMonitoringReader interface {
	GetPromotionFundingFacts(ctx context.Context, contractIDs []uuid.UUID) (map[uuid.UUID]PromotionFundingFacts, error)
	GetPromotionAllocationBalances(ctx context.Context, accountIDs []uuid.UUID) (map[uuid.UUID]int64, error)
	GetPromotionBillingInfo(ctx context.Context, contractID uuid.UUID) (*BillingInfo, error)
	GetPromotionLateCaptureRefund(ctx context.Context, contractID uuid.UUID) (int64, error)
	GetPromotionQVIChargeLedger(ctx context.Context, allocationAccountID uuid.UUID) (int64, error)
}

// PostgresReader is the Postgres-backed Finance query contract.
type PostgresReader struct {
	pool *pgxpool.Pool
}

// NewPostgresReader constructs the Finance query reader from the db facade.
func NewPostgresReader(dbConn *db.DB) *PostgresReader {
	var pool *pgxpool.Pool
	if dbConn != nil {
		pool = dbConn.Pool()
	}
	return &PostgresReader{pool: pool}
}

var _ PromotionMonitoringReader = (*PostgresReader)(nil)

// GetPromotionFundingFacts batch-loads billing status and ledger funding/release
// totals for the given contracts.
func (r *PostgresReader) GetPromotionFundingFacts(
	ctx context.Context,
	contractIDs []uuid.UUID,
) (map[uuid.UUID]PromotionFundingFacts, error) {
	out := make(map[uuid.UUID]PromotionFundingFacts, len(contractIDs))
	for _, id := range contractIDs {
		out[id] = PromotionFundingFacts{}
	}
	if len(contractIDs) == 0 {
		return out, nil
	}
	if r == nil || r.pool == nil {
		return nil, fmt.Errorf("finance query: database is not configured")
	}

	statusRows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (target_id) target_id, status::text
		FROM billing_transactions
		WHERE type = 'promotion_contract_funding'
		  AND target_id = ANY($1)
		ORDER BY target_id, created_at DESC
	`, contractIDs)
	if err != nil {
		return nil, fmt.Errorf("finance query promotion funding statuses: %w", err)
	}
	for statusRows.Next() {
		var contractID uuid.UUID
		var status string
		if err := statusRows.Scan(&contractID, &status); err != nil {
			statusRows.Close()
			return nil, fmt.Errorf("finance query scan promotion funding status: %w", err)
		}
		facts := out[contractID]
		statusCopy := status
		facts.FundingStatus = &statusCopy
		out[contractID] = facts
	}
	if err := statusRows.Err(); err != nil {
		statusRows.Close()
		return nil, fmt.Errorf("finance query iterate promotion funding statuses: %w", err)
	}
	statusRows.Close()

	rows, err := r.pool.Query(ctx, `
		SELECT
			lt.reference_id,
			COALESCE(SUM(le.amount) FILTER (
				WHERE lt.reference_type = 'promotion_contract_funding'
				  AND le.entry_type = 'credit'
				  AND fa.account_type = 'PROMOTION_ALLOCATION'
			), 0)::bigint,
			COALESCE(SUM(le.amount) FILTER (
				WHERE lt.reference_type = 'promotion_credit_allocation'
				  AND le.entry_type = 'credit'
				  AND fa.account_type = 'PROMOTION_ALLOCATION'
			), 0)::bigint,
			COALESCE(SUM(le.amount) FILTER (
				WHERE lt.reference_type = 'promotion_allocation_release'
				  AND le.entry_type = 'credit'
				  AND fa.account_type = 'PROMOTION_CREDIT'
			), 0)::bigint,
			COALESCE(SUM(le.amount) FILTER (
				WHERE lt.reference_type = 'promotion_allocation_release'
				  AND le.entry_type = 'credit'
				  AND fa.account_type = 'PROMOTION_REFUND_PENDING'
			), 0)::bigint
		FROM ledger_transactions lt
		JOIN ledger_entries le ON le.transaction_id = lt.id
		JOIN financial_accounts fa ON fa.id = le.account_id
		WHERE lt.reference_id = ANY($1)
		  AND lt.reference_type IN (
		      'promotion_contract_funding',
		      'promotion_credit_allocation',
		      'promotion_allocation_release'
		  )
		GROUP BY lt.reference_id
	`, contractIDs)
	if err != nil {
		return nil, fmt.Errorf("finance query promotion funding totals: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var contractID uuid.UUID
		var direct, credit, releasedCredit, releasedRefund int64
		if err := rows.Scan(&contractID, &direct, &credit, &releasedCredit, &releasedRefund); err != nil {
			return nil, fmt.Errorf("finance query scan promotion funding totals: %w", err)
		}
		facts := out[contractID]
		facts.DirectFundedRupiah = direct
		facts.CreditFundedRupiah = credit
		facts.ReleasedToCreditRupiah = releasedCredit
		facts.ReleasedToRefundPendingRupiah = releasedRefund
		out[contractID] = facts
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("finance query iterate promotion funding totals: %w", err)
	}
	return out, nil
}

// GetPromotionAllocationBalances batch-loads allocation account balances for
// the given Finance-owned account IDs.
func (r *PostgresReader) GetPromotionAllocationBalances(
	ctx context.Context,
	accountIDs []uuid.UUID,
) (map[uuid.UUID]int64, error) {
	out := make(map[uuid.UUID]int64, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	if r == nil || r.pool == nil {
		return nil, fmt.Errorf("finance query: database is not configured")
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, balance FROM financial_accounts WHERE id = ANY($1)
	`, accountIDs)
	if err != nil {
		return nil, fmt.Errorf("finance query allocation balances: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var balance int64
		if err := rows.Scan(&id, &balance); err != nil {
			return nil, fmt.Errorf("finance query scan allocation balance: %w", err)
		}
		out[id] = balance
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("finance query iterate allocation balances: %w", err)
	}
	return out, nil
}

// GetPromotionBillingInfo returns the latest promotion_contract_funding billing
// row for a contract, or nil when no obligation exists.
func (r *PostgresReader) GetPromotionBillingInfo(
	ctx context.Context,
	contractID uuid.UUID,
) (*BillingInfo, error) {
	if r == nil || r.pool == nil {
		return nil, fmt.Errorf("finance query: database is not configured")
	}
	var item BillingInfo
	err := r.pool.QueryRow(ctx, `
		SELECT id, status::text, gross_amount, created_at, updated_at
		FROM billing_transactions
		WHERE type = 'promotion_contract_funding'
		  AND target_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, contractID).Scan(&item.ID, &item.Status, &item.GrossAmount, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("finance query promotion billing info: %w", err)
	}
	return &item, nil
}

// GetPromotionLateCaptureRefund returns the refund-pending liability booked for
// a gateway capture that arrived after the contract/payment became terminal.
func (r *PostgresReader) GetPromotionLateCaptureRefund(
	ctx context.Context,
	contractID uuid.UUID,
) (int64, error) {
	if r == nil || r.pool == nil {
		return 0, fmt.Errorf("finance query: database is not configured")
	}
	var amount int64
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(le.amount), 0)::bigint
		FROM ledger_transactions lt
		JOIN ledger_entries le ON le.transaction_id = lt.id
		JOIN financial_accounts fa ON fa.id = le.account_id
		WHERE lt.reference_type = 'promotion_late_capture_refund'
		  AND lt.reference_id = $1
		  AND le.entry_type = 'credit'
		  AND fa.account_type = 'PROMOTION_REFUND_PENDING'
	`, contractID).Scan(&amount)
	if err != nil {
		return 0, fmt.Errorf("finance query promotion late capture refund: %w", err)
	}
	return amount, nil
}

// GetPromotionQVIChargeLedger reads the PROMOTION_ALLOCATION debit movement for
// promotion_qi transactions on the contract's holder account.
func (r *PostgresReader) GetPromotionQVIChargeLedger(
	ctx context.Context,
	allocationAccountID uuid.UUID,
) (int64, error) {
	if r == nil || r.pool == nil {
		return 0, fmt.Errorf("finance query: database is not configured")
	}
	var amount int64
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(le.amount), 0)::bigint
		FROM ledger_transactions lt
		JOIN ledger_entries le ON le.transaction_id = lt.id
		JOIN financial_accounts fa ON fa.id = le.account_id
		WHERE lt.reference_type = 'promotion_qi'
		  AND le.entry_type = 'debit'
		  AND fa.id = $1
	`, allocationAccountID).Scan(&amount)
	if err != nil {
		return 0, fmt.Errorf("finance query promotion qvi charge ledger: %w", err)
	}
	return amount, nil
}
