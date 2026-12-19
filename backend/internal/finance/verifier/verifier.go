package verifier

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	paymentRepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Account struct {
	ID          uuid.UUID
	UserID      *uuid.UUID
	AccountType string
	Balance     int64
	// Holder scope (PROMOTION_ALLOCATION rows only, migration 000064).
	HolderType *string
	HolderID   *uuid.UUID
}

type LedgerTransaction struct {
	ID             uuid.UUID
	IdempotencyKey string
	ReferenceType  string
	ReferenceID    *uuid.UUID
	OrderID        *uuid.UUID
	PaymentID      *uuid.UUID
	TotalDebit     int64
	TotalCredit    int64
	CreatedAt      int64
}

type LedgerEntry struct {
	ID            uuid.UUID
	TransactionID uuid.UUID
	AccountID     uuid.UUID
	EntryType     string
	Amount        int64
	BalanceAfter  int64
	CreatedAt     int64
	RowOrder      string
	EntrySequence *int64
}

type Payment struct {
	ID            uuid.UUID
	ReferenceType string
	ReferenceID   uuid.UUID
	Status        string
	GrossAmount   int64
	TransactionID *string
	CreatedAt     time.Time
}

type Order struct {
	ID                    uuid.UUID
	BuyerID               uuid.UUID
	SellerID              uuid.UUID
	Status                string
	EscrowStatus          string // LIVE view of the canonical escrow row ("" = no escrow)
	Subtotal              int64
	ShippingTotal         int64
	CommissionAmount      int64
	BuyerFundedBaseAmount int64 // canonical buyer-funded escrow base = PD + S
	PaymentID             *uuid.UUID
}

type Withdrawal struct {
	ID        uuid.UUID
	SellerID  uuid.UUID
	Amount    int64
	FeeAmount int64
	Status    string
}

type Refund struct {
	ID                uuid.UUID
	OrderID           uuid.UUID
	BuyerID           uuid.UUID
	SellerID          uuid.UUID
	Status            string
	GatewayStatus     string
	RequestedAmount   int64
	FinalRefundAmount *int64
	RefundedAt        *time.Time
	CreatedAt         time.Time
}

type OutboxEvent struct {
	ID          uuid.UUID
	AggregateID uuid.UUID
	EventType   string
	Status      string
	Archive     bool
}

// PromotionContract is the promotion_contracts row projection the verifier
// needs to reconcile Qualified Impression charges against the immutable CPM
// pricing snapshot (Phase 3 boundary, migration 000066).
type PromotionContract struct {
	ID                  uuid.UUID
	SellerID            uuid.UUID
	Status              string
	CPMRupiah           int64
	AllocationAccountID uuid.UUID
}

// QualifiedImpression is the promotion_qualified_impressions row projection
// (immutable billable fact, migration 000066).
type QualifiedImpression struct {
	ID               uuid.UUID
	TicketID         uuid.UUID
	ContractID       uuid.UUID
	SequenceN        int64
	ChargeRupiah     int64
	ServerOccurredAt time.Time
}

type Snapshot struct {
	Accounts             []Account
	Transactions         []LedgerTransaction
	Entries              []LedgerEntry
	Payments             []Payment
	Orders               []Order
	Withdrawals          []Withdrawal
	Refunds              []Refund
	OutboxEvents         []OutboxEvent
	PromotionContracts   []PromotionContract
	QualifiedImpressions []QualifiedImpression
}

type Finding struct {
	Section string
	Code    string
	Detail  string
	Class   string
	Level   string
}

type SectionResult struct {
	Name     string
	Passed   bool
	Findings []Finding
}

type Report struct {
	Mode     Mode
	Sections []SectionResult
}

func (r Report) HasFailures() bool {
	for _, s := range r.Sections {
		if !s.Passed {
			return true
		}
	}
	return false
}

func (r Report) Format(title string) string {
	var b strings.Builder
	b.WriteString("============================================================\n")
	b.WriteString(title)
	b.WriteString("\n")
	b.WriteString("============================================================\n")
	b.WriteString(fmt.Sprintf("MODE: %s\n", r.Mode))
	for _, s := range r.Sections {
		status := "PASS"
		if !s.Passed {
			status = "FAIL"
		}
		b.WriteString(fmt.Sprintf("[%s] %s\n", status, s.Name))
		for _, f := range s.Findings {
			b.WriteString(fmt.Sprintf("  - %s [%s/%s]: %s\n", f.Code, f.Class, f.Level, f.Detail))
		}
	}
	if r.HasFailures() {
		b.WriteString("RESULT: FAIL\n")
	} else {
		b.WriteString("RESULT: PASS\n")
	}
	return b.String()
}

type Mode string

const (
	ModeStrict   Mode = "strict"
	ModeForensic Mode = "forensic"
)

func LoadSnapshot(ctx context.Context, pool *pgxpool.Pool) (*Snapshot, error) {
	s := &Snapshot{}
	var err error
	if s.Accounts, err = loadAccounts(ctx, pool); err != nil {
		return nil, err
	}
	if s.Transactions, err = loadTransactions(ctx, pool); err != nil {
		return nil, err
	}
	if s.Entries, err = loadEntries(ctx, pool); err != nil {
		return nil, err
	}
	if s.Payments, err = loadPayments(ctx, pool); err != nil {
		return nil, err
	}
	if s.Orders, err = loadOrders(ctx, pool); err != nil {
		return nil, err
	}
	if s.Withdrawals, err = loadWithdrawals(ctx, pool); err != nil {
		return nil, err
	}
	if s.Refunds, err = loadRefunds(ctx, pool); err != nil {
		return nil, err
	}
	if s.OutboxEvents, err = loadOutboxEvents(ctx, pool); err != nil {
		return nil, err
	}
	if s.PromotionContracts, err = loadPromotionContracts(ctx, pool); err != nil {
		return nil, err
	}
	if s.QualifiedImpressions, err = loadQualifiedImpressions(ctx, pool); err != nil {
		return nil, err
	}
	return s, nil
}

func Verify(snapshot *Snapshot, mode Mode) Report {
	v := newVerifier(snapshot, mode)
	return Report{
		Mode: mode,
		Sections: []SectionResult{
			v.checkDoubleEntryIntegrity(),
			v.checkAccountBalanceIntegrity(),
			v.checkSettlementReleaseInvariants(),
			v.checkWithdrawalInvariants(),
			v.checkRefundInvariants(),
			v.checkPromotionFinancialInvariants(),
			v.checkQualifiedImpressionReconciliation(),
			v.checkOutboxCorrelation(),
		},
	}
}

func BrokenFixtureReports() []struct {
	Name   string
	Report Report
} {
	fixtures := []struct {
		name     string
		snapshot *Snapshot
	}{
		{name: "unbalanced-ledger", snapshot: fixtureUnbalancedLedger()},
		{name: "missing-release", snapshot: fixtureMissingRelease()},
		{name: "duplicate-refund-reversal", snapshot: fixtureDuplicateRefundReversal()},
		{name: "negative-balance", snapshot: fixtureNegativeBalance()},
	}
	out := make([]struct {
		Name   string
		Report Report
	}, 0, len(fixtures))
	for _, f := range fixtures {
		out = append(out, struct {
			Name   string
			Report Report
		}{
			Name:   f.name,
			Report: Verify(f.snapshot, ModeStrict),
		})
	}
	return out
}

type verifier struct {
	mode              Mode
	snapshot          *Snapshot
	accountByID       map[uuid.UUID]Account
	txByID            map[uuid.UUID]LedgerTransaction
	entriesByTx       map[uuid.UUID][]LedgerEntry
	entriesByAccount  map[uuid.UUID][]LedgerEntry
	paymentByID       map[uuid.UUID]Payment
	orderByID         map[uuid.UUID]Order
	withdrawalByID    map[uuid.UUID]Withdrawal
	refundByID        map[uuid.UUID]Refund
	paymentCutover    *time.Time
	hasEntrySequence  bool
	outboxByTypeAndID map[string]map[uuid.UUID]int
}

func newVerifier(snapshot *Snapshot, mode Mode) *verifier {
	v := &verifier{
		mode:              mode,
		snapshot:          snapshot,
		accountByID:       make(map[uuid.UUID]Account),
		txByID:            make(map[uuid.UUID]LedgerTransaction),
		entriesByTx:       make(map[uuid.UUID][]LedgerEntry),
		entriesByAccount:  make(map[uuid.UUID][]LedgerEntry),
		paymentByID:       make(map[uuid.UUID]Payment),
		orderByID:         make(map[uuid.UUID]Order),
		withdrawalByID:    make(map[uuid.UUID]Withdrawal),
		refundByID:        make(map[uuid.UUID]Refund),
		outboxByTypeAndID: make(map[string]map[uuid.UUID]int),
	}
	for _, a := range snapshot.Accounts {
		v.accountByID[a.ID] = a
	}
	for _, tx := range snapshot.Transactions {
		v.txByID[tx.ID] = tx
		if tx.ReferenceType == "payment_settlement" {
			ts := time.Unix(tx.CreatedAt, 0).UTC()
			if v.paymentCutover == nil || ts.Before(*v.paymentCutover) {
				cutover := ts
				v.paymentCutover = &cutover
			}
		}
	}
	for _, e := range snapshot.Entries {
		v.entriesByTx[e.TransactionID] = append(v.entriesByTx[e.TransactionID], e)
		v.entriesByAccount[e.AccountID] = append(v.entriesByAccount[e.AccountID], e)
		if e.EntrySequence != nil {
			v.hasEntrySequence = true
		}
	}
	for _, p := range snapshot.Payments {
		v.paymentByID[p.ID] = p
	}
	for _, o := range snapshot.Orders {
		v.orderByID[o.ID] = o
	}
	for _, w := range snapshot.Withdrawals {
		v.withdrawalByID[w.ID] = w
	}
	for _, r := range snapshot.Refunds {
		v.refundByID[r.ID] = r
	}
	for _, e := range snapshot.OutboxEvents {
		if _, ok := v.outboxByTypeAndID[e.EventType]; !ok {
			v.outboxByTypeAndID[e.EventType] = make(map[uuid.UUID]int)
		}
		v.outboxByTypeAndID[e.EventType][e.AggregateID]++
	}
	return v
}

func (v *verifier) addFinding(res *SectionResult, class, code, detail string) {
	level := "error"
	if class == "historical_test_residue" || class == "verifier_false_positive" || class == "out_of_scope_event_expectation" || class == "missing_accounting_primitive" {
		if v.mode == ModeForensic {
			level = "warning"
		}
	}
	res.Findings = append(res.Findings, Finding{
		Section: res.Name,
		Code:    code,
		Detail:  detail,
		Class:   class,
		Level:   level,
	})
}

func (v *verifier) finalize(res *SectionResult) SectionResult {
	res.Passed = true
	for _, f := range res.Findings {
		if f.Level == "error" {
			res.Passed = false
			break
		}
	}
	return *res
}

func (v *verifier) checkDoubleEntryIntegrity() SectionResult {
	res := SectionResult{Name: "Double-Entry Integrity"}
	for _, tx := range v.snapshot.Transactions {
		entries := v.entriesByTx[tx.ID]
		if len(entries) == 0 {
			v.addFinding(&res, "real_invariant_bug", "tx_without_entries", fmt.Sprintf("ledger_transaction=%s idempotency_key=%s", tx.ID, tx.IdempotencyKey))
			continue
		}
		var debit, credit int64
		for _, e := range entries {
			if _, ok := v.accountByID[e.AccountID]; !ok {
				v.addFinding(&res, "real_invariant_bug", "orphan_entry_account", fmt.Sprintf("ledger_entry=%s transaction=%s missing_account=%s", e.ID, e.TransactionID, e.AccountID))
			}
			switch e.EntryType {
			case "debit":
				debit += e.Amount
			case "credit":
				credit += e.Amount
			default:
				v.addFinding(&res, "real_invariant_bug", "invalid_entry_type", fmt.Sprintf("ledger_entry=%s transaction=%s entry_type=%s", e.ID, e.TransactionID, e.EntryType))
			}
		}
		if debit != credit {
			v.addFinding(&res, "real_invariant_bug", "unbalanced_transaction", fmt.Sprintf("ledger_transaction=%s debit=%d credit=%d", tx.ID, debit, credit))
		}
		if tx.TotalDebit != 0 || tx.TotalCredit != 0 {
			if tx.TotalDebit != debit || tx.TotalCredit != credit {
				v.addFinding(&res, "real_invariant_bug", "stored_totals_mismatch", fmt.Sprintf("ledger_transaction=%s stored_debit=%d stored_credit=%d actual_debit=%d actual_credit=%d", tx.ID, tx.TotalDebit, tx.TotalCredit, debit, credit))
			}
		}
	}
	for _, e := range v.snapshot.Entries {
		if _, ok := v.txByID[e.TransactionID]; !ok {
			v.addFinding(&res, "real_invariant_bug", "orphan_entry_transaction", fmt.Sprintf("ledger_entry=%s missing_transaction=%s", e.ID, e.TransactionID))
		}
	}
	return v.finalize(&res)
}

func (v *verifier) checkAccountBalanceIntegrity() SectionResult {
	res := SectionResult{Name: "Account Balance Integrity"}
	for _, account := range v.snapshot.Accounts {
		if account.Balance < 0 {
			v.addFinding(&res, "real_invariant_bug", "negative_account_balance", fmt.Sprintf("account=%s type=%s balance=%d", account.ID, account.AccountType, account.Balance))
		}
		entries := append([]LedgerEntry(nil), v.entriesByAccount[account.ID]...)
		openingBalance, openingClass, ok := v.openingBalanceForAccount(account)
		if !ok {
			v.addFinding(&res, openingClass, "opening_balance_unknown", fmt.Sprintf("account=%s type=%s cannot derive canonical opening balance", account.ID, account.AccountType))
			continue
		}
		ambiguousOrdering := v.accountOrderingAmbiguous(entries)
		if ambiguousOrdering && !v.accountHasUsableSequence(entries) {
			v.addFinding(&res, "missing_accounting_primitive", "account_ordering_ambiguous", fmt.Sprintf("account=%s type=%s has duplicate created_at values and no ledger entry sequence", account.ID, account.AccountType))
			continue
		}
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].EntrySequence != nil && entries[j].EntrySequence != nil && *entries[i].EntrySequence != *entries[j].EntrySequence {
				return *entries[i].EntrySequence < *entries[j].EntrySequence
			}
			if entries[i].CreatedAt != entries[j].CreatedAt {
				return entries[i].CreatedAt < entries[j].CreatedAt
			}
			return entries[i].RowOrder < entries[j].RowOrder
		})
		running := openingBalance
		for _, e := range entries {
			signed := signedAmount(e, account.AccountType)
			running += signed
			if e.BalanceAfter != running {
				class := "real_invariant_bug"
				if openingClass == "missing_accounting_primitive" {
					class = openingClass
				}
				v.addFinding(&res, class, "balance_after_mismatch", fmt.Sprintf("account=%s entry=%s expected_balance_after=%d actual_balance_after=%d", account.ID, e.ID, running, e.BalanceAfter))
			}
			if e.BalanceAfter < 0 {
				v.addFinding(&res, "real_invariant_bug", "negative_balance_after", fmt.Sprintf("account=%s entry=%s balance_after=%d", account.ID, e.ID, e.BalanceAfter))
			}
		}
		if running != account.Balance {
			v.addFinding(&res, openingClass, "account_replay_mismatch", fmt.Sprintf("account=%s type=%s opening_balance=%d stored_balance=%d replayed_balance=%d", account.ID, account.AccountType, openingBalance, account.Balance, running))
		}
	}
	return v.finalize(&res)
}

func (v *verifier) checkSettlementReleaseInvariants() SectionResult {
	res := SectionResult{Name: "Settlement / Release Invariants"}

	paymentSettlementByPayment := make(map[uuid.UUID]int)
	orderReleaseByOrder := make(map[uuid.UUID]int)
	gatewayAccountIDs := v.systemAccountIDs(finance.AccountGatewayClearing)

	for _, tx := range v.snapshot.Transactions {
		switch tx.ReferenceType {
		case "payment_settlement":
			if tx.PaymentID != nil {
				paymentSettlementByPayment[*tx.PaymentID]++
			}
		case "order_release":
			if tx.OrderID != nil {
				orderReleaseByOrder[*tx.OrderID]++
			}
		}
	}

	for _, p := range v.snapshot.Payments {
		if p.ReferenceType != "order" {
			continue
		}
		// Settled = the canonical payment predicate (settlement or capture);
		// never a local status list.
		if paymentRepo.IsSettledStatus(p.Status) {
			if paymentSettlementByPayment[p.ID] != 1 {
				class := "real_invariant_bug"
				if v.paymentSettlementIsLegacyResidue(p) {
					class = "historical_test_residue"
				}
				v.addFinding(&res, class, "payment_settlement_count", fmt.Sprintf("payment=%s status=%s settlement_tx_count=%d", p.ID, p.Status, paymentSettlementByPayment[p.ID]))
			}
		}
	}

	for _, o := range v.snapshot.Orders {
		// A completed order, OR an order whose canonical escrow row is
		// released, must have exactly one order_release ledger transaction.
		if o.Status == "completed" || o.EscrowStatus == "released" {
			if orderReleaseByOrder[o.ID] != 1 {
				v.addFinding(&res, "real_invariant_bug", "order_release_count", fmt.Sprintf("order=%s status=%s escrow_status=%s release_tx_count=%d", o.ID, o.Status, o.EscrowStatus, orderReleaseByOrder[o.ID]))
			}
		}
	}

	type orderGatewayTally struct {
		settlement int64
		release    int64
		refund     int64
		actual     int64
	}
	tallies := make(map[uuid.UUID]*orderGatewayTally)
	for _, tx := range v.snapshot.Transactions {
		if tx.OrderID == nil {
			continue
		}
		t := tallies[*tx.OrderID]
		if t == nil {
			t = &orderGatewayTally{}
			tallies[*tx.OrderID] = t
		}
		for _, e := range v.entriesByTx[tx.ID] {
			if gatewayAccountIDs[e.AccountID] {
				t.actual += signedAmount(e, finance.AccountGatewayClearing)
				switch tx.ReferenceType {
				case "payment_settlement":
					t.settlement += signedAmount(e, finance.AccountGatewayClearing)
				case "order_release":
					t.release += -signedAmount(e, finance.AccountGatewayClearing)
				case "refund_reversal":
					t.refund += -signedAmount(e, finance.AccountGatewayClearing)
				}
			}
		}
	}
	for orderID, t := range tallies {
		expected := t.settlement - t.release - t.refund
		if t.actual != expected {
			v.addFinding(&res, "real_invariant_bug", "gateway_clearing_mismatch", fmt.Sprintf("order=%s actual_gateway_delta=%d settlement=%d release=%d refund=%d expected=%d", orderID, t.actual, t.settlement, t.release, t.refund, expected))
		}
	}
	return v.finalize(&res)
}

func (v *verifier) checkWithdrawalInvariants() SectionResult {
	res := SectionResult{Name: "Withdrawal Invariants"}

	requestCount := v.referenceTypeCount("withdrawal_request")
	commitCount := v.referenceTypeCount("withdrawal_commit")
	rejectCount := v.referenceTypeCount("withdrawal_reject")
	restoreCount := v.referenceTypeCount("withdrawal_restore")
	completeCount := v.referenceTypeCount("withdrawal_complete")
	settleCount := v.referenceTypeCount("WITHDRAWAL_SETTLE")
	failReturnCount := v.referenceTypeCount("WITHDRAWAL_FAIL_RETURN")

	accountTypeByID := make(map[uuid.UUID]string, len(v.snapshot.Accounts))
	for _, a := range v.snapshot.Accounts {
		accountTypeByID[a.ID] = a.AccountType
	}

	var expectedPending int64
	var expectedCommitted int64

	for _, w := range v.snapshot.Withdrawals {
		switch w.Status {
		case "REQUESTED":
			expectedPending += w.Amount
			if requestCount[w.ID] != 1 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_request_count", fmt.Sprintf("withdrawal=%s status=REQUESTED request_tx_count=%d", w.ID, requestCount[w.ID]))
			} else {
				if tx := v.findTransaction("withdrawal_request", w.ID); tx != nil {
					entries := v.entriesByTx[tx.ID]
					if len(entries) != 2 {
						v.addFinding(&res, "real_invariant_bug", "withdrawal_request_entry_count", fmt.Sprintf("withdrawal=%s withdrawal_request entries=%d want 2", w.ID, len(entries)))
					} else {
						var sellerFound, pendingFound bool
						for _, e := range entries {
							t := accountTypeByID[e.AccountID]
							signed := signedAmount(e, t)
							if t == finance.AccountSellerPayable && e.EntryType == "debit" && e.Amount == w.Amount && signed == -w.Amount {
								sellerFound = true
							}
							if t == finance.AccountWithdrawalPending && e.EntryType == "credit" && e.Amount == w.Amount && signed == w.Amount {
								pendingFound = true
							}
						}
						if !sellerFound || !pendingFound {
							v.addFinding(&res, "real_invariant_bug", "withdrawal_request_direction", fmt.Sprintf("withdrawal=%s SELLER_PAYABLE debit +amount / WITHDRAWAL_PENDING credit +amount not matched", w.ID))
						}
					}
				}
			}
		case "PROCESSING":
			expectedCommitted += w.Amount
			if commitCount[w.ID] != 1 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_commit_count", fmt.Sprintf("withdrawal=%s status=PROCESSING commit_tx_count=%d", w.ID, commitCount[w.ID]))
			}
			if requestCount[w.ID] != 1 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_request_count_for_processing", fmt.Sprintf("withdrawal=%s status=PROCESSING request_tx_count=%d want 1", w.ID, requestCount[w.ID]))
			}
		case "AWAITING_APPROVAL", "SUBMITTED", "SETTLING", "SUBMISSION_UNCERTAIN":
			expectedCommitted += w.Amount
			if commitCount[w.ID] != 1 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_commit_count", fmt.Sprintf("withdrawal=%s status=%s commit_tx_count=%d", w.ID, w.Status, commitCount[w.ID]))
			}
			if settleCount[w.ID] != 0 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_settle_unexpected", fmt.Sprintf("withdrawal=%s status=%s settle_tx_count=%d want 0", w.ID, w.Status, settleCount[w.ID]))
			}
			if failReturnCount[w.ID] != 0 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_fail_return_unexpected", fmt.Sprintf("withdrawal=%s status=%s fail_return_tx_count=%d want 0", w.ID, w.Status, failReturnCount[w.ID]))
			}
		case "SETTLED":
			if settleCount[w.ID] != 1 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_settle_count", fmt.Sprintf("withdrawal=%s status=SETTLED settle_tx_count=%d want 1", w.ID, settleCount[w.ID]))
			} else {
				tx := v.findTransaction("WITHDRAWAL_SETTLE", w.ID)
				if tx != nil {
					entries := v.entriesByTx[tx.ID]
					var wcFound, pbFound, prFound bool
					var pbAmt, prAmt int64
					for _, e := range entries {
						t := accountTypeByID[e.AccountID]
						switch t {
						case finance.AccountWithdrawalCommitted:
							if e.EntryType == "debit" && e.Amount == w.Amount {
								wcFound = true
							}
						case finance.AccountPlatformBank:
							if e.EntryType == "credit" {
								pbFound = true
								pbAmt = e.Amount
							}
						case finance.AccountPlatformRevenue:
							if e.EntryType == "credit" {
								prFound = true
								prAmt = e.Amount
							}
						}
					}
					if !wcFound {
						v.addFinding(&res, "real_invariant_bug", "withdrawal_settle_wc_direction", fmt.Sprintf("withdrawal=%s WITHDRAWAL_COMMITTED debit +amount not found", w.ID))
					}
					if !pbFound || !prFound {
						v.addFinding(&res, "real_invariant_bug", "withdrawal_settle_pb_pr_direction", fmt.Sprintf("withdrawal=%s PLATFORM_BANK credit / PLATFORM_REVENUE credit not found pb=%v pr=%v", w.ID, pbFound, prFound))
					} else if pbAmt+prAmt != w.Amount {
						v.addFinding(&res, "real_invariant_bug", "withdrawal_settle_amount_mismatch", fmt.Sprintf("withdrawal=%s pb_amt=%d pr_amt=%d sum=%d want %d", w.ID, pbAmt, prAmt, pbAmt+prAmt, w.Amount))
					}
					if w.FeeAmount < 0 || w.FeeAmount >= w.Amount {
						// fee sanity already enforced at production; just ensure pr matches fee when loaded
						if prAmt != w.FeeAmount && w.FeeAmount != 0 {
							v.addFinding(&res, "real_invariant_bug", "withdrawal_settle_fee_mismatch", fmt.Sprintf("withdrawal=%s pr_amt=%d feeAmount=%d", w.ID, prAmt, w.FeeAmount))
						}
					} else if prAmt != w.FeeAmount {
						v.addFinding(&res, "real_invariant_bug", "withdrawal_settle_fee_mismatch", fmt.Sprintf("withdrawal=%s pr_amt=%d feeAmount=%d", w.ID, prAmt, w.FeeAmount))
					}
				}
			}
		case "COMPLETED":
			if completeCount[w.ID] != 1 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_complete_count", fmt.Sprintf("withdrawal=%s status=COMPLETED complete_tx_count=%d want 1", w.ID, completeCount[w.ID]))
			} else {
				tx := v.findTransaction("withdrawal_complete", w.ID)
				if tx != nil {
					entries := v.entriesByTx[tx.ID]
					var wcFound, pbFound, prFound bool
					var pbAmt, prAmt int64
					for _, e := range entries {
						t := accountTypeByID[e.AccountID]
						switch t {
						case finance.AccountWithdrawalCommitted:
							if e.EntryType == "debit" && e.Amount == w.Amount {
								wcFound = true
							}
						case finance.AccountPlatformBank:
							if e.EntryType == "credit" {
								pbFound = true
								pbAmt = e.Amount
							}
						case finance.AccountPlatformRevenue:
							if e.EntryType == "credit" {
								prFound = true
								prAmt = e.Amount
							}
						}
					}
					if !wcFound {
						v.addFinding(&res, "real_invariant_bug", "withdrawal_complete_wc_direction", fmt.Sprintf("withdrawal=%s WITHDRAWAL_COMMITTED debit +amount not found", w.ID))
					}
					if !pbFound || !prFound {
						v.addFinding(&res, "real_invariant_bug", "withdrawal_complete_pb_pr_direction", fmt.Sprintf("withdrawal=%s PLATFORM_BANK/PR not found", w.ID))
					} else if pbAmt+prAmt != w.Amount {
						v.addFinding(&res, "real_invariant_bug", "withdrawal_complete_amount_mismatch", fmt.Sprintf("withdrawal=%s pb=%d pr=%d sum=%d want %d", w.ID, pbAmt, prAmt, pbAmt+prAmt, w.Amount))
					}
					if prAmt != w.FeeAmount {
						v.addFinding(&res, "real_invariant_bug", "withdrawal_complete_fee_mismatch", fmt.Sprintf("withdrawal=%s pr_amt=%d fee=%d", w.ID, prAmt, w.FeeAmount))
					}
				}
			}
		case "FAILED_RETRYABLE":
			expectedCommitted += w.Amount
			if failReturnCount[w.ID] != 0 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_fail_return_unexpected_for_retryable", fmt.Sprintf("withdrawal=%s status=FAILED_RETRYABLE fail_return_tx_count=%d want 0", w.ID, failReturnCount[w.ID]))
			}
			if settleCount[w.ID] != 0 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_settle_unexpected_for_retryable", fmt.Sprintf("withdrawal=%s status=FAILED_RETRYABLE settle_tx_count=%d want 0", w.ID, settleCount[w.ID]))
			}
		case "FAILED_FINAL":
			if failReturnCount[w.ID] != 1 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_fail_return_count", fmt.Sprintf("withdrawal=%s status=FAILED_FINAL fail_return_tx_count=%d want 1", w.ID, failReturnCount[w.ID]))
			} else {
				tx := v.findTransaction("WITHDRAWAL_FAIL_RETURN", w.ID)
				if tx != nil {
					entries := v.entriesByTx[tx.ID]
					if len(entries) != 2 {
						v.addFinding(&res, "real_invariant_bug", "withdrawal_fail_return_entry_count", fmt.Sprintf("withdrawal=%s entries=%d want 2", w.ID, len(entries)))
					} else {
						var wcFound, spFound bool
						for _, e := range entries {
							t := accountTypeByID[e.AccountID]
							if t == finance.AccountWithdrawalCommitted && e.EntryType == "debit" && e.Amount == w.Amount {
								wcFound = true
							}
							if t == finance.AccountSellerPayable && e.EntryType == "credit" && e.Amount == w.Amount {
								spFound = true
							}
						}
						if !wcFound || !spFound {
							v.addFinding(&res, "real_invariant_bug", "withdrawal_fail_return_direction", fmt.Sprintf("withdrawal=%s WC debit +amount / SP credit +amount not matched wc=%v sp=%v", w.ID, wcFound, spFound))
						}
					}
				}
			}
			if settleCount[w.ID] != 0 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_settle_unexpected_for_failed_final", fmt.Sprintf("withdrawal=%s status=FAILED_FINAL settle_tx_count=%d want 0", w.ID, settleCount[w.ID]))
			}
		case "FAILED":
			pathCount := rejectCount[w.ID] + restoreCount[w.ID]
			if pathCount != 1 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_reject_restore_count", fmt.Sprintf("withdrawal=%s status=FAILED reject_tx_count=%d restore_tx_count=%d want 1", w.ID, rejectCount[w.ID], restoreCount[w.ID]))
			}
		case "PILOT_BLOCKED":
			expectedCommitted += w.Amount
			if commitCount[w.ID] != 1 {
				v.addFinding(&res, "real_invariant_bug", "withdrawal_commit_count_for_pilot_blocked", fmt.Sprintf("withdrawal=%s status=PILOT_BLOCKED commit_tx_count=%d want 1", w.ID, commitCount[w.ID]))
			}
		default:
			v.addFinding(&res, "real_invariant_bug", "unknown_withdrawal_status", fmt.Sprintf("withdrawal=%s status=%s", w.ID, w.Status))
		}
	}

	pendingBalance := v.systemBalance(finance.AccountWithdrawalPending)
	committedBalance := v.systemBalance(finance.AccountWithdrawalCommitted)
	if pendingBalance != expectedPending {
		v.addFinding(&res, "real_invariant_bug", "withdrawal_pending_balance_mismatch", fmt.Sprintf("WITHDRAWAL_PENDING stored=%d expected=%d", pendingBalance, expectedPending))
	}
	if committedBalance != expectedCommitted {
		v.addFinding(&res, "real_invariant_bug", "withdrawal_committed_balance_mismatch", fmt.Sprintf("WITHDRAWAL_COMMITTED stored=%d expected=%d", committedBalance, expectedCommitted))
	}
	return v.finalize(&res)
}

func (v *verifier) checkRefundInvariants() SectionResult {
	res := SectionResult{Name: "Refund Invariants"}

	refundTxs := v.referenceTypeCount("refund_reversal")
	accountTypeByID := make(map[uuid.UUID]string, len(v.snapshot.Accounts))
	for _, a := range v.snapshot.Accounts {
		accountTypeByID[a.ID] = a.AccountType
	}
	refundsByOrder := make(map[uuid.UUID][]Refund)
	for _, r := range v.snapshot.Refunds {
		refundsByOrder[r.OrderID] = append(refundsByOrder[r.OrderID], r)
	}
	for orderID := range refundsByOrder {
		sort.Slice(refundsByOrder[orderID], func(i, j int) bool {
			li := refundOrderingTime(refundsByOrder[orderID][i])
			lj := refundOrderingTime(refundsByOrder[orderID][j])
			if !li.Equal(lj) {
				return li.Before(lj)
			}
			return refundsByOrder[orderID][i].ID.String() < refundsByOrder[orderID][j].ID.String()
		})
	}
	previousByRefund := make(map[uuid.UUID]int64, len(v.snapshot.Refunds))
	for orderID, refunds := range refundsByOrder {
		var cumulative int64
		for _, refund := range refunds {
			previousByRefund[refund.ID] = cumulative
			if refundSettledOnGateway(refund) {
				if refund.FinalRefundAmount != nil {
					cumulative += *refund.FinalRefundAmount
				}
			}
		}
		_ = orderID
	}

	for _, r := range v.snapshot.Refunds {
		order, ok := v.orderByID[r.OrderID]
		if !ok {
			res.Findings = append(res.Findings, Finding{
				Section: res.Name,
				Code:    "refund_missing_order",
				Detail:  fmt.Sprintf("refund=%s order=%s", r.ID, r.OrderID),
				Class:   "real_invariant_bug",
				Level:   "error",
			})
			continue
		}
		// CANONICAL BUYER-FUNDED ESCROW BASE: orderGross = buyer_funded_base_amount
		// = PD + S. orders.escrow_amount is NOT authoritative (never persisted).
		// FAIL CLOSED: no fallback to the undiscounted P + S. An order without a
		// persisted buyer-funded base is reported as a finding, not masked.
		orderGross := order.BuyerFundedBaseAmount
		if orderGross <= 0 {
			v.addFinding(&res, "real_invariant_bug", "order_invalid_base", fmt.Sprintf("order=%s buyer_funded_base_amount=%d", order.ID, orderGross))
			continue
		}
		if r.RequestedAmount > orderGross {
			v.addFinding(&res, "real_invariant_bug", "refund_requested_exceeds_order", fmt.Sprintf("refund=%s requested_amount=%d order_escrow=%d", r.ID, r.RequestedAmount, orderGross))
		}
		if r.FinalRefundAmount != nil && *r.FinalRefundAmount > orderGross {
			v.addFinding(&res, "real_invariant_bug", "refund_final_exceeds_order", fmt.Sprintf("refund=%s final_refund_amount=%d order_escrow=%d", r.ID, *r.FinalRefundAmount, orderGross))
		}
		if refundSettledOnGateway(r) {
			if refundTxs[r.ID] != 1 {
				v.addFinding(&res, "real_invariant_bug", "refund_reversal_count", fmt.Sprintf("refund=%s status=%s gateway_status=%s refund_reversal_tx_count=%d", r.ID, r.Status, r.GatewayStatus, refundTxs[r.ID]))
				continue
			}
		} else {
			continue
		}

		tx := v.findTransaction("refund_reversal", r.ID)
		if tx == nil {
			continue
		}
		if r.FinalRefundAmount == nil {
			v.addFinding(&res, "real_invariant_bug", "refund_success_missing_final_amount", fmt.Sprintf("refund=%s", r.ID))
			continue
		}
		previouslyRefunded := previousByRefund[r.ID]
		if previouslyRefunded+*r.FinalRefundAmount > orderGross {
			v.addFinding(&res, "real_invariant_bug", "cumulative_refund_exceeds_order", fmt.Sprintf("order=%s refund=%s previous=%d refund_amount=%d order_gross=%d", r.OrderID, r.ID, previouslyRefunded, *r.FinalRefundAmount, orderGross))
			continue
		}
		// CANONICAL COMMISSION CONVERGENCE: the commission denominator is
		// PD = BuyerFundedBase - Shipping (product-only, discounted buyer
		// base minus shipping), NOT EscrowAmount and NOT a dead discount
		// column. This matches refund_math.go / refund_gateway.go.
		// PD = base − S is the only canonical derivation; FAIL CLOSED with a
		// finding instead of falling back to Subtotal (P).
		pd := order.BuyerFundedBaseAmount - order.ShippingTotal
		if pd <= 0 {
			v.addFinding(&res, "real_invariant_bug", "order_invalid_pd", fmt.Sprintf("order=%s pd=%d", order.ID, pd))
			continue
		}
		expectedCommissionBefore := verifierProportionalCommissionPD(previouslyRefunded, order.CommissionAmount, pd)
		expectedCommissionAfter := verifierProportionalCommissionPD(previouslyRefunded+*r.FinalRefundAmount, order.CommissionAmount, pd)
		expectedCommissionComponent := expectedCommissionAfter - expectedCommissionBefore
		expectedSellerComponent := *r.FinalRefundAmount - expectedCommissionComponent
		entries := v.entriesByTx[tx.ID]
		var gatewayDelta int64
		var sellerDelta int64
		var platformDelta int64
		var bankDelta int64
		for _, e := range entries {
			acctType := accountTypeByID[e.AccountID]
			switch acctType {
			case finance.AccountGatewayClearing:
				gatewayDelta += signedAmount(e, acctType)
			case finance.AccountSellerPayable:
				sellerDelta += signedAmount(e, acctType)
			case finance.AccountPlatformRevenue:
				platformDelta += signedAmount(e, acctType)
			case finance.AccountBankSettlement:
				bankDelta += signedAmount(e, acctType)
			}
		}

		beforeRelease := gatewayDelta != 0
		if beforeRelease {
			if gatewayDelta != -*r.FinalRefundAmount {
				v.addFinding(&res, "real_invariant_bug", "before_release_gateway_mismatch", fmt.Sprintf("refund=%s gateway=%d expected=%d", r.ID, gatewayDelta, -*r.FinalRefundAmount))
			}
			if sellerDelta != 0 || platformDelta != 0 || bankDelta != 0 {
				v.addFinding(&res, "real_invariant_bug", "before_release_touched_seller_or_platform", fmt.Sprintf("refund=%s gateway=%d seller=%d platform=%d bank=%d", r.ID, gatewayDelta, sellerDelta, platformDelta, bankDelta))
			}
		} else {
			expectedSellerDelta := -expectedSellerComponent
			expectedPlatformDelta := -expectedCommissionComponent
			if sellerDelta == 0 && bankDelta == 0 {
				v.addFinding(&res, "real_invariant_bug", "after_release_missing_seller_reversal", fmt.Sprintf("refund=%s seller_delta=0 bank_delta=0", r.ID))
			}
			if platformDelta != expectedPlatformDelta {
				v.addFinding(&res, "real_invariant_bug", "after_release_platform_mismatch", fmt.Sprintf("refund=%s platform_delta=%d expected=%d", r.ID, platformDelta, expectedPlatformDelta))
			}
			if sellerDelta != expectedSellerDelta {
				v.addFinding(&res, "real_invariant_bug", "after_release_seller_mismatch", fmt.Sprintf("refund=%s seller_delta=%d expected=%d", r.ID, sellerDelta, expectedSellerDelta))
			}
		}
	}
	return v.finalize(&res)
}

func refundOrderingTime(r Refund) time.Time {
	if r.RefundedAt != nil {
		return *r.RefundedAt
	}
	return r.CreatedAt
}

// verifierProportionalCommissionPD computes the product-proportional commission
// reversal for a cumulative refunded amount, using the CANONICAL denominator
// PD = buyer_funded_base_amount − shipping_total (never Subtotal/P and never a
// discount column, which orders does not persist). This mirrors
// refund_math.go's proportionalFloor
// (floor division) so the verifier checks ledger entries against the same
// allocation the refund pipeline actually posts. It is a derived expectation,
// NOT a commission identity — the identity is order.CommissionAmount.
func verifierProportionalCommissionPD(amount int64, orderCommission int64, pd int64) int64 {
	if amount <= 0 || orderCommission <= 0 || pd <= 0 {
		return 0
	}
	return (amount * orderCommission) / pd
}

// promotionReferenceAllowedAccounts maps each promotion ledger reference type
// to the ONLY account types its canonical double-entry may touch
// (promotion_finance.go, migration 000064). Any other account in one of these
// transactions is an illegal financial flow (e.g. a top-up booking platform
// revenue, or an allocation drawn from an account other than PROMOTION_CREDIT).
var promotionReferenceAllowedAccounts = map[string]map[string]bool{
	"promotion_contract_funding": {
		finance.AccountBankSettlement:      true,
		finance.AccountPromotionAllocation: true,
	},
	"promotion_contract_funding_reversal": {
		finance.AccountBankSettlement:      true,
		finance.AccountPromotionAllocation: true,
	},
	"promotion_credit_allocation": {
		finance.AccountPromotionCredit:     true,
		finance.AccountPromotionAllocation: true,
	},
	"promotion_credit_allocation_reversal": {
		finance.AccountPromotionCredit:     true,
		finance.AccountPromotionAllocation: true,
	},
	"promotion_qi": {
		finance.AccountPromotionAllocation: true,
		finance.AccountPlatformRevenue:     true,
	},
	"promotion_allocation_release": {
		finance.AccountPromotionAllocation:    true,
		finance.AccountPromotionCredit:        true,
		finance.AccountPromotionRefundPending: true,
	},
	"promotion_late_capture_refund": {
		finance.AccountBankSettlement:         true,
		finance.AccountPromotionRefundPending: true,
	},
	"promotion_refund_settlement": {
		finance.AccountPromotionRefundPending: true,
		finance.AccountPlatformBank:           true,
	},
}

// checkPromotionFinancialInvariants validates that the promotion account
// types (PROMOTION_CREDIT, PROMOTION_ALLOCATION) are structurally sound and
// that every promotion ledger transaction follows its canonical financial
// shape. It proves the verifier UNDERSTANDS the promotion primitives (no
// "unknown accounting primitive") and that no accidental competing financial
// authority exists (allocation is ledger-state, not a second balance authority).
func (v *verifier) checkPromotionFinancialInvariants() SectionResult {
	res := SectionResult{Name: "Promotion Financial Invariants"}

	typeByID := make(map[uuid.UUID]string, len(v.snapshot.Accounts))
	for _, a := range v.snapshot.Accounts {
		typeByID[a.ID] = a.AccountType
		switch a.AccountType {
		case finance.AccountPromotionCredit:
			if a.UserID == nil {
				v.addFinding(&res, "real_invariant_bug", "promotion_credit_system_account",
					fmt.Sprintf("account=%s PROMOTION_CREDIT must be seller-owned (user_id IS NULL)", a.ID))
			}
		case finance.AccountPromotionRefundPending:
			if a.UserID == nil {
				v.addFinding(&res, "real_invariant_bug", "promotion_refund_pending_system_account",
					fmt.Sprintf("account=%s PROMOTION_REFUND_PENDING must be seller-owned (user_id IS NULL)", a.ID))
			}
		case finance.AccountPromotionAllocation:
			if a.UserID == nil || a.HolderID == nil {
				v.addFinding(&res, "real_invariant_bug", "allocation_account_missing_scope",
					fmt.Sprintf("account=%s PROMOTION_ALLOCATION must be user+holder scoped (user_id and holder_id required)", a.ID))
			}
		}
	}

	for _, tx := range v.snapshot.Transactions {
		allowed, isPromotionRef := promotionReferenceAllowedAccounts[tx.ReferenceType]
		if !isPromotionRef {
			continue
		}
		for _, e := range v.entriesByTx[tx.ID] {
			acctType, ok := typeByID[e.AccountID]
			if !ok {
				// Orphan-entry accounts are reported by Double-Entry Integrity.
				continue
			}
			if !allowed[acctType] {
				v.addFinding(&res, "real_invariant_bug", "promotion_reference_illegal_account",
					fmt.Sprintf("transaction=%s reference_type=%s touches account_type=%s account=%s (allowed: %s)",
						tx.ID, tx.ReferenceType, acctType, e.AccountID, sortedMapKeys(allowed)))
			}
		}
	}
	return v.finalize(&res)
}

// checkQualifiedImpressionReconciliation proves the Phase 3 exact-once
// financial delivery invariant (migration 000066) against canonical data:
//
//	Qualified Impression  ↔  CPM arithmetic (contract snapshot)
//	        ↔  ledger charge (promotion_qi transaction)
//	        ↔  PROMOTION_ALLOCATION movement
//
// Rules proven:
//   - each billable QI (charge > 0) has EXACTLY one promotion_qi ledger
//     transaction whose charge equals the QI's charge_rupiah
//   - a zero-charge QI (Phase 1 cumulative rounding) has NO ledger
//     transaction (no illegal zero-amount money movement)
//   - a promotion_qi ledger charge always corresponds to an existing QI
//     (no charge without a Qualified Impression)
//   - one ticket produces at most one QI (DB UNIQUE re-proven here)
//   - per contract, QI sequence is contiguous 1..maxN and each charge equals
//     finance.PromotionCharge(N, contract CPM snapshot); cumulative QI
//     charges equal the contract allocation's promotion_qi movement
//   - allocation balance never negative (also enforced structurally by the
//     financial_accounts.balance >= 0 CHECK and Account Balance Integrity)
func (v *verifier) checkQualifiedImpressionReconciliation() SectionResult {
	res := SectionResult{Name: "Qualified Impression Reconciliation"}

	contractByID := make(map[uuid.UUID]PromotionContract, len(v.snapshot.PromotionContracts))
	for _, c := range v.snapshot.PromotionContracts {
		contractByID[c.ID] = c
	}

	qiByTicket := make(map[uuid.UUID]int)
	qisByContract := make(map[uuid.UUID][]QualifiedImpression)
	qiByID := make(map[uuid.UUID]bool)
	for _, qi := range v.snapshot.QualifiedImpressions {
		qiByTicket[qi.TicketID]++
		qisByContract[qi.ContractID] = append(qisByContract[qi.ContractID], qi)
		qiByID[qi.ID] = true
		if qi.SequenceN <= 0 {
			v.addFinding(&res, "real_invariant_bug", "qi_sequence_non_positive",
				fmt.Sprintf("qualified_impression=%s contract=%s sequence_n=%d", qi.ID, qi.ContractID, qi.SequenceN))
		}
		if qi.ChargeRupiah < 0 {
			v.addFinding(&res, "real_invariant_bug", "qi_negative_charge",
				fmt.Sprintf("qualified_impression=%s charge_rupiah=%d", qi.ID, qi.ChargeRupiah))
		}
		if _, ok := contractByID[qi.ContractID]; !ok {
			v.addFinding(&res, "real_invariant_bug", "qi_missing_contract",
				fmt.Sprintf("qualified_impression=%s references unknown contract=%s", qi.ID, qi.ContractID))
		}
	}

	// One ticket -> at most one Qualified Impression (structural invariant).
	for ticketID, count := range qiByTicket {
		if count != 1 {
			v.addFinding(&res, "real_invariant_bug", "qi_duplicate_ticket",
				fmt.Sprintf("ticket=%s qualified_impression_count=%d (must be 1)", ticketID, count))
		}
	}

	// Ledger correlation: reference_id of every promotion_qi transaction is a
	// real QI, and the QI's charge exactly matches its ledger allocation
	// movement (zero-charge QIs have no ledger movement).
	typeByID := make(map[uuid.UUID]string, len(v.snapshot.Accounts))
	for _, a := range v.snapshot.Accounts {
		typeByID[a.ID] = a.AccountType
	}
	promotionQiTxByRef := make(map[uuid.UUID]int)
	promotionQiChargeByRef := make(map[uuid.UUID]int64)
	for _, tx := range v.snapshot.Transactions {
		if tx.ReferenceType != "promotion_qi" || tx.ReferenceID == nil {
			continue
		}
		promotionQiTxByRef[*tx.ReferenceID]++
		if !qiByID[*tx.ReferenceID] {
			v.addFinding(&res, "real_invariant_bug", "ledger_charge_without_qi",
				fmt.Sprintf("promotion_qi ledger_transaction=%s references unknown qualified_impression=%s (no charge without a Qualified Impression)", tx.ID, *tx.ReferenceID))
		}
		for _, e := range v.entriesByTx[tx.ID] {
			if typeByID[e.AccountID] == finance.AccountPromotionAllocation {
				promotionQiChargeByRef[*tx.ReferenceID] += signedAmount(e, finance.AccountPromotionAllocation)
			}
		}
	}
	for _, qi := range v.snapshot.QualifiedImpressions {
		txCount := promotionQiTxByRef[qi.ID]
		ledgerCharge := -promotionQiChargeByRef[qi.ID]
		if qi.ChargeRupiah > 0 {
			if txCount != 1 {
				v.addFinding(&res, "real_invariant_bug", "qi_ledger_tx_count",
					fmt.Sprintf("qualified_impression=%s charge=%d ledger_tx_count=%d (must be exactly 1)", qi.ID, qi.ChargeRupiah, txCount))
			} else if ledgerCharge != qi.ChargeRupiah {
				v.addFinding(&res, "real_invariant_bug", "qi_ledger_charge_mismatch",
					fmt.Sprintf("qualified_impression=%s stored_charge=%d ledger_charge=%d", qi.ID, qi.ChargeRupiah, ledgerCharge))
			}
		} else if txCount != 0 {
			v.addFinding(&res, "real_invariant_bug", "qi_zero_charge_has_ledger",
				fmt.Sprintf("qualified_impression=%s charge=0 but has %d promotion_qi ledger transaction(s)", qi.ID, txCount))
		}
	}

	// Per contract: contiguous unique sequence, exact cumulative CPM charges,
	// and allocation movement equal to the sum of QI charges.
	for contractID, qis := range qisByContract {
		c, ok := contractByID[contractID]
		if !ok {
			continue // already flagged above
		}
		sort.Slice(qis, func(i, j int) bool { return qis[i].SequenceN < qis[j].SequenceN })
		var cumulative int64
		for i, qi := range qis {
			if int64(i+1) != qi.SequenceN {
				v.addFinding(&res, "real_invariant_bug", "qi_sequence_gap",
					fmt.Sprintf("contract=%s expected_sequence=%d actual_sequence=%d (must be contiguous 1..maxN)", contractID, i+1, qi.SequenceN))
			}
			expectedCharge, err := finance.PromotionCharge(qi.SequenceN, c.CPMRupiah)
			if err != nil {
				v.addFinding(&res, "real_invariant_bug", "qi_cpm_arithmetic_error",
					fmt.Sprintf("contract=%s sequence=%d cpm=%d: %v", contractID, qi.SequenceN, c.CPMRupiah, err))
				continue
			}
			if qi.ChargeRupiah != expectedCharge {
				v.addFinding(&res, "real_invariant_bug", "qi_charge_does_not_match_cpm",
					fmt.Sprintf("qualified_impression=%s contract=%s sequence=%d stored_charge=%d expected_charge=%d (cumulative CPM formula)",
						qi.ID, contractID, qi.SequenceN, qi.ChargeRupiah, expectedCharge))
			}
			cumulative += qi.ChargeRupiah
		}

		var allocationPromotionQiDelta int64
		for _, e := range v.entriesByAccount[c.AllocationAccountID] {
			tx, ok := v.txByID[e.TransactionID]
			if ok && tx.ReferenceType == "promotion_qi" {
				allocationPromotionQiDelta += signedAmount(e, finance.AccountPromotionAllocation)
			}
		}
		if -allocationPromotionQiDelta != cumulative {
			v.addFinding(&res, "real_invariant_bug", "qi_allocation_movement_mismatch",
				fmt.Sprintf("contract=%s cumulative_qi_charge=%d allocation_promotion_qi_movement=%d",
					contractID, cumulative, -allocationPromotionQiDelta))
		}
	}
	return v.finalize(&res)
}

func sortedMapKeys(m map[string]bool) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, ", ")
}

func (v *verifier) checkOutboxCorrelation() SectionResult {
	res := SectionResult{Name: "Outbox Correlation"}
	for _, o := range v.snapshot.Orders {
		if o.Status == "completed" {
			if v.outboxCount("money.released", o.ID) != 1 {
				v.addFinding(&res, "real_invariant_bug", "missing_money_released_event", fmt.Sprintf("order=%s status=completed money.released_count=%d", o.ID, v.outboxCount("money.released", o.ID)))
			}
		}
	}
	for _, r := range v.snapshot.Refunds {
		if refundSettledOnGateway(r) {
			if v.outboxCount("money.refund_succeeded", r.ID) != 1 {
				v.addFinding(&res, "real_invariant_bug", "missing_money_refund_succeeded_event", fmt.Sprintf("refund=%s money.refund_succeeded_count=%d", r.ID, v.outboxCount("money.refund_succeeded", r.ID)))
			}
		}
	}
	for _, w := range v.snapshot.Withdrawals {
		switch w.Status {
		case "approved":
			if c := v.outboxCount("withdrawal.approved", w.ID); c != 1 && v.outboxContractObserved("withdrawal.approved") {
				v.addFinding(&res, "out_of_scope_event_expectation", "missing_withdrawal_approved_event", fmt.Sprintf("withdrawal=%s withdrawal.approved_count=%d", w.ID, c))
			}
		case "rejected":
			if c := v.outboxCount("withdrawal.rejected", w.ID); c != 1 && v.outboxContractObserved("withdrawal.rejected") {
				v.addFinding(&res, "out_of_scope_event_expectation", "missing_withdrawal_rejected_event", fmt.Sprintf("withdrawal=%s withdrawal.rejected_count=%d", w.ID, c))
			}
		case "completed":
			if c := v.outboxCount("withdrawal.completed", w.ID); c != 1 && v.outboxContractObserved("withdrawal.completed") {
				v.addFinding(&res, "out_of_scope_event_expectation", "missing_withdrawal_completed_event", fmt.Sprintf("withdrawal=%s withdrawal.completed_count=%d", w.ID, c))
			}
		}
	}
	return v.finalize(&res)
}

func signedAmount(e LedgerEntry, accountType string) int64 {
	// CANONICAL SIGN ARCHITECTURE: account-class-aware balance calculation.
	// Asset/Expense: debit increases, credit decreases.
	// Liability/Revenue/Equity: credit increases, debit decreases.
	isLiabilityOrRevenue := accountType == "SELLER_PAYABLE" || accountType == "BUYER_REFUNDABLE" ||
		accountType == "PLATFORM_REVENUE" || accountType == "WITHDRAWAL_PENDING" ||
		accountType == "WITHDRAWAL_COMMITTED" || accountType == "GATEWAY_CLEARING" ||
		accountType == "PROMOTION_CREDIT" ||
		accountType == "PROMOTION_ALLOCATION" ||
		accountType == "PROMOTION_REFUND_PENDING" ||
		accountType == "BANK_SETTLEMENT"
	if isLiabilityOrRevenue {
		// Liability/revenue: credit increases balance, debit decreases.
		if e.EntryType == "credit" {
			return e.Amount // credit: positive contribution
		}
		return -e.Amount // debit: negative contribution
	}
	// Asset/expense: debit increases balance, credit decreases.
	if e.EntryType == "credit" {
		return -e.Amount
	}
	return e.Amount
}

func (v *verifier) systemAccountIDs(accountType string) map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	for _, a := range v.snapshot.Accounts {
		if a.AccountType == accountType && a.UserID == nil {
			out[a.ID] = true
		}
	}
	return out
}

func (v *verifier) systemBalance(accountType string) int64 {
	var total int64
	for _, a := range v.snapshot.Accounts {
		if a.AccountType == accountType && a.UserID == nil {
			total += a.Balance
		}
	}
	return total
}

func (v *verifier) userBalance(accountType string, userID uuid.UUID) int64 {
	for _, a := range v.snapshot.Accounts {
		if a.AccountType == accountType && a.UserID != nil && *a.UserID == userID {
			return a.Balance
		}
	}
	return 0
}

func (v *verifier) referenceTypeCount(referenceType string) map[uuid.UUID]int {
	out := map[uuid.UUID]int{}
	for _, tx := range v.snapshot.Transactions {
		if tx.ReferenceType != referenceType || tx.ReferenceID == nil {
			continue
		}
		out[*tx.ReferenceID]++
	}
	return out
}

func (v *verifier) findTransaction(referenceType string, referenceID uuid.UUID) *LedgerTransaction {
	for _, tx := range v.snapshot.Transactions {
		if tx.ReferenceType == referenceType && tx.ReferenceID != nil && *tx.ReferenceID == referenceID {
			copyTx := tx
			return &copyTx
		}
	}
	return nil
}

func (v *verifier) outboxCount(eventType string, aggregateID uuid.UUID) int {
	if ids, ok := v.outboxByTypeAndID[eventType]; ok {
		return ids[aggregateID]
	}
	return 0
}

func (v *verifier) outboxContractObserved(eventType string) bool {
	ids, ok := v.outboxByTypeAndID[eventType]
	return ok && len(ids) > 0
}

func (v *verifier) openingBalanceForAccount(account Account) (int64, string, bool) {
	if account.UserID != nil {
		return 0, "real_invariant_bug", true
	}
	switch account.AccountType {
	case finance.AccountBankSettlement:
		return 9_000_000_000_000_000, "real_invariant_bug", true
	case finance.AccountPlatformBank:
		// PLATFORM_BANK carries a reserve float representing the platform's
		// own bank holdings, drawn down by payout settlement. Mirrors the
		// BANK_SETTLEMENT reserve-float opening.
		return 9_000_000_000_000_000, "real_invariant_bug", true
	case finance.AccountGatewayClearing, finance.AccountSellerPayable, finance.AccountPlatformRevenue, finance.AccountWithdrawalPending, finance.AccountWithdrawalCommitted, finance.AccountBuyerRefundable:
		return 0, "real_invariant_bug", true
	default:
		return 0, "missing_accounting_primitive", false
	}
}

func (v *verifier) accountOrderingAmbiguous(entries []LedgerEntry) bool {
	counts := map[int64]int{}
	for _, e := range entries {
		counts[e.CreatedAt]++
		if counts[e.CreatedAt] > 1 {
			return true
		}
	}
	return false
}

func (v *verifier) accountHasUsableSequence(entries []LedgerEntry) bool {
	if len(entries) == 0 {
		return true
	}
	for _, e := range entries {
		if e.EntrySequence == nil {
			return false
		}
	}
	return true
}

func (v *verifier) paymentSettlementIsLegacyResidue(payment Payment) bool {
	if v.paymentCutover == nil {
		return false
	}
	return payment.CreatedAt.Before(*v.paymentCutover)
}

func loadAccounts(ctx context.Context, pool *pgxpool.Pool) ([]Account, error) {
	// Holder scope columns exist only after migration 000064. Tolerate their
	// absence so the verifier still runs against pre-migration databases.
	hasHolder, err := columnExists(ctx, pool, "financial_accounts", "holder_id")
	if err != nil {
		return nil, err
	}
	query := `SELECT id, user_id, account_type, balance`
	if hasHolder {
		query += `, holder_type, holder_id`
	} else {
		query += `, NULL::text AS holder_type, NULL::uuid AS holder_id`
	}
	query += ` FROM financial_accounts`
	rows, err := pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("load financial_accounts: %w", err)
	}
	defer rows.Close()
	var out []Account
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.UserID, &a.AccountType, &a.Balance, &a.HolderType, &a.HolderID); err != nil {
			return nil, fmt.Errorf("scan financial_accounts: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func loadTransactions(ctx context.Context, pool *pgxpool.Pool) ([]LedgerTransaction, error) {
	rows, err := pool.Query(ctx, `SELECT id, idempotency_key, reference_type, reference_id, order_id, payment_id, total_debit, total_credit, created_at FROM ledger_transactions`)
	if err != nil {
		return nil, fmt.Errorf("load ledger_transactions: %w", err)
	}
	defer rows.Close()
	var out []LedgerTransaction
	for rows.Next() {
		var tx LedgerTransaction
		if err := rows.Scan(&tx.ID, &tx.IdempotencyKey, &tx.ReferenceType, &tx.ReferenceID, &tx.OrderID, &tx.PaymentID, &tx.TotalDebit, &tx.TotalCredit, &tx.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan ledger_transactions: %w", err)
		}
		out = append(out, tx)
	}
	return out, rows.Err()
}

func loadEntries(ctx context.Context, pool *pgxpool.Pool) ([]LedgerEntry, error) {
	hasSequence, err := columnExists(ctx, pool, "ledger_entries", "entry_sequence")
	if err != nil {
		return nil, err
	}
	query := `SELECT id, transaction_id, account_id, entry_type, amount, balance_after, created_at, ctid::text`
	if hasSequence {
		query += `, entry_sequence`
	} else {
		query += `, NULL::bigint AS entry_sequence`
	}
	query += ` FROM ledger_entries`
	rows, err := pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("load ledger_entries: %w", err)
	}
	defer rows.Close()
	var out []LedgerEntry
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(&e.ID, &e.TransactionID, &e.AccountID, &e.EntryType, &e.Amount, &e.BalanceAfter, &e.CreatedAt, &e.RowOrder, &e.EntrySequence); err != nil {
			return nil, fmt.Errorf("scan ledger_entries: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func loadPayments(ctx context.Context, pool *pgxpool.Pool) ([]Payment, error) {
	rows, err := pool.Query(ctx, `SELECT id, reference_type, reference_id, status::text, gross_amount, transaction_id, created_at FROM payments`)
	if err != nil {
		return nil, fmt.Errorf("load payments: %w", err)
	}
	defer rows.Close()
	var out []Payment
	for rows.Next() {
		var p Payment
		if err := rows.Scan(&p.ID, &p.ReferenceType, &p.ReferenceID, &p.Status, &p.GrossAmount, &p.TransactionID, &p.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan payments: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func loadOrders(ctx context.Context, pool *pgxpool.Pool) ([]Order, error) {
	hasPaymentID, err := columnExists(ctx, pool, "orders", "payment_id")
	if err != nil {
		return nil, err
	}
	// NOTE: orders.refunded_amount is NOT loaded — it was a never-written column
	// and has been purged. Refund truth is derived from the refunds domain
	// (LoadSnapshot/refunds) by the refund invariant sections below.
	// escrow_status is a READ-TIME view of the canonical escrow row (LEFT JOIN
	// escrows) — orders no longer persist an escrow projection.
	query := `SELECT o.id, o.buyer_id, o.seller_id, o.status::text, COALESCE(e.status::text, ''), o.subtotal, o.shipping_total, o.commission_amount, o.buyer_funded_base_amount`
	if hasPaymentID {
		query += `, o.payment_id`
	} else {
		query += `, NULL::uuid AS payment_id`
	}
	query += ` FROM orders o LEFT JOIN escrows e ON e.order_id = o.id`
	rows, err := pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("load orders: %w", err)
	}
	defer rows.Close()
	var out []Order
	for rows.Next() {
		var o Order
		if err := rows.Scan(&o.ID, &o.BuyerID, &o.SellerID, &o.Status, &o.EscrowStatus, &o.Subtotal, &o.ShippingTotal, &o.CommissionAmount, &o.BuyerFundedBaseAmount, &o.PaymentID); err != nil {
			return nil, fmt.Errorf("scan orders: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func loadWithdrawals(ctx context.Context, pool *pgxpool.Pool) ([]Withdrawal, error) {
	hasSellerID, err := columnExists(ctx, pool, "withdrawals", "seller_id")
	if err != nil {
		return nil, err
	}
	query := `SELECT id, `
	if hasSellerID {
		query += `seller_id`
	} else {
		query += `user_id`
	}
	query += `, amount, fee_amount, status::text FROM withdrawals`
	rows, err := pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("load withdrawals: %w", err)
	}
	defer rows.Close()
	var out []Withdrawal
	for rows.Next() {
		var w Withdrawal
		if err := rows.Scan(&w.ID, &w.SellerID, &w.Amount, &w.FeeAmount, &w.Status); err != nil {
			return nil, fmt.Errorf("scan withdrawals: %w", err)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// refundSettledOnGateway reports whether the gateway actually reversed the money
// for this refund row.
//
// THIS IS THE FINANCIAL SETTLEMENT AXIS ONLY. The refund decision status
// (refunds.status) records who decided and whether the decision is final — it
// never indicates that money moved. Settlement truth is gateway_status plus the
// refunded_at stamp, which is why the decision status must not appear here.
func refundSettledOnGateway(r Refund) bool {
	return r.GatewayStatus == "succeeded" || r.RefundedAt != nil
}

func loadRefunds(ctx context.Context, pool *pgxpool.Pool) ([]Refund, error) {
	hasGatewayStatus, err := columnExists(ctx, pool, "refunds", "gateway_status")
	if err != nil {
		return nil, err
	}
	query := `SELECT id, order_id, buyer_id, seller_id, status::text`
	if hasGatewayStatus {
		query += `, gateway_status`
	} else {
		query += `, ''::text AS gateway_status`
	}
	query += `, requested_amount, final_refund_amount, refunded_at, created_at FROM refunds`
	rows, err := pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("load refunds: %w", err)
	}
	defer rows.Close()
	var out []Refund
	for rows.Next() {
		var r Refund
		if err := rows.Scan(&r.ID, &r.OrderID, &r.BuyerID, &r.SellerID, &r.Status, &r.GatewayStatus, &r.RequestedAmount, &r.FinalRefundAmount, &r.RefundedAt, &r.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan refunds: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func loadPromotionContracts(ctx context.Context, pool *pgxpool.Pool) ([]PromotionContract, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, seller_id, status::text, cpm_rupiah, allocation_account_id
		FROM promotion_contracts
	`)
	if err != nil {
		if strings.Contains(err.Error(), "does not exist") {
			return nil, nil // migration 000065 not yet applied — empty, not an error
		}
		return nil, fmt.Errorf("load promotion_contracts: %w", err)
	}
	defer rows.Close()
	var out []PromotionContract
	for rows.Next() {
		var c PromotionContract
		if err := rows.Scan(&c.ID, &c.SellerID, &c.Status, &c.CPMRupiah, &c.AllocationAccountID); err != nil {
			return nil, fmt.Errorf("scan promotion_contracts: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func loadQualifiedImpressions(ctx context.Context, pool *pgxpool.Pool) ([]QualifiedImpression, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, ticket_id, contract_id, sequence_n, charge_rupiah, server_occurred_at
		FROM promotion_qualified_impressions
	`)
	if err != nil {
		if strings.Contains(err.Error(), "does not exist") {
			return nil, nil // migration 000066 not yet applied — empty, not an error
		}
		return nil, fmt.Errorf("load promotion_qualified_impressions: %w", err)
	}
	defer rows.Close()
	var out []QualifiedImpression
	for rows.Next() {
		var qi QualifiedImpression
		if err := rows.Scan(&qi.ID, &qi.TicketID, &qi.ContractID, &qi.SequenceN, &qi.ChargeRupiah, &qi.ServerOccurredAt); err != nil {
			return nil, fmt.Errorf("scan promotion_qualified_impressions: %w", err)
		}
		out = append(out, qi)
	}
	return out, rows.Err()
}

func loadOutboxEvents(ctx context.Context, pool *pgxpool.Pool) ([]OutboxEvent, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, aggregate_id, event_type, status::text, false AS archive FROM outbox
		UNION ALL
		SELECT id, aggregate_id, event_type, status::text, true AS archive FROM outbox_archive
	`)
	if err != nil {
		return nil, fmt.Errorf("load outbox events: %w", err)
	}
	defer rows.Close()
	var out []OutboxEvent
	for rows.Next() {
		var e OutboxEvent
		if err := rows.Scan(&e.ID, &e.AggregateID, &e.EventType, &e.Status, &e.Archive); err != nil {
			return nil, fmt.Errorf("scan outbox events: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func columnExists(ctx context.Context, pool *pgxpool.Pool, tableName, columnName string) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM information_schema.columns
			WHERE table_schema = 'public'
			  AND table_name = $1
			  AND column_name = $2
		)
	`, tableName, columnName).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check column %s.%s: %w", tableName, columnName, err)
	}
	return exists, nil
}

func fixtureUnbalancedLedger() *Snapshot {
	account1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	account2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	txID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	return &Snapshot{
		Accounts: []Account{
			{ID: account1, AccountType: finance.AccountGatewayClearing, Balance: 100},
			{ID: account2, AccountType: finance.AccountBankSettlement, Balance: 0},
		},
		Transactions: []LedgerTransaction{
			{ID: txID, IdempotencyKey: "fixture-unbalanced", ReferenceType: "payment_settlement", TotalDebit: 0, TotalCredit: 0, CreatedAt: 1},
		},
		Entries: []LedgerEntry{
			{ID: uuid.MustParse("44444444-4444-4444-4444-444444444444"), TransactionID: txID, AccountID: account1, EntryType: "debit", Amount: 100, BalanceAfter: 100, CreatedAt: 1},
			{ID: uuid.MustParse("55555555-5555-5555-5555-555555555555"), TransactionID: txID, AccountID: account2, EntryType: "credit", Amount: 90, BalanceAfter: -90, CreatedAt: 1},
		},
	}
}

func fixtureMissingRelease() *Snapshot {
	orderID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	paymentID := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	return &Snapshot{
		Orders: []Order{
			{ID: orderID, BuyerID: uuid.MustParse("cccccccc-cccc-cccc-cccc-cccccccccccc"), SellerID: uuid.MustParse("dddddddd-dddd-dddd-dddd-dddddddddddd"), Status: "completed", EscrowStatus: "released", Subtotal: 1000, ShippingTotal: 100, CommissionAmount: 50, BuyerFundedBaseAmount: 1100},
		},
		Payments: []Payment{
			{ID: paymentID, ReferenceType: "order", ReferenceID: orderID, Status: "settlement", GrossAmount: 1150},
		},
	}
}

func fixtureDuplicateRefundReversal() *Snapshot {
	refundID := uuid.MustParse("eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee")
	orderID := uuid.MustParse("ffffffff-ffff-ffff-ffff-ffffffffffff")
	acc1 := uuid.MustParse("12121212-1212-1212-1212-121212121212")
	acc2 := uuid.MustParse("13131313-1313-1313-1313-131313131313")
	tx1 := uuid.MustParse("14141414-1414-1414-1414-141414141414")
	tx2 := uuid.MustParse("15151515-1515-1515-1515-151515151515")
	return &Snapshot{
		Accounts: []Account{
			{ID: acc1, AccountType: finance.AccountGatewayClearing, Balance: 0},
			{ID: acc2, AccountType: finance.AccountBuyerRefundable, Balance: 2000},
		},
		Orders: []Order{
			{ID: orderID, BuyerID: uuid.MustParse("16161616-1616-1616-1616-161616161616"), SellerID: uuid.MustParse("17171717-1717-1717-1717-171717171717"), Status: "refunded", EscrowStatus: "refunded", Subtotal: 1500, ShippingTotal: 300, CommissionAmount: 200, BuyerFundedBaseAmount: 1800},
		},
		Refunds: []Refund{
			{ID: refundID, OrderID: orderID, BuyerID: uuid.MustParse("16161616-1616-1616-1616-161616161616"), SellerID: uuid.MustParse("17171717-1717-1717-1717-171717171717"), Status: "system_refunded", GatewayStatus: "succeeded", RequestedAmount: 2000},
		},
		Transactions: []LedgerTransaction{
			{ID: tx1, IdempotencyKey: "refund_reversal_1", ReferenceType: "refund_reversal", ReferenceID: &refundID, OrderID: &orderID, CreatedAt: 1},
			{ID: tx2, IdempotencyKey: "refund_reversal_2", ReferenceType: "refund_reversal", ReferenceID: &refundID, OrderID: &orderID, CreatedAt: 2},
		},
		Entries: []LedgerEntry{
			{ID: uuid.MustParse("18181818-1818-1818-1818-181818181818"), TransactionID: tx1, AccountID: acc1, EntryType: "credit", Amount: 1000, BalanceAfter: -1000, CreatedAt: 1},
			{ID: uuid.MustParse("19191919-1919-1919-1919-191919191919"), TransactionID: tx1, AccountID: acc2, EntryType: "debit", Amount: 1000, BalanceAfter: 1000, CreatedAt: 1},
			{ID: uuid.MustParse("20202020-2020-2020-2020-202020202020"), TransactionID: tx2, AccountID: acc1, EntryType: "credit", Amount: 1000, BalanceAfter: -2000, CreatedAt: 2},
			{ID: uuid.MustParse("21212121-2121-2121-2121-212121212121"), TransactionID: tx2, AccountID: acc2, EntryType: "debit", Amount: 1000, BalanceAfter: 2000, CreatedAt: 2},
		},
	}
}

func fixtureNegativeBalance() *Snapshot {
	accountID := uuid.MustParse("23232323-2323-2323-2323-232323232323")
	return &Snapshot{
		Accounts: []Account{
			{ID: accountID, AccountType: finance.AccountSellerPayable, Balance: -50},
		},
	}
}
