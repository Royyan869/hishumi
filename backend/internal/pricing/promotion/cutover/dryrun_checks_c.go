package cutover

import (
	"context"
	"fmt"
)

// checkFundingContinuity proves the money facts 000210/000211 must preserve:
// snapshot coherence (also the 000210 CHECK precondition), planned-window
// coherence (likewise), billing existence/uniqueness/amount, payment intent
// state, and ledger allocation continuity. Nothing is recomputed or repaired;
// every deviation is a blocker or an explained warning.
func checkFundingContinuity(c *dryRunChecker) error {
	ctx := context.Background()

	// Per-contract loop. Legacy volumes are small; clarity beats clever SQL.
	rows, err := c.tx.Query(ctx, `
		SELECT id::text, seller_id::text, kind::text, status::text,
		       budget_rupiah, credit_applied_rupiah, amount_due_rupiah,
		       funding_expires_at::text, planned_start::text, planned_finish::text,
		       allocation_account_id::text, created_at::text
		FROM promotion_contracts
		ORDER BY created_at
	`)
	if err != nil {
		return fmt.Errorf("dry-run contract scan: %w", err)
	}
	type contract struct {
		id, seller, kind, status string
		budget, credit, due      int64
		expires                  *string
		plannedStart, plannedEnd *string
		alloc                    string
	}
	var contracts []contract
	for rows.Next() {
		var co contract
		var created string
		if err := rows.Scan(&co.id, &co.seller, &co.kind, &co.status,
			&co.budget, &co.credit, &co.due,
			&co.expires, &co.plannedStart, &co.plannedEnd, &co.alloc, &created); err != nil {
			rows.Close()
			return err
		}
		contracts = append(contracts, co)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	blockerIDs := map[string][]string{}
	warnIDs := map[string][]string{}

	for _, co := range contracts {
		// C1: snapshot coherence. 000210 turns this into a CHECK; a legacy
		// violator fails the migration itself.
		if co.status == "prepared" || co.status == "active" || co.status == "paused" || co.status == "finalizing" {
			if co.credit+co.due != co.budget {
				blockerIDs["credit+due != budget"] = append(blockerIDs["credit+due != budget"], co.id)
			}
		}
		if co.status == "finalized" && co.credit+co.due != co.budget &&
			!(co.credit == 0 && co.due == 0) {
			blockerIDs["credit+due != budget"] = append(blockerIDs["credit+due != budget"], co.id)
		}

		// C2: planned-window coherence per the 000210 CHECK.
		switch co.status {
		case "prepared":
			if co.plannedStart != nil || co.plannedEnd != nil {
				blockerIDs["prepared planned window set"] = append(blockerIDs["prepared planned window set"], co.id)
			}
		case "active", "paused", "finalizing":
			if co.plannedStart == nil || co.plannedEnd == nil {
				blockerIDs["delivering planned window null"] = append(blockerIDs["delivering planned window null"], co.id)
			}
		}

		// C3: prepared with amount_due = 0 — migration-legal, verify before
		// any due>0 enforcement.
		if co.status == "prepared" && co.due == 0 {
			warnIDs["prepared amount_due=0"] = append(warnIDs["prepared amount_due=0"], co.id)
		}

		// C4: expired prepared funding window.
		if co.status == "prepared" {
			var elapsed bool
			if err := c.tx.QueryRow(ctx,
				`SELECT funding_expires_at <= clock_timestamp() FROM promotion_contracts WHERE id = $1`, co.id,
			).Scan(&elapsed); err != nil {
				return fmt.Errorf("dry-run expiry check: %w", err)
			}
			if elapsed {
				warnIDs["prepared funding expired"] = append(warnIDs["prepared funding expired"], co.id)
			}
		}

		// C5: billing existence / uniqueness / amount.
		var fundBillings int
		if err := c.tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM billing_transactions
			WHERE target_id = $1 AND type = 'promotion_contract_funding'`, co.id,
		).Scan(&fundBillings); err != nil {
			return fmt.Errorf("dry-run billing count: %w", err)
		}
		var billingGross *int64
		var billingStatus string
		var billingID string
		if fundBillings > 0 {
			if err := c.tx.QueryRow(ctx, `
				SELECT id::text, gross_amount, status::text FROM billing_transactions
				WHERE target_id = $1 AND type = 'promotion_contract_funding'
				ORDER BY created_at LIMIT 1`, co.id,
			).Scan(&billingID, &billingGross, &billingStatus); err != nil {
				return fmt.Errorf("dry-run billing read: %w", err)
			}
		}
		if co.status == "prepared" && co.due > 0 && fundBillings == 0 {
			blockerIDs["prepared due>0 without billing"] = append(blockerIDs["prepared due>0 without billing"], co.id)
		}
		if fundBillings > 1 {
			blockerIDs["multiple funding billings"] = append(blockerIDs["multiple funding billings"], co.id)
		}
		if fundBillings > 0 && co.due == 0 {
			blockerIDs["billing without funding obligation"] = append(blockerIDs["billing without funding obligation"], co.id)
		}
		if fundBillings > 0 && billingGross != nil && *billingGross != co.due {
			blockerIDs["billing amount mismatch"] = append(blockerIDs["billing amount mismatch"], co.id)
		}
		if billingStatus == "paid" && co.status == "prepared" {
			blockerIDs["billing paid but contract prepared"] = append(blockerIDs["billing paid but contract prepared"], co.id)
		}

		// C6: payment intents per billing.
		if fundBillings > 0 {
			var active, settled, terminal int
			if err := c.tx.QueryRow(ctx, `
				SELECT COUNT(*) FILTER (WHERE status IN ('pending','capture','challenge')),
				       COUNT(*) FILTER (WHERE status IN ('settlement','capture')),
				       COUNT(*) FILTER (WHERE status IN ('deny','cancel','expire'))
				FROM payments WHERE reference_type = 'billing' AND reference_id = $1`,
				billingID,
			).Scan(&active, &settled, &terminal); err != nil {
				return fmt.Errorf("dry-run payment distribution: %w", err)
			}
			c.report.FundingReconciliation["payments_active"] += int64(active)
			c.report.FundingReconciliation["payments_settled"] += int64(settled)
			c.report.FundingReconciliation["payments_terminal"] += int64(terminal)
			if active > 1 {
				blockerIDs["multiple active payment intents"] = append(blockerIDs["multiple active payment intents"], billingID)
			}
			if billingStatus == "paid" && settled == 0 {
				warnIDs["billing paid without settled payment"] = append(warnIDs["billing paid without settled payment"], billingID)
			}
		}

		// C7: ledger continuity per contract.
		creditSum, err := c.ledgerAccountSum(ctx, co.alloc,
			`promotion_credit_allocation_`+co.id, "credit")
		if err != nil {
			return err
		}
		fundingSum, err := c.ledgerAccountSum(ctx, co.alloc,
			`promotion_contract_funding_`+co.id, "credit")
		if err != nil {
			return err
		}
		releaseSum, err := c.ledgerAccountSum(ctx, co.alloc,
			`promotion_allocation_release_`+co.id, "debit")
		if err != nil {
			return err
		}
		var qviSum int64
		if err := c.tx.QueryRow(ctx,
			`SELECT COALESCE(SUM(charge_rupiah),0) FROM promotion_qualified_impressions WHERE contract_id = $1`,
			co.id,
		).Scan(&qviSum); err != nil {
			return fmt.Errorf("dry-run qvi sum: %w", err)
		}
		var balance int64
		balanceMissing := false
		if err := c.tx.QueryRow(ctx,
			`SELECT balance FROM financial_accounts WHERE id = $1`, co.alloc,
		).Scan(&balance); err != nil {
			balanceMissing = true
		}
		if balanceMissing {
			blockerIDs["allocation account missing"] = append(blockerIDs["allocation account missing"], co.id)
			continue
		}
		c.report.FundingReconciliation["ledger_credit_sum"] += creditSum
		c.report.FundingReconciliation["ledger_funding_sum"] += fundingSum
		c.report.FundingReconciliation["ledger_release_sum"] += releaseSum
		c.report.FundingReconciliation["qvi_charge_sum"] += qviSum
		if creditSum != co.credit {
			blockerIDs["credit ledger mismatch"] = append(blockerIDs["credit ledger mismatch"], co.id)
		}
		expectedFunding := int64(0)
		if billingStatus == "paid" {
			expectedFunding = co.due
		}
		if fundingSum != expectedFunding {
			blockerIDs["direct funding ledger mismatch"] = append(blockerIDs["direct funding ledger mismatch"], co.id)
		}
		if balance != creditSum+fundingSum-qviSum-releaseSum {
			blockerIDs["allocation balance mismatch"] = append(blockerIDs["allocation balance mismatch"], co.id)
		}
		// Ledger idempotency: at most one transaction per key.
		for _, key := range []string{
			`promotion_credit_allocation_` + co.id,
			`promotion_contract_funding_` + co.id,
			`promotion_allocation_release_` + co.id,
		} {
			var n int
			if err := c.tx.QueryRow(ctx,
				`SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1`, key,
			).Scan(&n); err != nil {
				return fmt.Errorf("dry-run ledger key count: %w", err)
			}
			if n > 1 {
				blockerIDs["duplicate ledger key"] = append(blockerIDs["duplicate ledger key"], co.id+":"+key)
			}
		}
	}

	for reason, ids := range blockerIDs {
		c.add(true, fundingBlockerCode(reason), "funding/billing continuity broken: "+reason, len(ids), ids)
	}
	for reason, ids := range warnIDs {
		c.add(false, fundingWarningCode(reason), reason, len(ids), ids)
	}
	c.report.FundingReconciliation["contracts_checked"] = int64(len(contracts))
	return nil
}

// ledgerAccountSum sums ledger entry amounts (stored positive with a
// debit/credit side) for one account under one idempotency key.
func (c *dryRunChecker) ledgerAccountSum(ctx context.Context, accountID, key, side string) (int64, error) {
	var sum int64
	err := c.tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(e.amount),0)
		FROM ledger_entries e
		JOIN ledger_transactions t ON t.id = e.transaction_id
		WHERE t.idempotency_key = $1 AND e.account_id = $2 AND e.entry_type = $3`,
		key, accountID, side,
	).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("dry-run ledger sum %s: %w", key, err)
	}
	return sum, nil
}

func fundingBlockerCode(reason string) string {
	switch reason {
	case "credit+due != budget":
		return "FUND_SNAPSHOT_MISMATCH"
	case "prepared planned window set", "delivering planned window null":
		return "FUND_LIFECYCLE_WINDOW_INCOHERENT"
	case "prepared due>0 without billing":
		return "FUND_PREPARED_NO_BILLING"
	case "multiple funding billings":
		return "FUND_MULTI_BILLING"
	case "billing without funding obligation":
		return "FUND_BILLING_WITHOUT_FUNDING"
	case "billing amount mismatch":
		return "FUND_BILLING_AMOUNT_MISMATCH"
	case "billing paid but contract prepared":
		return "FUND_SETTLED_NOT_FUNDED"
	case "multiple active payment intents":
		return "FUND_MULTI_ACTIVE_PAYMENT"
	case "allocation account missing":
		return "FUND_ALLOCATION_ACCOUNT_MISSING"
	case "credit ledger mismatch":
		return "FUND_CREDIT_LEDGER_MISMATCH"
	case "direct funding ledger mismatch":
		return "FUND_DIRECT_LEDGER_MISMATCH"
	case "allocation balance mismatch":
		return "FUND_ALLOCATION_BALANCE_MISMATCH"
	case "duplicate ledger key":
		return "FUND_DUPLICATE_LEDGER_KEY"
	default:
		return "FUND_UNKNOWN"
	}
}

func fundingWarningCode(reason string) string {
	switch reason {
	case "prepared amount_due=0":
		return "FUND_PREPARED_DUE_ZERO"
	case "prepared funding expired":
		return "FUND_PREPARED_EXPIRED"
	case "billing paid without settled payment":
		return "FUND_PAID_WITHOUT_SETTLED_PAYMENT"
	default:
		return "FUND_WARN_UNKNOWN"
	}
}
