package application

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/pkg/db"
)

// =============================================================================
// CONTRACT LOCK: store-name snapshot hydration in OrderQueryService lists
//
// Buyer, seller, and admin order lists must render SellerFarmName from
// orders.seller_store_name_snapshot (the name frozen at order creation),
// never from live seller_profiles.store_name via sellerdisplay.
//
// These tests lock the contract without requiring a live database, using
// the same source-inspection + behavioural-fake pattern used elsewhere in
// this package.
// =============================================================================

// TestListOrders_StoreNameFromSnapshot_NotLive verifies that ListMyOrders
// hydrates SellerFarmName from batchFetchStoreSnapshots (which reads
// orders.seller_store_name_snapshot), not from sellerdisplay's live FarmName.
func TestListOrders_StoreNameFromSnapshot_NotLive(t *testing.T) {
	src, err := os.ReadFile("order_query_service.go")
	require.NoError(t, err)
	s := string(src)

	// The batch fetch method must exist and read the snapshot column.
	require.Contains(t, s, "batchFetchStoreSnapshots",
		"ListMyOrders must call batchFetchStoreSnapshots for store-name hydration")
	require.Contains(t, s, "seller_store_name_snapshot",
		"batchFetchStoreSnapshots must read orders.seller_store_name_snapshot")

	// SellerFarmName assignment must come from the snapshot map, not si.FarmName.
	require.NotContains(t, s, "SellerFarmName = si.FarmName",
		"SellerFarmName must NOT be assigned from sellerdisplay's live FarmName")
	require.Contains(t, s, "SellerFarmName = storeSnapshots[summary.ID]",
		"ListMyOrders must assign SellerFarmName from the storeSnapshots map")
}

// TestAdminListOrders_StoreNameFromSnapshot_NotLive verifies the admin list
// path uses the same snapshot source.
func TestAdminListOrders_StoreNameFromSnapshot_NotLive(t *testing.T) {
	src, err := os.ReadFile("order_query_service.go")
	require.NoError(t, err)
	s := string(src)

	// Admin path must not use si.FarmName either.
	require.NotContains(t, s, "sellerFarmName = si.FarmName",
		"Admin list must not derive SellerFarmName from live sellerdisplay")
	require.Contains(t, s, "storeName := storeSnapshots[s.ID]",
		"Admin list must read SellerFarmName from the storeSnapshots map")
}

// TestBatchFetchStoreSnapshots_QueryShape verifies the batch query reads
// only the snapshot column from the orders table in a single query (no N+1).
func TestBatchFetchStoreSnapshots_QueryShape(t *testing.T) {
	src, err := os.ReadFile("order_query_service.go")
	require.NoError(t, err)
	s := string(src)

	require.Contains(t, s, "SELECT id, seller_store_name_snapshot\n\t\tFROM orders",
		"batchFetchStoreSnapshots must select id + snapshot from orders")
	require.Contains(t, s, "ANY($1::uuid[])",
		"batchFetchStoreSnapshots must use ANY($1::uuid[]) array parameter (no N+1)")
}

// =============================================================================
// BEHAVIOURAL TESTS — batchFetchStoreSnapshots with a fake tx
// =============================================================================

// storeSnapshotTx is a minimal fake db.Tx that returns a single-column-ish
// result for the store snapshot query.
type storeSnapshotTx struct {
	db.Tx
	rows []storeSnapshotRow
	err  error
}

type storeSnapshotRow struct {
	id   uuid.UUID
	name string
}

func (t *storeSnapshotTx) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	if t.err != nil {
		return nil, t.err
	}
	return &storeSnapshotFakeRows{rows: t.rows, idx: -1}, nil
}

type storeSnapshotFakeRows struct {
	pgx.Rows
	rows []storeSnapshotRow
	idx  int
}

func (r *storeSnapshotFakeRows) Next() bool {
	r.idx++
	return r.idx < len(r.rows)
}

func (r *storeSnapshotFakeRows) Scan(dest ...any) error {
	row := r.rows[r.idx]
	if len(dest) >= 2 {
		if idPtr, ok := dest[0].(*uuid.UUID); ok {
			*idPtr = row.id
		}
		if namePtr, ok := dest[1].(*string); ok {
			*namePtr = row.name
		}
	}
	return nil
}

func (r *storeSnapshotFakeRows) Err() error { return nil }
func (r *storeSnapshotFakeRows) Close()     {}

func (r *storeSnapshotFakeRows) CommandTag() pgconn.CommandTag {
	return pgconn.NewCommandTag("SELECT 0")
}

var _ db.Tx = (*storeSnapshotTx)(nil)

// TestBatchFetchStoreSnapshots_ReturnsSnapshotValues proves the method
// returns the frozen store name keyed by order ID.
func TestBatchFetchStoreSnapshots_ReturnsSnapshotValues(t *testing.T) {
	id1, id2 := uuid.New(), uuid.New()
	tx := &storeSnapshotTx{rows: []storeSnapshotRow{
		{id: id1, name: "Toko Saat Order"},
		{id: id2, name: "Toko Lain"},
	}}

	svc := &OrderQueryService{}
	result, err := svc.batchFetchStoreSnapshots(context.Background(), tx, []uuid.UUID{id1, id2})
	require.NoError(t, err)
	require.Equal(t, "Toko Saat Order", result[id1])
	require.Equal(t, "Toko Lain", result[id2])
}

// TestBatchFetchStoreSnapshots_EmptyInput proves no query is issued for
// zero order IDs.
func TestBatchFetchStoreSnapshots_EmptyInput(t *testing.T) {
	svc := &OrderQueryService{}
	result, err := svc.batchFetchStoreSnapshots(context.Background(), &storeSnapshotTx{}, nil)
	require.NoError(t, err)
	require.Nil(t, result)
}
