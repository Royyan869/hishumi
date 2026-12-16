//go:build integration

package worker

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
)

// T5 push deep-link — the durable per-token obligation is the payload that
// PushRetryWorker sends to FCM. A Resolution notification must persist orderId
// in that obligation so a push tap can open Order Detail. This drives the REAL
// notification insert + push_retry_queue in PostgreSQL; it does not call the
// provider.
func TestPerTokenObligations_ResolutionPushCarriesOrderID(t *testing.T) {
	ctx := context.Background()
	_, appDB := setupPerTokenDB(t)
	recipient := insertTokenUser(t, ctx, appDB)
	insertFCMToken(t, ctx, appDB, recipient, "tok-resolution", true)

	queue := NewDBPushRetryQueue(appDB)
	h := newPerTokenHandler(appDB, newTokenSender(), queue)

	orderID := uuid.New()
	caseID := uuid.New()

	t.Run("opened uses data.orderId", func(t *testing.T) {
		info, err := h.insertNotificationWithPolicy(
			ctx, recipient, notificationentity.SystemActor(),
			notificationentity.TypeResolutionOpened, caseID,
			map[string]interface{}{
				"orderId": orderID.String(),
				"caseId":  caseID.String(),
				"status":  "awaiting_seller",
			},
		)
		require.NoError(t, err)
		require.True(t, info.inserted)
		require.True(t, info.allowPush)

		obligations := obligationsForNotification(t, ctx, appDB, info.notificationID)
		require.Len(t, obligations, 1)
		require.Equal(t, orderID.String(), obligations[0].Data["orderId"])
		require.NotContains(t, obligations[0].Data, "caseId",
			"push obligation must not copy unrelated notification data")
	})

	t.Run("settlement uses orderId not attempt entity id", func(t *testing.T) {
		attemptID := uuid.New()
		info, err := h.insertNotificationWithPolicy(
			ctx, recipient, notificationentity.SystemActor(),
			notificationentity.TypeResolutionSettlementFailed, attemptID,
			map[string]interface{}{
				"orderId":          orderID.String(),
				"caseId":           caseID.String(),
				"settlementStatus": "failed",
				"attemptId":        attemptID.String(),
			},
		)
		require.NoError(t, err)
		require.True(t, info.inserted)

		obligations := obligationsForNotification(t, ctx, appDB, info.notificationID)
		require.Len(t, obligations, 1)
		require.Equal(t, orderID.String(), obligations[0].Data["orderId"])
		require.NotEqual(t, attemptID.String(), obligations[0].Data["orderId"],
			"entity id must never be used as the order destination")
	})
}
