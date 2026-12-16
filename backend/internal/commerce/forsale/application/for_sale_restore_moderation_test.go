package application

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
)

// TestRestoreFromModeration_MissingRowReturnsNotFoundSentinel proves the
// producer converts the repository not-found into the canonical sentinel, so
// the worker can classify it with errors.Is instead of matching message text.
func TestRestoreFromModeration_MissingRowReturnsNotFoundSentinel(t *testing.T) {
	id := uuid.New()
	repo := &fakeForSaleRepository{
		getForUpdateErr: fmt.Errorf("%w: id %s: %w",
			entity.ErrForSaleNotFound, id,
			fmt.Errorf("scan For Sale failed: %w", pgx.ErrNoRows)),
	}
	svc := &ForSaleService{repo: repo}

	_, err := svc.RestoreFromModeration(context.Background(), nil, id)

	require.Error(t, err)
	require.ErrorIs(t, err, entity.ErrForSaleNotFound,
		"missing For Sale must keep the canonical not-found identity")
	require.ErrorIs(t, err, pgx.ErrNoRows,
		"the underlying storage identity must stay inspectable")
}

// TestRestoreFromModeration_DBErrorIsNotNotFound proves a genuine storage
// failure is not mislabelled as a terminal not-found.
func TestRestoreFromModeration_DBErrorIsNotNotFound(t *testing.T) {
	dbErr := errors.New("database connection refused")
	repo := &fakeForSaleRepository{getForUpdateErr: dbErr}
	svc := &ForSaleService{repo: repo}

	_, err := svc.RestoreFromModeration(context.Background(), nil, uuid.New())

	require.Error(t, err)
	require.ErrorIs(t, err, dbErr)
	require.NotErrorIs(t, err, entity.ErrForSaleNotFound,
		"a transient storage failure must remain retryable")
}

func validRestorePrimary() *addressEntity.Address {
	return &addressEntity.Address{
		ID: uuid.New(), ProvinceID: "31", CityID: "3171",
		IsPrimary: true, IsAvailableForCheckout: true,
	}
}

// TestRestoreFromModeration_WithdrawnSaleRestores proves the producer still
// performs the canonical withdrawn -> active transition for an existing row.
func TestRestoreFromModeration_WithdrawnSaleRestores(t *testing.T) {
	sale := &entity.ForSale{
		ID: uuid.New(), SellerID: uuid.New(),
		Status: entity.ForSaleStatusWithdrawn,
	}
	repo := &fakeForSaleRepository{current: sale}
	svc := &ForSaleService{repo: repo, addressRepo: &mockAddressRepo{primary: validRestorePrimary()}}

	outcome, err := svc.RestoreFromModeration(context.Background(), nil, sale.ID)
	require.NoError(t, err)
	require.Equal(t, ModerationRestoreActivated, outcome)
	require.Equal(t, entity.ForSaleStatusActive, sale.Status)
	require.True(t, repo.updateStatusCalled, "restore must persist the transition")
	require.NotNil(t, sale.ProvinceID)
	assert.Equal(t, "31", *sale.ProvinceID)
	assert.Equal(t, "3171", *sale.CityID)
}

// GEO-2.2A F2: withdrawn + business-invalid origin stays withdrawn. The call
// returns Held plus a sentinel-wrapped error so the handler consumes the
// event and records enforcement deferred instead of retrying.
func TestRestoreFromModeration_WithdrawnInvalidOriginHeld(t *testing.T) {
	for _, tc := range []struct {
		name string
		repo *mockAddressRepo
	}{
		{"no primary", &mockAddressRepo{}},
		{"blank province", &mockAddressRepo{primary: &addressEntity.Address{ProvinceID: "", CityID: "3171", IsPrimary: true, IsAvailableForCheckout: true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sale := &entity.ForSale{
				ID: uuid.New(), SellerID: uuid.New(),
				Status: entity.ForSaleStatusWithdrawn,
			}
			repo := &fakeForSaleRepository{current: sale}
			svc := &ForSaleService{repo: repo, addressRepo: tc.repo}

			outcome, err := svc.RestoreFromModeration(context.Background(), nil, sale.ID)
			require.Error(t, err)
			require.ErrorIs(t, err, commerceshared.ErrListingOriginNotConfigured)
			require.Equal(t, ModerationRestoreHeld, outcome)
			require.Equal(t, entity.ForSaleStatusWithdrawn, sale.Status, "listing must stay withdrawn")
			require.False(t, repo.updateStatusCalled, "nothing must be persisted on held restore")
		})
	}
}

// GEO-2.2A F2: deferred listings are never activated through moderation.
func TestRestoreFromModeration_DeferredIsAuditedNoOp(t *testing.T) {
	sale := &entity.ForSale{
		ID: uuid.New(), SellerID: uuid.New(),
		Status: entity.ForSaleStatusDeferred, QuantityAvailable: 2,
	}
	repo := &fakeForSaleRepository{current: sale}
	svc := &ForSaleService{repo: repo, addressRepo: &mockAddressRepo{primary: validRestorePrimary()}}

	outcome, err := svc.RestoreFromModeration(context.Background(), nil, sale.ID)
	require.NoError(t, err)
	require.Equal(t, ModerationRestoreHeld, outcome)
	require.Equal(t, entity.ForSaleStatusDeferred, sale.Status)
	require.False(t, repo.updateStatusCalled, "deferred no-op must not persist")
}

// GEO-2.2A F2: already-active restoration is an idempotent no-op.
func TestRestoreFromModeration_AlreadyActiveNoOp(t *testing.T) {
	sale := &entity.ForSale{
		ID: uuid.New(), SellerID: uuid.New(),
		Status: entity.ForSaleStatusActive, QuantityAvailable: 1,
	}
	repo := &fakeForSaleRepository{current: sale}
	svc := &ForSaleService{repo: repo, addressRepo: &mockAddressRepo{primary: validRestorePrimary()}}

	outcome, err := svc.RestoreFromModeration(context.Background(), nil, sale.ID)
	require.NoError(t, err)
	require.Equal(t, ModerationRestoreAlreadyActive, outcome)
	require.False(t, repo.updateStatusCalled)
}

// GEO-2.2A F2: sold listings are a non-retryable rejection.
func TestRestoreFromModeration_SoldRejected(t *testing.T) {
	now := time.Now()
	sale := &entity.ForSale{
		ID: uuid.New(), SellerID: uuid.New(),
		Status: entity.ForSaleStatusSold, SoldAt: &now,
	}
	repo := &fakeForSaleRepository{current: sale}
	svc := &ForSaleService{repo: repo}

	_, err := svc.RestoreFromModeration(context.Background(), nil, sale.ID)
	require.Error(t, err)
	require.False(t, repo.updateStatusCalled)
}

// GEO-2.2A F2: deferred listings leave only via withdrawal. The canonical
// Withdraw path (GetForUpdate → MarkWithdrawn → UpdateStatus) works for
// deferred through the governed transition graph — no special case.
func TestWithdraw_FromDeferred_Allowed(t *testing.T) {
	sale := &entity.ForSale{
		ID: uuid.New(), SellerID: uuid.New(),
		Status: entity.ForSaleStatusDeferred, QuantityAvailable: 2,
	}
	repo := &fakeForSaleRepository{current: sale}
	svc := &ForSaleService{repo: repo}

	require.NoError(t, svc.Withdraw(context.Background(), nil, sale.ID))
	require.Equal(t, entity.ForSaleStatusWithdrawn, sale.Status)
	require.NotNil(t, sale.WithdrawnAt)
}

// GEO-2.2A F2: infrastructure failure (unwired repository) aborts, never held.
func TestRestoreFromModeration_NilAddressRepoIsInfraError(t *testing.T) {
	sale := &entity.ForSale{
		ID: uuid.New(), SellerID: uuid.New(),
		Status: entity.ForSaleStatusWithdrawn,
	}
	repo := &fakeForSaleRepository{current: sale}
	svc := &ForSaleService{repo: repo} // addressRepo nil

	_, err := svc.RestoreFromModeration(context.Background(), nil, sale.ID)
	require.Error(t, err)
	require.NotErrorIs(t, err, commerceshared.ErrListingOriginNotConfigured,
		"unwired repository is infrastructure failure, not business-invalid origin")
	require.Equal(t, entity.ForSaleStatusWithdrawn, sale.Status)
	require.False(t, repo.updateStatusCalled)
}
