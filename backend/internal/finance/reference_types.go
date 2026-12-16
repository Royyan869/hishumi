package finance

// Canonical ledger_transactions.reference_type values that can move the
// seller's SELLER_PAYABLE account. Keeping the classification here makes the
// earnings read model explicit and prevents a hidden whitelist from drifting
// when a new producer is added.
const (
	ReferenceTypeOrderRelease            = "order_release"
	ReferenceTypePartialRefundRelease    = "partial_refund_release"
	ReferenceTypeRefundReversal          = "refund_reversal"
	ReferenceTypeWithdrawalRequest       = "withdrawal_request"
	ReferenceTypeWithdrawalReject        = "withdrawal_reject"
	ReferenceTypeWithdrawalRestore       = "withdrawal_restore"
	ReferenceTypeWithdrawalFailureReturn = "WITHDRAWAL_FAIL_RETURN"
)

var sellerPayableEarningsCreditReferenceTypes = []string{
	ReferenceTypeOrderRelease,
	ReferenceTypePartialRefundRelease,
}

var sellerPayableEarningsDebitReferenceTypes = []string{
	// SELLER EARNINGS FINALITY (Owner decision, final): no post-release
	// refund_reversal debit may be created. This classification is retained
	// for historical rows only; production entry points reject post-release
	// acknowledgements fail-closed.
	ReferenceTypeRefundReversal,
}

var sellerPayableNonEarningsReferenceTypes = []string{
	ReferenceTypeWithdrawalRequest,
	ReferenceTypeWithdrawalReject,
	ReferenceTypeWithdrawalRestore,
	ReferenceTypeWithdrawalFailureReturn,
}

// SellerPayableEarningsCreditReferenceTypes returns the reference types whose
// SELLER_PAYABLE credits are seller earnings.
func SellerPayableEarningsCreditReferenceTypes() []string {
	return append([]string(nil), sellerPayableEarningsCreditReferenceTypes...)
}

// SELLER EARNINGS FINALITY (Owner decision, final): released seller earnings
// are FINAL, so this debit classification covers historical rows only —
// production entry points reject post-release acknowledgements fail-closed
// and no new SELLER_PAYABLE refund_reversal debit may be created.
// SellerPayableEarningsDebitReferenceTypes returns the reference types whose
// SELLER_PAYABLE debits reverse seller earnings.
func SellerPayableEarningsDebitReferenceTypes() []string {
	return append([]string(nil), sellerPayableEarningsDebitReferenceTypes...)
}

// SellerPayableNonEarningsReferenceTypes returns the reference types that move
// SELLER_PAYABLE for withdrawal lifecycle reasons only. They must never be
// counted as lifetime earnings.
func SellerPayableNonEarningsReferenceTypes() []string {
	return append([]string(nil), sellerPayableNonEarningsReferenceTypes...)
}

// SellerPayableClassifiedReferenceTypes returns every reference type that has
// been explicitly classified for SELLER_PAYABLE. The completeness test fails
// when a producer introduces a type outside this set.
func SellerPayableClassifiedReferenceTypes() []string {
	out := make([]string, 0, len(sellerPayableEarningsCreditReferenceTypes)+
		len(sellerPayableEarningsDebitReferenceTypes)+
		len(sellerPayableNonEarningsReferenceTypes))
	out = append(out, sellerPayableEarningsCreditReferenceTypes...)
	out = append(out, sellerPayableEarningsDebitReferenceTypes...)
	out = append(out, sellerPayableNonEarningsReferenceTypes...)
	return out
}
