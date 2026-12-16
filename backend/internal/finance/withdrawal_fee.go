package finance

import (
	"fmt"
)

// MinNetWithdrawalPayout is the owner-decided floor (Q3, S-2-R1) for the net
// amount that reaches the seller's bank on a successful withdrawal:
//
//	net_payout = gross_amount - fee_amount >= 10_000
//
// The unit is Rupiah integers (1 unit = Rp 1, no cents). The floor applies to
// the NET payout, not the gross request: a gross request that satisfies the
// withdrawal min/max range can still be rejected when the snapshot fee pulls
// the net below this floor.
const MinNetWithdrawalPayout int64 = 10_000

// WithdrawalFeeErrorKind distinguishes the ways a withdrawal fee snapshot can
// violate the canonical owner invariants (Q1–Q3, S-2-R1). Callers switch on
// Kind (or errors.As on *WithdrawalFeeError) to decide handling — e.g. a
// request-time rejection (400) versus a durable operator-review block —
// instead of string-matching messages.
type WithdrawalFeeErrorKind string

const (
	// WithdrawalFeeInvalidGross means gross_amount <= 0.
	WithdrawalFeeInvalidGross WithdrawalFeeErrorKind = "INVALID_GROSS_AMOUNT"
	// WithdrawalFeeNegative means fee_amount < 0.
	WithdrawalFeeNegative WithdrawalFeeErrorKind = "NEGATIVE_FEE"
	// WithdrawalFeeExceedsGross means fee_amount >= gross_amount, i.e. the
	// owner rule 0 <= fee < gross is violated (fee == gross and fee > gross
	// are both rejected; there is no zero-payout settlement).
	WithdrawalFeeExceedsGross WithdrawalFeeErrorKind = "FEE_EXCEEDS_GROSS"
	// WithdrawalFeeNetBelowMinimum means net_payout < MinNetWithdrawalPayout.
	WithdrawalFeeNetBelowMinimum WithdrawalFeeErrorKind = "NET_BELOW_MINIMUM"
)

// WithdrawalFeeError is the typed canonical fee validation failure.
type WithdrawalFeeError struct {
	Kind        WithdrawalFeeErrorKind
	GrossAmount int64
	FeeAmount   int64
	NetAmount   int64
}

func (e *WithdrawalFeeError) Error() string {
	switch e.Kind {
	case WithdrawalFeeInvalidGross:
		return fmt.Sprintf("withdrawal fee validation: gross_amount must be positive (got %d)", e.GrossAmount)
	case WithdrawalFeeNegative:
		return fmt.Sprintf("withdrawal fee validation: fee_amount must be non-negative (got %d)", e.FeeAmount)
	case WithdrawalFeeExceedsGross:
		return fmt.Sprintf("withdrawal fee validation: fee_amount (%d) must be less than gross_amount (%d)", e.FeeAmount, e.GrossAmount)
	case WithdrawalFeeNetBelowMinimum:
		return fmt.Sprintf("withdrawal fee validation: net_payout (%d) must be at least %d (gross=%d fee=%d)",
			e.NetAmount, MinNetWithdrawalPayout, e.GrossAmount, e.FeeAmount)
	default:
		return fmt.Sprintf("withdrawal fee validation: invalid fee (gross=%d fee=%d)", e.GrossAmount, e.FeeAmount)
	}
}

// ValidateWithdrawalFee enforces the single canonical owner fee policy
// (S-2-R1 Q1–Q3):
//
//	0 < gross_amount
//	0 <= fee_amount < gross_amount
//	net_payout = gross_amount - fee_amount >= MinNetWithdrawalPayout
//
// It returns the validated net payout. Integer arithmetic only (Rupiah
// integers, no floating point). The subtraction cannot overflow: it only runs
// after proving 0 <= fee < gross <= MaxInt64, so 0 < net <= gross.
//
// This is the ONLY authority for fee validity. money.Sub must NOT be used as
// a substitute: it only guards int64 overflow and happily produces negative
// nets for fee > gross. Every settlement path (request, manual completion,
// payout submission, gateway success) must call this before touching the
// ledger or the gateway.
func ValidateWithdrawalFee(grossAmount, feeAmount int64) (int64, error) {
	if grossAmount <= 0 {
		return 0, &WithdrawalFeeError{Kind: WithdrawalFeeInvalidGross, GrossAmount: grossAmount, FeeAmount: feeAmount}
	}
	if feeAmount < 0 {
		return 0, &WithdrawalFeeError{Kind: WithdrawalFeeNegative, GrossAmount: grossAmount, FeeAmount: feeAmount}
	}
	if feeAmount >= grossAmount {
		return 0, &WithdrawalFeeError{Kind: WithdrawalFeeExceedsGross, GrossAmount: grossAmount, FeeAmount: feeAmount}
	}
	net := grossAmount - feeAmount
	if net < MinNetWithdrawalPayout {
		return 0, &WithdrawalFeeError{Kind: WithdrawalFeeNetBelowMinimum, GrossAmount: grossAmount, FeeAmount: feeAmount, NetAmount: net}
	}
	return net, nil
}

// WithdrawalSettlementLeg is one canonical leg of the successful-withdrawal
// settlement journal. Amount uses the canonical ledger sign convention:
// positive = debit, negative = credit.
type WithdrawalSettlementLeg struct {
	// AccountType is a canonical system account name (Account* constants).
	AccountType string
	// Amount is the signed leg amount in Rupiah integers.
	Amount int64
}

// SettlementBlockedMarker is recorded at the head of withdrawals.failure_reason
// when a gateway confirms SUCCESS but the persisted fee snapshot is invalid,
// so settlement is durably blocked pending operator review. The marker makes
// the evidence write idempotent: replays and reconciliation cycles must not
// pile duplicate notes onto the row.
const SettlementBlockedMarker = "SETTLEMENT_BLOCKED_INVALID_FEE"

// BuildWithdrawalSettlementLegs is the SINGLE canonical builder for the
// successful-withdrawal settlement journal used by both settlement writers
// (FinanceService.RecordWithdrawalComplete and
// WebhookHandler.handleSuccessCallback). The economics are identical by
// construction:
//
//	DR WITHDRAWAL_COMMITTED   +gross_amount
//	CR PLATFORM_BANK          -net_payout
//	CR PLATFORM_REVENUE       -fee_amount
//
// Invariants: gross = net + fee, Σ(legs) = 0, no negative net, the fee is
// booked exactly once as platform revenue. Callers resolve AccountType to
// account IDs and wrap amounts in their ledger Entry type; the accounts,
// signs, amounts, and order are defined here and nowhere else.
func BuildWithdrawalSettlementLegs(grossAmount, feeAmount int64) ([]WithdrawalSettlementLeg, int64, error) {
	net, err := ValidateWithdrawalFee(grossAmount, feeAmount)
	if err != nil {
		return nil, 0, err
	}
	legs := []WithdrawalSettlementLeg{
		{AccountType: AccountWithdrawalCommitted, Amount: grossAmount},
		{AccountType: AccountPlatformBank, Amount: -net},
		{AccountType: AccountPlatformRevenue, Amount: -feeAmount},
	}
	return legs, net, nil
}
