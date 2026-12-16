package entity

// NotificationContent is the ONE canonical content authority for every
// HiShumi notification.
//
// Signature: NotificationContent(type, data, audience) → (title, body).
//
//   - Deterministic and pure: no database, no HTTP, no FCM, no locale reads,
//     no side effects.
//   - The notification worker (push title/body, durable obligations) and the
//     HTTP handler (inbox list rendering) are both thin callers. There is no
//     worker-specific or REST-specific copy.
//   - `audience` is an input because admin_work rows render different copy
//     from personal rows for the same type. The audience column remains the
//     classification authority; this function only renders titles.
//   - `data` carries dynamic fields (tier, requiresPayment, fundingExpiresAt,
//     reason, violationType, restrictedUntil). Missing or malformed dynamic
//     fields fall back to static copy — values are never invented.
//   - `entity_id` is never read here: settlement rows may carry an attempt ID,
//     which is not an order, case, or auction identifier.
//   - Unknown types return the determined generic fallback. Types that
//     intentionally have no consumer never reach this function (they have no
//     handler), so the fallback only fires for genuinely unregistered wires.
//
// Locale: single-locale hardcoded copy (Indonesian for commerce-domain
// notifications, English for social/fallback), matching the pre-B1 behavior
// of both former generators. Recipient-locale rendering (L-01) is out of
// scope: when it lands, this function gains a locale parameter instead of
// re-splitting into per-path generators.
func NotificationContent(notifyType NotificationType, data map[string]interface{}, audience Audience) (title, body string) {
	// Auction settlement-failure / commerce-restriction notifications use the
	// shared copy authority (reason + optional deadline). Delegation keeps one
	// entry point; SettlementFailedContent remains the facts-only formatter.
	if IsSettlementFailedType(NotificationType(notifyType)) {
		violationType, _ := data["violationType"].(string)
		restrictedUntil, _ := data["restrictedUntil"].(string)
		return SettlementFailedContent(
			NotificationType(notifyType),
			violationType,
			restrictedUntil,
		)
	}

	switch notifyType {
	// Social graph.
	case TypeUserFollowed:
		return "New Follower", "Someone started following you"
	case TypePostLiked:
		return "New Like", "Someone liked your content"
	case TypeComment:
		return "New Comment", "Someone commented on your post"
	case TypeCommentReply:
		return "New Reply", "Someone replied to your comment"
	case TypeSellerResponse, TypeAuctionResponse:
		return "Seller Responded", "A seller responded to your request"
	case TypePostMentioned:
		return "Mentioned You", "Someone mentioned you in a post"
	case TypeCommentMentioned:
		return "Mentioned You", "Someone mentioned you in a comment"
	case TypePostTagged:
		return "Tagged You", "Someone tagged you in a post"
	case TypeChatMessage:
		return "New Message", "You received a new message"

	// Order lifecycle.
	case TypeOrderCreated:
		return "Order Baru", "Anda memiliki pesanan baru"
	case TypeOrderPaid:
		return "Siap Dikirim", "Pembayaran masuk, pesanan siap dikirim"
	case TypeOrderCreatedBuyer:
		return "Pesanan Berhasil Dibuat", "Pesanan Anda telah dibuat, silakan lanjutkan pembayaran"
	case TypeOrderPaidBuyer:
		return "Pembayaran Berhasil", "Pembayaran Anda telah diterima, pesanan sedang diproses"
	case TypeOrderShipped:
		return "Pesanan Dikirim", "Pesanan Anda sedang dalam perjalanan"
	case TypeOrderCompleted:
		// B1 canonical: the worker copy is the superset (goods received +
		// payment forwarded). The former REST copy ("Transaksi Selesai" /
		// "Pembayaran telah diteruskan ke penjual") is retired.
		return "Pesanan Diterima & Selesai", "Barang telah diterima, pembayaran diteruskan ke penjual"
	case TypeOrderCancelled:
		return "Pesanan Dibatalkan", "Pembeli membatalkan pesanan ini"
	case TypeOrderExpired:
		return "Pesanan Kadaluarsa", "Waktu pembayaran habis"
	case TypeOrderRefunded:
		return "Pengembalian Dana", "Dana akan dikembalikan ke metode pembayaran Anda"
	case TypeOrderPartiallyRefunded:
		return "Pengembalian Dana Sebagian", "Sebagian dana akan dikembalikan ke metode pembayaran Anda"
	case TypeOrderConfirmationExtended:
		return "Perpanjangan Konfirmasi", "Pembeli memperpanjang masa konfirmasi pesanan"
	case TypeOrderCancelledTimeout:
		return "Pesanan Dibatalkan (Timeout)", "Batas waktu pengiriman terlampaui, pesanan otomatis dibatalkan"

	// Refund lifecycle.
	case TypeRefundOpened:
		return "Pengajuan Refund", "Pembeli mengajukan refund pada pesanan ini"
	case TypeRefundApproved:
		return "Refund Disetujui Penjual", "Refund disetujui. Proses pengembalian dana sedang berjalan."
	case TypeRefundRejected:
		return "Refund Ditolak Penjual", "Anda dapat mengajukan sengketa ke admin."

	// Resolution case lifecycle — the single authority for order problems.
	// Audience branches are explicit: admin_work rows render the operator
	// triage copy, personal rows render the party-facing copy.
	case TypeResolutionOpened:
		return "Masalah Pesanan Baru", "Pembeli membuka masalah pada pesanan ini. Anda memiliki 24 jam untuk merespons."
	case TypeResolutionSellerAccepted:
		return "Refund Disetujui Penjual", "Penjual menyetujui pengembalian dana Anda. Proses pengembalian sedang berjalan."
	case TypeResolutionSellerRejected:
		if audience == AudienceAdminWork {
			return "Kasus Refund Perlu Ditinjau", "Penjual menolak pengembalian dana. Kasus menunggu keputusan Admin."
		}
		return "Refund Ditolak Penjual", "Penjual menolak pengembalian dana. Kasus Anda telah diteruskan ke Admin Review."
	case TypeResolutionAdminReview:
		if audience == AudienceAdminWork {
			return "Kasus Resolution Perlu Ditinjau", "Kasus menunggu keputusan Admin."
		}
		return "Kasus Diteruskan ke Admin", "Kasus pengembalian dana telah diteruskan ke Admin Review."
	case TypeResolutionAdminDecided:
		return "Keputusan Admin: Refund", "Admin memutuskan pengembalian dana untuk pesanan ini."
	case TypeResolutionSettled:
		return "Refund Berhasil", "Pengembalian dana telah berhasil diproses ke metode pembayaran Anda."
	case TypeResolutionSettlementPending:
		return "Refund Menunggu Konfirmasi", "Pengembalian dana belum terkonfirmasi oleh gateway. Tindakan admin diperlukan."
	case TypeResolutionSettlementFailed:
		return "Refund Gagal Diproses", "Pengembalian dana gagal diproses gateway. Tindakan admin diperlukan."

	// Money failure — admin-only operational notification.
	case TypeMoneyRefundFailed:
		return "Refund Gateway Gagal", "Pengembalian dana gagal diproses gateway. Tindakan admin diperlukan."

	// Order overdue reminders. The tier is read from the persisted data map
	// (producers store {"orderId","tier","daysLate"}), so inbox rendering and
	// push rendering agree. daysLate is accepted in data but never
	// interpolated: the tier already encodes severity and there is no
	// placeholder that needs it.
	case TypeOrderOverdueReminderSeller:
		switch stringOf(data, "tier") {
		case "tier1":
			return "Pesanan Melewati Estimasi Siap Kirim", "Pesanan telah melewati estimasi waktu siap kirim. Mohon segera kirim pesanan atau update statusnya."
		case "tier2":
			return "Pesanan Terlambat Dikirim", "Pesanan sudah terlambat beberapa hari dari estimasi. Segera kirim pesanan untuk menjaga kepercayaan pembeli."
		case "tier3":
			return "Pesanan Sangat Terlambat - Segera Kirim", "Pesanan sudah sangat terlambat. Segera kirim pesanan atau hubungi pembeli untuk koordinasi."
		default:
			return "Pesanan Terlambat", "Pesanan telah melewati estimasi siap kirim. Segera kirim pesanan."
		}
	case TypeOrderOverdueReminderBuyer:
		switch stringOf(data, "tier") {
		case "tier1":
			return "Pesanan Sedang Disiapkan", "Penjual sedang menyiapkan pesanan Anda. Estimasi pengiriman mungkin sedikit terlambat."
		case "tier2":
			return "Pesanan Sedang Disiapkan", "Mohon maaf, penjual memerlukan waktu lebih lama untuk menyiapkan pesanan Anda."
		case "tier3":
			return "Update Pesanan", "Kami meminta maaf atas keterlambatan pesanan Anda. Kami sedang menghubungi penjual untuk update lebih lanjut."
		default:
			return "Update Pesanan", "Kami akan terus memantau status pesanan Anda."
		}

	// Support tickets.
	case TypeSupportTicketCreated:
		return "Tiket Support Baru", "Pengguna membuat tiket support baru"
	case TypeSupportTicketUserResponded:
		return "User Membalas Tiket Support", "User telah membalas tiket support yang menunggu respons"
	case TypeSupportTicketResolved:
		return "Tiket Support Terselesaikan", "Tiket support Anda telah ditandai sebagai terselesaikan"
	case TypeSupportTicketClosed:
		return "Tiket Support Ditutup", "Tiket support Anda telah ditutup"
	case TypeSupportTicketWaitingUser:
		return "Tiket Support Menunggu Respon", "Admin menunggu respons Anda pada tiket support"

	// Withdrawal lifecycle. The admin_work branch renders the operator triage
	// copy; the personal copy is the seller-facing one.
	case TypeWithdrawalRequested:
		if audience == AudienceAdminWork {
			return "Permintaan Penarikan Baru", "Permintaan penarikan dana baru membutuhkan peninjauan admin"
		}
		return "Permintaan Penarikan Dibuat", "Permintaan penarikan dana Anda telah dibuat"
	case TypeWithdrawalApproved:
		return "Penarikan Disetujui", "Permintaan penarikan Anda telah disetujui dan sedang diproses"
	case TypeWithdrawalRejected:
		return "Penarikan Ditolak", "Permintaan penarikan Anda telah ditolak. Dana telah dikembalikan ke saldo Anda"
	case TypeWithdrawalCompleted:
		return "Penarikan Selesai", "Penarikan dana Anda telah selesai dan dana telah ditransfer"
	case TypeWithdrawalFailed:
		return "Penarikan Gagal", "Penarikan dana Anda gagal diproses. Dana telah dikembalikan ke saldo Anda"

	// Negotiation lifecycle.
	case TypeNegotiationStarted:
		return "Tawaran Negosiasi Baru", "Seorang pembeli ingin menawar produk Anda"
	case TypeNegotiationMessageSent:
		return "Tawaran Baru", "Ada tawaran baru pada negosiasi Anda"
	case TypeNegotiationAccepted:
		return "Tawaran Diterima", "Penjual telah menerima tawaran Anda. Silakan lanjutkan ke pembayaran."
	case TypeNegotiationExpired:
		return "Negosiasi Kadaluarsa", "Sesi negosiasi Anda telah kadaluarsa"
	case TypeNegotiationCancelled:
		return "Negosiasi Dibatalkan", "Sesi negosiasi telah dibatalkan"

	// Seller tier changes.
	case TypeSellerTierUpgraded:
		return "Tier Penjual Naik", "Tier penjual Anda telah meningkat"
	case TypeSellerTierDowngraded:
		return "Tier Penjual Berubah", "Tier penjual Anda telah berubah"

	// Moderation user-facing lifecycle. All rows are System-actor by design.
	case TypeModerationPostRemoved:
		return "Konten Dihapus", "Konten Anda telah dihapus karena melanggar kebijakan komunitas"
	case TypeModerationCommentRemoved:
		return "Komentar Dihapus", "Komentar Anda telah dihapus karena melanggar kebijakan komunitas"
	case TypeModerationPostRestored:
		return "Konten Dikembalikan", "Konten Anda telah dikembalikan setelah proses banding"
	case TypeModerationCommentRestored:
		return "Komentar Dikembalikan", "Komentar Anda telah dikembalikan setelah proses banding"
	case TypeModerationForSaleRemoved:
		return "For Sale Dihapus", "For Sale Anda telah dihapus karena melanggar kebijakan komunitas"
	case TypeModerationForSaleRestored:
		return "For Sale Dikembalikan", "Banding Anda diterima. Silakan buat For Sale baru jika diperlukan."
	case TypeModerationAuctionRemoved:
		return "Lelang Dihapus", "Lelang Anda telah dihapus karena melanggar kebijakan komunitas"
	case TypeModerationAuctionRestored:
		return "Banding Lelang Diterima", "Banding Anda diterima. Buat lelang baru untuk melanjutkan penjualan."
	case TypeModerationUserSuspended:
		return "Akun Ditangguhkan", "Akun Anda telah ditangguhkan karena melanggar kebijakan komunitas"
	case TypeModerationUserRestored:
		return "Akun Dipulihkan", "Akun Anda telah dipulihkan setelah proses banding"
	case TypeModerationWarningIssued:
		return "Peringatan Diterima", "Anda menerima peringatan karena melanggar kebijakan komunitas"

	// Moderation admin-work (Phase 2B metadata minimum).
	case TypeModerationReportSubmitted:
		return "Laporan Moderasi Baru", "Laporan baru membutuhkan peninjauan admin"
	case TypeModerationAppealSubmitted:
		return "Banding Baru", "Pengajuan banding baru membutuhkan peninjauan admin"

	// Auction lifecycle.
	case TypeAuctionBidPlaced:
		return "Bid Baru", "Ada penawaran baru di lelang Anda"
	case TypeAuctionBidOutbid:
		return "Posisi Bid Tergeser", "Penawar lain mengungguli bid Anda pada lelang ini. Periksa dan ajukan penawaran baru."
	case TypeAuctionWaitingSettlement:
		return "Lelang Dimenangkan!", "Selamat! Anda memenangkan lelang. Segera selesaikan checkout dalam 24 jam."
	case TypeAuctionSellerHasWinner:
		return "Ada Pemenang Lelang", "Lelang Anda memiliki pemenang. Tunggu hingga pembayaran masuk."
	case TypeAuctionEndedNoWinner:
		return "Lelang Berakhir Tanpa Pemenang", "Lelang Anda telah berakhir tanpa ada pemenang."

	// Seller verification. The admin_work branch renders the operator triage
	// copy; the personal copy confirms receipt to the seller. Lifecycle
	// outcomes carry the decision copy formerly passed as caller literals
	// at the dispatch site.
	case TypeSellerVerificationSubmitted:
		if audience == AudienceAdminWork {
			return "Pengajuan Verifikasi Baru", "Pengajuan verifikasi penjual baru membutuhkan peninjauan admin"
		}
		return "Verifikasi Diterima", "Pengajuan verifikasi Anda telah diterima dan akan ditinjau admin."
	case TypeSellerVerificationApproved:
		return "Verifikasi Disetujui", "Verifikasi Anda disetujui. Penarikan saldo kini terbuka."
	case TypeSellerVerificationRejected:
		return "Verifikasi Ditolak", "Verifikasi Anda ditolak. Periksa alasan dan ajukan kembali bila perlu."
	case TypeSellerVerificationNeedsResubmission:
		return "Perlu Pengiriman Ulang", "Admin meminta penyesuaian dokumen verifikasi Anda."
	case TypeSellerVerificationSuspended:
		return "Verifikasi Ditangguhkan", "Verifikasi penjual Anda ditangguhkan sementara oleh admin."
	case TypeSellerVerificationRevoked:
		return "Verifikasi Dicabut", "Verifikasi penjual Anda telah dicabut oleh admin."
	case TypeSellerVerificationUnderInvestigation:
		return "Verifikasi Dalam Investigasi", "Verifikasi penjual Anda sedang dalam investigasi."
	case TypeSellerVerificationRestored:
		return "Verifikasi Dipulihkan", "Verifikasi Anda telah dipulihkan. Penjualan dan penarikan kini aktif kembali."

	// Seller subscription lifecycle.
	case TypeSellerSubscriptionExpiring:
		return "Langganan Akan Berakhir", "Langganan Anda akan berakhir, segera perpanjang untuk melanjutkan penjualan"
	case TypeSellerSubscriptionExpired:
		return "Langganan Berakhir", "Langganan Anda telah berakhir. Perpanjang untuk melanjutkan penjualan."

	// Promotion campaign review lifecycle. Dynamic fields (funding deadline,
	// rejection reason) come from the stored data map and are never invented
	// when absent.
	case TypePromotionCampaignSubmitted:
		return "Promosi Dikirim", "Promosi Anda sedang ditinjau Admin."
	case TypePromotionCampaignApproved:
		if requiresPayment, _ := data["requiresPayment"].(bool); requiresPayment {
			if deadline, _ := data["fundingExpiresAt"].(string); deadline != "" {
				return "Promosi Disetujui", "Promosi disetujui. Selesaikan pembayaran sebelum " + deadline + "."
			}
			return "Promosi Disetujui", "Promosi disetujui. Selesaikan pembayaran Anda."
		}
		return "Promosi Disetujui", "Promosi Anda disetujui dan sudah aktif."
	case TypePromotionCampaignRejected:
		if reason, _ := data["reason"].(string); reason != "" {
			return "Promosi Ditolak", "Promosi ditolak. Alasan: " + reason + "."
		}
		return "Promosi Ditolak", "Promosi ditolak."
	case TypePromotionCampaignActivated:
		return "Promosi Aktif", "Promosi Anda sudah aktif dan mulai berjalan."
	case TypePromotionCampaignFundingExpired:
		return "Pembayaran Promosi Kedaluwarsa", "Batas waktu pembayaran promosi telah berakhir."
	case TypePromotionCampaignAdminStopped:
		return "Promosi Dihentikan", "Promosi Anda dihentikan oleh Admin."
	case TypePromotionCampaignCompleted:
		return "Promosi Selesai", "Promosi Anda telah selesai sesuai jadwal."
	case TypePromotionCampaignAutoPaused:
		return "Promosi Dijeda", "Promosi Anda dijeda sementara karena materi promosi tidak valid."

	default:
		// Determined generic fallback for genuinely unregistered wires only.
		// Every active notification type has an explicit case above; an
		// active wire falling through here is a coverage bug, not a design.
		return "Notification", "You have a new notification"
	}
}

// stringOf reads an optional string field from the notification data map.
// Missing, empty, or non-string values yield "" — the caller renders static
// fallback copy instead of inventing values.
func stringOf(data map[string]interface{}, key string) string {
	if data == nil {
		return ""
	}
	s, _ := data[key].(string)
	return s
}
