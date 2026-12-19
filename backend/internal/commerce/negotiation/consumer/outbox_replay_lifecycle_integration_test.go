//go:build integration

package consumer_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/audit"
	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	platformevents "github.com/hishumi/backend/internal/platform/events"
	outboxApp "github.com/hishumi/backend/internal/platform/outbox/application"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/db"
)

type staleReplayNoopHandler struct{}

func (staleReplayNoopHandler) Handle(context.Context, platformevent.OutboxEvent) error {
	return nil
}

// TestOutboxReplay_StaleLifecycleEventDoesNotCloseNewSession proves the full
// operator path: a dead-lettered SOLD/WITHDRAWN event is replayed into the
// existing outbox worker after the listing was restored. The worker dispatches
// the event, Step 7E-1's staleness guard sees the listing is active again, and
// the new negotiation session survives untouched.
func TestOutboxReplay_StaleLifecycleEventDoesNotCloseNewSession(t *testing.T) {
	cases := []struct {
		name      string
		eventType string
		status    string
	}{
		{name: "SOLD", eventType: platformevents.EventForSaleSold, status: "sold"},
		{name: "WITHDRAWN", eventType: platformevents.EventForSaleWithdrawn, status: "withdrawn"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			h, cleanup := setupLifecycleHarness(t)
			defer cleanup()

			seller := insertLifecycleUser(t, ctx, h)
			buyer := insertLifecycleUser(t, ctx, h)
			forSaleID := insertLifecycleForSale(t, ctx, h, seller)
			markForSaleUnavailable(t, ctx, h, forSaleID, tc.eventType)

			payload := lifecyclePayload(forSaleID.String(), seller.String(), "", tc.status)
			eventID := uuid.New()
			_, err := h.tdb.Pool().Exec(ctx, `
				INSERT INTO outbox (
					id, aggregate_type, aggregate_id, event_type, event_version, producer, payload,
					status, retry_count, next_attempt_at, idempotency_key,
					last_error, dead_letter_at, created_at, updated_at
				) VALUES ($1, 'for_sale', $2, $3, 1, 'for_sale', $4, 'dead_letter', 5, NULL, $5,
				          'injected lifecycle failure', NOW() - INTERVAL '1 hour', NOW(), NOW())
			`, eventID, forSaleID, tc.eventType, payload, tc.eventType+"."+forSaleID.String()+".1")
			require.NoError(t, err)

			// Restore the listing while the event is still dead-lettered.
			require.NoError(t, h.appDB.WithTx(ctx, func(tx db.Tx) error {
				sale, err := h.forSale.GetForUpdate(ctx, tx, forSaleID)
				if err != nil {
					return err
				}
				if tc.eventType == platformevents.EventForSaleSold {
					if err := sale.RestoreQuantity(1); err != nil {
						return err
					}
					return h.forSale.UpdateStock(ctx, tx, sale)
				}
				if err := sale.MarkActiveFromModeration(); err != nil {
					return err
				}
				return h.forSale.UpdateStatus(ctx, tx, sale)
			}))

			// A new negotiation starts after the restore.
			roomID := insertLifecycleDirectRoom(t, ctx, h, buyer, seller)
			insertLifecycleSession(t, ctx, h, forSaleID, buyer, seller, roomID,
				negotiationEntity.NegotiationStatusActive, nil)

			replaySvc := outboxApp.NewAdminReplayService(
				h.appDB,
				outboxRepo.NewOutboxRepository(h.appDB),
				audit.NewSQLPort(h.tdb.Pool()),
			)
			_, err = replaySvc.ReplayDeadLetter(ctx, uuid.New(), eventID)
			require.NoError(t, err)

			w := worker.NewOutboxWorker(h.appDB, zap.NewNop(), worker.DefaultOutboxWorkerConfig())
			w.SetupNegotiationHandlers(h.appDB, h.chatService, staleReplayNoopHandler{})
			require.NoError(t, w.ManualProcess(ctx))

			var status string
			require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
				SELECT status::text FROM outbox WHERE id = $1
			`, eventID).Scan(&status))
			require.Equal(t, "succeeded", status,
				"the replayed event must be processed by the existing worker")

			require.Equal(t, negotiationEntity.NegotiationStatusActive,
				getLifecycleSessionByRoom(t, ctx, h, roomID).Status,
				"the stale replayed lifecycle event must not cancel the new session")
			require.Zero(t, len(listForSaleClosedObligations(t, ctx, h)),
				"the stale replayed event must not create a closure obligation")

			var listingStatus string
			require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
				SELECT status::text FROM for_sales WHERE id = $1
			`, forSaleID).Scan(&listingStatus))
			require.Equal(t, string(forsaleEntity.ForSaleStatusActive), listingStatus)
		})
	}
}
