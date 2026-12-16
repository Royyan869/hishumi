// ORDER BATCH 1B (DETAIL SCREEN / ACTION HANDLER / HANDLERS) — NEGATIVE
// CONTRACT.
//
// Scope 4 order batch 1b. These surfaces own UI copy through the localization
// catalog only. This gate fails if a migrated literal returns, or if a catalog
// key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/commerce/transaction/order/presentation/screens/order_detail_screen.dart',
  'lib/domains/commerce/transaction/order/presentation/screens/order_detail/order_action_handler.dart',
  'lib/domains/commerce/transaction/order/presentation/screens/order_detail/shipping_confirmation_form.dart',
  'lib/domains/commerce/transaction/order/presentation/screens/order_detail/order_detail_handlers.dart',
  'lib/domains/commerce/transaction/order/presentation/widgets/dynamic_action_buttons_impl.dart',
];

const _forbiddenLiterals = <String>[
  // Detail screen
  "'Order Details'",
  "'Kembali'",
  "'Data belum bisa dimuat.'",
  "'Back'",
  "'Action Configuration Missing'",
  "'Order status: ",
  "'Please contact support'",
  "'Pesanan Selesai'",
  "'Pesanan telah selesai dan diproses.'",
  "'Lihat Penghasilan'",
  "'Pesanan Terlambat'",
  "'Menunggu Penjual Menyiapkan Ikan'",
  "'Pesanan melewati estimasi siap kirim'",
  "'Penjual sedang menyiapkan pesanan Anda'",
  "'Estimasi siap kirim: ",
  "'Target siap kirim: ",
  "'Hubungi Support'",
  "'Ingatkan Penjual'",
  "'Chat Penjual'",
  "'Pesanan ini sangat terlambat dari estimasi siap kirim",
  "'Pesanan ini terlambat dari estimasi siap kirim",
  "'Pesanan ini sudah melewati estimasi siap kirim",
  // Action handler
  "'Terima Barang'",
  "'Anda yakin barang sudah diterima dengan baik?'",
  "'Dengan menerima barang,",
  "'Ya, Terima Barang'",
  "'Batal'",
  "'Action Not Available'",
  "'OK'",
  "'Action Info'",
  "'Type: ",
  "'Endpoint: ",
  "'Method: ",
  "'Financial Action'",
  "'Close'",
  "'Konfirmasi Pengiriman'",
  "'Batalkan Pesanan'",
  "'Alasan Pembatalan'",
  "'Alasan pembatalan...",
  "'Alasan pembatalan maksimal 500 karakter.'",
  "'Perpanjang Konfirmasi'",
  "'Perpanjang masa konfirmasi penerimaan pesanan?'",
  "'Perpanjang'",
  // Shipping confirmation form
  "'Nomor referensi minimal ",
  "'Masukkan nomor resi",
  "'Nomor Referensi'",
  "'Contoh: ABC12345'",
  "'Catatan (opsional)'",
  "'Catatan tambahan untuk pembeli'",
  // Handlers
  "'Status pembatalan belum dapat dipastikan",
  "'Gagal membatalkan pesanan. Coba lagi.'",
  "'Pesanan berhasil dibatalkan'",
  "'Referensi pengiriman wajib diisi'",
  "'Status pengiriman belum dapat dipastikan",
  "'Pesanan berhasil dikirim'",
  "'Pesanan tidak dapat dikirim pada status saat ini.'",
  "'Referensi pengiriman tidak valid.'",
  "'Batas waktu pengiriman telah lewat.'",
  "'Bukti pengiriman tidak dapat diubah.'",
  "'Hanya penjual yang dapat mengirim pesanan.'",
  "'Gagal mengirim pesanan. Coba lagi.'",
  "'Status penerimaan belum dapat dipastikan",
  "'Penerimaan pesanan dikonfirmasi'",
  "'Pesanan tidak dapat diterima pada status saat ini.'",
  "'Pesanan tidak dapat diterima karena ada sengketa aktif.'",
  "'Pesanan tidak dapat diterima karena status dana tidak valid.'",
  "'Hanya pembeli yang dapat mengonfirmasi penerimaan.'",
  "'Gagal mengonfirmasi penerimaan. Coba lagi.'",
  "'Status perpanjangan belum dapat dipastikan",
  "'Gagal memperpanjang konfirmasi. Coba lagi.'",
  "'Masa konfirmasi berhasil diperpanjang'",
  "'Rating harus antara 1-5 bintang.'",
  "'Verifikasi email kamu diperlukan sebelum memberi rating.'",
  "'Pesanan ini sudah pernah diberi rating.'",
  "'Gagal mengirim rating. Coba lagi.'",
  "'Rating berhasil dikirim'",
  "'Status pesanan tidak valid untuk pembayaran'",
  "'Pesanan ini sudah diproses atau dibatalkan.'",
  "'Total pembayaran tidak valid'",
  "'Mohon hubungi customer service untuk bantuan.'",
  "'Metode pembayaran tidak tersedia'",
  "'Silakan coba lagi nanti atau hubungi customer service.'",
  "'Pembayaran sedang diproses. Mohon tunggu sebentar.'",
  "'Tidak dapat memulai pembayaran. Silakan coba lagi.'",
  "'Link pembayaran tidak tersedia.",
  "'Cek Status'",
  "'Tutup'",
  "'Lihat Pesanan Saya'",
  // Action bar footer
  "'Butuh Bantuan?'",
];

const _keys = <String>[
  'orderDetailTitle',
  'orderLoadFailed',
  'orderActionConfigMissingTitle',
  'orderActionConfigMissingStatus',
  'orderActionConfigMissingBody',
  'orderSellerEarningsTitle',
  'orderSellerEarningsBody',
  'orderSellerEarningsAction',
  'orderPreparationOverdueTitle',
  'orderPreparationPendingTitle',
  'orderPreparationOverdueBody',
  'orderPreparationPendingBody',
  'orderEstimatedReady',
  'orderOverdueRemindSeller',
  'orderOverdueWarningCritical',
  'orderOverdueWarningSevere',
  'orderOverdueWarningNormal',
  'orderCompleteConfirmBody',
  'orderCompleteConfirmDetail',
  'orderCompleteConfirmAction',
  'orderActionNotAvailableTitle',
  'ok',
  'orderActionInfoTitle',
  'orderActionInfoType',
  'orderActionInfoEndpoint',
  'orderActionInfoMethod',
  'orderActionInfoFinancial',
  'orderShipConfirmTitle',
  'orderCancelReasonLabel',
  'orderCancelReasonHint',
  'orderCancelReasonTooLong',
  'orderExtendConfirmBody',
  'orderExtendConfirmAction',
  'orderShipReferenceMinLength',
  'orderShipReferenceHelp',
  'orderShipReferenceLabel',
  'orderShipReferenceHint',
  'orderShipNoteLabel',
  'orderShipNoteHint',
  'orderCancelStatusUnknown',
  'orderCancelFailed',
  'orderCancelSuccess',
  'orderShipReferenceRequired',
  'orderShipStatusUnknown',
  'orderShipSuccess',
  'orderShipInvalidState',
  'orderShipInvalidProof',
  'orderShipDeadlineExceeded',
  'orderShipProofImmutable',
  'orderShipForbidden',
  'orderShipFailed',
  'orderConfirmStatusUnknown',
  'orderConfirmSuccess',
  'orderConfirmInvalidState',
  'orderConfirmDisputeActive',
  'orderConfirmInvalidEscrow',
  'orderConfirmForbidden',
  'orderConfirmFailed',
  'orderExtendStatusUnknown',
  'orderExtendFailed',
  'orderExtendSuccess',
  'orderRatingInvalidRange',
  'orderRatingEmailVerification',
  'orderRatingAlreadyRated',
  'orderRatingFailed',
  'orderRatingSuccess',
  'orderPayInvalidStatusTitle',
  'orderPayInvalidStatusBody',
  'orderPayInvalidTotalTitle',
  'orderPayInvalidTotalBody',
  'orderPayMethodsUnavailableTitle',
  'orderPayMethodsUnavailableBody',
  'orderPayInProgress',
  'orderPayCannotStart',
  'orderPayLinkUnavailable',
  'orderPayCheckStatusAction',
  'orderViewMyOrders',
  'orderNeedHelp',
  'orderNeedHelpDescription',
];

void main() {
  test('order 1b surfaces own no hardcoded UI copy', () {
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

  test('every order 1b key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
