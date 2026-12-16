// SellerRatingStars — canonical five-star display contract.
//
// Structure-level proof (not just the math helper): exactly five keyed star
// slots; gold/grey icon composition per slot; TRUE partial fill via a clipped
// gold layer whose Align widthFactor equals the fill fraction.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/seller_rating_stars.dart';

Widget _stars(double average) => MaterialApp(
  home: Scaffold(
    body: Center(child: SellerRatingStars(average: average)),
  ),
);

List<Icon> _slotIcons(WidgetTester tester, int i) => tester
    .widgetList<Icon>(
      find.descendant(
        of: find.byKey(ValueKey('seller-rating-star-$i')),
        matching: find.byIcon(Icons.star),
      ),
    )
    .toList();

Align? _slotPartialClip(WidgetTester tester, int i) {
  final aligns = tester
      .widgetList<Align>(
        find.descendant(
          of: find.byKey(ValueKey('seller-rating-star-$i')),
          matching: find.byType(Align),
        ),
      )
      .toList();
  return aligns.cast<Align?>().firstWhere(
    (a) => a?.widthFactor != null,
    orElse: () => null,
  );
}

void main() {
  testWidgets('always renders exactly five keyed star slots', (tester) async {
    await tester.pumpWidget(_stars(4.8));
    for (var i = 0; i < 5; i++) {
      expect(find.byKey(ValueKey('seller-rating-star-$i')), findsOneWidget);
    }
    expect(find.byKey(const ValueKey('seller-rating-star-5')), findsNothing);
  });

  testWidgets('0.0 renders five grey stars with no gold and no partial clip', (
    tester,
  ) async {
    await tester.pumpWidget(_stars(0.0));
    for (var i = 0; i < 5; i++) {
      final icons = _slotIcons(tester, i);
      expect(icons, hasLength(1));
      expect(icons.single.color, schemeOutline(tester));
      expect(_slotPartialClip(tester, i), isNull);
    }
  });

  testWidgets('1.0 renders one full gold star and four grey stars', (
    tester,
  ) async {
    await tester.pumpWidget(_stars(1.0));
    final slot0 = _slotIcons(tester, 0);
    expect(slot0, hasLength(1));
    expect(slot0.single.color, AppColors.koiGold);
    for (var i = 1; i < 5; i++) {
      final icons = _slotIcons(tester, i);
      expect(icons, hasLength(1));
      expect(icons.single.color, schemeOutline(tester));
      expect(_slotPartialClip(tester, i), isNull);
    }
  });

  testWidgets('1.4 fills slot 1 partially at 0.4 (not a half-star)', (
    tester,
  ) async {
    await tester.pumpWidget(_stars(1.4));

    // Slot 0: full gold.
    final slot0 = _slotIcons(tester, 0);
    expect(slot0.single.color, AppColors.koiGold);
    expect(_slotPartialClip(tester, 0), isNull);

    // Slot 1: partial clip at exactly 0.4 — grey under, gold clipped above.
    final slot1Icons = _slotIcons(tester, 1);
    expect(slot1Icons, hasLength(2));
    expect(
      slot1Icons.map((i) => i.color),
      containsAllInOrder([schemeOutline(tester), AppColors.koiGold]),
    );
    final clip = _slotPartialClip(tester, 1);
    expect(clip, isNotNull);
    expect(clip!.widthFactor, closeTo(0.4, 1e-9));
    expect(clip.alignment, Alignment.centerLeft);

    // Slots 2–4: grey.
    for (var i = 2; i < 5; i++) {
      expect(_slotIcons(tester, i).single.color, schemeOutline(tester));
      expect(_slotPartialClip(tester, i), isNull);
    }
  });

  testWidgets('4.8 renders four full stars and a fifth at 0.8 fill', (
    tester,
  ) async {
    await tester.pumpWidget(_stars(4.8));
    for (var i = 0; i < 4; i++) {
      final icons = _slotIcons(tester, i);
      expect(icons, hasLength(1));
      expect(icons.single.color, AppColors.koiGold);
      expect(_slotPartialClip(tester, i), isNull);
    }
    final clip = _slotPartialClip(tester, 4);
    expect(clip, isNotNull);
    expect(clip!.widthFactor, closeTo(0.8, 1e-9));
  });

  testWidgets('5.0 renders five full gold stars', (tester) async {
    await tester.pumpWidget(_stars(5.0));
    for (var i = 0; i < 5; i++) {
      final icons = _slotIcons(tester, i);
      expect(icons, hasLength(1));
      expect(icons.single.color, AppColors.koiGold);
      expect(_slotPartialClip(tester, i), isNull);
    }
  });
}

Color schemeOutline(WidgetTester tester) {
  final context = tester.element(find.byType(SellerRatingStars));
  return Theme.of(context).colorScheme.outline;
}
