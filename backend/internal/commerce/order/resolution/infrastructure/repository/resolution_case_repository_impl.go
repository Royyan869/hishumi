package repository

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	domainRepo "github.com/hishumi/backend/internal/commerce/order/resolution/repository"
	"github.com/hishumi/backend/pkg/db"
)

type ResolutionCaseRepository struct{}

func NewResolutionCaseRepository() *ResolutionCaseRepository {
	return &ResolutionCaseRepository{}
}

const caseColumns = `
	id, order_id, buyer_id, seller_id,
	status, settlement_status,
	reason_code, description, evidence_urls,
	requested_amount, approved_amount,
	seller_response_deadline, seller_responded_at, seller_decision,
	seller_notes, seller_evidence_urls,
	admin_decision, admin_decision_amount, admin_notes,
	decided_by::text, decided_at, refund_id::text,
	opened_at, updated_at, closed_at
`

func scanCase(row interface{ Scan(...any) error }) (*entity.Case, error) {
	var c entity.Case
	var status, settlement, reason string
	var description *string
	var evidence []string
	var approved *int64
	var sellerDeadline, sellerResponded, decidedAt, closedAt *time.Time
	var sellerDecision *string
	var sellerNotes *string
	var sellerEvidence []string
	var adminDecision *string
	var adminAmount *int64
	var adminNotes *string
	var decidedBy, refundID *string

	err := row.Scan(
		&c.ID, &c.OrderID, &c.BuyerID, &c.SellerID,
		&status, &settlement,
		&reason, &description, &evidence,
		&c.RequestedAmount, &approved,
		&sellerDeadline, &sellerResponded, &sellerDecision,
		&sellerNotes, &sellerEvidence,
		&adminDecision, &adminAmount, &adminNotes,
		&decidedBy, &decidedAt, &refundID,
		&c.OpenedAt, &c.UpdatedAt, &closedAt,
	)
	if err != nil {
		return nil, err
	}
	c.Status = entity.Status(status)
	c.SettlementStatus = entity.SettlementStatus(settlement)
	c.ReasonCode = entity.ReasonCode(reason)
	c.Description = description
	c.EvidenceURLs = evidence
	c.ApprovedAmount = approved
	c.SellerResponseDeadline = sellerDeadline
	c.SellerRespondedAt = sellerResponded
	if sellerDecision != nil {
		d := entity.SellerDecision(*sellerDecision)
		c.SellerDecision = &d
	}
	c.SellerNotes = sellerNotes
	c.SellerEvidenceURLs = sellerEvidence
	if adminDecision != nil {
		d := entity.AdminDecision(*adminDecision)
		c.AdminDecision = &d
	}
	c.AdminDecisionAmount = adminAmount
	c.AdminNotes = adminNotes
	if decidedBy != nil {
		id, parseErr := uuid.Parse(*decidedBy)
		if parseErr == nil {
			c.DecidedBy = &id
		}
	}
	c.DecidedAt = decidedAt
	if refundID != nil {
		id, parseErr := uuid.Parse(*refundID)
		if parseErr == nil {
			c.RefundID = &id
		}
	}
	c.ClosedAt = closedAt
	return &c, nil
}

func (r *ResolutionCaseRepository) Create(ctx context.Context, tx db.Tx, c *entity.Case) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO resolution_cases (
			id, order_id, buyer_id, seller_id,
			status, settlement_status,
			reason_code, description, evidence_urls,
			requested_amount, approved_amount,
			seller_response_deadline, seller_responded_at, seller_decision,
			seller_notes, seller_evidence_urls,
			admin_decision, admin_decision_amount, admin_notes,
			decided_by, decided_at, refund_id,
			opened_at, updated_at, closed_at
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25
		)`,
		c.ID, c.OrderID, c.BuyerID, c.SellerID,
		string(c.Status), string(c.SettlementStatus),
		string(c.ReasonCode), c.Description, nonNilTextArray(c.EvidenceURLs),
		c.RequestedAmount, c.ApprovedAmount,
		c.SellerResponseDeadline, c.SellerRespondedAt, c.SellerDecision,
		c.SellerNotes, nonNilTextArray(c.SellerEvidenceURLs),
		c.AdminDecision, c.AdminDecisionAmount, c.AdminNotes,
		c.DecidedBy, c.DecidedAt, c.RefundID,
		c.OpenedAt, c.UpdatedAt, c.ClosedAt,
	)
	if err != nil {
		return fmt.Errorf("create resolution case: %w", err)
	}
	return nil
}

func (r *ResolutionCaseRepository) GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Case, error) {
	row := tx.QueryRow(ctx, `SELECT `+caseColumns+` FROM resolution_cases WHERE id = $1`, id)
	c, err := scanCase(row)
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("get resolution case: %w", err)
	}
	return c, nil
}

func (r *ResolutionCaseRepository) GetByIDForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Case, error) {
	row := tx.QueryRow(ctx, `SELECT `+caseColumns+` FROM resolution_cases WHERE id = $1 FOR UPDATE`, id)
	c, err := scanCase(row)
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("get resolution case for update: %w", err)
	}
	return c, nil
}

func (r *ResolutionCaseRepository) GetByOrderID(ctx context.Context, tx db.Tx, orderID uuid.UUID) (*entity.Case, error) {
	row := tx.QueryRow(ctx, `SELECT `+caseColumns+` FROM resolution_cases WHERE order_id = $1 ORDER BY opened_at DESC LIMIT 1`, orderID)
	c, err := scanCase(row)
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("get resolution case by order: %w", err)
	}
	return c, nil
}

func (r *ResolutionCaseRepository) GetActiveByOrderID(ctx context.Context, tx db.Tx, orderID uuid.UUID) (*entity.Case, error) {
	row := tx.QueryRow(ctx, `SELECT `+caseColumns+` FROM resolution_cases WHERE order_id = $1 AND closed_at IS NULL ORDER BY opened_at DESC LIMIT 1`, orderID)
	c, err := scanCase(row)
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("get active resolution case: %w", err)
	}
	return c, nil
}

func (r *ResolutionCaseRepository) Update(ctx context.Context, tx db.Tx, c *entity.Case) error {
	_, err := tx.Exec(ctx, `
		UPDATE resolution_cases SET
			status = $2,
			settlement_status = $3,
			reason_code = $4,
			description = $5,
			evidence_urls = $6,
			requested_amount = $7,
			approved_amount = $8,
			seller_response_deadline = $9,
			seller_responded_at = $10,
			seller_decision = $11,
			seller_notes = $12,
			seller_evidence_urls = $13,
			admin_decision = $14,
			admin_decision_amount = $15,
			admin_notes = $16,
			decided_by = $17,
			decided_at = $18,
			refund_id = $19,
			updated_at = $20,
			closed_at = $21
		WHERE id = $1`,
		c.ID, string(c.Status), string(c.SettlementStatus), string(c.ReasonCode),
		c.Description, nonNilTextArray(c.EvidenceURLs), c.RequestedAmount, c.ApprovedAmount,
		c.SellerResponseDeadline, c.SellerRespondedAt, c.SellerDecision,
		c.SellerNotes, nonNilTextArray(c.SellerEvidenceURLs),
		c.AdminDecision, c.AdminDecisionAmount, c.AdminNotes,
		c.DecidedBy, c.DecidedAt, c.RefundID,
		c.UpdatedAt, c.ClosedAt,
	)
	if err != nil {
		return fmt.Errorf("update resolution case: %w", err)
	}
	return nil
}

func (r *ResolutionCaseRepository) HasActiveCase(ctx context.Context, tx db.Tx, orderID uuid.UUID) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM resolution_cases WHERE order_id=$1 AND closed_at IS NULL)`, orderID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check active resolution case: %w", err)
	}
	return exists, nil
}

func (r *ResolutionCaseRepository) FindSellerTimeouts(ctx context.Context, tx db.Tx, limit int) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT id FROM resolution_cases
		WHERE status = 'awaiting_seller'
		  AND closed_at IS NULL
		  AND seller_response_deadline IS NOT NULL
		  AND seller_response_deadline <= NOW()
		ORDER BY seller_response_deadline ASC
		FOR UPDATE SKIP LOCKED
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("find resolution seller timeouts: %w", err)
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *ResolutionCaseRepository) List(ctx context.Context, tx db.Tx, f domainRepo.ListFilters) ([]*entity.Case, int64, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	where := "WHERE 1=1"
	args := []any{}
	idx := 1
	if f.Status != nil && *f.Status != "" {
		where += " AND status = $" + strconv.Itoa(idx)
		args = append(args, *f.Status)
		idx++
	}
	if f.OrderID != nil {
		where += " AND order_id = $" + strconv.Itoa(idx)
		args = append(args, *f.OrderID)
		idx++
	}
	var total int64
	countSQL := `SELECT COUNT(*) FROM resolution_cases ` + where
	if err := tx.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count resolution cases: %w", err)
	}
	listSQL := `SELECT ` + caseColumns + ` FROM resolution_cases ` + where + ` ORDER BY opened_at DESC LIMIT $` + strconv.Itoa(idx) + ` OFFSET $` + strconv.Itoa(idx+1)
	args = append(args, f.Limit, f.Offset)
	rows, err := tx.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list resolution cases: %w", err)
	}
	defer rows.Close()
	// The admin list contract exposes `cases` as a JSON array. A nil slice
	// marshals as null, which breaks consumers before they can render an empty
	// queue, so an empty result must be a non-nil empty slice.
	out := make([]*entity.Case, 0)
	for rows.Next() {
		c, err := scanCase(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	return out, total, rows.Err()
}

func (r *ResolutionCaseRepository) CreateEvent(ctx context.Context, tx db.Tx, e *domainRepo.Event) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO resolution_case_events
			(id, case_id, actor_id, actor_role, event_type, from_status, to_status, metadata, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		e.ID, e.CaseID, e.ActorID, e.ActorRole, e.EventType, e.FromStatus, e.ToStatus, e.Metadata, e.CreatedAt)
	if err != nil {
		return fmt.Errorf("create resolution case event: %w", err)
	}
	return nil
}

func (r *ResolutionCaseRepository) ListEvents(ctx context.Context, tx db.Tx, caseID uuid.UUID) ([]*domainRepo.Event, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, case_id, actor_id, actor_role, event_type, from_status, to_status, metadata, created_at
		FROM resolution_case_events WHERE case_id=$1 ORDER BY created_at ASC`, caseID)
	if err != nil {
		return nil, fmt.Errorf("list resolution case events: %w", err)
	}
	defer rows.Close()
	// Keep the audit trail an array even when a case has no events yet.
	out := make([]*domainRepo.Event, 0)
	for rows.Next() {
		var e domainRepo.Event
		if err := rows.Scan(&e.ID, &e.CaseID, &e.ActorID, &e.ActorRole, &e.EventType, &e.FromStatus, &e.ToStatus, &e.Metadata, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &e)
	}
	return out, rows.Err()
}

// nonNilTextArray makes an absent evidence list persist as an empty PostgreSQL
// array. The columns are NOT NULL; a nil Go slice encodes as SQL NULL and
// violates the constraint even though the column has a default.
func nonNilTextArray(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func isNoRows(err error) bool {
	return err != nil && err.Error() == "no rows in result set"
}
