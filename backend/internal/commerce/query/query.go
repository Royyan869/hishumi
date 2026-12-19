// Package query is Commerce/Seller's read-only query contract consumed by
// other domains for listing/card operability facts and seller governance facts.
// All SQL over Commerce tables lives in this owner-domain package.
package query

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ForSaleOperabilityFacts is the minimal Commerce-owned For Sale state consumed
// by the promotion operability authority.
type ForSaleOperabilityFacts struct {
	ID                uuid.UUID
	SellerID          uuid.UUID
	Status            string
	Visibility        string
	QuantityAvailable int
}

// AuctionOperabilityFacts is the minimal Commerce-owned Auction state consumed
// by the promotion operability authority.
type AuctionOperabilityFacts struct {
	ID       uuid.UUID
	SellerID uuid.UUID
	Status   string
	EndAt    time.Time
}

// SellerGovernanceFacts are the Commerce/Seller-owned inputs to seller
// authority evaluation: profile existence, subscription lifecycle presence,
// and the canonical in-window subscription fact consumed by
// seller.EvaluateSellerAuthority. Account status/deletion comes from Identity's
// query contract.
//
// HasActiveSubscription is computed with the same interval rule as the
// write-side authority verdict (status='active' AND started_at <= now <
// expires_at). SubscriptionStatus/StartedAt/ExpiresAt remain the latest-row
// lifecycle projection used for coarsened seller identity status ("expired"),
// never as an authority predicate.
type SellerGovernanceFacts struct {
	UserID                uuid.UUID
	HasSellerProfile      bool
	HasSubscription       bool
	HasActiveSubscription bool
	SubscriptionStatus    string
	StartedAt             time.Time
	ExpiresAt             time.Time
}

// ForSaleCard is the hydrated public-commerce card projection consumed by the
// promotion injectors.
type ForSaleCard struct {
	ID           uuid.UUID
	Title        string
	PricePerUnit int64
	ImageURL     string
}

// AuctionCard is the hydrated public-commerce card projection consumed by the
// promotion injectors.
type AuctionCard struct {
	ID          uuid.UUID
	Title       string
	StartPrice  int64
	CurrentBid  *int64
	BuyNowPrice *int64
	StartAt     time.Time
	EndAt       time.Time
	BidCount    int
	Status      string
	ImageURL    string
}

// Reader is the owner-domain Commerce/Seller query contract consumed by
// Pricing/Promotion and the promotion injectors.
type Reader interface {
	GetForSaleOperabilityFacts(ctx context.Context, tx db.Tx, id uuid.UUID, forUpdate bool) (*ForSaleOperabilityFacts, error)
	GetForSaleOperabilityFactsBatch(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ForSaleOperabilityFacts, error)
	GetAuctionOperabilityFacts(ctx context.Context, tx db.Tx, id uuid.UUID, forUpdate bool) (*AuctionOperabilityFacts, error)
	GetAuctionOperabilityFactsBatch(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]AuctionOperabilityFacts, error)
	GetSellerGovernanceFacts(ctx context.Context, tx db.Tx, sellerIDs []uuid.UUID) (map[uuid.UUID]SellerGovernanceFacts, error)
	GetSellerStoreNames(ctx context.Context, sellerIDs []uuid.UUID) (map[uuid.UUID]string, error)
	GetPublicForSaleCards(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ForSaleCard, error)
	GetAuctionCards(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]AuctionCard, error)
	// IsProductMediaReferenced reports whether any products.media_urls slot
	// (url or thumbnail_url) still references storageKey.
	IsProductMediaReferenced(ctx context.Context, storageKey string) (bool, error)
}

// PostgresReader is the Postgres-backed Commerce/Seller query contract.
type PostgresReader struct {
	pool     *pgxpool.Pool
	identity identityquery.Reader
}

// NewPostgresReader constructs the Commerce query reader. identity is the
// Identity owner query contract used for account-state filtering of public
// discovery cards.
func NewPostgresReader(dbConn *db.DB, identity identityquery.Reader) *PostgresReader {
	var pool *pgxpool.Pool
	if dbConn != nil {
		pool = dbConn.Pool()
	}
	if identity == nil && dbConn != nil {
		identity = identityquery.NewPostgresReader(dbConn)
	}
	return &PostgresReader{pool: pool, identity: identity}
}

var _ Reader = (*PostgresReader)(nil)

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (r *PostgresReader) querier(tx db.Tx) querier {
	if tx != nil {
		return tx
	}
	if r == nil {
		return nil
	}
	return r.pool
}

// GetForSaleOperabilityFacts reads one For Sale row, optionally FOR UPDATE on
// the caller's transaction.
func (r *PostgresReader) GetForSaleOperabilityFacts(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
	forUpdate bool,
) (*ForSaleOperabilityFacts, error) {
	q := r.querier(tx)
	if q == nil {
		return nil, fmt.Errorf("commerce query: database is not configured")
	}
	lock := ""
	if forUpdate {
		lock = " FOR UPDATE"
	}
	var facts ForSaleOperabilityFacts
	err := q.QueryRow(ctx, `
		SELECT id, status::text, quantity_available, seller_id, visibility::text
		FROM for_sales
		WHERE id = $1
	`+lock, id).Scan(
		&facts.ID, &facts.Status, &facts.QuantityAvailable, &facts.SellerID, &facts.Visibility,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("commerce query for_sale operability facts: %w", err)
	}
	return &facts, nil
}

// GetForSaleOperabilityFactsBatch reads the Commerce-owned target facts for a
// list of For Sale IDs.
func (r *PostgresReader) GetForSaleOperabilityFactsBatch(
	ctx context.Context,
	ids []uuid.UUID,
) (map[uuid.UUID]ForSaleOperabilityFacts, error) {
	out := make(map[uuid.UUID]ForSaleOperabilityFacts, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	q := r.querier(nil)
	if q == nil {
		return nil, fmt.Errorf("commerce query: database is not configured")
	}
	rows, err := q.Query(ctx, `
		SELECT id, status::text, quantity_available, seller_id, visibility::text
		FROM for_sales
		WHERE id = ANY($1)
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("commerce query for_sale operability batch: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var facts ForSaleOperabilityFacts
		if err := rows.Scan(
			&facts.ID, &facts.Status, &facts.QuantityAvailable, &facts.SellerID, &facts.Visibility,
		); err != nil {
			return nil, fmt.Errorf("commerce query scan for_sale operability: %w", err)
		}
		out[facts.ID] = facts
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("commerce query iterate for_sale operability: %w", err)
	}
	return out, nil
}

// GetAuctionOperabilityFacts reads one Auction row, optionally FOR UPDATE on
// the caller's transaction.
func (r *PostgresReader) GetAuctionOperabilityFacts(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
	forUpdate bool,
) (*AuctionOperabilityFacts, error) {
	q := r.querier(tx)
	if q == nil {
		return nil, fmt.Errorf("commerce query: database is not configured")
	}
	lock := ""
	if forUpdate {
		lock = " FOR UPDATE"
	}
	var facts AuctionOperabilityFacts
	err := q.QueryRow(ctx, `
		SELECT id, status::text, seller_id, end_at
		FROM auctions
		WHERE id = $1
	`+lock, id).Scan(&facts.ID, &facts.Status, &facts.SellerID, &facts.EndAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("commerce query auction operability facts: %w", err)
	}
	return &facts, nil
}

// GetAuctionOperabilityFactsBatch reads the Commerce-owned target facts for a
// list of Auction IDs.
func (r *PostgresReader) GetAuctionOperabilityFactsBatch(
	ctx context.Context,
	ids []uuid.UUID,
) (map[uuid.UUID]AuctionOperabilityFacts, error) {
	out := make(map[uuid.UUID]AuctionOperabilityFacts, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	q := r.querier(nil)
	if q == nil {
		return nil, fmt.Errorf("commerce query: database is not configured")
	}
	rows, err := q.Query(ctx, `
		SELECT id, status::text, seller_id, end_at
		FROM auctions
		WHERE id = ANY($1)
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("commerce query auction operability batch: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var facts AuctionOperabilityFacts
		if err := rows.Scan(&facts.ID, &facts.Status, &facts.SellerID, &facts.EndAt); err != nil {
			return nil, fmt.Errorf("commerce query scan auction operability: %w", err)
		}
		out[facts.ID] = facts
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("commerce query iterate auction operability: %w", err)
	}
	return out, nil
}

// GetSellerGovernanceFacts reads Commerce-owned seller profile/subscription
// facts for the requested seller IDs. HasActiveSubscription is evaluated with
// the canonical in-window interval rule in SQL; lifecycle fields describe the
// latest subscription row for identity coarsening/display only.
func (r *PostgresReader) GetSellerGovernanceFacts(
	ctx context.Context,
	tx db.Tx,
	sellerIDs []uuid.UUID,
) (map[uuid.UUID]SellerGovernanceFacts, error) {
	out := make(map[uuid.UUID]SellerGovernanceFacts, len(sellerIDs))
	for _, id := range sellerIDs {
		out[id] = SellerGovernanceFacts{UserID: id}
	}
	if len(sellerIDs) == 0 {
		return out, nil
	}
	q := r.querier(tx)
	if q == nil {
		return nil, fmt.Errorf("commerce query: database is not configured")
	}

	profileRows, err := q.Query(ctx, `
		SELECT DISTINCT user_id FROM seller_profiles WHERE user_id = ANY($1)
	`, sellerIDs)
	if err != nil {
		return nil, fmt.Errorf("commerce query seller profile facts: %w", err)
	}
	for profileRows.Next() {
		var id uuid.UUID
		if err := profileRows.Scan(&id); err != nil {
			profileRows.Close()
			return nil, fmt.Errorf("commerce query scan seller profile fact: %w", err)
		}
		facts := out[id]
		facts.HasSellerProfile = true
		out[id] = facts
	}
	if err := profileRows.Err(); err != nil {
		profileRows.Close()
		return nil, fmt.Errorf("commerce query iterate seller profile facts: %w", err)
	}
	profileRows.Close()

	rows, err := q.Query(ctx, `
		SELECT DISTINCT ON (s.user_id)
			s.user_id,
			s.status::text,
			s.started_at,
			s.expires_at,
			EXISTS (
				SELECT 1
				FROM seller_subscriptions active
				WHERE active.user_id = s.user_id
				  AND active.status = 'active'
				  AND active.started_at <= NOW()
				  AND NOW() < active.expires_at
			) AS has_active_subscription
		FROM seller_subscriptions s
		WHERE s.user_id = ANY($1)
		ORDER BY s.user_id, s.created_at DESC
	`, sellerIDs)
	if err != nil {
		return nil, fmt.Errorf("commerce query seller subscription facts: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var status string
		var startedAt, expiresAt *time.Time
		var hasActive bool
		if err := rows.Scan(&id, &status, &startedAt, &expiresAt, &hasActive); err != nil {
			return nil, fmt.Errorf("commerce query scan seller subscription fact: %w", err)
		}
		facts := out[id]
		facts.HasSubscription = true
		facts.HasActiveSubscription = hasActive
		facts.SubscriptionStatus = status
		if startedAt != nil {
			facts.StartedAt = *startedAt
		}
		if expiresAt != nil {
			facts.ExpiresAt = *expiresAt
		}
		out[id] = facts
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("commerce query iterate seller subscription facts: %w", err)
	}
	return out, nil
}

// GetSellerStoreNames returns the Commerce-owned store name for each seller
// profile that exists.
func (r *PostgresReader) GetSellerStoreNames(
	ctx context.Context,
	sellerIDs []uuid.UUID,
) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string, len(sellerIDs))
	if len(sellerIDs) == 0 {
		return out, nil
	}
	q := r.querier(nil)
	if q == nil {
		return nil, fmt.Errorf("commerce query: database is not configured")
	}
	rows, err := q.Query(ctx, `
		SELECT user_id, COALESCE(store_name, '') FROM seller_profiles WHERE user_id = ANY($1)
	`, sellerIDs)
	if err != nil {
		return nil, fmt.Errorf("commerce query seller store names: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("commerce query scan seller store name: %w", err)
		}
		out[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("commerce query iterate seller store names: %w", err)
	}
	return out, nil
}

// GetPublicForSaleCards returns the publicly discoverable For Sale cards for
// the requested IDs using the canonical Commerce discovery predicate plus the
// Identity account-active/non-deleted facts supplied by the Identity contract.
func (r *PostgresReader) GetPublicForSaleCards(
	ctx context.Context,
	ids []uuid.UUID,
) (map[uuid.UUID]ForSaleCard, error) {
	out := make(map[uuid.UUID]ForSaleCard)
	if len(ids) == 0 {
		return out, nil
	}
	if r.identity == nil {
		return nil, fmt.Errorf("commerce query: identity query contract is not configured")
	}
	q := r.querier(nil)
	if q == nil {
		return nil, fmt.Errorf("commerce query: database is not configured")
	}

	rows, err := q.Query(ctx, `
		SELECT fps.id, p.title, fps.price_per_unit, p.media_urls, fps.seller_id
		FROM for_sales fps
		JOIN products p ON p.id = fps.product_id
		WHERE fps.id = ANY($1)
		  AND fps.status = 'active'
		  AND fps.visibility = 'public'
		  AND fps.quantity_available > 0
		  AND EXISTS (SELECT 1 FROM seller_profiles sp WHERE sp.user_id = fps.seller_id)
		  AND EXISTS (
			SELECT 1 FROM seller_subscriptions ms
			WHERE ms.user_id = fps.seller_id
			  AND ms.status = 'active'
			  AND ms.started_at <= NOW()
			  AND NOW() < ms.expires_at
		  )
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("commerce query public for_sale cards: %w", err)
	}
	defer rows.Close()

	type candidate struct {
		card      ForSaleCard
		sellerID  uuid.UUID
		mediaURLs json.RawMessage
	}
	candidates := make([]candidate, 0)
	sellerIDs := make([]uuid.UUID, 0)
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.card.ID, &c.card.Title, &c.card.PricePerUnit, &c.mediaURLs, &c.sellerID); err != nil {
			return nil, fmt.Errorf("commerce query scan public for_sale card: %w", err)
		}
		candidates = append(candidates, c)
		sellerIDs = append(sellerIDs, c.sellerID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("commerce query iterate public for_sale cards: %w", err)
	}

	facts, err := r.identity.GetUsersFacts(ctx, sellerIDs)
	if err != nil {
		return nil, fmt.Errorf("commerce query public for_sale identity facts: %w", err)
	}
	for _, c := range candidates {
		idFacts, ok := facts[c.sellerID]
		if !ok || idFacts.AccountStatus != "active" || idFacts.IsDeleted {
			continue
		}
		c.card.ImageURL = firstMediaURL(c.mediaURLs)
		out[c.card.ID] = c.card
	}
	return out, nil
}

// GetAuctionCards returns hydrated public Auction cards for the requested IDs
// (scheduled/active only), owned entirely by Commerce.
func (r *PostgresReader) GetAuctionCards(
	ctx context.Context,
	ids []uuid.UUID,
) (map[uuid.UUID]AuctionCard, error) {
	out := make(map[uuid.UUID]AuctionCard)
	if len(ids) == 0 {
		return out, nil
	}
	q := r.querier(nil)
	if q == nil {
		return nil, fmt.Errorf("commerce query: database is not configured")
	}

	rows, err := q.Query(ctx, `
		SELECT a.id, p.title, a.start_price, a.current_bid, a.buy_now_price,
		       a.start_at, a.end_at, a.status::text, p.media_urls,
		       (SELECT COUNT(*) FROM auction_bids ab WHERE ab.auction_id = a.id)
		FROM auctions a
		LEFT JOIN products p ON p.id = a.product_id
		WHERE a.id = ANY($1)
		  AND a.status IN ('scheduled', 'active')
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("commerce query auction cards: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var card AuctionCard
		var mediaURLs json.RawMessage
		if err := rows.Scan(
			&card.ID, &card.Title, &card.StartPrice, &card.CurrentBid, &card.BuyNowPrice,
			&card.StartAt, &card.EndAt, &card.Status, &mediaURLs, &card.BidCount,
		); err != nil {
			return nil, fmt.Errorf("commerce query scan auction card: %w", err)
		}
		card.ImageURL = firstMediaURL(mediaURLs)
		out[card.ID] = card
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("commerce query iterate auction cards: %w", err)
	}
	return out, nil
}

// IsProductMediaReferenced reports whether any products.media_urls slot still
// references storageKey. Matching is exact (no SQL LIKE wildcards) against the
// raw key, URL paths ending in /{key}, or URL query references, for both the
// canonical object shape and legacy bare-string slots.
func (r *PostgresReader) IsProductMediaReferenced(ctx context.Context, storageKey string) (bool, error) {
	if storageKey == "" {
		return true, nil
	}
	if r == nil || r.pool == nil {
		return false, fmt.Errorf("commerce query: database is not configured")
	}
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM products,
				LATERAL jsonb_array_elements(
					CASE WHEN jsonb_typeof(media_urls) = 'array'
						THEN media_urls ELSE '[]'::jsonb END
				) AS elem
			WHERE COALESCE(elem->>'url', '') = $1
			   OR right(COALESCE(elem->>'url', ''), length($1) + 1) = '/' || $1
			   OR position('/' || $1 || '?' in COALESCE(elem->>'url', '')) > 0
			   OR COALESCE(elem->>'thumbnail_url', '') = $1
			   OR right(COALESCE(elem->>'thumbnail_url', ''), length($1) + 1) = '/' || $1
			   OR position('/' || $1 || '?' in COALESCE(elem->>'thumbnail_url', '')) > 0
			   OR (
					jsonb_typeof(elem) = 'string' AND (
						(elem #>> '{}') = $1
						OR right(elem #>> '{}', length($1) + 1) = '/' || $1
						OR position('/' || $1 || '?' in (elem #>> '{}')) > 0
					)
				)
		)
	`, storageKey).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("commerce query product media reference: %w", err)
	}
	return exists, nil
}

func firstMediaURL(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var urls []string
	if err := json.Unmarshal(raw, &urls); err == nil {
		if len(urls) > 0 {
			return urls[0]
		}
		return ""
	}
	var items []struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return ""
	}
	if len(items) > 0 {
		return items[0].URL
	}
	return ""
}
