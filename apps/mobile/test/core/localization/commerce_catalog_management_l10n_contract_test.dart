// COMMERCE BATCH 2B (AUCTION EDIT + MY FOR SALE + FOR-SALE SHIPPING + CARD BADGE)
// — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _auctionEdit =
    'lib/domains/commerce/catalog/auction/presentation/screens/'
    'seller_auction_edit_screen.dart';
const _myForSales =
    'lib/domains/commerce/catalog/for_sale/presentation/screens/'
    'my_for_sales_screen.dart';
const _forSaleShipping =
    'lib/domains/commerce/catalog/for_sale/presentation/screens/'
    'seller_for_sale_shipping_screen.dart';
const _forSaleCard =
    'lib/domains/commerce/catalog/for_sale/presentation/widgets/'
    'for_sale_card.dart';

const _files = <String, List<String>>{
  _auctionEdit: [
    "'Edit Lelang'",
    "'Anda tidak memiliki izin untuk mengedit lelang ini.'",
    "'Lelang pada status ini tidak dapat diubah.'",
    "'Hanya lelang terjadwal yang bisa diedit.'",
    "'Gagal menyimpan perubahan.'",
    "'Konten lelang hanya dapat diedit pada status terjadwal.'",
    "'Judul'",
    "'Judul wajib diisi'",
    "'Judul maksimal 200 karakter'",
    "'Deskripsi'",
    "'Deskripsi maksimal 5000 karakter'",
    "'Simpan Perubahan'",
    "'Konten, harga, dan hasil lelang tidak dapat diubah pada '",
    "'Produk untuk lelang ini tidak tersedia.'",
    "'Pengaturan Pengiriman'",
    "'Pilih opsi pengiriman yang berlaku untuk lelang ini. '",
  ],
  _myForSales: [
    "'For Sale Saya'",
    "'Login Diperlukan'",
    "'Silakan login untuk mengelola For Sale Anda'",
    "'Hapus For Sale'",
    "'Apakah Anda yakin ingin menghapus \"",
    "'Ya, Hapus'",
    "'Batal'",
    "'Gagal menghapus For Sale. Coba lagi.'",
    "'For Sale berhasil dihapus'",
    "'Dibuat ",
    "'Sisa stok: ",
    "'Unique'",
    "'Inventory'",
    "'Pengiriman'",
    "'Hapus'",
  ],
  _forSaleShipping: [
    "'Pengaturan Pengiriman'",
    "'For Sale tidak ditemukan atau bukan milik Anda.'",
    "'Produk untuk For Sale ini tidak tersedia.'",
    "'Hanya pengaturan pengiriman yang dapat diubah di sini.'",
    "'Opsi Pengiriman Produk'",
  ],
  _forSaleCard: ["'Nego'"],
};

const _keys = <String>[
  'auctionEditTitle',
  'auctionEditNoPermission',
  'auctionEditStatusLocked',
  'auctionEditScheduledOnly',
  'auctionUpdateFailed',
  'auctionEditContentScheduledOnly',
  'auctionEditSaveAction',
  'auctionEditImmutableNote',
  'auctionEditProductUnavailable',
  'auctionEditShippingHelper',
  'shippingSettingsTitle',
  'myForSalesScreenTitle',
  'myForSalesLoginTitle',
  'myForSalesLoginBody',
  'myForSaleDeleteTitle',
  'myForSaleDeleteMessage',
  'myForSaleDeleteConfirm',
  'myForSaleDeleteFailed',
  'myForSaleDeleted',
  'forSaleCreatedAt',
  'forSaleStockRemaining',
  'forSaleInventoryModelUnique',
  'forSaleInventoryModelInventory',
  'forSaleShippingNotFound',
  'forSaleShippingProductUnavailable',
  'forSaleShippingOnlyNote',
  'forSaleShippingOptionsTitle',
  'forSaleNegotiableBadge',
];

const _reusedKeys = <String>[
  'catalogCreateTitleLabel',
  'catalogCreateTitleRequired',
  'catalogCreateTitleMaxLength',
  'catalogCreateDescriptionLabel',
  'catalogCreateDescriptionMaxLength',
  'cancel',
  'shipping',
  'delete',
];

void main() {
  test('catalog management surfaces own no hardcoded UI copy', () {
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

  test('catalog management surfaces resolve copy through the catalog', () {
    for (final path in _files.keys) {
      expect(
        File(path).readAsStringSync(),
        contains('.l10n'),
        reason: '$path must read copy from context.l10n',
      );
    }
  });

  test('every catalog management key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in [..._keys, ..._reusedKeys]) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
