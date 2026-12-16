package cutover

import (
	"context"
	"fmt"
)

func checkSourceTotals(c *dryRunChecker) error {
	ctx := context.Background()
	if err := c.requireTables(ctx,
		"promotion_contracts",
		"promotion_contract_targets",
		"external_products",
		"external_product_media",
		"billing_transactions",
		"payments",
		"promotion_delivery_tickets",
		"promotion_qualified_impressions",
		"financial_accounts",
		"ledger_transactions",
		"ledger_entries",
	); err != nil {
		return err
	}
	totals := map[string]string{
		"promotion_contracts":             "",
		"promotion_contracts_internal":    `kind = 'internal'`,
		"promotion_contracts_external":    `kind = 'external'`,
		"promotion_contract_targets":      "",
		"external_products":               "",
		"external_product_media":          "",
		"external_product_media_active":   `deleted_at IS NULL`,
		"billing_transactions":            "",
		"billing_promotion_funding":       `type = 'promotion_contract_funding'`,
		"payments":                        "",
		"promotion_delivery_tickets":      "",
		"promotion_qualified_impressions": "",
		"ledger_transactions":             "",
	}
	for name, where := range totals {
		base := name
		switch {
		case len(name) > len("promotion_contracts_") && name[:len("promotion_contracts_")] == "promotion_contracts_":
			base = "promotion_contracts"
		case name == "billing_promotion_funding":
			base = "billing_transactions"
		case name == "external_product_media_active":
			base = "external_product_media"
		}
		n, err := c.count(base, where)
		if err != nil {
			return err
		}
		c.report.SourceTotals[name] = n
	}
	return nil
}

// checkContractMapping mirrors the 000211 backfill preflight (exactly one
// external_product target per external contract) plus the mapping relations
// 000211 assumes: resolvable product, matching owner, usable media.
func checkContractMapping(c *dryRunChecker) error {
	ctx := context.Background()

	// A1: external contracts whose external_product target count is not
	// exactly one. 000211 raises here, so any row is a hard blocker.
	// (Zero targets and multiple targets both violate the preflight.)
	ids, total, err := c.ids(`
		SELECT t.contract_id::text
		FROM promotion_contract_targets t
		JOIN promotion_contracts co ON co.id = t.contract_id
		WHERE co.kind = 'external' AND t.target_type = 'external_product'
		GROUP BY t.contract_id
		HAVING COUNT(*) <> 1
	`)
	if err != nil {
		return fmt.Errorf("dry-run multi-target check: %w", err)
	}
	// External contracts with NO external_product target at all.
	zeroIDs, zeroTotal, err := c.ids(`
		SELECT co.id::text
		FROM promotion_contracts co
		WHERE co.kind = 'external'
		  AND NOT EXISTS (
		      SELECT 1 FROM promotion_contract_targets t
		      WHERE t.contract_id = co.id AND t.target_type = 'external_product'
		  )
	`)
	if err != nil {
		return fmt.Errorf("dry-run zero-target check: %w", err)
	}
	all := append(ids, zeroIDs...)
	c.report.Invalid["external_contract_bad_target_count"] = total + zeroTotal
	if total+zeroTotal > 0 {
		c.add(true, "EXT_MULTI_TARGET",
			"external contract without exactly one external_product target; 000211 preflight raises",
			total+zeroTotal, all)
	}

	// A2: reused product — one external product referenced by N contracts.
	// Expected by design (N creatives share one asset per storage key).
	rows, err := c.tx.Query(ctx, `
		SELECT t.target_id::text, COUNT(DISTINCT t.contract_id)
		FROM promotion_contract_targets t
		JOIN promotion_contracts co ON co.id = t.contract_id
		WHERE co.kind = 'external' AND t.target_type = 'external_product'
		GROUP BY t.target_id
		HAVING COUNT(DISTINCT t.contract_id) > 1
	`)
	if err != nil {
		return fmt.Errorf("dry-run reused-product check: %w", err)
	}
	var reusedProducts, reusedRefs int
	var reusedIDs []string
	for rows.Next() {
		var pid string
		var n int
		if err := rows.Scan(&pid, &n); err != nil {
			rows.Close()
			return err
		}
		reusedProducts++
		reusedRefs += n
		if len(reusedIDs) < dryRunMaxIDs {
			reusedIDs = append(reusedIDs, pid)
		}
	}
	rows.Close()
	c.report.Mapped["reused_external_products"] = reusedProducts
	c.report.Mapped["contracts_sharing_product"] = reusedRefs
	if reusedProducts > 0 {
		c.add(false, "EXT_PRODUCT_REUSED",
			"one legacy product referenced by several contracts; 000211 creates one creative per contract sharing one asset per storage key",
			reusedProducts, reusedIDs)
	}

	// A3: target points at a missing product (no backfill row is produced for
	// it, yet the target row stays behind → cutover leaves a stale
	// external_product target).
	orphanIDs, orphanTotal, err := c.ids(`
		SELECT t.contract_id::text || ':' || t.target_id::text
		FROM promotion_contract_targets t
		JOIN promotion_contracts co ON co.id = t.contract_id
		LEFT JOIN external_products p ON p.id = t.target_id
		WHERE co.kind = 'external' AND t.target_type = 'external_product'
		  AND p.id IS NULL
	`)
	if err != nil {
		return fmt.Errorf("dry-run orphan-target check: %w", err)
	}
	c.report.Orphans["external_target_missing_product"] = orphanTotal
	if orphanTotal > 0 {
		c.add(true, "EXT_ORPHAN_TARGET",
			"external target references a missing product; 000211 produces no creative and the stale target row survives the repoint",
			orphanTotal, orphanIDs)
	}

	// A4: product owner differs from the contract seller. 000211 performs no
	// ownership check and would silently attach another owner's object.
	mismatchIDs, mismatchTotal, err := c.ids(`
		SELECT DISTINCT co.id::text
		FROM promotion_contract_targets t
		JOIN promotion_contracts co ON co.id = t.contract_id
		JOIN external_products p ON p.id = t.target_id
		WHERE co.kind = 'external' AND t.target_type = 'external_product'
		  AND p.owner_user_id <> co.seller_id
	`)
	if err != nil {
		return fmt.Errorf("dry-run owner-mismatch check: %w", err)
	}
	c.report.Invalid["external_owner_mismatch_contracts"] = mismatchTotal
	if mismatchTotal > 0 {
		c.add(true, "EXT_OWNER_MISMATCH",
			"product owner differs from contract seller; 000211 attaches it without an ownership check",
			mismatchTotal, mismatchIDs)
	}

	// A5: soft-deleted products. 000211 has no product-level deleted filter,
	// so these are backfilled from archived objects — recorded, not fatal.
	delIDs, delTotal, err := c.ids(`
		SELECT DISTINCT p.id::text
		FROM external_products p
		JOIN promotion_contract_targets t ON t.target_id = p.id AND t.target_type = 'external_product'
		JOIN promotion_contracts co ON co.id = t.contract_id AND co.kind = 'external'
		WHERE p.deleted_at IS NOT NULL
	`)
	if err != nil {
		return fmt.Errorf("dry-run soft-deleted-product check: %w", err)
	}
	c.report.Invalid["external_products_soft_deleted"] = delTotal
	if delTotal > 0 {
		c.add(false, "EXT_PRODUCT_SOFT_DELETED",
			"referenced product is soft-deleted; 000211 still backfills it (no product-level deleted filter)",
			delTotal, delIDs)
	}

	// A6: per-contract media outcome under the 000211 creative rule (approved
	// product + at least one active image/video row => active, else invalid).
	// Invalid is a handled outcome, so this is reconciliation, not a blocker.
	var activeCreatives, invalidCreatives int
	err = c.tx.QueryRow(ctx, `
		SELECT
		  COUNT(*) FILTER (
		    WHERE p.review_status = 'approved'
		      AND EXISTS (
		          SELECT 1 FROM external_product_media m
		          WHERE m.external_product_id = p.id
		            AND m.deleted_at IS NULL
		            AND m.media_type IN ('image', 'video')
		      )
		  ),
		  COUNT(*) FILTER (
		    WHERE NOT (
		      p.review_status = 'approved'
		      AND EXISTS (
		          SELECT 1 FROM external_product_media m
		          WHERE m.external_product_id = p.id
		            AND m.deleted_at IS NULL
		            AND m.media_type IN ('image', 'video')
		      )
		    )
		  )
		FROM (
		    SELECT DISTINCT t.target_id
		    FROM promotion_contract_targets t
		    JOIN promotion_contracts co ON co.id = t.contract_id
		    WHERE co.kind = 'external' AND t.target_type = 'external_product'
		) x
		JOIN external_products p ON p.id = x.target_id
	`).Scan(&activeCreatives, &invalidCreatives)
	if err != nil {
		return fmt.Errorf("dry-run creative-outcome projection: %w", err)
	}
	c.report.Mapped["creatives_would_be_active"] = activeCreatives
	c.report.Mapped["creatives_would_be_invalid"] = invalidCreatives
	if invalidCreatives > 0 {
		invIDs, invTotal, err := c.ids(`
			SELECT DISTINCT p.id::text
			FROM external_products p
			JOIN promotion_contract_targets t ON t.target_id = p.id AND t.target_type = 'external_product'
			JOIN promotion_contracts co ON co.id = t.contract_id AND co.kind = 'external'
			WHERE NOT (
			  p.review_status = 'approved'
			  AND EXISTS (
			      SELECT 1 FROM external_product_media m
			      WHERE m.external_product_id = p.id
			        AND m.deleted_at IS NULL
			        AND m.media_type IN ('image', 'video')
			  )
			)
		`)
		if err != nil {
			return fmt.Errorf("dry-run invalid-creative list: %w", err)
		}
		_ = invTotal
		c.add(false, "EXT_CREATIVE_WOULD_BE_INVALID",
			"product not approved or without active media; 000211 records an invalid creative (handled outcome, delivery blocked by operability)",
			invalidCreatives, invIDs)
	}

	// A7: internal targets must resolve to an existing for_sale / auction row.
	for _, kind := range []struct{ targetType, table string }{
		{"for_sale", "for_sales"},
		{"auction", "auctions"},
	} {
		ids, total, err := c.ids(`
			SELECT t.contract_id::text || ':' || t.target_id::text
			FROM promotion_contract_targets t
			JOIN promotion_contracts co ON co.id = t.contract_id
			WHERE co.kind = 'internal' AND t.target_type = $1
			  AND NOT EXISTS (
			      SELECT 1 FROM `+kind.table+` o WHERE o.id = t.target_id
			  )
		`, kind.targetType)
		if err != nil {
			return fmt.Errorf("dry-run internal orphan check %s: %w", kind.targetType, err)
		}
		c.report.Orphans["internal_target_missing_"+kind.targetType] = total
		if total > 0 {
			c.add(true, "INT_ORPHAN_TARGET",
				"internal target references a missing "+kind.table+" row",
				total, ids)
		}
	}
	return nil
}
