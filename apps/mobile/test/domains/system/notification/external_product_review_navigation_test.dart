// ============================================================================
// EXTERNAL PRODUCT REVIEW — CANONICAL REMOVAL GUARD
//
// Commit d589d624 ("unified promotion review/payment") deliberately replaced
// the external_product.review.* notification family with the
// promotion.campaign.* lifecycle:
//   - the four NotificationType members (approved / rejected /
//     request_changes / hidden) were removed from the canonical catalog,
//   - NavigationHandler.navigateToExternalProductDetail was removed,
//   - the sellerExternalProducts / sellerExternalProductDetail routes were
//     removed from RoutePaths,
//   - the backend emits and consumes no external_product.review.* event
//     (only a dangling payload doc comment remains in
//     notification_worker_shared.go).
//
// This file pins that removal: legacy wires must never navigate, must never
// invent an external-product destination, and any stored legacy row degrades
// to the announcement fallback — the same negative-guard style as
// legacy_notification_cleanup_test.dart.
// ============================================================================

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart' hide NotificationEntity;
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/services/notification_navigation_service.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Wires removed by d589d624. None of these may resolve to a canonical type.
const _legacyWires = [
  'external_product.review.approved',
  'external_product.review.rejected',
  'external_product.review.request_changes',
  'external_product.review.hidden',
];

class _NoopNavigationHandler implements NavigationHandler {
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Widget _routerApp(List<String> locations) {
  return MaterialApp.router(
    routerConfig: GoRouter(
      initialLocation: '/home',
      routes: [
        GoRoute(
          path: '/home',
          builder: (context, state) => const Scaffold(body: Text('home')),
        ),
        GoRoute(
          path: '/seller/canonical-promotions',
          builder: (context, state) {
            locations.add(state.uri.toString());
            return const Scaffold(body: Text('promotion-list'));
          },
        ),
        GoRoute(
          path: '/seller/promotions/:contractId/analytics',
          builder: (context, state) {
            locations.add(state.uri.toString());
            return const Scaffold(body: Text('MISROUTED-analytics'));
          },
        ),
        GoRoute(
          path: '/seller/promotions/external-products/:productId',
          builder: (context, state) {
            locations.add(state.uri.toString());
            return const Scaffold(body: Text('MISROUTED-external-product'));
          },
        ),
      ],
    ),
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
  );
}

void main() {
  group('external product review removal guard', () {
    test('legacy wires are outside the canonical catalog', () {
      for (final wire in _legacyWires) {
        expect(
          NotificationType.tryFromString(wire),
          isNull,
          reason: '$wire must not be a canonical notification type',
        );
        expect(
          NotificationType.fromString(wire),
          NotificationType.announcement,
          reason: '$wire must degrade to the announcement fallback',
        );
      }
    });

    for (final wire in _legacyWires) {
      testWidgets('legacy wire $wire never navigates', (tester) async {
        final locations = <String>[];
        await tester.pumpWidget(_routerApp(locations));
        await tester.pumpAndSettle();

        final context = tester.element(find.text('home'));
        final service = NotificationNavigationService(_NoopNavigationHandler());
        await service.handleNotificationPayload(
          context,
          type: wire,
          data: const {'externalProductId': 'ep-legacy'},
        );
        await tester.pumpAndSettle();

        expect(find.text('home'), findsOneWidget);
        expect(locations, isEmpty);
        expect(find.textContaining('MISROUTED'), findsNothing);
      });
    }

    testWidgets('stored legacy row degrades to the announcement modal, never a '
        'product destination', (tester) async {
      final locations = <String>[];
      await tester.pumpWidget(_routerApp(locations));
      await tester.pumpAndSettle();

      final context = tester.element(find.text('home'));
      final service = NotificationNavigationService(_NoopNavigationHandler());
      // A row persisted before the removal carries the legacy payload but
      // can only hold a canonical type; tapping it must show the
      // announcement fallback instead of inventing a destination.
      await service.handleNotificationTap(
        context,
        NotificationEntity(
          id: 'notif-ep-legacy',
          userId: 'user-1',
          type: NotificationType.announcement,
          title: 'External Product Review',
          body: 'Your external product was reviewed',
          data: const {'externalProductId': 'ep-legacy'},
          isRead: false,
          createdAt: DateTime(2026, 6, 10),
        ),
      );
      await tester.pump();

      expect(find.byType(AlertDialog), findsOneWidget);
      expect(locations, isEmpty);
      expect(find.textContaining('MISROUTED'), findsNothing);
    });
  });
}
