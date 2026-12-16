//go:build integration

package consumer_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	platformevents "github.com/hishumi/backend/internal/platform/events"
)

// TestForSaleLifecycle_StaleEventWaitsForRestoreLock proves the staleness
// guard is serialized with the lifecycle authority:
//
//   - another transaction holds the for_sales row lock while restoring the
//     listing (withdrawn -> active);
//   - a stale WITHDRAWN event starts processing and must wait on that lock;
//   - after the restore commits, the handler observes ACTIVE and no-ops.
//
// If the sequence/status check were performed outside this lock (or before the
// restore), the handler would cancel the new session. The assertion that the
// handler does not finish before the restore commits is the concurrency proof.
func TestForSaleLifecycle_StaleEventWaitsForRestoreLock(t *testing.T) {
	ctx := context.Background()
	h, cleanup := setupLifecycleHarness(t)
	defer cleanup()

	seller := insertLifecycleUser(t, ctx, h)
	buyer := insertLifecycleUser(t, ctx, h)
	forSaleID := insertLifecycleForSale(t, ctx, h, seller)
	roomID := insertLifecycleDirectRoom(t, ctx, h, buyer, seller)
	insertLifecycleSession(t, ctx, h, forSaleID, buyer, seller, roomID,
		negotiationEntity.NegotiationStatusActive, nil)

	markForSaleUnavailable(t, ctx, h, forSaleID, platformevents.EventForSaleWithdrawn)
	payload := lifecyclePayload(forSaleID.String(), seller.String(), "", "withdrawn")

	// Hold the canonical lifecycle lock and restore the listing, without
	// committing yet.
	tx, err := h.appDB.BeginTx(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()

	sale, err := h.forSale.GetForUpdate(ctx, tx, forSaleID)
	require.NoError(t, err)
	require.NoError(t, sale.MarkActiveFromModeration())
	require.NoError(t, h.forSale.UpdateStatus(ctx, tx, sale))

	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		close(started)
		done <- h.handler.Handle(ctx, platformevent.OutboxEvent{
			EventType: platformevents.EventForSaleWithdrawn,
			Payload:   payload,
		})
	}()
	<-started

	select {
	case err := <-done:
		t.Fatalf("stale event completed while restore still held the lifecycle lock: %v", err)
	case <-time.After(200 * time.Millisecond):
		// Expected: blocked on the for_sales row lock.
	}

	require.NoError(t, tx.Commit(ctx))

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("stale event handler did not finish after restore committed")
	}

	require.Equal(t, negotiationEntity.NegotiationStatusActive,
		getLifecycleSessionByRoom(t, ctx, h, roomID).Status,
		"stale event must not cancel a session after restore")
	require.Zero(t, len(listForSaleClosedObligations(t, ctx, h)),
		"stale event must not create a closure obligation")
}

// TestForSaleLifecycle_EventTypeMustMatchCurrentStatus proves a lifecycle event
// cannot close sessions for a listing that is terminal in a DIFFERENT state:
// SOLD events require status=sold, WITHDRAWN events require status=withdrawn.
func TestForSaleLifecycle_EventTypeMustMatchCurrentStatus(t *testing.T) {
	cases := []struct {
		name            string
		listingEvent    string
		deliveredEvent  string
		deliveredStatus string
	}{
		{
			name:            "sold listing must ignore withdrawn event",
			listingEvent:    platformevents.EventForSaleSold,
			deliveredEvent:  platformevents.EventForSaleWithdrawn,
			deliveredStatus: "withdrawn",
		},
		{
			name:            "withdrawn listing must ignore sold event",
			listingEvent:    platformevents.EventForSaleWithdrawn,
			deliveredEvent:  platformevents.EventForSaleSold,
			deliveredStatus: "sold",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			h, cleanup := setupLifecycleHarness(t)
			defer cleanup()

			seller := insertLifecycleUser(t, ctx, h)
			buyer := insertLifecycleUser(t, ctx, h)
			forSaleID := insertLifecycleForSale(t, ctx, h, seller)
			roomID := insertLifecycleDirectRoom(t, ctx, h, buyer, seller)
			insertLifecycleSession(t, ctx, h, forSaleID, buyer, seller, roomID,
				negotiationEntity.NegotiationStatusActive, nil)

			markForSaleUnavailable(t, ctx, h, forSaleID, tc.listingEvent)
			handleLifecycleEvent(t, ctx, h, tc.deliveredEvent,
				lifecyclePayload(forSaleID.String(), seller.String(), "", tc.deliveredStatus))

			require.Equal(t, negotiationEntity.NegotiationStatusActive,
				getLifecycleSessionByRoom(t, ctx, h, roomID).Status,
				"event type/status mismatch must be a no-op")
			require.Zero(t, len(listForSaleClosedObligations(t, ctx, h)),
				"event type/status mismatch must not create an obligation")
		})
	}
}
