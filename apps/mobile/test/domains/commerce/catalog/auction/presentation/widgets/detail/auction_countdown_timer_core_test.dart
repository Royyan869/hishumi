import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_countdown_timer.dart';

final DateTime _baseNow = DateTime(2026, 1, 1, 12);

Auction _auction({
  required AuctionStatus status,
  required DateTime startTime,
  required DateTime endTime,
  String? winnerId,
}) {
  return Auction(
    id: 'auction-countdown-1',
    sellerId: 'seller-1',
    title: 'Canonical Countdown',
    description: 'Countdown migration proof',
    koiDetails: const KoiDetails(
      variety: 'Kohaku',
      sizeInCm: 40,
      ageInMonths: 24,
      gender: 'male',
    ),
    openingBid: 1000000,
    currentBid: 1000000,
    bidIncrement: 50000,
    startTime: startTime,
    endTime: endTime,
    status: status,
    winnerId: winnerId,
    createdAt: startTime.subtract(const Duration(days: 1)),
  );
}

Future<void> _pump(
  WidgetTester tester,
  Auction auction, {
  String? currentUserId,
  required DateTime Function() now,
  ValueChanged<DateTime>? onReachedZero,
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
          currentUserId: currentUserId,
          now: now,
          onCountdownReachedZero: onReachedZero,
        ),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  setUpAll(() async {
    await initializeDateFormatting('id');
  });

  testWidgets('active counts to end_at in DD:HH:MM:SS and ticks', (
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

    expect(find.text('Berakhir dalam'), findsOneWidget);
    expect(find.text('02:03:04:05'), findsOneWidget);

    // The value follows the clock, not a per-tick decrement.
    now = now.add(const Duration(seconds: 10));
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('02:03:03:55'), findsOneWidget);
  });

  testWidgets('scheduled counts to start_at, never end_at', (tester) async {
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
    );

    expect(find.text('Dimulai dalam'), findsOneWidget);
    expect(find.text('01:05:06:07'), findsOneWidget);
    // Negative proof: the end_at distance (3d 5h 6m 7s) is not rendered.
    expect(find.text('03:05:06:07'), findsNothing);

    now = now.add(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('01:05:06:06'), findsOneWidget);
  });

  testWidgets('scheduled zero shows Dimulai, never Berakhir', (tester) async {
    var now = _baseNow;
    final startTime = now.add(const Duration(seconds: 2));
    final endTime = startTime.add(const Duration(days: 2));
    final refreshed = <DateTime>[];

    await _pump(
      tester,
      _auction(
        status: AuctionStatus.scheduled,
        startTime: startTime,
        endTime: endTime,
      ),
      now: () => now,
      onReachedZero: refreshed.add,
    );

    expect(find.text('Dimulai dalam'), findsOneWidget);
    expect(find.text('00:00:00:02'), findsOneWidget);

    now = startTime;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    expect(find.text('00:00:00:00'), findsOneWidget);
    expect(find.text('Dimulai'), findsOneWidget);
    expect(find.text('Berakhir'), findsNothing);
    expect(refreshed, [startTime]);
    await tester.pumpAndSettle();
  });

  testWidgets('zero clamps, shows Berakhir and refreshes once per target', (
    tester,
  ) async {
    var now = _baseNow;
    final endTime = now.add(const Duration(seconds: 2));
    final refreshed = <DateTime>[];

    await _pump(
      tester,
      _auction(
        status: AuctionStatus.active,
        startTime: now.subtract(const Duration(days: 1)),
        endTime: endTime,
      ),
      now: () => now,
      onReachedZero: refreshed.add,
    );

    expect(find.text('00:00:00:02'), findsOneWidget);

    now = endTime;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    expect(find.text('00:00:00:00'), findsOneWidget);
    expect(find.text('Berakhir'), findsOneWidget);
    expect(refreshed, [endTime]);

    now = now.add(const Duration(seconds: 30));
    await tester.pump(const Duration(seconds: 5));
    await tester.pump();
    expect(refreshed, [endTime]);
    await tester.pumpAndSettle();
  });

  testWidgets('winner settlement counts to end_at + 24h', (tester) async {
    var now = _baseNow;
    final endTime = now;
    final deadline = endTime.add(const Duration(hours: 24));
    final refreshed = <DateTime>[];

    await _pump(
      tester,
      _auction(
        status: AuctionStatus.waitingSettlement,
        startTime: endTime.subtract(const Duration(days: 1)),
        endTime: endTime,
        winnerId: 'winner-1',
      ),
      currentUserId: 'winner-1',
      now: () => now,
      onReachedZero: refreshed.add,
    );

    expect(find.text('Harus diselesaikan dalam 01:00:00:00'), findsOneWidget);
    expect(refreshed, isEmpty);

    now = deadline;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    expect(find.text('Berakhir 00:00:00:00'), findsOneWidget);
    expect(refreshed, [deadline]);
    await tester.pumpAndSettle();
  });
}
