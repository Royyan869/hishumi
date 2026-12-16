package http

import (
	"testing"

	notificationEntity "github.com/hishumi/backend/internal/interaction/notification/entity"
)

// Batch 6C: the canonical entity content authority renders the in-app list
// copy for the promotion campaign events. Copy is static — no dynamic
// fields are invented.
func TestGetNotificationContent_Promotion6CIsConsistent(t *testing.T) {

	cases := []struct {
		notifyType notificationEntity.NotificationType
		title      string
		body       string
	}{
		{"promotion.campaign.activated", "Promosi Aktif", "Promosi Anda sudah aktif dan mulai berjalan."},
		{"promotion.campaign.funding_expired", "Pembayaran Promosi Kedaluwarsa", "Batas waktu pembayaran promosi telah berakhir."},
		{"promotion.campaign.admin_stopped", "Promosi Dihentikan", "Promosi Anda dihentikan oleh Admin."},
		{"promotion.campaign.completed", "Promosi Selesai", "Promosi Anda telah selesai sesuai jadwal."},
		{"promotion.campaign.auto_paused", "Promosi Dijeda", "Promosi Anda dijeda sementara karena materi promosi tidak valid."},
	}

	for _, tc := range cases {
		title, body := notificationEntity.NotificationContent(tc.notifyType, map[string]interface{}{
			"promotionContractId": "contract-1",
			"kind":                "internal",
			"status":              "active",
		}, notificationEntity.AudiencePersonal)
		if title != tc.title {
			t.Errorf("type %s: title = %q, want %q", tc.notifyType, title, tc.title)
		}
		if body != tc.body {
			t.Errorf("type %s: body = %q, want %q", tc.notifyType, body, tc.body)
		}
	}
}
