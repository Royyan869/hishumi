package finance

// AccountClass represents the economic classification of a ledger account.
// This determines how debit/credit entries affect the account balance.
//
// CANONICAL SIGN ARCHITECTURE (Option A — account-aware normal-balance semantics):
//
//	Asset / Expense:  DR increases balance, CR decreases balance
//	Liability / Revenue / Equity:  CR increases balance, DR decreases balance
//
// All economic balances are stored as positive numbers (balance >= 0).
// CHECK(balance >= 0) remains valid for all account classes.
type AccountClass int

const (
	ClassAsset     AccountClass = iota // normal balance = Debit
	ClassLiability                     // normal balance = Credit
	ClassRevenue                       // normal balance = Credit
	ClassExpense                       // normal balance = Debit
	ClassEquity                        // normal balance = Credit
)

// AccountClassOf returns the canonical economic class for an account type string.
func AccountClassOf(accountType string) AccountClass {
	switch accountType {
	// Liabilities: clearing obligations, payables, staging, credits owed
	case AccountGatewayClearing, AccountSellerPayable,
		AccountWithdrawalPending, AccountWithdrawalCommitted,
		AccountBuyerRefundable,
		AccountPromotionCredit, AccountPromotionAllocation,
		AccountPromotionRefundPending:
		return ClassLiability
	// Revenue: platform income
	case AccountPlatformRevenue:
		return ClassRevenue
	// Assets: external bank cash
	case AccountPlatformBank:
		return ClassAsset
	// Synthetic reserve: backs clearing obligations (consumed at capture, replenished at settlement)
	case AccountBankSettlement:
		return ClassLiability
	default:
		return ClassAsset // safe default for unknown account types
	}
}

// DebitIncreasesBalance returns true if a debit entry (positive Amount)
// increases the economic balance for this account class.
func (c AccountClass) DebitIncreasesBalance() bool {
	return c == ClassAsset || c == ClassExpense
}

const (
	// System account types
	AccountGatewayClearing     = "GATEWAY_CLEARING"
	AccountSellerPayable       = "SELLER_PAYABLE"
	AccountPlatformRevenue     = "PLATFORM_REVENUE"
	AccountBankSettlement      = "BANK_SETTLEMENT"
	AccountWithdrawalPending   = "WITHDRAWAL_PENDING"
	AccountWithdrawalCommitted = "WITHDRAWAL_COMMITTED" // Admin-approved withdrawals ready for payout
	AccountPlatformBank        = "PLATFORM_BANK"

	// User account types
	AccountBuyerRefundable = "BUYER_REFUNDABLE" // Holds refunds due to buyer

	// Promotion account types.
	// PROMOTION_CREDIT is seller-owned, non-withdrawable Kredit Promosi. It is
	// funded ONLY by unused allocation released from a finalized Promotion. It
	// is NOT cash, NOT a top-up product, and NOT usable outside Promotion.
	// PROMOTION_ALLOCATION is the per-promotion allocation account scoped by
	// (seller, holder=promotion contract). It is NOT a second wallet: it is an
	// ordinary ledger account inside the immutable double-entry ledger.
	// PROMOTION_REFUND_PENDING is a seller-scoped liability for unused direct
	// payment that must be refunded. It is NOT Kredit Promosi and is never
	// available for Promotion allocation or seller withdrawal.
	AccountPromotionCredit        = "PROMOTION_CREDIT"
	AccountPromotionAllocation    = "PROMOTION_ALLOCATION"
	AccountPromotionRefundPending = "PROMOTION_REFUND_PENDING"
)
