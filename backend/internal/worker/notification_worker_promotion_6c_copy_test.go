package worker

import (
	"testing"

	"github.com/stretchr/testify/require"

	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
)

// Batch 6C: the canonical entity content authority is the in-app/push
// shared authority for every promotion.campaign.* event. New events must
// carry the canonical Indonesian copy; the three existing review events
// must not drift.

func TestPromotion6C_PushCopyIsConsistent(t *testing.T) {

	cases := []struct {
		notifyType notificationentity.NotificationType
		data       map[string]interface{}
		title      string
		bodySub    string
	}{
		{notificationentity.TypePromotionCampaignSubmitted, nil, "Promosi Dikirim", "ditinjau Admin"},
		{notificationentity.TypePromotionCampaignApproved, map[string]interface{}{"requiresPayment": true, "fundingExpiresAt": "2026-12-31T00:00:00Z"}, "Promosi Disetujui", "Selesaikan pembayaran sebelum"},
		{notificationentity.TypePromotionCampaignApproved, map[string]interface{}{"activated": true}, "Promosi Disetujui", "sudah aktif"},
		{notificationentity.TypePromotionCampaignRejected, map[string]interface{}{"reason": "Konten tidak sesuai"}, "Promosi Ditolak", "Konten tidak sesuai"},
		{notificationentity.TypePromotionCampaignActivated, nil, "Promosi Aktif", "sudah aktif dan mulai berjalan"},
		{notificationentity.TypePromotionCampaignFundingExpired, nil, "Pembayaran Promosi Kedaluwarsa", "Batas waktu pembayaran"},
		{notificationentity.TypePromotionCampaignAdminStopped, nil, "Promosi Dihentikan", "dihentikan oleh Admin"},
		{notificationentity.TypePromotionCampaignCompleted, nil, "Promosi Selesai", "selesai sesuai jadwal"},
		{notificationentity.TypePromotionCampaignAutoPaused, nil, "Promosi Dijeda", "dijeda sementara"},
	}

	for _, tc := range cases {
		title, body := notificationentity.NotificationContent(tc.notifyType, tc.data, notificationentity.AudiencePersonal)
		require.Equal(t, tc.title, title, "type %s", tc.notifyType)
		require.Contains(t, body, tc.bodySub, "type %s", tc.notifyType)
	}
}
