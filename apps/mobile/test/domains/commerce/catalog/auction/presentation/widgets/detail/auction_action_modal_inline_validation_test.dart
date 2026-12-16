import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_action_modal.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_viewer_capabilities.dart';

const _caps = CommerceViewerCapabilities(
  role: 'buyer',
  canManage: false,
  canEdit: false,
  canPromote: false,
  canChat: true,
  canNegotiate: false,
  canBuy: false,
  canBid: true,
  canBuyNow: false,
);

Auction _auction({required int currentBid, int increment = 50000}) {
  final now = DateTime.utc(2026, 1, 1);
  return Auction(
    id: 'auction-inline',
    sellerId: 'seller-1',
    title: 'Inline bid test',
    description: 'Test',
    koiDetails: const KoiDetails(
      variety: 'Kohaku',
      sizeInCm: 30,
      ageInMonths: 12,
      gender: 'male',
    ),
    openingBid: 100000,
    currentBid: currentBid,
    bidIncrement: increment,
    startTime: now,
    endTime: now.add(const Duration(days: 1)),
    status: AuctionStatus.active,
    viewerCapabilities: _caps,
    createdAt: now,
  );
}

Future<void> _pump(
  WidgetTester tester,
  Auction auction, {
  Key key = const ValueKey('modal'),
}) async {
  await tester.pumpWidget(
    ProviderScope(
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        theme: AppTheme.lightTheme,
        home: Scaffold(
          body: AuctionActionModal(
            key: key,
            auction: auction,
            onPlaceBid: (_) {},
            onBidPreflightCheck: (_) async => true,
            onBuyNow: () {},
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  testWidgets('inline minimum validation gates and recovers bid button', (
    tester,
  ) async {
    await _pump(tester, _auction(currentBid: 200000));
    final input = find.byType(TextField);
    final button = find.widgetWithText(ElevatedButton, 'Pasang Bid');

    expect(tester.widget<ElevatedButton>(button).onPressed, isNotNull);

    await tester.enterText(input, '240000');
    await tester.pump();
    expect(
      find.text('Bid di bawah minimum. Masukkan minimal Rp 250.000.'),
      findsOneWidget,
    );
    expect(tester.widget<ElevatedButton>(button).onPressed, isNull);

    await tester.enterText(input, '250000');
    await tester.pump();
    expect(find.textContaining('Bid di bawah minimum'), findsNothing);
    expect(tester.widget<ElevatedButton>(button).onPressed, isNotNull);

    await tester.enterText(input, '260000');
    await tester.pump();
    expect(find.textContaining('Bid di bawah minimum'), findsNothing);
    expect(tester.widget<ElevatedButton>(button).onPressed, isNotNull);

    await tester.enterText(input, '');
    await tester.pump();
    expect(tester.widget<ElevatedButton>(button).onPressed, isNull);
  });

  testWidgets('invalid input cannot submit and minimum changes revalidate', (
    tester,
  ) async {
    await _pump(tester, _auction(currentBid: 200000));
    final input = find.byType(TextField);
    final button = find.widgetWithText(ElevatedButton, 'Pasang Bid');

    await tester.enterText(input, 'abc');
    await tester.pump();
    expect(tester.widget<ElevatedButton>(button).onPressed, isNull);

    await tester.enterText(input, '250000');
    await tester.pump();
    await _pump(
      tester,
      _auction(currentBid: 250000),
      key: const ValueKey('modal'),
    );
    expect(
      find.text('Bid di bawah minimum. Masukkan minimal Rp 300.000.'),
      findsOneWidget,
    );
    expect(tester.widget<ElevatedButton>(button).onPressed, isNull);
  });
}
