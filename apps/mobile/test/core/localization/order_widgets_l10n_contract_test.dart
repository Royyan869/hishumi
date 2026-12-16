// ORDER BATCH 1A (STATUS / INFO / USER / ITEMS / SHIPPING / PAYMENT /
// PRICING / OVERDUE WIDGETS) — NEGATIVE CONTRACT.
//
// Scope 4 order batch 1a. These surfaces own UI copy through the localization
// catalog only. This gate fails if a migrated literal returns, or if a catalog
// key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/commerce/transaction/order/presentation/widgets/order_widgets_impl.dart',
  'lib/domains/commerce/transaction/order/presentation/widgets/order_status_timeline.dart',
  'lib/domains/commerce/transaction/order/presentation/widgets/order_info_card.dart',
  'lib/domains/commerce/transaction/order/presentation/widgets/order_user_info_card.dart',
  'lib/domains/commerce/transaction/order/presentation/widgets/order_items_card.dart',
  'lib/domains/commerce/transaction/order/presentation/widgets/order_shipping_info_card.dart',
  'lib/domains/commerce/transaction/order/presentation/widgets/order_payment_info_card.dart',
  'lib/domains/commerce/transaction/order/presentation/widgets/order_pricing_cards.dart',
  'lib/domains/commerce/transaction/order/presentation/widgets/order_overdue_cards.dart',
  'lib/domains/commerce/transaction/order/presentation/widgets/order_help_section.dart',
];

const _forbiddenLiterals = <String>[
  // Status + timeline
  "'Menunggu Pembayaran'",
  "'Dikonfirmasi'",
  "'Dalam Pengiriman'",
  "'Selesai'",
  "'Dibatalkan'",
  "'Dibatalkan (Timeout)'",
  "'Dikembalikan'",
  "'Sedang Dispute'",
  "'Pengembalian Sebagian'",
  "'Kedaluwarsa'",
  "'Status Pesanan'",
  "'Pesanan Dibuat'",
  "'Segera selesaikan pembayaran'",
  "'Pembayaran Berhasil'",
  "'Alasan: ",
  "'Pesanan telah dibatalkan'",
  "'Penjual tidak mengirim dalam batas waktu'",
  "'Pengembalian dana sedang diproses'",
  "'Waktu pembayaran habis'",
  // Info + user
  "'Informasi Pesanan'",
  "'Order ID'",
  "'Tanggal'",
  "'Status'",
  "'Catatan'",
  "'Info Pembeli'",
  "'Info Penjual'",
  "'Pembeli'",
  "'Penjual'",
  // Items
  "'Item Pesanan (",
  "'Total'",
  // Shipping
  "'Info Pengiriman'",
  "'Penerima'",
  "'Telepon'",
  "'Alamat'",
  "'Kurir'",
  "'Nomor Resi'",
  "'No. HP / WA Pengiriman'",
  "'Referensi Pengiriman'",
  "'Tidak dapat membuka aplikasi telepon'",
  "'Catatan Pengiriman'",
  "'Salin'",
  "'Masalah dengan pengiriman?'",
  "'Hubungi Support'",
  "'Chat Pembeli'",
  // Payment
  "'Info Pembayaran'",
  "'Metode'",
  "'Tanggal Bayar'",
  // Pricing
  "'Rincian Pembayaran'",
  "'Biaya Layanan Pembayaran'",
  "'Akan dihitung server'",
  "'Subtotal'",
  "'Rincian Pendapatan'",
  "'Pendapatan Bersih'",
  "'Lihat di Dashboard Penjual'",
  "'Harga Produk'",
  "'Ongkir + Packing'",
  "'Total Pembayaran'",
  // Overdue
  "'Sangat Terlambat'",
  "'Terlambat'",
  "'Lewat Estimasi'",
  "'Melewati Estimasi'",
  "' hari)'",
  "'Pesanan Lewat Waktu'",
  "'Pesanan ini sangat terlambat",
  "'Pesanan ini terlambat. Mohon segera kirim pesanan.'",
  "'Pesanan ini melewati estimasi siap kirim.'",
  "'Target siap kirim: ",
  "'Telat ",
  // Shared order helper
  "'Anda tidak terlibat dalam pesanan ini'",
  "'Pesanan'",
];

const _keys = <String>[
  'orderStatusPending',
  'orderStatusPaid',
  'orderStatusShipped',
  'orderStatusCompleted',
  'orderStatusCancelled',
  'orderStatusCancelledTimeout',
  'orderStatusRefunded',
  'orderStatusDispute',
  'orderStatusPartiallyRefunded',
  'orderStatusExpired',
  'orderStatusTimelineTitle',
  'orderTimelineCreated',
  'orderTimelinePayNow',
  'orderTimelineCancelReason',
  'orderTimelineCancelled',
  'orderTimelineCancelledTimeout',
  'orderTimelineRefundProcessing',
  'orderTimelineExpired',
  'orderInfoTitle',
  'orderIdLabel',
  'orderDateLabel',
  'orderStatusLabel',
  'orderNotesLabel',
  'orderBuyerInfoTitle',
  'orderSellerInfoTitle',
  'orderBuyerLabel',
  'orderSellerLabel',
  'orderItemsTitle',
  'orderTotalLabel',
  'orderShippingInfoTitle',
  'orderRecipientLabel',
  'orderPhoneLabel',
  'orderAddressLabel',
  'orderCourierLabel',
  'orderShippingReferenceTracking',
  'orderShippingReferencePhone',
  'orderShippingReferenceOther',
  'orderCannotOpenPhone',
  'orderShippingNoteTitle',
  'orderCopySemantic',
  'orderTrackingCopied',
  'orderTrackingCopyFailed',
  'orderNeedHelpDescription',
  'orderContactSupport',
  'orderActionChatBuyer',
  'orderPaymentInfoTitle',
  'orderPaymentMethodLabel',
  'orderPaidAtLabel',
  'orderPricingDetailTitle',
  'orderServiceFeeLabel',
  'orderCalculatedByServer',
  'orderPricingSubtotal',
  'orderSellerEarningsDetailTitle',
  'orderPricingNetEarnings',
  'orderPricingNetEarningsHint',
  'orderOverdueBadgeCritical',
  'orderOverdueBadgeSevere',
  'orderOverdueBadgeWarningShort',
  'orderOverdueBadgeWarning',
  'orderOverdueDaysCount',
  'orderOverdueInfoTitle',
  'orderOverdueCardCritical',
  'orderOverdueCardSevere',
  'orderOverdueCardWarning',
  'orderReadyToShipTarget',
  'orderOverdueLateDays',
  'orderNotParticipant',
  'orderFallbackTitle',
];

void main() {
  test('order 1a widgets own no hardcoded UI copy', () {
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

  test('every order 1a key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
