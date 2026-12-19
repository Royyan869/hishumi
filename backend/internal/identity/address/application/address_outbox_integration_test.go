//go:build integration

package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	addressRepo "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	geography "github.com/hishumi/backend/internal/platform/geography"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type failingAddressOutbox struct{ err error }

func (f failingAddressOutbox) Append(context.Context, db.Tx, outboxpkg.Envelope) error {
	return f.err
}

func TestAddressService_OutboxFailureRollsBackMutation(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	userID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		seedPrimaryInvariantUser(t, ctx, tx, userID)
		return nil
	}))

	appendErr := errors.New("outbox append failed")
	svc := &AddressService{
		repo:   addressRepo.NewAddressRepository(),
		geo:    geography.NewValidator(),
		log:    zap.NewNop(),
		outbox: failingAddressOutbox{err: appendErr},
	}

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, createErr := svc.CreateAddress(ctx, tx, newSenderAddressInput(userID, "Home"))
		return createErr
	})
	require.Error(t, err)
	require.ErrorIs(t, err, appendErr)

	var addresses, events int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM addresses WHERE user_id = $1
	`, userID).Scan(&addresses))
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox
		WHERE aggregate_id = $1 AND event_type = 'identity.address.changed'
	`, userID).Scan(&events))
	require.Zero(t, addresses, "address mutation must roll back when its outbox event cannot be written")
	require.Zero(t, events)
}
