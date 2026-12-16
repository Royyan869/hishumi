// CATALOG BATCH 3A (AUCTION DETAIL WIDGETS + SHARED PRODUCT DETAIL SECTION) —
// NEGATIVE CONTRACT.
//
// Detail widgets own copy through the localization catalog only, money goes
// through the canonical formatter, and the countdown core carries no baked
// ended label. This gate fails if a migrated literal returns, if the raw
// grouped-amount helper returns, or if a key disappears.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/commerce/catalog/auction/presentation/widgets/auction_card.dart',
  'lib/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart',
  'lib/domains/commerce/catalog/auction/presentation/widgets/detail/auction_action_modal.dart',
  'lib/domains/commerce/catalog/auction/presentation/widgets/detail/auction_bid_history.dart',
  'lib/domains/commerce/catalog/auction/presentation/widgets/detail/auction_bid_position_indicator.dart',
  'lib/domains/commerce/catalog/auction/presentation/widgets/detail/auction_bid_section.dart',
  'lib/domains/commerce/catalog/auction/presentation/widgets/detail/auction_countdown_timer.dart',
  'lib/domains/commerce/catalog/auction/presentation/widgets/detail/auction_detail_bottom_bar.dart',
  'lib/domains/commerce/catalog/auction/presentation/widgets/detail/auction_detail_handlers.dart',
  'lib/domains/commerce/catalog/auction/presentation/widgets/detail/auction_detail_info.dart',
  'lib/domains/commerce/catalog/auction/presentation/widgets/detail/auction_recommendations_section.dart',
  'lib/domains/commerce/catalog/auction/presentation/widgets/detail/auction_seller_settlement_monitor.dart',
  'lib/domains/commerce/catalog/shared/presentation/widgets/commerce_common_product_detail_section.dart',
];

const _forbiddenLiterals = <String>[
  // Auction card
  "'Dimulai dalam'",
  "'Sisa waktu'",
  "'Dimulai'",
  "'Berakhir'",
  "'Mulai Rp '",
  // Bid history / bid section
  "'Riwayat Bid (\$totalBids)'",
  "'Belum ada bid'",
  "'Open Bid'",
  "'Bid Increment'",
  "'Bid Saat Ini'",
  "'Buy Now'",
  "'Jumlah Bid'",
  // Bottom bar
  "'Klaim Sekarang'",
  "'Lelang Dibatalkan'",
  "'Terjual'",
  "'Tidak Ada Pemenang'",
  "'Lelang Kedaluarsa'",
  "'Pasang Bid'",
  "'Chat'",
  "'Lihat Lelang Lain'",
  // Cancel handler
  "'Batalkan Lelang'",
  "'Apakah Anda yakin ingin membatalkan lelang ini?'",
  "'Batalkan'",
  "'Batal'",
  // Info + recommendations
  "'Detail Produk'",
  "'Lelang Lainnya dari Penjual'",
  "'Lelang Serupa'",
  // Shared product detail section
  "'Varietas'",
  "'Ukuran'",
  "'Usia'",
  "'Kelamin'",
  "'Breeder'",
  "'Bloodline'",
  "'Sertifikat'",
  "'Deskripsi'",
  "'Waktu persiapan'",
  "'Estimasi siap kirim: '",
  "'Estimasi maksimal, penjual bisa kirim lebih cepat'",
  "' bulan'",
  // Action modal
  "'Tawar Lelang'",
  "'Nominal bid harus bilangan bulat rupiah (tanpa desimal).'",
  "'Bid di bawah minimum. Masukkan minimal Rp '",
  "'Bid minimum: Rp '",
  "'Konfirmasi Penawaran'",
  "'Kamu akan menawar sebesar'",
  "'Jika Anda menang dan tidak membayar, akun Anda dapat dibatasi'",
  "'Konfirmasi'",
  "'Bid Minimum'",
  "'Masukkan Jumlah Bid'",
  "'Buy Now - Rp '",
  // Bid position
  "'Kamu memimpin lelang'",
  "'Peringkat 1 — posisi masih bisa berubah sampai lelang berakhir'",
  "'Bid kamu saat ini adalah yang tertinggi — posisi masih bisa berubah'",
  "'Kamu berada di peringkat '",
  "'Bid kamu telah terlewati'",
  "'Harga tertinggi saat ini Rp '",
  "'Belum Bid'",
  "'Anda belum memasang bid pada lelang ini'",
  "'Bid: Rp '",
  "'Bid kamu: Rp '",
  "'Pasang Bid Lagi'",
  // Settlement monitor
  "'Pembeli'",
  "'Pemenang'",
  "'Harga Beli'",
  "'Bid'",
  "'Menunggu pembayaran dari pembeli'",
  "'Menunggu pembayaran dari pemenang'",
  "'Selesaikan sebelum:'",
  "'Pembayaran sedang diproses'",
  "'Lihat Pesanan'",
  "'tersisa'",
  "'Menunggu Pembayaran'",
  "'Pembayaran Diproses'",
  // Countdown timer
  "'Berakhir dalam'",
  "'Lelang ini telah dibatalkan oleh penjual'",
  "'🏆 Anda Menang!'",
  "'Harus diselesaikan dalam'",
  "'Bid Menang: Rp '",
  "'Jika tidak, Anda dapat dikenai pembatasan akun'",
  "'Pemenang sedang menyelesaikan pembayaran'",
  "'Selamat! Anda Menang! 🎉'",
  "'Menang di Rp '",
  "'Lelang telah berakhir'",
  "'Harga akhir: Rp '",
  "' — Peringkat kamu: '",
  "'Lelang Berakhir - Terjual'",
  "'Lelang ini telah terjual'",
  "'Lelang Berakhir - Tidak Ada Pemenang'",
  "'Lelang ini berakhir tanpa bid yang memenuhi syarat'",
  "'Lelang Kedaluwarsa'",
  "'Lelang ini tidak pernah tayang'",
  "'Lelang Berakhir'",
  // Money authority.
  'formatGroupedAmount',
];

const _keys = <String>[
  'auctionTimeLeft',
  'auctionTimeLeftShort',
  'auctionBidHistoryTitle',
  'auctionBidHistoryEmpty',
  'auctionOpenBidLabel',
  'auctionBidIncrementLabel',
  'auctionCurrentBidLabel',
  'auctionBuyNowLabel',
  'auctionBidCountLabel',
  'auctionClaimNow',
  'auctionMainActionCancelled',
  'auctionOutcomeSold',
  'auctionNoWinnerLabel',
  'auctionMainActionLapsed',
  'auctionPlaceBid',
  'auctionBrowseOther',
  'auctionCancelDialogTitle',
  'auctionCancelDialogBody',
  'commerceProductDetailTitle',
  'auctionOtherFromSeller',
  'auctionSimilar',
  'commerceDetailVariety',
  'commerceDetailSize',
  'commerceDetailAge',
  'commerceDetailGender',
  'commerceDetailPreparationTime',
  'commerceDetailReadyEstimate',
  'commerceDetailReadyNote',
  'auctionCountdownStartsIn',
  'auctionCountdownEndsIn',
  'auctionCountdownStarted',
  'auctionStartingBid',
  'auctionWinnerLabel',
  'auctionSettlementBuyPrice',
  'auctionSettlementBid',
  'auctionWaitingPaymentFromBuyer',
  'auctionWaitingPaymentFromWinner',
  'auctionSettleBeforeLabel',
  'auctionPaymentInProgress',
  'auctionPaymentProcessed',
  'auctionActionModalTitle',
  'auctionBidAmountIntegerError',
  'auctionBidBelowMinimum',
  'auctionBidMinimumInfo',
  'auctionBidConfirmTitle',
  'auctionBidConfirmIntro',
  'auctionBidConsequence',
  'auctionBidConfirmAction',
  'auctionBidMinimumLabel',
  'auctionBidAmountLabel',
  'auctionBuyNowAction',
  'auctionLeaderLabel',
  'auctionLeaderRankOneMessage',
  'auctionLeaderMessage',
  'auctionOutbidRank',
  'auctionOutbidMessage',
  'auctionOutbidHighest',
  'auctionNoBidLabel',
  'auctionNoBidMessage',
  'auctionYourBidLine',
  'auctionYourBidShort',
  'auctionBidAgain',
  'auctionCancelledBody',
  'auctionWinnerTitleTrophy',
  'auctionMustSettleWithin',
  'auctionWinnerDetail',
  'auctionWinnerWarning',
  'auctionWinnerPaying',
  'auctionWinnerTitle',
  'auctionWinnerAmountBody',
  'auctionEndedLabel',
  'auctionFinalPriceLine',
  'auctionFinalRankSuffix',
  'auctionEndedSoldTitle',
  'auctionEndedSoldBody',
  'auctionEndedNoWinnerTitle',
  'auctionEndedNoWinnerBody',
  'auctionLapsedTitle',
  'auctionLapsedBody',
  'auctionEndedTitle',
];

void main() {
  test('auction detail widgets own no hardcoded UI copy', () {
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

  test('detail money and countdown labels use canonical authorities', () {
    for (final path in _files) {
      final source = File(path).readAsStringSync();
      expect(
        source,
        isNot(contains('formatGroupedAmount')),
        reason: '$path must format money through CurrencyUtils',
      );
    }
    final core = File(
      'lib/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart',
    ).readAsStringSync();
    expect(core, contains('context.l10n.auctionStatusEnded'));
  });

  test('every auction detail key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
