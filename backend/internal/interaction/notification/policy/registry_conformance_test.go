package policy

import (
	"strings"
	"testing"

	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
)

// B2: the registry is the single catalog; policy must classify every
// registered wire. CommerceCritical gates delivery to blocked/suspended
// users, so misclassification is a delivery-correctness bug, not style.

func TestPolicyRegistry_EveryWireHasExplicitCategory(t *testing.T) {
	for _, nt := range notificationentity.AllNotificationTypes() {
		wire := string(nt)
		var want notificationentity.NotificationType
		_ = want
		cat := GetCategory(nt)
		if cat != CommerceCritical && cat != Moderation && cat != Social {
			t.Errorf("wire %q has unexpected category %q", wire, cat)
		}
	}
}

func TestPolicyRegistry_CommerceCriticalFamilies(t *testing.T) {
	mustBeCritical := []notificationentity.NotificationType{
		notificationentity.TypeMoneyRefundFailed,
		notificationentity.TypeRefundOpened,
		notificationentity.TypeRefundApproved,
		notificationentity.TypeRefundRejected,
		notificationentity.TypeWithdrawalRequested,
		notificationentity.TypeWithdrawalApproved,
		notificationentity.TypeWithdrawalRejected,
		notificationentity.TypeWithdrawalCompleted,
		notificationentity.TypeWithdrawalFailed,
	}
	for _, nt := range notificationentity.AllNotificationTypes() {
		wire := string(nt)
		switch {
		case strings.HasPrefix(wire, "order."),
			strings.HasPrefix(wire, "resolution."),
			strings.HasPrefix(wire, "negotiation."),
			strings.HasPrefix(wire, "promotion.campaign."),
			strings.HasPrefix(wire, "seller.verification."),
			strings.HasPrefix(wire, "seller.subscription."),
			strings.HasPrefix(wire, "seller.tier."),
			strings.HasPrefix(wire, "verification."),
			strings.HasPrefix(wire, "support.ticket."),
			// auction.response is intentionally Social (seller-response
			// parity), every other auction.* wire is CommerceCritical.
			(strings.HasPrefix(wire, "auction.") && wire != "auction.response"):
			mustBeCritical = append(mustBeCritical, nt)
		}
	}
	seen := map[notificationentity.NotificationType]bool{}
	for _, nt := range mustBeCritical {
		if seen[nt] {
			continue
		}
		seen[nt] = true
		if got := GetCategory(nt); got != CommerceCritical {
			t.Errorf("GetCategory(%q) = %q, want CommerceCritical", string(nt), got)
		}
		if !RequiresPushByType(nt) {
			t.Errorf("RequiresPushByType(%q) = false, want true", string(nt))
		}
	}
}

func TestPolicyRegistry_ModerationFamily(t *testing.T) {
	for _, nt := range notificationentity.AllNotificationTypes() {
		if !strings.HasPrefix(string(nt), "moderation.") {
			continue
		}
		if got := GetCategory(nt); got != Moderation {
			t.Errorf("GetCategory(%q) = %q, want Moderation", string(nt), got)
		}
	}
}

func TestPolicyRegistry_SocialFamily(t *testing.T) {
	social := map[notificationentity.NotificationType]bool{
		notificationentity.TypeUserFollowed:     true,
		notificationentity.TypePostLiked:        true,
		notificationentity.TypeComment:          true,
		notificationentity.TypeCommentReply:     true,
		notificationentity.TypeCommentMentioned: true,
		notificationentity.TypeChatMessage:      true,
		notificationentity.TypeSellerResponse:   true,
		notificationentity.TypeAuctionResponse:  true,
		notificationentity.TypePostMentioned:    true,
		notificationentity.TypePostTagged:       true,
	}
	for _, nt := range notificationentity.AllNotificationTypes() {
		if !social[nt] {
			continue
		}
		if got := GetCategory(nt); got != Social {
			t.Errorf("GetCategory(%q) = %q, want Social", string(nt), got)
		}
		if RequiresPushByType(nt) && nt != notificationentity.TypeChatMessage {
			t.Errorf("RequiresPushByType(%q) = true, want false (in-app only)", string(nt))
		}
	}
}
