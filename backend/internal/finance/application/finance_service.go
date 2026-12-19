// âš ï¸ FINANCIAL RULE:
// All money operations MUST go through the finance ledger (double-entry).
// Direct balance mutation is forbidden.
//
// âš ï¸ Finance domain is NOT financial authority.
// It is ONLY for billing ledger and reporting.
package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	ledgerrepoimpl "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"go.uber.org/zap"
)

// FinanceService is the SINGLE ENTRY POINT for all ledger operations.
//
// ============================================================================
// FINANCIAL AUTHORITY RESTORATION
// ============================================================================
// After LOCKDOWN phase, only finance domain may access ledger.
// All other domains MUST route their financial operations through this service.
//
// ARCHITECTURAL RULE:
// - FinanceService owns ALL ledger operations
// - No other domain may call ledgerRepo.CreateTransaction() directly
// - All money flows: DOMAIN â†’ FinanceService â†’ Ledger
//
// Financial operations handled:
// - Escrow creation (payment settlement)
// - Escrow release to seller (order completion)
// - Refunds to buyer
// - Billing revenue recording
// - Seller earnings queries
// ============================================================================
type FinanceService struct {
	db           *db.DB
	ledgerRepo   ledgerepo.LedgerRepository
	withdrawRepo *ledgerrepoimpl.WithdrawRepository
	// earningsHistoryRepo is deliberately a separate read interface so ledger
	// test doubles that never exercise seller history keep their existing shape.
	earningsHistoryRepo ledgerepo.SellerEarningsHistoryRepository
	logger              *zap.Logger
}

// NewFinanceService creates a new FinanceService.
func NewFinanceService() *FinanceService {
	return &FinanceService{
		ledgerRepo:          ledgerrepoimpl.NewLedgerRepository(),
		withdrawRepo:        ledgerrepoimpl.NewWithdrawRepository(),
		earningsHistoryRepo: ledgerrepoimpl.NewLedgerRepository(),
		logger:              zap.NewNop(),
	}
}

// SetLogger wires a structured logger for finance observability events.
// Optional: callers that omit it get a no-op logger and lose only the
// structured-log surface (correctness is unchanged).
func (s *FinanceService) SetLogger(logger *zap.Logger) {
	if logger != nil {
		s.logger = logger
	}
}

// postLedger posts one canonical ledger transaction and maps the repository
// result to the caller's error contract. It is the single FinanceService
// choke point for ledger writes: replay returns nil (the authoritative row
// already exists), divergent payload returns the typed
// *ledgerepo.IdempotencyConflictError unchanged so errors.As keeps working
// for every caller, and a conflict is logged once with key + reference
// context (no amounts — investigation starts from the stored row).
func (s *FinanceService) postLedger(
	ctx context.Context,
	tx db.Tx,
	op string,
	idempotencyKey, referenceType string,
	referenceID uuid.UUID,
	orderID, paymentID *uuid.UUID,
	entries []ledgerepo.Entry,
) error {
	_, _, err := s.ledgerRepo.CreateTransaction(ctx, tx, idempotencyKey, referenceType, referenceID, orderID, paymentID, entries)
	if err != nil {
		var conflict *ledgerepo.IdempotencyConflictError
		if errors.As(err, &conflict) {
			s.logger.Warn("finance_ledger_idempotency_conflict",
				zap.String("op", op),
				zap.String("idempotency_key", conflict.IdempotencyKey),
				zap.String("reference_type", conflict.ReferenceType),
				zap.String("reference_id", conflict.ReferenceID.String()),
				zap.Strings("differing_fields", conflict.DifferingFields),
			)
		}
		return err
	}
	return nil
}

// ============================================================================
// SELLER EARNINGS QUERY
// ============================================================================

// SellerEarningsSnapshot is the canonical seller-earnings read model.
//
// LifetimeEarnings is ledger-derived: release credits
// (order_release, partial_refund_release) minus SELLER_PAYABLE refund_reversal
// debits. SELLER EARNINGS FINALITY — CANONICAL BUSINESS RULE (Owner decision,
// final; see backend/internal/commerce/order/README.md): released earnings are
// FINAL, so no post-release refund_reversal debit may be created; the debit
// classification below only covers historical rows. TotalWithdrawn is the
// gross amount of completed/settled withdrawals; it is a payout-lifecycle
// metric, not earnings.
type SellerEarningsSnapshot struct {
	LifetimeEarnings int64
	AvailableBalance int64
	TotalWithdrawn   int64
}

// GetSellerEarningsSnapshot is the SINGLE finance-application read authority
// for seller earnings.
//
// Called by: SellerHandler.GetEarnings()
//
// The ledger remains the financial authority. Missing SELLER_PAYABLE accounts
// return a zero snapshot; database errors are propagated unchanged.
func (s *FinanceService) GetSellerEarningsSnapshot(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
) (*SellerEarningsSnapshot, error) {
	if sellerID == uuid.Nil {
		return nil, fmt.Errorf("GetSellerEarningsSnapshot: seller_id required")
	}
	if s.withdrawRepo == nil {
		return nil, fmt.Errorf("GetSellerEarningsSnapshot: withdrawal reader not configured")
	}

	lifetimeEarnings, availableBalance, err := s.ledgerRepo.GetSellerEarningsLedger(ctx, tx, sellerID)
	if err != nil {
		return nil, fmt.Errorf("get seller earnings: %w", err)
	}

	totalWithdrawn, err := s.withdrawRepo.GetWithdrawnTotal(ctx, tx, sellerID)
	if err != nil {
		return nil, fmt.Errorf("get seller withdrawn total: %w", err)
	}

	return &SellerEarningsSnapshot{
		LifetimeEarnings: lifetimeEarnings,
		AvailableBalance: availableBalance,
		TotalWithdrawn:   totalWithdrawn,
	}, nil
}

// ============================================================================
// ORDER RELEASE - GATEWAY-FUNDED ESCROW
// ============================================================================

// RecordOrderRelease books the finance ledger transaction for a gateway-funded
// escrow release. This is the canonical money mutation when an order moves from
// "paid + holding" to "completed + released".
//
// Caller responsibilities:
//   - escrow row already locked FOR UPDATE and validated (status=holding)
//     by EscrowService.ReleaseGatewayEscrow
//   - all amounts are Rupiah integers (PASS_18H canonical unit, no cents/sen);
//     sellerNet + commission MUST equal gross
//   - tx is the same DB transaction used to update escrow.status / order.status
//
// Ledger movements (Σ entries = 0 invariant, class-aware):
//   - GATEWAY_CLEARING balance -= gross   (Amount = +gross, DR decreases liability)
//   - SELLER_PAYABLE[seller]   += sellerNet (Amount = -sellerNet, CR increases liability)
//   - PLATFORM_REVENUE         += commission (Amount = -commission, CR increases revenue)
//
// Buyer accounts and any wallet.* balances are NOT touched. Seller's
// withdrawable surface is financial_accounts[SELLER_PAYABLE], not wallet.
//
// IDEMPOTENCY: idempotency_key = "order_release_<order_id>". Repeat calls
// (worker retry, admin retry, race with auto-complete) are no-ops at the
// ledger layer regardless of whether the caller's outer guard fired.
func (s *FinanceService) RecordOrderRelease(
	ctx context.Context,
	tx db.Tx,
	orderID uuid.UUID,
	sellerID uuid.UUID,
	gross int64,
	commission int64,
	sellerNet int64,
) error {
	if gross < 0 || commission < 0 || sellerNet < 0 {
		return fmt.Errorf("RecordOrderRelease: amounts must be non-negative (gross=%d commission=%d sellerNet=%d)", gross, commission, sellerNet)
	}
	if sellerNet+commission != gross {
		return fmt.Errorf("RecordOrderRelease: sellerNet (%d) + commission (%d) must equal gross (%d)", sellerNet, commission, gross)
	}

	gatewayClearingID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, ledgerepo.AccountGatewayClearing)
	if err != nil {
		return fmt.Errorf("get gateway clearing account: %w", err)
	}
	platformRevenueID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, ledgerepo.AccountPlatformRevenue)
	if err != nil {
		return fmt.Errorf("get platform revenue account: %w", err)
	}
	sellerPayableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, ledgerepo.AccountSellerPayable, sellerID)
	if err != nil {
		return fmt.Errorf("get/create seller payable account: %w", err)
	}

	// Canonical sign (ledger_repository.go:176 class-aware):
	// Asset/Expense: new = old + Amount (DR increases)
	// Liability/Revenue: new = old - Amount (CR increases)
	// GATEWAY_CLEARING (liab) DR decreases, SELLER_PAYABLE (liab) CR increases, PLATFORM_REVENUE (rev) CR increases.
	entries := []ledgerepo.Entry{
		{AccountID: gatewayClearingID, Amount: money.New(gross)},       // DR: liability decreases (clearing drains)
		{AccountID: sellerPayableID, Amount: money.New(-sellerNet)},    // CR: liability increases (seller owed)
		{AccountID: platformRevenueID, Amount: money.New(-commission)}, // CR: revenue increases (platform earns)
	}

	idempotencyKey := fmt.Sprintf("order_release_%s", orderID.String())
	if err := s.postLedger(ctx, tx, "RecordOrderRelease",
		idempotencyKey, "order_release", orderID, &orderID, nil, entries,
	); err != nil {
		return fmt.Errorf("record order release ledger: %w", err)
	}

	return nil
}

// ============================================================================
// SUBSCRIPTION REVENUE
// ============================================================================

// RecordSubscriptionRevenue creates ledger entries for seller subscription payments.
//
// Called by: SubscriptionPaymentService.ProcessSuccessfulPayment()
//
// Subscription principal (A) goes to platform revenue immediately.
// Payment-method fee (F) is recorded separately via RecordSubscriptionPaymentFeeRevenue.
// These are upfront payments with no escrow holding.
//
// Subscription payments do NOT flow through RecordGatewayPaymentSettlement.
// See RecordBillingServiceRevenue for rationale.
//
// Ledger entries (Σ entries = 0, class-aware):
// - PLATFORM_REVENUE += amount (Amount = -amount, CR increases revenue)
// - BANK_SETTLEMENT  -= amount (Amount = +amount, DR decreases liability)
//
// IDEMPOTENCY (PMF02-A1): idempotency_key = "seller_subscription_payment_<payment_id>".
//
// The immutable payment snapshot is the canonical settlement operation identity,
// so one settled subscription payment books exactly one principal revenue
// transaction, regardless of which activation entry point delivers it (webhook,
// webhook replay repair, seller sync, reconciliation worker, admin recovery).
// Caller-supplied event identifiers are deliberately NOT key inputs: synthetic
// per-seller or per-admin recovery identifiers would otherwise collide across
// distinct payments and silently suppress a later payment's principal revenue.
func (s *FinanceService) RecordSubscriptionRevenue(
	ctx context.Context,
	tx db.Tx,
	paymentID uuid.UUID,
	amount int64,
) error {
	// Get system account IDs
	platformRevenueID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, ledgerepo.AccountPlatformRevenue)
	if err != nil {
		return fmt.Errorf("get platform revenue account: %w", err)
	}

	bankSettlementID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, ledgerepo.AccountBankSettlement)
	if err != nil {
		return fmt.Errorf("get bank settlement account: %w", err)
	}

	// Build idempotency key
	idempotencyKey := fmt.Sprintf("seller_subscription_payment_%s", paymentID.String())

	// Class-aware: PLATFORM_REVENUE (rev) CR increases => Amount -amount; BANK_SETTLEMENT (liab) DR decreases => Amount +amount
	entries := []ledgerepo.Entry{
		{AccountID: platformRevenueID, Amount: money.New(-amount)}, // CR: revenue increases
		{AccountID: bankSettlementID, Amount: money.New(amount)},   // DR: reserve decreases
	}

	if err := s.postLedger(ctx, tx, "RecordSubscriptionRevenue", idempotencyKey, "seller_subscription_payment", paymentID, nil, nil, entries); err != nil {
		return fmt.Errorf("create subscription revenue transaction: %w", err)
	}

	return nil
}

// RecordSubscriptionPaymentFeeRevenue realizes the payment-method fee
// for a seller subscription payment as platform revenue (PMF-02).
//
// Context: Subscription payments do NOT flow through GATEWAY_CLEARING.
// The full gateway gross goes to BANK_SETTLEMENT. RecordSubscriptionRevenue
// credits PLATFORM_REVENUE with the principal (A) only. This method carves
// the fee (F) from BANK_SETTLEMENT into PLATFORM_REVENUE.
//
// Ledger movements (Σ entries = 0 invariant, canonical class-aware sign):
//   - BANK_SETTLEMENT   balance -= fee (entry amount = +fee, DR decreases liability)
//   - PLATFORM_REVENUE  balance += fee (entry amount = -fee, CR increases revenue)
//
// A zero fee is a no-op, not an error.
//
// IDEMPOTENCY: idempotency_key = "subscription_fee_revenue_<payment_id>". Safe to
// call on webhook replay — ledgerRepo.CreateTransaction no-ops on duplicate.
func (s *FinanceService) RecordSubscriptionPaymentFeeRevenue(
	ctx context.Context,
	tx db.Tx,
	paymentID uuid.UUID,
	subID uuid.UUID,
	buyerPaymentFee int64,
) error {
	if paymentID == uuid.Nil {
		return fmt.Errorf("RecordSubscriptionPaymentFeeRevenue: payment_id required")
	}
	if subID == uuid.Nil {
		return fmt.Errorf("RecordSubscriptionPaymentFeeRevenue: subscription_id required")
	}
	if buyerPaymentFee < 0 {
		return fmt.Errorf("RecordSubscriptionPaymentFeeRevenue: fee must not be negative (got %d)", buyerPaymentFee)
	}
	if buyerPaymentFee == 0 {
		return nil
	}

	bankSettlementID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountBankSettlement)
	if err != nil {
		return fmt.Errorf("get bank settlement account: %w", err)
	}
	platformRevenueID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountPlatformRevenue)
	if err != nil {
		return fmt.Errorf("get platform revenue account: %w", err)
	}

	idempotencyKey := fmt.Sprintf("subscription_fee_revenue_%s", paymentID.String())

	// CANONICAL SIGN (ledger_repository.go balance formula): BANK_SETTLEMENT
	// (liability) DR decreases => Amount +fee; PLATFORM_REVENUE (revenue)
	// CR increases => Amount -fee. Same direction as the principal booking in
	// RecordSubscriptionRevenue and as the sibling fee paths
	// (RecordBuyerPaymentFeeRevenue / RecordBillingPaymentFeeRevenue), so the
	// fee ADDS to platform revenue instead of cancelling it.
	entries := []ledgerepo.Entry{
		{AccountID: bankSettlementID, Amount: money.New(buyerPaymentFee)},   // DR: reserve decreases by fee
		{AccountID: platformRevenueID, Amount: money.New(-buyerPaymentFee)}, // CR: revenue increases
	}

	if err := s.postLedger(ctx, tx, "RecordSubscriptionPaymentFeeRevenue", idempotencyKey, "subscription_fee_revenue", paymentID, &subID, &paymentID, entries); err != nil {
		return fmt.Errorf("record subscription fee revenue ledger: %w", err)
	}

	s.logger.Info("finance_subscription_fee_revenue_recorded",
		zap.String("payment_id", paymentID.String()),
		zap.String("subscription_id", subID.String()),
		zap.Int64("fee", buyerPaymentFee),
		zap.String("idempotency_key", idempotencyKey),
	)
	return nil
}

// ============================================================================
// PAYMENT SETTLEMENT FUNDING (TASK 39E)
// ============================================================================

// RecordGatewayPaymentSettlement books the canonical double-entry that funds
// GATEWAY_CLEARING when an external gateway (Midtrans) confirms a payment
// settlement. This is the missing inflow side that pairs with
// RecordOrderRelease's outflow at order completion.
//
// Caller responsibilities:
//   - payment row already locked / status transitioned via
//     PaymentSettlementService.SettlePaymentByID in the SAME db.Tx
//   - escrow row not yet created (this MUST run before
//     EscrowService.CreateEscrowFromGatewaySettlement)
//   - gross is the payment.GrossAmount as a Rupiah integer (>=0), HiShumi's
//     canonical money unit (PASS_18H) — no cents/sen subunit
//   - providerTransactionID is the gateway-issued transaction id (Midtrans
//     `transaction_id` from the webhook notification â€” used for idempotency)
//
// Ledger movements (Î£ entries = 0 invariant):
//   - GATEWAY_CLEARING balance += gross   (entry amount = +gross, debit)
//   - BANK_SETTLEMENT  balance -= gross   (entry amount = -gross, credit)
//
// BANK_SETTLEMENT was seeded with a large reserve float at bootstrap so its
// post-credit balance stays non-negative. No wallet balances are touched;
// no buyer/seller financial_accounts rows are touched.
//
// IDEMPOTENCY:
//   - idempotency_key = "payment_settlement_<provider_transaction_id>"
//   - Duplicate webhook for the same gateway transaction â†’ ledger CreateTransaction
//     no-ops (returns nil) and we emit finance_payment_settlement_duplicate_ignored.
//   - Replay safety: the upstream "bulletproof guard" in payment_webhook.go
//     also prevents re-entry once payment.status moved off pending; this method
//     is the second line of defense at the ledger layer.
func (s *FinanceService) RecordGatewayPaymentSettlement(
	ctx context.Context,
	tx db.Tx,
	paymentID uuid.UUID,
	orderID uuid.UUID,
	providerTransactionID string,
	gross int64,
) error {
	if paymentID == uuid.Nil {
		return fmt.Errorf("RecordGatewayPaymentSettlement: payment_id required")
	}
	if orderID == uuid.Nil {
		return fmt.Errorf("RecordGatewayPaymentSettlement: order_id required")
	}
	if providerTransactionID == "" {
		return fmt.Errorf("RecordGatewayPaymentSettlement: provider_transaction_id required")
	}
	if gross <= 0 {
		return fmt.Errorf("RecordGatewayPaymentSettlement: gross must be positive (got %d)", gross)
	}

	// Use canonical uppercase account-type strings (the same values the
	// system_account_bootstrap inserts into financial_accounts.account_type).
	gatewayClearingID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountGatewayClearing)
	if err != nil {
		return fmt.Errorf("get gateway clearing account: %w", err)
	}
	bankSettlementID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountBankSettlement)
	if err != nil {
		return fmt.Errorf("get bank settlement account: %w", err)
	}

	idempotencyKey := fmt.Sprintf("payment_settlement_%s", providerTransactionID)

	// Pre-check for duplicate so we can emit the right structured log.
	// Functionally optional â€” CreateTransaction is itself idempotent â€” but
	// distinguishes the two observability cases the task spec requires.
	alreadyRecorded, err := s.ledgerRepo.CountTransactionsByEntityID(ctx, tx, paymentID)
	if err != nil {
		return fmt.Errorf("ledger duplicate-check failed: %w", err)
	}

	// CANONICAL SIGN: GATEWAY_CLEARING (liability) CR increases (obligation grows at capture),
	// BANK_SETTLEMENT (liability) DR decreases (reserve consumed).
	entries := []ledgerepo.Entry{
		{AccountID: gatewayClearingID, Amount: money.New(-gross)}, // CR: liability increases (clearing obligation)
		{AccountID: bankSettlementID, Amount: money.New(gross)},   // DR: liability decreases (reserve consumed)
	}

	if err := s.postLedger(ctx, tx, "RecordGatewayPaymentSettlement",
		idempotencyKey, "payment_settlement", paymentID, &orderID, &paymentID, entries,
	); err != nil {
		return fmt.Errorf("record gateway payment settlement ledger: %w", err)
	}

	// CountTransactionsByEntityID returned a count for THIS payment_id used as
	// the reference_id. If a settlement row already existed before this call,
	// CreateTransaction was a no-op and we treat this as a duplicate.
	if alreadyRecorded > 0 {
		s.logger.Info("finance_payment_settlement_duplicate_ignored",
			zap.String("payment_id", paymentID.String()),
			zap.String("order_id", orderID.String()),
			zap.String("provider_transaction_id", providerTransactionID),
			zap.Int64("gross_amount", gross),
			zap.String("idempotency_key", idempotencyKey),
		)
		return nil
	}

	s.logger.Info("finance_payment_settlement_recorded",
		zap.String("payment_id", paymentID.String()),
		zap.String("order_id", orderID.String()),
		zap.String("provider_transaction_id", providerTransactionID),
		zap.Int64("gross_amount", gross),
		zap.String("idempotency_key", idempotencyKey),
	)
	return nil
}

// RecordBuyerPaymentFeeRevenue realizes the buyer payment method fee
// (PASS_18V) as platform revenue at the moment the gateway payment settles.
//
// Context: RecordGatewayPaymentSettlement funds GATEWAY_CLEARING with the
// FULL gross amount (seller-side escrow + buyer payment fee), but only the
// escrow-equivalent portion is ever drained back out later, at release
// (ReleaseGatewayEscrowToSeller/RecordOrderRelease) or refund. Without this
// step the buyer fee portion would sit in GATEWAY_CLEARING forever —
// unaccounted, and never recognized as revenue.
//
// This call MUST run in the same tx as RecordGatewayPaymentSettlement, for
// every order payment, immediately after it. The buyer payment fee is
// non-refundable platform revenue regardless of what later happens to the
// order (refund/resolution/completion) — see PASS_18V report for the explicit
// refund-policy rationale — so recognizing it at settlement (rather than at
// order release, like commission) is correct: it is earned the moment the
// buyer successfully pays via the chosen method, not when the order ships.
//
// Ledger movements (Σ entries = 0 invariant):
//   - GATEWAY_CLEARING balance -= buyerPaymentFee (entry amount = +fee, DR decreases liability)
//   - PLATFORM_REVENUE  balance += buyerPaymentFee (entry amount = -fee, CR increases revenue)
//
// A zero fee (e.g. a hypothetical free method) is a no-op, not an error.
//
// IDEMPOTENCY: idempotency_key = "payment_fee_revenue_<payment_id>". Safe to
// call on webhook replay — ledgerRepo.CreateTransaction no-ops on duplicate.
func (s *FinanceService) RecordBuyerPaymentFeeRevenue(
	ctx context.Context,
	tx db.Tx,
	paymentID uuid.UUID,
	orderID uuid.UUID,
	buyerPaymentFee int64,
) error {
	if paymentID == uuid.Nil {
		return fmt.Errorf("RecordBuyerPaymentFeeRevenue: payment_id required")
	}
	if orderID == uuid.Nil {
		return fmt.Errorf("RecordBuyerPaymentFeeRevenue: order_id required")
	}
	if buyerPaymentFee < 0 {
		return fmt.Errorf("RecordBuyerPaymentFeeRevenue: buyer payment fee must not be negative (got %d)", buyerPaymentFee)
	}
	if buyerPaymentFee == 0 {
		return nil
	}

	gatewayClearingID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountGatewayClearing)
	if err != nil {
		return fmt.Errorf("get gateway clearing account: %w", err)
	}
	platformRevenueID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountPlatformRevenue)
	if err != nil {
		return fmt.Errorf("get platform revenue account: %w", err)
	}

	idempotencyKey := fmt.Sprintf("payment_fee_revenue_%s", paymentID.String())

	// CANONICAL SIGN: GATEWAY_CLEARING (liability) DR decreases (fee carved from clearing),
	// PLATFORM_REVENUE (revenue) CR increases.
	entries := []ledgerepo.Entry{
		{AccountID: gatewayClearingID, Amount: money.New(buyerPaymentFee)},  // DR: liability decreases (fee carved)
		{AccountID: platformRevenueID, Amount: money.New(-buyerPaymentFee)}, // CR: revenue increases
	}

	if err := s.postLedger(ctx, tx, "RecordBuyerPaymentFeeRevenue",
		idempotencyKey, "payment_fee_revenue", paymentID, &orderID, &paymentID, entries,
	); err != nil {
		return fmt.Errorf("record buyer payment fee revenue ledger: %w", err)
	}

	s.logger.Info("finance_buyer_payment_fee_revenue_recorded",
		zap.String("payment_id", paymentID.String()),
		zap.String("order_id", orderID.String()),
		zap.Int64("buyer_payment_fee", buyerPaymentFee),
		zap.String("idempotency_key", idempotencyKey),
	)
	return nil
}

// RecordBillingPaymentFeeRevenue realizes the buyer payment method fee
// for a billing (Promotion contract funding) payment as platform revenue.
//
// Context: Unlike order payments, billing payments do NOT flow through
// GATEWAY_CLEARING. The full gateway gross goes to BANK_SETTLEMENT, and the
// billing principal is booked by the billing funding path. This method carves
// the fee (F) from BANK_SETTLEMENT into PLATFORM_REVENUE; the fee is never
// Promotion revenue and never part of the contract allocation.
//
// Ledger movements (Σ entries = 0 invariant):
//   - BANK_SETTLEMENT   balance -= buyerPaymentFee (entry amount = +fee, DR decreases liability)
//   - PLATFORM_REVENUE  balance += buyerPaymentFee (entry amount = -fee, CR increases revenue)
//
// A zero fee is a no-op, not an error.
//
// IDEMPOTENCY: idempotency_key = "billing_fee_revenue_<payment_id>". Safe to
// call on webhook replay — ledgerRepo.CreateTransaction no-ops on duplicate.
//
// CALLER: the billing funding settlement path, in the same tx as MarkPaid.
func (s *FinanceService) RecordBillingPaymentFeeRevenue(
	ctx context.Context,
	tx db.Tx,
	paymentID uuid.UUID,
	billingID uuid.UUID,
	buyerPaymentFee int64,
) error {
	if paymentID == uuid.Nil {
		return fmt.Errorf("RecordBillingPaymentFeeRevenue: payment_id required")
	}
	if billingID == uuid.Nil {
		return fmt.Errorf("RecordBillingPaymentFeeRevenue: billing_id required")
	}
	if buyerPaymentFee < 0 {
		return fmt.Errorf("RecordBillingPaymentFeeRevenue: buyer payment fee must not be negative (got %d)", buyerPaymentFee)
	}
	if buyerPaymentFee == 0 {
		return nil
	}

	bankSettlementID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountBankSettlement)
	if err != nil {
		return fmt.Errorf("get bank settlement account: %w", err)
	}
	platformRevenueID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountPlatformRevenue)
	if err != nil {
		return fmt.Errorf("get platform revenue account: %w", err)
	}

	idempotencyKey := fmt.Sprintf("billing_fee_revenue_%s", paymentID.String())

	// CANONICAL SIGN: BANK_SETTLEMENT (liability) DR decreases, PLATFORM_REVENUE (revenue) CR increases.
	entries := []ledgerepo.Entry{
		{AccountID: bankSettlementID, Amount: money.New(buyerPaymentFee)},   // DR: reserve decreases by fee
		{AccountID: platformRevenueID, Amount: money.New(-buyerPaymentFee)}, // CR: revenue increases
	}

	if err := s.postLedger(ctx, tx, "RecordBillingPaymentFeeRevenue",
		idempotencyKey, "billing_fee_revenue", paymentID, &billingID, &paymentID, entries,
	); err != nil {
		return fmt.Errorf("record billing payment fee revenue ledger: %w", err)
	}

	s.logger.Info("finance_billing_payment_fee_revenue_recorded",
		zap.String("payment_id", paymentID.String()),
		zap.String("billing_id", billingID.String()),
		zap.Int64("buyer_payment_fee", buyerPaymentFee),
		zap.String("idempotency_key", idempotencyKey),
	)
	return nil
}

// REFUND REVERSAL â€” PHASE 2B (TASK 41)
// ============================================================================
//
// RecordRefundReversal books the canonical double-entry that reverses a
// settled order on a successful gateway refund webhook (refund.success).
//
// Phase 2B scope: FULL refund only. Two branches:
//
//	BEFORE RELEASE (escrow still in 'holding'):
//	  Money never moved past GATEWAY_CLEARING. Drain it back to BUYER_REFUNDABLE.
//	    DR BUYER_REFUNDABLE[buyer]  +gross
//	    CR GATEWAY_CLEARING         -gross
//	  Seller payable and platform revenue are untouched (they were never
//	  credited at this point).
//
//	AFTER RELEASE with sufficient seller payable — POLICY-PARKED, FORBIDDEN:
//	  SELLER EARNINGS FINALITY (Owner decision, final; see
//	  backend/internal/commerce/order/README.md) forbids any post-release
//	  refund from pulling funds from SELLER_PAYABLE or reversing commission.
//	  Both production entry points (HandleGatewayRefundAck,
//	  reconcileSucceededResolutionRefund) reject post-release
//	  acknowledgements fail-closed, so AfterRelease=true is unreachable by
//	  policy. The branch below is retained as tested ledger mechanics only;
//	  do NOT wire new callers to it and do NOT re-enable it.
//	  Money was already drained from GATEWAY_CLEARING into SELLER_PAYABLE +
//	  PLATFORM_REVENUE at order completion. Reverse those two specifically.
//	    DR BUYER_REFUNDABLE[buyer]    +gross
//	    CR SELLER_PAYABLE[seller]     -sellerNet
//	    CR PLATFORM_REVENUE           -commission
//	  gross = sellerNet + commission. Platform forfeits commission on a full
//	  refund. The CHECK constraint financial_accounts.balance >= 0 is the
//	  fail-closed backstop; a pre-check on SELLER_PAYABLE balance surfaces
//	  insufficient-funds as a typed error before the constraint fires.
//
// BUYER_REFUNDABLE semantics:
//
//	This is an ACCOUNTING / AUDIT account. It is NOT a redeemable wallet
//	balance and the buyer cannot spend from it. The buyer's actual money
//	reversal happens at the payment gateway (Midtrans refunds the original
//	instrument). This ledger entry only records that reversal in our books.
//
// IDEMPOTENCY:
//   - idempotency_key = "refund_reversal_<refund_id>"
//   - Replay (Midtrans webhook retry, manual replay) â†’ CreateTransaction
//     no-ops (returns nil) and we emit finance_refund_reversal_duplicate_ignored.
//
// CALLER RESPONSIBILITIES:
//   - refund row already locked FOR UPDATE
//   - order row already locked FOR UPDATE (caller reads pricing snapshot)
//   - escrow already loaded; AfterRelease=true iff escrow.status='released'.
//     AfterRelease=true is POLICY-FORBIDDEN by SELLER EARNINGS FINALITY
//     (Owner decision, final): production entry points reject post-release
//     acknowledgements before calling, so it must never arrive as true.
//   - sellerNet + commission MUST equal gross
//   - tx is the same DB transaction used by the webhook handler
//
// PHASE 2B INVARIANTS (do NOT cross):
//   - no wallet balance mutation
//   - no escrow status mutation
//   - no order status mutation
//   - legacy seller offset path removed
//   - withdrawal freeze logic untouched
//   - automatic problem-case â†’ refund trigger NOT introduced
//
// DEFERRED (out of scope for Phase 2B):
//   - partial refund
//   - shipping refund split
//
// ErrSellerPayableInsufficient is returned for the after-release branch when
// the seller's payable balance cannot fully fund the refund. Caller should
// NOT mutate refund/escrow/order state when this error is returned.
//
// NOTE: the after-release branch is POLICY-PARKED by SELLER EARNINGS FINALITY
// (Owner decision, final): it is unreachable via production entry points and
// must not gain new callers.
var ErrSellerPayableInsufficient = errors.New("seller payable insufficient for refund reversal")

// RecordRefundReversalInput captures the parameters for booking a refund
// reversal ledger transaction. All amounts are Rupiah integers (PASS_18J) —
// HiShumi's canonical money unit, no cents/sen subunit.
type RecordRefundReversalInput struct {
	RefundID            uuid.UUID
	OrderID             uuid.UUID
	BuyerID             uuid.UUID
	SellerID            uuid.UUID
	RefundAmount        int64
	SellerComponent     int64
	CommissionComponent int64
	OrderGross          int64
	CumulativeRefunded  int64
	RoundingAdjustment  int64
	// AfterRelease marks the parked post-release branch. SELLER EARNINGS
	// FINALITY (Owner decision, final) forbids it: production callers must
	// only ever pass false (entry points reject post-release upstream).
	AfterRelease        bool
}

// RecordRefundReversalSummary describes the outcome of RecordRefundReversal.
type RecordRefundReversalSummary struct {
	// Phase reports which ledger shape was booked. "after_release" is
	// POLICY-PARKED (see SELLER EARNINGS FINALITY note on AfterRelease).
	Phase               string // "before_release" | "after_release"
	Duplicate           bool   // true if this call was a no-op (duplicate webhook)
	RefundAmount        int64
	SellerComponent     int64
	CommissionComponent int64
	CumulativeRefunded  int64
	RoundingAdjustment  int64
	IdempotencyKey      string
}

// RecordRefundReversal â€” see package doc-block above for full semantics.
func (s *FinanceService) RecordRefundReversal(
	ctx context.Context,
	tx db.Tx,
	input RecordRefundReversalInput,
) (*RecordRefundReversalSummary, error) {
	if input.RefundID == uuid.Nil {
		return nil, fmt.Errorf("RecordRefundReversal: refund_id required")
	}
	if input.OrderID == uuid.Nil {
		return nil, fmt.Errorf("RecordRefundReversal: order_id required")
	}
	if input.BuyerID == uuid.Nil {
		return nil, fmt.Errorf("RecordRefundReversal: buyer_id required")
	}
	if input.SellerID == uuid.Nil {
		return nil, fmt.Errorf("RecordRefundReversal: seller_id required")
	}
	if input.RefundAmount <= 0 || input.CommissionComponent < 0 || input.SellerComponent < 0 {
		return nil, fmt.Errorf("RecordRefundReversal: amounts invalid (refund_amount=%d commission_component=%d seller_component=%d)",
			input.RefundAmount, input.CommissionComponent, input.SellerComponent)
	}
	if input.SellerComponent+input.CommissionComponent != input.RefundAmount {
		return nil, fmt.Errorf("RecordRefundReversal: seller_component (%d) + commission_component (%d) must equal refund_amount (%d)",
			input.SellerComponent, input.CommissionComponent, input.RefundAmount)
	}
	if input.OrderGross <= 0 || input.CumulativeRefunded <= 0 || input.CumulativeRefunded > input.OrderGross {
		return nil, fmt.Errorf("RecordRefundReversal: invalid cumulative/order gross (cumulative=%d order_gross=%d)",
			input.CumulativeRefunded, input.OrderGross)
	}

	idempotencyKey := fmt.Sprintf("refund_reversal_%s", input.RefundID.String())
	phase := "before_release"
	if input.AfterRelease {
		phase = "after_release"
	}

	// Pre-check for duplicate so we can emit the right structured log.
	// CreateTransaction is itself idempotent (UNIQUE on idempotency_key),
	// so this is observability-only.
	alreadyRecorded, err := s.ledgerRepo.CountTransactionsByEntityID(ctx, tx, input.RefundID)
	if err != nil {
		return nil, fmt.Errorf("ledger duplicate-check failed: %w", err)
	}

	gatewayClearingID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountGatewayClearing)
	if err != nil {
		return nil, fmt.Errorf("get gateway clearing account: %w", err)
	}
	buyerRefundableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountBuyerRefundable, input.BuyerID)
	if err != nil {
		return nil, fmt.Errorf("get/create buyer refundable account: %w", err)
	}

	var entries []ledgerepo.Entry
	if input.AfterRelease {
		sellerPayableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountSellerPayable, input.SellerID)
		if err != nil {
			return nil, fmt.Errorf("get seller payable account: %w", err)
		}
		platformRevenueID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountPlatformRevenue)
		if err != nil {
			return nil, fmt.Errorf("get platform revenue account: %w", err)
		}

		// Lock seller payable balance and decide branch:
		//   - balance >= sellerNet  â†’ settle the reversal normally
		//   - balance <  sellerNet  â†’ fail closed
		//
		// On replay (alreadyRecorded > 0) the balance has already been net'd
		// down by the prior reversal â€” the original branch decision is still
		// recorded by the existing ledger row, so we don't need to recompute.
		if alreadyRecorded == 0 {
			sellerPayableBal, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, sellerPayableID)
			if err != nil {
				return nil, fmt.Errorf("read seller payable balance: %w", err)
			}
			available := sellerPayableBal.Int64()
			if available >= input.SellerComponent {
				// Phase 2B branch â€” payable fully covers reversal.
				entries = []ledgerepo.Entry{
					// CANONICAL SIGN: BR (liab) CR increases, SP (liab) DR decreases, PR (rev) DR decreases.
					{AccountID: buyerRefundableID, Amount: money.New(-input.RefundAmount)},       // CR: refund liability increases
					{AccountID: sellerPayableID, Amount: money.New(input.SellerComponent)},       // DR: seller payable decreases
					{AccountID: platformRevenueID, Amount: money.New(input.CommissionComponent)}, // DR: revenue reversal
				}
			} else {
				s.logger.Warn("finance_refund_reversal_seller_payable_insufficient",
					zap.String("refund_id", input.RefundID.String()),
					zap.String("order_id", input.OrderID.String()),
					zap.String("seller_id", input.SellerID.String()),
					zap.Int64("seller_payable_balance", available),
					zap.Int64("required_seller_component", input.SellerComponent),
					zap.String("reason", "insufficient_seller_payable"),
				)
				return nil, ErrSellerPayableInsufficient
			}
		} else {
			// Replay path: re-issue the same shape we (might have) written
			// before. CreateTransaction is idempotent on idempotency_key, so
			// the entry list never reaches the DB â€” we just need a balanced
			// shape so the validator does not panic. Use the Phase 2B shape
			// which is balanced regardless of seller payable state.				// CANONICAL SIGN: BR (liab) CR increases, SP (liab) DR decreases, PR (rev) DR decreases.
			entries = []ledgerepo.Entry{
				{AccountID: buyerRefundableID, Amount: money.New(-input.RefundAmount)},
				{AccountID: sellerPayableID, Amount: money.New(input.SellerComponent)},
				{AccountID: platformRevenueID, Amount: money.New(input.CommissionComponent)},
			}
		}
		_ = gatewayClearingID
	} else {
		// CANONICAL SIGN: BR (liab) CR increases, GC (liab) DR decreases.
		entries = []ledgerepo.Entry{
			{AccountID: buyerRefundableID, Amount: money.New(-input.RefundAmount)}, // CR: refund liability increases
			{AccountID: gatewayClearingID, Amount: money.New(input.RefundAmount)},  // DR: clearing obligation decreases
		}
	}

	if err := s.postLedger(ctx, tx, "RecordRefundReversal",
		idempotencyKey, "refund_reversal", input.RefundID, &input.OrderID, nil, entries,
	); err != nil {
		return nil, fmt.Errorf("record refund reversal ledger: %w", err)
	}

	if alreadyRecorded > 0 {
		s.logger.Info("finance_refund_reversal_duplicate_ignored",
			zap.String("refund_id", input.RefundID.String()),
			zap.String("order_id", input.OrderID.String()),
			zap.String("phase", phase),
			zap.Int64("refund_amount", input.RefundAmount),
			zap.String("idempotency_key", idempotencyKey),
		)
		return &RecordRefundReversalSummary{
			Phase:               phase,
			Duplicate:           true,
			RefundAmount:        input.RefundAmount,
			SellerComponent:     input.SellerComponent,
			CommissionComponent: input.CommissionComponent,
			CumulativeRefunded:  input.CumulativeRefunded,
			RoundingAdjustment:  input.RoundingAdjustment,
			IdempotencyKey:      idempotencyKey,
		}, nil
	}

	if input.AfterRelease {
		s.logger.Info("finance_refund_after_release",
			zap.String("refund_id", input.RefundID.String()),
			zap.String("order_id", input.OrderID.String()),
			zap.String("buyer_id", input.BuyerID.String()),
			zap.String("seller_id", input.SellerID.String()),
			zap.Int64("refund_amount", input.RefundAmount),
			zap.Int64("seller_component", input.SellerComponent),
			zap.Int64("commission_component", input.CommissionComponent),
			zap.Int64("cumulative_refunded", input.CumulativeRefunded),
			zap.Int64("order_gross", input.OrderGross),
			zap.Int64("rounding_adjustment", input.RoundingAdjustment),
			zap.String("phase", phase),
			zap.String("idempotency_key", idempotencyKey),
		)
	} else {
		s.logger.Info("finance_refund_before_release",
			zap.String("refund_id", input.RefundID.String()),
			zap.String("order_id", input.OrderID.String()),
			zap.String("buyer_id", input.BuyerID.String()),
			zap.Int64("refund_amount", input.RefundAmount),
			zap.Int64("cumulative_refunded", input.CumulativeRefunded),
			zap.Int64("order_gross", input.OrderGross),
			zap.Int64("rounding_adjustment", input.RoundingAdjustment),
			zap.String("idempotency_key", idempotencyKey),
		)
	}

	s.logger.Info("finance_refund_reversal_recorded",
		zap.String("refund_id", input.RefundID.String()),
		zap.String("order_id", input.OrderID.String()),
		zap.String("phase", phase),
		zap.Int64("refund_amount", input.RefundAmount),
		zap.Int64("seller_component", input.SellerComponent),
		zap.Int64("commission_component", input.CommissionComponent),
		zap.Int64("cumulative_refunded", input.CumulativeRefunded),
		zap.Int64("order_gross", input.OrderGross),
		zap.Int64("rounding_adjustment", input.RoundingAdjustment),
		zap.String("idempotency_key", idempotencyKey),
	)
	return &RecordRefundReversalSummary{
		Phase:               phase,
		Duplicate:           false,
		RefundAmount:        input.RefundAmount,
		SellerComponent:     input.SellerComponent,
		CommissionComponent: input.CommissionComponent,
		CumulativeRefunded:  input.CumulativeRefunded,
		RoundingAdjustment:  input.RoundingAdjustment,
		IdempotencyKey:      idempotencyKey,
	}, nil
}

// ============================================================================
// PARTIAL REFUND REMAINDER RELEASE (H2-A3)
// ============================================================================

// RecordPartialRefundReleaseInput captures the parameters for booking the
// remainder release after a partial (product-only) refund. The remainder is
// the portion of the order gross that was NOT refunded to the buyer â€” this
// amount must flow from GATEWAY_CLEARING to SELLER_PAYABLE + PLATFORM_REVENUE.
type RecordPartialRefundReleaseInput struct {
	RefundID   uuid.UUID
	OrderID    uuid.UUID
	SellerID   uuid.UUID
	Remainder  int64 // orderGross - cumulativeRefunded
	SellerNet  int64 // remainder - commission on remainder
	Commission int64 // proportional commission on remainder
}

// RecordPartialRefundRelease books the remainder release ledger entries after
// a partial refund. This is the seller's shipping fee (minus proportional
// commission) being released from GATEWAY_CLEARING.
//
// Ledger entries:
//   - GATEWAY_CLEARING  -= remainder  (drain remaining clearing balance)
//   - SELLER_PAYABLE    += sellerNet  (seller receives shipping minus commission)
//   - PLATFORM_REVENUE  += commission (platform keeps commission on shipping)
//
// IDEMPOTENCY: idempotency_key = "partial_release_<refund_id>". Replays are
// no-ops at the ledger layer.
//
// PRECONDITION: This must be called AFTER RecordRefundReversal and AFTER the
// escrow flip to RELEASED, in the SAME transaction.
func (s *FinanceService) RecordPartialRefundRelease(
	ctx context.Context,
	tx db.Tx,
	input RecordPartialRefundReleaseInput,
) (bool, error) {
	if input.RefundID == uuid.Nil {
		return false, fmt.Errorf("RecordPartialRefundRelease: refund_id required")
	}
	if input.OrderID == uuid.Nil {
		return false, fmt.Errorf("RecordPartialRefundRelease: order_id required")
	}
	if input.SellerID == uuid.Nil {
		return false, fmt.Errorf("RecordPartialRefundRelease: seller_id required")
	}
	if input.Remainder <= 0 {
		return false, fmt.Errorf("RecordPartialRefundRelease: remainder must be positive, got %d", input.Remainder)
	}
	if input.SellerNet < 0 || input.Commission < 0 {
		return false, fmt.Errorf("RecordPartialRefundRelease: amounts must be non-negative (seller_net=%d commission=%d)", input.SellerNet, input.Commission)
	}
	if input.SellerNet+input.Commission != input.Remainder {
		return false, fmt.Errorf("RecordPartialRefundRelease: seller_net (%d) + commission (%d) must equal remainder (%d)", input.SellerNet, input.Commission, input.Remainder)
	}

	idempotencyKey := fmt.Sprintf("partial_release_%s", input.RefundID.String())

	// Duplicate check (observability only â€” CreateTransaction is itself idempotent).
	alreadyRecorded, err := s.ledgerRepo.CountTransactionsByEntityID(ctx, tx, input.RefundID)
	if err != nil {
		return false, fmt.Errorf("partial release duplicate-check: %w", err)
	}
	// The refund_reversal tx for this refundID was already recorded (count >= 1).
	// The partial_release tx would make it >= 2. We check via idempotency_key
	// at the DB level, but log for observability.

	gatewayClearingID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountGatewayClearing)
	if err != nil {
		return false, fmt.Errorf("partial release: get gateway clearing: %w", err)
	}
	sellerPayableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountSellerPayable, input.SellerID)
	if err != nil {
		return false, fmt.Errorf("partial release: get seller payable: %w", err)
	}
	platformRevenueID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountPlatformRevenue)
	if err != nil {
		return false, fmt.Errorf("partial release: get platform revenue: %w", err)
	}

	// CANONICAL SIGN: GC (liab) DR decreases, SP (liab) CR increases, PR (rev) CR increases.
	entries := []ledgerepo.Entry{
		{AccountID: gatewayClearingID, Amount: money.New(input.Remainder)},   // DR: clearing decreases
		{AccountID: sellerPayableID, Amount: money.New(-input.SellerNet)},    // CR: seller payable increases
		{AccountID: platformRevenueID, Amount: money.New(-input.Commission)}, // CR: revenue increases
	}

	if err := s.postLedger(ctx, tx, "RecordPartialRefundRelease",
		idempotencyKey, "partial_refund_release", input.RefundID, &input.OrderID, nil, entries,
	); err != nil {
		return false, fmt.Errorf("record partial release ledger: %w", err)
	}

	isDuplicate := alreadyRecorded >= 2 // refund_reversal + partial_release already existed
	s.logger.Info("finance_partial_refund_release_recorded",
		zap.String("refund_id", input.RefundID.String()),
		zap.String("order_id", input.OrderID.String()),
		zap.String("seller_id", input.SellerID.String()),
		zap.Int64("remainder", input.Remainder),
		zap.Int64("seller_net", input.SellerNet),
		zap.Int64("commission", input.Commission),
		zap.String("idempotency_key", idempotencyKey),
		zap.Bool("duplicate", isDuplicate),
	)
	return isDuplicate, nil
}

// ============================================================================
// SELLER WITHDRAWABLE
// ============================================================================

// ErrWithdrawalBlockedByWithdrawableBalance is returned by AssertSellerWithdrawalAllowed
// when the requested withdrawal exceeds the seller's withdrawable balance.
type ErrWithdrawalBlockedByWithdrawableBalance struct {
	SellerID        uuid.UUID
	RequestedAmount int64
	PayableBalance  int64
	Withdrawable    int64
}

func (e *ErrWithdrawalBlockedByWithdrawableBalance) Error() string {
	return fmt.Sprintf(
		"withdrawal blocked by withdrawable balance: seller=%s requested=%d payable=%d withdrawable=%d",
		e.SellerID, e.RequestedAmount, e.PayableBalance, e.Withdrawable,
	)
}

// SellerWithdrawableSummary is the snapshot of a seller's payout surface used by
// both the withdraw guard and observability.
//
// The withdrawable ceiling is the seller's SELLER_PAYABLE ledger balance: once
// escrow is released the money belongs to the seller.
type SellerWithdrawableSummary struct {
	PayableBalance int64
	Withdrawable   int64 // the withdrawable ceiling (= SELLER_PAYABLE balance)
}

// GetSellerWithdrawable returns the seller's withdrawable amount.
// Pure read — locks nothing — safe for non-mutating callers (admin UI,
// observability). For withdrawal-time enforcement, use
// AssertSellerWithdrawalAllowed which performs FOR UPDATE locking.
func (s *FinanceService) GetSellerWithdrawable(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
) (*SellerWithdrawableSummary, error) {
	if sellerID == uuid.Nil {
		return nil, fmt.Errorf("GetSellerWithdrawable: seller_id required")
	}
	payableID, err := s.ledgerRepo.GetUserAccountID(ctx, tx, finance.AccountSellerPayable, sellerID)
	var payableBalance int64
	if err != nil {
		// No payable account yet — treated as zero balance.
		payableBalance = 0
	} else {
		bal, err := s.ledgerRepo.GetAccountBalance(ctx, tx, payableID)
		if err != nil {
			return nil, fmt.Errorf("read seller payable balance: %w", err)
		}
		payableBalance = bal.Int64()
	}
	return &SellerWithdrawableSummary{
		PayableBalance: payableBalance,
		Withdrawable:   payableBalance,
	}, nil
}

// AssertSellerWithdrawalAllowed is the canonical withdrawal-time guard. It
// MUST be called inside the same db.Tx as the downstream withdrawal mutation,
// so the FOR UPDATE lock on SELLER_PAYABLE holds across the decision and the
// finance ledger write.
//
// The withdrawable ceiling is the seller's SELLER_PAYABLE ledger balance. Once
// escrow is released the money belongs to the seller; nothing may hold it back.
//
// Returns ErrWithdrawalBlockedByWithdrawableBalance when amount > withdrawable.
//
// Lock order (matches release/refund paths to avoid deadlock):
//  1. SELLER_PAYABLE balance (FOR UPDATE)
func (s *FinanceService) AssertSellerWithdrawalAllowed(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	amount int64,
) (*SellerWithdrawableSummary, error) {
	if sellerID == uuid.Nil {
		return nil, fmt.Errorf("AssertSellerWithdrawalAllowed: seller_id required")
	}
	if amount <= 0 {
		return nil, fmt.Errorf("AssertSellerWithdrawalAllowed: amount must be positive (got %d)", amount)
	}

	payableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountSellerPayable, sellerID)
	if err != nil {
		return nil, fmt.Errorf("get/create seller payable account: %w", err)
	}
	payableBal, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, payableID)
	if err != nil {
		return nil, fmt.Errorf("lock seller payable balance: %w", err)
	}
	withdrawable := payableBal.Int64()
	summary := &SellerWithdrawableSummary{
		PayableBalance: payableBal.Int64(),
		Withdrawable:   withdrawable,
	}
	if amount > withdrawable {
		s.logger.Warn("withdrawal_blocked_by_balance_ceiling",
			zap.String("seller_id", sellerID.String()),
			zap.Int64("requested_amount", amount),
			zap.Int64("payable_balance", payableBal.Int64()),
			zap.Int64("withdrawable", withdrawable),
		)
		return summary, &ErrWithdrawalBlockedByWithdrawableBalance{
			SellerID:        sellerID,
			RequestedAmount: amount,
			PayableBalance:  payableBal.Int64(),
			Withdrawable:    withdrawable,
		}
	}
	return summary, nil
}

// RecordWithdrawalRequest books the canonical request-time finance ledger
// transaction for a seller withdrawal. This is the SINGLE point at which
// money leaves SELLER_PAYABLE and is reserved into WITHDRAWAL_PENDING.
//
// Ledger movements (Î£ entries = 0 invariant):
//   - SELLER_PAYABLE[seller]   -amount  (decrease â€” sign convention: balance += entry.Amount)
//   - WITHDRAWAL_PENDING       +amount  (increase â€” system account)
//
// MUST run inside the same db.Tx as AssertSellerWithdrawalAllowed so the
// SELLER_PAYABLE FOR UPDATE lock taken there is still held when this
// transaction posts. The wallet domain is NOT touched.
//
// IDEMPOTENCY: idempotency_key = "withdrawal_request_<withdrawal_id>".
// A duplicate call (HTTP retry, replay) is a no-op at the ledger layer:
// the unique-key constraint on financial_transactions returns success
// without re-applying entries. Caller must therefore use the same
// withdrawalID across retries â€” this is satisfied because withdrawal IDs
// are persisted in withdrawals before this method runs and the
// single-pending guard prevents two pending rows per seller.
func (s *FinanceService) RecordWithdrawalRequest(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	amount int64,
	feeAmount int64,
	withdrawalID uuid.UUID,
) error {
	if sellerID == uuid.Nil {
		return fmt.Errorf("RecordWithdrawalRequest: seller_id required")
	}
	if withdrawalID == uuid.Nil {
		return fmt.Errorf("RecordWithdrawalRequest: withdrawal_id required")
	}
	if amount <= 0 {
		return fmt.Errorf("RecordWithdrawalRequest: amount must be positive (got %d)", amount)
	}
	if feeAmount < 0 {
		return fmt.Errorf("RecordWithdrawalRequest: fee_amount must be non-negative (got %d)", feeAmount)
	}

	sellerPayableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountSellerPayable, sellerID)
	if err != nil {
		return fmt.Errorf("get/create seller payable account: %w", err)
	}
	pendingID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountWithdrawalPending)
	if err != nil {
		return fmt.Errorf("get withdrawal pending account: %w", err)
	}

	// CANONICAL SIGN: SP (liab) DR decreases, WP (liab) CR increases.
	// MONEY MODEL: reserve exactly `amount`.
	entries := []ledgerepo.Entry{
		{AccountID: sellerPayableID, Amount: money.New(amount)}, // DR: seller payable decreases
		{AccountID: pendingID, Amount: money.New(-amount)},      // CR: withdrawal pending increases
	}
	idem := fmt.Sprintf("withdrawal_request_%s", withdrawalID.String())
	if err := s.postLedger(ctx, tx, "RecordWithdrawalRequest",
		idem, "withdrawal_request", withdrawalID, nil, nil, entries,
	); err != nil {
		return fmt.Errorf("record withdrawal request ledger: %w", err)
	}
	s.logger.Info("withdrawal_request_ledger_posted",
		zap.String("seller_id", sellerID.String()),
		zap.String("withdrawal_id", withdrawalID.String()),
		zap.Int64("amount", amount),
		zap.Int64("fee_amount", feeAmount),
		zap.String("seller_payable_account", sellerPayableID.String()),
		zap.String("withdrawal_pending_account", pendingID.String()),
		zap.String("idempotency_key", idem),
	)
	return nil
}

// RecordWithdrawalCommit books the canonical approval-time finance ledger
// transaction for a seller withdrawal. This is the SINGLE point at which
// reserved money moves from WITHDRAWAL_PENDING into WITHDRAWAL_COMMITTED,
// signalling that the platform has committed to the payout (admin approved
// or webhook acknowledged).
//
// Ledger movements (Î£ entries = 0 invariant):
//   - WITHDRAWAL_PENDING    -amount  (decrease â€” release reservation)
//   - WITHDRAWAL_COMMITTED  +amount  (increase â€” committed liability)
//
// MUST run inside the same db.Tx as the withdrawal status flip so the
// state machine and ledger move in lockstep. The wallet domain is NOT
// touched. SELLER_PAYABLE is NOT touched (the seller already gave it up
// at request time).
//
// IDEMPOTENCY: idempotency_key = "withdrawal_commit_<withdrawal_id>".
// A duplicate call (admin double-click, retry) is a no-op at the ledger
// layer via the unique-key constraint. Caller MUST gate the surrounding
// status flip on the SAME idempotency surface (i.e. check status before
// calling, treat already-approved as success without re-posting).
func (s *FinanceService) RecordWithdrawalCommit(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	amount int64,
	feeAmount int64,
	withdrawalID uuid.UUID,
) error {
	if sellerID == uuid.Nil {
		return fmt.Errorf("RecordWithdrawalCommit: seller_id required")
	}
	if withdrawalID == uuid.Nil {
		return fmt.Errorf("RecordWithdrawalCommit: withdrawal_id required")
	}
	if amount <= 0 {
		return fmt.Errorf("RecordWithdrawalCommit: amount must be positive (got %d)", amount)
	}
	if feeAmount < 0 {
		return fmt.Errorf("RecordWithdrawalCommit: fee_amount must be non-negative (got %d)", feeAmount)
	}

	pendingID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountWithdrawalPending)
	if err != nil {
		return fmt.Errorf("get withdrawal pending account: %w", err)
	}
	committedID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountWithdrawalCommitted)
	if err != nil {
		return fmt.Errorf("get withdrawal committed account: %w", err)
	}

	// CANONICAL SIGN: WP (liab) DR decreases, WC (liab) CR increases.
	// MONEY MODEL: move the same reserved `amount`.
	entries := []ledgerepo.Entry{
		{AccountID: pendingID, Amount: money.New(amount)},    // DR: withdrawal pending decreases
		{AccountID: committedID, Amount: money.New(-amount)}, // CR: withdrawal committed increases
	}
	idem := fmt.Sprintf("withdrawal_commit_%s", withdrawalID.String())
	if err := s.postLedger(ctx, tx, "RecordWithdrawalCommit",
		idem, "withdrawal_commit", withdrawalID, nil, nil, entries,
	); err != nil {
		return fmt.Errorf("record withdrawal commit ledger: %w", err)
	}
	s.logger.Info("withdrawal_commit_ledger_posted",
		zap.String("seller_id", sellerID.String()),
		zap.String("withdrawal_id", withdrawalID.String()),
		zap.Int64("amount", amount),
		zap.Int64("fee_amount", feeAmount),
		zap.String("withdrawal_pending_account", pendingID.String()),
		zap.String("withdrawal_committed_account", committedID.String()),
		zap.String("idempotency_key", idem),
	)
	return nil
}

// RecordWithdrawalReject restores reserved money to SELLER_PAYABLE when an
// admin rejects a still-pending withdrawal. This is the SINGLE point at
// which money returns from WITHDRAWAL_PENDING back to the seller's
// payable surface.
//
// Ledger movements (Î£ entries = 0 invariant):
//   - WITHDRAWAL_PENDING       -amount  (decrease â€” release reservation)
//   - SELLER_PAYABLE[seller]   +amount  (increase â€” restore payable)
//
// IDEMPOTENCY: idempotency_key = "withdrawal_reject_<withdrawal_id>".
// The unique key collapses retried/double-clicked rejections into one
// ledger transaction. The caller MUST gate the status flip on the same
// surface â€” already-rejected withdrawals are a no-op.
//
// PRECONDITION: the withdrawal must be in the "pending" state (still
// holding funds in WITHDRAWAL_PENDING). Rejecting a withdrawal that has
// already been committed (PROCESSING) requires RecordWithdrawalRestore
// instead, which sources from WITHDRAWAL_COMMITTED.
func (s *FinanceService) RecordWithdrawalReject(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	amount int64,
	feeAmount int64,
	withdrawalID uuid.UUID,
) error {
	if sellerID == uuid.Nil {
		return fmt.Errorf("RecordWithdrawalReject: seller_id required")
	}
	if withdrawalID == uuid.Nil {
		return fmt.Errorf("RecordWithdrawalReject: withdrawal_id required")
	}
	if amount <= 0 {
		return fmt.Errorf("RecordWithdrawalReject: amount must be positive (got %d)", amount)
	}
	if feeAmount < 0 {
		return fmt.Errorf("RecordWithdrawalReject: fee_amount must be non-negative (got %d)", feeAmount)
	}

	pendingID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountWithdrawalPending)
	if err != nil {
		return fmt.Errorf("get withdrawal pending account: %w", err)
	}
	sellerPayableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountSellerPayable, sellerID)
	if err != nil {
		return fmt.Errorf("get/create seller payable account: %w", err)
	}

	// CANONICAL SIGN: WP (liab) DR decreases, SP (liab) CR increases.
	// MONEY MODEL: restore the same reserved `amount`.
	entries := []ledgerepo.Entry{
		{AccountID: pendingID, Amount: money.New(amount)},        // DR: pending decreases
		{AccountID: sellerPayableID, Amount: money.New(-amount)}, // CR: seller payable increases
	}
	idem := fmt.Sprintf("withdrawal_reject_%s", withdrawalID.String())
	if err := s.postLedger(ctx, tx, "RecordWithdrawalReject",
		idem, "withdrawal_reject", withdrawalID, nil, nil, entries,
	); err != nil {
		return fmt.Errorf("record withdrawal reject ledger: %w", err)
	}
	s.logger.Info("withdrawal_reject_ledger_posted",
		zap.String("seller_id", sellerID.String()),
		zap.String("withdrawal_id", withdrawalID.String()),
		zap.Int64("amount", amount),
		zap.Int64("fee_amount", feeAmount),
		zap.String("withdrawal_pending_account", pendingID.String()),
		zap.String("seller_payable_account", sellerPayableID.String()),
		zap.String("idempotency_key", idem),
	)
	return nil
}

// RecordWithdrawalRestore restores committed payout money back to the
// seller payable surface when an already-approved manual payout fails or
// is explicitly rejected before final completion.
//
// Ledger movements:
//   - WITHDRAWAL_COMMITTED     -amount
//   - SELLER_PAYABLE[seller]   +amount
//
// IDEMPOTENCY: withdrawal_restore_<withdrawal_id>
func (s *FinanceService) RecordWithdrawalRestore(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	amount int64,
	feeAmount int64,
	withdrawalID uuid.UUID,
) error {
	if sellerID == uuid.Nil {
		return fmt.Errorf("RecordWithdrawalRestore: seller_id required")
	}
	if withdrawalID == uuid.Nil {
		return fmt.Errorf("RecordWithdrawalRestore: withdrawal_id required")
	}
	if amount <= 0 {
		return fmt.Errorf("RecordWithdrawalRestore: amount must be positive (got %d)", amount)
	}
	if feeAmount < 0 {
		return fmt.Errorf("RecordWithdrawalRestore: fee_amount must be non-negative (got %d)", feeAmount)
	}

	committedID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountWithdrawalCommitted)
	if err != nil {
		return fmt.Errorf("get withdrawal committed account: %w", err)
	}
	sellerPayableID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountSellerPayable, sellerID)
	if err != nil {
		return fmt.Errorf("get/create seller payable account: %w", err)
	}

	// CANONICAL SIGN: WC (liab) DR decreases, SP (liab) CR increases.
	// MONEY MODEL: restore the same reserved `amount`.
	entries := []ledgerepo.Entry{
		{AccountID: committedID, Amount: money.New(amount)},      // DR: committed decreases
		{AccountID: sellerPayableID, Amount: money.New(-amount)}, // CR: seller payable increases
	}
	idem := fmt.Sprintf("withdrawal_restore_%s", withdrawalID.String())
	if err := s.postLedger(ctx, tx, "RecordWithdrawalRestore",
		idem, "withdrawal_restore", withdrawalID, nil, nil, entries,
	); err != nil {
		return fmt.Errorf("record withdrawal restore ledger: %w", err)
	}
	s.logger.Info("withdrawal_restore_ledger_posted",
		zap.String("seller_id", sellerID.String()),
		zap.String("withdrawal_id", withdrawalID.String()),
		zap.Int64("amount", amount),
		zap.Int64("fee_amount", feeAmount),
		zap.String("withdrawal_committed_account", committedID.String()),
		zap.String("seller_payable_account", sellerPayableID.String()),
		zap.String("idempotency_key", idem),
	)
	return nil
}

// RecordWithdrawalComplete finalizes a manually executed payout.
//
// MONEY MODEL (PASS_18H, owner-confirmed): net_payout = amount - feeAmount.
// The fee is deducted FROM the reserved amount, never added on top of it.
//
// Ledger movements (Σ entries = 0 invariant):
//   - WITHDRAWAL_COMMITTED  +amount              (DR: the full reservation is released)
//   - PLATFORM_BANK         -(amount-feeAmount)  (CR: net payout — what actually leaves to the seller's bank)
//   - PLATFORM_REVENUE      -feeAmount            (CR: withdrawal fee revenue)
//
// IDEMPOTENCY: withdrawal_complete_<withdrawal_id>
func (s *FinanceService) RecordWithdrawalComplete(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	amount int64,
	feeAmount int64,
	withdrawalID uuid.UUID,
) error {
	if sellerID == uuid.Nil {
		return fmt.Errorf("RecordWithdrawalComplete: seller_id required")
	}
	if withdrawalID == uuid.Nil {
		return fmt.Errorf("RecordWithdrawalComplete: withdrawal_id required")
	}
	// CANONICAL FEE + SETTLEMENT JOURNAL (S-2-R1): one owner policy and one
	// journal definition for every settlement writer — 0 < gross,
	// 0 <= fee < gross, net = gross - fee >= MinNetWithdrawalPayout. This
	// replaces the former inline fee>=amount guard so the manual path
	// enforces exactly the same rule as the request, worker, and
	// gateway-webhook paths.
	legs, netPayout, err := finance.BuildWithdrawalSettlementLegs(amount, feeAmount)
	if err != nil {
		return err
	}

	// CANONICAL SIGN — mirrors the gateway SUCCESS callback
	// (finance/worker/webhook_handler.go handleSuccessCallback):
	// WC (liab) DR decreases, PB (asset) CR decreases, PR (rev) CR increases.
	// The legs above are the canonical settlement journal; only
	// account-name resolution and Entry wrapping happen here.
	legAccount := make(map[string]uuid.UUID, len(legs))
	for _, leg := range legs {
		if _, ok := legAccount[leg.AccountType]; ok {
			continue
		}
		id, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, leg.AccountType)
		if err != nil {
			return fmt.Errorf("get %s account: %w", leg.AccountType, err)
		}
		legAccount[leg.AccountType] = id
	}
	entries := make([]ledgerepo.Entry, 0, len(legs))
	for _, leg := range legs {
		entries = append(entries, ledgerepo.Entry{
			AccountID: legAccount[leg.AccountType],
			Amount:    money.New(leg.Amount),
		})
	}
	idem := fmt.Sprintf("withdrawal_complete_%s", withdrawalID.String())
	if err := s.postLedger(ctx, tx, "RecordWithdrawalComplete",
		idem, "withdrawal_complete", withdrawalID, nil, nil, entries,
	); err != nil {
		return fmt.Errorf("record withdrawal complete ledger: %w", err)
	}
	s.logger.Info("withdrawal_complete_ledger_posted",
		zap.String("seller_id", sellerID.String()),
		zap.String("withdrawal_id", withdrawalID.String()),
		zap.Int64("amount", amount),
		zap.Int64("fee_amount", feeAmount),
		zap.Int64("net_payout", netPayout),
		zap.String("withdrawal_committed_account", legAccount[finance.AccountWithdrawalCommitted].String()),
		zap.String("platform_bank_account", legAccount[finance.AccountPlatformBank].String()),
		zap.String("platform_revenue_account", legAccount[finance.AccountPlatformRevenue].String()),
		zap.String("idempotency_key", idem),
	)
	return nil
}
