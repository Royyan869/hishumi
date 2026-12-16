package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/discovery/search/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

// AUCTION SEARCH MEDIA DECODE
//
// products.media_urls is persisted as a JSON array of ProductMedia OBJECTS in
// production. The auction preview query previously selected `media_urls->>0`,
// which returns the first element's JSON TEXT for the canonical object shape —
// never a URL. The preview must carry the typed media and let the delivery
// projection resolve the card thumbnail exactly like the For Sale preview.

type fakeAuctionRows struct {
	pgx.Rows
	row  *fakeAuctionRow
	done bool
}

func (r *fakeAuctionRows) Next() bool {
	if r.done {
		return false
	}
	r.done = true
	return true
}

func (r *fakeAuctionRows) Scan(dest ...any) error { return r.row.Scan(dest...) }

func (r *fakeAuctionRows) Close() {}

func (r *fakeAuctionRows) Err() error { return nil }

type fakeAuctionRow struct {
	values []any
}

func (r *fakeAuctionRow) Scan(dest ...any) error {
	if len(dest) != len(r.values) {
		return fmt.Errorf("auction preview scan expects %d destinations; got %d", len(r.values), len(dest))
	}
	for i := range dest {
		if err := assignScanDest(dest[i], r.values[i]); err != nil {
			return fmt.Errorf("auction preview dest[%d]: %w", i, err)
		}
	}
	return nil
}

func assignScanDest(dest any, value any) error {
	dv := reflect.ValueOf(dest)
	if dv.Kind() != reflect.Ptr || dv.IsNil() {
		return fmt.Errorf("destination is %T; want non-nil pointer", dest)
	}
	ev := dv.Elem()
	if value == nil {
		ev.Set(reflect.Zero(ev.Type()))
		return nil
	}
	vv := reflect.ValueOf(value)
	if !vv.Type().AssignableTo(ev.Type()) {
		return fmt.Errorf("cannot assign %T to %s", value, ev.Type())
	}
	ev.Set(vv)
	return nil
}

type fakeAuctionTx struct {
	db.Tx
	rows pgx.Rows
	sql  string
}

func (t *fakeAuctionTx) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	// Record every query: the repository now issues the canonical KYC batch
	// read after the auction row query, so assertions inspect the joined log.
	t.sql += sql
	return t.rows, nil
}

func TestValidateAuctionCandidates_DecodesCanonicalObjectMedia(t *testing.T) {
	id := uuid.New()
	sellerID := uuid.New()
	productID := uuid.New()
	now := time.Now().UTC()
	mediaRaw := json.RawMessage(
		`[{"url":"images/commerce/demo/a01a.jpg","thumbnail_url":"images/commerce/demo/a01a.jpg","status":"ready"}]`,
	)

	tx := &fakeAuctionTx{
		rows: &fakeAuctionRows{row: &fakeAuctionRow{values: []any{
			id, sellerID, productID, "Kohaku Jumbo 45cm", "desc",
			int64(2500000), (*int64)(nil), (*int64)(nil),
			now, now.Add(time.Hour), "active", now,
			mediaRaw,
			0,
			"yayan", "Farm Koi", "",
			"active", false, "active",
			int64(1000), now, "Kohaku",
			(*int)(nil), (*int)(nil), (*string)(nil), (*string)(nil), (*string)(nil),
			[]string{}, (*string)(nil),
			(*string)(nil), (*string)(nil),
		}}},
	}

	got, err := (&SearchRepositoryImpl{}).validateAuctionCandidates(
		context.Background(),
		tx,
		[]uuid.UUID{id},
		entity.SearchFilters{},
	)
	require.NoError(t, err)

	preview := got[id]
	require.NotNil(t, preview)
	require.Len(t, preview.MediaURLs, 1)
	require.Equal(t, "images/commerce/demo/a01a.jpg", preview.MediaURLs[0].URL)

	// The canonical persisted column is read whole; `->>0` would hand the
	// delivery layer the object's JSON text instead of the media model.
	require.NotContains(t, tx.sql, "->>")
	require.Contains(t, tx.sql, "prod.media_urls")
}

func TestValidateAuctionCandidates_ToleratesLegacyBareStringMedia(t *testing.T) {
	id := uuid.New()
	now := time.Now().UTC()

	tx := &fakeAuctionTx{
		rows: &fakeAuctionRows{row: &fakeAuctionRow{values: []any{
			id, uuid.New(), uuid.New(), "Legacy Auction", "desc",
			int64(1000000), (*int64)(nil), (*int64)(nil),
			now, now.Add(time.Hour), "active", now,
			json.RawMessage(`["images/legacy.jpg"]`),
			0,
			"yayan", "", "",
			"active", false, "active",
			int64(1000), now, "Kohaku",
			(*int)(nil), (*int)(nil), (*string)(nil), (*string)(nil), (*string)(nil),
			[]string{}, (*string)(nil),
			(*string)(nil), (*string)(nil),
		}}},
	}

	got, err := (&SearchRepositoryImpl{}).validateAuctionCandidates(
		context.Background(),
		tx,
		[]uuid.UUID{id},
		entity.SearchFilters{},
	)
	require.NoError(t, err)

	require.NotNil(t, got[id])
	require.Len(t, got[id].MediaURLs, 1)
	require.Equal(t, "images/legacy.jpg", got[id].MediaURLs[0].URL)
}
