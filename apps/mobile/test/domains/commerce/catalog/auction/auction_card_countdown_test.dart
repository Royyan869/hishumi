import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_card.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';

final DateTime _baseNow = DateTime(2026, 1, 1, 12);

Auction _auction({
  required AuctionStatus status,
  required DateTime startTime,
  required DateTime endTime,
}) {
  return Auction(
    id: 'auction-card-1',
    sellerId: 'seller-1',
    sellerUsername: 'yayan',
    title: 'Canonical Card Countdown',
    description: 'Card countdown migration proof',
    koiDetails: const KoiDetails(
      variety: 'Kohaku',
      sizeInCm: 40,
      ageInMonths: 24,
      gender: 'male',
    ),
    openingBid: 1000000,
    currentBid: 1500000,
    bidIncrement: 50000,
    startTime: startTime,
    endTime: endTime,
    status: status,
    bidCount: 3,
    createdAt: startTime.subtract(const Duration(days: 1)),
  );
}

Future<void> _pump(
  WidgetTester tester,
  Auction auction, {
  required DateTime Function() now,
  double width = 220,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: Center(
          child: SizedBox(
            width: width,
            child: AuctionCard(auction: auction, onTap: () {}, now: now),
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  testWidgets('active card renders DD:HH:MM:SS and ticks from end_at', (
    tester,
  ) async {
    var now = _baseNow;
    final endTime = now.add(
      const Duration(days: 2, hours: 3, minutes: 4, seconds: 5),
    );

    await _pump(
      tester,
      _auction(
        status: AuctionStatus.active,
        startTime: now.subtract(const Duration(days: 1)),
        endTime: endTime,
      ),
      now: () => now,
    );

    expect(find.text('02:03:04:05'), findsOneWidget);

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
      _auction(
        status: AuctionStatus.active,
        startTime: now.subtract(const Duration(days: 1)),
        endTime: now.add(const Duration(hours: 2)),
      ),
      now: () => now,
    );

    final mediaRect = tester.getRect(find.byType(CommerceMarketplaceCardMedia));
    final badgeRect = tester.getRect(find.byType(CommerceMarketplaceCardBadge));

    expect(badgeRect.right, closeTo(mediaRect.right - 8, 0.6));
    expect(badgeRect.bottom, closeTo(mediaRect.bottom - 8, 0.6));
    expect(badgeRect.center.dx, greaterThan(mediaRect.center.dx));
    expect(badgeRect.center.dy, greaterThan(mediaRect.center.dy));
  });

  testWidgets('zero shows Berakhir, stops, and keeps a single countdown', (
    tester,
  ) async {
    var now = _baseNow;
    final endTime = now.add(const Duration(seconds: 2));

    await _pump(
      tester,
      _auction(
        status: AuctionStatus.active,
        startTime: now.subtract(const Duration(days: 1)),
        endTime: endTime,
      ),
      now: () => now,
    );

    expect(find.text('00:00:00:02'), findsOneWidget);

    now = endTime;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    expect(find.text('Berakhir 00:00:00:00'), findsOneWidget);
    expect(find.byType(AuctionCountdown), findsOneWidget);
    expect(find.byType(CommerceMarketplaceCardBadge), findsOneWidget);
    // Only settles because the canonical ticker stopped at zero.
    await tester.pumpAndSettle();
  });

  testWidgets('scheduled counts to start_at with Dimulai labels', (
    tester,
  ) async {
    var now = _baseNow;
    final startTime = now.add(
      const Duration(days: 1, hours: 5, minutes: 6, seconds: 7),
    );
    final endTime = startTime.add(const Duration(days: 2));

    await _pump(
      tester,
      _auction(
        status: AuctionStatus.scheduled,
        startTime: startTime,
        endTime: endTime,
      ),
      now: () => now,
      width: 320,
    );

    expect(find.text('Terjadwal'), findsOneWidget);
    expect(find.text('01:05:06:07'), findsOneWidget);

    final countdown = tester.widget<AuctionCountdown>(
      find.byType(AuctionCountdown),
    );
    expect(countdown.target, startTime);
    expect(countdown.label, 'Dimulai dalam');
    expect(countdown.endedLabel, 'Dimulai');

    // Negative proof: the end_at distance (3d 5h 6m 7s) is not used.
    expect(find.text('03:05:06:07'), findsNothing);

    now = now.add(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('01:05:06:06'), findsOneWidget);
  });

  testWidgets('scheduled zero shows Dimulai and keeps one countdown', (
    tester,
  ) async {
    var now = _baseNow;
    final startTime = now.add(const Duration(seconds: 2));
    final endTime = startTime.add(const Duration(days: 1));

    await _pump(
      tester,
      _auction(
        status: AuctionStatus.scheduled,
        startTime: startTime,
        endTime: endTime,
      ),
      now: () => now,
      width: 320,
    );

    expect(find.text('00:00:00:02'), findsOneWidget);

    now = startTime;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    expect(find.text('Dimulai 00:00:00:00'), findsOneWidget);
    expect(find.byType(AuctionCountdown), findsOneWidget);
    // Status chip + countdown badge, never a second countdown.
    expect(find.byType(CommerceMarketplaceCardBadge), findsNWidgets(2));
    await tester.pumpAndSettle();
  });

  testWidgets(
    'scheduled keeps Terjadwal bottom-left and countdown bottom-right',
    (tester) async {
      final now = _baseNow;
      final startTime = now.add(const Duration(hours: 3));
      final endTime = startTime.add(const Duration(days: 1));

      await _pump(
        tester,
        _auction(
          status: AuctionStatus.scheduled,
          startTime: startTime,
          endTime: endTime,
        ),
        now: () => now,
        width: 320,
      );

      final mediaRect = tester.getRect(
        find.byType(CommerceMarketplaceCardMedia),
      );
      final statusBadge = find.ancestor(
        of: find.text('Terjadwal'),
        matching: find.byType(CommerceMarketplaceCardBadge),
      );
      final countdownBadge = find.descendant(
        of: find.byType(AuctionCountdown),
        matching: find.byType(CommerceMarketplaceCardBadge),
      );

      expect(find.byType(AuctionCountdown), findsOneWidget);
      expect(statusBadge, findsOneWidget);
      expect(countdownBadge, findsOneWidget);

      final statusRect = tester.getRect(statusBadge);
      final countdownRect = tester.getRect(countdownBadge);
      expect(statusRect.left, closeTo(mediaRect.left + 8, 0.6));
      expect(statusRect.bottom, closeTo(mediaRect.bottom - 8, 0.6));
      expect(countdownRect.right, closeTo(mediaRect.right - 8, 0.6));
      expect(countdownRect.bottom, closeTo(mediaRect.bottom - 8, 0.6));
      expect(countdownRect.center.dx, greaterThan(mediaRect.center.dx));
    },
  );

  testWidgets('other statuses keep one status chip and no countdown', (
    tester,
  ) async {
    final now = _baseNow;
    await _pump(
      tester,
      _auction(
        status: AuctionStatus.ended,
        startTime: now.subtract(const Duration(days: 2)),
        endTime: now.subtract(const Duration(days: 1)),
      ),
      now: () => now,
    );

    expect(find.byType(AuctionCountdown), findsNothing);
    expect(find.text('Berakhir'), findsOneWidget);
    expect(find.byType(CommerceMarketplaceCardBadge), findsOneWidget);

    final mediaRect = tester.getRect(find.byType(CommerceMarketplaceCardMedia));
    final badgeRect = tester.getRect(find.byType(CommerceMarketplaceCardBadge));
    // Status chip keeps the shared bottom-left overlay slot.
    expect(badgeRect.left, closeTo(mediaRect.left + 8, 0.6));
    expect(badgeRect.bottom, closeTo(mediaRect.bottom - 8, 0.6));
  });
}
