package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	sharedpkg "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/discovery/search/entity"
	searchRepo "github.com/hishumi/backend/internal/discovery/search/repository"
	"github.com/hishumi/backend/internal/governance/verification/publickyc"
	"github.com/hishumi/backend/pkg/db"
)

// SearchRepositoryImpl implements the search repository. Users, For Sale
// and Auction search are backed by Elasticsearch indexes (the single
// text-matching engine per domain); Content search still queries
// PostgreSQL directly.
type SearchRepositoryImpl struct {
	usersEngine   searchRepo.UsersSearchEngine
	forSaleEngine searchRepo.ForSaleSearchEngine
	auctionEngine searchRepo.AuctionSearchEngine
}

// NewSearchRepository creates a new SearchRepositoryImpl. The engines
// are the Elasticsearch-backed search authorities; nil is tolerated only
// so non-search construction paths stay testable — the matching domain
// then answers ErrSearchUnavailable instead of silently degrading.
func NewSearchRepository(usersEngine searchRepo.UsersSearchEngine, forSaleEngine searchRepo.ForSaleSearchEngine, auctionEngine searchRepo.AuctionSearchEngine) searchRepo.SearchRepository {
	return &SearchRepositoryImpl{usersEngine: usersEngine, forSaleEngine: forSaleEngine, auctionEngine: auctionEngine}
}

// ============================================================================
// SEARCH HISTORY
// ============================================================================

// AddSearchHistory adds a new search history entry.
func (r *SearchRepositoryImpl) AddSearchHistory(ctx context.Context, tx db.Tx, userID uuid.UUID, query string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO search_history (id, user_id, query, created_at)
		VALUES ($1, $2, $3, NOW())
	`, uuid.New(), userID, query)
	return err
}

// GetSearchHistory retrieves search history for a user, most recent first.
func (r *SearchRepositoryImpl) GetSearchHistory(ctx context.Context, tx db.Tx, userID uuid.UUID, limit int) ([]*entity.SearchHistory, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, user_id, query, created_at
		FROM search_history
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []*entity.SearchHistory
	for rows.Next() {
		var h entity.SearchHistory
		if err := rows.Scan(&h.ID, &h.UserID, &h.Query, &h.CreatedAt); err != nil {
			return nil, err
		}
		history = append(history, &h)
	}
	return history, nil
}

// ClearSearchHistory deletes all search history entries for a user.
func (r *SearchRepositoryImpl) ClearSearchHistory(ctx context.Context, tx db.Tx, userID uuid.UUID) error {
	_, err := tx.Exec(ctx, `
		DELETE FROM search_history
		WHERE user_id = $1
	`, userID)
	return err
}

// DeleteSearchHistory deletes a specific search history entry.
func (r *SearchRepositoryImpl) DeleteSearchHistory(ctx context.Context, tx db.Tx, id uuid.UUID, userID uuid.UUID) error {
	_, err := tx.Exec(ctx, `
		DELETE FROM search_history
		WHERE id = $1 AND user_id = $2
	`, id, userID)
	return err
}

// TrimSearchHistory keeps only the last 20 searches per user.
// Deletes the oldest entries if count exceeds 20.
func (r *SearchRepositoryImpl) TrimSearchHistory(ctx context.Context, tx db.Tx, userID uuid.UUID) error {
	_, err := tx.Exec(ctx, `
		DELETE FROM search_history
		WHERE id IN (
			SELECT id FROM search_history
			WHERE user_id = $1
			ORDER BY created_at DESC
			OFFSET 20
		)
	`, userID)
	return err
}

// ============================================================================
// FOR SALE SEARCH
// ============================================================================

// searchForSaleMaxCandidateScan is the safety bound on how many engine
// candidates a single request examines while assembling a page. A
// rejected-heavy query that hits the bound returns a short page with
// has_more=true and a cursor that marks every consumed row — the next
// request continues the scan; nothing is silently lost.
const searchForSaleMaxCandidateScan = 2000

// SearchForSales is the CANONICAL public For Sale search authority
// (GET /api/v1/search/for-sale).
//
// Text matching and ordering live in the Elasticsearch For Sale index
// (tiered match over title/variety/description: whole-token, prefix, and
// n-gram infix — NO SQL fallback and NO second matching implementation).
// The canonical ordering is relevance-ranked (_score DESC) with recency
// and id tie-breaks (created_at DESC, id DESC); the wire cursor carries
// the full triple "<score>|<RFC3339Nano>|<uuid>" and has_more is derived
// from the limit+1 probe.
//
// PostgreSQL remains the eligibility AND display authority: the full
// candidate page is re-validated in ONE batched query (seller must be a
// live active account — Owner decision, Nov 2026: suspended/banned/
// deleted sellers are excluded; inventory must be active and in-stock;
// live market authority via the canonical predicate), and every display
// field is loaded from the database, never from the index document.
// Database-rejected candidates are invisible: they neither appear nor
// consume the keyset — the cursor was computed from the RAW candidate
// boundary, so the next page resumes exactly after the last examined
// candidate and eligible results are never silently skipped.
//
// PAGE ASSEMBLY: candidates are fetched in batches, validated, and
// folded into the page one by one. The keyset cursor advances ONLY past
// delivered rows and database-rejected rows — an eligible row that does
// not fit the page is left unconsumed, so the next page resumes exactly
// at it. A rejected candidate therefore NEVER consumes a visible page
// slot: the scan continues (bounded by searchForSaleMaxCandidateScan)
// until the page is filled with VALID rows or the raw candidates are
// exhausted. has_more is exact: true iff an unconsumed raw candidate
// (or unprobed scan-bound continuation) remains after the last consumed
// row.
func (r *SearchRepositoryImpl) SearchForSales(ctx context.Context, tx db.Tx, filters entity.ForSaleSearchFilters) ([]*entity.ForSalePreview, *entity.ForSaleCursor, error) {
	if r.forSaleEngine == nil {
		return nil, nil, entity.ErrSearchUnavailable
	}
	limit := filters.Limit
	if limit <= 0 {
		limit = 20
	}

	valid := make([]*entity.ForSalePreview, 0, limit)
	var consumed *entity.ForSaleCursor // last delivered-or-rejected examined row
	scanAfter := filters.Cursor
	scanned := 0
	hasMore := false

	for len(valid) < limit && scanned < searchForSaleMaxCandidateScan {
		fetchSize := limit - len(valid) + 1
		candidates, err := r.forSaleEngine.SearchForSaleCandidates(ctx, filters.Query, filters.Varieties, filters.LocationProvinceID, filters.LocationCityID, scanAfter, fetchSize)
		if err != nil {
			return nil, nil, fmt.Errorf("search for-sale: %w: %w", entity.ErrSearchUnavailable, err)
		}
		if len(candidates) == 0 {
			break // raw candidates exhausted
		}
		scanned += len(candidates)

		validByID, err := r.validateForSaleCandidates(ctx, tx, candidates, filters)
		if err != nil {
			return nil, nil, err
		}

		stop := false
		for _, c := range candidates {
			preview, eligible := validByID[c.ID]
			if eligible && len(valid) < limit {
				valid = append(valid, preview)
				consumed = &entity.ForSaleCursor{Score: c.Score, CreatedAt: c.CreatedAt, ID: c.ID}
				continue
			}
			if eligible {
				// Page is full and the next raw row is ELIGIBLE: it must
				// lead the next page — leave it unconsumed.
				hasMore = true
				stop = true
				break
			}
			// Rejected by PostgreSQL: consumed forever, never visible.
			consumed = &entity.ForSaleCursor{Score: c.Score, CreatedAt: c.CreatedAt, ID: c.ID}
		}
		if stop {
			break
		}
		if len(candidates) < fetchSize {
			break // raw exhausted → hasMore stays false
		}
		if len(valid) == limit {
			// Page filled exactly at the end of a FULL fetch: probe
			// whether any raw candidate continues past the last consumed
			// row so has_more stays exact.
			probe, err := r.forSaleEngine.SearchForSaleCandidates(ctx, filters.Query, filters.Varieties, filters.LocationProvinceID, filters.LocationCityID, consumed, 1)
			if err != nil {
				return nil, nil, fmt.Errorf("search for-sale probe: %w: %w", entity.ErrSearchUnavailable, err)
			}
			hasMore = len(probe) > 0
			break
		}
		scanAfter = consumed // every fetched row consumed; keep scanning
	}
	if !hasMore && scanned >= searchForSaleMaxCandidateScan && len(valid) < limit {
		// Safety bound reached with an incomplete page: raw candidates
		// may continue — continuation is safe because the cursor marks
		// every consumed row.
		hasMore = true
	}

	var nextCursor *entity.ForSaleCursor
	if hasMore && consumed != nil {
		nextCursor = consumed
	}
	return valid, nextCursor, nil
}

// validateForSaleCandidates re-validates one batch of engine candidates
// against PostgreSQL in a SINGLE query and loads every display field at
// the same time. The projection columns match the wire adapter exactly;
// eligibility predicates mirror the canonical read-side rules (active
// inventory, in-stock, live active seller — suspended/banned/deleted
// sellers excluded per Owner — and live market authority).
//
// PRICE FILTER (Owner contract): optional inclusive bounds on
// for_sales.price_per_unit — the canonical listing price loaded into
// ForSalePreview.Price. Applied inside this query so out-of-range
// candidates are rejected before SearchForSales fills the keyset page;
// they never consume a visible page slot. nil bounds are SQL NULL and
// never coerce to zero.
func (r *SearchRepositoryImpl) validateForSaleCandidates(
	ctx context.Context,
	tx db.Tx,
	candidates []entity.ForSaleCandidate,
	filters entity.ForSaleSearchFilters,
) (map[uuid.UUID]*entity.ForSalePreview, error) {
	ids := make([]uuid.UUID, 0, len(candidates))
	for _, c := range candidates {
		ids = append(ids, c.ID)
	}

	rows, err := tx.Query(ctx, `
		SELECT
			fps.id, prod.title, prod.description,
			COALESCE(v.display_name, prod.variety_custom, ''),
			fps.price_per_unit,
			prod.media_urls, fps.seller_id, fps.created_at,
			COALESCE(p.username, '')               as seller_username,
			COALESCE(sp.store_name, '')            as seller_farm_name,
			COALESCE(p.avatar_url, '')             as seller_avatar_url,
			COALESCE(u.account_status::text, '')   as seller_account_status,
			(u.deleted_at IS NOT NULL)             as seller_is_deleted,
			COALESCE(ss.status::text, '')          as seller_subscription_status,
			fps.quantity_available,
			fps.inventory_model::text,
			fps.negotiation_enabled,
			fps.status::text,
			fps.updated_at,
			prod.size_cm,
			prod.age_months,
			prod.gender,
			prod.breeder,
			prod.bloodline,
			prod.certificates,
			prod.preparation_time,
			fps.province_id,
			fps.city_id
		FROM for_sales fps
		JOIN products prod ON prod.id = fps.product_id
		LEFT JOIN varieties v ON v.id = prod.variety_id
		JOIN users u ON u.id = fps.seller_id
		LEFT JOIN seller_profiles sp ON sp.user_id = fps.seller_id
		LEFT JOIN user_profiles p ON p.user_id = fps.seller_id
		LEFT JOIN LATERAL (
		    SELECT status, started_at, expires_at
		    FROM seller_subscriptions
		    WHERE user_id = fps.seller_id
		    ORDER BY created_at DESC
		    LIMIT 1
		) ss ON true
		WHERE fps.id = ANY($1)
			AND `+sharedpkg.ForSalePublicDiscoveryPredicateSQL("fps", "u")+`
			AND fps.province_id IS NOT NULL
			AND fps.city_id IS NOT NULL
			AND ($2::bigint IS NULL OR fps.price_per_unit >= $2)
			AND ($3::bigint IS NULL OR fps.price_per_unit <= $3)
			AND ($4::text IS NULL OR fps.province_id = $4)
			AND ($5::text IS NULL OR fps.city_id = $5)
			AND ($6::text[] IS NULL OR COALESCE(v.display_name, prod.variety_custom, '') = ANY($6))
			AND ($7::int IS NULL OR prod.size_cm >= $7)
			AND ($8::int IS NULL OR prod.size_cm <= $8)
			AND ($9::int IS NULL OR prod.age_months >= $9)
			AND ($10::int IS NULL OR prod.age_months <= $10)
			AND ($11::text[] IS NULL OR prod.gender = ANY($11))
			AND ($12::text[] IS NULL OR prod.breeder = ANY($12))
			AND ($13::text[] IS NULL OR prod.bloodline = ANY($13))
			AND ($14::boolean IS NULL OR $14 = (cardinality(prod.certificates) > 0))
			AND ($15::boolean IS NULL OR fps.negotiation_enabled = $15)
	`, ids, filters.MinPrice, filters.MaxPrice, filters.LocationProvinceID, filters.LocationCityID,
		nilIfEmpty(filters.Varieties), filters.MinSizeCm, filters.MaxSizeCm,
		filters.MinAgeMonths, filters.MaxAgeMonths,
		nilIfEmpty(filters.Genders), nilIfEmpty(filters.Breeders), nilIfEmpty(filters.Bloodlines),
		filters.HasCertificates, filters.NegotiationEnabled)
	if err != nil {
		return nil, fmt.Errorf("validate search for-sale failed: %w", err)
	}
	defer rows.Close()

	validByID := make(map[uuid.UUID]*entity.ForSalePreview, len(ids))
	for rows.Next() {
		var l entity.ForSalePreview
		var mediaURLsJSON json.RawMessage
		var sellerUsername, sellerFarmName, sellerAvatarURL string
		var sellerAccountStatus, sellerSubscriptionStatus string
		var sellerIsDeleted bool
		var quantityAvailable int
		var inventoryModel, forSaleStatus string
		var negotiationEnabled bool
		var updatedAt time.Time
		var sizeCm, ageMonths *int
		var gender, breeder, bloodline, preparationTime *string
		var certificates []string
		var provinceID, cityID *string

		err := rows.Scan(
			&l.ID, &l.Title, &l.Description, &l.Variety, &l.Price,
			&mediaURLsJSON, &l.SellerID, &l.CreatedAt,
			&sellerUsername, &sellerFarmName, &sellerAvatarURL,
			&sellerAccountStatus, &sellerIsDeleted, &sellerSubscriptionStatus,
			&quantityAvailable, &inventoryModel, &negotiationEnabled,
			&forSaleStatus, &updatedAt, &sizeCm, &ageMonths, &gender,
			&breeder, &bloodline, &certificates, &preparationTime,
			&provinceID, &cityID,
		)
		if err != nil {
			return nil, err
		}

		l.SellerUsername = sellerUsername
		l.SellerFarmName = sellerFarmName
		l.SellerAvatarURL = sellerAvatarURL
		l.SellerAccountStatus = sellerAccountStatus
		l.SellerIsDeleted = sellerIsDeleted
		l.SellerSubscriptionStatus = sellerSubscriptionStatus
		l.QuantityAvailable = quantityAvailable
		l.InventoryModel = inventoryModel
		l.NegotiationEnabled = negotiationEnabled
		l.Status = forSaleStatus
		l.UpdatedAt = updatedAt
		l.SizeCm = sizeCm
		l.AgeMonths = ageMonths
		l.Gender = gender
		l.Breeder = breeder
		l.Bloodline = bloodline
		l.Certificates = certificates
		l.PreparationTime = preparationTime
		l.ProvinceID = provinceID
		l.CityID = cityID

		// Parse media URLs
		if len(mediaURLsJSON) > 0 && string(mediaURLsJSON) != "null" {
			json.Unmarshal(mediaURLsJSON, &l.MediaURLs)
		}

		preview := l
		validByID[l.ID] = &preview
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sellerIDs := make([]uuid.UUID, 0, len(validByID))
	for _, preview := range validByID {
		sellerIDs = append(sellerIDs, preview.SellerID)
	}
	verified, err := publickyc.LoadVerified(ctx, tx, sellerIDs)
	if err != nil {
		return nil, err
	}
	for _, preview := range validByID {
		preview.SellerIsKYCVerified = verified[preview.SellerID]
	}
	return validByID, nil
}

// ============================================================================
// CONTENT SEARCH
// ============================================================================

// SearchPost performs full-text search on content.
//
// Matches: caption (via c.search_vector), hashtags.
//
// Author identity is sourced from user_profiles (username, avatar_url) —
// trigramSearchWords extracts the words eligible for the trigram
// partial-word branch: trimmed whitespace-separated tokens with at
// least 3 runes. Queries without such a word (empty, 1–2 chars, or only
// short tokens) get no trigram branch and keep exactly the prior
// FTS+hashtag behavior.
func trigramSearchWords(query string) []string {
	var out []string
	for _, w := range strings.Fields(query) {
		if len([]rune(w)) >= 3 {
			out = append(out, w)
		}
	}
	return out
}

// escapeLikePattern escapes LIKE metacharacters so a trigram substring
// predicate matches its input literally.
func escapeLikePattern(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// the canonical PUBLIC identity binding. PRIVACY: full_name is KYC/private
// data and is never projected on this surface. users.email is NEVER
// projected per viewer-context-contract.md §4.1.
//
// Username is COALESCEd to ” when the profile row is absent; avatar_url
// remains nullable. Mobile DTO already parses author.username/avatar_url
// (search_dto.dart ContentSearchResultDto.fromJson) and tolerates
// empty username and null avatar_url.
func (r *SearchRepositoryImpl) SearchPost(ctx context.Context, tx db.Tx, filters entity.SearchFilters) ([]*entity.PostPreview, int, error) {
	// GROUP BY c.id (primary key) already deduplicates rows; SELECT DISTINCT
	// is therefore redundant and conflicts with ORDER BY ts_rank(...) under
	// the postgres rule "for SELECT DISTINCT, ORDER BY expressions must
	// appear in select list" (SQLSTATE 42P10). Visibility predicates and
	// row count are unchanged.
	baseQuery := `
		SELECT
			c.id, c.author_id,
			CASE WHEN c.original_author_id IS NOT NULL THEN 'repost' ELSE 'post' END AS type,
			c.caption, c.created_at,
			COALESCE(
				ARRAY_AGG(DISTINCT cm.media_url ORDER BY cm.media_url) FILTER (WHERE cm.media_url IS NOT NULL),
				ARRAY[]::TEXT[]
			) as media_urls,
			-- Authoritative media type per URL, aligned 1:1 with media_urls by
			-- the SAME ORDER BY media_url (DISTINCT ON keeps one type per URL,
			-- exactly like the DISTINCT above). The delivery projection needs
			-- it to pick a safe image thumbnail / video poster.
			COALESCE(
				(
					SELECT ARRAY_AGG(x.media_type ORDER BY x.media_url)
					FROM (
						SELECT DISTINCT ON (pm.media_url)
							pm.media_url,
							pm.media_type::text AS media_type
						FROM post_media pm
						WHERE pm.post_id = c.id AND pm.media_url IS NOT NULL
						ORDER BY pm.media_url, pm.media_type::text
					) x
				),
				ARRAY[]::TEXT[]
			) as media_types,
			COALESCE(
				(
					SELECT ARRAY_AGG(COALESCE(x.thumbnail_url, '') ORDER BY x.media_url)
					FROM (
						SELECT DISTINCT ON (pm.media_url)
							pm.media_url,
							pm.thumbnail_url
						FROM post_media pm
						WHERE pm.post_id = c.id AND pm.media_url IS NOT NULL
						ORDER BY pm.media_url
					) x
				),
				ARRAY[]::TEXT[]
			) as media_thumbnails,
			COALESCE(
				(
					SELECT ARRAY_AGG(COALESCE(x.status, '') ORDER BY x.media_url)
					FROM (
						SELECT DISTINCT ON (pm.media_url)
							pm.media_url,
							pm.status
						FROM post_media pm
						WHERE pm.post_id = c.id AND pm.media_url IS NOT NULL
						ORDER BY pm.media_url
					) x
				),
				ARRAY[]::TEXT[]
			) as media_statuses,
			COALESCE(up.username, '') as author_username,
			up.avatar_url as author_avatar_url
		FROM posts c
		LEFT JOIN post_media cm ON cm.post_id = c.id
		LEFT JOIN post_resource_occurrences occ ON occ.post_id = c.id
		LEFT JOIN user_profiles up ON up.user_id = c.author_id
		JOIN users u ON u.id = c.author_id
		WHERE c.status = 'active' AND c.deleted_at IS NULL AND c.is_hidden = false
		  -- F1-B1 (2026-06-14): exclude content from suspended/banned/deleted authors.
		  -- Social content doctrine: suspended authors are also excluded (commerce
		  -- forSale/auction search applies the same active-only subject gate).
		  -- account_status enum: 'active'|'suspended'|'banned'. Deletion = deleted_at IS NOT NULL.
		  AND u.account_status = 'active' AND u.deleted_at IS NULL
		  -- V-VISIBILITY: search only surfaces public content.
		  AND c.visibility = 'public'
		  -- SEARCH REPOST GOVERNANCE: exclude content-type reposts whose original
		  -- is no longer public or is no longer available. Commerce-share (for_sale/auction)
		  -- entries are NOT excluded: the sharer's row stays and the
		  -- ResourceProjection resolver emits the canonical tombstone for
		  -- unavailable sources. commerce-share production shape has
		  -- original_author_id = NULL; occurrence FK is the source identity.
		  -- FIX-1 (2026-05-15): content-type reposts only
		  AND NOT (
		    c.original_author_id IS NOT NULL
		    AND occ.post_source_id IS NOT NULL
		    AND EXISTS (
		      SELECT 1 FROM posts orig
		      LEFT JOIN users orig_u ON orig_u.id = orig.author_id
		      WHERE orig.id = occ.post_source_id
		        AND (
		          orig.is_hidden = true
		          OR orig.deleted_at IS NOT NULL
		          OR orig.status != 'active'
		          OR orig.visibility <> 'public'
		          OR orig_u.id IS NULL
		          OR orig_u.account_status != 'active'
		          OR orig_u.deleted_at IS NOT NULL
		        )
		    )
		  )
	`

	args := []interface{}{}
	argIdx := 1

	// Text matching: FTS primary, hashtag fallback (existing), trigram
	// partial-word branch (pg_trgm). All three live in ONE predicate so
	// total count and pagination always refer to the same eligible set.
	if filters.Query != "" {
		baseQuery += fmt.Sprintf(" AND (c.search_vector @@ plainto_tsquery('simple', $%d)", argIdx)
		args = append(args, filters.Query)
		argIdx++

		// Also search in hashtags (existing semantics: substring ILIKE;
		// unchanged — idx_post_hashtags_hashtag_trgm keeps it indexed).
		baseQuery += fmt.Sprintf(" OR EXISTS (SELECT 1 FROM post_hashtags ch WHERE ch.post_id = c.id AND ch.hashtag ILIKE $%d)", argIdx)
		args = append(args, "%"+filters.Query+"%")
		argIdx++

		// Trigram partial-word branch: per-word AND over words with >= 3
		// chars (c.caption ILIKE '%word%'). The length gate lives in Go:
		// short queries keep exactly the prior FTS+hashtag behavior and
		// never pay for an unselective trigram scan. LIKE metacharacters
		// in the new branch are escaped (literal match); the hashtag
		// branch above is deliberately byte-identical to before.
		if words := trigramSearchWords(filters.Query); len(words) > 0 {
			baseQuery += " OR ("
			for i, w := range words {
				if i > 0 {
					baseQuery += " AND "
				}
				baseQuery += fmt.Sprintf("c.caption ILIKE $%d ESCAPE '\\'", argIdx)
				args = append(args, "%"+escapeLikePattern(w)+"%")
				argIdx++
			}
			baseQuery += ")"
		}
		baseQuery += ")"
	}

	baseQuery += " GROUP BY c.id, c.author_id, c.caption, c.created_at, up.username, up.avatar_url"

	// Add ordering
	sortBy := filters.SortBy
	if sortBy == "" {
		sortBy = "relevance"
	}

	sortDir := strings.ToUpper(filters.SortDir)
	if sortDir != "ASC" && sortDir != "DESC" {
		sortDir = "DESC"
	}

	// Canonical ordering. The relevance ranking term only exists when a
	// tsquery exists, so an unranked request must emit "ORDER BY" exactly
	// once: emitting the ranking term unconditionally produced a leading
	// comma and a malformed statement whenever the query was empty.
	// ts_rank is 0 for trigram-only matches, so FTS matches always rank
	// above trigram-only matches with no extra ranking expression.
	switch sortBy {
	case "relevance":
		if filters.Query != "" {
			baseQuery += fmt.Sprintf(" ORDER BY ts_rank(c.search_vector, plainto_tsquery('simple', $%d)) %s", argIdx, sortDir)
			args = append(args, filters.Query)
			argIdx++
			baseQuery += fmt.Sprintf(", c.created_at %s, c.id ASC", sortDir)
		} else {
			baseQuery += fmt.Sprintf(" ORDER BY c.created_at %s, c.id ASC", sortDir)
		}
	case "created_at":
		baseQuery += fmt.Sprintf(" ORDER BY c.created_at %s, c.id ASC", sortDir)
	default:
		baseQuery += " ORDER BY c.created_at DESC, c.id ASC"
	}

	// Add pagination
	baseQuery += fmt.Sprintf(" LIMIT $%d OFFSET $%d", argIdx, argIdx+1)
	args = append(args, filters.Limit, filters.Offset)

	rows, err := tx.Query(ctx, baseQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("search content failed: %w", err)
	}
	defer rows.Close()

	var posts []*entity.PostPreview
	for rows.Next() {
		var c entity.PostPreview
		var caption *string
		err := rows.Scan(
			&c.ID, &c.AuthorID, &c.Type, &caption, &c.CreatedAt,
			&c.MediaURLs,
			&c.MediaTypes,
			&c.MediaThumbnails,
			&c.MediaStatuses,
			&c.AuthorUsername, &c.AuthorAvatarURL,
		)
		if err != nil {
			return nil, 0, err
		}

		if caption != nil {
			c.Caption = *caption
		}

		posts = append(posts, &c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	authorIDs := make([]uuid.UUID, 0, len(posts))
	for _, post := range posts {
		authorIDs = append(authorIDs, post.AuthorID)
	}
	verified, err := publickyc.LoadVerified(ctx, tx, authorIDs)
	if err != nil {
		return nil, 0, err
	}
	for _, post := range posts {
		post.AuthorIsKYCVerified = verified[post.AuthorID]
	}

	// Get total count for pagination
	countQuery := `
		SELECT COUNT(DISTINCT c.id)
		FROM posts c
		LEFT JOIN post_resource_occurrences occ ON occ.post_id = c.id
		JOIN users u ON u.id = c.author_id
		WHERE c.status = 'active' AND c.deleted_at IS NULL AND c.is_hidden = false
		  -- F1-B1 (2026-06-14): mirrors base query author lifecycle filter.
		  AND u.account_status = 'active' AND u.deleted_at IS NULL
		  -- V-VISIBILITY: search only surfaces public content.
		  AND c.visibility = 'public'
		-- SEARCH REPOST GOVERNANCE (count query mirrors base query — FIX-1 only)
		AND NOT (
		    c.original_author_id IS NOT NULL
		    AND occ.post_source_id IS NOT NULL
		    AND EXISTS (
		      SELECT 1 FROM posts orig
		      LEFT JOIN users orig_u ON orig_u.id = orig.author_id
		      WHERE orig.id = occ.post_source_id
		        AND (
		          orig.is_hidden = true
		          OR orig.deleted_at IS NOT NULL
		          OR orig.status != 'active'
		          OR orig.visibility <> 'public'
		          OR orig_u.id IS NULL
		          OR orig_u.account_status != 'active'
		          OR orig_u.deleted_at IS NOT NULL
		        )
		    )
		  )
	`
	countArgs := []interface{}{}
	countArgIdx := 1

	if filters.Query != "" {
		countQuery += fmt.Sprintf(" AND (c.search_vector @@ plainto_tsquery('simple', $%d)", countArgIdx)
		countArgs = append(countArgs, filters.Query)
		countArgIdx++

		countQuery += fmt.Sprintf(" OR EXISTS (SELECT 1 FROM post_hashtags ch WHERE ch.post_id = c.id AND ch.hashtag ILIKE $%d)", countArgIdx)
		countArgs = append(countArgs, "%"+filters.Query+"%")
		countArgIdx++

		// Trigram partial-word branch mirrors the base query exactly so
		// total counts the same eligible set the page slices.
		if words := trigramSearchWords(filters.Query); len(words) > 0 {
			countQuery += " OR ("
			for i, w := range words {
				if i > 0 {
					countQuery += " AND "
				}
				countQuery += fmt.Sprintf("c.caption ILIKE $%d ESCAPE '\\'", countArgIdx)
				countArgs = append(countArgs, "%"+escapeLikePattern(w)+"%")
				countArgIdx++
			}
			countQuery += ")"
		}
		countQuery += ")"
	}

	var total int
	if err := tx.QueryRow(ctx, countQuery, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count search content failed: %w", err)
	}

	return posts, total, nil
}

// ============================================================================
// USER SEARCH
// ============================================================================

// searchUsersMaxCandidateScan is the safety bound on how many engine
// candidates a single request validates. The bound is generous relative
// to realistic prefix fan-out (default Elasticsearch result window is
// 10000; this stays well below it). A query whose candidate set exceeds
// the bound fails loudly with entity.ErrQueryTooBroad — it is NEVER
// silently truncated and NEVER answered with a partial total.
const searchUsersMaxCandidateScan = 2000

// searchUsersValidationBatch is the PostgreSQL batch size used to
// re-validate candidate ids (one ANY() query per batch).
const searchUsersValidationBatch = 500

// SearchUsers is the CANONICAL user search authority
// (GET /api/v1/search/users).
//
// Text matching lives in the Elasticsearch Users index (two-tier
// semantics over the normalized username: exact/prefix via
// username_prefix, infix via the username_ngram 2..20-gram subfield —
// there is NO SQL fallback and NO second matching implementation).
// Ranking is score-first (exact > prefix > infix) with an alphabetical
// tie-break. PostgreSQL remains the eligibility authority:
// the FULL candidate set is re-validated in batched queries
// (account_status='active' AND deleted_at IS NULL), so a stale index can
// never leak an ineligible account, and display fields always come from
// the database, never from the index document.
//
// CONTRACT (restores the pre-Elasticsearch semantics exactly):
//   - [total] is the EXACT number of eligible matching accounts — the
//     same definition the pre-ES COUNT(*) query had. It is computed by
//     validating every candidate, never by echoing the engine's raw
//     candidate count and never by a SQL text-matching COUNT.
//   - [offset]/[limit] slice the ELIGIBLE sequence in engine order
//     (_score desc, username_prefix asc, doc_key asc). Database-rejected
//     candidates are invisible: they neither appear nor consume offset slots.
//   - A page is short only when the eligible sequence itself is
//     exhausted — never because of an internal scan cap. A candidate
//     set larger than searchUsersMaxCandidateScan answers
//     entity.ErrQueryTooBroad (HTTP 400 QUERY_TOO_BROAD).
//
// Public identity is sourced from user_profiles (username, avatar_url).
// PRIVACY: full_name is KYC/private and is never a search predicate; the
// auth-identity column users.email is NEVER projected or matched per
// viewer-context-contract.md §4.1.
func (r *SearchRepositoryImpl) SearchUsers(ctx context.Context, tx db.Tx, filters entity.SearchFilters) ([]*entity.UserPreview, int, error) {
	if r.usersEngine == nil {
		return nil, 0, entity.ErrSearchUnavailable
	}

	// One engine call: up to the scan bound, exact candidate total via
	// track_total_hits. IDs only — display and eligibility stay in
	// PostgreSQL.
	candidates, engineTotal, err := r.usersEngine.SearchUserCandidates(ctx, filters.Query, searchUsersMaxCandidateScan)
	if err != nil {
		// The engine contract: every failure is an availability failure
		// (never an empty success). Translate to the canonical sentinel
		// while preserving the underlying cause for logs.
		return nil, 0, fmt.Errorf("search users: %w: %w", entity.ErrSearchUnavailable, err)
	}
	if engineTotal > searchUsersMaxCandidateScan {
		return nil, 0, fmt.Errorf("search users: %w (%d candidates, bound %d)",
			entity.ErrQueryTooBroad, engineTotal, searchUsersMaxCandidateScan)
	}

	// Validate the FULL candidate set in bounded batches — this is what
	// makes [total] the exact eligible count and the page slicing exact.
	validByID := make(map[uuid.UUID]*entity.UserPreview, len(candidates))
	for start := 0; start < len(candidates); start += searchUsersValidationBatch {
		end := start + searchUsersValidationBatch
		if end > len(candidates) {
			end = len(candidates)
		}
		batch := candidates[start:end]
		rows, err := tx.Query(ctx, `
			SELECT
				u.id,
				COALESCE(p.username, ''),
				p.avatar_url
			FROM users u
			LEFT JOIN user_profiles p ON p.user_id = u.id
			WHERE u.id = ANY($1)
			  AND u.account_status = 'active'
			  AND u.deleted_at IS NULL
		`, batch)
		if err != nil {
			return nil, 0, fmt.Errorf("validate search users failed: %w", err)
		}
		for rows.Next() {
			var u entity.UserPreview
			if err := rows.Scan(&u.ID, &u.Username, &u.AvatarURL); err != nil {
				rows.Close()
				return nil, 0, err
			}
			preview := u
			validByID[u.ID] = &preview
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, 0, err
		}
		rows.Close()
	}

	userIDs := make([]uuid.UUID, 0, len(validByID))
	for id := range validByID {
		userIDs = append(userIDs, id)
	}
	verified, err := publickyc.LoadVerified(ctx, tx, userIDs)
	if err != nil {
		return nil, 0, err
	}
	for id, preview := range validByID {
		preview.IsKYCVerified = verified[id]
	}

	// Preserve engine order; only eligible rows form the visible sequence.
	eligible := make([]*entity.UserPreview, 0, len(validByID))
	for _, id := range candidates {
		if preview, ok := validByID[id]; ok {
			eligible = append(eligible, preview)
		}
	}

	total := len(eligible)
	if filters.Offset >= total {
		return []*entity.UserPreview{}, total, nil
	}
	end := filters.Offset + filters.Limit
	if end > total {
		end = total
	}
	return eligible[filters.Offset:end], total, nil
}

// ============================================================================
// AUCTION SEARCH
// ============================================================================

// searchAuctionMaxCandidateScan is the safety bound on how many engine
// candidates a single request examines. A candidate set larger than the
// bound answers entity.ErrQueryTooBroad (HTTP 400 QUERY_TOO_BROAD) —
// never a silently truncated total or a partial page presented as
// complete.
const searchAuctionMaxCandidateScan = 2000

// searchAuctionValidationBatch is the PostgreSQL batch size used to
// validate auction candidates and load their display rows.
const searchAuctionValidationBatch = 500

// SearchAuctions is the CANONICAL public Auction search authority
// (GET /api/v1/search/auctions).
//
// Text matching and relevance ordering live in the Elasticsearch
// Auction index (tiered multi_match over title/description: whole-token,
// prefix, and n-gram infix; NO SQL fallback and NO second matching
// implementation). Deterministic order: relevance = _score
// desc + created_at + doc_key tie-breakers; created_at sorts on the
// indexed timestamp + doc_key; end_at re-sorts the validated sequence
// by PostgreSQL end_at truth (end_at is deliberately not indexed â€” it
// mutates on anti-snipe bids).
//
// PostgreSQL remains the eligibility AND display authority: every
// candidate is re-validated in ONE batched query â€” public status IN
// ('scheduled','active'); seller must be active and not soft-deleted
// (Owner-locked active-only gate); live market authority via the
// canonical predicate â€” and every display field is loaded from the
// database, never from the index document. Database-rejected candidates
// are invisible: they neither appear nor consume offset slots.
//
// CONTRACT: [total] is the EXACT number of eligible matching auctions â€”
// the validated-sequence length, never the engine's raw candidate count
// and never a SQL text-matching COUNT. [offset]/[limit] slice that
// eligible sequence. A page is short only when the eligible sequence
// itself is exhausted. Public seller identity comes exclusively from
// user_profiles/seller_profiles; users.email is NEVER a predicate or a
// projected identity (viewer-context-contract.md Â§4.1).
func (r *SearchRepositoryImpl) SearchAuctions(ctx context.Context, tx db.Tx, filters entity.SearchFilters) ([]*entity.AuctionPreview, int, error) {
	if r.auctionEngine == nil {
		return nil, 0, entity.ErrSearchUnavailable
	}
	limit := filters.Limit
	if limit <= 0 {
		limit = 20
	}

	// One engine call: up to the scan bound, exact candidate total via
	// track_total_hits. IDs only â€” display and eligibility stay in
	// PostgreSQL.
	candidates, engineTotal, err := r.auctionEngine.SearchAuctionCandidates(ctx, filters.Query, filters.SortBy, filters.SortDir, filters.Varieties, filters.LocationProvinceID, filters.LocationCityID, searchAuctionMaxCandidateScan)
	if err != nil {
		// The engine contract: every failure is an availability failure
		// (never an empty success). Translate to the canonical sentinel
		// while preserving the underlying cause for logs.
		return nil, 0, fmt.Errorf("search auctions: %w: %w", entity.ErrSearchUnavailable, err)
	}
	if engineTotal > searchAuctionMaxCandidateScan {
		return nil, 0, fmt.Errorf("search auctions: %w (%d candidates, bound %d)",
			entity.ErrQueryTooBroad, engineTotal, searchAuctionMaxCandidateScan)
	}

	validByID, err := r.validateAuctionCandidates(ctx, tx, candidates, filters)
	if err != nil {
		return nil, 0, err
	}

	// Preserve engine order; only eligible rows form the visible
	// sequence, so rejected candidates never consume offset slots.
	eligible := make([]*entity.AuctionPreview, 0, len(validByID))
	for _, id := range candidates {
		if preview, ok := validByID[id]; ok {
			eligible = append(eligible, preview)
		}
	}

	// end_at sort: re-sort the validated sequence by PostgreSQL truth
	// (the index deliberately does not store end_at). Tie-break on id
	// asc keeps the order deterministic.
	if filters.SortBy == "end_at" {
		sortDir := strings.ToUpper(filters.SortDir)
		if sortDir != "ASC" {
			sortDir = "DESC"
		}
		sort.SliceStable(eligible, func(i, j int) bool {
			ei, ej := eligible[i].EndAt, eligible[j].EndAt
			if !ei.Equal(ej) {
				if sortDir == "ASC" {
					return ei.Before(ej)
				}
				return ei.After(ej)
			}
			return eligible[i].ID.String() < eligible[j].ID.String()
		})
	}

	total := len(eligible)
	if filters.Offset >= total {
		return []*entity.AuctionPreview{}, total, nil
	}
	end := filters.Offset + limit
	if end > total {
		end = total
	}
	return eligible[filters.Offset:end], total, nil
}

// validateAuctionCandidates re-validates engine candidates against
// PostgreSQL in bounded batches and loads every display field at the
// same time. The projection columns match the wire adapter exactly;
// eligibility predicates mirror the canonical read-side rules (public
// status scheduled/active; active, non-deleted seller — Owner-locked
// active-only gate; live market authority).
//
// PRICE FILTER (Owner decision override): optional inclusive bounds on
// a.current_bid ONLY — Bid Saat Ini. Never start_price, never
// buy_now_price. The column is the same auctions.current_bid the Auction
// detail handler projects as "current_bid" (nullable; NULL = no bids
// yet). When a bound is present, current_bid IS NULL rows do not match
// (no Start Price fallback). nil bounds are SQL NULL and never coerce
// to zero. Applied inside this query so rejected candidates never enter
// the eligible sequence; total and offset pagination are computed only
// over the surviving set.
func (r *SearchRepositoryImpl) validateAuctionCandidates(
	ctx context.Context,
	tx db.Tx,
	candidates []uuid.UUID,
	filters entity.SearchFilters,
) (map[uuid.UUID]*entity.AuctionPreview, error) {
	valid := make(map[uuid.UUID]*entity.AuctionPreview, len(candidates))
	for start := 0; start < len(candidates); start += searchAuctionValidationBatch {
		end := start + searchAuctionValidationBatch
		if end > len(candidates) {
			end = len(candidates)
		}
		batch := candidates[start:end]

		rows, err := tx.Query(ctx, `
			SELECT
				a.id, a.seller_id, a.product_id, prod.title, prod.description,
				a.start_price, a.current_bid, a.buy_now_price,
				a.start_at, a.end_at, a.status, a.created_at,
				COALESCE(prod.media_urls, '[]'::jsonb) as media_urls,
				COALESCE(bid_counts.bid_count, 0) as bid_count,
				COALESCE(p.username, '')                as seller_username,
				COALESCE(sp.store_name, '')             as seller_farm_name,
				COALESCE(p.avatar_url, '')              as seller_avatar_url,
				COALESCE(u.account_status::text, '')    as seller_account_status,
				(u.deleted_at IS NOT NULL)              as seller_is_deleted,
				COALESCE(ss.status::text, '')           as seller_subscription_status,
				a.bid_increment,
				a.updated_at,
				COALESCE(v.display_name, prod.variety_custom, '') as variety,
				prod.size_cm,
				prod.age_months,
				prod.gender,
				prod.breeder,
				prod.bloodline,
				prod.certificates,
				prod.preparation_time,
				a.province_id,
				a.city_id
			FROM auctions a
			JOIN products prod ON prod.id = a.product_id
			LEFT JOIN varieties v ON v.id = prod.variety_id
			LEFT JOIN seller_profiles sp ON sp.user_id = a.seller_id
			LEFT JOIN user_profiles p ON p.user_id = a.seller_id
			LEFT JOIN users u ON u.id = a.seller_id
			LEFT JOIN LATERAL (
				SELECT status, started_at, expires_at
				FROM seller_subscriptions
				WHERE user_id = a.seller_id
				ORDER BY created_at DESC
				LIMIT 1
			) ss ON true
			LEFT JOIN (
				SELECT auction_id, COUNT(*) as bid_count
				FROM auction_bids
				GROUP BY auction_id
			) bid_counts ON bid_counts.auction_id = a.id
			WHERE a.id = ANY($1)
				AND a.status IN ('scheduled', 'active')
				AND u.account_status = 'active'
				AND u.deleted_at IS NULL
				AND a.province_id IS NOT NULL
				AND a.city_id IS NOT NULL
				AND `+sharedpkg.ActiveSellerMarketAuthoritySQL("a.seller_id")+`
				AND ($2::bigint IS NULL OR a.current_bid >= $2)
				AND ($3::bigint IS NULL OR a.current_bid <= $3)
				AND ($4::text IS NULL OR a.province_id = $4)
				AND ($5::text IS NULL OR a.city_id = $5)
				AND ($6::text[] IS NULL OR COALESCE(v.display_name, prod.variety_custom, '') = ANY($6))
				AND ($7::int IS NULL OR prod.size_cm >= $7)
				AND ($8::int IS NULL OR prod.size_cm <= $8)
				AND ($9::int IS NULL OR prod.age_months >= $9)
				AND ($10::int IS NULL OR prod.age_months <= $10)
				AND ($11::text[] IS NULL OR prod.gender = ANY($11))
				AND ($12::text[] IS NULL OR prod.breeder = ANY($12))
				AND ($13::text[] IS NULL OR prod.bloodline = ANY($13))
				AND ($14::boolean IS NULL OR $14 = (cardinality(prod.certificates) > 0))
				AND ($15::boolean IS NULL OR $15 = (a.buy_now_price IS NOT NULL))
				AND ($16::int IS NULL OR (a.end_at > NOW() AND a.end_at <= NOW() + make_interval(hours => $16)))
		`, batch, filters.MinPrice, filters.MaxPrice, filters.LocationProvinceID, filters.LocationCityID,
			nilIfEmpty(filters.Varieties), filters.MinSizeCm, filters.MaxSizeCm,
			filters.MinAgeMonths, filters.MaxAgeMonths,
			nilIfEmpty(filters.Genders), nilIfEmpty(filters.Breeders), nilIfEmpty(filters.Bloodlines),
			filters.HasCertificates, filters.HasBuyNow, filters.EndingWithinHours)
		if err != nil {
			return nil, fmt.Errorf("validate search auctions failed: %w", err)
		}
		for rows.Next() {
			var a entity.AuctionPreview
			var mediaURLsJSON json.RawMessage
			var sellerUsername, sellerFarmName, sellerAvatarURL string
			var sellerAccountStatus, sellerSubscriptionStatus string
			var sellerIsDeleted bool
			var bidIncrement int64
			var updatedAt time.Time
			var variety string
			var sizeCm, ageMonths *int
			var gender, breeder, bloodline, preparationTime *string
			var certificates []string
			var provinceID, cityID *string
			err := rows.Scan(
				&a.ID, &a.SellerID, &a.ProductID, &a.Title, &a.Description,
				&a.StartPrice, &a.CurrentBid, &a.BuyNowPrice,
				&a.StartAt, &a.EndAt, &a.Status, &a.CreatedAt,
				&mediaURLsJSON,
				&a.BidCount,
				&sellerUsername, &sellerFarmName, &sellerAvatarURL,
				&sellerAccountStatus, &sellerIsDeleted, &sellerSubscriptionStatus,
				&bidIncrement, &updatedAt, &variety,
				&sizeCm, &ageMonths, &gender, &breeder, &bloodline,
				&certificates, &preparationTime,
				&provinceID, &cityID,
			)
			if err != nil {
				rows.Close()
				return nil, err
			}
			if len(mediaURLsJSON) > 0 && string(mediaURLsJSON) != "null" {
				json.Unmarshal(mediaURLsJSON, &a.MediaURLs)
			}
			a.SellerUsername = sellerUsername
			a.SellerFarmName = sellerFarmName
			a.SellerAvatarURL = sellerAvatarURL
			a.SellerAccountStatus = sellerAccountStatus
			a.SellerIsDeleted = sellerIsDeleted
			a.SellerSubscriptionStatus = sellerSubscriptionStatus
			a.BidIncrement = bidIncrement
			a.UpdatedAt = updatedAt
			a.Variety = variety
			a.SizeCm = sizeCm
			a.AgeMonths = ageMonths
			a.Gender = gender
			a.Breeder = breeder
			a.Bloodline = bloodline
			a.Certificates = certificates
			a.PreparationTime = preparationTime
			a.ProvinceID = provinceID
			a.CityID = cityID
			preview := a
			valid[a.ID] = &preview
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}

	sellerIDs := make([]uuid.UUID, 0, len(valid))
	for _, preview := range valid {
		sellerIDs = append(sellerIDs, preview.SellerID)
	}
	verified, err := publickyc.LoadVerified(ctx, tx, sellerIDs)
	if err != nil {
		return nil, err
	}
	for _, preview := range valid {
		preview.SellerIsKYCVerified = verified[preview.SellerID]
	}
	return valid, nil
}

// Ensure SearchRepositoryImpl implements the interface
var _ searchRepo.SearchRepository = (*SearchRepositoryImpl)(nil)

// nilIfEmpty keeps an absent multi-value filter as SQL NULL so `$n IS NULL`
// disables the predicate. An empty non-nil slice would be an empty ANY()
// set and match nothing.
func nilIfEmpty(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	return values
}
