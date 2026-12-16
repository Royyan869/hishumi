package elasticsearch

import (
	"context"
	"time"

	"github.com/google/uuid"
	sharedpkg "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/pkg/db"
)

// ForSaleDocSourcePager is the canonical For Sale document source: every
// for_sales row joined with its backing products row for the searchable
// text (title, variety, description), versioned by the trigger-maintained
// for_sales.search_rev (migration 000147 — bumps on for_sales updates
// AND on products inserts/updates/deletes). A for_sale row without its
// products row cannot happen (FK NOT NULL, RESTRICT); the join is INNER
// so an integrity violation produces no document rather than a broken
// one. Only listings satisfying the canonical public-discovery predicate
// enter or remain in the public index.
func ForSaleDocSourcePager(ctx context.Context, tx db.Tx, after uuid.UUID, limit int) ([]SourceRow, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := tx.Query(ctx, `
		SELECT
			fps.id,
			COALESCE(prod.title, ''),
			COALESCE(v.display_name, prod.variety_custom, ''),
			COALESCE(prod.description, ''),
			fps.province_id,
			fps.city_id,
			fps.status,
			fps.created_at,
			fps.search_rev
		FROM for_sales fps
		JOIN products prod ON prod.id = fps.product_id
		LEFT JOIN varieties v ON v.id = prod.variety_id
		JOIN users u ON u.id = fps.seller_id
		WHERE fps.id > $1
		  AND `+sharedpkg.ForSalePublicDiscoveryPredicateSQL("fps", "u")+`
		ORDER BY fps.id
		LIMIT $2
	`, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SourceRow
	for rows.Next() {
		var (
			id          uuid.UUID
			title       string
			variety     string
			description string
			provinceID  *string
			cityID      *string
			status      string
			createdAt   time.Time
			rev         int64
		)
		if err := rows.Scan(&id, &title, &variety, &description, &provinceID, &cityID, &status, &createdAt, &rev); err != nil {
			return nil, err
		}
		out = append(out, SourceRow{
			ID:  id,
			Rev: rev,
			Doc: BuildForSaleDoc(id, title, variety, description, provinceID, cityID, status, createdAt),
		})
	}
	return out, rows.Err()
}

// ForSaleDocKeepSet reports which ids still satisfy the canonical
// public-discovery predicate and must keep a public document.
func ForSaleDocKeepSet(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT fps.id
		FROM for_sales fps
		JOIN users u ON u.id = fps.seller_id
		WHERE fps.id = ANY($1)
		  AND `+sharedpkg.ForSalePublicDiscoveryPredicateSQL("fps", "u")+`
	`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keep := make(map[uuid.UUID]bool, len(ids))
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		keep[id] = true
	}
	return keep, rows.Err()
}

// CountForSaleDocSourceLive reports how many rows the indexing
// authority writes as documents — the reindex validation baseline.
// The count shares the same live public-discovery predicate as indexing.
func CountForSaleDocSourceLive(ctx context.Context, tx db.Tx) (int64, error) {
	var count int64
	err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM for_sales fps
		JOIN products prod ON prod.id = fps.product_id
		JOIN users u ON u.id = fps.seller_id
		WHERE `+sharedpkg.ForSalePublicDiscoveryPredicateSQL("fps", "u")+`
	`).Scan(&count)
	return count, err
}

var _ SourcePager = ForSaleDocSourcePager
var _ KeepSetFunc = ForSaleDocKeepSet
