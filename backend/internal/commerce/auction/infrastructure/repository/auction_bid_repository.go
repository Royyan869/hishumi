package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/auction/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// AuctionBidRepository handles auction bid persistence using pgx-based DB layer.
type AuctionBidRepository struct{}

// NewAuctionBidRepository creates a new AuctionBidRepository.
func NewAuctionBidRepository() *AuctionBidRepository {
	return &AuctionBidRepository{}
}

// CreateTx persists a new auction bid within a transaction.
//
// TEMPORAL AUTHORITY INVARIANT: the INSERT column list deliberately omits
// recorded_at so the database DEFAULT clock_timestamp() fires at statement
// execution — which is after PlaceBid acquired the pair lock. Never add
// recorded_at (or bid.CreatedAt, the app wall clock) to this column list:
// that would let application time forge bid provenance and break the
// bid-win Block exception. The entity's RecordedAt field is read-only
// output populated by the read paths.
func (r *AuctionBidRepository) CreateTx(
	ctx context.Context,
	tx db.Tx,
	bid *entity.AuctionBid,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO auction_bids (
			id, auction_id, bidder_id, amount, idempotency_key, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6)
	`,
		bid.ID,
		bid.AuctionID,
		bid.BidderID,
		bid.Amount,
		bid.IdempotencyKey,
		bid.CreatedAt,
	)

	if err != nil {
		return fmt.Errorf("create auction bid failed: %w", err)
	}

	return nil
}

// GetByID retrieves an auction bid without locking.
func (r *AuctionBidRepository) GetByID(
	ctx context.Context,
	tx db.Tx,
	bidID uuid.UUID,
) (*entity.AuctionBid, error) {
	var id, auctionID, bidderID uuid.UUID
	var amount int64
	var idempotencyKey string
	var createdAt time.Time
	var recordedAt *time.Time

	err := tx.QueryRow(ctx, `
		SELECT id, auction_id, bidder_id, amount, idempotency_key, created_at, recorded_at
		FROM auction_bids
		WHERE id = $1
	`, bidID).Scan(
		&id, &auctionID, &bidderID, &amount, &idempotencyKey, &createdAt, &recordedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, fmt.Errorf("auction bid not found: %s", bidID)
		}
		return nil, fmt.Errorf("get auction bid failed: %w", err)
	}

	return &entity.AuctionBid{
		ID:             id,
		AuctionID:      auctionID,
		BidderID:       bidderID,
		Amount:         amount,
		IdempotencyKey: idempotencyKey,
		CreatedAt:      createdAt,
		RecordedAt:     recordedAt,
	}, nil
}

// GetByAuctionAndIdempotencyKey retrieves a bid by auction, bidder, and idempotency key.
// Scoped to bidder so two different bidders using the same key string are independent.
// Returns nil if not found (used for idempotency check).
func (r *AuctionBidRepository) GetByAuctionAndIdempotencyKey(
	ctx context.Context,
	tx db.Tx,
	auctionID uuid.UUID,
	bidderID uuid.UUID,
	idempotencyKey string,
) (*entity.AuctionBid, error) {
	var id uuid.UUID
	var amount int64
	var createdAt time.Time
	var recordedAt *time.Time

	err := tx.QueryRow(ctx, `
		SELECT id, amount, created_at, recorded_at
		FROM auction_bids
		WHERE auction_id = $1 AND bidder_id = $2 AND idempotency_key = $3
	`, auctionID, bidderID, idempotencyKey).Scan(
		&id, &amount, &createdAt, &recordedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil // No bid with this idempotency key for this bidder
		}
		return nil, fmt.Errorf("get auction bid by idempotency key failed: %w", err)
	}

	return &entity.AuctionBid{
		ID:             id,
		AuctionID:      auctionID,
		BidderID:       bidderID,
		Amount:         amount,
		IdempotencyKey: idempotencyKey,
		CreatedAt:      createdAt,
		RecordedAt:     recordedAt,
	}, nil
}

// ListByAuction retrieves all bids for an auction, ordered by creation time.
func (r *AuctionBidRepository) ListByAuction(
	ctx context.Context,
	tx db.Tx,
	auctionID uuid.UUID,
	limit int,
) ([]*entity.AuctionBid, error) {
	query := `
		SELECT id, auction_id, bidder_id, amount, idempotency_key, created_at, recorded_at
		FROM auction_bids
		WHERE auction_id = $1
		ORDER BY created_at DESC
	`
	if limit > 0 {
		query += " LIMIT $2"
		rows, err := tx.Query(ctx, query, auctionID, limit)
		if err != nil {
			return nil, fmt.Errorf("list auction bids failed: %w", err)
		}
		defer rows.Close()
		return r.collectRows(rows, auctionID)
	}

	rows, err := tx.Query(ctx, query, auctionID)
	if err != nil {
		return nil, fmt.Errorf("list auction bids failed: %w", err)
	}
	defer rows.Close()

	return r.collectRows(rows, auctionID)
}

// ListDistinctBidderIDs returns every distinct user who has placed a bid on the
// auction. This is the canonical realtime audience for auction-level changes
// (anti-snipe extension and end/settlement), resolved inside the producing
// transaction. It never includes the seller unless the seller actually bid
// (which the entity forbids).
func (r *AuctionBidRepository) ListDistinctBidderIDs(
	ctx context.Context,
	tx db.Tx,
	auctionID uuid.UUID,
) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT bidder_id
		FROM auction_bids
		WHERE auction_id = $1
		ORDER BY bidder_id
	`, auctionID)
	if err != nil {
		return nil, fmt.Errorf("list distinct auction bidders failed: %w", err)
	}
	defer rows.Close()

	ids := make([]uuid.UUID, 0, 8)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan auction bidder id failed: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate auction bidder ids failed: %w", err)
	}
	return ids, nil
}

// CountByAuction returns the true total number of bids for one auction. This is
// the canonical public "bid count" — never the capped page length of a bid
// listing.
func (r *AuctionBidRepository) CountByAuction(
	ctx context.Context,
	tx db.Tx,
	auctionID uuid.UUID,
) (int, error) {
	var n int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM auction_bids WHERE auction_id = $1`, auctionID).Scan(&n); err != nil {
		return 0, fmt.Errorf("count auction bids failed: %w", err)
	}
	return n, nil
}

// CountByAuctions returns bid counts for many auctions in a single query so list
// surfaces never issue an N+1 count. Auctions with zero bids are absent from the
// map; callers default to 0.
func (r *AuctionBidRepository) CountByAuctions(
	ctx context.Context,
	tx db.Tx,
	auctionIDs []uuid.UUID,
) (map[uuid.UUID]int, error) {
	out := make(map[uuid.UUID]int, len(auctionIDs))
	if len(auctionIDs) == 0 {
		return out, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT auction_id, COUNT(*)
		FROM auction_bids
		WHERE auction_id = ANY($1)
		GROUP BY auction_id
	`, auctionIDs)
	if err != nil {
		return nil, fmt.Errorf("count auction bids (batch) failed: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, fmt.Errorf("scan auction bid count failed: %w", err)
		}
		out[id] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate auction bid counts failed: %w", err)
	}
	return out, nil
}

// collectRows scans rows into AuctionBid entities.
func (r *AuctionBidRepository) collectRows(rows pgx.Rows, auctionID uuid.UUID) ([]*entity.AuctionBid, error) {
	bids, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*entity.AuctionBid, error) {
		var id, bidderID uuid.UUID
		var amount int64
		var idempotencyKey string
		var createdAt time.Time
		var recordedAt *time.Time

		err := row.Scan(&id, &auctionID, &bidderID, &amount, &idempotencyKey, &createdAt, &recordedAt)
		if err != nil {
			return nil, err
		}

		return &entity.AuctionBid{
			ID:             id,
			AuctionID:      auctionID,
			BidderID:       bidderID,
			Amount:         amount,
			IdempotencyKey: idempotencyKey,
			CreatedAt:      createdAt,
			RecordedAt:     recordedAt,
		}, nil
	})

	if err != nil {
		return nil, fmt.Errorf("scan auction bids failed: %w", err)
	}

	return bids, nil
}

// ListAuctionIDsByBidder lists distinct auctions where user has placed bids,
// ordered by most recent bid activity.
func (r *AuctionBidRepository) ListAuctionIDsByBidder(
	ctx context.Context,
	tx db.Tx,
	bidderID uuid.UUID,
) ([]uuid.UUID, error) {
	query := `
		SELECT auction_id
		FROM (
			SELECT auction_id, MAX(created_at) as last_bid_at
			FROM auction_bids
			WHERE bidder_id = $1
			GROUP BY auction_id
		) t
		ORDER BY last_bid_at DESC
	`

	rows, err := tx.Query(ctx, query, bidderID)
	if err != nil {
		return nil, fmt.Errorf("list auction IDs by bidder failed: %w", err)
	}
	defer rows.Close()

	auctionIDs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (uuid.UUID, error) {
		var auctionID uuid.UUID
		err := row.Scan(&auctionID)
		if err != nil {
			return uuid.Nil, err
		}
		return auctionID, nil
	})

	if err != nil {
		return nil, fmt.Errorf("scan auction IDs failed: %w", err)
	}

	return auctionIDs, nil
}

// GetUserLastBidForAuction retrieves the user's latest bid for an auction
// by time (Owner business truth: "bid saya" = bid terbaru, not highest).
// Returns nil if the user has not bid on this auction.
func (r *AuctionBidRepository) GetUserLastBidForAuction(
	ctx context.Context,
	tx db.Tx,
	bidderID uuid.UUID,
	auctionID uuid.UUID,
) (*entity.AuctionBid, error) {
	var id, bidAuctionID, bidBidderID uuid.UUID
	var amount int64
	var idempotencyKey string
	var createdAt time.Time
	var recordedAt *time.Time

	err := tx.QueryRow(ctx, `
		SELECT id, auction_id, bidder_id, amount, idempotency_key, created_at, recorded_at
		FROM auction_bids
		WHERE bidder_id = $1
		  AND auction_id = $2
		ORDER BY created_at DESC, id DESC
		LIMIT 1
	`, bidderID, auctionID).Scan(
		&id, &bidAuctionID, &bidBidderID, &amount, &idempotencyKey, &createdAt, &recordedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil // No bid found
		}
		return nil, fmt.Errorf("get user last bid for auction failed: %w", err)
	}

	return &entity.AuctionBid{
		ID:             id,
		AuctionID:      bidAuctionID,
		BidderID:       bidBidderID,
		Amount:         amount,
		IdempotencyKey: idempotencyKey,
		CreatedAt:      createdAt,
		RecordedAt:     recordedAt,
	}, nil
}

// GetViewerRank returns the viewer's 1-based rank among distinct bidders on
// an auction, ordered by each bidder's BEST bid (MAX amount) descending.
// The highest best-bid is rank 1. Ties are structurally impossible: PlaceBid
// rejects any amount below current_bid+bid_increment, so accepted amounts
// strictly increase and uniquely order bidders. Returns nil when the viewer
// has no bid on this auction (rank cannot be determined). This is the SINGLE
// rank authority — consumers must not recompute rank client-side.
func (r *AuctionBidRepository) GetViewerRank(
	ctx context.Context,
	tx db.Tx,
	auctionID uuid.UUID,
	viewerID uuid.UUID,
) (*int, error) {
	// MAX(amount) over zero bidder rows still yields ONE row containing NULL,
	// so a plain COUNT comparison would fabricate rank 1 for a no-bid viewer.
	// The CASE preserves SQL NULL (scanned into nil) as the canonical no-bid
	// result instead of treating NULL as the lowest possible bid.
	var rank *int
	err := tx.QueryRow(ctx, `
		WITH viewer_best AS (
			SELECT MAX(amount) AS best
			FROM auction_bids
			WHERE auction_id = $1 AND bidder_id = $2
		),
		bidder_best AS (
			SELECT bidder_id, MAX(amount) AS best
			FROM auction_bids
			WHERE auction_id = $1
			GROUP BY bidder_id
		)
		SELECT CASE
			WHEN viewer_best.best IS NULL THEN NULL
			ELSE (
				SELECT COUNT(*) + 1
				FROM bidder_best
				WHERE bidder_best.best > viewer_best.best
			)
		END
		FROM viewer_best
	`, auctionID, viewerID).Scan(&rank)

	if err != nil {
		return nil, fmt.Errorf("get viewer rank failed: %w", err)
	}

	return rank, nil
}
