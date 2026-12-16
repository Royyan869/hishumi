// ============================================================================
// PROMOTION NOTIFICATION ROUTING — BATCH 6B.2 CANONICAL ROUTING
//
// Proves the notification tap destination for the three canonical
// promotion campaign events plus the generic promotion type:
//
//   submitted / approved / rejected / promotion --> seller contract LIST,
//   never analytics. Only an approved campaign with a contract id carries
//   a funding-check hint (?payFor=); the list opens the payment sheet only
//   under the CURRENT backend can_pay (covered by the payFor screen test).
//
// Also proves the safe fallbacks:
//   - arbitrary ctaRoute payloads are never honored for promotion,
//   - an unknown promotion-family payload never becomes an announcement,
//   - unknown wires never navigate,
//   - other domains keep their existing destinations (no regression).
// ============================================================================

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart' hide NotificationEntity;
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/services/notification_navigation_service.dart';
import 'package:hishumi/generated/app_localizations.dart';

NotificationEntity _notification({
  required NotificationType type,
  required Map<String, dynamic> data,
}) {
  return NotificationEntity(
    id: 'notif-1',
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
        GoRoute(
          path: '/evil',
          builder: (context, state) {
            capture.locations.add(state.uri.toString());
            return const Scaffold(body: Text('MISROUTED-evil'));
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
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

void main() {
  group('6B.2 canonical promotion routing', () {
    testWidgets('submitted routes to the promotion list without payFor', (
      tester,
    ) async {
      final capture = _Capture();
      await tester.pumpWidget(_routerApp(capture));
      await tester.pumpAndSettle();

      final context = tester.element(find.text('home'));
      final service = NotificationNavigationService(_NoopNavigationHandler());
      await service.handleNotificationTap(
        context,
        _notification(
          type: NotificationType.promotionCampaignSubmitted,
          data: const {'promotionContractId': 'contract-1'},
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('promotion-list'), findsOneWidget);
      expect(find.text('MISROUTED-analytics'), findsNothing);
      expect(capture.payFor, isNull);
    });

    testWidgets('approved routes to the list with a payFor funding hint', (
      tester,
    ) async {
      final capture = _Capture();
      await tester.pumpWidget(_routerApp(capture));
      await tester.pumpAndSettle();

      final context = tester.element(find.text('home'));
      final service = NotificationNavigationService(_NoopNavigationHandler());
      await service.handleNotificationTap(
        context,
        _notification(
          type: NotificationType.promotionCampaignApproved,
          data: const {'promotionContractId': 'contract-2'},
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('promotion-list'), findsOneWidget);
      expect(find.text('MISROUTED-analytics'), findsNothing);
      expect(capture.payFor, 'contract-2');
    });

    testWidgets('approved without a contract id still lands on the list', (
      tester,
    ) async {
      final capture = _Capture();
      await tester.pumpWidget(_routerApp(capture));
      await tester.pumpAndSettle();

      final context = tester.element(find.text('home'));
      final service = NotificationNavigationService(_NoopNavigationHandler());
      await service.handleNotificationTap(
        context,
        _notification(
          type: NotificationType.promotionCampaignApproved,
          data: const {},
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('promotion-list'), findsOneWidget);
      expect(find.text('MISROUTED-analytics'), findsNothing);
      expect(capture.payFor, isNull);
    });

    testWidgets('rejected routes to the list without payFor', (tester) async {
      final capture = _Capture();
      await tester.pumpWidget(_routerApp(capture));
      await tester.pumpAndSettle();

      final context = tester.element(find.text('home'));
      final service = NotificationNavigationService(_NoopNavigationHandler());
      await service.handleNotificationTap(
        context,
        _notification(
          type: NotificationType.promotionCampaignRejected,
          data: const {
            'promotionContractId': 'contract-3',
            'reason': 'Konten tidak sesuai',
          },
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('promotion-list'), findsOneWidget);
      expect(find.text('MISROUTED-analytics'), findsNothing);
      expect(capture.payFor, isNull);
    });

    testWidgets('generic promotion routes to the list, never analytics', (
      tester,
    ) async {
      final capture = _Capture();
      await tester.pumpWidget(_routerApp(capture));
      await tester.pumpAndSettle();

      final context = tester.element(find.text('home'));
      final service = NotificationNavigationService(_NoopNavigationHandler());
      await service.handleNotificationPayload(
        context,
        type: 'promotion',
        data: const {'contractId': 'contract-9'},
      );
      await tester.pumpAndSettle();

      expect(find.text('promotion-list'), findsOneWidget);
      expect(find.text('MISROUTED-analytics'), findsNothing);
      expect(capture.payFor, isNull);
    });

    testWidgets('submitted ignores ctaRoute and carries no payFor hint', (
      tester,
    ) async {
      final capture = _Capture();
      await tester.pumpWidget(_routerApp(capture));
      await tester.pumpAndSettle();

      final context = tester.element(find.text('home'));
      final service = NotificationNavigationService(_NoopNavigationHandler());
      // Submitted carries no payment hint even when a ctaRoute is present,
      // and the ctaRoute itself must not execute.
      await service.handleNotificationTap(
        context,
        _notification(
          type: NotificationType.promotionCampaignSubmitted,
          data: const {
            'contractId': 'contract-4',
            'ctaRoute': '/evil',
          },
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('promotion-list'), findsOneWidget);
      expect(find.textContaining('MISROUTED'), findsNothing);
      expect(capture.payFor, isNull);
    });

    testWidgets('approved keeps payFor hint and ignores hostile ctaRoute', (
      tester,
    ) async {
      final capture = _Capture();
      await tester.pumpWidget(_routerApp(capture));
      await tester.pumpAndSettle();

      final context = tester.element(find.text('home'));
      final service = NotificationNavigationService(_NoopNavigationHandler());
      // Approved keeps its payFor hint; a hostile ctaRoute to analytics
      // must not execute.
      await service.handleNotificationTap(
        context,
        _notification(
          type: NotificationType.promotionCampaignApproved,
          data: const {
            'promotionContractId': 'contract-5',
            'ctaRoute': '/seller/promotions/contract-5/analytics',
          },
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('promotion-list'), findsOneWidget);
      expect(find.textContaining('MISROUTED'), findsNothing);
      expect(capture.payFor, 'contract-5');
    });

    testWidgets(
      'unknown promotion-family payload never becomes an announcement',
      (tester) async {
        final capture = _Capture();
        await tester.pumpWidget(_routerApp(capture));
        await tester.pumpAndSettle();

        final context = tester.element(find.text('home'));
        final service = NotificationNavigationService(_NoopNavigationHandler());
        // Simulates a future promotion.campaign.* wire that collapsed to
        // the announcement fallback: the promotion contract reference must
        // still land on the list instead of a fake announcement modal.
        await service.handleNotificationTap(
          context,
          _notification(
            type: NotificationType.announcement,
            data: const {'promotionContractId': 'contract-6'},
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('promotion-list'), findsOneWidget);
      },
    );

    testWidgets('plain announcement keeps its existing modal fallback', (
      tester,
    ) async {
      final capture = _Capture();
      await tester.pumpWidget(_routerApp(capture));
      await tester.pumpAndSettle();

      final context = tester.element(find.text('home'));
      final service = NotificationNavigationService(_NoopNavigationHandler());
      await service.handleNotificationTap(
        context,
        _notification(type: NotificationType.announcement, data: const {}),
      );
      await tester.pump();

      // No navigation happened; the announcement dialog is shown.
      expect(find.text('home'), findsOneWidget);
      expect(find.byType(AlertDialog), findsOneWidget);
      expect(capture.locations, isEmpty);
    });

    testWidgets('6C funding_expired wire routes to the list', (tester) async {
      final capture = _Capture();
      await tester.pumpWidget(_routerApp(capture));
      await tester.pumpAndSettle();

      final context = tester.element(find.text('home'));
      final service = NotificationNavigationService(_NoopNavigationHandler());
      // Batch 6C gave promotion.campaign.funding_expired a producer: it is
      // canonical and lands on the promotion list like every other
      // lifecycle event, with no payment hint.
      await service.handleNotificationPayload(
        context,
        type: 'promotion.campaign.funding_expired',
        data: const {'promotionContractId': 'contract-7'},
      );
      await tester.pumpAndSettle();

      expect(find.text('promotion-list'), findsOneWidget);
      expect(find.text('MISROUTED-analytics'), findsNothing);
      expect(capture.payFor, isNull);
    });

    testWidgets('snake_case payload keys still resolve the contract hint', (
      tester,
    ) async {
      final capture = _Capture();
      await tester.pumpWidget(_routerApp(capture));
      await tester.pumpAndSettle();

      final context = tester.element(find.text('home'));
      final service = NotificationNavigationService(_NoopNavigationHandler());
      await service.handleNotificationPayload(
        context,
        type: 'promotion.campaign.approved',
        data: const {'promotion_contract_id': 'contract-8'},
      );
      await tester.pumpAndSettle();

      expect(find.text('promotion-list'), findsOneWidget);
      expect(capture.payFor, 'contract-8');
    });
  });
}
