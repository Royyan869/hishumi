import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_seller_settlement_monitor.dart';

final DateTime _baseNow = DateTime(2026, 1, 1, 12);

Auction _awaitingSettlement(DateTime endTime) {
  return Auction(
    id: 'auction-settlement-1',
    sellerId: 'seller-1',
    title: 'Settlement Countdown',
    description: 'Seller settlement migration proof',
    koiDetails: const KoiDetails(
      variety: 'Kohaku',
      sizeInCm: 40,
      ageInMonths: 24,
      gender: 'male',
    ),
    openingBid: 1000000,
    currentBid: 1000000,
    bidIncrement: 50000,
    startTime: endTime.subtract(const Duration(days: 1)),
    endTime: endTime,
    status: AuctionStatus.waitingSettlement,
    winnerId: 'winner-1',
    createdAt: endTime.subtract(const Duration(days: 2)),
  );
}

Future<void> _pump(
  WidgetTester tester,
  Auction auction, {
  required String currentUserId,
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
        body: AuctionSellerSettlementMonitor(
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
  testWidgets('seller settlement countdown ticks to end_at + 24h', (
    tester,
  ) async {
    var now = _baseNow;
    // end_at one hour ago => derived deadline is 23h ahead.
    final deadline = now.add(const Duration(hours: 23));

    await _pump(
      tester,
      _awaitingSettlement(now.subtract(const Duration(hours: 1))),
      currentUserId: 'seller-1',
      now: () => now,
    );

    expect(find.text('00:23:00:00 tersisa'), findsOneWidget);

    now = now.add(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('00:22:59:59 tersisa'), findsOneWidget);

    // Zero uses the canonical label and stops the ticker.
    now = deadline;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    expect(find.text('Berakhir 00:00:00:00'), findsOneWidget);
    await tester.pumpAndSettle();
  });

  testWidgets('settlement zero refreshes once with the deadline', (
    tester,
  ) async {
    var now = _baseNow;
    final endTime = now.subtract(const Duration(hours: 1));
    final deadline = endTime.add(const Duration(hours: 24));
    final refreshed = <DateTime>[];

    await _pump(
      tester,
      _awaitingSettlement(endTime),
      currentUserId: 'seller-1',
      now: () => now,
      onReachedZero: refreshed.add,
    );

    now = deadline;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    expect(refreshed, [deadline]);

    now = now.add(const Duration(minutes: 5));
    await tester.pump(const Duration(seconds: 5));
    await tester.pump();
    expect(refreshed, [deadline]);
    await tester.pumpAndSettle();
  });

  testWidgets('non-seller renders no settlement countdown', (tester) async {
    final now = _baseNow;
    await _pump(
      tester,
      _awaitingSettlement(now.subtract(const Duration(hours: 1))),
      currentUserId: 'buyer-1',
      now: () => now,
    );

    expect(find.byType(AuctionCountdown), findsNothing);
    expect(find.textContaining('tersisa'), findsNothing);
  });
}
