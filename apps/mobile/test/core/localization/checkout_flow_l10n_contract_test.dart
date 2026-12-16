// CHECKOUT FLOW (LOGIC / ACTION BAR / WARNING BANNERS / NOTES) — NEGATIVE CONTRACT.
//
// Scope 4 checkout batch 5a. These surfaces own UI copy through the
// localization catalog only. This gate fails if a migrated literal returns, or
// if a catalog key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/commerce/transaction/checkout/presentation/screens/checkout_screen_logic.dart',
  'lib/domains/commerce/transaction/checkout/presentation/widgets/checkout_action_bar.dart',
  'lib/domains/commerce/transaction/checkout/presentation/widgets/checkout_warning_banners.dart',
  'lib/domains/commerce/transaction/checkout/presentation/widgets/checkout_notes_section.dart',
];

const _forbiddenLiterals = <String>[
  "'Pilih alamat pengiriman terlebih dahulu'",
  "'ID produk tidak tersedia untuk checkout ini'",
  "'ID produk tidak tersedia'",
  "'Produk tidak ditemukan'",
  "'Produk tidak tersedia'",
  "'Silakan kembali dan pilih produk lain'",
  "'Produk mungkin telah terjual atau dihapus oleh penjual'",
  "'Penjual tidak aktif'",
  "'Penjual ini tidak memiliki langganan aktif",
  "'For Sale tidak valid'",
  "'Checkout ini membutuhkan product authority",
  "'Pilih opsi pengiriman terlebih dahulu'",
  "'Harga belum dimuat'",
  "'Mohon tunggu harga dimuat dari server'",
  "'Metode pembayaran masih dimuat",
  "'Pilih metode pembayaran terlebih dahulu'",
  "'Harga berhasil diperbarui'",
  "'Gagal memperbarui harga",
  "'Amankan Kemenangan",
  "'Buat Pesanan",
  "'Total Pembayaran'",
  "'Belum tersedia'",
  "'Selamat! Anda Memenangkan Lelang",
  "'Harga final sudah terkunci",
  "'Metode Pembayaran Dipilih Setelah Pesanan'",
  "'Total di atas adalah harga barang",
  "'Tawaran Sudah Disetujui'",
  "'Tawaran sudah disetujui, tetapi belum diamankan",
  "'Stok Terbatas'",
  "'Barang bisa habis kapan saja",
  "'Catatan untuk Penjual (Opsional)'",
  "'Tambahkan catatan untuk seller",
];

const _keys = <String>[
  'checkoutProductIdUnavailable',
  'checkoutProductNotFound',
  'checkoutProductUnavailable',
  'checkoutPriceUpdated',
  'checkoutPriceRefreshFailed',
  'checkoutSelectAnotherProduct',
  'checkoutProductUnavailableBody',
  'checkoutSellerInactive',
  'checkoutSellerInactiveBody',
  'checkoutForSaleInvalid',
  'checkoutProductIdUnavailableTitle',
  'checkoutProductIdUnavailableBody',
  'checkoutSelectShippingFirst',
  'checkoutPriceNotLoadedTitle',
  'checkoutPriceNotLoadedBody',
  'checkoutPaymentMethodLoading',
  'checkoutSelectPaymentMethod',
  'checkoutSecureWinWithTotal',
  'checkoutCreateOrderWithTotal',
  'checkoutSecureWin',
  'checkoutCreateOrder',
  'checkoutTotalPayment',
  'checkoutNotAvailable',
  'checkoutAuctionWonTitle',
  'checkoutAuctionWonBody',
  'checkoutPaymentAfterOrderTitle',
  'checkoutPaymentAfterOrderBody',
  'checkoutOfferApprovedTitle',
  'checkoutOfferApprovedBody',
  'checkoutLowStockTitle',
  'checkoutLowStockBody',
  'checkoutNotesLabel',
  'checkoutNotesHint',
];

void main() {
  test('checkout flow surfaces own no hardcoded UI copy', () {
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

  test('every checkout 5a key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
