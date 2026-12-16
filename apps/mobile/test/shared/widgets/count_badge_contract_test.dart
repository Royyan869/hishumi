import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/shared/widgets/count_badge.dart';

// ============================================================================
// COUNT BADGE — SINGLE RENDERER CONTRACT.
//
// ONE authority: [CountBadge] owns shape, extent, padding, line-height,
// alignment and the `99+` threshold. [CountBadgeOverlay] owns only the corner
// position. Every converged consumer (chat app bar + row, seller dashboard,
// post toolbar, Home app bar, notifications, saved items, My Bids) renders
// that same box.
//
// GEOMETRY (2026-11-03): the extent is 18 px — a 25% reduction from the 24 px
// micro slot the badge used to borrow. Single digits stay exact circles; every
// longer count keeps that same height and grows horizontally. The multi-digit
// width floor is explicit, so a narrow production font cannot collapse a pill
// back into a circle.
// ============================================================================

Finder _badgeScore(Finder badge) =>
    find.descendant(of: badge, matching: find.byType(DecoratedBox));

Size _badgeSize(WidgetTester tester) {
  final box = _badgeScore(find.byType(CountBadge));
  expect(box, findsOneWidget, reason: 'the canonical box must be shipped');
  return tester.getSize(box);
}

BoxDecoration _decoration(WidgetTester tester) {
  final box = _badgeScore(find.byType(CountBadge));
  return tester.widget<DecoratedBox>(box).decoration as BoxDecoration;
}

Container _container(WidgetTester tester) {
  return tester.widget<Container>(
    find.descendant(
      of: find.byType(CountBadge),
      matching: find.byType(Container),
    ),
  );
}

Widget _host(
  Widget child, {
  double textScale = 1,
  double parentHeight = 240,
  double parentWidth = 800,
}) {
  return MaterialApp(
    theme: AppTheme.lightTheme,
    builder: (context, appChild) => MediaQuery(
      data: MediaQuery.of(
        context,
      ).copyWith(textScaler: TextScaler.linear(textScale)),
      child: appChild!,
    ),
    home: Scaffold(
      body: SizedBox(
        width: parentWidth,
        height: parentHeight,
        child: Align(alignment: Alignment.topLeft, child: child),
      ),
    ),
  );
}

Future<Size> _pumpBadge(
  WidgetTester tester,
  int count, {
  double textScale = 1,
  double parentHeight = 240,
  double parentWidth = 800,
}) async {
  await tester.pumpWidget(
    _host(
      CountBadge(count: count),
      textScale: textScale,
      parentHeight: parentHeight,
      parentWidth: parentWidth,
    ),
  );
  return _badgeSize(tester);
}

void main() {
  group('canonical CountBadge geometry', () {
    test('the extent is 20–25% smaller than the retired 24 px slot', () {
      // Owner decision 2026-11-03: the circle behind the number was too big.
      // This is the acceptance number, not a cosmetic literal: 24 → 18 is a
      // 25% reduction and must stay inside the agreed 20–25% band.
      const retiredExtent = 24.0;
      final reduction = (retiredExtent - CountBadge.extent) / retiredExtent;
      expect(CountBadge.extent, 18);
      expect(reduction, inInclusiveRange(0.20, 0.25));
    });

    testWidgets('single digit is a centered circle at the canonical extent', (
      tester,
    ) async {
      for (final count in [1, 9]) {
        final size = await _pumpBadge(tester, count);
        expect(size, Size.square(CountBadge.extent));
        expect(size.width, closeTo(size.height, 0.001));

        final container = _container(tester);
        expect(
          container.constraints,
          BoxConstraints.tightFor(
            width: CountBadge.extent,
            height: CountBadge.extent,
          ),
          reason: 'count $count must be a tight square, never parent-sized',
        );
        expect(
          container.padding,
          EdgeInsets.zero,
          reason: 'count $count must keep the glyph box free of padding',
        );

        final radius = _decoration(tester).borderRadius! as BorderRadius;
        expect(
          radius.topLeft.x,
          AppShape.pill,
          reason: 'count $count must keep the pill authority radius',
        );
        expect(
          radius.topLeft.x,
          greaterThanOrEqualTo(size.shortestSide / 2),
          reason: 'count $count must be fully rounded (a circle)',
        );

        final badgeRect = tester.getRect(_badgeScore(find.byType(CountBadge)));
        final labelRect = tester.getRect(find.text('$count'));
        expect(labelRect.center.dx, closeTo(badgeRect.center.dx, 0.5));
        expect(labelRect.center.dy, closeTo(badgeRect.center.dy, 0.5));
        expect(
          badgeRect.contains(labelRect.topLeft) &&
              badgeRect.contains(labelRect.bottomRight),
          isTrue,
          reason: 'count $count must not clip the glyph',
        );
        expect(tester.takeException(), isNull);
      }
    });

    testWidgets('multi digit is a pill at the canonical height and padding', (
      tester,
    ) async {
      // A 0.5 text scale keeps the glyph advance BELOW the explicit width
      // floor, so the measured width proves the contract rather than the font.
      for (final count in [10, 99]) {
        final size = await _pumpBadge(tester, count, textScale: 0.5);
        expect(size.height, closeTo(CountBadge.extent, 0.001));
        expect(
          size.width,
          closeTo(CountBadge.extent + AppMetrics.p4, 0.001),
          reason: 'count $count must hit the compact pill width floor',
        );

        final container = _container(tester);
        expect(
          container.constraints,
          const BoxConstraints(
            minWidth: CountBadge.extent + AppMetrics.p4,
            minHeight: CountBadge.extent,
            maxHeight: CountBadge.extent,
          ),
          reason: 'count $count must not grow vertically',
        );
        expect(
          container.padding,
          const EdgeInsets.symmetric(horizontal: AppMetrics.p4),
          reason: 'count $count must use the one compact pill padding',
        );

        final badgeRect = tester.getRect(_badgeScore(find.byType(CountBadge)));
        final labelRect = tester.getRect(find.text('$count'));
        expect(labelRect.center.dx, closeTo(badgeRect.center.dx, 0.5));
        expect(labelRect.center.dy, closeTo(badgeRect.center.dy, 0.5));
        expect(
          badgeRect.contains(labelRect.topLeft) &&
              badgeRect.contains(labelRect.bottomRight),
          isTrue,
          reason: 'count $count must not clip the glyph',
        );
        expect(tester.takeException(), isNull);
      }
    });

    testWidgets('parent width never distorts the pill', (tester) async {
      for (final count in [10, 99, 100]) {
        final wide = await _pumpBadge(tester, count, parentWidth: 800);
        final narrow = await _pumpBadge(tester, count, parentWidth: 120);
        expect(
          narrow,
          wide,
          reason:
              'count $count must shrink-wrap its label, not fill the parent',
        );
        expect(narrow.height, closeTo(CountBadge.extent, 0.001));
        expect(narrow.width, greaterThan(narrow.height));
        expect(tester.takeException(), isNull);
      }
    });

    testWidgets('99 and 100 follow the existing threshold', (tester) async {
      final size99 = await _pumpBadge(tester, 99);
      expect(find.text('99'), findsOneWidget);
      expect(find.text('99+'), findsNothing);
      expect(size99.height, closeTo(CountBadge.extent, 0.001));

      for (final count in [100, 1000]) {
        final size = await _pumpBadge(tester, count);
        expect(
          find.text('99+'),
          findsOneWidget,
          reason: 'count $count must keep the existing 99+ threshold',
        );
        expect(size.height, closeTo(CountBadge.extent, 0.001));
        expect(size.width, greaterThan(size.height));
        final badgeRect = tester.getRect(_badgeScore(find.byType(CountBadge)));
        final labelRect = tester.getRect(find.text('99+'));
        expect(
          size.width,
          closeTo(labelRect.width + AppMetrics.p4 * 2, 0.5),
          reason:
              'count $count must add only the compact pill padding around '
              'the label — no oversized empty ring',
        );
        expect(
          size.width,
          lessThan(CountBadge.extent * 3),
          reason: 'count $count must stay a compact pill',
        );
        expect(
          badgeRect.contains(labelRect.topLeft) &&
              badgeRect.contains(labelRect.bottomRight),
          isTrue,
          reason: 'count $count must not clip 99+',
        );
        expect(tester.takeException(), isNull);
      }
    });

    testWidgets('digits and 99+ keep one shared height', (tester) async {
      final heights = <int, double>{};
      for (final count in [1, 10, 99, 100, 1000]) {
        final size = await _pumpBadge(tester, count);
        heights[count] = size.height;
      }

      final expected = heights[1]!;
      for (final entry in heights.entries) {
        expect(
          entry.value,
          closeTo(expected, 0.001),
          reason: 'count ${entry.key} must share the single-digit height',
        );
      }
      for (final count in [10, 99, 100, 1000]) {
        final size = await _pumpBadge(tester, count);
        expect(
          size.width,
          greaterThan(size.height),
          reason: 'count $count must be a horizontal pill',
        );
      }
    });

    testWidgets('height ignores parent height and runaway text scale', (
      tester,
    ) async {
      for (final count in [1, 12, 100]) {
        final size = await _pumpBadge(
          tester,
          count,
          parentHeight: 600,
          textScale: 3,
        );
        expect(
          size.height,
          closeTo(CountBadge.extent, 0.001),
          reason: 'count $count must not grow with the parent or text scale',
        );
        if (count < 10) {
          expect(
            size.width,
            closeTo(size.height, 0.001),
            reason: 'count $count must stay a circle at any text scale',
          );
        } else {
          expect(
            size.width,
            greaterThan(size.height),
            reason: 'count $count must stay a pill at any text scale',
          );
        }
        expect(tester.takeException(), isNull);
      }
    });

    testWidgets('zero renders no box', (tester) async {
      await tester.pumpWidget(_host(const CountBadge(count: 0)));
      expect(
        _badgeScore(find.byType(CountBadge)),
        findsNothing,
        reason: 'zero = no badge box',
      );
      expect(find.byType(Text), findsNothing);
    });

    testWidgets('the digit role is labelMicro with the renderer voice', (
      tester,
    ) async {
      await _pumpBadge(tester, 7);
      final context = tester.element(find.byType(CountBadge));
      final digit = tester.widget<Text>(find.text('7')).style!;
      expect(digit.fontSize, context.typeRoles.labelMicro.fontSize);
      expect(digit.height, 1.1);
      expect(digit.fontWeight, FontWeight.w600);
    });

    testWidgets('default colour is status error, caller colour is preserved', (
      tester,
    ) async {
      await _pumpBadge(tester, 5);
      var decoration = _decoration(tester);
      final status = AppTheme.lightTheme.extension<AppStatusColors>()!;
      expect(decoration.color, status.error);
      expect(
        tester.widget<Text>(find.text('5')).style!.color,
        AppTheme.lightTheme.colorScheme.onError,
      );

      await tester.pumpWidget(
        _host(
          const CountBadge(
            count: 5,
            backgroundColor: Colors.purple,
            foregroundColor: Colors.yellow,
          ),
        ),
      );
      decoration = _decoration(tester);
      expect(decoration.color, Colors.purple);
      expect(tester.widget<Text>(find.text('5')).style!.color, Colors.yellow);
    });

    testWidgets('overlay composes the same box and keeps zero as plain child', (
      tester,
    ) async {
      const childKey = Key('icon');
      await tester.pumpWidget(
        _host(
          const CountBadgeOverlay(
            count: 7,
            child: SizedBox.square(dimension: 24, key: childKey),
          ),
        ),
      );
      expect(find.byType(CountBadge), findsOneWidget);
      expect(
        _badgeSize(tester),
        Size.square(CountBadge.extent),
        reason: 'the overlay must not restate a badge size',
      );

      await tester.pumpWidget(
        _host(
          const CountBadgeOverlay(
            count: 0,
            child: SizedBox.square(dimension: 24, key: childKey),
          ),
        ),
      );
      expect(find.byType(CountBadge), findsNothing);
      expect(find.byKey(childKey), findsOneWidget);
    });
  });

  group('one authority, no competing renderer', () {
    test('badge consumers delegate; local renderers stay dead', () {
      const overlayConsumers = [
        'lib/domains/chat/chat/presentation/widgets/chat_badge_widget.dart',
        'lib/domains/system/notification/presentation/widgets/'
            'notification_badge_widget.dart',
        'lib/domains/user/preference/saved_item/widgets/'
            'saved_item_badge_widget.dart',
      ];
      for (final path in overlayConsumers) {
        final source = File(path).readAsStringSync();
        expect(
          source.contains('CountBadgeOverlay'),
          isTrue,
          reason: '$path must delegate to the one renderer',
        );
        expect(
          source.contains('Positioned('),
          isFalse,
          reason: '$path must not re-grow a local overlay',
        );
        expect(
          source.contains('fontSize:'),
          isFalse,
          reason: '$path must not state a size',
        );
      }

      final appBarChat = File(
        'lib/domains/chat/chat/presentation/widgets/chat_card.dart',
      ).readAsStringSync();
      expect(
        appBarChat.contains('CountBadge('),
        isTrue,
        reason: 'ChatCard row badge must use the inline renderer',
      );
      expect(appBarChat.contains("'99+'"), isFalse);
      expect(appBarChat.contains('unreadCount > 99'), isFalse);
      expect(
        appBarChat.contains('BoxShape.circle'),
        isFalse,
        reason: 'the ChatCard badge may not paint its own circle',
      );

      final chatList = File(
        'lib/domains/chat/chat/presentation/screens/chat_list_screen.dart',
      ).readAsStringSync();
      expect(chatList.contains('CountBadge('), isTrue);
      expect(chatList.contains("'99+'"), isFalse);
      expect(chatList.contains('totalUnread > 99'), isFalse);

      final sellerDashboard = File(
        'lib/domains/user/preference/seller/presentation/screens/'
        'seller_dashboard_screen.dart',
      ).readAsStringSync();
      expect(sellerDashboard.contains('CountBadge('), isTrue);
      expect(sellerDashboard.contains("'99+'"), isFalse);
      expect(sellerDashboard.contains('totalUnread > 99'), isFalse);
      expect(sellerDashboard.contains('minWidth: 18'), isFalse);

      final postToolbar = File(
        'lib/domains/social/post/presentation/widgets/post_toolbar_widget.dart',
      ).readAsStringSync();
      expect(postToolbar.contains('CountBadgeOverlay('), isTrue);
      expect(postToolbar.contains('taggedPeopleCount.toString()'), isFalse);

      final drawerItem = File(
        'lib/features/home/presentation/widgets/main_drawer/drawer_item.dart',
      ).readAsStringSync();
      expect(drawerItem.contains('badge'), isFalse);
      expect(drawerItem.contains('BoxConstraints'), isFalse);
      expect(drawerItem.contains("'99+'"), isFalse);

      final renderer = File(
        'lib/shared/widgets/count_badge.dart',
      ).readAsStringSync();
      expect(renderer.contains('BoxShape.circle'), isFalse);
      expect(
        RegExp(r'extent\s*=\s*AppPostSize\.badge').hasMatch(renderer),
        isFalse,
        reason: 'the badge extent is its own decision, not the step-badge slot',
      );
      expect(
        RegExp("'99\\+'").allMatches(renderer).length,
        1,
        reason: 'the 99+ label is decided exactly once',
      );
    });

    test('no other file decides the 99+ threshold', () {
      final offenders = <String>[];
      for (final entity in Directory('lib').listSync(recursive: true)) {
        if (entity is! File || !entity.path.endsWith('.dart')) continue;
        final path = entity.path.replaceAll('\\', '/');
        if (path.endsWith('shared/widgets/count_badge.dart')) continue;
        if (entity.readAsStringSync().contains("'99+'")) {
          offenders.add(path);
        }
      }
      expect(
        offenders,
        isEmpty,
        reason: 'these files still own a second 99+ threshold: $offenders',
      );
    });
  });
}
