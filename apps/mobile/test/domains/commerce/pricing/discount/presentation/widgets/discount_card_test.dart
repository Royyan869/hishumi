import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/discount_card.dart';
import 'package:hishumi/generated/app_localizations.dart';

Discount _discount({
  String code = 'SAVE10',
  String description = 'Diskon besar',
  DiscountType type = DiscountType.percentage,
  double value = 10,
  DiscountAppliesTo appliesTo = DiscountAppliesTo.forSale,
  bool isActive = true,
  DateTime? validUntil,
  int currentUsageCount = 0,
  int? totalUsageLimit,
}) {
  return Discount(
    id: 'discount-1',
    code: code,
    description: description,
    type: type,
    value: value,
    appliesTo: appliesTo,
    sellerId: 'seller-1',
    validUntil: validUntil ?? DateTime(2099),
    isActive: isActive,
    currentUsageCount: currentUsageCount,
    totalUsageLimit: totalUsageLimit,
    createdAt: DateTime(2025),
    createdBy: 'seller-1',
  );
}

Future<void> _pump(WidgetTester tester, Discount discount) async {
  await tester.pumpWidget(
    MaterialApp(
      theme: AppTheme.lightTheme,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      // An unbounded-height parent lets the card size to its content, so the
      // height deltas below are the card's, not the viewport's.
      home: Scaffold(
        body: SingleChildScrollView(child: DiscountCard(discount: discount)),
      ),
    ),
  );
}

Future<void> _pumpSized(
  WidgetTester tester,
  Discount discount,
  double width,
) async {
  await tester.pumpWidget(
    MaterialApp(
      theme: AppTheme.lightTheme,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: SingleChildScrollView(
          child: Align(
            alignment: Alignment.topLeft,
            child: SizedBox(
              width: width,
              child: DiscountCard(discount: discount),
            ),
          ),
        ),
      ),
    ),
  );
}

/// True when [a] and [b] share a vertical band — i.e. they sit on the same row
/// of the two-column info block.
bool _sameRow(Rect a, Rect b) => a.top < b.bottom && b.top < a.bottom;

void main() {
  setUpAll(() => initializeDateFormatting('id'));

  group('DiscountCard surface frame', () {
    testWidgets('renders a bordered surface frame for each item', (
      tester,
    ) async {
      await _pump(tester, _discount());

      final card = tester.widget<Card>(find.byType(Card));
      final shape = card.shape! as RoundedRectangleBorder;

      expect(
        shape.side.width,
        greaterThan(0),
        reason: 'the item must carry a visible surface frame, not float bare',
      );
      expect(shape.side.color, AppTheme.lightTheme.colorScheme.outlineVariant);
      expect(shape.borderRadius, BorderRadius.circular(AppShape.r12));
    });
  });

  group('DiscountCard description', () {
    testWidgets('renders the description when it has text', (tester) async {
      await _pump(tester, _discount(description: 'Diskon besar'));
      expect(find.text('Diskon besar'), findsOneWidget);
    });

    testWidgets('blank description renders no description text widget', (
      tester,
    ) async {
      await _pump(tester, _discount(description: ''));
      final texts = tester.widgetList<Text>(find.byType(Text));
      expect(
        texts.where((t) => (t.data ?? '').trim().isEmpty),
        isEmpty,
        reason: 'a blank description must not leave a text widget behind',
      );
    });

    testWidgets('whitespace-only description adds no space over an empty one', (
      tester,
    ) async {
      await _pump(tester, _discount(description: ''));
      final emptyHeight = tester.getSize(find.byType(DiscountCard)).height;

      await _pump(tester, _discount(description: '   '));
      final whitespaceHeight = tester.getSize(find.byType(DiscountCard)).height;

      await _pump(tester, _discount(description: 'Line'));
      final filledHeight = tester.getSize(find.byType(DiscountCard)).height;

      expect(
        whitespaceHeight,
        emptyHeight,
        reason: 'a whitespace description must leave no dedicated gap',
      );
      expect(
        filledHeight,
        greaterThan(emptyHeight),
        reason: 'a real description must still render its line',
      );
    });
  });

  group('DiscountCard applicable selling surface', () {
    testWidgets('shows For Sale / Auction / Both from appliesTo', (
      tester,
    ) async {
      await _pump(tester, _discount(appliesTo: DiscountAppliesTo.forSale));
      expect(find.text('For Sale'), findsOneWidget);

      await _pump(tester, _discount(appliesTo: DiscountAppliesTo.auction));
      expect(find.text('Auction'), findsOneWidget);

      await _pump(tester, _discount(appliesTo: DiscountAppliesTo.both));
      expect(find.text('Both'), findsOneWidget);
    });

    testWidgets('surface label never replaces or masks the status badge', (
      tester,
    ) async {
      await _pump(tester, _discount(appliesTo: DiscountAppliesTo.auction));
      expect(find.text('Auction'), findsOneWidget);
      expect(find.text('Aktif'), findsOneWidget);

      await _pump(
        tester,
        _discount(appliesTo: DiscountAppliesTo.auction, isActive: false),
      );
      expect(find.text('Auction'), findsOneWidget);
      expect(find.text('Nonaktif'), findsOneWidget);
    });
  });

  group('DiscountCard header', () {
    testWidgets('keeps name, status badge and action menu on the header row', (
      tester,
    ) async {
      await _pump(tester, _discount());

      final name = tester.getRect(find.text('SAVE10'));
      final status = tester.getRect(find.text('Aktif'));

      expect(
        _sameRow(name, status),
        isTrue,
        reason: 'the status badge must stay on the header row beside the name',
      );
      expect(find.byType(PopupMenuButton<String>), findsOneWidget);

      final value = tester.getRect(find.text('10% OFF'));
      expect(
        value.top,
        greaterThan(name.bottom),
        reason: 'the info block must sit below the header, not replace it',
      );
    });
  });

  group('DiscountCard two-column info block', () {
    testWidgets('row 1 = value + object type, row 2 = used + expire', (
      tester,
    ) async {
      await _pump(
        tester,
        _discount(
          totalUsageLimit: 100,
          currentUsageCount: 3,
          validUntil: DateTime(2099, 12, 31),
        ),
      );

      final value = tester.getRect(find.text('10% OFF'));
      final surface = tester.getRect(find.text('For Sale'));
      final used = tester.getRect(find.text('Used: 3/100'));
      final expire = tester.getRect(find.textContaining('Expires:'));

      // Row 1: value (left) + object type (right).
      expect(_sameRow(value, surface), isTrue);
      expect(value.left, lessThan(surface.left));

      // Row 2: used (left) + expire (right).
      expect(_sameRow(used, expire), isTrue);
      expect(used.left, lessThan(expire.left));

      // Row 2 sits below row 1.
      expect(used.top, greaterThan(value.bottom));
    });

    testWidgets('an unlimited code shows the usage count without a limit', (
      tester,
    ) async {
      await _pump(tester, _discount(currentUsageCount: 5));
      expect(find.text('Used: 5'), findsOneWidget);
      expect(find.text('Used: 5/null'), findsNothing);
    });
  });

  group('DiscountCard description spans the card', () {
    testWidgets('a filled description uses the full card width', (
      tester,
    ) async {
      const long =
          'Diskon besar untuk semua pembeli yang membeli koi kohaku pilihan '
          'di toko ini selama periode promo berlangsung.';
      await _pump(tester, _discount(description: long));

      final card = tester.getRect(find.byType(DiscountCard));
      final description = tester.getRect(find.text(long));

      expect(description.left, closeTo(card.left + AppMetrics.p16, 1));
      expect(
        description.width,
        greaterThan(card.width * 0.6),
        reason: 'the description must span the card, not a single column',
      );
    });

    testWidgets('a long name and description never overflow a narrow card', (
      tester,
    ) async {
      await _pumpSized(
        tester,
        _discount(
          code: 'DISKONKOHAKU50PERSEN',
          description:
              'Diskon besar untuk semua pembeli koi kohaku pilihan selama '
              'periode promo berlangsung tanpa batas pembelian.',
          appliesTo: DiscountAppliesTo.both,
          totalUsageLimit: 100,
          currentUsageCount: 3,
        ),
        300,
      );

      expect(tester.takeException(), isNull);
    });
  });
}
