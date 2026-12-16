package elasticsearch

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
)

// AuctionDocSourcePager is the canonical Auction document source: every
// auctions row joined with its backing products row for the searchable
// text (title, description), versioned by the trigger-maintained
// auctions.search_rev (migration 000150 — bumps on auctions updates
// AND on products inserts/updates/deletes). An auctions row without its
// products row cannot happen (product_id NOT NULL, FK RESTRICT); the
// join is INNER so an integrity violation produces no document rather
// than a broken one. Doc existence is eligibility-blind (any status
// keeps its document); eligibility is enforced at query time.
func AuctionDocSourcePager(ctx context.Context, tx db.Tx, after uuid.UUID, limit int) ([]SourceRow, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := tx.Query(ctx, `
		SELECT
			a.id,
			COALESCE(prod.title, ''),
			COALESCE(prod.description, ''),
			COALESCE(v.display_name, prod.variety_custom, ''),
			a.province_id,
			a.city_id,
			a.status,
			a.created_at,
			a.search_rev
		FROM auctions a
		JOIN products prod ON prod.id = a.product_id
		LEFT JOIN varieties v ON v.id = prod.variety_id
		WHERE a.id > $1
		ORDER BY a.id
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
			description string
			varietyName string
			provinceID  *string
			cityID      *string
			status      string
			createdAt   time.Time
			rev         int64
		)
		if err := rows.Scan(&id, &title, &description, &varietyName, &provinceID, &cityID, &status, &createdAt, &rev); err != nil {
			return nil, err
		}
		out = append(out, SourceRow{
			ID:  id,
			Rev: rev,
			Doc: BuildAuctionDoc(id, title, description, varietyName, provinceID, cityID, status, createdAt),
		})
	}
	return out, rows.Err()
}

// AuctionDocKeepSet reports which of the given auction ids must keep a
// document: rows that still exist. Status changes never drop documents
// (query-time validation decides eligibility); only row removal does.
func AuctionDocKeepSet(ctx context.Context, tx db.Tx, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT id
		FROM auctions
		WHERE id = ANY($1)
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

// CountAuctionDocSourceLive reports how many rows the indexing
// authority writes as documents — the reindex validation baseline.
// Eligibility-blind by design (query-time validation owns eligibility).
func CountAuctionDocSourceLive(ctx context.Context, tx db.Tx) (int64, error) {
	var count int64
	err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM auctions a
		JOIN products prod ON prod.id = a.product_id
	`).Scan(&count)
	return count, err
}

var _ SourcePager = AuctionDocSourcePager
var _ KeepSetFunc = AuctionDocKeepSet
