//go:build integration

package http

// Buyer-facing auction detail — canonical viewer rank on real PostgreSQL.
//
// Business truth:
//   - current_bid / bid_count / current_winner_id are GLOBAL auction facts.
//   - viewer_rank is VIEWER-SCOPED: the rank of the authenticated viewer's own
//     best bid among distinct bidders. A viewer with no bid has viewer_rank=null.
//
// Regression: PostgreSQL MAX(amount) over zero rows returns one row containing
// NULL, so a naive COUNT comparison used to fabricate rank 1 for every no-bid
// viewer (and therefore rendered the "Kamu berada di peringkat 1" banner).

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	productviewInfraRepo "github.com/hishumi/backend/internal/commerce/productview/infrastructure/repository"
	"github.com/hishumi/backend/pkg/testdb"
)

func auctionDetailForViewer(
	t *testing.T,
	h *AuctionHandler,
	auctionID uuid.UUID,
	viewerID uuid.UUID,
) map[string]any {
	t.Helper()
	w := callGetAuction(t, h, auctionID.String(), &viewerID, nil)
	require.Equal(t, http.StatusOK, w.Code)
	return dataOf(t, w.Body.Bytes())
}

// seedViewerRankListing inserts a current-schema auction product with
// variety_custom (the canonical free-text variety source) as a self-contained
// fixture.
func seedViewerRankListing(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	sellerID uuid.UUID,
) (productID, auctionID uuid.UUID) {
	t.Helper()

	productID = uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO products (
			id, seller_id, title, description, media_urls,
			variety_custom, gender, preparation_time, selling_surface,
			created_at, updated_at
		)
		VALUES ($1, $2, 'Koi', 'desc', '[]'::jsonb, 'Kohaku', 'unknown',
			'1_3_days', 'auction', NOW(), NOW())
	`, productID, sellerID)
	require.NoError(t, err)

	auctionID = uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO auctions (
			id, seller_id, product_id, start_price, bid_increment,
			buy_now_price, start_at, end_at, current_bid, current_winner_id,
			status, created_at, updated_at, anti_snipe_extension_seconds
		)
		VALUES ($1, $2, $3, 10000, 1000, NULL, NOW(), NOW() + interval '1 day',
			NULL, NULL, 'active', NOW(), NOW(), 0)
	`, auctionID, sellerID, productID)
	require.NoError(t, err)

	return productID, auctionID
}

func TestAuctionViewerRank_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	h := newAuctionViewHandler(tdb, productviewInfraRepo.NewProductViewRepository())
	seller := seedAuctionViewUser(t, ctx, tdb)
	_, auctionID := seedViewerRankListing(t, ctx, tdb, seller)

	// Four bids from four OTHER accounts; the leader is the last (highest).
	bidAmounts := []int64{11000, 12000, 13000, 14000}
	bidders := make([]uuid.UUID, len(bidAmounts))
	for i, amount := range bidAmounts {
		bidders[i] = seedAuctionViewUser(t, ctx, tdb)
		seedAuctionBidRow(t, ctx, tdb, auctionID, bidders[i], amount)
	}

	leader := bidders[len(bidders)-1]
	_, err := tdb.Pool().Exec(ctx, `
		UPDATE auctions SET current_bid = $1, current_winner_id = $2 WHERE id = $3
	`, bidAmounts[len(bidAmounts)-1], leader, auctionID)
	require.NoError(t, err)

	noBidA := seedAuctionViewUser(t, ctx, tdb)
	noBidB := seedAuctionViewUser(t, ctx, tdb)

	t.Run("viewer with no bid gets null rank and correct global facts", func(t *testing.T) {
		data := auctionDetailForViewer(t, h, auctionID, noBidA)

		require.Nil(t, data["viewer_rank"], "no-bid viewer must not receive a rank")
		require.NotEqual(t, float64(1), data["viewer_rank"])
		require.Equal(t, float64(len(bidAmounts)), data["bid_count"])
		require.Equal(t, float64(bidAmounts[len(bidAmounts)-1]), data["current_bid"])
		require.Equal(t, leader.String(), data["current_winner_id"])
	})

	t.Run("a second no-bid account is equally null (viewer isolation)", func(t *testing.T) {
		data := auctionDetailForViewer(t, h, auctionID, noBidB)
		require.Nil(t, data["viewer_rank"])
	})

	t.Run("viewer who bid but trails gets the true viewer rank", func(t *testing.T) {
		trailing := seedAuctionViewUser(t, ctx, tdb)
		seedAuctionBidRow(t, ctx, tdb, auctionID, trailing, 10500)

		data := auctionDetailForViewer(t, h, auctionID, trailing)
		require.Equal(t, float64(len(bidAmounts)+1), data["viewer_rank"])
		require.Equal(t, float64(len(bidAmounts)+1), data["bid_count"])
	})

	t.Run("auction leader gets rank 1", func(t *testing.T) {
		data := auctionDetailForViewer(t, h, auctionID, leader)
		require.Equal(t, float64(1), data["viewer_rank"])
		require.Equal(t, leader.String(), data["current_winner_id"])
	})
}
