package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/auction/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

// rowOnlyTx supplies one fake pgx.Row while inheriting the rest of db.Tx.
type rowOnlyTx struct {
	db.Tx
	row pgx.Row
}

func (t rowOnlyTx) QueryRow(context.Context, string, ...any) pgx.Row {
	return t.row
}

type scanErrRow struct{ err error }

func (r scanErrRow) Scan(...any) error { return r.err }

// GetForUpdate must preserve the canonical auction not-found sentinel on
// pgx no-rows (the previous string comparison collapsed this into a generic
// error and made the HTTP layer answer 500).
func TestAuctionRepository_GetForUpdate_NoRowsIsNotFound(t *testing.T) {
	repo := &AuctionRepository{}
	_, err := repo.GetForUpdate(
		context.Background(),
		rowOnlyTx{row: scanErrRow{err: pgx.ErrNoRows}},
		uuid.New(),
	)

	require.ErrorIs(t, err, entity.ErrAuctionNotFound)
}

// A genuine storage failure must keep its identity and must NOT be reported as
// not-found.
func TestAuctionRepository_GetForUpdate_DBErrorIsNotNotFound(t *testing.T) {
	dbErr := errors.New("database connection refused")
	repo := &AuctionRepository{}
	_, err := repo.GetForUpdate(
		context.Background(),
		rowOnlyTx{row: scanErrRow{err: dbErr}},
		uuid.New(),
	)

	require.Error(t, err)
	require.NotErrorIs(t, err, entity.ErrAuctionNotFound)
	require.ErrorIs(t, err, dbErr)
}
