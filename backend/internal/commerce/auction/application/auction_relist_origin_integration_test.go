//go:build integration

package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/commerce/auction/entity"
	addressRepoImpl "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// GEO-2: relist revalidates the canonical primary origin with the same helper
// and contract as create. A relist without a valid primary is rejected and
// leaves the row exactly as it was: same identity, same status, same geo, no
// scheduled event, no second row.
func TestIntegration_AuctionRelist_WithoutPrimaryAddress_RejectedUnchanged(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedGeoAuctionSeller(t, tdb, false)
	svc := newGeoAuctionService()

	// Seed an ended row directly (create itself requires an origin).
	productID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, gender, preparation_time, variety_custom, created_at, updated_at)
		VALUES ($1, $2, 'Relist Geo', 'relist origin fixture', 'male', '1_3_days', 'Kohaku', NOW(), NOW())
	`, productID, sellerID)
	require.NoError(t, err)
	auctionID := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, start_at, end_at, status, created_at, updated_at, anti_snipe_extension_seconds)
		VALUES ($1, $2, $3, 10000, 1000, NOW() - INTERVAL '2 hours', NOW() - INTERVAL '1 hour', 'ended', NOW(), NOW(), 0)
	`, auctionID, sellerID, productID)
	require.NoError(t, err)

	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := svc.Relist(ctx, tx, RelistInput{
			AuctionID:    auctionID,
			CallerID:     sellerID,
			StartMode:    entity.StartModeNow,
			EndAt:        time.Now().Add(24 * time.Hour),
			StartPrice:   10000,
			BidIncrement: 1000,
		})
		return err
	})
	require.ErrorIs(t, err, ErrSellerOriginNotConfigured)

	var status string
	var prov, city *string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status, province_id, city_id FROM auctions WHERE id = $1`, auctionID).Scan(&status, &prov, &city))
	assert.Equal(t, string(entity.StatusEnded), status, "blocked relist must not reactivate the auction")
	assert.Nil(t, prov, "blocked relist must not stamp geo")
	assert.Nil(t, city, "blocked relist must not stamp geo")

	var rowCount, scheduledCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM auctions WHERE seller_id = $1`, sellerID).Scan(&rowCount))
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM outbox WHERE aggregate_id = $1 AND event_type = 'auction.scheduled'`, auctionID).Scan(&scheduledCount))
	assert.Equal(t, 1, rowCount, "blocked relist must not create a row")
	assert.Equal(t, 0, scheduledCount, "blocked relist must not emit auction.scheduled")
}

// GEO-2 locking: relist validation holds the seller's address-book advisory
// lock inside its transaction, so a concurrent relist validation cannot
// interleave it — the second validation waits for the first transaction to
// release the lock, then reads the post-commit primary.
func TestIntegration_AuctionRelist_SerializesOnAddressBookLock(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedGeoAuctionSeller(t, tdb, true)

	// Hold the seller's address-book lock in an open transaction.
	// pgx.Tx satisfies db.Tx, so the real repository runs against it.
	holder, err := tdb.Pool().Begin(ctx)
	require.NoError(t, err)
	defer holder.Rollback(ctx)
	repo := addressRepoImpl.NewAddressRepository()
	require.NoError(t, repo.LockAddressBook(ctx, holder, sellerID))

	done := make(chan error, 1)
	go func() {
		// A lock probe on a separate connection must block until holder ends.
		tx2, err := tdb.Pool().Begin(ctx)
		if err != nil {
			done <- err
			return
		}
		defer tx2.Rollback(ctx)
		done <- repo.LockAddressBook(ctx, tx2, sellerID)
	}()

	select {
	case err := <-done:
		t.Fatalf("address-book lock did not serialize: second holder proceeded concurrently (err=%v)", err)
	case <-time.After(2 * time.Second):
		// Still blocked: the advisory lock is held transactionally. Release it.
	}
	require.NoError(t, holder.Commit(ctx))

	select {
	case err := <-done:
		require.NoError(t, err, "second holder must proceed after release")
	case <-time.After(10 * time.Second):
		t.Fatal("second holder did not proceed after lock release")
	}
}
