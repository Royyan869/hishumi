// AUCTION WINNER STATUS — SINGLE CARD + CLAIM DEADLINE DATE AUTHORITY GATE.
//
// Owner decision (convergence):
//   waitingSettlement/ended winner status renders EXACTLY once, in
//   AuctionCountdownTimer (status + winning amount + absolute deadline + BNR
//   consequence). AuctionBidPositionIndicator owns live bidder position only
//   (leading/outbid/noBid) and renders nothing for non-active states. The
//   private _SettlementWarningBanner is purged after its consequence copy
//   moved into the surviving timer card.
//
// Date authority:
//   Winner claim deadline renders through the canonical WibTime formatter
//   (Asia/Jakarta wall clock). The private unlocalized
//   `DateFormat('MMM dd, yyyy • HH:mm')` helper stays purged.
//
// Semantic field (unchanged):
//   auction.settlementDeadline = endTime + 24h
//   (backend Auction.SettlementDeadline derivation; absolute claim deadline
//   for auction winners — not relative time, not countdown family).
//
// Canonical WIB wall clock exposed by this gate:
//   UTC 05:00 → WIB 12:00 on the same calendar day.
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_bid.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_bid_position_indicator.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_countdown_timer.dart';
import 'package:hishumi/shared/utils/wib_time.dart';

const String _userId = 'winner-1';
const String _timerPath =
    'lib/domains/commerce/catalog/auction/presentation/widgets/detail/'
    'auction_countdown_timer.dart';
const String _indicatorPath =
    'lib/domains/commerce/catalog/auction/presentation/widgets/detail/'
    'auction_bid_position_indicator.dart';

/// endTime chosen so endTime + 24h lands at 12:00 WIB (05:00 UTC).
final DateTime _endTime = DateTime.utc(2024, 4, 30, 5, 0);
final DateTime _settlementDeadline = _endTime.add(
  const Duration(hours: 24),
); // 2024-05-01 05:00 UTC == 12:00 WIB
final String _canonicalDeadline = WibTime.formatDateTime(_settlementDeadline);

Auction _baseAuction({required AuctionStatus status}) => Auction(
  id: 'auction-claim-1',
  sellerId: 'seller-1',
  sellerUsername: 'seller_user',
  title: 'Sanke Auction',
  description: 'Auction with winner',
  koiDetails: const KoiDetails(
    variety: 'Kohaku',
    sizeInCm: 40,
    ageInMonths: 24,
    gender: 'male',
  ),
  openingBid: 1000000,
  currentBid: 1500000,
  bidIncrement: 50000,
  startTime: _endTime.subtract(const Duration(days: 1)),
  endTime: _endTime,
  status: status,
  winnerId: _userId,
  createdAt: _endTime.subtract(const Duration(days: 2)),
);

List<AuctionBid> _userBids() => <AuctionBid>[
  AuctionBid(
    id: 'bid-1',
    auctionId: 'auction-claim-1',
    bidderId: _userId,
    bidderUsername: 'winner_user',
    amount: 1500000,
    createdAt: _endTime.subtract(const Duration(hours: 1)),
  ),
];

Future<void> _pumpTimer(
  WidgetTester tester,
  Auction auction, {
  int? userHighestBid,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      theme: AppTheme.lightTheme,
      home: Scaffold(
        body: AuctionCountdownTimer(
          auction: auction,
          currentUserId: _userId,
          userHighestBid: userHighestBid,
          // Deterministic clock: keep the derived settlement deadline one
          // hour ahead so the canonical DD:HH:MM:SS countdown is visible.
          now: () => _settlementDeadline.subtract(const Duration(hours: 1)),
        ),
      ),
    ),
  );
  await tester.pump();
}

Future<void> _pumpIndicator(WidgetTester tester, Auction auction) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      theme: AppTheme.lightTheme,
      home: Scaffold(
        body: AuctionBidPositionIndicator(
          auction: auction,
          userBids: _userBids(),
          currentUserId: _userId,
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  group('Auction winner single card — WIB claim deadline', () {
    test('canonical WIB formatter renders the deadline in Asia/Jakarta', () {
      expect(_settlementDeadline, DateTime.utc(2024, 5, 1, 5, 0));
      expect(_canonicalDeadline, '01/05/2024 12:00 WIB');
      expect(WibTime.formatDateTime(_settlementDeadline), _canonicalDeadline);
    });

    testWidgets('waitingSettlement winner renders one complete timer card', (
      tester,
    ) async {
      await _pumpTimer(
        tester,
        _baseAuction(status: AuctionStatus.waitingSettlement),
      );

      expect(tester.takeException(), isNull);

      // Exactly one winner status presentation.
      expect(find.textContaining('Anda Menang'), findsOneWidget);
      // Relative settlement countdown.
      expect(find.textContaining('Harus diselesaikan dalam'), findsOneWidget);
      // Canonical four-segment countdown (one hour to the derived deadline).
      expect(
        tester
            .widget<Text>(find.textContaining('Harus diselesaikan dalam'))
            .data,
        'Harus diselesaikan dalam 00:01:00:00',
      );
      // Preserved facts: winning amount + absolute wall-clock deadline.
      expect(
        find.text(
          'Bid Menang: Rp 1.500.000 • Selesaikan sebelum: $_canonicalDeadline',
        ),
        findsOneWidget,
      );
      // Preserved consequence warning from the retired banner.
      expect(
        find.text('Jika tidak, Anda dapat dikenai pembatasan akun'),
        findsOneWidget,
      );

      // English month alternative from the purged local formatter must not.
      expect(find.textContaining('May 2024'), findsNothing);
    });

    testWidgets(
      'indicator renders no second winner card for waitingSettlement',
      (tester) async {
        await _pumpIndicator(
          tester,
          _baseAuction(status: AuctionStatus.waitingSettlement),
        );

        expect(tester.takeException(), isNull);
        expect(find.textContaining('Anda Menang'), findsNothing);
        expect(find.textContaining('Selesaikan sebelum'), findsNothing);
      },
    );

    testWidgets('active non-owner with own bid retains leading state', (
      tester,
    ) async {
      await _pumpIndicator(
        tester,
        _baseAuction(status: AuctionStatus.active).copyWith(viewerRank: 1),
      );

      expect(find.text('Kamu memimpin lelang'), findsOneWidget);
      expect(find.textContaining('Peringkat 1'), findsOneWidget);
      expect(find.textContaining('berubah'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets(
      'active non-owner outbid shows rank, never final-loss language',
      (tester) async {
        await _pumpIndicator(
          tester,
          _baseAuction(
            status: AuctionStatus.active,
          ).copyWith(winnerId: 'someone-else', viewerRank: 3),
        );

        expect(find.text('Kamu berada di peringkat 3'), findsOneWidget);
        expect(find.textContaining('Harga tertinggi saat ini'), findsOneWidget);
        expect(find.textContaining('lelang masih berjalan'), findsOneWidget);
        expect(find.text('Pasang Bid Lagi'), findsOneWidget);
        // Negative proof: no final-loss copy on an active run.
        expect(find.text('Ter-Lelang'), findsNothing);
        expect(find.text('Kamu telah dikalahkan'), findsNothing);
        expect(find.textContaining('Anda Menang'), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets('active outbid without rank falls back to temporary copy', (
      tester,
    ) async {
      await _pumpIndicator(
        tester,
        _baseAuction(
          status: AuctionStatus.active,
        ).copyWith(winnerId: 'someone-else'),
      );

      expect(find.text('Bid kamu telah terlewati'), findsOneWidget);
      expect(find.text('Ter-Lelang'), findsNothing);
      expect(find.text('Kamu telah dikalahkan'), findsNothing);
      expect(tester.takeException(), isNull);
    });

    testWidgets('indicator renders no second winner card for ended', (
      tester,
    ) async {
      await _pumpIndicator(tester, _baseAuction(status: AuctionStatus.ended));

      expect(tester.takeException(), isNull);
      expect(find.textContaining('Anda Menang'), findsNothing);
      expect(find.textContaining('Selesaikan sebelum'), findsNothing);
    });

    // ── Personal final result for losing bidders on ended runs ──────────────

    testWidgets(
      'ended sold, non-winner with rank shows personalized final result',
      (tester) async {
        await _pumpTimer(
          tester,
          _baseAuction(status: AuctionStatus.ended).copyWith(
            winnerId: 'someone-else',
            settlementMethod: AuctionSettlementMethod.bidWin,
            viewerRank: 2,
          ),
          userHighestBid: 1400000,
        );

        expect(find.text('Lelang telah berakhir'), findsOneWidget);
        expect(find.textContaining('Bid kamu: Rp 1.400.000'), findsOneWidget);
        expect(
          find.textContaining('Harga akhir: Rp 1.500.000'),
          findsOneWidget,
        );
        expect(find.textContaining('Peringkat kamu: 2'), findsOneWidget);
        // Generic card is replaced by the personal one.
        expect(find.text('Lelang Berakhir - Terjual'), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'ended Buy Now, non-winner with rank uses buyNowPrice, never rank line',
      (tester) async {
        // BeginBuyNowCommitment never rewrites currentBid — it still holds
        // the last accepted bid (1_500_000) and clears CurrentWinnerID.
        // The sale price is buyNowPrice (5_000_000). The personal card must
        // show the Buy Now price and must NOT show "Peringkat kamu" (a Buy
        // Now sale is not won by the top bidder). Fresh construction because
        // copyWith cannot null out winnerId.
        final buyNowEnded = Auction(
          id: 'auction-buy-now-ended',
          sellerId: 'seller-1',
          title: 'Buy Now Ended',
          description: 'Settled via Buy Now',
          koiDetails: const KoiDetails(
            variety: 'Kohaku',
            sizeInCm: 40,
            ageInMonths: 24,
            gender: 'male',
          ),
          openingBid: 1000000,
          currentBid: 1500000, // last accepted bid, NOT the sale price
          bidIncrement: 50000,
          buyNowPrice: 5000000,
          startTime: _endTime.subtract(const Duration(days: 1)),
          endTime: _endTime,
          status: AuctionStatus.ended,
          winnerId: null,
          settlementMethod: AuctionSettlementMethod.buyNow,
          viewerRank: 1,
          createdAt: _endTime.subtract(const Duration(days: 2)),
        );
        await _pumpTimer(tester, buyNowEnded, userHighestBid: 1400000);

        expect(find.text('Lelang telah berakhir'), findsOneWidget);
        expect(find.textContaining('Bid kamu: Rp 1.400.000'), findsOneWidget);
        // Sale price is buyNowPrice, NOT currentBid (1.500.000).
        expect(
          find.textContaining('Harga akhir: Rp 5.000.000'),
          findsOneWidget,
        );
        expect(find.textContaining('Harga akhir: Rp 1.500.000'), findsNothing);
        // Rank must not be attributed to a Buy Now outcome.
        expect(find.textContaining('Peringkat kamu'), findsNothing);
        // Never the winner card (no winner id on a Buy Now run).
        expect(find.textContaining('Anda Menang'), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets('ended sold, viewer without rank keeps generic Terjual card', (
      tester,
    ) async {
      await _pumpTimer(
        tester,
        _baseAuction(status: AuctionStatus.ended).copyWith(
          winnerId: 'someone-else',
          settlementMethod: AuctionSettlementMethod.bidWin,
        ),
      );

      expect(find.text('Lelang Berakhir - Terjual'), findsOneWidget);
      expect(find.text('Lelang telah berakhir'), findsNothing);
      expect(tester.takeException(), isNull);
    });

    testWidgets('ended without sale never fabricates a personal rank result', (
      tester,
    ) async {
      // Fresh construction: no winner, no settlement — outcome is
      // endedWithoutSale. A rank slot (if somehow present) must not
      // fabricate a personal sale result.
      final noSale = Auction(
        id: 'auction-no-sale',
        sellerId: 'seller-1',
        title: 'No Sale',
        description: 'Ended without sale',
        koiDetails: const KoiDetails(
          variety: 'Kohaku',
          sizeInCm: 40,
          ageInMonths: 24,
          gender: 'male',
        ),
        openingBid: 1000000,
        currentBid: 1000000,
        bidIncrement: 50000,
        startTime: _endTime.subtract(const Duration(days: 1)),
        endTime: _endTime,
        status: AuctionStatus.ended,
        winnerId: null,
        viewerRank: 1,
        createdAt: _endTime.subtract(const Duration(days: 2)),
      );
      await _pumpTimer(tester, noSale);

      expect(find.text('Lelang Berakhir - Tidak Ada Pemenang'), findsOneWidget);
      expect(find.text('Lelang telah berakhir'), findsNothing);
      expect(tester.takeException(), isNull);
    });

    test('timer source keeps the canonical date authority, no residue', () {
      final String source = File(
        _timerPath,
      ).readAsStringSync().replaceAll('\r\n', '\n');

      expect(source.contains('DateFormat('), isFalse);
      expect(source.contains('MMM dd, yyyy • HH:mm'), isFalse);
      expect(source.contains("import 'package:intl/intl.dart'"), isFalse);
      expect(source.contains('WibTime.formatDateTime(deadline)'), isTrue);
      expect(source.contains('AppFormatters'), isFalse);
      // Semantic family unchanged: absolute claim deadline, not relative.
      expect(source.contains('settlementDeadline'), isTrue);
    });

    test('indicator holds no second winner presentation authority', () {
      final String source = File(
        _indicatorPath,
      ).readAsStringSync().replaceAll('\r\n', '\n');

      expect(source.contains('Anda Menang'), isFalse);
      expect(source.contains('Selesaikan sebelum'), isFalse);
      expect(source.contains('notActive'), isFalse);
    });
  });
}
