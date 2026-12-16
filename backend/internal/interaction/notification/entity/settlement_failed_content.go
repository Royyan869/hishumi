package entity

import "time"

// wibZone is the canonical display timezone for Indonesian user-facing copy.
// Notification payloads carry RFC3339 instants; the deadline is rendered in
// WIB so the recipient sees a stable local time.
var wibZone = time.FixedZone("WIB", 7*60*60)

// IsSettlementFailedType reports whether the notification type belongs to the
// existing auction.settlement_failed family.
func IsSettlementFailedType(t NotificationType) bool {
	switch t {
	case TypeAuctionSettlementFailedSellerDefault,
		TypeAuctionSettlementFailedBuyer,
		TypeAuctionSettlementFailedRelistable:
		return true
	}
	return false
}

// SettlementFailedContent is the ONE user-facing copy authority for the
// auction.settlement_failed family, shared by the push formatter and the
// in-app notification list.
//
// FACTS ONLY:
//   - The reason is derived from the canonical violation taxonomy carried by
//     the event; it is never invented.
//   - The end date is included only when the event carries a parseable
//     restricted_until value.
//   - The seller's relistable notification never receives the buyer's
//     restriction details (another user's data).
func SettlementFailedContent(t NotificationType, violationType, restrictedUntil string) (title, body string) {
	until := formatRestrictionUntil(restrictedUntil)

	switch t {
	case TypeAuctionSettlementFailedSellerDefault:
		title = "Aktivitas Commerce Dibatasi"
		body = "Anda dikenai pembatasan aktivitas commerce karena tidak memberikan estimasi biaya pengiriman yang diminta sebelum batas waktu penyelesaian."
		if until != "" {
			body += " Pembatasan berlaku sampai " + until + "."
		}
		body += " Selama pembatasan aktif, Anda tidak dapat membuat lelang, memasang produk, atau melakukan checkout. Lelang terkait telah dijadwalkan ulang."
		return title, body

	case TypeAuctionSettlementFailedBuyer:
		title = "Aktivitas Commerce Dibatasi"
		switch violationType {
		case "buyer_bnr":
			body = "Anda dikenai pembatasan aktivitas commerce karena tidak menyelesaikan pembayaran setelah biaya pengiriman diselesaikan."
		case "buyer_shipping_timeout":
			body = "Anda dikenai pembatasan aktivitas commerce karena tidak menyelesaikan checkout dalam batas waktu penyelesaian."
		default:
			body = "Anda dikenai pembatasan aktivitas commerce karena tidak menyelesaikan proses checkout dalam batas waktu penyelesaian."
		}
		if until != "" {
			body += " Pembatasan berlaku sampai " + until + "."
		}
		body += " Selama pembatasan aktif, Anda tidak dapat melakukan checkout atau memasang bid. Lelang terkait telah dijadwalkan ulang."
		return title, body

	case TypeAuctionSettlementFailedRelistable:
		return "Lelang Dijadwalkan Ulang", "Pemenang tidak menyelesaikan checkout dalam batas waktu, sehingga lelang Anda dijadwalkan ulang dan kembali tersedia di marketplace."

	default:
		return "Notification", "You have a new notification"
	}
}

// formatRestrictionUntil renders the canonical restriction deadline in WIB.
// An empty or malformed value yields no date at all — never a guessed one.
func formatRestrictionUntil(raw string) string {
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return ""
	}
	return t.In(wibZone).Format("02/01/2006 15:04 WIB")
}
