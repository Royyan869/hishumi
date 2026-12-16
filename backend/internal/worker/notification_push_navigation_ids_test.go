package worker

import (
	"testing"

	"github.com/google/uuid"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
)

// N2-B: the FCM push allowlist carries the minimum canonical navigation
// identifier per family (O-3). REST inbox rows keep the full data map; push
// taps must resolve to the same destination when they carry the same key.

// orderPushTypes is the exact active order.* wire catalog handled by
// handleOrder{Created,Paid,Shipped,Completed,Cancelled,Expired,Refunded,
// PartiallyRefunded} plus governance order lifecycle notifications.
func orderPushTypes() []notificationentity.NotificationType {
	return []notificationentity.NotificationType{
		"order.created",
		"order.created.buyer",
		"order.paid",
		"order.paid.buyer",
		"order.shipped",
		"order.completed",
		"order.cancelled",
		"order.cancelled_timeout",
		"order.expired",
		"order.refunded",
		"order.partially_refunded",
		"order.confirmation_extended",
		"order.overdue_reminder.seller",
		"order.overdue_reminder.buyer",
		"refund.opened",
		"refund.approved",
		"refund.rejected",
	}
}

func TestBuildPushNotificationMap_OrderRefundCarryOrderID(t *testing.T) {
	orderID := uuid.New().String()

	for _, notifyType := range orderPushTypes() {
		t.Run(string(notifyType), func(t *testing.T) {
			recipientID := uuid.New()
			actorID := uuid.New()
			info := notificationInfo{
				recipientID: recipientID,
				actor:       notificationentity.UserActor(actorID),
				notifyType:  notifyType,
				data: map[string]interface{}{
					"orderId": orderID,
					"tier":    "t1",
					"reason":  "timeout",
				},
			}
			payload := buildPushNotificationMap(info, uuid.New(), recipientID)

			if payload["orderId"] != orderID {
				t.Fatalf("%s push orderId = %v, want %s", notifyType, payload["orderId"], orderID)
			}
			if payload["type"] != string(notifyType) {
				t.Fatalf("push type = %v, want %s", payload["type"], notifyType)
			}
			// Only orderId may be copied from navigation data.
			for _, forbidden := range []string{
				"tier", "reason", "daysLate", "entity_id", "entityId",
				"order_id", "caseId", "refundId",
			} {
				if _, ok := payload[forbidden]; ok {
					t.Fatalf("%s push must not carry %s", notifyType, forbidden)
				}
			}
		})
	}
}

func TestBuildPushNotificationMap_OrderIDTrimmedAndRequired(t *testing.T) {
	for name, data := range map[string]map[string]interface{}{
		"nil_data":         nil,
		"missing_order_id": {"reason": "timeout"},
		"blank_order_id":   {"orderId": "   "},
		"empty_order_id":   {"orderId": ""},
		"non_string_order": {"orderId": 12345},
	} {
		t.Run(name, func(t *testing.T) {
			recipientID := uuid.New()
			info := notificationInfo{
				recipientID: recipientID,
				actor:       notificationentity.SystemActor(),
				notifyType:  "order.created",
				data:        data,
			}
			payload := buildPushNotificationMap(info, uuid.New(), recipientID)

			if _, ok := payload["orderId"]; ok {
				t.Fatalf("order push must not synthesize orderId: %v", payload["orderId"])
			}
			if _, ok := payload["entity_id"]; ok {
				t.Fatalf("order push must never carry entity_id")
			}
		})
	}

	t.Run("whitespace_is_trimmed", func(t *testing.T) {
		recipientID := uuid.New()
		info := notificationInfo{
			recipientID: recipientID,
			actor:       notificationentity.SystemActor(),
			notifyType:  "order.paid",
			data:        map[string]interface{}{"orderId": "  order-1  "},
		}
		payload := buildPushNotificationMap(info, uuid.New(), recipientID)
		if payload["orderId"] != "order-1" {
			t.Fatalf("order push orderId = %v, want trimmed order-1", payload["orderId"])
		}
	})
}

func TestBuildPushNotificationMap_ChatMessageCarriesChatID(t *testing.T) {
	chatID := uuid.New().String()

	t.Run("valid", func(t *testing.T) {
		recipientID := uuid.New()
		info := notificationInfo{
			recipientID: recipientID,
			actor:       notificationentity.UserActor(uuid.New()),
			notifyType:  "chat_message",
			data: map[string]interface{}{
				"chatId":    chatID,
				"messageId": uuid.New().String(),
			},
		}
		payload := buildPushNotificationMap(info, uuid.New(), recipientID)

		if payload["chatId"] != chatID {
			t.Fatalf("chat push chatId = %v, want %s", payload["chatId"], chatID)
		}
		for _, forbidden := range []string{"messageId", "chatRoomId", "entity_id"} {
			if _, ok := payload[forbidden]; ok {
				t.Fatalf("chat push must not carry %s", forbidden)
			}
		}
	})

	for name, data := range map[string]map[string]interface{}{
		"nil_data":       nil,
		"missing":        {"messageId": "m-1"},
		"blank":          {"chatId": "  "},
		"non_string":     {"chatId": 42},
		"wrong_key_only": {"chatRoomId": chatID},
	} {
		t.Run(name, func(t *testing.T) {
			recipientID := uuid.New()
			info := notificationInfo{
				recipientID: recipientID,
				actor:       notificationentity.UserActor(uuid.New()),
				notifyType:  "chat_message",
				data:        data,
			}
			payload := buildPushNotificationMap(info, uuid.New(), recipientID)
			if _, ok := payload["chatId"]; ok {
				t.Fatalf("chat push must not synthesize chatId: %v", payload["chatId"])
			}
		})
	}
}

func negotiationPushTypes() []notificationentity.NotificationType {
	return []notificationentity.NotificationType{
		"negotiation.started",
		"negotiation.message_sent",
		"negotiation.accepted",
		"negotiation.expired",
		"negotiation.cancelled",
	}
}

func TestBuildPushNotificationMap_NegotiationCarriesChatRoomID(t *testing.T) {
	chatRoomID := uuid.New().String()

	for _, notifyType := range negotiationPushTypes() {
		t.Run(string(notifyType), func(t *testing.T) {
			recipientID := uuid.New()
			info := notificationInfo{
				recipientID: recipientID,
				actor:       notificationentity.UserActor(uuid.New()),
				notifyType:  notifyType,
				data: map[string]interface{}{
					"sessionId":  uuid.New().String(),
					"chatRoomId": chatRoomID,
				},
			}
			payload := buildPushNotificationMap(info, uuid.New(), recipientID)

			if payload["chatRoomId"] != chatRoomID {
				t.Fatalf("%s push chatRoomId = %v, want %s", notifyType, payload["chatRoomId"], chatRoomID)
			}
			for _, forbidden := range []string{"sessionId", "chatId", "entity_id"} {
				if _, ok := payload[forbidden]; ok {
					t.Fatalf("%s push must not carry %s", notifyType, forbidden)
				}
			}
		})
	}

	// The worker persists an empty chatRoomId when the room cannot be
	// enriched; it must never reach the push payload.
	t.Run("empty_chat_room_id_skipped", func(t *testing.T) {
		recipientID := uuid.New()
		info := notificationInfo{
			recipientID: recipientID,
			actor:       notificationentity.UserActor(uuid.New()),
			notifyType:  "negotiation.message_sent",
			data:        map[string]interface{}{"sessionId": "s-1", "chatRoomId": ""},
		}
		payload := buildPushNotificationMap(info, uuid.New(), recipientID)
		if _, ok := payload["chatRoomId"]; ok {
			t.Fatalf("negotiation push must skip empty chatRoomId: %v", payload["chatRoomId"])
		}
	})
}

func auctionPushTypes() []notificationentity.NotificationType {
	return []notificationentity.NotificationType{
		"auction.bid.placed",
		"auction.bid.outbid",
		"auction.waiting_settlement",
		"auction.seller_has_winner",
		"auction.ended_no_winner",
		"auction.bnr_seller",
		"auction.bnr_winner",
		"auction.settlement_failed.seller_default",
		"auction.settlement_failed.buyer",
		"auction.settlement_failed.relistable",
	}
}

func TestBuildPushNotificationMap_AuctionCarriesAuctionID(t *testing.T) {
	auctionID := uuid.New().String()

	for _, notifyType := range auctionPushTypes() {
		t.Run(string(notifyType), func(t *testing.T) {
			recipientID := uuid.New()
			info := notificationInfo{
				recipientID: recipientID,
				actor:       notificationentity.UserActor(uuid.New()),
				notifyType:  notifyType,
				data: map[string]interface{}{
					"auctionId": auctionID,
					"bidId":     uuid.New().String(),
				},
			}
			payload := buildPushNotificationMap(info, uuid.New(), recipientID)

			if payload["auctionId"] != auctionID {
				t.Fatalf("%s push auctionId = %v, want %s", notifyType, payload["auctionId"], auctionID)
			}
			for _, forbidden := range []string{
				"bidId", "amount", "entity_id", "auction_id",
			} {
				if _, ok := payload[forbidden]; ok {
					t.Fatalf("%s push must not carry %s", notifyType, forbidden)
				}
			}
		})
	}

	t.Run("blank_auction_id_skipped", func(t *testing.T) {
		recipientID := uuid.New()
		info := notificationInfo{
			recipientID: recipientID,
			actor:       notificationentity.SystemActor(),
			notifyType:  "auction.ended_no_winner",
			data:        map[string]interface{}{"auctionId": "  "},
		}
		payload := buildPushNotificationMap(info, uuid.New(), recipientID)
		if _, ok := payload["auctionId"]; ok {
			t.Fatalf("auction push must skip blank auctionId: %v", payload["auctionId"])
		}
	})
}
