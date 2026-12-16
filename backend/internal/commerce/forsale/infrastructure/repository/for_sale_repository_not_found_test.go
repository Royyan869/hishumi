package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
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

// The actual repository path must classify pgx no-rows as a typed not-found,
// never as a generic query failure.
func TestForSaleRepository_GetByProductID_NoRowsIsNotFound(t *testing.T) {
	repo := &ForSaleRepositoryImpl{}
	_, err := repo.GetByProductID(
		context.Background(),
		rowOnlyTx{row: scanErrRow{err: pgx.ErrNoRows}},
		uuid.New(),
	)

	require.ErrorIs(t, err, entity.ErrForSaleNotFound)
}

// A genuine storage failure must keep its identity and must NOT be reported as
// not-found, so the HTTP layer can stay 5xx.
func TestForSaleRepository_GetByProductID_DBErrorIsNotNotFound(t *testing.T) {
	dbErr := errors.New("database connection refused")
	repo := &ForSaleRepositoryImpl{}
	_, err := repo.GetByProductID(
		context.Background(),
		rowOnlyTx{row: scanErrRow{err: dbErr}},
		uuid.New(),
	)

	require.Error(t, err)
	require.NotErrorIs(t, err, entity.ErrForSaleNotFound)
	require.ErrorIs(t, err, dbErr)
}

// GetForUpdate must expose the same canonical not-found identity while keeping
// pgx.ErrNoRows inspectable for consumers that branch on it directly.
func TestForSaleRepository_GetForUpdate_NoRowsIsNotFound(t *testing.T) {
	repo := &ForSaleRepositoryImpl{}
	_, err := repo.GetForUpdate(
		context.Background(),
		rowOnlyTx{row: scanErrRow{err: pgx.ErrNoRows}},
		uuid.New(),
	)

	require.ErrorIs(t, err, entity.ErrForSaleNotFound)
	require.ErrorIs(t, err, pgx.ErrNoRows)
}

// GetForUpdate must not classify a real query failure as a missing row.
func TestForSaleRepository_GetForUpdate_DBErrorIsNotNotFound(t *testing.T) {
	dbErr := errors.New("database connection refused")
	repo := &ForSaleRepositoryImpl{}
	_, err := repo.GetForUpdate(
		context.Background(),
		rowOnlyTx{row: scanErrRow{err: dbErr}},
		uuid.New(),
	)

	require.Error(t, err)
	require.ErrorIs(t, err, dbErr)
	require.NotErrorIs(t, err, entity.ErrForSaleNotFound)
	require.NotErrorIs(t, err, pgx.ErrNoRows)
}
