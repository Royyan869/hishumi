// STAGE 4 — Marketplace Product identity presentation.
//
// Both channel cards must render Product identity from the canonical Product
// fields: title → `variety · size` (one compact row) → price. The variety is
// allowed to ellipsize; the size keeps its intrinsic width. Absent variety or
// size is never replaced by a synthetic label or value.
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_card.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/widgets/for_sale_card.dart';

const _cardWidth = 164.0;

ForSale _forSale({
  String? variety,
  double? sizeCm,
  String title = 'Showa Koi',
}) => ForSale(
  forSaleId: 'forSale-1',
  title: title,
  description: 'Premium showa',
  price: 1500000,
  stock: 1,
  inventoryModel: ForSaleInventoryModel.inventory,
  sellerId: 'seller-1',
  status: ForSaleStatus.active,
  visibility: ForSaleVisibility.public,
  variety: variety,
  sizeCm: sizeCm,
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
);

Auction _auction({String variety = 'Kohaku', double? sizeCm = 35}) => Auction(
  id: 'auction-1',
  sellerId: 'seller-1',
  title: 'Sanke Auction',
  description: 'Live auction',
  koiDetails: KoiDetails(
    variety: variety,
    sizeInCm: sizeCm,
    ageInMonths: 12,
    gender: 'unknown',
  ),
  openingBid: 1000000,
  currentBid: 1500000,
  bidIncrement: 50000,
  startTime: DateTime.utc(2026, 1, 1),
  endTime: DateTime.utc(2026, 1, 2),
  status: AuctionStatus.active,
  bidCount: 3,
  createdAt: DateTime.utc(2026, 1, 1),
);

Future<void> _pumpCard(WidgetTester tester, Widget card) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: Center(
          child: SizedBox(width: _cardWidth, child: card),
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void _expectSameRow(WidgetTester tester, String left, String right) {
  final leftCenter = tester.getCenter(find.text(left));
  final rightCenter = tester.getCenter(find.text(right));
  expect((leftCenter.dy - rightCenter.dy).abs(), lessThan(2));
  expect(leftCenter.dx, lessThan(rightCenter.dx));
}

void main() {
  group('ForSale card Product identity', () {
    testWidgets('master variety and size render on one row with price', (
      tester,
    ) async {
      await _pumpCard(
        tester,
        ForSaleCard(
          forSale: _forSale(variety: 'Kohaku', sizeCm: 42),
          onTap: () {},
        ),
      );

      expect(find.text('Kohaku'), findsOneWidget);
      expect(find.text('42 cm'), findsOneWidget);
      _expectSameRow(tester, 'Kohaku', '42 cm');
      expect(find.textContaining('Rp'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('custom variety and size render without master lookup', (
      tester,
    ) async {
      await _pumpCard(
        tester,
        ForSaleCard(
          forSale: _forSale(variety: 'Long Body', sizeCm: 35),
          onTap: () {},
        ),
      );

      expect(find.text('Long Body'), findsOneWidget);
      expect(find.text('35 cm'), findsOneWidget);
      _expectSameRow(tester, 'Long Body', '35 cm');
      expect(tester.takeException(), isNull);
    });

    testWidgets('long variety ellipsizes while size stays fully readable', (
      tester,
    ) async {
      const longVariety =
          'Sankei Kohaku Gin Rin Kanoko Premium Kolam Empat Musim';
      await _pumpCard(
        tester,
        ForSaleCard(
          forSale: _forSale(variety: longVariety, sizeCm: 48),
          onTap: () {},
        ),
      );

      final varietyParagraph = tester.renderObject<RenderParagraph>(
        find.text(longVariety),
      );
      final sizeParagraph = tester.renderObject<RenderParagraph>(
        find.text('48 cm'),
      );
      expect(varietyParagraph.didExceedMaxLines, isTrue);
      expect(sizeParagraph.didExceedMaxLines, isFalse);

      _expectSameRow(tester, longVariety, '48 cm');
      final cardRect = tester.getRect(find.byType(ForSaleCard));
      final sizeRect = tester.getRect(find.text('48 cm'));
      expect(sizeRect.right, lessThanOrEqualTo(cardRect.right));
      expect(tester.takeException(), isNull);
    });

    testWidgets('null size renders no size value', (tester) async {
      await _pumpCard(
        tester,
        ForSaleCard(
          forSale: _forSale(variety: 'Kohaku'),
          onTap: () {},
        ),
      );

      expect(find.text('Kohaku'), findsOneWidget);
      expect(find.textContaining('cm'), findsNothing);
      expect(find.text('0 cm'), findsNothing);
      expect(tester.takeException(), isNull);
    });

    testWidgets(
      'empty variety never becomes Koi/Unknown and hides size-only line',
      (tester) async {
        await _pumpCard(
          tester,
          ForSaleCard(
            forSale: _forSale(variety: '', sizeCm: 30),
            onTap: () {},
          ),
        );

        expect(find.text('Koi'), findsNothing);
        expect(find.text('Unknown'), findsNothing);
        expect(find.text('30 cm'), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );
  });

  group('Auction card Product identity', () {
    testWidgets('variety and size render on one row with auction price', (
      tester,
    ) async {
      await _pumpCard(
        tester,
        AuctionCard(
          auction: _auction(variety: 'Showa', sizeCm: 35),
          onTap: () {},
        ),
      );

      expect(find.text('Showa'), findsOneWidget);
      expect(find.text('35 cm'), findsOneWidget);
      _expectSameRow(tester, 'Showa', '35 cm');
      expect(find.text('Rp 1.500.000'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('long variety ellipsizes while size stays fully readable', (
      tester,
    ) async {
      const longVariety =
          'Sankei Kohaku Gin Rin Kanoko Premium Kolam Empat Musim';
      await _pumpCard(
        tester,
        AuctionCard(
          auction: _auction(variety: longVariety, sizeCm: 48),
          onTap: () {},
        ),
      );

      final varietyParagraph = tester.renderObject<RenderParagraph>(
        find.text(longVariety),
      );
      final sizeParagraph = tester.renderObject<RenderParagraph>(
        find.text('48 cm'),
      );
      expect(varietyParagraph.didExceedMaxLines, isTrue);
      expect(sizeParagraph.didExceedMaxLines, isFalse);

      _expectSameRow(tester, longVariety, '48 cm');
      final cardRect = tester.getRect(find.byType(AuctionCard));
      final sizeRect = tester.getRect(find.text('48 cm'));
      expect(sizeRect.right, lessThanOrEqualTo(cardRect.right));
      expect(tester.takeException(), isNull);
    });

    testWidgets('null size and empty variety never fabricate identity', (
      tester,
    ) async {
      await _pumpCard(
        tester,
        AuctionCard(
          auction: _auction(variety: '', sizeCm: null),
          onTap: () {},
        ),
      );

      expect(find.text('Koi'), findsNothing);
      expect(find.text('Unknown'), findsNothing);
      expect(find.textContaining('cm'), findsNothing);
      expect(find.text('0 cm'), findsNothing);
      expect(tester.takeException(), isNull);
    });
  });
}
