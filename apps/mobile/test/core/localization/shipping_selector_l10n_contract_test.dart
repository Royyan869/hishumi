// SELLER SHIPPING SELECTOR / PRODUCT EDITOR / QUOTE INTENT — NEGATIVE CONTRACT.
//
// Scope 4 shipping batch 4a-1. These surfaces own UI copy through the
// localization catalog only. This gate fails if a migrated literal returns, or
// if a catalog key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/commerce/transaction/shipping/presentation/widgets/seller_shipping_options_selector.dart',
  'lib/domains/commerce/transaction/shipping/presentation/widgets/seller_product_shipping_editor.dart',
  'lib/domains/commerce/transaction/shipping/presentation/shipping_quote_intent.dart',
];

const _forbiddenLiterals = <String>[
  "'Atur Pengiriman'",
  "'Memuat opsi pengiriman...'",
  "'Gagal memuat opsi pengiriman.'",
  "'Coba Lagi'",
  "'Belum Ada Opsi Pengiriman'",
  "'Opsi pengiriman bersifat opsional.",
  "'catatan ",
  "' provinsi, ",
  "'batalkan pilihan opsi pengiriman ini'",
  "'pilih opsi pengiriman ini'",
  "'Catatan: '",
  "'Pilih opsi pengiriman yang berlaku untuk produk ini.",
  "'Gagal memuat pengaturan pengiriman.'",
  "'Simpan Pengiriman'",
  "'Pengaturan pengiriman disimpan'",
  "'Penawaran ongkir hanya dapat dibuat",
  "'Penawaran ongkir lelang hanya dapat dibuat",
  "'Chat ini bukan dengan pemenang lelang",
  "'For Sale untuk penawaran ongkir ini tidak ditemukan.'",
  "'Kamu tidak berwenang membuat penawaran ongkir",
  "'Data penawaran ongkir tidak valid.",
  "'Gagal mengirim penawaran ongkir. Coba lagi.'",
  "'Produk belum siap untuk penawaran ongkir ini'",
  "'Penawaran ongkir terkirim'",
];

const _keys = <String>[
  'manageShipping',
  'loadingShippingOptions',
  'shippingOptionsLoadFailed',
  'noShippingOptionsTitle',
  'noShippingOptionsBody',
  'shippingNoteLabel',
  'shippingCoverageSummary',
  'shippingCoverageSemantic',
  'selectShippingOptionHint',
  'deselectShippingOptionHint',
  'productShippingHint',
  'productShippingLoadFailed',
  'shippingSettingsSaved',
  'saveShipping',
  'shippingQuoteForSaleNotEligible',
  'shippingQuoteAuctionNotEligible',
  'shippingQuoteRecipientMismatch',
  'shippingQuoteForSaleNotFound',
  'shippingQuoteForbidden',
  'shippingQuoteBadRequest',
  'shippingQuoteCreateFailed',
  'shippingQuoteProductNotReady',
  'shippingQuoteSent',
];

void main() {
  test('seller shipping surfaces own no hardcoded UI copy', () {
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

  test('every shipping key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
