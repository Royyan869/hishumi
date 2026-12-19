package worker

import (
	"context"
	"encoding/json"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"strings"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	"github.com/hishumi/backend/internal/finance/infrastructure/repository"
	ledgerintf "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"go.uber.org/zap"
)

// webhookOutboxEmitter is a minimal interface for emitting outbox events.
// Defined locally so tests can inject a spy without importing the full
// outbox infrastructure package.
type webhookOutboxEmitter interface {
	Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error
}

// WebhookStatus represents the status reported by the gateway in a webhook callback.
type WebhookStatus string

const (
	WebhookStatusSuccess  WebhookStatus = "SUCCESS"  // Payout completed successfully
	WebhookStatusPending  WebhookStatus = "PENDING"  // Payout is pending/settling
	WebhookStatusQueued   WebhookStatus = "QUEUED"   // Created at provider, awaiting approval
	WebhookStatusApproved WebhookStatus = "APPROVED" // Released by provider approver
	WebhookStatusFailed   WebhookStatus = "FAILED"   // Payout failed
	WebhookStatusRejected WebhookStatus = "REJECTED" // Payout rejected by approver/bank
	WebhookStatusUnknown  WebhookStatus = "UNKNOWN"  // Unknown status (log and ignore)
)

// WebhookCallback represents a callback from the payment gateway.
type WebhookCallback struct {
	// ExternalReferenceID is our reference (sent during submission)
	ExternalReferenceID string

	// GatewayReferenceID is the provider-assigned reference (Iris reference_no).
	// Iris notifications carry this value instead of our external reference.
	GatewayReferenceID string

	// Status is the final status from the gateway
	Status WebhookStatus

	// Message is an optional message from the gateway
	Message string

	// Timestamp is when the gateway processed this (Unix)
	Timestamp int64

	// RawPayload is the full callback for audit purposes
	RawPayload string
}

// WebhookHandler handles payment gateway webhook callbacks.
//
// SAFETY GUARDS:
// - Idempotent: duplicate callbacks are handled safely
// - State validation: only allows valid state transitions
// - Final state protection: cannot override already-settled statuses
// - Audit logging: all callbacks are logged
// - FINALITY: Completes ledger movement atomically on settlement
// - OUTBOX: Emits withdrawal.completed event on gateway success (same tx)
type WebhookHandler struct {
	withdrawRepo *repository.WithdrawRepository
	ledgerRepo   *repository.LedgerRepository
	outboxRepo   webhookOutboxEmitter // optional; nil-safe
	log          *zap.Logger
}

// NewWebhookHandler creates a new webhook handler.
// ledgerRepo is required for finality accounting - completing ledger movement on settlement.
// outboxRepo is optional (nil-safe); when provided, gateway-settled withdrawals emit
// a withdrawal.completed outbox event in the same DB transaction.
func NewWebhookHandler(
	withdrawRepo *repository.WithdrawRepository,
	ledgerRepo *repository.LedgerRepository,
	outboxRepo webhookOutboxEmitter,
	log *zap.Logger,
) *WebhookHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &WebhookHandler{
		withdrawRepo: withdrawRepo,
		ledgerRepo:   ledgerRepo,
		outboxRepo:   outboxRepo,
		log:          log,
	}
}

// HandleCallback processes a webhook callback from the payment gateway.
//
// Returns:
// - nil: callback was processed successfully
// - ErrDuplicateCallback: callback was a duplicate (not an error, idempotent)
// - ErrInvalidStateTransition: callback would cause invalid state transition
// - ErrWithdrawalNotFound: withdrawal not found
// - error: other processing error
func (h *WebhookHandler) HandleCallback(ctx context.Context, tx db.Tx, callback WebhookCallback) error {
	// Iris sends reference_no; the internal/sandbox contract sends
	// external_reference_id. Resolve whichever identifier is present.
	var withdrawal *repository.Withdrawal
	var err error
	switch {
	case callback.ExternalReferenceID != "":
		withdrawal, err = h.withdrawRepo.GetByExternalReference(ctx, tx, callback.ExternalReferenceID)
		if err != nil {
			return fmt.Errorf("find withdrawal by external reference: %w", err)
		}
	case callback.GatewayReferenceID != "":
		withdrawal, err = h.withdrawRepo.GetByGatewayReferenceNo(ctx, tx, callback.GatewayReferenceID)
		if err != nil {
			return fmt.Errorf("find withdrawal by gateway reference: %w", err)
		}
	default:
		return fmt.Errorf("callback has neither external_reference_id nor gateway reference")
	}

	h.log.Info("Processing webhook callback",
		zap.String("withdrawal_id", withdrawal.ID.String()),
		zap.String("external_ref", callback.ExternalReferenceID),
		zap.String("current_status", string(withdrawal.Status)),
		zap.String("callback_status", string(callback.Status)),
		zap.String("gateway_ref", callback.GatewayReferenceID),
	)

	// Check if withdrawal is already in a final state
	if withdrawal.Status.IsFinal() {
		h.log.Info("Withdrawal already in final state, ignoring callback",
			zap.String("withdrawal_id", withdrawal.ID.String()),
			zap.String("status", string(withdrawal.Status)),
		)
		return ErrDuplicateCallback
	}

	// Process based on callback status
	switch callback.Status {
	case WebhookStatusQueued:
		return h.handleQueuedCallback(ctx, tx, withdrawal, callback)

	case WebhookStatusApproved:
		return h.handleApprovedCallback(ctx, tx, withdrawal, callback)

	case WebhookStatusSuccess:
		return h.handleSuccessCallback(ctx, tx, withdrawal, callback)

	case WebhookStatusPending:
		return h.handlePendingCallback(ctx, tx, withdrawal, callback)

	case WebhookStatusFailed, WebhookStatusRejected:
		return h.handleFailedCallback(ctx, tx, withdrawal, callback)

	default:
		h.log.Warn("Unknown webhook status, ignoring",
			zap.String("status", string(callback.Status)),
			zap.String("withdrawal_id", withdrawal.ID.String()),
		)
		return nil
	}
}

// handleQueuedCallback processes a provider QUeued notification. A payout is
// created at the provider but not released by an approver yet.
//
// It also resolves SUBMISSION_UNCERTAIN when the create response was lost but
// the provider later sends a queued notification containing reference_no.
func (h *WebhookHandler) handleQueuedCallback(
	ctx context.Context,
	tx db.Tx,
	withdrawal *repository.Withdrawal,
	callback WebhookCallback,
) error {
	if callback.GatewayReferenceID == "" {
		return fmt.Errorf("queued callback missing provider reference")
	}

	switch withdrawal.Status {
	case repository.WithdrawalStatusAwaitingApproval:
		return ErrDuplicateCallback
	case repository.WithdrawalStatusSubmitted, repository.WithdrawalStatusSettling:
		// Late/stale notification after release; do not downgrade.
		return ErrDuplicateCallback
	case repository.WithdrawalStatusProcessing, repository.WithdrawalStatusSubmissionUncertain:
		rows, err := h.withdrawRepo.MarkAwaitingApproval(
			ctx, tx, withdrawal.ID, callback.GatewayReferenceID, callback.RawPayload,
		)
		if err != nil {
			return fmt.Errorf("mark awaiting approval: %w", err)
		}
		if rows == 0 {
			return ErrDuplicateCallback
		}
		h.log.Info("Withdrawal marked AWAITING_APPROVAL via provider notification",
			zap.String("withdrawal_id", withdrawal.ID.String()),
			zap.String("gateway_ref", callback.GatewayReferenceID),
		)
		return nil
	default:
		return &InvalidStateTransitionError{
			From: string(withdrawal.Status),
			To:   string(repository.WithdrawalStatusAwaitingApproval),
		}
	}
}

// handleApprovedCallback processes a provider APPROVED notification. It proves
// the payout was released, but does NOT prove the money left the bank.
func (h *WebhookHandler) handleApprovedCallback(
	ctx context.Context,
	tx db.Tx,
	withdrawal *repository.Withdrawal,
	callback WebhookCallback,
) error {
	if callback.GatewayReferenceID == "" {
		return fmt.Errorf("approved callback missing provider reference")
	}

	switch withdrawal.Status {
	case repository.WithdrawalStatusSubmitted, repository.WithdrawalStatusSettling:
		return ErrDuplicateCallback
	case repository.WithdrawalStatusAwaitingApproval, repository.WithdrawalStatusSubmissionUncertain:
		rows, err := h.withdrawRepo.MarkApprovedAtProvider(
			ctx, tx, withdrawal.ID, callback.GatewayReferenceID, callback.RawPayload,
		)
		if err != nil {
			return fmt.Errorf("mark approved at provider: %w", err)
		}
		if rows == 0 {
			return ErrDuplicateCallback
		}
		h.log.Info("Withdrawal marked SUBMITTED via provider approval",
			zap.String("withdrawal_id", withdrawal.ID.String()),
			zap.String("gateway_ref", callback.GatewayReferenceID),
		)
		return nil
	default:
		return &InvalidStateTransitionError{
			From: string(withdrawal.Status),
			To:   string(repository.WithdrawalStatusSubmitted),
		}
	}
}

// handleSuccessCallback processes a SUCCESS webhook.
// Transitions: SUBMITTED/SETTLING -> SETTLED
//
// WITHDRAWAL CONSISTENCY FIX:
// This method completes the ledger movement atomically with status update.
// Funds are moved from WITHDRAWAL_COMMITTED (where approved withdrawals sit)
// to PLATFORM_BANK to reflect the actual outflow.
//
// FINALITY ACCOUNTING:
// When a payout is truly settled by the gateway, funds must move from
// WITHDRAWAL_COMMITTED to PLATFORM_BANK to reflect the actual outflow.
//
// Ledger movement:
// - DR WITHDRAWAL_COMMITTED (decrease committed balance)
// - CR PLATFORM_BANK (increase bank outflow - funds left the system)
//
// This is idempotent - if the ledger transaction already exists, it will be
// skipped due to the unique idempotency key constraint.
func (h *WebhookHandler) handleSuccessCallback(
	ctx context.Context,
	tx db.Tx,
	withdrawal *repository.Withdrawal,
	callback WebhookCallback,
) error {
	// Validate state transition
	currentStatus := withdrawal.Status
	if currentStatus != repository.WithdrawalStatusSubmitted &&
		currentStatus != repository.WithdrawalStatusSettling &&
		currentStatus != repository.WithdrawalStatusSubmissionUncertain &&
		currentStatus != repository.WithdrawalStatusAwaitingApproval {
		h.log.Warn("Invalid state for success callback",
			zap.String("withdrawal_id", withdrawal.ID.String()),
			zap.String("current_status", string(currentStatus)),
		)
		return &InvalidStateTransitionError{
			From: string(currentStatus),
			To:   string(repository.WithdrawalStatusSettled),
		}
	}

	// CRITICAL: Complete ledger movement BEFORE marking settled
	// This ensures accounting truth is updated atomically with status
	//
	// MONEY MODEL (PASS_18H, owner-confirmed): net_payout = amount - feeAmount.
	// The fee is deducted FROM the reserved amount, never added on top of it.
	//
	// Movement: DR WITHDRAWAL_COMMITTED (full amount), CR PLATFORM_BANK (net
	// payout) / CR PLATFORM_REVENUE (fee).
	//
	// CANONICAL FEE VALIDATION (S-2-R1, Q1–Q3): the persisted fee snapshot
	// must satisfy the owner policy before ANY journal is built. money.Sub
	// alone cannot enforce this — it only guards int64 overflow and would
	// silently produce a negative net for fee >= amount.
	legs, netPayoutMoneyAmount, err := finance.BuildWithdrawalSettlementLegs(withdrawal.Amount, withdrawal.FeeAmount)
	if err != nil {
		// GATEWAY-SUCCESS / INVALID-FEE BLOCK (S-2-R1 §8): the provider
		// confirmed the money moved, so NONE of the normal outcomes apply:
		//   - no settlement journal (it would be economically invalid),
		//   - no refund to the seller (the funds already left),
		//   - no FAILED transition (the payout did not fail),
		//   - no resubmission (the payout already happened),
		//   - no silent swallow (the event must stay durable).
		// Persist the gateway evidence on the row without changing status
		// or economics, and return the typed fee error so the HTTP layer
		// acknowledges (200) instead of retry-storming (500) and the
		// reconciliation loop parks the row instead of error-looping. The
		// row stays non-final: stuck-payout monitoring and admin tools keep
		// surfacing it for operator review. Replays are safe: the evidence
		// write is marker-gated and no ledger entry is ever posted.
		if !strings.Contains(withdrawal.FailureReason, finance.SettlementBlockedMarker) {
			reason := fmt.Sprintf("%s: gateway confirmed SUCCESS for withdrawal %s but fee snapshot is invalid (amount=%d fee=%d): %s — operator review required, settlement blocked",
				finance.SettlementBlockedMarker, withdrawal.ID.String(), withdrawal.Amount, withdrawal.FeeAmount, err.Error())
			if _, recErr := h.withdrawRepo.RecordSettlementBlocked(ctx, tx, withdrawal.ID, callback.RawPayload, reason); recErr != nil {
				return fmt.Errorf("record settlement-blocked evidence: %w", recErr)
			}
		}
		h.log.Error("Withdrawal settlement blocked: gateway SUCCESS with invalid fee snapshot",
			zap.String("withdrawal_id", withdrawal.ID.String()),
			zap.Int64("amount", withdrawal.Amount),
			zap.Int64("fee_amount", withdrawal.FeeAmount),
			zap.Error(err),
		)
		return fmt.Errorf("withdrawal %s: gateway SUCCESS cannot be settled: %w", withdrawal.ID.String(), err)
	}
	netPayoutMoney := money.New(netPayoutMoneyAmount)
	idempotencyKey := fmt.Sprintf("withdraw_settle_%s", withdrawal.ID.String())

	// Get system account IDs, resolved per canonical leg.
	// WITHDRAWAL_COMMITTED is where approved withdrawals sit
	legAccount := make(map[string]uuid.UUID, len(legs))
	for _, leg := range legs {
		if _, ok := legAccount[leg.AccountType]; ok {
			continue
		}
		id, err := h.ledgerRepo.GetSystemAccountID(ctx, tx, leg.AccountType)
		if err != nil {
			return fmt.Errorf("get %s account: %w", leg.AccountType, err)
		}
		legAccount[leg.AccountType] = id
	}

	// CANONICAL SIGN: WC (liab) DR decreases, PB (asset) CR decreases, PR (rev) CR increases.
	// WC committed decreases (fulfilled), PB cash leaves, PR fee revenue increases.
	// The legs are the single canonical journal from
	// finance.BuildWithdrawalSettlementLegs — identical by construction to the
	// manual FinanceService.RecordWithdrawalComplete journal.
	entries := make([]ledgerintf.Entry, 0, len(legs))
	for _, leg := range legs {
		entries = append(entries, ledgerintf.Entry{
			AccountID: legAccount[leg.AccountType],
			Amount:    money.New(leg.Amount),
		})
	}

	_, _, err = h.ledgerRepo.CreateTransaction(
		ctx,
		tx,
		idempotencyKey,
		"WITHDRAWAL_SETTLE",
		withdrawal.ID,
		nil, // orderID
		nil, // paymentID
		entries,
	)
	if err != nil {
		return fmt.Errorf("complete settlement ledger movement: %w", err)
	}

	h.log.Info("Settlement ledger movement completed",
		zap.String("withdrawal_id", withdrawal.ID.String()),
		zap.Int64("amount", withdrawal.Amount),
		zap.Int64("fee_amount", withdrawal.FeeAmount),
		zap.Int64("net_payout", netPayoutMoney.Int64()),
		zap.String("idempotency_key", idempotencyKey),
	)

	// Mark as settled AFTER ledger movement succeeds
	err = h.withdrawRepo.MarkSettled(ctx, tx, withdrawal.ID, callback.RawPayload)
	if err != nil {
		return fmt.Errorf("mark settled: %w", err)
	}

	h.log.Info("Withdrawal marked as settled via webhook with completed ledger movement",
		zap.String("withdrawal_id", withdrawal.ID.String()),
	)

	// OUTBOX ATOMIC — emit withdrawal.completed in the same transaction.
	// The existing notification handler (withdrawal.completed) is already registered
	// in SetupNotificationHandlers. Using the same event name means the seller
	// receives a push notification for gateway-settled payouts, closing the P0
	// visibility gap where manual completion notified but gateway path did not.
	// source=gateway_webhook distinguishes this emission from the manual path.
	// InsertEvent failure rolls back the entire transaction.
	if h.outboxRepo != nil {
		payload := map[string]interface{}{
			"withdrawal_id": withdrawal.ID.String(),
			"seller_id":     withdrawal.SellerID.String(),
			"amount":        withdrawal.Amount,
			"fee_amount":    withdrawal.FeeAmount,
			"status":        string(repository.WithdrawalStatusSettled),
			"source":        "gateway_webhook",
		}
		payloadBytes, marshalErr := json.Marshal(payload)
		if marshalErr != nil {
			return fmt.Errorf("marshal withdrawal.completed payload: %w", marshalErr)
		}
		if err := h.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("withdrawal.completed", withdrawal.ID, payloadBytes)); err != nil {
			return fmt.Errorf("outbox withdrawal.completed: %w", err)
		}
	}

	return nil
}

// handlePendingCallback processes a PENDING webhook.
// Transitions: SUBMITTED -> SETTLING
// No-op if already SETTLING
func (h *WebhookHandler) handlePendingCallback(
	ctx context.Context,
	tx db.Tx,
	withdrawal *repository.Withdrawal,
	callback WebhookCallback,
) error {
	currentStatus := withdrawal.Status

	// If already SETTLING, this is a duplicate pending callback
	if currentStatus == repository.WithdrawalStatusSettling {
		h.log.Debug("Already in SETTLING state, ignoring pending callback",
			zap.String("withdrawal_id", withdrawal.ID.String()),
		)
		return ErrDuplicateCallback
	}

	// Can transition from SUBMITTED, or from SUBMISSION_UNCERTAIN when a
	// pending callback is the first authoritative evidence that a payout exists.
	if currentStatus != repository.WithdrawalStatusSubmitted &&
		currentStatus != repository.WithdrawalStatusSubmissionUncertain &&
		currentStatus != repository.WithdrawalStatusAwaitingApproval {
		h.log.Warn("Invalid state for pending callback",
			zap.String("withdrawal_id", withdrawal.ID.String()),
			zap.String("current_status", string(currentStatus)),
		)
		return &InvalidStateTransitionError{
			From: string(currentStatus),
			To:   string(repository.WithdrawalStatusSettling),
		}
	}

	// Transition to SETTLING
	err := h.withdrawRepo.MarkSettling(ctx, tx, withdrawal.ID, callback.RawPayload)
	if err != nil {
		return fmt.Errorf("mark settling: %w", err)
	}

	h.log.Info("Withdrawal marked as settling via webhook",
		zap.String("withdrawal_id", withdrawal.ID.String()),
	)

	return nil
}

// handleFailedCallback processes a FAILED/REJECTED webhook.
// Transitions: SUBMITTED/SETTLING -> FAILED_FINAL
//
// WITHDRAWAL CONSISTENCY FIX:
// When a payout fails permanently (e.g., bank rejection), funds MUST be returned
// to the seller's payable account to prevent accounting ambiguity.
//
// FINALITY ACCOUNTING FOR FAILED PAYOUTS:
// Funds are returned from WITHDRAWAL_COMMITTED (where approved withdrawals sit)
// to the seller's SELLER_PAYABLE account.
//
// Ledger movement for failed payout:
// - DR WITHDRAWAL_COMMITTED (decrease committed)
// - CR user's SELLER_PAYABLE (return funds to seller)
//
// This is idempotent - if the ledger transaction already exists, it will be
// skipped due to the unique idempotency key constraint.
func (h *WebhookHandler) handleFailedCallback(
	ctx context.Context,
	tx db.Tx,
	withdrawal *repository.Withdrawal,
	callback WebhookCallback,
) error {
	currentStatus := withdrawal.Status

	// Can fail from SUBMITTED or SETTLING, or from SUBMISSION_UNCERTAIN when the
	// gateway callback is the authoritative confirmation that the payout failed.
	if currentStatus != repository.WithdrawalStatusSubmitted &&
		currentStatus != repository.WithdrawalStatusSettling &&
		currentStatus != repository.WithdrawalStatusSubmissionUncertain &&
		currentStatus != repository.WithdrawalStatusAwaitingApproval {
		h.log.Warn("Invalid state for failed callback",
			zap.String("withdrawal_id", withdrawal.ID.String()),
			zap.String("current_status", string(currentStatus)),
		)
		return &InvalidStateTransitionError{
			From: string(currentStatus),
			To:   string(repository.WithdrawalStatusFailedFinal),
		}
	}

	// CRITICAL: Return funds to seller BEFORE marking as failed
	// This prevents accounting ambiguity where funds are stuck in WITHDRAWAL_COMMITTED
	// but the withdrawal is marked as FAILED_FINAL
	//
	// MONEY MODEL (PASS_18H): the full reserved `amount` (not amount+fee) is
	// what was committed and is what returns to SELLER_PAYABLE on failure —
	// the fee is only ever split off at successful settlement.
	amountMoney := money.New(withdrawal.Amount)
	idempotencyKey := fmt.Sprintf(gatewayRestoreKeyFmt, withdrawal.ID.String())

	// Get system account IDs
	// WITHDRAWAL_COMMITTED is where approved withdrawals sit
	withdrawalCommittedID, err := h.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountWithdrawalCommitted)
	if err != nil {
		return fmt.Errorf("get withdrawal committed account: %w", err)
	}

	// Get seller's payable account - funds are returned to the seller
	sellerPayableID, err := h.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountSellerPayable, withdrawal.SellerID)
	if err != nil {
		return fmt.Errorf("get seller payable account: %w", err)
	}

	// CANONICAL SIGN: WC (liab) DR decreases, SP (liab) CR increases.
	// WC committed decreases (failed payout), SP seller payable increases (funds returned).
	entries := []ledgerintf.Entry{
		{AccountID: withdrawalCommittedID, Amount: amountMoney}, // DR: committed decreases
		{AccountID: sellerPayableID, Amount: amountMoney.Neg()}, // CR: seller payable increases
	}

	_, _, err = h.ledgerRepo.CreateTransaction(
		ctx,
		tx,
		idempotencyKey,
		"WITHDRAWAL_FAIL_RETURN",
		withdrawal.ID,
		nil, // orderID
		nil, // paymentID
		entries,
	)
	if err != nil {
		return fmt.Errorf("return funds to seller: %w", err)
	}

	h.log.Info("Failed payout funds returned to seller",
		zap.String("withdrawal_id", withdrawal.ID.String()),
		zap.String("seller_id", withdrawal.SellerID.String()),
		zap.Int64("amount", withdrawal.Amount),
		zap.Int64("fee_amount", withdrawal.FeeAmount),
		zap.String("idempotency_key", idempotencyKey),
	)

	// Mark as failed (final - gateway failures are not retryable from callback flow)
	reason := callback.Message
	if reason == "" {
		reason = "Gateway reported failure via webhook"
	}

	err = h.withdrawRepo.MarkFailed(ctx, tx, withdrawal.ID, repository.WithdrawalStatusFailedFinal, reason, callback.RawPayload)
	if err != nil {
		return fmt.Errorf("mark failed: %w", err)
	}

	// OUTBOX ATOMIC - emit withdrawal.failed in the same transaction so the
	// seller receives a failure notification with the terminal payout state.
	if h.outboxRepo != nil {
		payload := map[string]interface{}{
			"withdrawal_id": withdrawal.ID.String(),
			"seller_id":     withdrawal.SellerID.String(),
			"amount":        withdrawal.Amount,
			"fee_amount":    withdrawal.FeeAmount,
			"status":        string(repository.WithdrawalStatusFailedFinal),
			"source":        "gateway_webhook",
			"reason":        reason,
		}
		payloadBytes, marshalErr := json.Marshal(payload)
		if marshalErr != nil {
			return fmt.Errorf("marshal withdrawal.failed payload: %w", marshalErr)
		}
		if err := h.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope("withdrawal.failed", withdrawal.ID, payloadBytes)); err != nil {
			return fmt.Errorf("outbox withdrawal.failed: %w", err)
		}
	}

	h.log.Info("Withdrawal marked as failed via webhook with funds returned",
		zap.String("withdrawal_id", withdrawal.ID.String()),
		zap.String("reason", reason),
	)

	return nil
}

// Error definitions
var (
	// ErrDuplicateCallback is returned when a duplicate callback is received (idempotent)
	ErrDuplicateCallback = fmt.Errorf("duplicate callback ignored")

	// ErrWithdrawalNotFound is returned when withdrawal cannot be found
	ErrWithdrawalNotFound = fmt.Errorf("withdrawal not found")
)

// InvalidStateTransitionError represents an invalid state transition attempt.
type InvalidStateTransitionError struct {
	From string
	To   string
}

func (e *InvalidStateTransitionError) Error() string {
	return fmt.Sprintf("invalid state transition: %s -> %s", e.From, e.To)
}

func (e *InvalidStateTransitionError) Is(target error) bool {
	_, ok := target.(*InvalidStateTransitionError)
	return ok
}
