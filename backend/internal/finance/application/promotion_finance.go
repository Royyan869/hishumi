package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"go.uber.org/zap"
)

// ============================================================================
// PROMOTION FINANCIAL FOUNDATION
// ============================================================================
//
// Canonical financial graph (single authority path — the immutable
// double-entry ledger owned by FinanceService):
//
//	Create Promotion allocation from Kredit Promosi:
//	    PROMOTION_CREDIT[seller]                 +credit_applied (DR, decreases)
//	    PROMOTION_ALLOCATION[seller,promo]       -credit_applied (CR, increases)
//
//	Qualified Impression (billable charge):
//	    PROMOTION_ALLOCATION[seller,promo]       -charge
//	    PLATFORM_REVENUE                         +charge
//
//	Direct contract funding (verified payment):
//	    BANK_SETTLEMENT                          -amount_due
//	    PROMOTION_ALLOCATION[seller,promo]       +amount_due
//
//	Finalization — unused allocation release (credit-first split):
//	    PROMOTION_ALLOCATION[seller,promo]       -remaining
//	    PROMOTION_CREDIT[seller]                 +credit_remaining
//	    PROMOTION_REFUND_PENDING[seller]         +direct_remaining
//
// Rules honored:
//   - Kredit Promosi grows ONLY from unused allocation released at finalization.
//     A direct payment never credits it.
//   - PROMOTION_ALLOCATION is contract-scoped and is not a second wallet.
//   - No mutable remaining_budget counter and no ticket reservation of money:
//     allocation availability is the PROMOTION_ALLOCATION ledger balance.
//   - Idempotency keys make every operation replay-safe; duplicate calls are
//     no-ops at the ledger layer (UNIQUE on ledger_transactions.idempotency_key).
//   - The DB CHECK financial_accounts.balance >= 0 is the fail-closed backstop:
//     PROMOTION_CREDIT and PROMOTION_ALLOCATION can never go negative.
//
// A zero-charge Qualified Impression (cumulative rounding, see
// finance.PromotionCharge) performs NO money movement and is not an error.
// ============================================================================

// Promotion ledger errors surfaced by the promotion financial operations.
var (
	// ErrPromotionCreditInsufficient is returned when a credit application
	// would draw more than the seller's available Kredit Promosi. No partial
	// financial mutation occurs.
	ErrPromotionCreditInsufficient = errors.New("promotion credit insufficient")

	// ErrPromotionAllocationInsufficient is returned when a Qualified
	// Impression charge or a release would draw more than the remaining
	// PROMOTION_ALLOCATION balance. No partial financial mutation occurs.
	ErrPromotionAllocationInsufficient = errors.New("promotion allocation insufficient")

	// ErrPromotionRefundInsufficient is returned when a refund settlement
	// would draw more than the seller's PROMOTION_REFUND_PENDING balance.
	ErrPromotionRefundInsufficient = errors.New("promotion refund pending insufficient")
)

// promotionLedgerCapabilities is the holder-scoped + replay-guard surface the
// promotion operations need on top of the base LedgerRepository. It is
// satisfied by the concrete *LedgerRepository; fakes used by unrelated
// FinanceService unit tests are untouched (no interface expansion).
type promotionLedgerCapabilities interface {
	GetHolderAccountID(ctx context.Context, tx db.Tx, accountType string, userID, holderID uuid.UUID) (uuid.UUID, error)
	GetOrCreateHolderAccount(ctx context.Context, tx db.Tx, accountType string, holderType string, userID, holderID uuid.UUID) (uuid.UUID, error)
	TransactionExistsByKey(ctx context.Context, tx db.Tx, idempotencyKey string) (bool, error)
}

// promotionHolderType is the holder_type stored on PROMOTION_ALLOCATION
// accounts. The holder is the promotion contract that owns the allocation.
const promotionHolderType = "promotion"

func (s *FinanceService) promotionRepo() (promotionLedgerCapabilities, error) {
	pr, ok := s.ledgerRepo.(promotionLedgerCapabilities)
	if !ok {
		return nil, fmt.Errorf("finance: ledger repository does not implement promotion holder accounts")
	}
	return pr, nil
}

// ============================================================================
// PROMOTION CREDIT APPLICATION (Kredit Promosi -> contract allocation)
// ============================================================================

// RecordPromotionCreditAllocation books the budget move that funds a
// promotion's allocation account from the seller's Kredit Promosi.
//
// Caller responsibilities:
//   - contract row already created/locked in the SAME db.Tx
//   - promotionID is the promotion contract id — it becomes the allocation
//     account's holder scope
//   - amount is a positive Rupiah integer and must not exceed the seller's
//     current PROMOTION_CREDIT balance
//
// Ledger movements (Σ entries = 0):
//   - PROMOTION_CREDIT[seller]          +amount   (DR: credit decreases)
//   - PROMOTION_ALLOCATION[seller,promo] -amount  (CR: allocation increases)
//
// LOCK ORDER: allocation -> credit. The allocation account is locked before
// the seller credit account so create and release paths never acquire the same
// pair in opposite order.
//
// IDEMPOTENCY: idempotency_key = "promotion_credit_allocation_<promotion_id>".
func (s *FinanceService) RecordPromotionCreditAllocation(
	ctx context.Context,
	tx db.Tx,
	promotionID uuid.UUID,
	sellerID uuid.UUID,
	amount int64,
) (uuid.UUID, error) {
	if promotionID == uuid.Nil {
		return uuid.Nil, fmt.Errorf("RecordPromotionCreditAllocation: promotion_id required")
	}
	if sellerID == uuid.Nil {
		return uuid.Nil, fmt.Errorf("RecordPromotionCreditAllocation: seller_id required")
	}
	if amount <= 0 {
		return uuid.Nil, fmt.Errorf("RecordPromotionCreditAllocation: amount must be positive (got %d)", amount)
	}

	pr, err := s.promotionRepo()
	if err != nil {
		return uuid.Nil, err
	}

	idempotencyKey := fmt.Sprintf("promotion_credit_allocation_%s", promotionID.String())
	exists, err := pr.TransactionExistsByKey(ctx, tx, idempotencyKey)
	if err != nil {
		return uuid.Nil, fmt.Errorf("promotion credit allocation duplicate-check: %w", err)
	}
	if exists {
		existingID, lookupErr := pr.GetHolderAccountID(ctx, tx, finance.AccountPromotionAllocation, sellerID, promotionID)
		if lookupErr != nil {
			return uuid.Nil, fmt.Errorf("get existing allocation account: %w", lookupErr)
		}
		return existingID, nil
	}

	// Lock order: allocation first.
	allocationID, err := pr.GetOrCreateHolderAccount(
		ctx, tx, finance.AccountPromotionAllocation, promotionHolderType, sellerID, promotionID,
	)
	if err != nil {
		return uuid.Nil, fmt.Errorf("get/create promotion allocation account: %w", err)
	}
	if _, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, allocationID); err != nil {
		return uuid.Nil, fmt.Errorf("lock promotion allocation balance: %w", err)
	}

	creditID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountPromotionCredit, sellerID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("get/create promotion credit account: %w", err)
	}
	creditBal, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, creditID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("lock promotion credit balance: %w", err)
	}
	if creditBal.Int64() < amount {
		s.logger.Warn("promotion_credit_allocation_insufficient",
			zap.String("promotion_id", promotionID.String()),
			zap.String("seller_id", sellerID.String()),
			zap.Int64("credit_balance", creditBal.Int64()),
			zap.Int64("required_amount", amount),
		)
		return uuid.Nil, ErrPromotionCreditInsufficient
	}

	// CANONICAL SIGN: credit (liab) DR decreases, allocation (liab) CR increases.
	entries := []ledgerepo.Entry{
		{AccountID: creditID, Amount: money.New(amount)},      // DR: credit decreases
		{AccountID: allocationID, Amount: money.New(-amount)}, // CR: allocation increases
	}
	if err := s.postLedger(ctx, tx, "RecordPromotionCreditAllocation",
		idempotencyKey, "promotion_credit_allocation", promotionID, nil, nil, entries,
	); err != nil {
		return uuid.Nil, fmt.Errorf("record promotion credit allocation ledger: %w", err)
	}

	s.logger.Info("promotion_credit_allocation_recorded",
		zap.String("promotion_id", promotionID.String()),
		zap.String("seller_id", sellerID.String()),
		zap.Int64("amount", amount),
		zap.String("allocation_account", allocationID.String()),
		zap.String("idempotency_key", idempotencyKey),
	)
	return allocationID, nil
}

// ApplyPromotionCreditToBudget is the single atomic approval-time credit
// application. It locks allocation first, then credit, reads the balance under
// the lock, and applies min(credit_balance, budget). The caller never reads or
// reserves credit before this call, so the lock order is canonical
// (allocation -> credit) and no over-spend is possible.
//
// IDEMPOTENCY: same ledger key as RecordPromotionCreditAllocation
// ("promotion_credit_allocation_<contract_id>"). If the transaction already
// exists (a committed approval cannot be re-approved because of the status
// guard), the current allocation balance is the applied amount.
func (s *FinanceService) ApplyPromotionCreditToBudget(
	ctx context.Context,
	tx db.Tx,
	promotionID uuid.UUID,
	sellerID uuid.UUID,
	budget int64,
) (int64, uuid.UUID, error) {
	if promotionID == uuid.Nil {
		return 0, uuid.Nil, fmt.Errorf("ApplyPromotionCreditToBudget: promotion_id required")
	}
	if sellerID == uuid.Nil {
		return 0, uuid.Nil, fmt.Errorf("ApplyPromotionCreditToBudget: seller_id required")
	}
	if budget < 0 {
		return 0, uuid.Nil, fmt.Errorf("ApplyPromotionCreditToBudget: budget must not be negative (got %d)", budget)
	}

	pr, err := s.promotionRepo()
	if err != nil {
		return 0, uuid.Nil, err
	}

	allocationID, err := pr.GetOrCreateHolderAccount(
		ctx, tx, finance.AccountPromotionAllocation, promotionHolderType, sellerID, promotionID,
	)
	if err != nil {
		return 0, uuid.Nil, fmt.Errorf("get/create promotion allocation account: %w", err)
	}
	allocationBal, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, allocationID)
	if err != nil {
		return 0, uuid.Nil, fmt.Errorf("lock promotion allocation balance: %w", err)
	}

	keyFor := func(n int) string {
		if n == 0 {
			return fmt.Sprintf("promotion_credit_allocation_%s", promotionID.String())
		}
		return fmt.Sprintf("promotion_credit_allocation_%s_reapply_%d", promotionID.String(), n)
	}
	reverseKeyFor := func(n int) string {
		if n == 0 {
			return fmt.Sprintf("promotion_credit_allocation_reversal_%s", promotionID.String())
		}
		return fmt.Sprintf("promotion_credit_allocation_reversal_%s_%d", promotionID.String(), n)
	}
	idempotencyKey := keyFor(0)
	needsApply := true
	for gen := 0; gen < 1000; gen++ {
		candidate := keyFor(gen)
		exists, checkErr := pr.TransactionExistsByKey(ctx, tx, candidate)
		if checkErr != nil {
			return 0, uuid.Nil, fmt.Errorf("promotion credit allocation duplicate-check: %w", checkErr)
		}
		if !exists {
			idempotencyKey = candidate
			needsApply = true
			break
		}
		reversed, revErr := pr.TransactionExistsByKey(ctx, tx, reverseKeyFor(gen))
		if revErr != nil {
			return 0, uuid.Nil, fmt.Errorf("promotion credit reversal check: %w", revErr)
		}
		if !reversed {
			applied := allocationBal.Int64()
			if applied > budget {
				applied = budget
			}
			return applied, allocationID, nil
		}
		if gen == 999 {
			return 0, uuid.Nil, fmt.Errorf("promotion credit generation exhausted for %s", promotionID)
		}
		needsApply = false
	}
	if !needsApply {
		return 0, uuid.Nil, fmt.Errorf("promotion credit allocation generation unresolved for %s", promotionID)
	}

	creditID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountPromotionCredit, sellerID)
	if err != nil {
		return 0, uuid.Nil, fmt.Errorf("get/create promotion credit account: %w", err)
	}
	creditBal, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, creditID)
	if err != nil {
		return 0, uuid.Nil, fmt.Errorf("lock promotion credit balance: %w", err)
	}

	applied := creditBal.Int64()
	if applied > budget {
		applied = budget
	}
	if applied <= 0 {
		return 0, allocationID, nil
	}

	entries := []ledgerepo.Entry{
		{AccountID: creditID, Amount: money.New(applied)},
		{AccountID: allocationID, Amount: money.New(-applied)},
	}
	if err := s.postLedger(ctx, tx, "ApplyPromotionCreditToBudget",
		idempotencyKey, "promotion_credit_allocation", promotionID, nil, nil, entries,
	); err != nil {
		return 0, uuid.Nil, fmt.Errorf("apply promotion credit to budget ledger: %w", err)
	}

	s.logger.Info("promotion_credit_applied_at_approval",
		zap.String("promotion_id", promotionID.String()),
		zap.String("seller_id", sellerID.String()),
		zap.Int64("applied", applied),
		zap.Int64("budget", budget),
		zap.String("allocation_account", allocationID.String()),
	)
	return applied, allocationID, nil
}

// ============================================================================
// QUALIFIED IMPRESSION CONSUMPTION
// ============================================================================

// RecordQualifiedImpression books the ledger charge for ONE billable
// Qualified Impression against the promotion's allocation account and
// realizes it as platform revenue.
//
// Caller responsibilities:
//   - the Qualified Impression was already server-qualified and its identity
//     (qualifiedImpressionID) is unique per billable delivery in the SAME
//     db.Tx — finance-layer idempotency is the second line of defense
//   - charge is the exact integer charge for this impression from
//     finance.PromotionCharge(N, CPM); the domain computes N cumulatively
//   - the promotion must already have an allocation (created by
//     RecordPromotionCreditAllocation) — otherwise the account is not found
//
// A charge of 0 (cumulative rounding means this impression is not yet
// billable) is a documented no-op: no money movement, not an error.
//
// Ledger movements (Σ entries = 0):
//   - PROMOTION_ALLOCATION[seller,promo] -charge
//   - PLATFORM_REVENUE                   +charge   (promotion revenue)
//
// IDEMPOTENCY: idempotency_key = "promotion_qi_<qualified_impression_id>".
func (s *FinanceService) RecordQualifiedImpression(
	ctx context.Context,
	tx db.Tx,
	qualifiedImpressionID uuid.UUID,
	promotionID uuid.UUID,
	sellerID uuid.UUID,
	charge int64,
) error {
	if qualifiedImpressionID == uuid.Nil {
		return fmt.Errorf("RecordQualifiedImpression: qualified_impression_id required")
	}
	if promotionID == uuid.Nil {
		return fmt.Errorf("RecordQualifiedImpression: promotion_id required")
	}
	if sellerID == uuid.Nil {
		return fmt.Errorf("RecordQualifiedImpression: seller_id required")
	}
	if charge < 0 {
		return fmt.Errorf("RecordQualifiedImpression: charge must not be negative (got %d)", charge)
	}
	if charge == 0 {
		// Not yet billable under cumulative rounding — no money movement.
		return nil
	}

	pr, err := s.promotionRepo()
	if err != nil {
		return err
	}

	idempotencyKey := fmt.Sprintf("promotion_qi_%s", qualifiedImpressionID.String())
	exists, err := pr.TransactionExistsByKey(ctx, tx, idempotencyKey)
	if err != nil {
		return fmt.Errorf("promotion qi duplicate-check: %w", err)
	}
	if exists {
		s.logger.Info("promotion_qi_duplicate_ignored",
			zap.String("qualified_impression_id", qualifiedImpressionID.String()),
			zap.String("promotion_id", promotionID.String()),
			zap.String("seller_id", sellerID.String()),
			zap.Int64("charge", charge),
			zap.String("idempotency_key", idempotencyKey),
		)
		return nil
	}

	allocationID, err := pr.GetHolderAccountID(ctx, tx, finance.AccountPromotionAllocation, sellerID, promotionID)
	if err != nil {
		return fmt.Errorf("get promotion allocation account (promotion must be allocated first): %w", err)
	}
	allocationBal, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, allocationID)
	if err != nil {
		return fmt.Errorf("lock promotion allocation balance: %w", err)
	}
	if allocationBal.Int64() < charge {
		s.logger.Warn("promotion_qi_allocation_insufficient",
			zap.String("qualified_impression_id", qualifiedImpressionID.String()),
			zap.String("promotion_id", promotionID.String()),
			zap.String("seller_id", sellerID.String()),
			zap.Int64("allocation_balance", allocationBal.Int64()),
			zap.Int64("required_charge", charge),
		)
		return ErrPromotionAllocationInsufficient
	}

	platformRevenueID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountPlatformRevenue)
	if err != nil {
		return fmt.Errorf("get platform revenue account: %w", err)
	}

	// CANONICAL SIGN: allocation (liab) DR decreases, revenue (rev) CR increases.
	entries := []ledgerepo.Entry{
		{AccountID: allocationID, Amount: money.New(charge)},       // DR: allocation decreases
		{AccountID: platformRevenueID, Amount: money.New(-charge)}, // CR: revenue increases
	}
	if err := s.postLedger(ctx, tx, "RecordQualifiedImpression",
		idempotencyKey, "promotion_qi", qualifiedImpressionID, nil, nil, entries,
	); err != nil {
		return fmt.Errorf("record promotion qi ledger: %w", err)
	}

	s.logger.Info("promotion_qi_recorded",
		zap.String("qualified_impression_id", qualifiedImpressionID.String()),
		zap.String("promotion_id", promotionID.String()),
		zap.String("seller_id", sellerID.String()),
		zap.Int64("charge", charge),
		zap.String("idempotency_key", idempotencyKey),
	)
	return nil
}

// ============================================================================
// PROMOTION ALLOCATION RELEASE (finalization)
// ============================================================================

// RecordPromotionAllocationReleaseSplit books the return of a promotion's
// unused allocation at canonical finalization, split by funding source:
//
//   - credit-origin remainder returns to the seller's Kredit Promosi;
//   - direct-payment-origin remainder becomes PROMOTION_REFUND_PENDING.
//
// Direct payment NEVER becomes Kredit Promosi.
//
// Caller responsibilities:
//   - promotion finalization already locked/validated in the SAME db.Tx
//   - releaseToCredit + moveToRefundPending equals the allocation balance
//   - the split is computed from the immutable funding snapshot and the
//     actual allocation ledger balance
//
// Ledger movements (Σ entries = 0):
//   - PROMOTION_ALLOCATION[seller,promo]      -total
//   - PROMOTION_CREDIT[seller]                +releaseToCredit
//   - PROMOTION_REFUND_PENDING[seller]        +moveToRefundPending
//
// LOCK ORDER: allocation -> credit -> refund pending.
//
// Duplicate release attempts are prevented by the idempotency key
// "promotion_allocation_release_<promotion_id>".
func (s *FinanceService) RecordPromotionAllocationReleaseSplit(
	ctx context.Context,
	tx db.Tx,
	promotionID uuid.UUID,
	sellerID uuid.UUID,
	releaseToCredit int64,
	moveToRefundPending int64,
) error {
	if promotionID == uuid.Nil {
		return fmt.Errorf("RecordPromotionAllocationReleaseSplit: promotion_id required")
	}
	if sellerID == uuid.Nil {
		return fmt.Errorf("RecordPromotionAllocationReleaseSplit: seller_id required")
	}
	if releaseToCredit < 0 || moveToRefundPending < 0 {
		return fmt.Errorf("RecordPromotionAllocationReleaseSplit: amounts must not be negative (credit=%d refund=%d)",
			releaseToCredit, moveToRefundPending)
	}
	amount := releaseToCredit + moveToRefundPending
	if amount == 0 {
		// Nothing left to release — no money movement.
		return nil
	}

	pr, err := s.promotionRepo()
	if err != nil {
		return err
	}

	idempotencyKey := fmt.Sprintf("promotion_allocation_release_%s", promotionID.String())
	exists, err := pr.TransactionExistsByKey(ctx, tx, idempotencyKey)
	if err != nil {
		return fmt.Errorf("promotion allocation release duplicate-check: %w", err)
	}
	if exists {
		s.logger.Info("promotion_allocation_release_duplicate_ignored",
			zap.String("promotion_id", promotionID.String()),
			zap.String("seller_id", sellerID.String()),
			zap.Int64("amount", amount),
			zap.String("idempotency_key", idempotencyKey),
		)
		return nil
	}

	// Lock order: allocation first.
	allocationID, err := pr.GetHolderAccountID(ctx, tx, finance.AccountPromotionAllocation, sellerID, promotionID)
	if err != nil {
		return fmt.Errorf("get promotion allocation account (promotion must be allocated first): %w", err)
	}
	allocationBal, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, allocationID)
	if err != nil {
		return fmt.Errorf("lock promotion allocation balance: %w", err)
	}
	if allocationBal.Int64() < amount {
		s.logger.Warn("promotion_allocation_release_exceeds_remaining",
			zap.String("promotion_id", promotionID.String()),
			zap.String("seller_id", sellerID.String()),
			zap.Int64("allocation_balance", allocationBal.Int64()),
			zap.Int64("release_amount", amount),
		)
		return ErrPromotionAllocationInsufficient
	}

	entries := []ledgerepo.Entry{
		{AccountID: allocationID, Amount: money.New(amount)}, // DR: allocation decreases
	}

	if releaseToCredit > 0 {
		creditID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountPromotionCredit, sellerID)
		if err != nil {
			return fmt.Errorf("get/create promotion credit account: %w", err)
		}
		if _, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, creditID); err != nil {
			return fmt.Errorf("lock promotion credit balance: %w", err)
		}
		entries = append(entries, ledgerepo.Entry{
			AccountID: creditID, Amount: money.New(-releaseToCredit),
		})
	}

	if moveToRefundPending > 0 {
		refundID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountPromotionRefundPending, sellerID)
		if err != nil {
			return fmt.Errorf("get/create promotion refund pending account: %w", err)
		}
		if _, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, refundID); err != nil {
			return fmt.Errorf("lock promotion refund pending balance: %w", err)
		}
		entries = append(entries, ledgerepo.Entry{
			AccountID: refundID, Amount: money.New(-moveToRefundPending),
		})
	}

	if err := s.postLedger(ctx, tx, "RecordPromotionAllocationReleaseSplit",
		idempotencyKey, "promotion_allocation_release", promotionID, nil, nil, entries,
	); err != nil {
		return fmt.Errorf("record promotion allocation release ledger: %w", err)
	}

	s.logger.Info("promotion_allocation_release_recorded",
		zap.String("promotion_id", promotionID.String()),
		zap.String("seller_id", sellerID.String()),
		zap.Int64("release_to_credit", releaseToCredit),
		zap.Int64("move_to_refund_pending", moveToRefundPending),
		zap.String("idempotency_key", idempotencyKey),
	)
	return nil
}

// RecordPromotionContractFunding books the direct-payment principal into the
// contract's allocation. It does NOT touch PROMOTION_CREDIT.
//
// Ledger movements (Σ entries = 0):
//   - BANK_SETTLEMENT                       -amount
//   - PROMOTION_ALLOCATION[seller,contract] +amount
//
// LOCK ORDER: allocation -> bank settlement.
// IDEMPOTENCY: promotion_contract_funding_<contract_id>.
func (s *FinanceService) RecordPromotionContractFunding(
	ctx context.Context,
	tx db.Tx,
	contractID uuid.UUID,
	sellerID uuid.UUID,
	amount int64,
) error {
	if contractID == uuid.Nil {
		return fmt.Errorf("RecordPromotionContractFunding: contract_id required")
	}
	if sellerID == uuid.Nil {
		return fmt.Errorf("RecordPromotionContractFunding: seller_id required")
	}
	if amount <= 0 {
		return fmt.Errorf("RecordPromotionContractFunding: amount must be positive (got %d)", amount)
	}

	pr, err := s.promotionRepo()
	if err != nil {
		return err
	}
	keyFor := func(n int) string {
		if n == 0 {
			return fmt.Sprintf("promotion_contract_funding_%s", contractID.String())
		}
		return fmt.Sprintf("promotion_contract_funding_%s_reapply_%d", contractID.String(), n)
	}
	reverseKeyFor := func(n int) string {
		if n == 0 {
			return fmt.Sprintf("promotion_contract_funding_reversal_%s", contractID.String())
		}
		return fmt.Sprintf("promotion_contract_funding_reversal_%s_%d", contractID.String(), n)
	}
	idempotencyKey := keyFor(0)
	needsApply := false
	for gen := 0; gen < 1000; gen++ {
		exists, err := pr.TransactionExistsByKey(ctx, tx, keyFor(gen))
		if err != nil {
			return fmt.Errorf("promotion contract funding duplicate-check: %w", err)
		}
		if !exists {
			idempotencyKey = keyFor(gen)
			needsApply = true
			break
		}
		reversed, err := pr.TransactionExistsByKey(ctx, tx, reverseKeyFor(gen))
		if err != nil {
			return fmt.Errorf("promotion contract funding reversal check: %w", err)
		}
		if !reversed {
			return nil
		}
		if gen == 999 {
			return fmt.Errorf("promotion contract funding generation exhausted for %s", contractID)
		}
	}
	if !needsApply {
		return nil
	}

	allocationID, err := pr.GetHolderAccountID(ctx, tx, finance.AccountPromotionAllocation, sellerID, contractID)
	if err != nil {
		return fmt.Errorf("get promotion allocation account: %w", err)
	}
	if _, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, allocationID); err != nil {
		return fmt.Errorf("lock promotion allocation balance: %w", err)
	}
	bankSettlementID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountBankSettlement)
	if err != nil {
		return fmt.Errorf("get bank settlement account: %w", err)
	}

	entries := []ledgerepo.Entry{
		{AccountID: bankSettlementID, Amount: money.New(amount)},
		{AccountID: allocationID, Amount: money.New(-amount)},
	}
	if err := s.postLedger(ctx, tx, "RecordPromotionContractFunding",
		idempotencyKey, "promotion_contract_funding", contractID, nil, nil, entries,
	); err != nil {
		return fmt.Errorf("record promotion contract funding ledger: %w", err)
	}
	return nil
}

// ReversePromotionContractFundingTx reverses the currently active direct
// funding generation when the Promotion activation transaction failed after
// Finance funding committed. The reversal is idempotent per generation.
func (s *FinanceService) ReversePromotionContractFundingTx(
	ctx context.Context,
	tx db.Tx,
	contractID uuid.UUID,
	sellerID uuid.UUID,
	amount int64,
) error {
	if contractID == uuid.Nil || sellerID == uuid.Nil || amount <= 0 {
		return fmt.Errorf("ReversePromotionContractFunding: contract_id, seller_id and positive amount required")
	}
	pr, err := s.promotionRepo()
	if err != nil {
		return err
	}
	applyKey := func(n int) string {
		if n == 0 {
			return fmt.Sprintf("promotion_contract_funding_%s", contractID.String())
		}
		return fmt.Sprintf("promotion_contract_funding_%s_reapply_%d", contractID.String(), n)
	}
	reverseKey := func(n int) string {
		if n == 0 {
			return fmt.Sprintf("promotion_contract_funding_reversal_%s", contractID.String())
		}
		return fmt.Sprintf("promotion_contract_funding_reversal_%s_%d", contractID.String(), n)
	}
	for gen := 0; gen < 1000; gen++ {
		applied, err := pr.TransactionExistsByKey(ctx, tx, applyKey(gen))
		if err != nil {
			return fmt.Errorf("promotion contract funding reversal apply-check: %w", err)
		}
		if !applied {
			continue
		}
		reversed, err := pr.TransactionExistsByKey(ctx, tx, reverseKey(gen))
		if err != nil {
			return fmt.Errorf("promotion contract funding reversal duplicate-check: %w", err)
		}
		if reversed {
			continue
		}
		allocationID, err := pr.GetHolderAccountID(ctx, tx, finance.AccountPromotionAllocation, sellerID, contractID)
		if err != nil {
			return fmt.Errorf("get promotion allocation account: %w", err)
		}
		allocationBal, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, allocationID)
		if err != nil {
			return fmt.Errorf("lock promotion allocation balance: %w", err)
		}
		if allocationBal.Int64() < amount {
			return ErrPromotionAllocationInsufficient
		}
		bankSettlementID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountBankSettlement)
		if err != nil {
			return fmt.Errorf("get bank settlement account: %w", err)
		}
		entries := []ledgerepo.Entry{
			{AccountID: allocationID, Amount: money.New(amount)},
			{AccountID: bankSettlementID, Amount: money.New(-amount)},
		}
		return s.postLedger(ctx, tx, "ReversePromotionContractFunding",
			reverseKey(gen), "promotion_contract_funding_reversal", contractID, nil, nil, entries)
	}
	return nil
}

// RecordPromotionLateCaptureRefund records a refund liability for a gateway
// capture that arrived after the payment attempt/contract became terminal.
// The money is not allocated and never becomes Kredit Promosi.
//
// Ledger movements (Σ entries = 0):
//   - BANK_SETTLEMENT                  -amount
//   - PROMOTION_REFUND_PENDING[seller] +amount
//
// IDEMPOTENCY: promotion_late_capture_refund_<payment_id>.
func (s *FinanceService) RecordPromotionLateCaptureRefund(
	ctx context.Context,
	tx db.Tx,
	paymentID uuid.UUID,
	contractID uuid.UUID,
	sellerID uuid.UUID,
	amount int64,
) error {
	if paymentID == uuid.Nil {
		return fmt.Errorf("RecordPromotionLateCaptureRefund: payment_id required")
	}
	if contractID == uuid.Nil {
		return fmt.Errorf("RecordPromotionLateCaptureRefund: contract_id required")
	}
	if sellerID == uuid.Nil {
		return fmt.Errorf("RecordPromotionLateCaptureRefund: seller_id required")
	}
	if amount <= 0 {
		return fmt.Errorf("RecordPromotionLateCaptureRefund: amount must be positive (got %d)", amount)
	}

	pr, err := s.promotionRepo()
	if err != nil {
		return err
	}
	idempotencyKey := fmt.Sprintf("promotion_late_capture_refund_%s", paymentID.String())
	exists, err := pr.TransactionExistsByKey(ctx, tx, idempotencyKey)
	if err != nil {
		return fmt.Errorf("late capture refund duplicate-check: %w", err)
	}
	if exists {
		return nil
	}

	bankSettlementID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountBankSettlement)
	if err != nil {
		return fmt.Errorf("get bank settlement account: %w", err)
	}
	refundID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountPromotionRefundPending, sellerID)
	if err != nil {
		return fmt.Errorf("get/create promotion refund pending account: %w", err)
	}
	if _, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, refundID); err != nil {
		return fmt.Errorf("lock promotion refund pending balance: %w", err)
	}

	entries := []ledgerepo.Entry{
		{AccountID: bankSettlementID, Amount: money.New(amount)},
		{AccountID: refundID, Amount: money.New(-amount)},
	}
	if err := s.postLedger(ctx, tx, "RecordPromotionLateCaptureRefund",
		idempotencyKey, "promotion_late_capture_refund", contractID, nil, &paymentID, entries,
	); err != nil {
		return fmt.Errorf("record promotion late capture refund ledger: %w", err)
	}
	return nil
}

// RecordPromotionRefundSettlement settles a seller's promotion refund
// liability. Manual settlement is the only supported mechanism in this task;
// the actual bank payout is an approved finance operation.
//
// Manual procedure:
//  1. Finance verifies the seller/contract/payment trace in the ledger and
//     the PROMOTION_REFUND_PENDING balance.
//  2. An approved finance operation calls this method inside a DB transaction
//     with a unique refund reference id, the contract id, the original payment
//     id (when applicable), seller id, and the exact amount.
//  3. The operation records the external bank payout in its own finance
//     procedure; this method only closes the ledger liability.
//
// Ledger movements (Σ entries = 0):
//   - PROMOTION_REFUND_PENDING[seller] +amount
//   - PLATFORM_BANK                    -amount
//
// IDEMPOTENCY: promotion_refund_settlement_<refund_reference_id>.
func (s *FinanceService) RecordPromotionRefundSettlement(
	ctx context.Context,
	tx db.Tx,
	refundReferenceID uuid.UUID,
	contractID uuid.UUID,
	paymentID *uuid.UUID,
	sellerID uuid.UUID,
	amount int64,
) error {
	if refundReferenceID == uuid.Nil {
		return fmt.Errorf("RecordPromotionRefundSettlement: refund_reference_id required")
	}
	if contractID == uuid.Nil {
		return fmt.Errorf("RecordPromotionRefundSettlement: contract_id required")
	}
	if sellerID == uuid.Nil {
		return fmt.Errorf("RecordPromotionRefundSettlement: seller_id required")
	}
	if amount <= 0 {
		return fmt.Errorf("RecordPromotionRefundSettlement: amount must be positive (got %d)", amount)
	}

	pr, err := s.promotionRepo()
	if err != nil {
		return err
	}
	idempotencyKey := fmt.Sprintf("promotion_refund_settlement_%s", refundReferenceID.String())
	exists, err := pr.TransactionExistsByKey(ctx, tx, idempotencyKey)
	if err != nil {
		return fmt.Errorf("refund settlement duplicate-check: %w", err)
	}
	if exists {
		return nil
	}

	refundID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountPromotionRefundPending, sellerID)
	if err != nil {
		return fmt.Errorf("get/create promotion refund pending account: %w", err)
	}
	refundBal, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, refundID)
	if err != nil {
		return fmt.Errorf("lock promotion refund pending balance: %w", err)
	}
	if refundBal.Int64() < amount {
		return ErrPromotionRefundInsufficient
	}
	platformBankID, err := s.ledgerRepo.GetSystemAccountID(ctx, tx, finance.AccountPlatformBank)
	if err != nil {
		return fmt.Errorf("get platform bank account: %w", err)
	}

	entries := []ledgerepo.Entry{
		{AccountID: refundID, Amount: money.New(amount)},
		{AccountID: platformBankID, Amount: money.New(-amount)},
	}
	if err := s.postLedger(ctx, tx, "RecordPromotionRefundSettlement",
		idempotencyKey, "promotion_refund_settlement", contractID, nil, paymentID, entries,
	); err != nil {
		return fmt.Errorf("record promotion refund settlement ledger: %w", err)
	}
	return nil
}
