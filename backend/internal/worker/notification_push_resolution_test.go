package worker

import (
	"testing"

	"github.com/google/uuid"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
)

// resolutionPushTypes is the exact T5A wire catalog. Every one of these
// notifications always persists camelCase orderId in its navigation data.
func resolutionPushTypes() []notificationentity.NotificationType {
	return []notificationentity.NotificationType{
		notificationentity.TypeResolutionOpened,
		notificationentity.TypeResolutionSellerAccepted,
		notificationentity.TypeResolutionSellerRejected,
		notificationentity.TypeResolutionAdminReview,
		notificationentity.TypeResolutionAdminDecided,
		notificationentity.TypeResolutionSettled,
		notificationentity.TypeResolutionSettlementPending,
		notificationentity.TypeResolutionSettlementFailed,
	}
}

func TestBuildPushNotificationMap_ResolutionCarriesOrderID(t *testing.T) {
	orderID := uuid.New().String()
	caseID := uuid.New().String()

	for _, notifyType := range resolutionPushTypes() {
		t.Run(string(notifyType), func(t *testing.T) {
			recipientID := uuid.New()
			actorID := uuid.New()
			info := notificationInfo{
				recipientID: recipientID,
				actor:       notificationentity.UserActor(actorID),
				notifyType:  notifyType,
				data: map[string]interface{}{
					"orderId":          orderID,
					"caseId":           caseID,
					"settlementStatus": "pending",
					"amount":           int64(50000),
					"refundType":       "full_refund",
					"attemptId":        uuid.New().String(),
				},
			}
			notificationID := uuid.New()
			payload := buildPushNotificationMap(info, notificationID, recipientID)

			if payload["orderId"] != orderID {
				t.Fatalf("push orderId = %v, want %s", payload["orderId"], orderID)
			}

			// Existing push fields must be preserved.
			wantBase := map[string]interface{}{
				"id":            notificationID.String(),
				"recipient_id":  recipientID.String(),
				"actor_kind":    string(info.actor.Kind()),
				"actor_display": info.actor.Display(),
				"actor_id":      actorID.String(),
				"type":          string(notifyType),
			}
			for key, want := range wantBase {
				if payload[key] != want {
					t.Fatalf("push %s = %v, want %v", key, payload[key], want)
				}
			}

			// Only orderId may be copied from notification navigation data.
			for _, forbidden := range []string{
				"caseId", "case_id", "entityId", "entity_id",
				"settlementStatus", "attemptId", "amount", "refundType",
				"reasonCode", "refundId", "buyerId", "sellerId",
			} {
				if _, ok := payload[forbidden]; ok {
					t.Fatalf("resolution push must not carry %s", forbidden)
				}
			}
		})
	}
}

// N2-B: order.* and refund.* pushes now carry the canonical orderId (O-3).
// Only unrelated families must remain unchanged.
func TestBuildPushNotificationMap_NonResolutionPayloadUnchanged(t *testing.T) {
	for _, notifyType := range []notificationentity.NotificationType{
		notificationentity.TypeUserFollowed,
		notificationentity.TypePostLiked,
		notificationentity.TypeSellerVerificationSubmitted,
		notificationentity.TypeWithdrawalRequested,
		notificationentity.TypeMoneyRefundFailed,
	} {
		t.Run(string(notifyType), func(t *testing.T) {
			recipientID := uuid.New()
			info := notificationInfo{
				recipientID: recipientID,
				actor:       notificationentity.UserActor(uuid.New()),
				notifyType:  notifyType,
				data: map[string]interface{}{
					"orderId": "order-123",
				},
			}
			payload := buildPushNotificationMap(info, uuid.New(), recipientID)

			if _, ok := payload["orderId"]; ok {
				t.Fatalf("%s push must remain unchanged; got orderId %v", notifyType, payload["orderId"])
			}
			if payload["type"] != string(notifyType) {
				t.Fatalf("push type = %v, want %s", payload["type"], notifyType)
			}
		})
	}
}

func TestBuildPushNotificationMap_ResolutionWithoutOrderIDAddsNoFallback(t *testing.T) {
	resolutionType := notificationentity.TypeResolutionSettlementFailed
	entityID := uuid.New().String()
	caseID := uuid.New().String()

	for name, data := range map[string]map[string]interface{}{
		"nil_data": nil,
		"missing_order_id": {
			"caseId":    caseID,
			"entity_id": entityID,
			"entityId":  entityID,
		},
		"blank_order_id":   {"orderId": "   "},
		"empty_order_id":   {"orderId": ""},
		"non_string_order": {"orderId": uuid.MustParse(entityID)},
	} {
		t.Run(name, func(t *testing.T) {
			recipientID := uuid.New()
			info := notificationInfo{
				recipientID: recipientID,
				actor:       notificationentity.SystemActor(),
				notifyType:  resolutionType,
				data:        data,
			}
			payload := buildPushNotificationMap(info, uuid.New(), recipientID)

			if _, ok := payload["orderId"]; ok {
				t.Fatalf("push must not synthesize orderId from entity/case data: %v", payload["orderId"])
			}
			if _, ok := payload["entity_id"]; ok {
				t.Fatalf("push must never carry entity_id")
			}
			if _, ok := payload["entityId"]; ok {
				t.Fatalf("push must never carry entityId")
			}
		})
	}
}
