// CHECKOUT 5B (ORDER SUMMARY / DISCOUNT / PAYMENT RESULT) — NEGATIVE CONTRACT.
//
// Scope 4 checkout batch 5b. These surfaces own UI copy through the
// localization catalog only. This gate fails if a migrated literal returns, or
// if a catalog key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/commerce/transaction/checkout/presentation/widgets/checkout_order_summary_section.dart',
  'lib/domains/commerce/transaction/checkout/presentation/widgets/checkout_discount_section.dart',
  'lib/domains/commerce/transaction/checkout/presentation/screens/payment_result_screen_impl.dart',
  'lib/domains/commerce/transaction/checkout/presentation/screens/payment_result_screen_sections.dart',
  'lib/domains/commerce/transaction/checkout/presentation/providers/payment_result_notifier.dart',
  'lib/domains/commerce/transaction/checkout/presentation/providers/payment_result_state.dart',
];

const _forbiddenLiterals = <String>[
  // Order summary
  "'Produk'",
  "'Ringkasan Pembayaran'",
  "'Lelang'",
  "'Harga'",
  "'Belum ditentukan'",
  "'Harga satuan'",
  "'Jumlah'",
  "'Subtotal produk'",
  "'Harga Produk'",
  "'Harga Setelah Diskon'",
  "'Ongkir + Packing (Penawaran)'",
  "'Ongkir + Packing'",
  "'Menunggu konfirmasi'",
  "'Biaya layanan'",
  "'Total Pembayaran'",
  "'Belum tersedia'",
  "'Diskon'",
  "'Pengiriman'",
  "'Pembayaran'",
  "'Refresh'",
  // Discount section
  "'Kode Promo'",
  'berhasil diterapkan',
  "'Diskon -",
  "'Harga setelah diskon '",
  // Payment result screen
  "'Menunggu Konfirmasi Pembayaran'",
  'Mohon tunggu, kami sedang mengecek status pembayaran Anda...',
  'Pengecekan ke ',
  "'Coba Lagi'",
  "'Lanjutkan Pembayaran'",
  "'Lihat Detail Pesanan'",
  "'Pembayaran Berhasil'",
  'Pesanan Anda telah dibayar.',
  "'Lihat Pesanan'",
  "'Kembali ke Beranda'",
  'Pembayaran tidak dapat diproses. Silakan coba lagi.',
  "'Pembayaran Tidak Berhasil'",
  "'Butuh bantuan pembayaran?'",
  'Cek panduan pembayaran atau hubungi support',
  "'Panduan'",
  "'Support'",
  "'Status Pembayaran Belum Diketahui'",
  'Kami tidak dapat memverifikasi status pembayaran Anda',
  'Jika sudah membayar, status pembayaran akan diperbarui',
  "'Cek Status Lagi'",
  "'Gagal Terhubung ke Server'",
  "'Terjadi kesalahan. Silakan coba lagi.'",
  "'Apa Selanjutnya?'",
  "'Penjual mempersiapkan pesanan'",
  'Penjual akan menyiapkan ikan sesuai dengan spesifikasi pesanan',
  "'Pengiriman diatur oleh penjual'",
  'Setelah siap, penjual akan mengirim pesanan dan mengupdate resi',
  "'Pantau melalui Pesanan / Chat'",
  'Anda dapat memantau status pesanan dan berkomunikasi dengan penjual',
  "'Pembayaran sedang diverifikasi sistem'",
  'Jika sudah membayar, silakan cek kembali di halaman pesanan',
  // Failure copy (must live in the catalog, never in the notifier/state)
  "'Pesanan Dibatalkan'",
  "'Pesanan dibatalkan.'",
  "'Pesanan dibatalkan karena batas waktu telah terlewati.'",
  "'Pembayaran Dikembalikan'",
  "'Pembayaran telah dikembalikan.'",
  "'Pembayaran telah dikembalikan sebagian.'",
  "'Pesanan Dalam Sengketa'",
  "'Pesanan sedang dalam sengketa.'",
  "'Pembayaran Kedaluwarsa'",
  "'Pembayaran kedaluwarsa. Silakan buat pesanan baru.'",
  "'Pembayaran Gagal'",
  "'Pembayaran gagal.'",
  "'Status pesanan tidak valid.'",
  "'Status pembayaran tidak valid.'",
];

const _keys = <String>[
  'checkoutProductSectionTitle',
  'checkoutPaymentSummaryTitle',
  'checkoutAuctionBadge',
  'checkoutPriceLabel',
  'checkoutPriceUndetermined',
  'checkoutUnitPriceLabel',
  'checkoutQuantityLabel',
  'checkoutProductSubtotalLabel',
  'checkoutProductPriceLabel',
  'checkoutPriceAfterDiscountLabel',
  'checkoutShippingPackingQuoteLabel',
  'checkoutAwaitingConfirmation',
  'checkoutServiceFeeLabel',
  'checkoutDiscountLabel',
  'checkoutPromoCodeTitle',
  'checkoutPromoApplied',
  'checkoutDiscountAmount',
  'checkoutPriceAfterDiscountAmount',
  'checkoutRefreshAction',
  'paymentResultCheckingTitle',
  'paymentResultCheckingBody',
  'paymentResultPollAttempt',
  'paymentResultViewOrderDetail',
  'paymentResultSuccessTitle',
  'paymentResultSuccessBody',
  'paymentResultViewOrder',
  'paymentResultBackToHome',
  'paymentResultFailedDefault',
  'paymentResultFailureBody',
  'paymentResultHelpTitle',
  'paymentResultHelpBody',
  'paymentResultGuideAction',
  'paymentResultSupportAction',
  'paymentResultTimeoutTitle',
  'paymentResultTimeoutBody',
  'paymentResultTimeoutInfo',
  'paymentResultCheckAgain',
  'paymentResultNetworkErrorTitle',
  'paymentResultUnexpectedError',
  'paymentResultNextStepsTitle',
  'paymentResultNextStepPrepareTitle',
  'paymentResultNextStepPrepareBody',
  'paymentResultNextStepShippingTitle',
  'paymentResultNextStepShippingBody',
  'paymentResultNextStepTrackTitle',
  'paymentResultNextStepTrackBody',
  'paymentResultElapsedVerifying',
  'paymentResultElapsedPaidInfo',
  'paymentResultTitleOrderCancelled',
  'paymentResultTitleRefunded',
  'paymentResultTitleDispute',
  'paymentResultTitleExpired',
  'paymentResultTitlePaymentFailed',
  'paymentResultTitleNotSuccessful',
  'paymentResultReasonOrderCancelled',
  'paymentResultReasonOrderCancelledTimeout',
  'paymentResultReasonRefunded',
  'paymentResultReasonPartiallyRefunded',
  'paymentResultReasonDispute',
  'paymentResultReasonExpired',
  'paymentResultReasonOrderInvalidStatus',
  'paymentResultReasonPaymentFailed',
];

void main() {
  test('checkout 5b surfaces own no hardcoded UI copy', () {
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

  test('every checkout 5b key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
