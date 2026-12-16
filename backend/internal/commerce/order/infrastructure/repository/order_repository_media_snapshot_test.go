package repository

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

// ROOT CAUSE GUARD — Order Details media snapshot.
//
// GET /orders/:id builds its OrderDetailResponse from entity.Order, and the
// order is loaded via OrderRepository.GetByID. The entity carries the
// structured immutable snapshot (orders.media_snapshot), never a resolved URL.
// These tests pin the entity mapping.

type fakeMediaRow struct {
	mediaJSON []byte
}

func (r fakeMediaRow) Scan(dest ...any) error {
	for _, d := range dest {
		switch p := d.(type) {
		case *uuid.UUID:
			*p = uuid.Nil
		case *string:
			*p = ""
		case *int:
			*p = 0
		case *int64:
			*p = 0
		case *bool:
			*p = false
		case *[]byte:
			*p = r.mediaJSON
		case *time.Time:
			*p = time.Time{}
		case *sql.NullString:
			*p = sql.NullString{}
		case *sql.NullTime:
			*p = sql.NullTime{}
		case *sql.NullInt64:
			*p = sql.NullInt64{}
		}
	}
	return nil
}

type fakeMediaTx struct {
	mediaJSON []byte
}

func (fakeMediaTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (fakeMediaTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}

func (t fakeMediaTx) QueryRow(context.Context, string, ...any) pgx.Row {
	return fakeMediaRow{mediaJSON: t.mediaJSON}
}

func (fakeMediaTx) Commit(context.Context) error   { return nil }
func (fakeMediaTx) Rollback(context.Context) error { return nil }

var _ db.Tx = fakeMediaTx{}

func TestGetByID_MapsStructuredMediaSnapshot(t *testing.T) {
	raw := []byte(`[{"url":"images/commerce/koi.jpg","blurhash":"L00000","width":1200,"height":1500,"status":"ready"}]`)

	repo := NewOrderRepository()
	order, err := repo.GetByID(context.Background(), fakeMediaTx{mediaJSON: raw}, uuid.New())
	require.NoError(t, err)
	require.Len(t, order.MediaSnapshot, 1)
	require.Equal(t, "images/commerce/koi.jpg", order.MediaSnapshot[0].URL)
	require.NotNil(t, order.MediaSnapshot[0].Blurhash)
	require.Equal(t, "L00000", *order.MediaSnapshot[0].Blurhash)
}

func TestGetByID_EmptyMediaSnapshotStaysEmpty(t *testing.T) {
	repo := NewOrderRepository()
	order, err := repo.GetByID(context.Background(), fakeMediaTx{}, uuid.New())
	require.NoError(t, err)
	require.NotNil(t, order.MediaSnapshot)
	require.Empty(t, order.MediaSnapshot)
}

type recordingMediaTx struct {
	execQuery string
	execArgs  []any
}

func (t *recordingMediaTx) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	t.execQuery, t.execArgs = query, args
	return pgconn.CommandTag{}, nil
}

func (*recordingMediaTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}

func (*recordingMediaTx) QueryRow(context.Context, string, ...any) pgx.Row {
	return fakeMediaRow{}
}

func (*recordingMediaTx) Commit(context.Context) error   { return nil }
func (*recordingMediaTx) Rollback(context.Context) error { return nil }

func TestCreateOrderTx_BindsStructuredMediaSnapshot(t *testing.T) {
	tx := &recordingMediaTx{}
	order := &entity.Order{
		ID:            uuid.New(),
		BuyerID:       uuid.New(),
		SellerID:      uuid.New(),
		SourceType:    entity.OrderSourceForSale,
		SourceID:      uuid.New(),
		Quantity:      1,
		Status:        entity.StatusPending,
		MediaSnapshot: []productentity.ProductMedia{{URL: "images/commerce/koi.jpg"}},
	}

	err := NewOrderRepository().CreateOrderTx(context.Background(), tx, order)
	require.NoError(t, err)
	require.Contains(t, tx.execQuery, "media_snapshot")
	require.NotContains(t, tx.execQuery, "media_thumbnail_url")
	// Every placeholder must have exactly one bound argument.
	require.Equal(t, strings.Count(tx.execQuery, "$"), len(tx.execArgs))
	raw, ok := tx.execArgs[len(tx.execArgs)-1].([]byte)
	require.True(t, ok)
	require.JSONEq(t, `[{"url":"images/commerce/koi.jpg"}]`, string(raw))
}
