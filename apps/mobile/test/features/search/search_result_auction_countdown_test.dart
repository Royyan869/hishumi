import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/features/search/search/presentation/widgets/search_result_extra_info.dart';
import 'package:hishumi/generated/app_localizations.dart';

final DateTime _baseNow = DateTime.utc(2026, 1, 1, 12);

SearchResult _auction({
  required DateTime endAt,
  DateTime? startAt,
  String status = 'active',
  Map<String, Object?> extraMetadata = const {},
}) {
  return SearchResult(
    id: 'auction-1',
    type: SearchResultType.auction,
    title: 'Auction',
    metadata: {
      'status': status,
      'endAt': endAt.toIso8601String(),
      if (startAt != null) 'startAt': startAt.toIso8601String(),
      'price': 1500000,
      'currentBid': 1500000,
      'bidCount': 3,
      ...extraMetadata,
    },
    createdAt: DateTime.utc(2026, 1, 1),
  );
}

Future<void> _pump(
  WidgetTester tester,
  SearchResult result, {
  required DateTime Function() now,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      theme: AppTheme.lightTheme,
      home: Scaffold(
        body: SearchResultExtraInfo(result: result, now: now),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  testWidgets('active auction renders DD:HH:MM:SS from endAt and ticks', (
    tester,
  ) async {
    var now = _baseNow;
    final endAt = now.add(
      const Duration(days: 2, hours: 3, minutes: 4, seconds: 5),
    );
    // Present but unused: an active row must never count to start_at.
    final startAt = now.add(const Duration(days: 5));

    await _pump(
      tester,
      _auction(endAt: endAt, startAt: startAt),
      now: () => now,
    );

    expect(find.text('02:03:04:05'), findsOneWidget);
    expect(find.text('05:00:00:00'), findsNothing);
    expect(find.byType(AuctionCountdown), findsOneWidget);
    // The old English "Ends in …" label is gone.
    expect(find.textContaining('Ends in'), findsNothing);

    now = now.add(const Duration(seconds: 10));
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('02:03:03:55'), findsOneWidget);
  });

  testWidgets('countdown is not gated by the old 24h window', (tester) async {
    final now = _baseNow;
    final endAt = now.add(const Duration(hours: 49));

    await _pump(tester, _auction(endAt: endAt), now: () => now);

    // 49h = 2 days 1 hour.
    expect(find.text('02:01:00:00'), findsOneWidget);
    expect(find.byType(AuctionCountdown), findsOneWidget);
  });

  testWidgets('active zero shows Berakhir and stops the ticker', (
    tester,
  ) async {
    var now = _baseNow;
    final endAt = now.add(const Duration(seconds: 2));

    await _pump(tester, _auction(endAt: endAt), now: () => now);

    expect(find.text('00:00:00:02'), findsOneWidget);

    now = endAt;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    expect(find.text('Berakhir 00:00:00:00'), findsOneWidget);
    expect(find.text('Dimulai 00:00:00:00'), findsNothing);
    expect(find.byType(AuctionCountdown), findsOneWidget);
    // Only settles because the canonical ticker stopped at zero.
    await tester.pumpAndSettle();
  });

  testWidgets('scheduled counts to startAt with Dimulai dalam, never endAt', (
    tester,
  ) async {
    var now = _baseNow;
    final startAt = now.add(
      const Duration(days: 1, hours: 5, minutes: 6, seconds: 7),
    );
    final endAt = startAt.add(const Duration(days: 2));

    await _pump(
      tester,
      _auction(endAt: endAt, startAt: startAt, status: 'scheduled'),
      now: () => now,
    );

    expect(find.text('Dimulai dalam 01:05:06:07'), findsOneWidget);
    // Negative proof: the end_at distance (3d 5h 6m 7s) is never used.
    expect(find.text('03:05:06:07'), findsNothing);

    // Existing non-countdown chips survive.
    expect(find.text('Soon'), findsOneWidget);
    expect(find.text('Bid Rp 1.500.000'), findsOneWidget);
    expect(find.text('3'), findsOneWidget);

    now = now.add(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('Dimulai dalam 01:05:06:06'), findsOneWidget);
  });

  testWidgets('scheduled zero shows Dimulai and stops the ticker', (
    tester,
  ) async {
    var now = _baseNow;
    final startAt = now.add(const Duration(seconds: 2));
    final endAt = startAt.add(const Duration(days: 2));

    await _pump(
      tester,
      _auction(endAt: endAt, startAt: startAt, status: 'scheduled'),
      now: () => now,
    );

    expect(find.text('Dimulai dalam 00:00:00:02'), findsOneWidget);

    now = startAt;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    expect(find.text('Dimulai 00:00:00:00'), findsOneWidget);
    expect(find.text('Berakhir 00:00:00:00'), findsNothing);
    // Only settles because the canonical ticker stopped at zero.
    await tester.pumpAndSettle();
  });

  testWidgets('scheduled without a usable startAt renders no countdown', (
    tester,
  ) async {
    final now = _baseNow;
    final endAt = now.add(const Duration(hours: 2));

    // Missing start_at: never falls back to end_at.
    await _pump(
      tester,
      _auction(endAt: endAt, status: 'scheduled'),
      now: () => now,
    );
    expect(find.byType(AuctionCountdown), findsNothing);
    expect(find.text('02:00:00'), findsNothing);
    expect(find.text('Soon'), findsOneWidget);
    expect(find.text('Bid Rp 1.500.000'), findsOneWidget);

    // Malformed start_at is treated exactly like a missing one.
    await _pump(
      tester,
      _auction(
        endAt: endAt,
        status: 'scheduled',
        extraMetadata: {'startAt': 'not-a-date'},
      ),
      now: () => now,
    );
    expect(find.byType(AuctionCountdown), findsNothing);
    expect(find.text('Soon'), findsOneWidget);
  });

  testWidgets('terminal auction status renders no countdown', (tester) async {
    final now = _baseNow;

    await _pump(
      tester,
      _auction(
        endAt: now.subtract(const Duration(minutes: 5)),
        status: 'ended',
      ),
      now: () => now,
    );

    expect(find.byType(AuctionCountdown), findsNothing);
    expect(find.text('Ended'), findsOneWidget);
    expect(find.text('Bid Rp 1.500.000'), findsOneWidget);
  });

  testWidgets('non-auction rows render no countdown', (tester) async {
    final now = _baseNow;

    await _pump(
      tester,
      SearchResult(
        id: 'forsale-1',
        type: SearchResultType.forSale,
        title: 'For Sale',
        metadata: {
          'status': 'active',
          'endAt': now.add(const Duration(hours: 2)).toIso8601String(),
          'price': 500000,
        },
        createdAt: DateTime.utc(2026, 1, 1),
      ),
      now: () => now,
    );
    expect(find.byType(AuctionCountdown), findsNothing);
    expect(find.text('Rp 500.000'), findsOneWidget);
  });
}
