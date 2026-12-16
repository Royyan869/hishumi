// SELLER BATCH 1A (DASHBOARD / OPERATIONAL QUEUE / PENDING PAYMENT) —
// NEGATIVE CONTRACT.
//
// Scope 4 seller batch 1a. These surfaces own UI copy through the
// localization catalog only. This gate fails if a migrated literal returns, or
// if a catalog key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/user/preference/seller/presentation/screens/seller_dashboard_screen.dart',
  'lib/domains/user/preference/seller/presentation/widgets/operational_action_queue_section.dart',
  'lib/domains/user/preference/seller/presentation/widgets/seller_pending_payment_dialog.dart',
];

const _forbiddenLiterals = <String>[
  "'Dashboard Penjual'",
  "'Login Diperlukan'",
  "'Silakan login untuk mengakses dashboard penjual'",
  "'Seller Profile Required'",
  "'Profil Penjual Diperlukan'",
  "'Anda perlu membuat profil penjual untuk mulai berjualan di HiShumi.'",
  "'Langkah-langkah:'",
  "'Pilih paket penjual (Gratis/Berbayar)'",
  "'Lengkapi info farm & alamat'",
  "'Verifikasi KTP (untuk penarikan dana)'",
  "'Kembali'",
  "'Mulai Jualan'",
  "'Memuat status seller...'",
  "'Menunggu identitas dan kapabilitas dari backend.'",
  "'Langganan Kedaluwarsa'",
  "'Langganan Anda telah berakhir. Perbarui untuk memulihkan akses pasar.'",
  "'Perpanjang Langganan'",
  "'Pesan Pembeli'",
  "'Balas pesan pembeli untuk tingkatkan penjualan'",
  "'1 pesan belum dibaca'",
  ' pesan belum dibaca',
  ' pesan menunggu balasan',
  "'Statistik Pesanan'",
  "'Perlu Tindakan'",
  "'Diproses'",
  "'Dikirim'",
  "'Selesai'",
  "'Belum Ada Pesanan'",
  "'Pesanan masuk akan muncul di sini'",
  "'Aksi Cepat'",
  "'Pesanan Masuk'",
  "'For Sale Saya'",
  "'Atur Pengiriman'",
  "'Kelola Promosi'",
  "'Pendapatan'",
  "'Lelang Saya'",
  "'Analitik'",
  "'Performa'",
  "'Bantuan & Support Penjual'",
  "'Pusat bantuan dan kontak tim kami'",
  "'Pesanan Terbaru'",
  "'Lihat Semua'",
  "'Belum ada pesanan'",
  "'Pesanan terbaru akan muncul di sini setelah ada pembelian.'",
  "'Gagal memuat pesanan terbaru'",
  "'Coba Lagi'",
  "'Pending'",
  "'Batal'",
  "'Dispute'",
  "'Refund Sebagian'",
  "'Kedaluwarsa'",
  "'Pesanan'",
  // Operational queue
  ' pesanan menunggu diproses',
  ' pesanan sudah dibayar — siap dikirim',
  ' dispute menunggu penanganan',
  "'Verifikasi seller menunggu tindakan'",
  "'Lengkapi alamat pengirim'",
  "'Atur opsi pengiriman toko'",
  "'Subscription Segera Berakhir'",
  'Berakhir dalam ',
  "'Operasional toko siap'",
  "'Tidak ada tindakan yang menunggu saat ini.'",
  "'Antrian Tindakan Operasional'",
  // Pending payment dialog
  "'Memproses pembayaran'",
  "'Tutup'",
  "'Pembayaran masih diproses. Anda bisa menutup dialog ini dan memeriksa lagi nanti.'",
  "'Kami menunggu konfirmasi pembayaran dan aktivasi seller Anda.'",
];

const _keys = <String>[
  'sellerLoginRequiredTitle',
  'sellerLoginRequiredBody',
  'sellerProfileRequiredAppBar',
  'sellerProfileRequiredTitle',
  'sellerProfileRequiredBody',
  'sellerSetupStepsTitle',
  'sellerSetupStepPackage',
  'sellerSetupStepFarm',
  'sellerSetupStepVerification',
  'sellerStatusLoadingTitle',
  'sellerStatusLoadingBody',
  'sellerSubscriptionExpiredTitle',
  'sellerSubscriptionExpiredBody',
  'sellerBuyerMessagesTitle',
  'sellerChatIdle',
  'sellerChatOne',
  'sellerChatFew',
  'sellerChatMany',
  'sellerOrderStatsTitle',
  'sellerStatNeedsAction',
  'sellerStatProcessing',
  'sellerStatShipped',
  'sellerStatCompleted',
  'sellerStatsEmptyTitle',
  'sellerStatsEmptyBody',
  'sellerQuickActionsTitle',
  'sellerQuickIncomingOrders',
  'sellerQuickForSales',
  'sellerQuickShipping',
  'sellerQuickPromotions',
  'sellerQuickEarnings',
  'sellerQuickAuctions',
  'sellerQuickAnalytics',
  'sellerQuickPerformance',
  'sellerHelpTitle',
  'sellerHelpBody',
  'sellerRecentOrdersTitle',
  'sellerSeeAll',
  'sellerRecentEmptyTitle',
  'sellerRecentEmptyBody',
  'sellerRecentErrorTitle',
  'sellerOrderStatusPending',
  'sellerOrderStatusCancelled',
  'sellerOrderStatusDispute',
  'sellerOrderStatusPartiallyRefunded',
  'sellerQueuePendingOrders',
  'sellerQueuePaidOrders',
  'sellerQueueDisputes',
  'sellerQueueVerification',
  'sellerQueueCompleteAddress',
  'sellerQueueShippingOption',
  'sellerQueueSubscriptionExpiringTitle',
  'sellerQueueSubscriptionExpiringBody',
  'sellerQueueEmptyTitle',
  'sellerQueueEmptyBody',
  'sellerQueueTitle',
  'sellerPendingPaymentTitle',
  'sellerPendingPaymentTimedOut',
  'sellerPendingPaymentBody',
];

void main() {
  test('seller 1a surfaces own no hardcoded UI copy', () {
    final offenders = <String>[];
    for (final path in _files) {
      final source = File(path).readAsStringSync();
      for (final literal in _forbiddenLiterals) {
        if (source.contains(literal)) {
          offenders.add('$path: $literal');
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason: 'move this copy into the l10n catalog: $offenders',
    );
  });

  test('every seller 1a key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
