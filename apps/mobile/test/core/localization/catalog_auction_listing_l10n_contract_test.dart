// CATALOG BATCH 2B (SELLER AUCTIONS LIST + MY BIDS) — NEGATIVE CONTRACT.
//
// Both listing surfaces own UI copy through the localization catalog only, and
// money is rendered through the canonical formatter (never a hand-assembled
// `Rp` prefix). This gate fails if a migrated literal returns, if the raw
// grouped-amount helper returns to either screen, or if a key disappears.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/commerce/catalog/auction/presentation/screens/seller_auctions_screen.dart',
  'lib/domains/commerce/catalog/auction/presentation/screens/my_bids_screen.dart',
];

const _forbiddenLiterals = <String>[
  // Seller auctions list
  "'Lelang Saya'",
  "'Silakan login untuk melanjutkan.'",
  "'Segarkan'",
  "'Buat Lelang'",
  "'Batalkan lelang'",
  "'Batalkan lelang ini? Backend akan menentukan apakah tindakan ini diizinkan.'",
  "'Batalkan'",
  "'Batal'",
  "'Muat lebih banyak'",
  "'Bisa diedit'",
  "'Pengiriman bisa diubah'",
  "'Bisa direlist'",
  "'Butuh tindakan'",
  "'Lihat detail'",
  "'Edit'",
  "'Relist'",
  "'Harga awal Rp '",
  "'Terkini Rp '",
  "'Menunggu penyelesaian dari pemenang'",
  "'Kadaluarsa — jadwalkan ulang'",
  "'Dimulai '",
  "'Berakhir '",
  "'Selesaikan sebelum '",
  "'Riwayat '",
  // My Bids
  "'My Bids'",
  "'Belum ada lelang aktif yang kamu bid'",
  "'Auction yang kamu bid dan masih berjalan akan muncul di sini. '",
  "'Peringkat '",
  "'Bid saya '",
  "'Kamu memimpin'",
  "'Bid terlewati'",
  "'Menunggu Penyelesaian'",
  "'Kamu tidak menang'",
  "'Status tidak diketahui'",
  "'Sisa waktu'",
  // Money authority: never assemble the prefix by hand.
  'formatGroupedAmount',
];

const _keys = <String>[
  'sellerAuctionsTitle',
  'sellerAuctionsRefreshTooltip',
  'sellerAuctionsCreateAction',
  'sellerAuctionsCancelDialogTitle',
  'sellerAuctionsCancelDialogBody',
  'sellerAuctionsCancelAction',
  'sellerAuctionsLoadMore',
  'sellerAuctionsChipEditable',
  'sellerAuctionsChipShippingEditable',
  'sellerAuctionsChipRelistable',
  'sellerAuctionsChipNeedsAction',
  'sellerAuctionsMenuDetail',
  'sellerAuctionsMenuEdit',
  'sellerAuctionsMenuRelist',
  'sellerAuctionsOpeningBid',
  'sellerAuctionsCurrentBid',
  'sellerAuctionsWaitingWinner',
  'sellerAuctionsTimelineLapsed',
  'sellerAuctionsTimelineScheduled',
  'sellerAuctionsTimelineEnded',
  'sellerAuctionsTimelineSettleBefore',
  'sellerAuctionsTimelineHistory',
  'myBidsTitle',
  'myBidsEmptyTitle',
  'myBidsEmptySubtitle',
  'myBidsRank',
  'myBidsYourBid',
  'myBidsStatusLeading',
  'myBidsStatusOutbid',
  'myBidsStatusLost',
  'myBidsStatusUnknown',
  'auctionTimeLeft',
];

void main() {
  test('auction listing surfaces own no hardcoded UI copy', () {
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

  test('auction listing money goes through the canonical formatter', () {
    for (final path in _files) {
      final source = File(path).readAsStringSync();
      expect(
        source,
        contains('CurrencyUtils.formatInt('),
        reason: '$path must format money through CurrencyUtils',
      );
    }
  });

  test('every auction listing key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
