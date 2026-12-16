//go:build integration

package http

// S6-2C slice — canonical public BID COUNT on real PostgreSQL.
//
// Business truth (§2): the public Auction information includes the number of
// bids. This proves the auction detail reports the TRUE total (`bid_count`) and
// the bid listing reports the TRUE total (`total`), independent of the page
// limit that bounds the returned rows.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	productviewInfraRepo "github.com/hishumi/backend/internal/commerce/productview/infrastructure/repository"
	"github.com/hishumi/backend/pkg/testdb"
)

func seedAuctionBidRow(t *testing.T, ctx context.Context, tdb *testdb.TestDB, auctionID, bidderID uuid.UUID, amount int64) {
	t.Helper()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO auction_bids (id, auction_id, bidder_id, amount, idempotency_key, created_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
	`, uuid.New(), auctionID, bidderID, amount, uuid.NewString())
	require.NoError(t, err)
}

func callListBids(t *testing.T, h *AuctionHandler, auctionID string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: auctionID}}
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/auctions/"+auctionID+"/bids", nil)
	h.ListBids(c)
	return w
}

func dataOf(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var env map[string]any
	require.NoError(t, json.Unmarshal(body, &env))
	data, ok := env["data"].(map[string]any)
	require.True(t, ok, "envelope has no data object: %s", string(body))
	return data
}

func TestAuctionBidCount_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	h := newAuctionViewHandler(tdb, productviewInfraRepo.NewProductViewRepository())
	seller := seedAuctionViewUser(t, ctx, tdb)
	_, auctionID := seedAuctionViewListing(t, ctx, tdb, seller)
	bidder := seedAuctionViewUser(t, ctx, tdb)

	t.Run("zero bids -> bid_count 0 and total 0", func(t *testing.T) {
		w := callGetAuction(t, h, auctionID.String(), nil, nil)
		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, float64(0), dataOf(t, w.Body.Bytes())["bid_count"])

		wb := callListBids(t, h, auctionID.String())
		require.Equal(t, http.StatusOK, wb.Code)
		bd := dataOf(t, wb.Body.Bytes())
		require.Equal(t, float64(0), bd["total"])
		require.Equal(t, float64(0), bd["count"])
	})

	seedAuctionBidRow(t, ctx, tdb, auctionID, bidder, 11000)
	seedAuctionBidRow(t, ctx, tdb, auctionID, bidder, 12000)

	t.Run("two bids -> detail bid_count 2", func(t *testing.T) {
		w := callGetAuction(t, h, auctionID.String(), nil, nil)
		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, float64(2), dataOf(t, w.Body.Bytes())["bid_count"])
	})

	t.Run("two bids -> bids total 2 (true total, not a page length)", func(t *testing.T) {
		wb := callListBids(t, h, auctionID.String())
		require.Equal(t, http.StatusOK, wb.Code)
		bd := dataOf(t, wb.Body.Bytes())
		require.Equal(t, float64(2), bd["total"])
		require.Equal(t, float64(2), bd["count"])
	})

	t.Run("page limit does not change the true total", func(t *testing.T) {
		// limit=1 returns a single row (`count`/`bids`), but `total` stays 2.
		gin.SetMode(gin.TestMode)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: auctionID.String()}}
		c.Request = httptest.NewRequest(
			http.MethodGet, "/api/v1/auctions/"+auctionID.String()+"/bids?limit=1", nil,
		)
		h.ListBids(c)

		require.Equal(t, http.StatusOK, w.Code)
		bd := dataOf(t, w.Body.Bytes())
		require.Equal(t, float64(2), bd["total"], "true total must ignore the page limit")
		require.Equal(t, float64(1), bd["count"], "page returns one row")
		require.Len(t, bd["bids"].([]any), 1)
	})
}
