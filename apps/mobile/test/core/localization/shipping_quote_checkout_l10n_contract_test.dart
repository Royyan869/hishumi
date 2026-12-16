// SHIPPING QUOTE FORM + CHECKOUT SHIPPING — NEGATIVE CONTRACT.
//
// Scope 4 shipping batch 4b. These surfaces own UI copy through the
// localization catalog only. This gate fails if a migrated literal returns, or
// if a catalog key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/commerce/transaction/shipping/presentation/widgets/shipping_quote_form_sheet.dart',
  'lib/domains/commerce/transaction/checkout/presentation/widgets/checkout_shipping_section.dart',
];

const _forbiddenLiterals = <String>[
  "'Kirim Penawaran Ongkir'",
  "'Jenis transportasi'",
  "'Pilih jenis transportasi'",
  "'Nama ekspedisi / layanan'",
  "'Contoh: Bus Kencana'",
  "'Ongkir + Packing (Rp)'",
  "'Contoh: 25000'",
  "'Masukkan nominal ongkir yang valid.'",
  "'Provinsi Tujuan'",
  "'Pilih provinsi tujuan.'",
  "'Kota/Kabupaten Tujuan'",
  "'Pilih kota/kabupaten tujuan.'",
  "'Catatan'",
  "'Contoh: termasuk kantong + oksigen'",
  "'Penawaran berlaku 24 jam",
  "'Kirim ke Pembeli'",
  "'Opsi Pengiriman'",
  "'Pilih alamat pengiriman terlebih dahulu'",
  "'Gagal memuat opsi pengiriman'",
  "'Periksa koneksi Anda lalu coba lagi.'",
  "'Coba Lagi'",
  "'Alamat ini di luar area pengiriman penjual'",
  "'Penjual belum mengatur pengiriman untuk produk ini'",
  "'Hubungi penjual untuk meminta opsi pengiriman",
  "'Hubungi Penjual'",
  "'Ongkir Penawaran Penjual'",
  "'Transportasi'",
  "'Kurir/Ekspedisi'",
  "'Tujuan'",
  "'Ongkir + Packing'",
  "'Berlaku sampai'",
  "'Penawaran ini sudah tidak berlaku",
  "'Alamat terpilih",
];

const _keys = <String>[
  'shippingQuoteTitle',
  'shippingQuoteCostLabel',
  'shippingQuoteCostHint',
  'shippingQuoteCostInvalid',
  'shippingQuoteProvinceLabel',
  'shippingQuoteProvinceRequired',
  'shippingQuoteCityLabel',
  'shippingQuoteCityRequired',
  'shippingQuoteNoteLabel',
  'shippingQuoteNoteHint',
  'shippingQuoteInfo',
  'shippingQuoteSendToBuyer',
  'checkoutSelectAddressFirst',
  'checkoutShippingLoadFailedTitle',
  'checkoutCheckConnection',
  'checkoutAddressOutOfCoverage',
  'checkoutSellerNoShipping',
  'checkoutContactSellerOutOfCoverage',
  'checkoutContactSellerNoShipping',
  'contactSeller',
  'checkoutShippingQuoteTitle',
  'checkoutTransportLabel',
  'checkoutCourierLabel',
  'checkoutDestinationLabel',
  'checkoutShippingPackingLabel',
  'checkoutValidUntil',
  'checkoutQuoteExpired',
  'checkoutQuoteAddressMismatch',
];

void main() {
  test('shipping quote + checkout shipping own no hardcoded UI copy', () {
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

  test('every shipping 4b key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
