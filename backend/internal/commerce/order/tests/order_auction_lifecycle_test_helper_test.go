//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auctionapp "github.com/hishumi/backend/internal/commerce/auction/application"
	commercegovrepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	outboxrepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"go.uber.org/zap"
)

// dispatchOrderLifecycleOutbox simulates the canonical outbox consumer
// dispatching an order lifecycle event to the Auction domain. It proves the
// Order local transaction only emits the event; the Auction local transaction
// performs the settlement/release.
func dispatchOrderLifecycleOutbox(t *testing.T, ctx context.Context, testDB *testdb.TestDB, orderID uuid.UUID, eventType string) []byte {
	t.Helper()
	var payload []byte
	require.NoError(t, testDB.Pool().QueryRow(ctx, `
		SELECT payload FROM outbox
		WHERE aggregate_id = $1 AND event_type = $2
		ORDER BY created_at DESC LIMIT 1
	`, orderID, eventType).Scan(&payload))

	appDB := db.NewFromPool(testDB.Pool())
	auctionSvc := auctionapp.NewAuctionService(
		nil, nil, nil, nil, nil,
		outboxrepo.NewOutboxRepository(appDB),
		nil, nil, nil, zap.NewNop(),
	)
	auctionSvc.SetTransactor(appDB)
	auctionSvc.SetCommerceGovRepository(commercegovrepo.NewRepository())
	handler := worker.NewOrderAuctionLifecycleHandler(auctionSvc, zap.NewNop())
	require.NoError(t, handler.Handle(ctx, platformevent.OutboxEvent{
		EventType: eventType,
		Payload:   payload,
	}))
	return payload
}
