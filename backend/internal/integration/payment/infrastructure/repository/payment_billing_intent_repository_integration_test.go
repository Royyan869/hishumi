//go:build integration

package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func TestFindActiveBillingPayment_MatchesPartialUniqueIndex(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := paymentrepo.NewPaymentRepository()

	userID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, role)
			VALUES ($1, $2, $3, 'user')
		`, userID, "fb-"+userID.String()[:8], userID.String()+"@test.local")
		return err
	}))

	billingID := uuid.New()
	create := func(method string, expiredAt time.Time) *paymentrepo.Payment {
		t.Helper()
		var p *paymentrepo.Payment
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			var err error
			p, err = repo.CreatePayment(ctx, tx, paymentrepo.CreatePaymentInput{
				UserID:            userID,
				PaymentNumber:     "PAY-" + uuid.NewString(),
				MidtransOrderID:   "MID-" + uuid.NewString(),
				GrossAmount:       money.New(10_000),
				ServiceFeeAmount:  money.Zero(),
				ReferenceType:     paymentrepo.ReferenceTypeBilling,
				ReferenceID:       &billingID,
				ExpiredAt:         expiredAt,
				PaymentMethodCode: &method,
			})
			return err
		}))
		return p
	}
	setStatus := func(id uuid.UUID, status string) {
		t.Helper()
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE payments SET status = $1::payment_status_enum, updated_at = NOW() WHERE id = $2`, status, id)
			return err
		}))
	}
	activeID := func() *uuid.UUID {
		t.Helper()
		var id *uuid.UUID
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			p, err := repo.FindActiveBillingPayment(ctx, tx, billingID)
			if err != nil {
				return err
			}
			if p != nil {
				v := p.ID
				id = &v
			}
			return nil
		}))
		return id
	}

	p1 := create("bank_transfer", time.Now().Add(time.Hour))
	got := activeID()
	require.NotNil(t, got)
	require.Equal(t, p1.ID, *got)

	setStatus(p1.ID, paymentrepo.PaymentStatusCapture)
	got = activeID()
	require.NotNil(t, got)
	require.Equal(t, p1.ID, *got)

	setStatus(p1.ID, paymentrepo.PaymentStatusChallenge)
	got = activeID()
	require.NotNil(t, got)
	require.Equal(t, p1.ID, *got)

	setStatus(p1.ID, paymentrepo.PaymentStatusSettlement)
	require.Nil(t, activeID())

	// Expired pending still owns the active slot: the lookup must not filter it.
	p2 := create("qris", time.Now().Add(-time.Minute))
	got = activeID()
	require.NotNil(t, got)
	require.Equal(t, p2.ID, *got)

	// A terminal row is not returned; a coexisting pending row is.
	setStatus(p2.ID, paymentrepo.PaymentStatusCancel)
	p3 := create("qris", time.Now().Add(time.Hour))
	got = activeID()
	require.NotNil(t, got)
	require.Equal(t, p3.ID, *got)
}
