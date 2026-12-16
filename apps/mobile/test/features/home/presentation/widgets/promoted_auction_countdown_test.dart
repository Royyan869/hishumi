import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/features/home/domain/entities/feed_item.dart';
import 'package:hishumi/features/home/presentation/providers/feed_renderers.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:visibility_detector/visibility_detector.dart';

final DateTime _baseNow = DateTime.utc(2026, 1, 1, 12);

FeedItem _promotedAuction(
  DateTime endAt, {
  String status = 'active',
  DateTime? startAt,
}) {
  return FeedItem(
    id: 'promo-auction-1',
    content: 'Promoted Auction',
    authorId: 'author-1',
    authorUsername: 'author',
    type: FeedItemType.promotedAuction,
    createdAt: DateTime.utc(2026, 1, 1),
    additionalData: {
      'contractId': 'pi-auction-1',
      'targetType': 'auction',
      'auctionId': 'auction-1',
      'title': 'Promoted Auction',
      'imageUrl': 'https://example.com/auction.jpg',
      'sellerUsername': 'seller_user',
      'sellerFarmName': 'Farm Name',
      'sellerLifecycle': 'active',
      'startPrice': 1000000,
      'currentBid': 1500000,
      'bidCount': 3,
      'status': status,
      if (startAt != null) 'startAt': startAt.toIso8601String(),
      'endAt': endAt.toIso8601String(),
    },
  );
}

Future<void> _pump(
  WidgetTester tester,
  FeedItem item, {
  required DateTime Function() now,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      child: MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: Center(
            child: SizedBox(
              width: 320,
              child: PromotedAuctionCard(item: item, now: now),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  setUp(() {
    // Flush VisibilityDetector's scheduled update deterministically so no
    // harness timer survives the test.
    VisibilityDetectorController.instance.updateInterval = Duration.zero;
  });

  testWidgets('promoted auction countdown uses DD:HH:MM:SS and ticks', (
    tester,
  ) async {
    var now = _baseNow;
    final endAt = now.add(
      const Duration(days: 2, hours: 3, minutes: 4, seconds: 5),
    );

    await _pump(tester, _promotedAuction(endAt), now: () => now);

    expect(find.text('02:03:04:05'), findsOneWidget);
    final countdown = tester.widget<AuctionCountdown>(
      find.byType(AuctionCountdown),
    );
    expect(countdown.target, endAt);
    expect(countdown.label, 'Sisa waktu');
    expect(countdown.endedLabel, 'Berakhir');
    // The old inline "tersisa" countdown is gone.
    expect(find.textContaining('tersisa'), findsNothing);

    now = now.add(const Duration(seconds: 10));
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('02:03:03:55'), findsOneWidget);
  });

  testWidgets('countdown sits at the bottom-right of the media frame', (
    tester,
  ) async {
    final now = _baseNow;
    await _pump(
      tester,
      _promotedAuction(now.add(const Duration(hours: 2))),
      now: () => now,
    );

    final mediaRect = tester.getRect(find.byType(CommerceMarketplaceCardMedia));
    final badgeRect = tester.getRect(find.byType(CommerceMarketplaceCardBadge));

    expect(badgeRect.right, closeTo(mediaRect.right - 8, 0.6));
    expect(badgeRect.bottom, closeTo(mediaRect.bottom - 8, 0.6));
    expect(badgeRect.center.dx, greaterThan(mediaRect.center.dx));
    expect(badgeRect.center.dy, greaterThan(mediaRect.center.dy));
  });

  testWidgets('zero shows Berakhir, stops, and leaves one countdown', (
    tester,
  ) async {
    var now = _baseNow;
    final endAt = now.add(const Duration(seconds: 2));

    await _pump(tester, _promotedAuction(endAt), now: () => now);

    expect(find.text('00:00:00:02'), findsOneWidget);

    now = endAt;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    expect(find.text('Berakhir 00:00:00:00'), findsOneWidget);
    expect(find.byType(AuctionCountdown), findsOneWidget);
    expect(find.byType(CommerceMarketplaceCardBadge), findsOneWidget);
    // Only settles because the canonical ticker stopped at zero.
    await tester.pumpAndSettle();
  });

  testWidgets('promo marker remains and there is no duplicate countdown', (
    tester,
  ) async {
    final now = _baseNow;
    await _pump(
      tester,
      _promotedAuction(now.add(const Duration(hours: 2))),
      now: () => now,
    );

    expect(find.text('Dipromosikan'), findsOneWidget);
    expect(find.byType(AuctionCountdown), findsOneWidget);
    expect(find.byType(CommerceMarketplaceCardBadge), findsOneWidget);
    expect(find.textContaining('tersisa'), findsNothing);
  });

  testWidgets('scheduled counts to startAt with Dimulai labels', (
    tester,
  ) async {
    var now = _baseNow;
    final startAt = now.add(
      const Duration(days: 1, hours: 5, minutes: 6, seconds: 7),
    );
    final endAt = startAt.add(const Duration(days: 2));

    await _pump(
      tester,
      _promotedAuction(endAt, status: 'scheduled', startAt: startAt),
      now: () => now,
    );

    expect(find.text('Dipromosikan'), findsOneWidget);
    expect(find.text('Dimulai dalam 01:05:06:07'), findsOneWidget);
    final countdown = tester.widget<AuctionCountdown>(
      find.byType(AuctionCountdown),
    );
    expect(countdown.target, startAt);
    expect(countdown.label, 'Dimulai dalam');
    expect(countdown.endedLabel, 'Dimulai');
    // Negative proof: the end_at distance (3d 5h 6m 7s) is not used.
    expect(find.text('03:05:06:07'), findsNothing);

    final mediaRect = tester.getRect(find.byType(CommerceMarketplaceCardMedia));
    final badgeRect = tester.getRect(find.byType(CommerceMarketplaceCardBadge));
    expect(badgeRect.right, closeTo(mediaRect.right - 8, 0.6));
    expect(badgeRect.bottom, closeTo(mediaRect.bottom - 8, 0.6));
    expect(find.byType(AuctionCountdown), findsOneWidget);

    now = now.add(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('Dimulai dalam 01:05:06:06'), findsOneWidget);
  });

  testWidgets('scheduled zero shows Dimulai and stops', (tester) async {
    var now = _baseNow;
    final startAt = now.add(const Duration(seconds: 2));
    final endAt = startAt.add(const Duration(days: 1));

    await _pump(
      tester,
      _promotedAuction(endAt, status: 'scheduled', startAt: startAt),
      now: () => now,
    );

    expect(find.text('Dimulai dalam 00:00:00:02'), findsOneWidget);

    now = startAt;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    expect(find.text('Dimulai 00:00:00:00'), findsOneWidget);
    expect(find.byType(AuctionCountdown), findsOneWidget);
    expect(find.byType(CommerceMarketplaceCardBadge), findsOneWidget);
    await tester.pumpAndSettle();
  });

  testWidgets('scheduled without startAt hides countdown, no endAt fallback', (
    tester,
  ) async {
    final now = _baseNow;
    await _pump(
      tester,
      _promotedAuction(now.add(const Duration(hours: 2)), status: 'scheduled'),
      now: () => now,
    );

    expect(find.byType(AuctionCountdown), findsNothing);
    expect(find.byType(CommerceMarketplaceCardBadge), findsNothing);
    expect(
      find.textContaining(RegExp(r'\d{2}:\d{2}:\d{2}:\d{2}')),
      findsNothing,
    );
  });

  testWidgets('other statuses render no countdown', (tester) async {
    final now = _baseNow;
    await _pump(
      tester,
      _promotedAuction(now.add(const Duration(hours: 2)), status: 'ended'),
      now: () => now,
    );

    expect(find.byType(AuctionCountdown), findsNothing);
    expect(find.byType(CommerceMarketplaceCardBadge), findsNothing);
  });
}
