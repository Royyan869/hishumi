//go:build integration

package http

// GET /api/v1/auctions/:id error/status contract on real PostgreSQL.
//
// Proves the corrected mapping end-to-end: an unknown id is 404, a malformed
// id is 400, and an auction is served (200) regardless of its status — a
// cancelled or lapsed auction is NOT turned into a not-found.

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	productviewInfraRepo "github.com/hishumi/backend/internal/commerce/productview/infrastructure/repository"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestGetAuction_ReadErrorContract_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	h := newAuctionViewHandler(tdb, productviewInfraRepo.NewProductViewRepository())
	seller := seedAuctionViewUser(t, ctx, tdb)

	t.Run("malformed id -> 400", func(t *testing.T) {
		require.Equal(t, http.StatusBadRequest, callGetAuction(t, h, "not-a-uuid", nil, nil).Code)
	})

	t.Run("unknown id -> 404 (non-leaking)", func(t *testing.T) {
		require.Equal(t, http.StatusNotFound, callGetAuction(t, h, uuid.NewString(), nil, nil).Code)
	})

	t.Run("live auction -> 200", func(t *testing.T) {
		_, auctionID := seedAuctionViewListing(t, ctx, tdb, seller)
		require.Equal(t, http.StatusOK, callGetAuction(t, h, auctionID.String(), nil, nil).Code)
	})

	t.Run("bidirectionally blocked viewer -> 404 (non-leaking, handler path)", func(t *testing.T) {
		_, auctionID := seedAuctionViewListing(t, ctx, tdb, seller)
		viewer := seedAuctionViewUser(t, ctx, tdb)
		_, err := tdb.Pool().Exec(ctx,
			`INSERT INTO user_blocks (blocker_id, blocked_id, created_at) VALUES ($1, $2, NOW())`,
			seller, viewer,
		)
		require.NoError(t, err)

		w := callGetAuction(t, h, auctionID.String(), &viewer, nil)
		require.Equal(t, http.StatusNotFound, w.Code)
		// The hidden case is indistinguishable from missing: no body leaks it.
		require.NotContains(t, w.Body.String(), "blocked")
	})

	// Status must never decide 404: every stored state is servable by direct link.
	for _, status := range []string{"scheduled", "active", "waiting_settlement", "ended", "cancelled", "lapsed"} {
		t.Run(status+" auction -> 200 (status is not a not-found)", func(t *testing.T) {
			_, auctionID := seedAuctionViewListing(t, ctx, tdb, seller)
			_, err := tdb.Pool().Exec(ctx, `UPDATE auctions SET status = $1 WHERE id = $2`, status, auctionID)
			require.NoError(t, err)

			require.Equal(t, http.StatusOK, callGetAuction(t, h, auctionID.String(), nil, nil).Code)
		})
	}
}
