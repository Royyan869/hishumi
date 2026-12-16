// ============================================================================
// PROMOTION LIFECYCLE NOTIFICATIONS — BATCH 6C CANONICAL ROUTING
//
// Proves the five new promotion.campaign.* seller-facing events resolve
// through the canonical catalog and land on the seller contract LIST with no
// payment-sheet hint and never on analytics:
//
//   activated / funding_expired / admin_stopped / completed / auto_paused
//   --> /seller/canonical-promotions (payFor absent), never analytics.
//
// Also proves the enum wire contract, the display metadata, hostile-ctaRoute
// immunity, and that other domains keep their destinations.
// ============================================================================

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart' hide NotificationEntity;
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/domain/services/notification_display_service.dart';
import 'package:hishumi/domains/system/notification/services/notification_navigation_service.dart';
import 'package:hishumi/generated/app_localizations.dart';

NotificationEntity _notification({
  required NotificationType type,
  required Map<String, dynamic> data,
}) {
  return NotificationEntity(
    id: 'notif-6c-1',
    userId: 'user-1',
    type: type,
    title: 'Title',
    body: 'Body',
    data: data,
    isRead: false,
    createdAt: DateTime(2026, 6, 4),
  );
}

class _Capture {
  final List<String> locations = [];
  String? payFor;
}

Widget _routerApp(_Capture capture) {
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
            capture.payFor = state.uri.queryParameters['payFor'];
            capture.locations.add(state.uri.toString());
            return const Scaffold(body: Text('promotion-list'));
          },
        ),
        GoRoute(
          path: '/seller/promotions/:contractId/analytics',
          builder: (context, state) {
            capture.locations.add(state.uri.toString());
            return const Scaffold(body: Text('MISROUTED-analytics'));
          },
        ),
      ],
    ),
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
  );
}

class _NoopNavigationHandler implements NavigationHandler {
  String? lastOrderId;

  @override
  void navigateToOrderDetail(String orderId) {
    lastOrderId = orderId;
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

void main() {
  group('6C promotion lifecycle wire contract', () {
    test('all five events resolve to canonical wires', () {
      expect(
        NotificationType.promotionCampaignActivated.value,
        'promotion.campaign.activated',
      );
      expect(
        NotificationType.promotionCampaignFundingExpired.value,
        'promotion.campaign.funding_expired',
      );
      expect(
        NotificationType.promotionCampaignAdminStopped.value,
        'promotion.campaign.admin_stopped',
      );
      expect(
        NotificationType.promotionCampaignCompleted.value,
        'promotion.campaign.completed',
      );
      expect(
        NotificationType.promotionCampaignAutoPaused.value,
        'promotion.campaign.auto_paused',
      );
    });

    test('wires round-trip without falling back to announcement', () {
      for (final wire in [
        'promotion.campaign.activated',
        'promotion.campaign.funding_expired',
        'promotion.campaign.admin_stopped',
        'promotion.campaign.completed',
        'promotion.campaign.auto_paused',
      ]) {
        expect(
          NotificationType.tryFromString(wire),
          isNotNull,
          reason: '$wire must be canonical',
        );
        expect(
          NotificationType.fromString(wire),
          isNot(NotificationType.announcement),
        );
      }
    });

    test('display metadata stays informational, never analytics-styled', () {
      const display = NotificationDisplayService();
      expect(
        display
            .getDisplayMetadata(
              NotificationType.promotionCampaignActivated,
            )
            .icon,
        NotificationDisplayIcon.checkCircle,
      );
      expect(
        display
            .getDisplayMetadata(
              NotificationType.promotionCampaignFundingExpired,
            )
            .icon,
        NotificationDisplayIcon.hourglassEmpty,
      );
      expect(
        display
            .getDisplayMetadata(
              NotificationType.promotionCampaignAdminStopped,
            )
            .icon,
        NotificationDisplayIcon.cancel,
      );
      expect(
        display
            .getDisplayMetadata(NotificationType.promotionCampaignCompleted)
            .icon,
        NotificationDisplayIcon.checkCircle,
      );
      expect(
        display
            .getDisplayMetadata(NotificationType.promotionCampaignAutoPaused)
            .icon,
        NotificationDisplayIcon.warning,
      );
    });
  });

  group('6C promotion lifecycle routing', () {
    final cases = [
      NotificationType.promotionCampaignActivated,
      NotificationType.promotionCampaignFundingExpired,
      NotificationType.promotionCampaignAdminStopped,
      NotificationType.promotionCampaignCompleted,
      NotificationType.promotionCampaignAutoPaused,
    ];

    for (final type in cases) {
      testWidgets('$type routes to the list without payFor', (tester) async {
        final capture = _Capture();
        await tester.pumpWidget(_routerApp(capture));
        await tester.pumpAndSettle();

        final context = tester.element(find.text('home'));
        final service = NotificationNavigationService(_NoopNavigationHandler());
        await service.handleNotificationTap(
          context,
          _notification(
            type: type,
            data: const {'promotionContractId': 'contract-6c'},
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('promotion-list'), findsOneWidget);
        expect(find.text('MISROUTED-analytics'), findsNothing);
        expect(capture.payFor, isNull);
      });

      testWidgets('$type ignores hostile ctaRoute payloads', (tester) async {
        final capture = _Capture();
        await tester.pumpWidget(_routerApp(capture));
        await tester.pumpAndSettle();

        final context = tester.element(find.text('home'));
        final service = NotificationNavigationService(_NoopNavigationHandler());
        await service.handleNotificationTap(
          context,
          _notification(
            type: type,
            data: const {
              'promotionContractId': 'contract-6c',
              'ctaRoute': '/seller/promotions/contract-6c/analytics',
            },
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('promotion-list'), findsOneWidget);
        expect(find.textContaining('MISROUTED'), findsNothing);
        expect(capture.payFor, isNull);
      });
    }

    testWidgets('wire payloads resolve without falling back', (tester) async {
      final capture = _Capture();
      await tester.pumpWidget(_routerApp(capture));
      await tester.pumpAndSettle();

      final context = tester.element(find.text('home'));
      final service = NotificationNavigationService(_NoopNavigationHandler());
      await service.handleNotificationPayload(
        context,
        type: 'promotion.campaign.completed',
        data: const {'promotion_contract_id': 'contract-6c-wire'},
      );
      await tester.pumpAndSettle();

      expect(find.text('promotion-list'), findsOneWidget);
      expect(find.text('MISROUTED-analytics'), findsNothing);
      expect(capture.payFor, isNull);
    });

    testWidgets('other domains keep their destinations', (tester) async {
      final capture = _Capture();
      await tester.pumpWidget(_routerApp(capture));
      await tester.pumpAndSettle();

      final handler = _NoopNavigationHandler();
      final context = tester.element(find.text('home'));
      final service = NotificationNavigationService(handler);
      // An order wire must route to the order destination, never to the
      // promotion list.
      await service.handleNotificationPayload(
        context,
        type: 'order.created',
        data: const {'orderId': 'order-1'},
      );
      await tester.pumpAndSettle();

      expect(handler.lastOrderId, 'order-1');
      expect(find.text('promotion-list'), findsNothing);
    });
  });
}
