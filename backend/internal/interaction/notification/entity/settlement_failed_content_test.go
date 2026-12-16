package entity

import (
	"strings"
	"testing"
)

func TestSettlementFailedContent_IncludesOnlyAvailableFacts(t *testing.T) {
	const untilRFC3339 = "2026-11-07T07:00:00Z"
	const untilWIB = "07/11/2026 14:00 WIB"

	t.Run("seller default includes reason and deadline", func(t *testing.T) {
		title, body := SettlementFailedContent(TypeAuctionSettlementFailedSellerDefault, "seller_shipping_default", untilRFC3339)

		if title != "Aktivitas Commerce Dibatasi" {
			t.Fatalf("title = %q", title)
		}
		if !strings.Contains(body, "estimasi biaya pengiriman") {
			t.Errorf("body must state the seller reason: %q", body)
		}
		if !strings.Contains(body, "Pembatasan berlaku sampai "+untilWIB+".") {
			t.Errorf("body must state the deadline: %q", body)
		}
		if !strings.Contains(body, "Lelang terkait telah dijadwalkan ulang.") {
			t.Errorf("body must state the reschedule: %q", body)
		}
	})

	t.Run("seller default omits deadline when data is absent", func(t *testing.T) {
		_, body := SettlementFailedContent(TypeAuctionSettlementFailedSellerDefault, "seller_shipping_default", "")
		if strings.Contains(body, "Pembatasan berlaku sampai") {
			t.Errorf("body must not invent a deadline: %q", body)
		}
	})

	t.Run("buyer shipping timeout includes reason and deadline", func(t *testing.T) {
		title, body := SettlementFailedContent(TypeAuctionSettlementFailedBuyer, "buyer_shipping_timeout", untilRFC3339)

		if title != "Aktivitas Commerce Dibatasi" {
			t.Fatalf("title = %q", title)
		}
		if !strings.Contains(body, "tidak menyelesaikan checkout dalam batas waktu penyelesaian") {
			t.Errorf("body must state the buyer shipping reason: %q", body)
		}
		if !strings.Contains(body, untilWIB) {
			t.Errorf("body must state the deadline: %q", body)
		}
	})

	t.Run("buyer bnr uses the payment reason", func(t *testing.T) {
		_, body := SettlementFailedContent(TypeAuctionSettlementFailedBuyer, "buyer_bnr", untilRFC3339)
		if !strings.Contains(body, "tidak menyelesaikan pembayaran setelah biaya pengiriman diselesaikan") {
			t.Errorf("body must state the buyer payment reason: %q", body)
		}
	})

	t.Run("invalid deadline is omitted, never guessed", func(t *testing.T) {
		_, body := SettlementFailedContent(TypeAuctionSettlementFailedBuyer, "buyer_shipping_timeout", "not-a-date")
		if strings.Contains(body, "Pembatasan berlaku sampai") {
			t.Errorf("body must not invent a deadline: %q", body)
		}
	})

	t.Run("relistable never carries the buyer restriction deadline", func(t *testing.T) {
		title, body := SettlementFailedContent(TypeAuctionSettlementFailedRelistable, "buyer_shipping_timeout", untilRFC3339)
		if title != "Lelang Dijadwalkan Ulang" {
			t.Fatalf("title = %q", title)
		}
		if !strings.Contains(body, "dijadwalkan ulang") {
			t.Errorf("body must state the relist: %q", body)
		}
		if strings.Contains(body, "Pembatasan berlaku sampai") {
			t.Errorf("seller relist notification must not expose the buyer's restriction: %q", body)
		}
	})
}

func TestIsSettlementFailedType(t *testing.T) {
	for _, typ := range []NotificationType{
		TypeAuctionSettlementFailedSellerDefault,
		TypeAuctionSettlementFailedBuyer,
		TypeAuctionSettlementFailedRelistable,
	} {
		if !IsSettlementFailedType(typ) {
			t.Errorf("IsSettlementFailedType(%q) = false", typ)
		}
	}
	if IsSettlementFailedType(TypeOrderPaid) {
		t.Error("IsSettlementFailedType must not match unrelated types")
	}
}
