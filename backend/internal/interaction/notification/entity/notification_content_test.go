package entity

import (
	"strings"
	"testing"
)

// B1: the canonical content authority serves every active wire with
// determined copy. Worker push and inbox list render from this one function,
// so these expectations pin both surfaces at once.

func TestNotificationContent_EveryActiveWireIsDetermined(t *testing.T) {
	wires := []NotificationType{
		// Social.
		"user.followed", "post.liked", "comment", "comment_reply",
		"seller.response", "auction.response", "post.mentioned",
		"comment.mentioned", "post.tagged", "chat_message",
		// Order lifecycle.
		"order.created", "order.paid", "order.created.buyer", "order.paid.buyer",
		"order.shipped", "order.completed", "order.cancelled", "order.expired",
		"order.refunded", "order.partially_refunded", "order.confirmation_extended",
		"order.cancelled_timeout",
		// Refund lifecycle.
		"refund.opened", "refund.approved", "refund.rejected",
		// Resolution lifecycle.
		"resolution.opened", "resolution.seller_accepted", "resolution.seller_rejected",
		"resolution.admin_review", "resolution.admin_decided.refund", "resolution.settled",
		"resolution.settlement_pending", "resolution.settlement_failed",
		// Money failure (admin-only operational notification).
		"money.refund_failed",
		// Support lifecycle.
		"support.ticket.created", "support.ticket.user_responded", "support.ticket.resolved",
		"support.ticket.closed", "support.ticket_waiting_user",
		// Withdrawal lifecycle.
		"withdrawal.requested", "withdrawal.approved", "withdrawal.rejected",
		"withdrawal.completed", "withdrawal.failed",
		// Negotiation lifecycle.
		"negotiation.started", "negotiation.message_sent", "negotiation.accepted",
		"negotiation.expired", "negotiation.cancelled",
		// Seller tier.
		"seller.tier.upgraded", "seller.tier.downgraded",
		// Moderation user-facing lifecycle.
		"moderation.post.removed", "moderation.comment.removed",
		"moderation.post.restored", "moderation.comment.restored",
		"moderation.for_sale.removed", "moderation.for_sale.restored",
		"moderation.auction.removed", "moderation.auction.restored",
		"moderation.user.suspended", "moderation.user.restored",
		"moderation.warning.issued",
		// Moderation admin-work.
		"moderation.report.submitted", "moderation.appeal.submitted",
		// Auction lifecycle.
		"auction.bid.placed", "auction.bid.outbid", "auction.waiting_settlement",
		"auction.seller_has_winner", "auction.ended_no_winner",
		// Seller verification lifecycle.
		"seller.verification.submitted", "seller.verification.approved",
		"seller.verification.rejected", "seller.verification.needs_resubmission",
		"seller.verification.suspended", "seller.verification.revoked",
		"seller.verification.under_investigation", "seller.verification.restored",
		// Seller subscription lifecycle.
		"seller.subscription.expiring", "seller.subscription.expired",
		// Promotion campaign lifecycle.
		"promotion.campaign.submitted", "promotion.campaign.approved",
		"promotion.campaign.rejected", "promotion.campaign.activated",
		"promotion.campaign.funding_expired", "promotion.campaign.admin_stopped",
		"promotion.campaign.completed", "promotion.campaign.auto_paused",
	}

	for _, wire := range wires {
		t.Run(string(wire), func(t *testing.T) {
			for _, audience := range []Audience{AudiencePersonal, AudienceAdminWork, AudienceAdminAlert} {
				title, body := NotificationContent(wire, nil, audience)
				if title == "" || body == "" {
					t.Fatalf("(%q, %q) has empty content", wire, audience)
				}
				if title == "Notification" || body == "You have a new notification" {
					t.Fatalf("(%q, %q) falls back to generic copy", wire, audience)
				}
			}
		})
	}
}

func TestNotificationContent_AudienceBranches(t *testing.T) {
	cases := []struct {
		wire          NotificationType
		personalTitle string
		personalBody  string
		adminTitle    string
		adminBody     string
	}{
		{
			"resolution.seller_rejected",
			"Refund Ditolak Penjual", "Penjual menolak pengembalian dana. Kasus Anda telah diteruskan ke Admin Review.",
			"Kasus Refund Perlu Ditinjau", "Penjual menolak pengembalian dana. Kasus menunggu keputusan Admin.",
		},
		{
			"resolution.admin_review",
			"Kasus Diteruskan ke Admin", "Kasus pengembalian dana telah diteruskan ke Admin Review.",
			"Kasus Resolution Perlu Ditinjau", "Kasus menunggu keputusan Admin.",
		},
		{
			"withdrawal.requested",
			"Permintaan Penarikan Dibuat", "Permintaan penarikan dana Anda telah dibuat",
			"Permintaan Penarikan Baru", "Permintaan penarikan dana baru membutuhkan peninjauan admin",
		},
		{
			"seller.verification.submitted",
			"Verifikasi Diterima", "Pengajuan verifikasi Anda telah diterima dan akan ditinjau admin.",
			"Pengajuan Verifikasi Baru", "Pengajuan verifikasi penjual baru membutuhkan peninjauan admin",
		},
	}

	for _, tc := range cases {
		t.Run(string(tc.wire), func(t *testing.T) {
			title, body := NotificationContent(tc.wire, nil, AudiencePersonal)
			if title != tc.personalTitle || body != tc.personalBody {
				t.Errorf("personal = (%q, %q), want (%q, %q)", title, body, tc.personalTitle, tc.personalBody)
			}
			title, body = NotificationContent(tc.wire, nil, AudienceAdminWork)
			if title != tc.adminTitle || body != tc.adminBody {
				t.Errorf("admin_work = (%q, %q), want (%q, %q)", title, body, tc.adminTitle, tc.adminBody)
			}
			// Admin-alert audience never changes content; only personal vs
			// admin_work branch.
			alertTitle, alertBody := NotificationContent(tc.wire, nil, AudienceAdminAlert)
			if alertTitle != tc.personalTitle || alertBody != tc.personalBody {
				t.Errorf("admin_alert = (%q, %q), want personal copy (%q, %q)", alertTitle, alertBody, tc.personalTitle, tc.personalBody)
			}
		})
	}
}

func TestNotificationContent_OrderCompletedIsCanonical(t *testing.T) {
	// B1 resolution of the worker-vs-handler drift: the worker copy is the
	// superset (goods received + payment forwarded) and is canonical for
	// every caller.
	for _, audience := range []Audience{AudiencePersonal, AudienceAdminWork, AudienceAdminAlert} {
		title, body := NotificationContent("order.completed", nil, audience)
		if title != "Pesanan Diterima & Selesai" {
			t.Errorf("title = %q", title)
		}
		if body != "Barang telah diterima, pembayaran diteruskan ke penjual" {
			t.Errorf("body = %q", body)
		}
	}
}

func TestNotificationContent_OverdueVariantsAreSpecific(t *testing.T) {
	cases := []struct {
		wire  NotificationType
		tier  string
		title string
		body  string
	}{
		{"order.overdue_reminder.seller", "tier1", "Pesanan Melewati Estimasi Siap Kirim", "Pesanan telah melewati estimasi waktu siap kirim. Mohon segera kirim pesanan atau update statusnya."},
		{"order.overdue_reminder.seller", "tier2", "Pesanan Terlambat Dikirim", "Pesanan sudah terlambat beberapa hari dari estimasi. Segera kirim pesanan untuk menjaga kepercayaan pembeli."},
		{"order.overdue_reminder.seller", "tier3", "Pesanan Sangat Terlambat - Segera Kirim", "Pesanan sudah sangat terlambat. Segera kirim pesanan atau hubungi pembeli untuk koordinasi."},
		{"order.overdue_reminder.seller", "unknown-tier", "Pesanan Terlambat", "Pesanan telah melewati estimasi siap kirim. Segera kirim pesanan."},
		{"order.overdue_reminder.seller", "", "Pesanan Terlambat", "Pesanan telah melewati estimasi siap kirim. Segera kirim pesanan."},
		{"order.overdue_reminder.buyer", "tier1", "Pesanan Sedang Disiapkan", "Penjual sedang menyiapkan pesanan Anda. Estimasi pengiriman mungkin sedikit terlambat."},
		{"order.overdue_reminder.buyer", "tier2", "Pesanan Sedang Disiapkan", "Mohon maaf, penjual memerlukan waktu lebih lama untuk menyiapkan pesanan Anda."},
		{"order.overdue_reminder.buyer", "tier3", "Update Pesanan", "Kami meminta maaf atas keterlambatan pesanan Anda. Kami sedang menghubungi penjual untuk update lebih lanjut."},
		{"order.overdue_reminder.buyer", "", "Update Pesanan", "Kami akan terus memantau status pesanan Anda."},
	}

	for _, tc := range cases {
		// daysLate is persisted by producers but never interpolated: the
		// tier alone determines the copy. Extra values ride along harmlessly.
		data := map[string]interface{}{"orderId": "order-1", "tier": tc.tier, "daysLate": 9}
		title, body := NotificationContent(tc.wire, data, AudiencePersonal)
		if title != tc.title || body != tc.body {
			t.Errorf("(%s, tier=%q) = (%q, %q), want (%q, %q)", tc.wire, tc.tier, title, body, tc.title, tc.body)
		}
		if title == "Notification" || body == "You have a new notification" {
			t.Errorf("(%s, tier=%q) falls back to generic copy", tc.wire, tc.tier)
		}
	}
}

func TestNotificationContent_UnknownAndMalformedAreDeterministic(t *testing.T) {
	for name, tc := range map[string]struct {
		wire     string
		data     map[string]interface{}
		audience Audience
	}{
		"unknown wire":                {"carrier.pigeon", nil, AudiencePersonal},
		"empty wire":                  {"", nil, AudiencePersonal},
		"unknown with data":           {"carrier.pigeon", map[string]interface{}{"orderId": "o-1"}, AudienceAdminWork},
		"known wire nil data":         {"order.created", nil, AudiencePersonal},
		"known wire empty data":       {"order.created", map[string]interface{}{}, AudiencePersonal},
		"known wire wrong data types": {"promotion.campaign.approved", map[string]interface{}{"requiresPayment": "yes", "fundingExpiresAt": 42}, AudiencePersonal},
		"malformed audience":          {"order.created", nil, Audience("sultan")},
	} {
		t.Run(name, func(t *testing.T) {
			// Must never panic and must always return non-empty strings.
			title, body := NotificationContent(NotificationType(tc.wire), tc.data, tc.audience)
			if title == "" || body == "" {
				t.Fatalf("empty content for (%q, %q)", tc.wire, tc.audience)
			}
			// Deterministic: same input twice, same output.
			title2, body2 := NotificationContent(NotificationType(tc.wire), tc.data, tc.audience)
			if title != title2 || body != body2 {
				t.Fatalf("non-deterministic content for (%q, %q)", tc.wire, tc.audience)
			}
		})
	}

	// Unknown wires keep the determined generic fallback.
	title, body := NotificationContent("carrier.pigeon", nil, AudiencePersonal)
	if title != "Notification" || body != "You have a new notification" {
		t.Fatalf("unknown fallback = (%q, %q)", title, body)
	}
}

func TestNotificationContent_PlaceholdersNeverBreak(t *testing.T) {
	// Promotion approved with payment but no deadline: static fallback, no
	// dangling "sebelum .".
	title, body := NotificationContent("promotion.campaign.approved",
		map[string]interface{}{"requiresPayment": true}, AudiencePersonal)
	if strings.Contains(body, "sebelum .") || strings.HasSuffix(strings.TrimSpace(body), "sebelum") {
		t.Fatalf("dangling deadline placeholder: %q", body)
	}
	if title != "Promosi Disetujui" {
		t.Fatalf("title = %q", title)
	}

	// Promotion rejected without reason: static fallback, no "Alasan: .".
	_, body = NotificationContent("promotion.campaign.rejected", nil, AudiencePersonal)
	if strings.Contains(body, "Alasan:") {
		t.Fatalf("invented reason placeholder: %q", body)
	}

	// Promotion rejected with reason: reason interpolated once, punctuated.
	_, body = NotificationContent("promotion.campaign.rejected",
		map[string]interface{}{"reason": "Konten tidak sesuai"}, AudiencePersonal)
	if !strings.Contains(body, "Alasan: Konten tidak sesuai.") {
		t.Fatalf("reason not interpolated: %q", body)
	}

	// Settlement deadline: malformed date yields no date fragment.
	_, body = NotificationContent("auction.settlement_failed.buyer",
		map[string]interface{}{"violationType": "buyer_shipping_timeout", "restrictedUntil": "not-a-date"},
		AudiencePersonal)
	if strings.Contains(body, "Pembatasan berlaku sampai") {
		t.Fatalf("malformed date invented: %q", body)
	}
}

func TestNotificationContent_SettlementFamilyDelegates(t *testing.T) {
	// The settlement family keeps its facts-only formatter behind the single
	// entry point; valid deadlines still render in WIB.
	title, body := NotificationContent("auction.settlement_failed.buyer",
		map[string]interface{}{"violationType": "buyer_shipping_timeout", "restrictedUntil": "2026-11-07T07:00:00Z"},
		AudiencePersonal)
	if title != "Aktivitas Commerce Dibatasi" {
		t.Fatalf("title = %q", title)
	}
	if !strings.Contains(body, "07/11/2026 14:00 WIB") {
		t.Fatalf("deadline missing: %q", body)
	}
}

func TestNotificationContent_VerificationLifecycle(t *testing.T) {
	cases := map[NotificationType]string{
		"seller.verification.approved":            "Verifikasi Disetujui",
		"seller.verification.rejected":            "Verifikasi Ditolak",
		"seller.verification.needs_resubmission":  "Perlu Pengiriman Ulang",
		"seller.verification.suspended":           "Verifikasi Ditangguhkan",
		"seller.verification.revoked":             "Verifikasi Dicabut",
		"seller.verification.under_investigation": "Verifikasi Dalam Investigasi",
		"seller.verification.restored":            "Verifikasi Dipulihkan",
		"withdrawal.approved":                     "Penarikan Disetujui",
		"withdrawal.rejected":                     "Penarikan Ditolak",
		"withdrawal.completed":                    "Penarikan Selesai",
		"withdrawal.failed":                       "Penarikan Gagal",
		"refund.approved":                         "Refund Disetujui Penjual",
		"refund.rejected":                         "Refund Ditolak Penjual",
		"support.ticket.resolved":                 "Tiket Support Terselesaikan",
		"support.ticket.closed":                   "Tiket Support Ditutup",
		"support.ticket_waiting_user":             "Tiket Support Menunggu Respon",
		"negotiation.started":                     "Tawaran Negosiasi Baru",
		"negotiation.message_sent":                "Tawaran Baru",
		"negotiation.accepted":                    "Tawaran Diterima",
		"negotiation.expired":                     "Negosiasi Kadaluarsa",
		"negotiation.cancelled":                   "Negosiasi Dibatalkan",
		"seller.tier.upgraded":                    "Tier Penjual Naik",
		"seller.tier.downgraded":                  "Tier Penjual Berubah",
	}
	for wire, wantTitle := range cases {
		title, body := NotificationContent(wire, nil, AudiencePersonal)
		if title != wantTitle {
			t.Errorf("%q title = %q, want %q", wire, title, wantTitle)
		}
		if strings.TrimSpace(body) == "" || body == "You have a new notification" {
			t.Errorf("%q has empty or generic body", wire)
		}
	}
}
