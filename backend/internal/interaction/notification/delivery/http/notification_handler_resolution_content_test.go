package http

import (
	"strings"
	"testing"

	notificationEntity "github.com/hishumi/backend/internal/interaction/notification/entity"
)

// T5A: Resolution notifications render informative backend copy in the
// in-app notification list, not the generic fallback. The canonical entity
// content authority serves both push and inbox from the same (type, data,
// audience) input.
func TestGetNotificationContent_ResolutionLifecycleIsInformative(t *testing.T) {

	cases := []notificationEntity.NotificationType{
		notificationEntity.TypeResolutionOpened,
		notificationEntity.TypeResolutionSellerAccepted,
		notificationEntity.TypeResolutionSellerRejected,
		notificationEntity.TypeResolutionAdminReview,
		notificationEntity.TypeResolutionAdminDecided,
		notificationEntity.TypeResolutionSettled,
		notificationEntity.TypeResolutionSettlementPending,
		notificationEntity.TypeResolutionSettlementFailed,
	}
	for _, notifyType := range cases {
		title, body := notificationEntity.NotificationContent(notifyType, nil, notificationEntity.AudiencePersonal)
		if title == "Notification" || body == "You have a new notification" {
			t.Errorf("%q uses the generic fallback copy", notifyType)
		}
		if strings.TrimSpace(title) == "" || strings.TrimSpace(body) == "" {
			t.Errorf("%q has empty content", notifyType)
		}
	}

	// Seller rejection / timeout must tell the buyer that the case moved to
	// Admin Review — never imply that the refund was already approved.
	for _, notifyType := range []notificationEntity.NotificationType{
		notificationEntity.TypeResolutionSellerRejected,
		notificationEntity.TypeResolutionAdminReview,
	} {
		_, body := notificationEntity.NotificationContent(notifyType, nil, notificationEntity.AudiencePersonal)
		if !strings.Contains(body, "Admin Review") {
			t.Errorf("%q body must explain Admin Review: %q", notifyType, body)
		}
		if strings.Contains(strings.ToLower(body), "disetujui") {
			t.Errorf("%q body must not imply approval: %q", notifyType, body)
		}
	}
}
