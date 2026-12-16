// Canonical auction viewer rank — cross-layer regression.
//
// Business truth:
//   - current_bid / bid_count / current_winner_id are GLOBAL auction facts.
//   - viewer_rank is VIEWER-SCOPED. A viewer with no bid must keep null from
//     the wire through DTO/mapper/entity/UI — never a fabricated rank 1.
//   - The live position banner and "Pasang Bid Lagi" CTA must not appear for
//     a viewer who has no bid, even when the auction has other bidders.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/auction_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/mappers/auction_mapper.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_bid.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_media_identity.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_bid_position_indicator.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_bid_section.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_viewer_capabilities.dart';

const String _viewerId = 'viewer-a';

Map<String, dynamic> _wirePayload({Object? viewerRank}) => {
  'id': 'auction-rank-1',
  'seller_id': 'seller-1',
  'product_id': 'product-1',
  'title': 'Kohaku Auction',
  'description': 'desc',
  'start_price': 10000,
  'bid_increment': 1000,
  'current_bid': 14000,
  'current_winner_id': 'leader-1',
  'bid_count': 4,
  'viewer_rank': viewerRank,
  'start_at': '2026-06-01T00:00:00Z',
  'end_at': '2026-06-02T00:00:00Z',
  'status': 'active',
  'created_at': '2026-06-01T00:00:00Z',
  'updated_at': '2026-06-01T00:10:00Z',
};

Auction _auction({
  int? viewerRank,
  String? winnerId,
  int currentBid = 14000,
  int bidCount = 4,
  CommerceViewerCapabilities? viewerCapabilities,
}) => Auction(
  id: 'auction-rank-1',
  sellerId: 'seller-1',
  sellerUsername: 'seller_user',
  title: 'Kohaku Auction',
  description: 'desc',
  koiDetails: const KoiDetails(
    variety: 'Kohaku',
    sizeInCm: 40,
    ageInMonths: 24,
    gender: 'male',
  ),
  openingBid: 10000,
  currentBid: currentBid,
  bidIncrement: 1000,
  startTime: DateTime(2026, 6, 1),
  endTime: DateTime(2026, 6, 2),
  status: AuctionStatus.active,
  winnerId: winnerId,
  bidCount: bidCount,
  viewerRank: viewerRank,
  viewerCapabilities: viewerCapabilities,
  createdAt: DateTime(2026, 6, 1),
);

AuctionBid _viewerBid({int amount = 12000}) => AuctionBid(
  id: 'bid-viewer',
  auctionId: 'auction-rank-1',
  bidderId: _viewerId,
  bidderUsername: 'viewer_user',
  amount: amount,
  createdAt: DateTime(2026, 6, 1, 1),
);

Future<void> _pumpIndicator(
  WidgetTester tester, {
  required Auction auction,
  List<AuctionBid> userBids = const [],
}) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      theme: AppTheme.lightTheme,
      home: Scaffold(
        body: AuctionBidPositionIndicator(
          auction: auction,
          userBids: userBids,
          currentUserId: _viewerId,
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  group('viewer_rank wire → DTO → entity', () {
    test('null stays null (no fabricated rank 1)', () {
      final dto = AuctionDto.fromJson(_wirePayload(viewerRank: null));
      expect(dto.viewerRank, isNull);

      final auction = AuctionMapper.toEntity(dto);
      expect(auction.viewerRank, isNull);
      // Global auction facts are unaffected by the viewer rank being null.
      expect(auction.currentBid, 14000);
      expect(auction.bidCount, 4);
      expect(auction.winnerId, 'leader-1');
    });

    test('missing viewer_rank stays null', () {
      final payload = _wirePayload()..remove('viewer_rank');
      final dto = AuctionDto.fromJson(payload);
      expect(dto.viewerRank, isNull);
      expect(AuctionMapper.toEntity(dto).viewerRank, isNull);
    });

    test('rank 1 is carried unchanged for the real leader', () {
      final dto = AuctionDto.fromJson(_wirePayload(viewerRank: 1));
      expect(dto.viewerRank, 1);
      expect(AuctionMapper.toEntity(dto).viewerRank, 1);
    });
  });

  group('bid position indicator is viewer-specific', () {
    testWidgets(
      'no-bid viewer sees "Belum Bid", never rank 1 or bid-again CTA',
      (tester) async {
        await _pumpIndicator(tester, auction: _auction(winnerId: 'leader-1'));

        expect(find.text('Belum Bid'), findsOneWidget);
        expect(find.textContaining('Kamu berada di peringkat'), findsNothing);
        expect(find.text('Kamu memimpin lelang'), findsNothing);
        expect(find.text('Pasang Bid Lagi'), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets('trailing bidder sees their real rank and CTA', (tester) async {
      await _pumpIndicator(
        tester,
        auction: _auction(winnerId: 'leader-1', viewerRank: 3),
        userBids: [_viewerBid()],
      );

      expect(find.text('Kamu berada di peringkat 3'), findsOneWidget);
      expect(find.text('Pasang Bid Lagi'), findsOneWidget);
      expect(find.textContaining('Harga tertinggi saat ini'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('auction leader sees the leadership banner', (tester) async {
      await _pumpIndicator(
        tester,
        auction: _auction(winnerId: _viewerId, viewerRank: 1),
        userBids: [_viewerBid(amount: 14000)],
      );

      expect(find.text('Kamu memimpin lelang'), findsOneWidget);
      expect(find.textContaining('Peringkat 1'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets(
      'global price and bid count still render while viewer_rank is null',
      (tester) async {
        await tester.pumpWidget(
          MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            theme: AppTheme.lightTheme,
            home: Scaffold(
              body: AuctionBidSection(auction: _auction(currentBid: 14000)),
            ),
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('Bid Saat Ini'), findsOneWidget);
        expect(find.text('Rp 14.000'), findsOneWidget);
        expect(find.text('Jumlah Bid'), findsOneWidget);
        expect(find.text('4'), findsOneWidget);
      },
    );
  });

  group('polling snapshot fingerprint is viewer-scoped', () {
    test('a viewer-rank change is never suppressed as a duplicate', () {
      final noBid = _auction(winnerId: 'leader-1');
      final leader = _auction(winnerId: 'leader-1', viewerRank: 1);

      expect(
        auctionSnapshotFingerprint(noBid),
        isNot(auctionSnapshotFingerprint(leader)),
      );
    });

    test('a viewer-capability change is never suppressed as a duplicate', () {
      const canBid = CommerceViewerCapabilities(
        role: 'buyer',
        canManage: false,
        canEdit: false,
        canPromote: false,
        canChat: true,
        canNegotiate: false,
        canBuy: true,
        canBid: true,
        canBuyNow: false,
      );
      const cannotBid = CommerceViewerCapabilities(
        role: 'buyer',
        canManage: false,
        canEdit: false,
        canPromote: false,
        canChat: true,
        canNegotiate: false,
        canBuy: true,
        canBid: false,
        canBuyNow: false,
      );

      expect(
        auctionSnapshotFingerprint(
          _auction(winnerId: 'leader-1', viewerCapabilities: canBid),
        ),
        isNot(
          auctionSnapshotFingerprint(
            _auction(winnerId: 'leader-1', viewerCapabilities: cannotBid),
          ),
        ),
      );
    });
  });
}
