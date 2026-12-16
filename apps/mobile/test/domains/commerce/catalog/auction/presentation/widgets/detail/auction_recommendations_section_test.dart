// AUCTION RECOMMENDATIONS — bottom-spacing contract.
//
// The section is the LAST body content on the Auction detail. Its inter-section
// spacer (16 dp) must exist only BETWEEN two rendered recommendation blocks:
//   * both present → 16 dp between them;
//   * owner only   → no trailing spacer;
//   * similar only → no leading spacer;
//   * empty/loading/error → zero-height section (no phantom spacer).
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_recommendations_section.dart';
import 'package:hishumi/generated/app_localizations.dart';

Auction _auction(String id) {
  final DateTime now = DateTime.utc(2026, 1, 1);
  return Auction(
    id: id,
    sellerId: 'seller-$id',
    title: 'Auction $id',
    description: '',
    koiDetails: const KoiDetails(
      variety: 'Kohaku',
      ageInMonths: 12,
      gender: 'male',
    ),
    openingBid: 1000000,
    currentBid: 1000000,
    bidIncrement: 50000,
    startTime: now,
    endTime: now.add(const Duration(days: 1)),
    status: AuctionStatus.active,
    createdAt: now,
  );
}

Widget _host({
  required AsyncValue<List<Auction>> owner,
  required AsyncValue<List<Auction>> similar,
}) {
  return MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(
      body: SingleChildScrollView(
        child: AuctionRecommendationsSection(
          currentAuction: _auction('current'),
          ownerOtherAuctions: owner,
          similarAuctions: similar,
        ),
      ),
    ),
  );
}

void main() {
  testWidgets('both sections present: 16 dp between them', (tester) async {
    await tester.pumpWidget(
      _host(
        owner: AsyncValue<List<Auction>>.data(<Auction>[_auction('owner')]),
        similar: AsyncValue<List<Auction>>.data(<Auction>[_auction('similar')]),
      ),
    );
    await tester.pump();

    expect(find.text('Lelang Lainnya dari Penjual'), findsOneWidget);
    expect(find.text('Lelang Serupa'), findsOneWidget);
    expect(find.byType(ListView), findsNWidgets(2));

    final Rect ownerList = tester.getRect(find.byType(ListView).at(0));
    final Rect similarTitle = tester.getRect(find.text('Lelang Serupa'));
    expect(
      similarTitle.top - ownerList.bottom,
      closeTo(16, 0.01),
      reason: 'the inter-section spacer must be exactly 16 dp',
    );
  });

  testWidgets('owner section only: no trailing spacer', (tester) async {
    await tester.pumpWidget(
      _host(
        owner: AsyncValue<List<Auction>>.data(<Auction>[_auction('owner')]),
        similar: AsyncValue<List<Auction>>.data(const <Auction>[]),
      ),
    );
    await tester.pump();

    expect(find.text('Lelang Serupa'), findsNothing);
    expect(find.byType(ListView), findsOneWidget);

    final Rect section = tester.getRect(
      find.byType(AuctionRecommendationsSection),
    );
    final Rect ownerList = tester.getRect(find.byType(ListView));
    expect(
      section.bottom - ownerList.bottom,
      closeTo(0, 0.01),
      reason: 'owner-only section carried a trailing 16 dp spacer',
    );
  });

  testWidgets('similar section only: no leading spacer', (tester) async {
    await tester.pumpWidget(
      _host(
        owner: AsyncValue<List<Auction>>.data(const <Auction>[]),
        similar: AsyncValue<List<Auction>>.data(<Auction>[_auction('similar')]),
      ),
    );
    await tester.pump();

    expect(find.text('Lelang Lainnya dari Penjual'), findsNothing);
    expect(find.byType(ListView), findsOneWidget);

    final Rect section = tester.getRect(
      find.byType(AuctionRecommendationsSection),
    );
    final Rect similarTitle = tester.getRect(find.text('Lelang Serupa'));
    expect(
      similarTitle.top - section.top,
      closeTo(0, 0.01),
      reason: 'similar-only section carried a leading 16 dp spacer',
    );
  });

  testWidgets('empty/loading/error section contributes zero height', (
    tester,
  ) async {
    final List<AsyncValue<List<Auction>>> states = <AsyncValue<List<Auction>>>[
      AsyncValue<List<Auction>>.data(const <Auction>[]),
      const AsyncValue<List<Auction>>.loading(),
      AsyncValue<List<Auction>>.error('offline', StackTrace.empty),
    ];

    for (var i = 0; i < states.length; i++) {
      await tester.pumpWidget(
        KeyedSubtree(
          key: ValueKey<int>(i),
          child: _host(owner: states[i], similar: states[i]),
        ),
      );
      await tester.pump();

      expect(
        tester.getSize(find.byType(AuctionRecommendationsSection)).height,
        0,
        reason: 'state $i must not leave a phantom spacer',
      );
      expect(find.byType(ListView), findsNothing);
    }
  });
}
