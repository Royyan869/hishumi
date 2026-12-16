//go:build integration

package repository

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- Fixtures ---

func insertUser(t *testing.T, ctx context.Context, tx db.Tx, id uuid.UUID, username string, accountStatus string, deletedAt *time.Time, avatarURL string) {
	t.Helper()
	now := time.Now().UTC()
	uniqueUsername := username + "-" + id.String()[:12]
	var avatar *string
	if avatarURL != "" {
		avatar = &avatarURL
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, deleted_at, created_at, updated_at, role)
		VALUES ($1, $2, $3, $4, $5, $6, $6, 'user')
	`, id, "fb-"+id.String(), id.String()+"@test.local", accountStatus, deletedAt, now)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `
		INSERT INTO user_profiles (id, user_id, username, avatar_url, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5)
	`, uuid.New(), id, uniqueUsername, avatar, now)
	require.NoError(t, err)
}

func insertOrder(t *testing.T, ctx context.Context, tx db.Tx, orderID, buyerID, sellerID uuid.UUID) {
	t.Helper()
	// sender/recipient contact columns are NOT NULL since migration 000142
	// (orders freeze both contacts at creation; fixtures must satisfy the
	// same constraint as production inserts).
	_, err := tx.Exec(ctx, `
		-- orders.refunded_amount is purged: the canonical refund total is derived
		-- from the refunds domain, never carried on the order row.
		INSERT INTO orders (id, buyer_id, seller_id, source_type, source_id, quantity, unit_price, subtotal, shipping_total, commission_percent, commission_amount, status, completed_at, created_at, updated_at, seller_store_name_snapshot, sender_name, sender_phone, recipient_name, recipient_phone)
		VALUES ($1, $2, $3, 'for_sale', $4, 1, 100000, 100000, 0, 0, 0, 'completed', NOW(), NOW(), NOW(), 'Rating Seed Store', 'Seller Sender', '081111111111', 'Buyer Recipient', '082222222222')
	`, orderID, buyerID, sellerID, uuid.New())
	require.NoError(t, err)
}

func insertRating(t *testing.T, ctx context.Context, tx db.Tx, id, orderID, buyerID, sellerID uuid.UUID, ratingValue int, createdAt time.Time) {
	t.Helper()
	_, err := tx.Exec(ctx, `
		INSERT INTO order_ratings (id, order_id, buyer_id, seller_id, rating_value, comment, created_at, invalidated_at)
		VALUES ($1, $2, $3, $4, $5, 'test', $6, NULL)
	`, id, orderID, buyerID, sellerID, ratingValue, createdAt)
	require.NoError(t, err)
}

// --- Pagination Tests ---

func TestListBySeller_FirstPage(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewOrderRatingRepository()

	sellerID := uuid.New()
	buyerIDs := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	ratingIDs := make([]uuid.UUID, 5)
	base := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)

	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		insertUser(t, ctx, tx, sellerID, "seller", "active", nil, "")
		for _, b := range buyerIDs {
			insertUser(t, ctx, tx, b, "buyer_"+b.String()[:8], "active", nil, "")
		}
		for i := 0; i < 5; i++ {
			ratingIDs[i] = uuid.New()
			oid := uuid.New()
			insertOrder(t, ctx, tx, oid, buyerIDs[i], sellerID)
			insertRating(t, ctx, tx, ratingIDs[i], oid, buyerIDs[i], sellerID, 4+i%2, base.Add(-time.Duration(i)*time.Hour))
		}
		return nil
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		ratings, err := repo.ListBySeller(ctx, tx, sellerID, 2, nil, nil)
		require.NoError(t, err)
		assert.Len(t, ratings, 2)
		assert.Equal(t, ratingIDs[0], ratings[0].ID, "newest first")
		assert.Equal(t, ratingIDs[1], ratings[1].ID, "second newest")
		return nil
	})
	require.NoError(t, err)
}

func TestListBySeller_SecondPage(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewOrderRatingRepository()

	sellerID := uuid.New()
	buyerIDs := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	ratingIDs := make([]uuid.UUID, 4)
	base := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)

	var boundary *ListCursor

	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		insertUser(t, ctx, tx, sellerID, "seller2", "active", nil, "")
		for _, b := range buyerIDs {
			insertUser(t, ctx, tx, b, "buyer_"+b.String()[:8], "active", nil, "")
		}
		for i := 0; i < 4; i++ {
			ratingIDs[i] = uuid.New()
			oid := uuid.New()
			insertOrder(t, ctx, tx, oid, buyerIDs[i], sellerID)
			insertRating(t, ctx, tx, ratingIDs[i], oid, buyerIDs[i], sellerID, 4, base.Add(-time.Duration(i)*time.Hour))
		}
		return nil
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		ratings, err := repo.ListBySeller(ctx, tx, sellerID, 2, nil, nil)
		require.NoError(t, err)
		assert.Len(t, ratings, 2)
		assert.Equal(t, ratingIDs[0], ratings[0].ID)
		assert.Equal(t, ratingIDs[1], ratings[1].ID)
		// Composite cursor through the canonical opaque codec (roundtrip).
		boundary, err = ParseListCursor(
			FormatListCursor(ratings[1].CreatedAt, ratings[1].ID),
		)
		require.NoError(t, err)
		return nil
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		ratings, err := repo.ListBySeller(ctx, tx, sellerID, 2, boundary, nil)
		require.NoError(t, err)
		assert.Len(t, ratings, 2)
		assert.Equal(t, ratingIDs[2], ratings[0].ID)
		assert.Equal(t, ratingIDs[3], ratings[1].ID)
		return nil
	})
	require.NoError(t, err)
}

func TestListBySeller_InvalidatedRatingExcluded(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewOrderRatingRepository()

	sellerID := uuid.New()
	b1 := uuid.New()
	b2 := uuid.New()
	base := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	var validID uuid.UUID

	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		insertUser(t, ctx, tx, sellerID, "seller_inv", "active", nil, "")
		insertUser(t, ctx, tx, b1, "buyer1", "active", nil, "")
		insertUser(t, ctx, tx, b2, "buyer2", "active", nil, "")

		validID = uuid.New()
		oid1 := uuid.New()
		oid2 := uuid.New()
		insertOrder(t, ctx, tx, oid1, b1, sellerID)
		insertOrder(t, ctx, tx, oid2, b2, sellerID)
		insertRating(t, ctx, tx, validID, oid1, b1, sellerID, 5, base)
		// Insert invalidated rating.
		_, err := tx.Exec(ctx, `
			INSERT INTO order_ratings (id, order_id, buyer_id, seller_id, rating_value, comment, created_at, invalidated_at)
			VALUES ($1, $2, $3, $4, 5, 'test', $5, NOW())
		`, uuid.New(), oid2, b2, sellerID, base.Add(-time.Hour))
		require.NoError(t, err)
		return nil
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		ratings, err := repo.ListBySeller(ctx, tx, sellerID, 10, nil, nil)
		require.NoError(t, err)
		assert.Len(t, ratings, 1, "only valid rating")
		assert.Equal(t, validID, ratings[0].ID)
		return nil
	})
	require.NoError(t, err)
}

func TestListBySeller_EmptyResult(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewOrderRatingRepository()

	sellerID := uuid.New()
	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		insertUser(t, ctx, tx, sellerID, "seller_empty", "active", nil, "")
		return nil
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		ratings, err := repo.ListBySeller(ctx, tx, sellerID, 10, nil, nil)
		require.NoError(t, err)
		assert.Empty(t, ratings)
		return nil
	})
	require.NoError(t, err)
}

func TestListByBuyer_BuyerFilterCorrect(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewOrderRatingRepository()

	seller := uuid.New()
	buyerA := uuid.New()
	buyerB := uuid.New()
	base := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	var ratingA uuid.UUID

	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		insertUser(t, ctx, tx, seller, "seller_bf", "active", nil, "")
		insertUser(t, ctx, tx, buyerA, "buyer_a", "active", nil, "")
		insertUser(t, ctx, tx, buyerB, "buyer_b", "active", nil, "")

		ratingA = uuid.New()
		oidA := uuid.New()
		oidB := uuid.New()
		insertOrder(t, ctx, tx, oidA, buyerA, seller)
		insertOrder(t, ctx, tx, oidB, buyerB, seller)
		insertRating(t, ctx, tx, ratingA, oidA, buyerA, seller, 5, base)
		insertRating(t, ctx, tx, uuid.New(), oidB, buyerB, seller, 4, base.Add(-time.Hour))
		return nil
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		ratings, err := repo.ListByBuyer(ctx, tx, buyerA, 10, nil, nil)
		require.NoError(t, err)
		require.Len(t, ratings, 1)
		assert.Equal(t, ratingA, ratings[0].ID)
		// Public projection: reviewer DISPLAY identity only (hydrated from
		// user_profiles), never the raw buyer_id.
		assert.True(t, strings.HasPrefix(ratings[0].ReviewerUsername, "buyer_a-"),
			"reviewer username hydrated from user_profiles, got %q", ratings[0].ReviewerUsername)
		return nil
	})
	require.NoError(t, err)
}

func TestListBySeller_TerminalPage(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewOrderRatingRepository()

	sellerID := uuid.New()
	buyerIDs := []uuid.UUID{uuid.New(), uuid.New()}
	base := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)

	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		insertUser(t, ctx, tx, sellerID, "seller_term", "active", nil, "")
		for idx, b := range buyerIDs {
			insertUser(t, ctx, tx, b, "buyer_"+b.String()[:8], "active", nil, "")
			oid := uuid.New()
			insertOrder(t, ctx, tx, oid, b, sellerID)
			insertRating(t, ctx, tx, uuid.New(), oid, b, sellerID, 5, base.Add(-time.Duration(idx)*time.Hour))
		}
		return nil
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		ratings, err := repo.ListBySeller(ctx, tx, sellerID, 10, nil, nil)
		require.NoError(t, err)
		assert.Len(t, ratings, 2)
		return nil
	})
	require.NoError(t, err)
}

// R-07: the star filter is part of the WHERE clause — it applies BEFORE the
// cursor window and the LIMIT, so pagination walks the FILTERED stream.
func TestListBySeller_StarFilterAppliedBeforePagination(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewOrderRatingRepository()

	sellerID := uuid.New()
	buyerIDs := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	base := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)
	// Order: newest → oldest: [5★ (base), 1★ (base-1h), 5★ (base-2h)]
	var fiveNewest, fiveOldest uuid.UUID

	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		insertUser(t, ctx, tx, sellerID, "seller_filter", "active", nil, "")
		for _, b := range buyerIDs {
			insertUser(t, ctx, tx, b, "buyer_"+b.String()[:8], "active", nil, "")
		}
		fiveNewest = uuid.New()
		oneMid := uuid.New()
		fiveOldest = uuid.New()
		oid0 := uuid.New()
		oid1 := uuid.New()
		oid2 := uuid.New()
		insertOrder(t, ctx, tx, oid0, buyerIDs[0], sellerID)
		insertOrder(t, ctx, tx, oid1, buyerIDs[1], sellerID)
		insertOrder(t, ctx, tx, oid2, buyerIDs[2], sellerID)
		insertRating(t, ctx, tx, fiveNewest, oid0, buyerIDs[0], sellerID, 5, base)
		insertRating(t, ctx, tx, oneMid, oid1, buyerIDs[1], sellerID, 1, base.Add(-time.Hour))
		insertRating(t, ctx, tx, fiveOldest, oid2, buyerIDs[2], sellerID, 5, base.Add(-2*time.Hour))
		return nil
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		five := 5
		one := 1

		// Page 1 of the 5★ stream: only 5★ rows, newest first.
		page1, err := repo.ListBySeller(ctx, tx, sellerID, 1, nil, &five)
		require.NoError(t, err)
		require.Len(t, page1, 1)
		assert.Equal(t, fiveNewest, page1[0].ID)
		assert.Equal(t, 5, page1[0].RatingValue)

		// Page 2 continues the FILTERED stream — the interleaved 1★ row is
		// skipped, not returned, and does not consume a page slot.
		boundary, err := ParseListCursor(
			FormatListCursor(page1[0].CreatedAt, page1[0].ID),
		)
		require.NoError(t, err)
		page2, err := repo.ListBySeller(ctx, tx, sellerID, 5, boundary, &five)
		require.NoError(t, err)
		require.Len(t, page2, 1)
		assert.Equal(t, fiveOldest, page2[0].ID)

		// The 1★ filter sees exactly the 1★ row.
		onePage, err := repo.ListBySeller(ctx, tx, sellerID, 10, nil, &one)
		require.NoError(t, err)
		require.Len(t, onePage, 1)
		assert.Equal(t, 1, onePage[0].RatingValue)

		// Unfiltered stream still returns all three.
		all, err := repo.ListBySeller(ctx, tx, sellerID, 10, nil, nil)
		require.NoError(t, err)
		assert.Len(t, all, 3)
		return nil
	})
	require.NoError(t, err)
}

// R-07: the given-list applies the same star filter, still isolated per buyer.
func TestListByBuyer_StarFilterApplied(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewOrderRatingRepository()

	seller := uuid.New()
	buyerA := uuid.New()
	buyerB := uuid.New()
	base := time.Date(2026, 8, 2, 10, 0, 0, 0, time.UTC)
	var ratingFour uuid.UUID

	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		insertUser(t, ctx, tx, seller, "seller_bf2", "active", nil, "")
		insertUser(t, ctx, tx, buyerA, "buyer_a2", "active", nil, "")
		insertUser(t, ctx, tx, buyerB, "buyer_b2", "active", nil, "")

		ratingFour = uuid.New()
		oidA1 := uuid.New()
		oidA2 := uuid.New()
		oidB := uuid.New()
		insertOrder(t, ctx, tx, oidA1, buyerA, seller)
		insertOrder(t, ctx, tx, oidA2, buyerA, seller)
		insertOrder(t, ctx, tx, oidB, buyerB, seller)
		insertRating(t, ctx, tx, ratingFour, oidA1, buyerA, seller, 4, base)
		insertRating(t, ctx, tx, uuid.New(), oidA2, buyerA, seller, 2, base.Add(-time.Hour))
		insertRating(t, ctx, tx, uuid.New(), oidB, buyerB, seller, 4, base.Add(-time.Hour))
		return nil
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		four := 4
		ratings, err := repo.ListByBuyer(ctx, tx, buyerA, 10, nil, &four)
		require.NoError(t, err)
		require.Len(t, ratings, 1, "only buyerA's 4★ row")
		assert.Equal(t, ratingFour, ratings[0].ID)
		assert.True(t, strings.HasPrefix(ratings[0].ReviewerUsername, "buyer_a2-"),
			"reviewer display identity hydrated, got %q", ratings[0].ReviewerUsername)
		return nil
	})
	require.NoError(t, err)
}

// R-07: rows sharing an identical created_at are ordered by id DESC — a
// deterministic tie-breaker so pages never reshuffle across requests.
func TestListBySeller_DeterministicTieBreakerOnEqualTimestamp(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewOrderRatingRepository()

	sellerID := uuid.New()
	b1 := uuid.New()
	b2 := uuid.New()
	base := time.Date(2026, 8, 3, 10, 0, 0, 0, time.UTC)
	idA := uuid.New()
	idB := uuid.New()
	// Expected order: id DESC.
	first, second := idA, idB
	if bytes.Compare(idA[:], idB[:]) < 0 {
		first, second = idB, idA
	}

	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		insertUser(t, ctx, tx, sellerID, "seller_tie", "active", nil, "")
		insertUser(t, ctx, tx, b1, "buyer_t1", "active", nil, "")
		insertUser(t, ctx, tx, b2, "buyer_t2", "active", nil, "")
		oid1 := uuid.New()
		oid2 := uuid.New()
		insertOrder(t, ctx, tx, oid1, b1, sellerID)
		insertOrder(t, ctx, tx, oid2, b2, sellerID)
		insertRating(t, ctx, tx, idA, oid1, b1, sellerID, 5, base)
		insertRating(t, ctx, tx, idB, oid2, b2, sellerID, 5, base)
		return nil
	})
	require.NoError(t, err)

	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		ratings, err := repo.ListBySeller(ctx, tx, sellerID, 10, nil, nil)
		require.NoError(t, err)
		require.Len(t, ratings, 2)
		assert.Equal(t, first, ratings[0].ID)
		assert.Equal(t, second, ratings[1].ID)
		return nil
	})
	require.NoError(t, err)
}

// R-07 TIE-BREAKER FIX — the composite cursor must walk pages whose BOUNDARY
// rows share an identical created_at without losing or duplicating a single
// rating. Seeds: 3 rows at ts A + 2 rows at ts B (B newer), pages of 2, so
// every page boundary cuts through a timestamp group.
func TestListBySeller_CompositeCursor_WalksWithoutLossAcrossIdenticalTimestamps(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewOrderRatingRepository()

	sellerID := uuid.New()
	tsA := time.Date(2026, 9, 1, 10, 0, 0, 123456000, time.UTC) // older group (3 rows)
	tsB := time.Date(2026, 9, 2, 10, 0, 0, 123456000, time.UTC) // newer group (2 rows)

	// Expected canonical order: created_at DESC, id DESC within each group.
	sortUUIDsDesc := func(ids []uuid.UUID) {
		for i := 0; i < len(ids); i++ {
			for j := i + 1; j < len(ids); j++ {
				if bytes.Compare(ids[i][:], ids[j][:]) < 0 {
					ids[i], ids[j] = ids[j], ids[i]
				}
			}
		}
	}
	groupA := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	groupB := []uuid.UUID{uuid.New(), uuid.New()}
	sortUUIDsDesc(groupA)
	sortUUIDsDesc(groupB)
	expectedOrder := append(append([]uuid.UUID{}, groupB...), groupA...) // tsB group, then tsA group

	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		insertUser(t, ctx, tx, sellerID, "seller_tie_walk", "active", nil, "")
		for _, id := range append(append([]uuid.UUID{}, groupA...), groupB...) {
			buyer := uuid.New()
			insertUser(t, ctx, tx, buyer, "buyer_"+buyer.String()[:8], "active", nil, "")
			oid := uuid.New()
			insertOrder(t, ctx, tx, oid, buyer, sellerID)
			ts := tsA
			for _, b := range groupB {
				if b == id {
					ts = tsB
				}
			}
			insertRating(t, ctx, tx, id, oid, buyer, sellerID, 5, ts)
		}
		return nil
	})
	require.NoError(t, err)

	// Walk pages of 2 via the canonical codec until an empty page.
	var walked []uuid.UUID
	var cursor *ListCursor
	for page := 0; page < 10; page++ {
		var rows []*PublicRatingRow
		err = testDB.WithTx(ctx, func(tx db.Tx) error {
			var err error
			rows, err = repo.ListBySeller(ctx, tx, sellerID, 2, cursor, nil)
			return err
		})
		require.NoError(t, err)
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			walked = append(walked, r.ID)
		}
		last := rows[len(rows)-1]
		cursor, err = ParseListCursor(FormatListCursor(last.CreatedAt, last.ID))
		require.NoError(t, err)
	}

	// Every ID exactly once — nothing lost, nothing duplicated, even though
	// both page boundaries cut through the identical-timestamp groups.
	require.Len(t, walked, len(expectedOrder))
	seen := map[uuid.UUID]int{}
	for _, id := range walked {
		seen[id]++
	}
	for _, id := range expectedOrder {
		assert.Equal(t, 1, seen[id], "id %s must appear exactly once", id)
	}
	// Combined order is exactly created_at DESC, id DESC.
	assert.Equal(t, expectedOrder, walked)

	// The same walk under a star filter keeps the guarantee on the
	// filtered stream (filter before pagination).
	var filtered []uuid.UUID
	cursor = nil
	for page := 0; page < 10; page++ {
		five := 5
		var rows []*PublicRatingRow
		err = testDB.WithTx(ctx, func(tx db.Tx) error {
			var err error
			rows, err = repo.ListBySeller(ctx, tx, sellerID, 2, cursor, &five)
			return err
		})
		require.NoError(t, err)
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			filtered = append(filtered, r.ID)
		}
		last := rows[len(rows)-1]
		cursor, err = ParseListCursor(FormatListCursor(last.CreatedAt, last.ID))
		require.NoError(t, err)
	}
	assert.Equal(t, expectedOrder, filtered)
}
