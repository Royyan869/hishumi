package http

import (
	"strings"
	"testing"

	notificationEntity "github.com/hishumi/backend/internal/interaction/notification/entity"
)

// Batch 6B.2: the canonical entity content authority renders the in-app
// list copy for the canonical promotion campaign events. Dynamic fields
// (funding deadline, rejection reason) come from the stored data map and
// must never be invented when absent.
func TestGetNotificationContent_PromotionCampaignIsConsistent(t *testing.T) {

	t.Run("submitted matches the push copy", func(t *testing.T) {
		title, body := notificationEntity.NotificationContent(notificationEntity.NotificationType("promotion.campaign.submitted"), map[string]interface{}{
			"promotionContractId": "contract-1",
			"kind":                "internal",
			"status":              "pending_review",
		}, notificationEntity.AudiencePersonal)

		if title != "Promosi Dikirim" {
			t.Errorf("title = %q", title)
		}
		if body != "Promosi Anda sedang ditinjau Admin." {
			t.Errorf("body = %q", body)
		}
	})

	t.Run("approved with payment states the deadline", func(t *testing.T) {
		title, body := notificationEntity.NotificationContent(notificationEntity.NotificationType("promotion.campaign.approved"), map[string]interface{}{
			"promotionContractId": "contract-1",
			"requiresPayment":     true,
			"amountDueRupiah":     20000,
			"fundingExpiresAt":    "2026-12-31T00:00:00Z",
		}, notificationEntity.AudiencePersonal)

		if title != "Promosi Disetujui" {
			t.Errorf("title = %q", title)
		}
		if !strings.Contains(body, "Selesaikan pembayaran sebelum") {
			t.Errorf("body must direct to payment: %q", body)
		}
		if !strings.Contains(body, "2026-12-31T00:00:00Z") {
			t.Errorf("body must state the stored deadline: %q", body)
		}
	})

	t.Run("approved with payment but no deadline invents nothing", func(t *testing.T) {
		_, body := notificationEntity.NotificationContent(notificationEntity.NotificationType("promotion.campaign.approved"), map[string]interface{}{
			"requiresPayment": true,
		}, notificationEntity.AudiencePersonal)

		if strings.Contains(body, "sebelum .") || strings.Contains(body, "sebelum  ") {
			t.Errorf("body must not invent a deadline: %q", body)
		}
		if !strings.Contains(body, "Selesaikan pembayaran") {
			t.Errorf("body must still direct to payment: %q", body)
		}
	})

	t.Run("approved without payment states activation", func(t *testing.T) {
		title, body := notificationEntity.NotificationContent(notificationEntity.NotificationType("promotion.campaign.approved"), map[string]interface{}{
			"promotionContractId": "contract-1",
			"activated":           true,
		}, notificationEntity.AudiencePersonal)

		if title != "Promosi Disetujui" {
			t.Errorf("title = %q", title)
		}
		if !strings.Contains(body, "sudah aktif") {
			t.Errorf("body must state activation: %q", body)
		}
	})

	t.Run("rejected carries the stored reason verbatim", func(t *testing.T) {
		title, body := notificationEntity.NotificationContent(notificationEntity.NotificationType("promotion.campaign.rejected"), map[string]interface{}{
			"promotionContractId": "contract-1",
			"reason":              "Konten tidak sesuai",
		}, notificationEntity.AudiencePersonal)

		if title != "Promosi Ditolak" {
			t.Errorf("title = %q", title)
		}
		if !strings.Contains(body, "Konten tidak sesuai") {
			t.Errorf("body must carry the stored reason: %q", body)
		}
	})

	t.Run("rejected without reason invents no cause", func(t *testing.T) {
		_, body := notificationEntity.NotificationContent(notificationEntity.NotificationType("promotion.campaign.rejected"), nil, notificationEntity.AudiencePersonal)

		if strings.Contains(body, "Alasan:") {
			t.Errorf("body must not invent a reason: %q", body)
		}
	})

	t.Run("funding_expired now has a producer and canonical copy", func(t *testing.T) {
		title, body := notificationEntity.NotificationContent(notificationEntity.NotificationType("promotion.campaign.funding_expired"), nil, notificationEntity.AudiencePersonal)
		if title != "Pembayaran Promosi Kedaluwarsa" {
			t.Errorf("unexpected title = %q", title)
		}
		if body != "Batas waktu pembayaran promosi telah berakhir." {
			t.Errorf("unexpected body = %q", body)
		}
	})
}
