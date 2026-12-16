package http

import (
	"strings"
	"testing"

	notificationEntity "github.com/hishumi/backend/internal/interaction/notification/entity"
)

func TestGetNotificationContent_SettlementFailedIsInformative(t *testing.T) {
	const restrictedUntil = "2026-11-07T07:00:00Z"

	t.Run("seller default includes reason and deadline", func(t *testing.T) {
		title, body := notificationEntity.NotificationContent(notificationEntity.TypeAuctionSettlementFailedSellerDefault, map[string]interface{}{
			"violationType":   "seller_shipping_default",
			"restrictedUntil": restrictedUntil,
		}, notificationEntity.AudiencePersonal)

		if title != "Aktivitas Commerce Dibatasi" {
			t.Errorf("title = %q", title)
		}
		if !strings.Contains(body, "estimasi biaya pengiriman") {
			t.Errorf("body must state the reason: %q", body)
		}
		if !strings.Contains(body, "07/11/2026 14:00 WIB") {
			t.Errorf("body must state the deadline: %q", body)
		}
	})

	t.Run("buyer includes reason and deadline", func(t *testing.T) {
		_, body := notificationEntity.NotificationContent(notificationEntity.TypeAuctionSettlementFailedBuyer, map[string]interface{}{
			"violationType":   "buyer_shipping_timeout",
			"restrictedUntil": restrictedUntil,
		}, notificationEntity.AudiencePersonal)

		if !strings.Contains(body, "checkout dalam batas waktu") {
			t.Errorf("body must state the reason: %q", body)
		}
		if !strings.Contains(body, "07/11/2026 14:00 WIB") {
			t.Errorf("body must state the deadline: %q", body)
		}
	})

	t.Run("missing deadline is omitted", func(t *testing.T) {
		_, body := notificationEntity.NotificationContent(notificationEntity.TypeAuctionSettlementFailedBuyer, map[string]interface{}{
			"violationType": "buyer_shipping_timeout",
		}, notificationEntity.AudiencePersonal)
		if strings.Contains(body, "Pembatasan berlaku sampai") {
			t.Errorf("body must not invent a deadline: %q", body)
		}
	})

	t.Run("relistable is informative and exposes no restriction", func(t *testing.T) {
		title, body := notificationEntity.NotificationContent(notificationEntity.TypeAuctionSettlementFailedRelistable, map[string]interface{}{
			"auctionId":       "auction-id",
			"violationType":   "buyer_shipping_timeout",
			"restrictedUntil": restrictedUntil,
		}, notificationEntity.AudiencePersonal)

		if title != "Lelang Dijadwalkan Ulang" {
			t.Errorf("title = %q", title)
		}
		if !strings.Contains(body, "dijadwalkan ulang") {
			t.Errorf("body must state the relist: %q", body)
		}
		if strings.Contains(body, "Pembatasan berlaku sampai") {
			t.Errorf("seller relist copy must not expose a restriction: %q", body)
		}
	})

	t.Run("unrelated unknown type keeps the generic fallback", func(t *testing.T) {
		title, body := notificationEntity.NotificationContent("unknown.event", nil, notificationEntity.AudiencePersonal)
		if title != "Notification" || body != "You have a new notification" {
			t.Errorf("unexpected fallback = (%q, %q)", title, body)
		}
	})
}
