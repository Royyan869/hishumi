package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/internal/commerce/order/resolution/entity"
	"github.com/hishumi/backend/internal/commerce/order/resolution/repository"
	escrowEntity "github.com/hishumi/backend/internal/core/escrow/entity"
	refundEntity "github.com/hishumi/backend/internal/finance/refund/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/platform/capability"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"
)

// OrderRepository is the order read authority used by resolution.
type OrderRepository interface {
	GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*orderEntity.Order, error)
	GetForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*orderEntity.Order, error)
}

// EscrowReader reads the canonical escrow row.
type EscrowReader interface {
	GetEscrowForOrder(ctx context.Context, tx db.Tx, orderID uuid.UUID) (*escrowEntity.Escrow, error)
}

// RefundOutcome is the verified settlement state returned by the refund
// executor. Unknown means the gateway could not be consulted; it must not be
// treated as success or failure.
type RefundOutcome string

const (
	RefundSucceeded RefundOutcome = "succeeded"
	RefundPending   RefundOutcome = "pending"
	RefundFailed    RefundOutcome = "failed"
	RefundUnknown   RefundOutcome = "unknown"
)

// RefundExecutionResult is the only settlement evidence the Resolution Case
// authority may use to close or fail a case.
type RefundExecutionResult struct {
	RefundID uuid.UUID
	Outcome  RefundOutcome
}

// RefundExecutor ensures the gateway refund for a final Resolution Case
// decision is executed exactly once and reports the verified outcome.
type RefundExecutor interface {
	EnsureResolutionRefund(ctx context.Context, tx db.Tx, in RefundExecutionInput) (RefundExecutionResult, error)
}
type RefundExecutionInput struct {
	CaseID         uuid.UUID
	OrderID        uuid.UUID
	BuyerID        uuid.UUID
	SellerID       uuid.UUID
	ReviewerID     uuid.UUID
	ProductAmount  int64
	ShippingAmount int64
	PD             int64
	S              int64
	C              int64
	Reason         string
	Description    *string
	IdempotencyKey string
}

// OrderReleaser executes the seller-wins outcome through the canonical order
// completion path (escrow release + ledger).
type OrderReleaser interface {
	CompleteFromResolution(ctx context.Context, tx db.Tx, orderID, adminID uuid.UUID) error
}

// Outbox emits durable canonical envelopes inside the same transaction.
type Outbox interface {
	Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error
}

// ErrDuplicateResolutionCase is returned when a second case is submitted for
// an order that already has one. One order carries exactly one case for its
// entire lifecycle; a case is never reopened or resubmitted.
var ErrDuplicateResolutionCase = errors.New("order already has a resolution case")

// isDuplicateCaseError reports whether err is a one-case-per-order violation:
// either the application pre-check or the database unique constraint
// (ux_resolution_cases_one_per_order) firing under a concurrent race.
// db.IsUniqueViolation matches the interface form; real pgx driver errors
// expose Code as a struct field, so both shapes plus the message text are
// covered without touching the shared helper.
func isDuplicateCaseError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrDuplicateResolutionCase) {
		return true
	}
	if db.IsUniqueViolation(err) {
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return strings.Contains(err.Error(), "duplicate key value violates unique constraint")
}

// Service is the single authority for order problem resolution.
type Service struct {
	db           *db.DB
	repo         repository.Repository
	orderRepo    OrderRepository
	escrow       EscrowReader
	refunds      RefundExecutor
	orderRelease OrderReleaser
	outbox       Outbox
	audit        audit.Port
	log          *zap.Logger
}

func NewService(
	database *db.DB,
	repo repository.Repository,
	orderRepo OrderRepository,
	escrow EscrowReader,
	refunds RefundExecutor,
	orderRelease OrderReleaser,
	outbox Outbox) *Service {
	return &Service{
		db: database, repo: repo, orderRepo: orderRepo, escrow: escrow,
		refunds: refunds, orderRelease: orderRelease, outbox: outbox, log: zap.NewNop(),
	}
}
func (s *Service) SetLogger(l *zap.Logger) {
	if l != nil {
		s.log = l
	}
}

// SetAuditPort wires the canonical AuditPort used for mandatory admin audit
// records written atomically in the same transaction as resolution mutations.
func (s *Service) SetAuditPort(port audit.Port) {
	s.audit = port
}

// CreateInput is the buyer's one-door problem submission. The buyer never
// supplies a refund amount; seller/admin choose one of the canonical types.
type CreateInput struct {
	ReasonCode   entity.ReasonCode
	Description  *string
	EvidenceURLs []string
}

// CreateCase creates the single Resolution Case for an order. One order
// carries exactly one case for its entire lifecycle: the pre-check below is
// the friendly path and the database unique constraint
// (ux_resolution_cases_one_per_order) is the authoritative enforcement, so
// concurrent duplicate submissions converge on a single row.
func (s *Service) CreateCase(ctx context.Context, orderID, buyerID uuid.UUID, in CreateInput) (*entity.Case, error) {
	var result *entity.Case
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		order, err := s.orderRepo.GetForUpdate(ctx, tx, orderID)
		if err != nil {
			return fmt.Errorf("order not found: %w", err)
		}
		if order.BuyerID != buyerID {
			return errors.New("only the buyer can open a resolution case")
		}
		if order.Status != orderEntity.StatusShipped {
			return fmt.Errorf("resolution case requires shipped order, current status: %s", order.Status)
		}
		if !order.HasCanonicalMoneyBase() {
			return errors.New("resolution case requires canonical buyer-funded base")
		}
		if len(in.EvidenceURLs) == 0 {
			return errors.New("resolution case requires at least one evidence media item")
		}
		escrowRow, err := s.escrow.GetEscrowForOrder(ctx, tx, orderID)
		if err != nil {
			return fmt.Errorf("load escrow: %w", err)
		}
		if escrowRow == nil || escrowRow.Status != escrowEntity.EscrowStatusHolding {
			return errors.New("resolution case requires escrow in holding state")
		}
		existing, err := s.repo.GetByOrderID(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if existing != nil {
			return ErrDuplicateResolutionCase
		}
		// RequestedAmount is a historical claim snapshot only. It is NEVER an
		// execution authority; seller/admin choose full vs product-price and
		// the amount is recalculated from this immutable order snapshot.
		requested := order.BuyerFundedBaseAmount.Int64()
		if requested <= 0 {
			return errors.New("order has no canonical buyer-funded base")
		}
		now := time.Now()
		c, err := entity.New(orderID, order.BuyerID, order.SellerID, in.ReasonCode, in.Description, in.EvidenceURLs, requested, now)
		if err != nil {
			return err
		}
		if err := s.repo.Create(ctx, tx, c); err != nil {
			// Concurrent duplicate submissions both pass the pre-check; the
			// unique constraint decides and the loser converges here.
			if isDuplicateCaseError(err) {
				return ErrDuplicateResolutionCase
			}
			return err
		}
		if err := s.recordEvent(ctx, tx, c, &buyerID, "buyer", "resolution.opened", "", string(c.Status), map[string]any{
			"reason_code":  string(c.ReasonCode),
			"direct_admin": c.Status == entity.StatusAdminReview,
		}); err != nil {
			return err
		}
		if err := s.emit(ctx, tx, "resolution.opened", c.ID, map[string]any{
			"case_id": c.ID, "order_id": c.OrderID, "buyer_id": c.BuyerID,
			"seller_id": c.SellerID, "status": string(c.Status),
			"reason_code": string(c.ReasonCode), "direct_admin": c.Status == entity.StatusAdminReview,
		}); err != nil {
			return err
		}
		result = c
		return nil
	})
	return result, err
}

// SellerResponseInput is the seller's one response to a case.
type SellerResponseInput struct {
	Decision     entity.SellerDecision
	RefundType   entity.RefundType
	Notes        *string
	EvidenceURLs []string
}

// SellerRespond records the seller's decision. Canonical business rule:
// acceptance ALWAYS means a Full Refund (a Product-Only acceptance is
// rejected at every layer) and immediately enters financial execution with
// the system-calculated full amount. Rejection requires a reason, escalates
// to admin review, and never executes a refund.
func (s *Service) SellerRespond(ctx context.Context, caseID, sellerID uuid.UUID, in SellerResponseInput) (*entity.Case, error) {
	var result *entity.Case
	var accepted bool
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetByIDForUpdate(ctx, tx, caseID)
		if err != nil {
			return err
		}
		if c == nil {
			return errors.New("resolution case not found")
		}
		if c.SellerID != sellerID {
			return errors.New("only the seller can respond to this case")
		}
		if in.Decision == entity.SellerAccepted && in.RefundType != "" && in.RefundType != entity.RefundTypeFull {
			return errors.New("seller acceptance is always a full refund")
		}
		if in.Decision == entity.SellerRejected && (in.Notes == nil || strings.TrimSpace(*in.Notes) == "") {
			return errors.New("seller rejection requires a reason")
		}
		from := string(c.Status)
		var amount int64
		if in.Decision == entity.SellerAccepted {
			order, err := s.orderRepo.GetByID(ctx, tx, c.OrderID)
			if err != nil {
				return fmt.Errorf("load order: %w", err)
			}
			if order == nil {
				return errors.New("order not found")
			}
			if !order.HasCanonicalMoneyBase() {
				return errors.New("order has no canonical refundable base")
			}
			amount = order.BuyerFundedBaseAmount.Int64()
		}
		if err := c.SellerRespond(in.Decision, entity.RefundTypeFull, amount, in.Notes, in.EvidenceURLs, time.Now()); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, tx, c); err != nil {
			return err
		}
		// The recorded type is the effective outcome: acceptance is always a
		// full refund regardless of what the client sent.
		effectiveType := string(in.RefundType)
		if in.Decision == entity.SellerAccepted {
			effectiveType = string(entity.RefundTypeFull)
		}
		if err := s.recordEvent(ctx, tx, c, &sellerID, "seller", "resolution.seller_"+string(in.Decision), from, string(c.Status), map[string]any{
			"notes_present":  in.Notes != nil,
			"evidence_count": len(in.EvidenceURLs),
			"refund_type":    effectiveType,
			"amount":         amount,
		}); err != nil {
			return err
		}
		if err := s.emit(ctx, tx, "resolution.seller_responded", c.ID, map[string]any{
			"case_id": c.ID, "order_id": c.OrderID, "buyer_id": c.BuyerID,
			"seller_id": c.SellerID, "decision": string(in.Decision),
			"refund_type": effectiveType, "status": string(c.Status), "amount": amount,
		}); err != nil {
			return err
		}
		accepted = in.Decision == entity.SellerAccepted
		result = c
		return nil
	})
	if err != nil {
		return nil, err
	}
	if accepted {
		return s.Execute(ctx, caseID)
	}
	return result, nil
}

// AdminDecisionInput is the admin's final decision. Amount is never supplied
// by the client; the service derives it from the immutable pricing snapshot.
type AdminDecisionInput struct {
	Decision entity.AdminDecision
	Notes    *string
}

// AdminDecide records the final decision and executes the financial outcome.
// requireResolutionCapability enforces finance.resolution.manage on the service
// boundary. The route middleware is the first layer; this is the second: a
// direct service invocation without the capability in ctx is rejected even if
// the caller reached the service through another path.
//
// There is deliberately NO system-caller bypass here. Admin decisions are
// never a system action: internal settlement uses Execute directly (which
// performs no decision), and trusted internal callers never need to mint an
// admin decision. A user request cannot smuggle system authority because no
// user-controlled input is consulted — only the server-resolved Actor in ctx.
func (s *Service) requireResolutionCapability(ctx context.Context) error {
	if !capability.HasCapability(ctx, capability.CapFinanceResolutionManage.String()) {
		return fmt.Errorf("%w: finance.resolution.manage required", auth.ErrUnauthorized)
	}
	return nil
}

func (s *Service) AdminDecide(ctx context.Context, caseID, adminID uuid.UUID, in AdminDecisionInput) (*entity.Case, error) {
	if err := s.requireResolutionCapability(ctx); err != nil {
		return nil, err
	}
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetByIDForUpdate(ctx, tx, caseID)
		if err != nil {
			return err
		}
		if c == nil {
			return errors.New("resolution case not found")
		}
		if c.Status != entity.StatusAdminReview {
			return &entity.ErrAlreadyDecided{Status: c.Status}
		}

		// Read-only order snapshot: the pricing base is immutable after order

		// creation. Do NOT take the order row lock here while holding the case

		// lock — that would invert the canonical ORDER → CASE lock order used by

		// Execute and the gateway ack callback.
		order, err := s.orderRepo.GetByID(ctx, tx, c.OrderID)
		if err != nil {
			return fmt.Errorf("load order: %w", err)
		}
		if order == nil {
			return errors.New("order not found")
		}
		if !order.HasCanonicalMoneyBase() {
			return errors.New("order has no canonical refundable base")
		}
		from := string(c.Status)
		fullAmount := order.BuyerFundedBaseAmount.Int64()
		productAmount := order.DiscountedProductAmount().Int64()
		if err := c.Decide(in.Decision, adminID, in.Notes, fullAmount, productAmount, time.Now()); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, tx, c); err != nil {
			return err
		}
		if err := s.recordEvent(ctx, tx, c, &adminID, "admin", "resolution.admin_decided", from, string(c.Status), map[string]any{
			"decision":      string(in.Decision),
			"amount":        adminAmountOf(c),
			"notes_present": in.Notes != nil,
		}); err != nil {
			return err
		}
		if err := s.emit(ctx, tx, "resolution.admin_decided", c.ID, map[string]any{
			"case_id": c.ID, "order_id": c.OrderID, "buyer_id": c.BuyerID,
			"seller_id": c.SellerID, "decision": string(in.Decision),
			"status": string(c.Status), "amount": adminAmountOf(c),
			"decided_by": reviewerOf(c),
		}); err != nil {
			return err
		}
		if s.audit != nil {
			if err := s.audit.RecordTx(ctx, tx, audit.AdminEntry(adminID, audit.ActionResolutionDecided, audit.TargetTypeResolutionCase, c.ID, map[string]any{
				"decision":      string(in.Decision),
				"amount":        adminAmountOf(c),
				"notes_present": in.Notes != nil,
				"order_id":      c.OrderID.String(),
				"seller_id":     c.SellerID.String(),
			})); err != nil {
				return fmt.Errorf("record resolution decision audit: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Execute(ctx, caseID)
}

// AdminRetrySettlement re-runs settlement for an already-decided case under
// admin authority. It enforces finance.resolution.manage on the service boundary
// and then delegates to Execute, the internal settlement executor shared with
// admin decisions, seller-accepted cases, and gateway-driven flows. Execute
// itself performs no decision — a case without a final decision is rejected
// there — so settlement retries can never mint a new admin decision.
func (s *Service) AdminRetrySettlement(ctx context.Context, caseID uuid.UUID) (*entity.Case, error) {
	if err := s.requireResolutionCapability(ctx); err != nil {
		return nil, err
	}
	return s.Execute(ctx, caseID)
}

// Execute performs the financial execution for a final decision. The decision
// transaction is already committed, so a gateway failure leaves the decision
// intact and the case open for retry.
//
// Execute is the INTERNAL settlement executor: it performs no authorization
// check itself. Admin entry runs through AdminDecide/AdminRetrySettlement
// (capability-gated above); all remaining callers are trusted internal flows
// (seller-accepted settlement, gateway acknowledgment, recovery). It cannot
// mint a decision — a case without a final decision is rejected below.
func (s *Service) Execute(ctx context.Context, caseID uuid.UUID) (*entity.Case, error) {
	var result *entity.Case
	var execErr error
	err := s.db.WithTx(ctx, func(tx db.Tx) error {

		// CANONICAL LOCK ORDER: ORDER → CASE. The gateway acknowledgment path

		// already locks ORDER → REFUND → CASE; taking the case lock first here

		// would create a cycle with a concurrent ack.
		snapshot, err := s.repo.GetByID(ctx, tx, caseID)
		if err != nil {
			return err
		}
		if snapshot == nil {
			return errors.New("resolution case not found")
		}
		if !snapshot.Status.IsDecisionFinal() {
			return errors.New("resolution case has no final decision")
		}
		if snapshot.ClosedAt != nil {
			result = snapshot
			return nil
		}
		order, err := s.orderRepo.GetForUpdate(ctx, tx, snapshot.OrderID)
		if err != nil {
			return fmt.Errorf("load order: %w", err)
		}
		c, err := s.repo.GetByIDForUpdate(ctx, tx, caseID)
		if err != nil {
			return err
		}
		if c == nil {
			return errors.New("resolution case not found")
		}
		if c.OrderID != snapshot.OrderID {
			return errors.New("resolution case order changed during execution")
		}
		if c.ClosedAt != nil {
			result = c
			return nil
		}
		if !c.Status.IsDecisionFinal() {
			return errors.New("resolution case no longer has a final decision")
		}
		switch c.Status {
		case entity.StatusResolvedRefund, entity.StatusResolvedProductRefund:
			if !order.HasCanonicalMoneyBase() {
				return errors.New("order has no canonical refundable base")
			}
			pd := order.DiscountedProductAmount().Int64()
			shipping := order.ShippingTotal.Int64()
			if pd <= 0 {
				return errors.New("order has no canonical product refund amount")
			}
			productAmount := pd
			shippingAmount := int64(0)
			if c.Status == entity.StatusResolvedRefund {
				shippingAmount = shipping
			}
			settlement, ensureErr := s.refunds.EnsureResolutionRefund(ctx, tx, RefundExecutionInput{
				CaseID: c.ID, OrderID: c.OrderID, BuyerID: c.BuyerID, SellerID: c.SellerID,
				ReviewerID:    reviewerOf(c),
				ProductAmount: productAmount, ShippingAmount: shippingAmount, PD: pd, S: shipping,
				C: order.CommissionAmount.Int64(), Reason: string(c.ReasonCode),
				Description:    c.Description,
				IdempotencyKey: fmt.Sprintf("resolution_case_%s", c.ID.String()),
			})
			if ensureErr != nil {
				s.log.Error("resolution refund ensure failed",
					zap.String("case_id", c.ID.String()),
					zap.Error(ensureErr),
				)
				if settlement.RefundID == uuid.Nil {
					execErr = ensureErr
					return ensureErr
				}

				// A result exists: keep the case open and let the outcome below

				// decide. Never close on an unverified/error path.
				settlement.Outcome = RefundUnknown
			}
			if settlement.Outcome == "" {
				return errors.New("resolution refund returned no settlement outcome")
			}
			if c.RefundID == nil && settlement.RefundID != uuid.Nil {
				refundID := settlement.RefundID
				c.RefundID = &refundID
			}
			now := time.Now()
			// ONE attempt identity per execution. The outbox key for settlement
			// state transitions carries this suffix so a later retry is a NEW
			// attempt, while a replay of the same attempt still deduplicates.
			attemptID := uuid.New()
			switch settlement.Outcome {
			case RefundSucceeded:
				c.MarkSettlementSucceeded(now)
				if err := s.repo.Update(ctx, tx, c); err != nil {
					return err
				}
				if err := s.recordEvent(ctx, tx, c, c.DecidedBy, "system", "resolution.settled", "", string(c.Status), map[string]any{"refund_id": settlement.RefundID}); err != nil {
					return err
				}
				if err := s.emit(ctx, tx, "resolution.settled", c.ID, map[string]any{
					"case_id": c.ID, "order_id": c.OrderID, "buyer_id": c.BuyerID,
					"seller_id": c.SellerID, "refund_id": settlement.RefundID,
					"status": string(c.Status), "settlement_status": string(c.SettlementStatus),
					"outcome": "refund",
				}); err != nil {
					return err
				}
			case RefundPending, RefundUnknown:
				c.MarkSettlementPending(&settlement.RefundID, now)
				if err := s.repo.Update(ctx, tx, c); err != nil {
					return err
				}
				if err := s.recordEvent(ctx, tx, c, c.DecidedBy, "system", "resolution.settlement_pending", "", string(c.Status), map[string]any{
					"refund_id": settlement.RefundID,
					"outcome":   string(settlement.Outcome),
				}); err != nil {
					return err
				}
				if err := s.emitAttempt(ctx, tx, "resolution.settlement_pending", c.ID, attemptID, map[string]any{
					"case_id": c.ID, "order_id": c.OrderID, "buyer_id": c.BuyerID,
					"seller_id": c.SellerID, "refund_id": settlement.RefundID,
					"outcome": string(settlement.Outcome), "status": string(c.Status),
					"settlement_status": string(c.SettlementStatus), "attempt_id": attemptID,
				}); err != nil {
					return err
				}
			case RefundFailed:
				c.MarkSettlementFailed(now)
				if err := s.repo.Update(ctx, tx, c); err != nil {
					return err
				}
				if err := s.recordEvent(ctx, tx, c, c.DecidedBy, "system", "resolution.settlement_failed", "", string(c.Status), map[string]any{"refund_id": settlement.RefundID}); err != nil {
					return err
				}
				if err := s.emitAttempt(ctx, tx, "resolution.settlement_failed", c.ID, attemptID, map[string]any{
					"case_id": c.ID, "order_id": c.OrderID, "buyer_id": c.BuyerID,
					"seller_id": c.SellerID, "refund_id": settlement.RefundID,
					"outcome": string(settlement.Outcome), "status": string(c.Status),
					"settlement_status": string(c.SettlementStatus), "attempt_id": attemptID,
					"error": "refund_failed",
				}); err != nil {
					return err
				}
			default:
				return fmt.Errorf("unsupported refund settlement outcome %q", settlement.Outcome)
			}
			result = c
			return nil
		case entity.StatusResolvedRelease:
			// CompleteFromResolution emits the canonical order.completed event,
			// whose notification handler owns the ONE final release message.
			// Do NOT also emit resolution.settled here: that would duplicate the
			// final user notification for the same release.
			if err := s.orderRelease.CompleteFromResolution(ctx, tx, c.OrderID, reviewerOf(c)); err != nil {
				execErr = err
				return err
			}
			now := time.Now()
			c.MarkSettlementSucceeded(now)
			if err := s.repo.Update(ctx, tx, c); err != nil {
				return err
			}
			if err := s.recordEvent(ctx, tx, c, c.DecidedBy, "system", "resolution.settled", "", string(c.Status), map[string]any{"outcome": "release"}); err != nil {
				return err
			}
			result = c
			return nil
		default:
			return errors.New("unsupported resolution outcome")
		}
	})
	if err != nil {
		if execErr != nil {
			if markErr := s.markSettlementFailed(context.Background(), caseID, execErr.Error()); markErr != nil {
				s.log.Error("mark resolution settlement failed", zap.Error(markErr))
				// Do NOT swallow the inability to persist the failure state:
				// the caller must see that the case is still open and that the
				// failure notification/state was not committed.
				return nil, fmt.Errorf("resolution settlement failed and failure state could not be persisted: %w", markErr)
			}

			// The business decision is preserved; return the case with failed

			// settlement rather than pretending the decision failed.
			if c, getErr := s.GetCase(context.Background(), caseID); getErr == nil {
				return c, nil
			}
		}
		return nil, err
	}
	return result, nil
}
func (s *Service) markSettlementFailed(ctx context.Context, caseID uuid.UUID, reason string) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetByIDForUpdate(ctx, tx, caseID)
		if err != nil || c == nil {
			return err
		}
		if c.ClosedAt != nil {
			return nil
		}
		attemptID := uuid.New()
		c.MarkSettlementFailed(time.Now())
		if err := s.repo.Update(ctx, tx, c); err != nil {
			return err
		}
		if err := s.recordEvent(ctx, tx, c, nil, "system", "resolution.settlement_failed", "", string(c.Status), map[string]any{"error": reason}); err != nil {
			return err
		}
		payload := map[string]any{
			"case_id": c.ID, "order_id": c.OrderID, "buyer_id": c.BuyerID,
			"seller_id": c.SellerID, "error": reason, "status": string(c.Status),
			"settlement_status": string(c.SettlementStatus), "attempt_id": attemptID,
		}
		if c.RefundID != nil {
			payload["refund_id"] = *c.RefundID
		}
		return s.emitAttempt(ctx, tx, "resolution.settlement_failed", c.ID, attemptID, payload)
	})
}

// activeCaseForUpdate resolves the active case for an order and then locks the
// case row. The ack path already holds the ORDER lock, preserving the canonical
// ORDER → CASE lock order used by Execute.
func (s *Service) activeCaseForUpdate(ctx context.Context, tx db.Tx, orderID uuid.UUID) (*entity.Case, error) {
	c, err := s.repo.GetActiveByOrderID(ctx, tx, orderID)
	if err != nil || c == nil {
		return c, err
	}
	return s.repo.GetByIDForUpdate(ctx, tx, c.ID)
}

// MarkSettlementSucceeded is the gateway-ack callback that closes a refund case.
func (s *Service) MarkSettlementSucceeded(ctx context.Context, tx db.Tx, orderID, refundID uuid.UUID) error {
	c, err := s.activeCaseForUpdate(ctx, tx, orderID)
	if err != nil || c == nil {
		return err
	}
	if c.RefundID != nil && *c.RefundID != refundID {
		return nil
	}
	if c.RefundID == nil && refundID != uuid.Nil {
		id := refundID
		c.RefundID = &id
	}
	if c.Status != entity.StatusResolvedRefund && c.Status != entity.StatusResolvedProductRefund {
		return nil
	}
	alreadySettled := c.SettlementStatus == entity.SettlementSucceeded && c.ClosedAt != nil
	c.MarkSettlementSucceeded(time.Now())
	if alreadySettled {

		// Already verified; keep the callback idempotent and do not duplicate

		// the settlement event.
		return nil
	}
	if err := s.repo.Update(ctx, tx, c); err != nil {
		return err
	}
	if err := s.recordEvent(ctx, tx, c, nil, "system", "resolution.settled", "", string(c.Status), map[string]any{"refund_id": refundID}); err != nil {
		return err
	}
	return s.emit(ctx, tx, "resolution.settled", c.ID, map[string]any{
		"case_id": c.ID, "order_id": c.OrderID, "buyer_id": c.BuyerID,
		"seller_id": c.SellerID, "refund_id": refundID,
		"status": string(c.Status), "settlement_status": string(c.SettlementStatus),
		"outcome": "refund",
	})
}

// MarkSettlementFailed is the gateway-ack failure callback.
func (s *Service) MarkSettlementFailed(ctx context.Context, tx db.Tx, orderID, refundID uuid.UUID, reason string) error {
	c, err := s.activeCaseForUpdate(ctx, tx, orderID)
	if err != nil || c == nil {
		return err
	}
	if c.RefundID != nil && *c.RefundID != refundID {
		return nil
	}
	if c.RefundID == nil && refundID != uuid.Nil {
		id := refundID
		c.RefundID = &id
	}
	if c.Status != entity.StatusResolvedRefund && c.Status != entity.StatusResolvedProductRefund {
		return nil
	}
	if c.ClosedAt != nil {
		return nil
	}
	if c.SettlementStatus == entity.SettlementSucceeded {
		return nil
	}
	attemptID := uuid.New()
	c.MarkSettlementFailed(time.Now())
	if err := s.repo.Update(ctx, tx, c); err != nil {
		return err
	}
	if err := s.recordEvent(ctx, tx, c, nil, "system", "resolution.settlement_failed", "", string(c.Status), map[string]any{
		"refund_id": refundID, "error": reason,
	}); err != nil {
		return err
	}
	return s.emitAttempt(ctx, tx, "resolution.settlement_failed", c.ID, attemptID, map[string]any{
		"case_id": c.ID, "order_id": c.OrderID, "buyer_id": c.BuyerID,
		"seller_id": c.SellerID, "refund_id": refundID, "error": reason,
		"status": string(c.Status), "settlement_status": string(c.SettlementStatus),
		"attempt_id": attemptID,
	})
}

// EscalateTimeoutCases moves all expired seller windows to admin review.
func (s *Service) EscalateTimeoutCases(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		limit = 50
	}
	var ids []uuid.UUID
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		ids, err = s.repo.FindSellerTimeouts(ctx, tx, limit)
		return err
	}); err != nil {
		return 0, err
	}
	processed := 0
	for _, id := range ids {
		if err := s.db.WithTx(ctx, func(tx db.Tx) error {
			c, err := s.repo.GetByIDForUpdate(ctx, tx, id)
			if err != nil || c == nil {
				return err
			}
			if c.Status != entity.StatusAwaitingSeller || c.ClosedAt != nil {
				return nil
			}
			if c.SellerResponseDeadline == nil || time.Now().Before(*c.SellerResponseDeadline) {
				return nil
			}
			from := string(c.Status)
			if err := c.EscalateToAdmin(time.Now()); err != nil {
				return err
			}
			if err := s.repo.Update(ctx, tx, c); err != nil {
				return err
			}
			if err := s.recordEvent(ctx, tx, c, nil, "system", "resolution.seller_timeout", from, string(c.Status), map[string]any{}); err != nil {
				return err
			}
			return s.emit(ctx, tx, "resolution.admin_review", c.ID, map[string]any{
				"case_id": c.ID, "order_id": c.OrderID, "buyer_id": c.BuyerID,
				"seller_id": c.SellerID, "status": string(c.Status), "reason": "seller_timeout",
			})
		}); err != nil {
			s.log.Error("escalate resolution timeout case", zap.String("case_id", id.String()), zap.Error(err))
			continue
		}
		processed++
	}
	return processed, nil
}

// GetCase returns a case by ID.
func (s *Service) GetCase(ctx context.Context, caseID uuid.UUID) (*entity.Case, error) {
	var out *entity.Case
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetByID(ctx, tx, caseID)
		out = c
		return err
	})
	return out, err
}

// GetCaseByOrder returns the latest case for an order.
func (s *Service) GetCaseByOrder(ctx context.Context, orderID uuid.UUID) (*entity.Case, error) {
	var out *entity.Case
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetByOrderID(ctx, tx, orderID)
		out = c
		return err
	})
	return out, err
}

// GetCaseByOrderTx returns the latest case inside the caller's transaction.
func (s *Service) GetCaseByOrderTx(ctx context.Context, tx db.Tx, orderID uuid.UUID) (*entity.Case, error) {
	return s.repo.GetByOrderID(ctx, tx, orderID)
}

// HasActiveCase is the order/escrow guard.
func (s *Service) HasActiveCase(ctx context.Context, tx db.Tx, orderID uuid.UUID) (bool, error) {
	return s.repo.HasActiveCase(ctx, tx, orderID)
}

// List returns admin cases.
func (s *Service) List(ctx context.Context, f repository.ListFilters) ([]*entity.Case, int64, error) {
	var cases []*entity.Case
	var total int64
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		cases, total, err = s.repo.List(ctx, tx, f)
		return err
	})
	return cases, total, err
}

// ListEvents returns the audit trail.
func (s *Service) ListEvents(ctx context.Context, caseID uuid.UUID) ([]*repository.Event, error) {
	var events []*repository.Event
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		events, err = s.repo.ListEvents(ctx, tx, caseID)
		return err
	})
	return events, err
}

// CreateAdminCase lets system/moderation open an admin-review case for a
// shipped order with shipment evidence. It is not a buyer intake.
func (s *Service) CreateAdminCase(ctx context.Context, orderID uuid.UUID, actorID uuid.UUID, reason entity.ReasonCode, description *string) (*entity.Case, error) {
	var result *entity.Case
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		order, err := s.orderRepo.GetForUpdate(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if order.Status != orderEntity.StatusShipped {
			return fmt.Errorf("admin resolution case requires shipped order")
		}
		existing, err := s.repo.GetByOrderID(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if existing != nil {
			// One case per order, ever — including system-opened cases. Silent
			// no-op preserves the existing CreateAdminCase contract.
			return nil
		}
		now := time.Now()
		c, err := entity.New(orderID, order.BuyerID, order.SellerID, reason, description, nil, order.BuyerFundedBaseAmount.Int64(), now)
		if err != nil {
			return err
		}
		c.Status = entity.StatusAdminReview
		c.SellerResponseDeadline = nil
		if err := s.repo.Create(ctx, tx, c); err != nil {
			return err
		}
		if err := s.recordEvent(ctx, tx, c, &actorID, "system", "resolution.opened_admin", "", string(c.Status), map[string]any{"reason_code": string(reason)}); err != nil {
			return err
		}
		if err := s.emit(ctx, tx, "resolution.admin_review", c.ID, map[string]any{
			"case_id": c.ID, "order_id": c.OrderID, "buyer_id": c.BuyerID,
			"seller_id": c.SellerID, "status": string(c.Status), "reason": "system",
			"actor_id": actorID, "reason_code": string(reason),
		}); err != nil {
			return err
		}
		result = c
		return nil
	})
	return result, err
}
func (s *Service) recordEvent(ctx context.Context, tx db.Tx, c *entity.Case, actorID *uuid.UUID, role, eventType string, from, to string, metadata map[string]any) error {
	meta, _ := json.Marshal(metadata)
	if meta == nil {
		meta = []byte("{}")
	}
	return s.repo.CreateEvent(ctx, tx, &repository.Event{
		ID: uuid.New(), CaseID: c.ID, ActorID: actorID, ActorRole: role,
		EventType: eventType, FromStatus: strPtr(from), ToStatus: strPtr(to),
		Metadata: meta, CreatedAt: time.Now(),
	})
}
func (s *Service) emit(ctx context.Context, tx db.Tx, eventType string, caseID uuid.UUID, payload map[string]any) error {
	if s.outbox == nil {
		return nil
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return s.outbox.Append(ctx, tx, outboxpkg.NewEnvelope(eventType, caseID, b))
}

// emitAttempt writes a repeatable per-case transition (settlement attempt).
// The suffix is part of the outbox idempotency key, so two distinct attempts
// both reach consumers while a replay of the same attempt is deduplicated.
func (s *Service) emitAttempt(ctx context.Context, tx db.Tx, eventType string, caseID, attemptID uuid.UUID, payload map[string]any) error {
	if s.outbox == nil {
		return nil
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return s.outbox.Append(ctx, tx, outboxpkg.NewEnvelopeWithSuffix(eventType, caseID, b, attemptID.String()))
}

// adminAmountOf is the audit/notification amount for an admin decision. It is
// never used as execution authority; Execute derives the amount from the
// immutable order pricing snapshot and the case status.
func adminAmountOf(c *entity.Case) int64 {
	if c.AdminDecisionAmount != nil {
		return *c.AdminDecisionAmount
	}
	return 0
}
func reviewerOf(c *entity.Case) uuid.UUID {
	if c.DecidedBy != nil {
		return *c.DecidedBy
	}
	return uuid.Nil
}
func strPtr(s string) *string { return &s }

// MapToRefundReason maps the canonical case taxonomy onto the financial refund
// metadata enum. The case reason remains the business authority.
func MapToRefundReason(reason entity.ReasonCode) refundEntity.RefundReason {
	switch reason {
	case entity.ReasonItemNotReceived:
		return refundEntity.RefundReasonItemNotReceived
	case entity.ReasonItemNotAsDescribed:
		return refundEntity.RefundReasonItemNotAsDescribed
	case entity.ReasonItemDamaged:
		return refundEntity.RefundReasonItemDamaged
	case entity.ReasonDefectiveItem:
		return refundEntity.RefundReasonDefectiveItem
	case entity.ReasonWrongItem:
		return refundEntity.RefundReasonWrongItem
	case entity.ReasonDeliveryDelay:
		return refundEntity.RefundReasonDeliveryDelay
	default:
		return refundEntity.RefundReasonOther
	}
}
