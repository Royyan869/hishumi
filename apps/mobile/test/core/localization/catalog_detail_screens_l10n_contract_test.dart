// CATALOG BATCH 3B (AUCTION DETAIL SCREEN + FOR SALE DETAIL SCREEN) —
// NEGATIVE CONTRACT.
//
// The two Catalog detail screens own copy through the localization catalog
// only, and money goes through the canonical formatter. This gate fails if a
// migrated literal returns, if the raw grouped-amount helper returns, or if a
// key disappears.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _auctionScreen =
    'lib/domains/commerce/catalog/auction/presentation/screens/auction_detail_screen.dart';
const _forSaleScreen =
    'lib/domains/commerce/catalog/for_sale/presentation/screens/for_sale_detail_screen.dart';

const _forbiddenLiterals = <String>[
  // Auction detail screen
  "'Auction Detail'",
  "'Gagal Memuat Lelang'",
  "'Koneksi Bermasalah'",
  "'Periksa koneksi internet Anda dan coba lagi.'",
  "'Akses Ditolak'",
  "'Anda tidak memiliki akses ke lelang ini.'",
  "'Lelang Telah Berakhir'",
  "'Lelang ini sudah berakhir dan tidak dapat diakses.'",
  "'Data belum bisa dimuat. Coba lagi nanti.'",
  "'Lelang Tidak Ditemukan'",
  "'Lelang ini mungkin telah dihapus atau ID tidak valid.'",
  "'Simpan'",
  "'Tersimpan'",
  "'Bagikan'",
  "'Current bid: Rp '",
  "'Verifikasi email Anda untuk menawar atau membeli.'",
  "'Bid berhasil! Rp '",
  "'Verifikasi email kamu diperlukan sebelum menempatkan bid.'",
  "'menempatkan bid'",
  "'Anda tidak dapat mengikuti lelang karena beberapa kali '",
  "'Anda sementara tidak dapat mengikuti lelang karena '",
  "'pelanggaran BNR.'",
  "'Akses Lelang Dibatasi'",
  "'Mengerti'",
  "'Gagal memasang bid. Coba lagi.'",
  "'Buy Now tidak tersedia'",
  "'Penjual tidak aktif — transaksi tidak dapat dilanjutkan'",
  "'Anda tidak dapat membeli lelang Anda sendiri'",
  "'Lelang sudah berakhir'",
  "'Lelang tidak aktif'",
  "'Anda bukan pemenang lelang ini'",
  "'Tidak dapat melanjutkan checkout. Lelang ini tidak terhubung ke produk.'",
  "'Lihat Lelang Lain'",
  // For Sale detail screen
  "'Detail For Sale'",
  "'Gagal Memuat For Sale'",
  "'For Sale Tidak Ditemukan'",
  "'For Sale ini mungkin telah dihapus atau ID tidak valid.'",
  "'Tidak dapat melaporkan For Sale milik sendiri'",
  "'Detail Produk'",
  "'Nego'",
  "'Status'",
  "'Habis'",
  "'Stok'",
  "' tersedia'",
  "'Tersisa 1'",
  "'Only 1 left'",
  "'Penawaran terkirim ke penjual'",
  "'Silakan masuk untuk mengirim penawaran'",
  "'Gagal mengirim penawaran'",
  "'Penawaran gagal. Coba lagi.'",
  "'Item sudah tidak tersedia untuk dibeli'",
  "'Chat'",
  "'Tawar'",
  "'Beli Sekarang'",
  // Money authority.
  'formatGroupedAmount',
];

const _keys = <String>[
  'commerceDetailLoadFailedBody',
  'savedLabel',
  'forSaleDetailTitle',
  'forSaleLoadFailedTitle',
  'forSaleNotFoundTitle',
  'forSaleNotFoundBody',
  'forSaleReportOwnError',
  'forSaleOutOfStock',
  'forSaleStockAvailable',
  'forSaleLastStock',
  'forSaleOfferSent',
  'forSaleOfferSignInRequired',
  'forSaleOfferFailed',
  'forSaleOfferFailedRetry',
  'forSaleUnavailable',
  'forSaleNegotiateAction',
  'forSaleBuyNowAction',
  'auctionDetailTitle',
  'auctionLoadFailedTitle',
  'auctionConnectionErrorTitle',
  'auctionConnectionErrorBody',
  'auctionAccessDeniedTitle',
  'auctionAccessDeniedBody',
  'auctionEndedAccessTitle',
  'auctionEndedAccessBody',
  'auctionNotFoundTitle',
  'auctionNotFoundBody',
  'auctionShareCurrentBid',
  'auctionEmailVerifyBid',
  'auctionBidSuccess',
  'auctionEmailVerifyBidError',
  'auctionActionPlaceBidDescription',
  'auctionBnrPermanentBody',
  'auctionBnrTempUntilBody',
  'auctionBnrTempBody',
  'auctionRestrictedTitle',
  'understoodAction',
  'auctionBidFailed',
  'auctionBuyNowUnavailable',
  'auctionSellerInactive',
  'auctionCannotBuyOwn',
  'auctionAlreadyEnded',
  'auctionNotActive',
  'auctionNotWinner',
  'auctionCheckoutNoProduct',
];

void main() {
  test('catalog detail screens own no hardcoded UI copy', () {
    final offenders = <String>[];
    for (final path in [_auctionScreen, _forSaleScreen]) {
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

  test('auction detail money goes through the canonical formatter', () {
    final source = File(_auctionScreen).readAsStringSync();
    expect(source, contains('CurrencyUtils.formatInt('));
    expect(source, isNot(contains('formatGroupedAmount')));
  });

  test('every catalog detail key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
