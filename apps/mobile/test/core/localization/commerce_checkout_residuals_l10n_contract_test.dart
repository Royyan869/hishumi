// COMMERCE BATCH 2D (CHECKOUT RESIDUALS + READINESS TYPED) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _impl =
    'lib/domains/commerce/transaction/checkout/presentation/screens/'
    'checkout_screen_impl.dart';
const _logic =
    'lib/domains/commerce/transaction/checkout/presentation/screens/'
    'checkout_screen_logic.dart';
const _summary =
    'lib/domains/commerce/transaction/checkout/presentation/widgets/'
    'checkout_order_summary_section.dart';
const _readiness =
    'lib/domains/commerce/transaction/checkout/presentation/models/'
    'checkout_readiness.dart';
const _readinessLabels =
    'lib/domains/commerce/transaction/checkout/presentation/utils/'
    'checkout_readiness_labels.dart';
const _honesty =
    'lib/domains/commerce/transaction/checkout/presentation/utils/'
    'checkout_honesty_messages.dart';

const _files = <String, List<String>>{
  _impl: [
    "'Checkout'",
    "'Kembali'",
    "'Kurangi jumlah'",
    "'Tambah jumlah'",
    "'Sisa stok: ",
    "'Nama Penerima'",
    "'Nama orang yang menerima paket'",
    "'Nama penerima wajib diisi'",
    "'Nomor HP Penerima'",
    "'08xxxxxxxxxx'",
    "'Nomor HP penerima wajib diisi'",
    "'Format nomor HP penerima tidak valid'",
    "'Metode Pembayaran'",
    "'Biaya pembayaran berubah'",
    "'Muat ulang'",
    "'Gagal memuat metode pembayaran terbaru",
    "'Metode pembayaran yang dipilih tidak lagi tersedia",
    "'Alamat Tidak Sesuai Penawaran",
    "'Penawaran Ongkir",
    "'Mengerti'",
    "'Tetap di Checkout'",
    "'Kembali ke Chat'",
    "'Apakah Anda ingin mencoba lagi?",
    "'Refresh Harga'",
    "'Kembali ke For Sale'",
    "'Hubungi Penjual'",
    "'Tidak dapat membuka chat penjual.",
    "'Waktu Harga Habis'",
    "'Harga yang ditampilkan sudah kadaluarsa",
    "'Kode promo tidak dapat digunakan'",
    "'Kode promo sudah tidak berlaku",
    "'Verifikasi email kamu diperlukan",
    "'Product ID belum tersedia",
    "'Pengiriman Belum Diatur",
    "'Di Luar Area Pengiriman'",
    "'Produk ini di luar area pengiriman",
    "'Penjual belum mengatur pengiriman",
    "'Halo, apakah bisa dibantu ongkir",
  ],
  _readiness: [
    "'Lengkapi Data Checkout'",
    "'Pilih Alamat Pengiriman'",
    "'Lengkapi Nama Penerima'",
    "'Lengkapi Nomor HP Penerima'",
    "'Periksa Nomor HP Penerima'",
    "'Pilih Opsi Pengiriman'",
    "'Memuat Harga'",
    "'Gagal Memuat Harga'",
    "'Harga Perlu Diperbarui'",
    "'Harga Kadaluarsa'",
    "'Memuat Metode Pembayaran'",
    "'Gagal Memuat Metode Pembayaran'",
    "'Metode Pembayaran Tidak Tersedia'",
    "'Pilih Metode Pembayaran'",
    "'Penawaran Ongkir Tidak Berlaku'",
    "'Alamat Tidak Sesuai Penawaran'",
    "'Harga Terkunci'",
    "'Lengkapi data checkout untuk memuat harga dari server.'",
    "'Pilih alamat pengiriman terlebih dahulu'",
    "'Isi nama penerima untuk melanjutkan checkout.'",
    "'Isi nomor HP penerima untuk melanjutkan checkout.'",
    "'Format nomor HP penerima tidak valid.'",
    "'Pilih opsi pengiriman untuk memuat harga dari server.'",
    "'Memuat harga dari server...'",
    "'Tap refresh untuk mencoba lagi'",
    "'Harga perlu diperbarui karena detail checkout berubah.'",
    "'Silakan refresh harga terbaru'",
    "'Memuat metode pembayaran dari server...'",
    "'Belum ada metode pembayaran yang tersedia saat ini.'",
    "'Pilih metode pembayaran untuk melihat total final.'",
    "'Penawaran ongkir sudah tidak berlaku. Minta penawaran baru ke penjual.'",
    "'Pilih alamat di kota/kabupaten tujuan penawaran, atau minta penawaran baru ke penjual.'",
  ],
};

const _keys = <String>[
  'checkoutTitle',
  'checkoutDecreaseQuantity',
  'checkoutIncreaseQuantity',
  'checkoutEmailVerificationRequired',
  'checkoutProductIdMissing',
  'checkoutProductIdMissingShipping',
  'checkoutSelectedPaymentMethodUnavailable',
  'checkoutSelectedPaymentMethodUnavailableShort',
  'checkoutRecipientNameLabel',
  'checkoutRecipientNameHint',
  'checkoutRecipientNameRequired',
  'checkoutRecipientPhoneLabel',
  'checkoutRecipientPhoneHint',
  'checkoutRecipientPhoneRequired',
  'checkoutRecipientPhoneInvalid',
  'checkoutPaymentMethodLabel',
  'checkoutPaymentFeeChangedTitle',
  'checkoutPaymentFeeChangedBody',
  'checkoutReloadAction',
  'checkoutPaymentMethodsReloadFailed',
  'checkoutQuoteAddressMismatchTitle',
  'checkoutQuoteAddressMismatchBody',
  'checkoutQuoteExpiredTitle',
  'checkoutQuoteExpiredBody',
  'checkoutQuoteNotFoundTitle',
  'checkoutQuoteNotFoundBody',
  'checkoutQuoteMismatchTitle',
  'checkoutQuoteMismatchBody',
  'checkoutQuoteInvalidTitle',
  'checkoutQuoteInvalidBody',
  'checkoutUnderstandAction',
  'checkoutStayInCheckout',
  'checkoutBackToChat',
  'checkoutTryAgainPrompt',
  'checkoutRefreshPrice',
  'checkoutBackToForSale',
  'checkoutContactSeller',
  'checkoutChatOpenFailed',
  'checkoutTokenExpiredTitle',
  'checkoutTokenExpiredBody',
  'checkoutPromoInvalidTitle',
  'checkoutPromoInvalidBody',
  'checkoutUncoveredShippingDraft',
  'checkoutHonestyForSaleUnavailableTitle',
  'checkoutHonestyForSaleUnavailableBody',
  'checkoutHonestyOutOfStockTitle',
  'checkoutHonestyOutOfStockBody',
  'checkoutHonestyNegotiationUnavailableTitle',
  'checkoutHonestyNegotiationUnavailableBody',
  'checkoutHonestyAuctionUnavailableTitle',
  'checkoutHonestyAuctionUnavailableBody',
  'checkoutHonestyTokenInvalidTitle',
  'checkoutHonestyTokenInvalidBody',
  'checkoutHonestyFirstComeFirstServed',
  'checkoutHonestyBrowseProducts',
  'checkoutHonestyShippingAddressInvalidTitle',
  'checkoutHonestyShippingAddressInvalidBody',
  'checkoutShippingNotConfiguredTitle',
  'checkoutShippingNotConfiguredBody',
  'checkoutShippingOutOfCoverageTitle',
  'checkoutShippingOutOfCoverageBody',
  'checkoutReadinessMissingProductTitle',
  'checkoutReadinessMissingProductMessage',
  'checkoutReadinessMissingAddressTitle',
  'checkoutReadinessMissingRecipientNameTitle',
  'checkoutReadinessMissingRecipientNameMessage',
  'checkoutReadinessMissingRecipientPhoneTitle',
  'checkoutReadinessMissingRecipientPhoneMessage',
  'checkoutReadinessInvalidRecipientPhoneTitle',
  'checkoutReadinessInvalidRecipientPhoneMessage',
  'checkoutReadinessMissingShippingTitle',
  'checkoutReadinessMissingShippingMessage',
  'checkoutReadinessLoadingTitle',
  'checkoutReadinessLoadingMessage',
  'checkoutReadinessErrorTitle',
  'checkoutReadinessRetryMessage',
  'checkoutReadinessStaleTitle',
  'checkoutReadinessStaleMessage',
  'checkoutReadinessExpiredTitle',
  'checkoutReadinessExpiredMessage',
  'checkoutReadinessLoadingPaymentMethodsTitle',
  'checkoutReadinessLoadingPaymentMethodsMessage',
  'checkoutReadinessPaymentMethodsErrorTitle',
  'checkoutReadinessPaymentMethodsUnavailableTitle',
  'checkoutReadinessPaymentMethodsUnavailableMessage',
  'checkoutReadinessMissingPaymentMethodTitle',
  'checkoutReadinessMissingPaymentMethodMessage',
  'checkoutReadinessQuoteAddressMismatchTitle',
  'checkoutReadinessQuoteAddressMismatchMessage',
  'checkoutReadinessQuoteUnavailableMessage',
  'checkoutReadinessReadyTitle',
];

const _reusedKeys = <String>[
  'forSaleStockRemaining',
  'back',
  'cancel',
  'close',
  'checkoutSelectAddressFirst',
  'checkoutQuoteInvalidTitle',
];

void main() {
  test('checkout surfaces own no hardcoded UI copy', () {
    final offenders = <String>[];
    for (final entry in _files.entries) {
      final source = File(entry.key).readAsStringSync();
      for (final literal in entry.value) {
        if (source.contains(literal)) {
          offenders.add('${entry.key}: $literal');
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason: 'move this copy into the l10n catalog: $offenders',
    );
  });

  test('checkout surfaces resolve copy through the catalog', () {
    for (final path in [_impl, _logic, _summary, _readinessLabels]) {
      expect(
        File(path).readAsStringSync(),
        contains('l10n.'),
        reason: '$path must read copy from the l10n catalog',
      );
    }
    expect(
      File(_readiness).readAsStringSync(),
      isNot(contains('String get title')),
      reason: 'readiness is a typed projection, not a copy owner',
    );
    expect(
      File(_readiness).readAsStringSync(),
      isNot(contains('String get message')),
      reason: 'readiness is a typed projection, not a copy owner',
    );
  });

  test('the checkout honesty constants file stays purged', () {
    expect(File(_honesty).existsSync(), isFalse);
    for (final path in [_impl, _logic, _summary]) {
      expect(
        File(path).readAsStringSync().contains('CheckoutHonestyMessages'),
        isFalse,
        reason: '$path must not reference the purged constants',
      );
    }
  });

  test('every checkout key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in [..._keys, ..._reusedKeys]) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
