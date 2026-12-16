package cutover

import (
	"context"
	"fmt"
)

// checkMediaKeys mirrors the 000211 asset model: DISTINCT ON (storage_key)
// ordered by created_at keeps the earliest row, silently, when one key maps
// to several rows. Any key whose rows disagree on the carried bytes is a
// blocker; identical bytes dedupe benignly (warning with proof numbers).
func checkMediaKeys(c *dryRunChecker) error {
	ctx := context.Background()

	// B1: cross-owner sharing. 000211 preflight raises, so any row blocks.
	crossIDs, crossTotal, err := c.ids(`
		SELECT m.storage_key
		FROM external_product_media m
		JOIN external_products p ON p.id = m.external_product_id
		WHERE m.deleted_at IS NULL
		GROUP BY m.storage_key
		HAVING COUNT(DISTINCT p.owner_user_id) > 1
	`)
	if err != nil {
		return fmt.Errorf("dry-run cross-owner key check: %w", err)
	}
	c.report.Duplicates["storage_key_cross_owner"] = crossTotal
	if crossTotal > 0 {
		c.add(true, "MEDIA_KEY_CROSS_OWNER",
			"storage key shared across different owners; 000211 preflight raises and the migration fails",
			crossTotal, crossIDs)
	}

	// B2/B3: same key on several rows (any ownership). Split by byte
	// identity: identical (media_type, url) dedupes benignly; anything else
	// would be resolved by silent earliest-row pick.
	rows, err := c.tx.Query(ctx, `
		SELECT m.storage_key,
		       COUNT(*),
		       COUNT(DISTINCT m.media_type || chr(31) || m.url),
		       COUNT(DISTINCT p.owner_user_id),
		       COUNT(DISTINCT p.id)
		FROM external_product_media m
		JOIN external_products p ON p.id = m.external_product_id
		WHERE m.deleted_at IS NULL
		  AND m.media_type IN ('image', 'video')
		GROUP BY m.storage_key
		HAVING COUNT(*) > 1
	`)
	if err != nil {
		return fmt.Errorf("dry-run duplicate-key scan: %w", err)
	}
	var benignTotal, benignKeys int
	var benignIDs []string
	var hostileTotal, hostileKeys int
	var hostileIDs []string
	for rows.Next() {
		var key string
		var n, variants, owners, products int
		if err := rows.Scan(&key, &n, &variants, &owners, &products); err != nil {
			rows.Close()
			return err
		}
		if variants == 1 {
			benignKeys++
			benignTotal += n
			if len(benignIDs) < dryRunMaxIDs {
				benignIDs = append(benignIDs, key)
			}
		} else {
			hostileKeys++
			hostileTotal += n
			if len(hostileIDs) < dryRunMaxIDs {
				hostileIDs = append(hostileIDs, key)
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	c.report.Duplicates["storage_key_same_bytes_keys"] = benignKeys
	c.report.Duplicates["storage_key_same_bytes_rows"] = benignTotal
	c.report.Ambiguous["storage_key_diff_bytes_keys"] = hostileKeys
	c.report.Ambiguous["storage_key_diff_bytes_rows"] = hostileTotal
	// Same-owner duplicates with identical bytes are a subset view operators
	// expect; count them explicitly for the report.
	var sameOwnerDup int
	if err := c.tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM (
		    SELECT m.storage_key
		    FROM external_product_media m
		    JOIN external_products p ON p.id = m.external_product_id
		    WHERE m.deleted_at IS NULL
		      AND m.media_type IN ('image', 'video')
		    GROUP BY m.storage_key
		    HAVING COUNT(*) > 1 AND COUNT(DISTINCT p.owner_user_id) = 1
		) x
	`).Scan(&sameOwnerDup); err != nil {
		return fmt.Errorf("dry-run same-owner dup count: %w", err)
	}
	c.report.Duplicates["storage_key_same_owner_keys"] = sameOwnerDup
	if benignKeys > 0 {
		c.add(false, "MEDIA_KEY_SAME_BYTES",
			"duplicate key with identical bytes; 000211 dedupes to one asset shared by the creatives (benign, associations preserved)",
			benignKeys, benignIDs)
	}
	if hostileKeys > 0 {
		c.add(true, "MEDIA_KEY_DIFF_BYTES",
			"duplicate key with differing bytes; 000211 DISTINCT ON keeps the earliest row silently and can attach wrong media",
			hostileKeys, hostileIDs)
	}

	// B4: soft-deleted media is excluded from the backfill; report the
	// excluded volume so nothing disappears unnoticed.
	excluded, err := c.count("external_product_media", `deleted_at IS NOT NULL`)
	if err != nil {
		return err
	}
	c.report.Mapped["media_soft_deleted_excluded"] = excluded
	if excluded > 0 {
		c.add(false, "MEDIA_SOFT_DELETED_EXCLUDED",
			"soft-deleted media rows are excluded from asset dedupe by 000211 (no bytes copied, no rows touched)",
			excluded, nil)
	}

	// B5: duplicate sort_order inside one product. 000211 renumbers
	// deterministically preserving (sort_order, created_at) order, so the
	// visual sequence is kept; flag it because the stored order changes.
	dupSortRows, err := c.tx.Query(ctx, `
		SELECT m.external_product_id::text || ':' || m.sort_order::text, COUNT(*)
		FROM external_product_media m
		WHERE m.deleted_at IS NULL
		GROUP BY m.external_product_id, m.sort_order
		HAVING COUNT(*) > 1
	`)
	if err != nil {
		return fmt.Errorf("dry-run sort-order scan: %w", err)
	}
	var dupSortTotal int
	var dupSortIDs []string
	for dupSortRows.Next() {
		var label string
		var n int
		if err := dupSortRows.Scan(&label, &n); err != nil {
			dupSortRows.Close()
			return err
		}
		dupSortTotal += n
		if len(dupSortIDs) < dryRunMaxIDs {
			dupSortIDs = append(dupSortIDs, label)
		}
	}
	dupSortRows.Close()
	if err := dupSortRows.Err(); err != nil {
		return err
	}
	c.report.Ambiguous["media_duplicate_sort_order_rows"] = dupSortTotal
	if dupSortTotal > 0 {
		c.add(false, "MEDIA_SORT_ORDER_DUP",
			"duplicate sort_order inside one product; 000211 renumbers deterministically keeping (sort_order, created_at) sequence",
			dupSortTotal, dupSortIDs)
	}
	return nil
}
