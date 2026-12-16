package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	monitoringRepo "github.com/hishumi/backend/internal/pricing/promotion/monitoring/repository"
)

// AdminMonitoringRepositoryImpl is the READ-ONLY PostgreSQL projection for
// Admin Promotion monitoring. It issues SELECT statements only and therefore
// can never mutate a contract, ticket, allocation, or ledger row.
type AdminMonitoringRepositoryImpl struct {
	pool *pgxpool.Pool
}

// NewAdminMonitoringRepository wires the read-only repository.
func NewAdminMonitoringRepository(pool *pgxpool.Pool) *AdminMonitoringRepositoryImpl {
	return &AdminMonitoringRepositoryImpl{pool: pool}
}

var _ monitoringRepo.AdminMonitoringRepository = (*AdminMonitoringRepositoryImpl)(nil)

// contractMonitorColumns is the single contract projection used by both list
// and detail reads. Every 1:N relation is pre-aggregated in contractMonitorFrom
// (LATERAL subqueries), so the base row is never multiplied.
const contractMonitorColumns = `
	c.id,
	c.seller_id,
	u.email,
	p.username,
	c.kind::text,
	c.status::text,
	c.created_at,
	c.planned_start,
	c.planned_finish,
	c.finalized_at,
	c.budget_rupiah,
	c.cpm_rupiah,
	c.duration_days,
	c.credit_applied_rupiah,
	c.amount_due_rupiah,
	b.status,
	COALESCE(fund.direct_funded, 0)::bigint,
	COALESCE(fund.credit_funded, 0)::bigint,
	COALESCE(fa.balance, 0)::bigint,
	COALESCE(q.qvi_count, 0)::bigint,
	COALESCE(q.qvi_charge, 0)::bigint,
	COALESCE(fund.released_to_credit, 0)::bigint,
	COALESCE(fund.released_to_refund_pending, 0)::bigint,
	(c.status = 'active' AND c.planned_finish IS NOT NULL AND c.planned_finish <= now()),
	c.allocation_account_id,
	c.paused_at,
	c.total_paused_seconds,
	c.pause_reason,
	c.terminal_reason`

// contractMonitorFrom joins only 1:1 relations (users, user_profiles,
// allocation account) and pre-aggregated LATERAL projections (billing, ledger
// funding/release split, QVI). No raw 1:N join exists here.
const contractMonitorFrom = `
FROM promotion_contracts c
JOIN users u ON u.id = c.seller_id
LEFT JOIN user_profiles p ON p.user_id = c.seller_id
LEFT JOIN financial_accounts fa ON fa.id = c.allocation_account_id
LEFT JOIN LATERAL (
	SELECT bt.status::text AS status
	FROM billing_transactions bt
	WHERE bt.type = 'promotion_contract_funding'
	  AND bt.target_id = c.id
	ORDER BY bt.created_at DESC
	LIMIT 1
) b ON TRUE
LEFT JOIN LATERAL (
	SELECT
		COALESCE(SUM(le.amount) FILTER (
			WHERE lt.reference_type = 'promotion_contract_funding'
			  AND le.entry_type = 'credit'
			  AND fa2.account_type = 'PROMOTION_ALLOCATION'
		), 0)::bigint AS direct_funded,
		COALESCE(SUM(le.amount) FILTER (
			WHERE lt.reference_type = 'promotion_credit_allocation'
			  AND le.entry_type = 'credit'
			  AND fa2.account_type = 'PROMOTION_ALLOCATION'
		), 0)::bigint AS credit_funded,
		COALESCE(SUM(le.amount) FILTER (
			WHERE lt.reference_type = 'promotion_allocation_release'
			  AND le.entry_type = 'credit'
			  AND fa2.account_type = 'PROMOTION_CREDIT'
		), 0)::bigint AS released_to_credit,
		COALESCE(SUM(le.amount) FILTER (
			WHERE lt.reference_type = 'promotion_allocation_release'
			  AND le.entry_type = 'credit'
			  AND fa2.account_type = 'PROMOTION_REFUND_PENDING'
		), 0)::bigint AS released_to_refund_pending
	FROM ledger_transactions lt
	JOIN ledger_entries le ON le.transaction_id = lt.id
	JOIN financial_accounts fa2 ON fa2.id = le.account_id
	WHERE lt.reference_id = c.id
	  AND lt.reference_type IN (
	      'promotion_contract_funding',
	      'promotion_credit_allocation',
	      'promotion_allocation_release'
	  )
) fund ON TRUE
LEFT JOIN LATERAL (
	SELECT
		COUNT(*)::bigint AS qvi_count,
		COALESCE(SUM(qi.charge_rupiah), 0)::bigint AS qvi_charge
	FROM promotion_qualified_impressions qi
	WHERE qi.contract_id = c.id
) q ON TRUE`

// ListContracts returns one row per contract with pre-aggregated monitoring
// facts. Counts are never multiplied by QVI/ticket/event/target rows because
// those relations are aggregated in LATERAL subqueries.
func (r *AdminMonitoringRepositoryImpl) ListContracts(
	ctx context.Context,
	filter monitoringRepo.ListFilter,
) (*monitoringRepo.ListResult, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 {
		filter.PageSize = 20
	}

	where, args := buildContractFilters(filter, true)

	var total int64
	countSQL := `SELECT COUNT(*) FROM promotion_contracts c ` + where
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count promotion contracts: %w", err)
	}

	statusCounts, err := r.listStatusCounts(ctx, filter)
	if err != nil {
		return nil, err
	}

	queryArgs := make([]any, 0, len(args)+2)
	queryArgs = append(queryArgs, args...)
	limitPos := len(queryArgs) + 1
	queryArgs = append(queryArgs, filter.PageSize)
	offsetPos := len(queryArgs) + 1
	queryArgs = append(queryArgs, (filter.Page-1)*filter.PageSize)

	query := `SELECT ` + contractMonitorColumns + contractMonitorFrom + " " + where +
		fmt.Sprintf(` ORDER BY c.created_at DESC, c.id DESC LIMIT $%d OFFSET $%d`, limitPos, offsetPos)

	rows, err := r.pool.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("list promotion contracts: %w", err)
	}
	defer rows.Close()

	contracts := make([]monitoringRepo.ContractListItem, 0)
	for rows.Next() {
		item, scanErr := scanContractListItem(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan promotion contract: %w", scanErr)
		}
		contracts = append(contracts, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate promotion contracts: %w", err)
	}

	return &monitoringRepo.ListResult{
		Contracts:    contracts,
		TotalCount:   total,
		StatusCounts: statusCounts,
	}, nil
}

// listStatusCounts computes the status distribution with every filter EXCEPT
// the status filter. Applying a status filter must not hide the other statuses
// from the summary.
func (r *AdminMonitoringRepositoryImpl) listStatusCounts(
	ctx context.Context,
	filter monitoringRepo.ListFilter,
) ([]monitoringRepo.StatusCount, error) {
	where, args := buildContractFilters(filter, false)
	query := `SELECT c.status::text, COUNT(*) FROM promotion_contracts c ` + where + ` GROUP BY c.status`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("count promotion contracts by status: %w", err)
	}
	defer rows.Close()

	out := make([]monitoringRepo.StatusCount, 0)
	for rows.Next() {
		var item monitoringRepo.StatusCount
		if err := rows.Scan(&item.Status, &item.Count); err != nil {
			return nil, fmt.Errorf("scan promotion contract status count: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate promotion contract status counts: %w", err)
	}
	return out, nil
}

// buildContractFilters builds a parameterized WHERE clause over
// promotion_contracts. When includeStatus is false the status predicate is
// omitted (used by the status-count summary).
func buildContractFilters(filter monitoringRepo.ListFilter, includeStatus bool) (string, []any) {
	conditions := make([]string, 0, 5)
	args := make([]any, 0, 5)

	add := func(template string, value any) {
		args = append(args, value)
		conditions = append(conditions, fmt.Sprintf(template, len(args)))
	}

	if includeStatus && filter.Status != "" {
		add("c.status = $%d", filter.Status)
	}
	if filter.Kind != "" {
		add("c.kind = $%d", filter.Kind)
	}
	if filter.SellerID != nil {
		add("c.seller_id = $%d", *filter.SellerID)
	}
	if filter.CreatedFrom != nil {
		add("c.created_at >= $%d", *filter.CreatedFrom)
	}
	if filter.CreatedTo != nil {
		add("c.created_at <= $%d", *filter.CreatedTo)
	}

	if len(conditions) == 0 {
		return "", args
	}
	return "WHERE " + strings.Join(conditions, " AND "), args
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanContractListItem(row rowScanner) (monitoringRepo.ContractListItem, error) {
	var item monitoringRepo.ContractListItem
	var username *string
	var fundingStatus *string

	err := row.Scan(
		&item.ContractID,
		&item.SellerID,
		&item.SellerEmail,
		&username,
		&item.Kind,
		&item.Status,
		&item.CreatedAt,
		&item.PlannedStart,
		&item.PlannedFinish,
		&item.FinalizedAt,
		&item.BudgetRupiah,
		&item.CPMRupiah,
		&item.DurationDays,
		&item.CreditAppliedRupiah,
		&item.AmountDueRupiah,
		&fundingStatus,
		&item.DirectFundedRupiah,
		&item.CreditFundedRupiah,
		&item.AllocationBalanceRupiah,
		&item.QVICount,
		&item.QVIChargeRupiah,
		&item.ReleasedToCreditRupiah,
		&item.ReleasedToRefundPendingRupiah,
		&item.PastPlannedFinishAwaitingFinalization,
		&item.AllocationAccountID,
		&item.PausedAt,
		&item.TotalPausedSeconds,
		&item.PauseReason,
		&item.TerminalReason,
	)
	if err != nil {
		return monitoringRepo.ContractListItem{}, err
	}
	item.SellerUsername = username
	item.FundingStatus = fundingStatus
	return item, nil
}

// GetContract returns the full read-only monitoring projection for one
// contract. Each 1:N relation is a separate aggregation query, never a join
// into the contract row.
func (r *AdminMonitoringRepositoryImpl) GetContract(
	ctx context.Context,
	contractID uuid.UUID,
) (*monitoringRepo.ContractDetail, error) {
	query := `SELECT ` + contractMonitorColumns + contractMonitorFrom + ` WHERE c.id = $1`

	item, err := scanContractListItem(r.pool.QueryRow(ctx, query, contractID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, monitoringRepo.ErrContractNotFound
		}
		return nil, fmt.Errorf("get promotion contract: %w", err)
	}

	detail := &monitoringRepo.ContractDetail{
		Contract:    item,
		QVIPeriod:   make([]monitoringRepo.QVIPeriodPoint, 0),
		QVISurfaces: make([]monitoringRepo.QVISurfaceBreakdown, 0),
		Tickets:     make([]monitoringRepo.TicketStatusCount, 0),
		Targets:     make([]monitoringRepo.ContractTarget, 0),
		Geographies: make([]monitoringRepo.ContractGeography, 0),
	}

	if detail.QVIPeriod, err = r.listQVIPeriod(ctx, contractID); err != nil {
		return nil, err
	}
	if detail.QVISurfaces, err = r.listQVISurfaces(ctx, contractID); err != nil {
		return nil, err
	}
	if detail.DeliveryEvents, err = r.getDeliveryEventCounts(ctx, contractID); err != nil {
		return nil, err
	}
	if detail.Tickets, err = r.listTicketStatusCounts(ctx, contractID); err != nil {
		return nil, err
	}
	if detail.Targets, err = r.listTargets(ctx, contractID); err != nil {
		return nil, err
	}
	if detail.Geographies, err = r.listGeographies(ctx, contractID); err != nil {
		return nil, err
	}
	if detail.Billing, err = r.getBilling(ctx, contractID); err != nil {
		return nil, err
	}
	if detail.LateCaptureRefundRupiah, err = r.lateCaptureRefund(ctx, contractID); err != nil {
		return nil, err
	}
	if detail.QVIChargeLedgerRupiah, err = r.qviChargeLedger(ctx, item.AllocationAccountID); err != nil {
		return nil, err
	}

	return detail, nil
}

func (r *AdminMonitoringRepositoryImpl) listQVIPeriod(
	ctx context.Context,
	contractID uuid.UUID,
) ([]monitoringRepo.QVIPeriodPoint, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			to_char(date_trunc('day', qi.server_occurred_at AT TIME ZONE 'UTC'), 'YYYY-MM-DD') AS qvi_date,
			COUNT(*)::bigint,
			COALESCE(SUM(qi.charge_rupiah), 0)::bigint
		FROM promotion_qualified_impressions qi
		WHERE qi.contract_id = $1
		GROUP BY qvi_date
		ORDER BY qvi_date ASC
	`, contractID)
	if err != nil {
		return nil, fmt.Errorf("list promotion qvi period: %w", err)
	}
	defer rows.Close()

	out := make([]monitoringRepo.QVIPeriodPoint, 0)
	for rows.Next() {
		var item monitoringRepo.QVIPeriodPoint
		if err := rows.Scan(&item.Date, &item.Count, &item.ChargeRupiah); err != nil {
			return nil, fmt.Errorf("scan promotion qvi period: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate promotion qvi period: %w", err)
	}
	return out, nil
}

func (r *AdminMonitoringRepositoryImpl) listQVISurfaces(
	ctx context.Context,
	contractID uuid.UUID,
) ([]monitoringRepo.QVISurfaceBreakdown, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT
			qi.surface,
			qi.placement,
			COUNT(*)::bigint,
			COALESCE(SUM(qi.charge_rupiah), 0)::bigint
		FROM promotion_qualified_impressions qi
		WHERE qi.contract_id = $1
		GROUP BY qi.surface, qi.placement
		ORDER BY qi.surface ASC, qi.placement ASC
	`, contractID)
	if err != nil {
		return nil, fmt.Errorf("list promotion qvi surfaces: %w", err)
	}
	defer rows.Close()

	out := make([]monitoringRepo.QVISurfaceBreakdown, 0)
	for rows.Next() {
		var item monitoringRepo.QVISurfaceBreakdown
		if err := rows.Scan(&item.Surface, &item.Placement, &item.Count, &item.ChargeRupiah); err != nil {
			return nil, fmt.Errorf("scan promotion qvi surface: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate promotion qvi surfaces: %w", err)
	}
	return out, nil
}

func (r *AdminMonitoringRepositoryImpl) getDeliveryEventCounts(
	ctx context.Context,
	contractID uuid.UUID,
) (monitoringRepo.DeliveryEventCounts, error) {
	var out monitoringRepo.DeliveryEventCounts
	rows, err := r.pool.Query(ctx, `
		SELECT event_type, COUNT(*)::bigint
		FROM canonical_promotion_delivery_events
		WHERE contract_id = $1
		GROUP BY event_type
	`, contractID)
	if err != nil {
		return out, fmt.Errorf("list promotion delivery events: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var eventType string
		var count int64
		if err := rows.Scan(&eventType, &count); err != nil {
			return out, fmt.Errorf("scan promotion delivery event: %w", err)
		}
		switch eventType {
		case "included":
			out.Included = count
		case "impression":
			out.Impression = count
		case "click":
			out.Click = count
		}
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate promotion delivery events: %w", err)
	}
	return out, nil
}

func (r *AdminMonitoringRepositoryImpl) listTicketStatusCounts(
	ctx context.Context,
	contractID uuid.UUID,
) ([]monitoringRepo.TicketStatusCount, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT status::text, COUNT(*)::bigint
		FROM promotion_delivery_tickets
		WHERE contract_id = $1
		GROUP BY status
		ORDER BY status::text ASC
	`, contractID)
	if err != nil {
		return nil, fmt.Errorf("list promotion ticket status counts: %w", err)
	}
	defer rows.Close()

	out := make([]monitoringRepo.TicketStatusCount, 0)
	for rows.Next() {
		var item monitoringRepo.TicketStatusCount
		if err := rows.Scan(&item.Status, &item.Count); err != nil {
			return nil, fmt.Errorf("scan promotion ticket status count: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate promotion ticket status counts: %w", err)
	}
	return out, nil
}

func (r *AdminMonitoringRepositoryImpl) listTargets(
	ctx context.Context,
	contractID uuid.UUID,
) ([]monitoringRepo.ContractTarget, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT target_type::text, target_id, position, added_at
		FROM promotion_contract_targets
		WHERE contract_id = $1
		ORDER BY position ASC
	`, contractID)
	if err != nil {
		return nil, fmt.Errorf("list promotion contract targets: %w", err)
	}
	defer rows.Close()

	out := make([]monitoringRepo.ContractTarget, 0)
	for rows.Next() {
		var item monitoringRepo.ContractTarget
		if err := rows.Scan(&item.TargetType, &item.TargetID, &item.Position, &item.AddedAt); err != nil {
			return nil, fmt.Errorf("scan promotion contract target: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate promotion contract targets: %w", err)
	}
	return out, nil
}

func (r *AdminMonitoringRepositoryImpl) listGeographies(
	ctx context.Context,
	contractID uuid.UUID,
) ([]monitoringRepo.ContractGeography, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT city_id, city_name, province_id
		FROM promotion_contract_geographies
		WHERE contract_id = $1
		ORDER BY city_id ASC
	`, contractID)
	if err != nil {
		return nil, fmt.Errorf("list promotion contract geographies: %w", err)
	}
	defer rows.Close()

	out := make([]monitoringRepo.ContractGeography, 0)
	for rows.Next() {
		var item monitoringRepo.ContractGeography
		if err := rows.Scan(&item.CityID, &item.CityName, &item.ProvinceID); err != nil {
			return nil, fmt.Errorf("scan promotion contract geography: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate promotion contract geographies: %w", err)
	}
	return out, nil
}

func (r *AdminMonitoringRepositoryImpl) getBilling(
	ctx context.Context,
	contractID uuid.UUID,
) (*monitoringRepo.BillingInfo, error) {
	var item monitoringRepo.BillingInfo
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
		return nil, fmt.Errorf("get promotion contract billing: %w", err)
	}
	return &item, nil
}

// lateCaptureRefund is separate from the finalization release split: it is a
// gateway capture that arrived after the contract/payment became terminal and
// therefore became a REFUND_PENDING liability without allocation.
func (r *AdminMonitoringRepositoryImpl) lateCaptureRefund(
	ctx context.Context,
	contractID uuid.UUID,
) (int64, error) {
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
		return 0, fmt.Errorf("read promotion late capture refund: %w", err)
	}
	return amount, nil
}

// qviChargeLedger reads the PROMOTION_ALLOCATION debit movement for
// promotion_qi transactions on this contract's holder account.
//
// promotion_qi ledger reference_id is the Qualified Impression id, NOT the
// contract id, so this uses the holder-scoped allocation account identity.
// Zero-charge QVIs have no ledger transaction and therefore contribute nothing
// here (they are still counted in QVI count/charge from the QVI table).
func (r *AdminMonitoringRepositoryImpl) qviChargeLedger(
	ctx context.Context,
	allocationAccountID uuid.UUID,
) (int64, error) {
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
		return 0, fmt.Errorf("read promotion qvi ledger charge: %w", err)
	}
	return amount, nil
}
