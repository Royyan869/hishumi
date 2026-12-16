// Seller Relist Screen — Publish CTA timing gate.
//
// EXECUTABLE PROOF IN THIS FILE (runtime, real UI):
//   - with no end chosen the `Relist & Tayangkan` CTA is disabled (tap no-op);
//   - choosing a valid end through the REAL pickers enables the CTA and the
//     tap reaches the notifier exactly once;
//   - a scheduled end that is valid for its scheduled start becomes invalid
//     when the mode switches to "now": the CTA disables again, the inline
//     timing error surfaces, and the seller's end is NOT silently cleared.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_notifier.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_state.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/screens/seller_auction_relist_screen.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart'
    show VarietyMasterDto;
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart'
    show masterVarietiesProvider;
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/utils/wib_time.dart';

/// Counts `relistAuction` invocations — proves the CTA gate holds the submit
/// before any backend mutation attempt.
class _CountingRelistNotifier extends AuctionNotifier {
  int relistCalls = 0;

  @override
  AuctionNotifierState build() => const AuctionNotifierState();

  @override
  Future<bool> relistAuction({
    required String auctionId,
    required String title,
    required String description,
    required int openingBid,
    required int bidIncrement,
    int? buyNowPrice,
    required String startMode,
    DateTime? scheduledStartAt,
    required DateTime endAt,
    String? varietyId,
    String? varietyCustom,
  }) async {
    relistCalls++;
    return false;
  }
}

Auction _endedAuction() {
  final now = DateTime.now().toUtc();
  return Auction(
    id: 'auction-1',
    sellerId: 'seller-1',
    title: 'Kohaku 45cm',
    description: 'Relist timing gate probe',
    koiDetails: const KoiDetails(
      variety: 'Kohaku',
      sizeInCm: 45,
      ageInMonths: 12,
      gender: 'male',
    ),
    openingBid: 100000,
    currentBid: 0,
    bidIncrement: 10000,
    startTime: now.subtract(const Duration(days: 4)),
    endTime: now.subtract(const Duration(days: 1)),
    status: AuctionStatus.ended,
    createdAt: now.subtract(const Duration(days: 5)),
  );
}

Future<_CountingRelistNotifier> _pumpRelist(WidgetTester tester) async {
  final notifier = _CountingRelistNotifier();
  await tester.binding.setSurfaceSize(const Size(800, 1800));
  addTearDown(() => tester.binding.setSurfaceSize(null));

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        auctionNotifierProvider.overrideWith(() => notifier),
        masterVarietiesProvider.overrideWith(
          (ref) async => const [
            VarietyMasterDto(
              id: 'master-1',
              slug: 'kohaku',
              displayName: 'Kohaku',
            ),
          ],
        ),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: SellerAuctionRelistScreen(auction: _endedAuction()),
      ),
    ),
  );
  await tester.pumpAndSettle();
  return notifier;
}

Finder _cta() => find.widgetWithText(FilledButton, 'Relist & Tayangkan');

Future<void> _scrollIntoView(WidgetTester tester, Finder target) async {
  await tester.ensureVisible(target.first);
  await tester.pumpAndSettle();
}

bool _ctaEnabled(WidgetTester tester) =>
    tester.widget<FilledButton>(_cta()).onPressed != null;

/// Advances the OPEN Material date picker to [target]'s month and taps its day
/// cell. Handles the 0..1 month shift a multi-day span can cross.
Future<void> _selectCalendarDay(
  WidgetTester tester,
  DateTime initial,
  DateTime target,
) async {
  final months =
      (target.year - initial.year) * 12 + (target.month - initial.month);
  final icon = months >= 0 ? Icons.chevron_right : Icons.chevron_left;
  for (var i = 0; i < months.abs(); i++) {
    await tester.tap(find.byIcon(icon));
    await tester.pumpAndSettle();
  }
  await tester.tap(find.text('${target.day}').last);
  await tester.pumpAndSettle();
}

Future<void> _scrollWheelToEnd(WidgetTester tester, Finder wheel) async {
  final controller = tester.widget<ListWheelScrollView>(wheel).controller;
  (controller as FixedExtentScrollController).jumpToItem(100000);
  await tester.pumpAndSettle();
}

void main() {
  group('SellerAuctionRelistScreen Publish CTA timing gate', () {
    testWidgets('no end chosen keeps the CTA disabled — tap is a no-op', (
      tester,
    ) async {
      final notifier = await _pumpRelist(tester);

      await _scrollIntoView(tester, _cta());
      expect(_ctaEnabled(tester), isFalse);
      await tester.tap(_cta(), warnIfMissed: false);
      await tester.pumpAndSettle();

      expect(notifier.relistCalls, 0);
      expect(tester.takeException(), isNull);
    });

    testWidgets('a valid end picked through the dialogs enables the CTA', (
      tester,
    ) async {
      final notifier = await _pumpRelist(tester);

      await _scrollIntoView(
        tester,
        find.text('Pilih waktu berakhir (WIB)', skipOffstage: false),
      );
      await tester.tap(find.text('Pilih waktu berakhir (WIB)'));
      await tester.pumpAndSettle();
      // Accept the suggested calendar date, then the suggested wheel time
      // (previous 3-day run clamped to the 96-hour bound → valid).
      await tester.tap(find.text('OKE').last);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Simpan'));
      await tester.pumpAndSettle();

      await _scrollIntoView(tester, find.textContaining('Durasi:'));
      expect(find.textContaining('Durasi:'), findsOneWidget);
      expect(
        find.text('Durasi lelang maksimal 4 hari.'),
        findsNothing,
      );
      // Permanent helper copy: max 4 days, up to 23:59 on the last date.
      expect(
        find.text(
          'Durasi lelang maksimal 4 hari. Kamu dapat memilih waktu berakhir hingga pukul 23:59 pada tanggal terakhir yang tersedia.',
        ),
        findsOneWidget,
      );

      await _scrollIntoView(tester, _cta());
      expect(_ctaEnabled(tester), isTrue);
      await tester.tap(_cta());
      await tester.pumpAndSettle();
      expect(notifier.relistCalls, 1);
      expect(tester.takeException(), isNull);
    });

    testWidgets(
      'scheduled end valid for its start disables the CTA after switching to now',
      (tester) async {
        final notifier = await _pumpRelist(tester);
        final nowUtc = DateTime.now().toUtc();

        // Scheduled start 2 days ahead (deterministic calendar navigation).
        await tester.tap(find.text('Jadwalkan'));
        await tester.pumpAndSettle();
        final seed = WibTime.fromInstant(nowUtc.add(const Duration(hours: 1)));
        final targetSeed = WibTime.fromInstant(
          nowUtc.add(const Duration(days: 2)),
        );
        await tester.tap(find.text('Pilih waktu mulai (WIB)'));
        await tester.pumpAndSettle();
        await _selectCalendarDay(
          tester,
          DateTime(seed.year, seed.month, seed.day),
          DateTime(targetSeed.year, targetSeed.month, targetSeed.day),
        );
        await tester.tap(find.text('OKE').last);
        await tester.pumpAndSettle();
        await tester.tap(find.text('Simpan'));
        await tester.pumpAndSettle();

        // End on the last calendar date (start date + 3) at max wheel time.
        final startDay = DateTime(
          targetSeed.year,
          targetSeed.month,
          targetSeed.day,
        );
        final lastDate = AuctionTimingRules.maxCalendarDate(
          year: startDay.year,
          month: startDay.month,
          day: startDay.day,
        );
        await _scrollIntoView(
          tester,
          find.text('Pilih waktu berakhir (WIB)', skipOffstage: false),
        );
        await tester.tap(find.text('Pilih waktu berakhir (WIB)'));
        await tester.pumpAndSettle();
        await _selectCalendarDay(tester, startDay, lastDate);
        await tester.tap(find.text('OKE').last);
        await tester.pumpAndSettle();
        await _scrollWheelToEnd(tester, find.byType(ListWheelScrollView).first);
        await _scrollWheelToEnd(tester, find.byType(ListWheelScrollView).last);
        await tester.tap(find.text('Simpan'));
        await tester.pumpAndSettle();

        // Valid while scheduled: preview, no error, CTA enabled.
        await _scrollIntoView(tester, find.textContaining('Durasi:'));
        expect(find.textContaining('Durasi:'), findsOneWidget);
        expect(
          find.text('Durasi lelang maksimal 4 hari.'),
          findsNothing,
        );
        await _scrollIntoView(tester, _cta());
        expect(_ctaEnabled(tester), isTrue);

        // Switch to "now": the SAME end is ~5 days away → invalid.
        await tester.tap(find.text('Mulai Sekarang'));
        await tester.pumpAndSettle();
        await _scrollIntoView(
          tester,
          find.text('Durasi lelang maksimal 4 hari.'),
        );
        expect(
          find.text('Durasi lelang maksimal 4 hari.'),
          findsOneWidget,
        );
        // The seller's end was NOT silently cleared or moved.
        expect(find.textContaining('Berakhir:'), findsOneWidget);
        await _scrollIntoView(tester, _cta());
        expect(_ctaEnabled(tester), isFalse);
        await tester.tap(_cta(), warnIfMissed: false);
        await tester.pumpAndSettle();
        expect(notifier.relistCalls, 0);
        expect(tester.takeException(), isNull);
      },
    );
  });
}
