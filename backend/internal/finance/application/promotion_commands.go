package application

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

// SetDB attaches the database handle used by Finance-owned local commands.
// Finance commands opened by other domains execute their own local transaction
// here; callers never supply a transaction spanning another domain.
func (s *FinanceService) SetDB(database *db.DB) {
	if s != nil && database != nil {
		s.db = database
	}
}

func (s *FinanceService) requireDB(op string) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("%s: finance local transaction not configured", op)
	}
	return nil
}

// EnsurePromotionAllocationAccount creates/returns the holder-scoped
// PROMOTION_ALLOCATION account in a Finance-local transaction.
func (s *FinanceService) EnsurePromotionAllocationAccount(
	ctx context.Context,
	contractID uuid.UUID,
	sellerID uuid.UUID,
) (uuid.UUID, error) {
	if err := s.requireDB("EnsurePromotionAllocationAccount"); err != nil {
		return uuid.Nil, err
	}
	if contractID == uuid.Nil || sellerID == uuid.Nil {
		return uuid.Nil, fmt.Errorf("EnsurePromotionAllocationAccount: contract_id and seller_id required")
	}
	pr, err := s.promotionRepo()
	if err != nil {
		return uuid.Nil, err
	}
	var accountID uuid.UUID
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		var txErr error
		accountID, txErr = pr.GetOrCreateHolderAccount(
			ctx, tx, finance.AccountPromotionAllocation, promotionHolderType, sellerID, contractID,
		)
		return txErr
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("ensure promotion allocation account: %w", err)
	}
	return accountID, nil
}

// ApplyPromotionCreditToBudgetLocal applies available credit in a
// Finance-local transaction.
func (s *FinanceService) ApplyPromotionCreditToBudgetLocal(
	ctx context.Context,
	contractID uuid.UUID,
	sellerID uuid.UUID,
	budget int64,
) (int64, uuid.UUID, error) {
	if err := s.requireDB("ApplyPromotionCreditToBudgetLocal"); err != nil {
		return 0, uuid.Nil, err
	}
	var applied int64
	var allocationID uuid.UUID
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var txErr error
		applied, allocationID, txErr = s.ApplyPromotionCreditToBudget(ctx, tx, contractID, sellerID, budget)
		return txErr
	})
	if err != nil {
		return 0, uuid.Nil, err
	}
	return applied, allocationID, nil
}

// ReversePromotionCreditAllocationLocal returns an approval-time credit
// allocation to Kredit Promosi in a Finance-local transaction. It is used only
// when an approval process aborts before the contract transition commits.
func (s *FinanceService) ReversePromotionCreditAllocationLocal(
	ctx context.Context,
	contractID uuid.UUID,
	sellerID uuid.UUID,
	amount int64,
) error {
	if err := s.requireDB("ReversePromotionCreditAllocationLocal"); err != nil {
		return err
	}
	if contractID == uuid.Nil || sellerID == uuid.Nil || amount <= 0 {
		return fmt.Errorf("ReversePromotionCreditAllocationLocal: contract_id, seller_id and positive amount required")
	}
	pr, err := s.promotionRepo()
	if err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		applyKey := func(n int) string {
			if n == 0 {
				return fmt.Sprintf("promotion_credit_allocation_%s", contractID.String())
			}
			return fmt.Sprintf("promotion_credit_allocation_%s_reapply_%d", contractID.String(), n)
		}
		reverseKey := func(n int) string {
			if n == 0 {
				return fmt.Sprintf("promotion_credit_allocation_reversal_%s", contractID.String())
			}
			return fmt.Sprintf("promotion_credit_allocation_reversal_%s_%d", contractID.String(), n)
		}
		gen := -1
		for n := 0; n < 1000; n++ {
			applied, err := pr.TransactionExistsByKey(ctx, tx, applyKey(n))
			if err != nil {
				return fmt.Errorf("promotion credit reversal apply-check: %w", err)
			}
			if !applied {
				continue
			}
			reversed, err := pr.TransactionExistsByKey(ctx, tx, reverseKey(n))
			if err != nil {
				return fmt.Errorf("promotion credit reversal duplicate-check: %w", err)
			}
			if !reversed {
				gen = n
				break
			}
		}
		if gen < 0 {
			return nil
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
		creditID, err := s.ledgerRepo.GetOrCreateUserAccount(ctx, tx, finance.AccountPromotionCredit, sellerID)
		if err != nil {
			return fmt.Errorf("get/create promotion credit account: %w", err)
		}
		if _, err := s.ledgerRepo.GetAccountBalanceForUpdate(ctx, tx, creditID); err != nil {
			return fmt.Errorf("lock promotion credit balance: %w", err)
		}
		entries := []ledgerepo.Entry{
			{AccountID: allocationID, Amount: money.New(amount)},
			{AccountID: creditID, Amount: money.New(-amount)},
		}
		return s.postLedger(ctx, tx, "ReversePromotionCreditAllocation",
			reverseKey(gen), "promotion_credit_allocation_reversal", contractID, nil, nil, entries)
	})
}

// ReversePromotionContractFundingLocal reverses the active direct funding
// generation in a Finance-local transaction.
func (s *FinanceService) ReversePromotionContractFundingLocal(
	ctx context.Context,
	contractID uuid.UUID,
	sellerID uuid.UUID,
	amount int64,
) error {
	if err := s.requireDB("ReversePromotionContractFundingLocal"); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.ReversePromotionContractFundingTx(ctx, tx, contractID, sellerID, amount)
	})
}

// PromotionCreditBalance is the read-only Finance query contract for Kredit
// Promosi available balance.
func (s *FinanceService) PromotionCreditBalance(ctx context.Context, sellerID uuid.UUID) (int64, error) {
	if err := s.requireDB("PromotionCreditBalance"); err != nil {
		return 0, err
	}
	var balance int64
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		creditID, err := s.ledgerRepo.GetUserAccountID(ctx, tx, finance.AccountPromotionCredit, sellerID)
		if err != nil {
			if strings.Contains(err.Error(), "not found") {
				balance = 0
				return nil
			}
			return err
		}
		m, err := s.ledgerRepo.GetAccountBalance(ctx, tx, creditID)
		if err != nil {
			return err
		}
		balance = m.Int64()
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("read promotion credit balance: %w", err)
	}
	return balance, nil
}

// PromotionAllocationBalance is the read-only Finance query contract for a
// contract's PROMOTION_ALLOCATION balance.
func (s *FinanceService) PromotionAllocationBalance(
	ctx context.Context,
	contractID uuid.UUID,
	sellerID uuid.UUID,
) (int64, error) {
	if err := s.requireDB("PromotionAllocationBalance"); err != nil {
		return 0, err
	}
	pr, err := s.promotionRepo()
	if err != nil {
		return 0, err
	}
	var balance int64
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		accountID, err := pr.GetHolderAccountID(ctx, tx, finance.AccountPromotionAllocation, sellerID, contractID)
		if err != nil {
			if strings.Contains(err.Error(), "not found") {
				balance = 0
				return nil
			}
			return err
		}
		m, err := s.ledgerRepo.GetAccountBalance(ctx, tx, accountID)
		if err != nil {
			return err
		}
		balance = m.Int64()
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("read promotion allocation balance: %w", err)
	}
	return balance, nil
}

// PromotionAllocationBalanceByAccount is the read-only Finance query contract
// for an allocation account id (delivery/selection projections).
func (s *FinanceService) PromotionAllocationBalanceByAccount(
	ctx context.Context,
	accountID uuid.UUID,
) (int64, error) {
	if err := s.requireDB("PromotionAllocationBalanceByAccount"); err != nil {
		return 0, err
	}
	if accountID == uuid.Nil {
		return 0, nil
	}
	var balance int64
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		m, err := s.ledgerRepo.GetAccountBalance(ctx, tx, accountID)
		if err != nil {
			if strings.Contains(err.Error(), "not found") {
				balance = 0
				return nil
			}
			return err
		}
		balance = m.Int64()
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("read promotion allocation balance by account: %w", err)
	}
	return balance, nil
}

// RecordPromotionContractFundingLocal books direct contract funding in a
// Finance-local transaction.
func (s *FinanceService) RecordPromotionContractFundingLocal(
	ctx context.Context,
	contractID uuid.UUID,
	sellerID uuid.UUID,
	amount int64,
) error {
	if err := s.requireDB("RecordPromotionContractFundingLocal"); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.RecordPromotionContractFunding(ctx, tx, contractID, sellerID, amount)
	})
}

// RecordPromotionAllocationReleaseSplitLocal books the finalization release
// split in a Finance-local transaction.
func (s *FinanceService) RecordPromotionAllocationReleaseSplitLocal(
	ctx context.Context,
	contractID uuid.UUID,
	sellerID uuid.UUID,
	releaseToCredit int64,
	moveToRefundPending int64,
) error {
	if err := s.requireDB("RecordPromotionAllocationReleaseSplitLocal"); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.RecordPromotionAllocationReleaseSplit(
			ctx, tx, contractID, sellerID, releaseToCredit, moveToRefundPending,
		)
	})
}

// RecordPromotionLateCaptureRefundLocal books a refund liability in a
// Finance-local transaction.
func (s *FinanceService) RecordPromotionLateCaptureRefundLocal(
	ctx context.Context,
	paymentID uuid.UUID,
	contractID uuid.UUID,
	sellerID uuid.UUID,
	amount int64,
) error {
	if err := s.requireDB("RecordPromotionLateCaptureRefundLocal"); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.RecordPromotionLateCaptureRefund(ctx, tx, paymentID, contractID, sellerID, amount)
	})
}

// RecordBillingPaymentFeeRevenueLocal books the billing payment fee revenue in
// a Finance-local transaction.
func (s *FinanceService) RecordBillingPaymentFeeRevenueLocal(
	ctx context.Context,
	paymentID uuid.UUID,
	billingID uuid.UUID,
	serviceFeeAmount int64,
) error {
	if err := s.requireDB("RecordBillingPaymentFeeRevenueLocal"); err != nil {
		return err
	}
	if serviceFeeAmount <= 0 {
		return nil
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.RecordBillingPaymentFeeRevenue(ctx, tx, paymentID, billingID, serviceFeeAmount)
	})
}

// RecordQualifiedImpressionLocal books the QVI ledger charge in a
// Finance-owned local transaction. The qualified impression id is the
// idempotency identity of the movement; duplicate/recovery calls are no-ops
// and a conflicting ledger key is surfaced as an idempotency conflict.
func (s *FinanceService) RecordQualifiedImpressionLocal(
	ctx context.Context,
	qualifiedImpressionID uuid.UUID,
	promotionID uuid.UUID,
	sellerID uuid.UUID,
	charge int64,
) error {
	if err := s.requireDB("RecordQualifiedImpressionLocal"); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.RecordQualifiedImpression(ctx, tx, qualifiedImpressionID, promotionID, sellerID, charge)
	})
}
