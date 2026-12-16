package cutover

import (
	"context"
	"fmt"
)

// checkTicketContinuity reconciles historical tickets and QVI and previews
// the single canonical mutation 000211 performs on them: outstanding issued
// External tickets become invalidated. Everything else must be byte-identical
// after the migration, so this check only counts and cross-checks.
func checkTicketContinuity(c *dryRunChecker) error {
	ctx := context.Background()

	byStatus, err := c.statusCounts(ctx, "promotion_delivery_tickets", "status")
	if err != nil {
		return err
	}
	for k, v := range byStatus {
		c.report.TicketReconciliation["tickets_"+k] = v
	}
	byTarget, err := c.statusCounts(ctx, "promotion_delivery_tickets", "target_type")
	if err != nil {
		return err
	}
	for k, v := range byTarget {
		c.report.TicketReconciliation["tickets_target_"+k] = v
	}
	qviTotal, err := c.count("promotion_qualified_impressions", "")
	if err != nil {
		return err
	}
	c.report.TicketReconciliation["qvi_total"] = qviTotal
	qviByTarget, err := c.statusCounts(ctx, "promotion_qualified_impressions", "target_type")
	if err != nil {
		return err
	}
	for k, v := range qviByTarget {
		c.report.TicketReconciliation["qvi_target_"+k] = v
	}
	var qviCharge int64
	if err := c.tx.QueryRow(ctx,
		`SELECT COALESCE(SUM(charge_rupiah),0) FROM promotion_qualified_impressions`,
	).Scan(&qviCharge); err != nil {
		return fmt.Errorf("dry-run qvi charge sum: %w", err)
	}
	c.report.TicketReconciliation["qvi_charge_sum"] = int(qviCharge)
	c.report.FundingReconciliation["qvi_charge_sum_table"] = qviCharge

	// D1: every QVI must belong to its ticket's contract. A mismatch is
	// evidence corruption the migration would carry forward silently.
	mismatchIDs, mismatchTotal, err := c.ids(`
		SELECT q.id::text
		FROM promotion_qualified_impressions q
		JOIN promotion_delivery_tickets t ON t.id = q.ticket_id
		WHERE q.contract_id <> t.contract_id
	`)
	if err != nil {
		return fmt.Errorf("dry-run qvi/contract mismatch: %w", err)
	}
	c.report.Invalid["qvi_contract_mismatch"] = mismatchTotal
	if mismatchTotal > 0 {
		c.add(true, "TICKET_QVI_CONTRACT_MISMATCH",
			"qualified impression references a different contract than its ticket; 000211 never rewrites these rows, so corruption would persist",
			mismatchTotal, mismatchIDs)
	}

	// D2: outstanding issued External tickets. 000211 invalidates exactly
	// these rows (status issued, external contract). Expected mutation —
	// reported with IDs, not a blocker — unless the ticket set cannot be
	// attributed to a resolvable post-backfill target.
	issuedIDs, issuedTotal, err := c.ids(`
		SELECT t.id::text
		FROM promotion_delivery_tickets t
		JOIN promotion_contracts co ON co.id = t.contract_id
		WHERE t.status = 'issued' AND co.kind = 'external'
		ORDER BY t.created_at
	`)
	if err != nil {
		return fmt.Errorf("dry-run outstanding issued tickets: %w", err)
	}
	c.report.TicketReconciliation["outstanding_issued_external"] = issuedTotal
	if issuedTotal > 0 {
		c.add(false, "TICKET_ISSUED_EXTERNAL_WILL_INVALIDATE",
			"outstanding issued External tickets; 000211 invalidates exactly these rows at cutover so no old-semantics ticket can qualify",
			issuedTotal, issuedIDs)
	}

	// D3: every ticket/QVI target_type value present. After 000211 no new row
	// may carry external_product; historical rows keep it by design.
	var externalTicketN, creativeTicketN int
	if err := c.tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM promotion_delivery_tickets WHERE target_type = 'external_product'`,
	).Scan(&externalTicketN); err != nil {
		return fmt.Errorf("dry-run ticket target scan: %w", err)
	}
	if err := c.tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM promotion_delivery_tickets WHERE target_type = 'external_creative'
	`).Scan(&creativeTicketN); err != nil {
		return fmt.Errorf("dry-run creative ticket scan: %w", err)
	}
	c.report.TicketReconciliation["tickets_target_external_product"] = externalTicketN
	c.report.TicketReconciliation["tickets_target_external_creative"] = creativeTicketN
	if creativeTicketN > 0 {
		// 000211 never writes external_creative tickets; their presence means
		// a post-cutover writer already ran (or a rerun) — attribution needed.
		c.add(false, "TICKET_EXTERNAL_CREATIVE_PRESENT",
			"tickets already carry external_creative; 000211 does not produce these, verify whether a cutover already ran",
			creativeTicketN, nil)
	}
	return nil
}

func (c *dryRunChecker) statusCounts(ctx context.Context, table, column string) (map[string]int, error) {
	rows, err := c.tx.Query(ctx,
		`SELECT `+column+`::text, COUNT(*) FROM `+table+` GROUP BY 1`)
	if err != nil {
		return nil, fmt.Errorf("dry-run distribution %s.%s: %w", table, column, err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}
