import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart' hide NotificationEntity;
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/domain/entities/notification_filter.dart';
import 'package:hishumi/domains/system/notification/domain/services/notification_display_service.dart';
import 'package:hishumi/domains/system/notification/presentation/models/notification_banner_action.dart';
import 'package:hishumi/domains/system/notification/services/fcm_action_mapper.dart';
import 'package:hishumi/domains/system/notification/services/fcm_message_handler.dart';
import 'package:hishumi/domains/system/notification/services/notification_navigation_service.dart';
import 'package:hishumi/generated/app_localizations.dart';

const _resolutionCases = <String, NotificationType>{
  'resolution.opened': NotificationType.resolutionOpened,
  'resolution.seller_accepted': NotificationType.resolutionSellerAccepted,
  'resolution.seller_rejected': NotificationType.resolutionSellerRejected,
  'resolution.admin_review': NotificationType.resolutionAdminReview,
  'resolution.admin_decided.refund':
      NotificationType.resolutionAdminDecidedRefund,
  'resolution.settled': NotificationType.resolutionSettled,
  'resolution.settlement_pending': NotificationType.resolutionSettlementPending,
  'resolution.settlement_failed': NotificationType.resolutionSettlementFailed,
};

class _RecordingNavigationHandler implements NavigationHandler {
  String? lastOrderId;
  int notificationsCalls = 0;

  @override
  void navigateToOrderDetail(String orderId) {
    lastOrderId = orderId;
  }

  @override
  void navigateToNotifications() {
    notificationsCalls += 1;
  }

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

NotificationEntity _notification(
  NotificationType type, {
  Map<String, dynamic> data = const {},
  bool isRead = false,
}) {
  return NotificationEntity(
    id: 'notif-resolution-1',
    userId: 'user-1',
    type: type,
    title: 'Title',
    body: 'Body',
    data: data,
    isRead: isRead,
    createdAt: DateTime(2026, 12, 8),
  );
}

Future<BuildContext> _pumpContext(WidgetTester tester) async {
  // N2-B missing-ID feedback renders through context.l10n, so the test app
  // carries the production localization delegates (see app.dart).
  await tester.pumpWidget(
    const MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: Locale('en'),
      home: Scaffold(body: Text('notifications')),
    ),
  );
  return tester.element(find.text('notifications'));
}

Widget _orderRouteApp() {
  return MaterialApp(
    initialRoute: '/orders/order-123',
    onGenerateRoute: (settings) => MaterialPageRoute(
      settings: settings,
      builder: (context) => const Scaffold(body: Text('order-detail')),
    ),
  );
}

Widget _routerApp() {
  return MaterialApp.router(
    routerConfig: GoRouter(
      navigatorKey: navigatorKey,
      initialLocation: '/home',
      routes: [
        GoRoute(
          path: '/home',
          builder: (context, state) => const Scaffold(body: Text('home')),
        ),
        GoRoute(
          path: '/orders/:orderId',
          builder: (context, state) {
            final orderId = state.pathParameters['orderId']!;
            return Scaffold(body: Text('order:$orderId'));
          },
        ),
      ],
    ),
  );
}

void main() {
  group('Resolution notification catalog', () {
    test('every canonical wire value resolves to its enum', () {
      for (final entry in _resolutionCases.entries) {
        expect(
          NotificationType.tryFromString(entry.key),
          entry.value,
          reason: '${entry.key} must resolve exactly',
        );
        expect(
          NotificationType.fromString(entry.key),
          entry.value,
          reason: '${entry.key} must not fall back to announcement',
        );
        expect(entry.value.value, entry.key);
      }
    });

    test('admin refund decision uses the .refund wire value exactly', () {
      expect(
        NotificationType.tryFromString('resolution.admin_decided.refund'),
        NotificationType.resolutionAdminDecidedRefund,
      );
      expect(
        NotificationType.tryFromString('resolution.admin_decided'),
        isNull,
        reason: 'the bare event name is not a notification wire type',
      );
    });

    test('unknown future resolution type remains safe', () {
      expect(NotificationType.tryFromString('resolution.future'), isNull);
      expect(
        NotificationType.fromString('resolution.future'),
        NotificationType.announcement,
      );
    });
  });

  group('Resolution notification navigation', () {
    testWidgets('in-app tap with orderId opens the canonical order detail', (
      tester,
    ) async {
      final context = await _pumpContext(tester);

      for (final type in _resolutionCases.values) {
        final handler = _RecordingNavigationHandler();
        final service = NotificationNavigationService(handler);

        await service.handleNotificationTap(
          context,
          _notification(
            type,
            data: {'orderId': 'order-123', 'caseId': 'case-123'},
          ),
        );

        expect(
          handler.lastOrderId,
          'order-123',
          reason: '${type.value} must open the order from in-app data',
        );
        expect(handler.notificationsCalls, 0);
      }
    });

    testWidgets('explicit payload orderId opens the order detail', (
      tester,
    ) async {
      final context = await _pumpContext(tester);

      for (final wire in _resolutionCases.keys) {
        final handler = _RecordingNavigationHandler();
        final service = NotificationNavigationService(handler);

        await service.handleNotificationPayload(
          context,
          type: wire,
          data: {'orderId': 'order-456', 'caseId': 'case-456'},
        );

        expect(
          handler.lastOrderId,
          'order-456',
          reason: '$wire must resolve through the one destination table',
        );
      }
    });

    testWidgets('canonical service lands on /orders/:orderId for every wire', (
      tester,
    ) async {
      for (final wire in _resolutionCases.keys) {
        await tester.pumpWidget(_routerApp());
        await tester.pumpAndSettle();

        await NotificationNavigationService.canonical()
            .handleNotificationPayload(
              tester.element(find.text('home')),
              type: wire,
              data: {'orderId': 'order-123', 'caseId': 'case-123'},
            );
        await tester.pumpAndSettle();

        expect(
          find.text('order:order-123'),
          findsOneWidget,
          reason: '$wire must land on the canonical order route',
        );
      }
    });

    testWidgets('missing orderId surfaces feedback, never a silent dead tap', (
      tester,
    ) async {
      final context = await _pumpContext(tester);

      for (final type in _resolutionCases.values) {
        final handler = _RecordingNavigationHandler();
        final service = NotificationNavigationService(handler);

        await service.handleNotificationTap(context, _notification(type));
        await tester.pump();

        expect(handler.lastOrderId, isNull);
        expect(handler.notificationsCalls, 0);
        expect(
          find.text('The requested data was not found.'),
          findsOneWidget,
          reason: '${type.value} without orderId must surface feedback',
        );
      }
    });

    testWidgets('push payload without orderId surfaces feedback safely', (
      tester,
    ) async {
      final context = await _pumpContext(tester);

      for (final wire in _resolutionCases.keys) {
        final handler = _RecordingNavigationHandler();
        final service = NotificationNavigationService(handler);

        // Defensive path: current producers always send orderId, but a push
        // without it must never dead-tap or invent a destination.
        await service.handleNotificationPayload(
          context,
          type: wire,
          data: {'id': 'notification-1'},
        );
        await tester.pump();

        expect(handler.lastOrderId, isNull);
        expect(handler.notificationsCalls, 0);
        expect(
          find.text('The requested data was not found.'),
          findsOneWidget,
          reason: '$wire must surface feedback when the push lacks orderId',
        );
      }
    });

    testWidgets('push payload carrying orderId opens the canonical order', (
      tester,
    ) async {
      final context = await _pumpContext(tester);

      for (final wire in _resolutionCases.keys) {
        final handler = _RecordingNavigationHandler();
        final service = NotificationNavigationService(handler);

        // Regression for the backend push payload: id/type/orderId only.
        await service.handleNotificationPayload(
          context,
          type: wire,
          data: {'id': 'notification-1', 'type': wire, 'orderId': 'order-777'},
        );

        expect(
          handler.lastOrderId,
          'order-777',
          reason: '$wire must open Order Detail from push data.orderId',
        );
        expect(handler.notificationsCalls, 0);
      }
    });

    testWidgets('push payload never uses entity_id as an order fallback', (
      tester,
    ) async {
      final context = await _pumpContext(tester);

      for (final wire in _resolutionCases.keys) {
        final handler = _RecordingNavigationHandler();
        final service = NotificationNavigationService(handler);

        await service.handleNotificationPayload(
          context,
          type: wire,
          data: {
            'id': 'notification-1',
            'type': wire,
            'entity_id': 'order-999',
            'entityId': 'order-999',
            'caseId': 'case-999',
          },
        );

        expect(handler.lastOrderId, isNull);
        expect(handler.notificationsCalls, 0);
        await tester.pump();
        expect(
          find.text('The requested data was not found.'),
          findsOneWidget,
          reason: '$wire must not navigate to an entity_id or case id',
        );
      }
    });

    testWidgets('blank orderId surfaces feedback, never a fabricated order', (
      tester,
    ) async {
      final context = await _pumpContext(tester);
      final handler = _RecordingNavigationHandler();
      final service = NotificationNavigationService(handler);

      await service.handleNotificationTap(
        context,
        _notification(
          NotificationType.resolutionOpened,
          data: {'orderId': '   '},
        ),
      );
      await tester.pump();

      expect(handler.lastOrderId, isNull);
      expect(handler.notificationsCalls, 0);
      expect(
        find.text('The requested data was not found.'),
        findsOneWidget,
      );
    });

    testWidgets('non-string orderId surfaces feedback without throwing', (
      tester,
    ) async {
      final context = await _pumpContext(tester);
      final handler = _RecordingNavigationHandler();
      final service = NotificationNavigationService(handler);

      await service.handleNotificationPayload(
        context,
        type: 'resolution.opened',
        data: {'orderId': 12345},
      );
      await tester.pump();

      expect(handler.lastOrderId, isNull);
      expect(handler.notificationsCalls, 0);
      expect(
        find.text('The requested data was not found.'),
        findsOneWidget,
      );
    });

    testWidgets('push and inbox converge on the same order destination', (
      tester,
    ) async {
      final context = await _pumpContext(tester);

      for (final wire in _resolutionCases.keys) {
        const data = {'orderId': 'order-123', 'caseId': 'case-123'};

        final inboxHandler = _RecordingNavigationHandler();
        await NotificationNavigationService(
          inboxHandler,
        ).handleNotificationTap(
          context,
          _notification(_resolutionCases[wire]!, data: data),
        );

        final pushHandler = _RecordingNavigationHandler();
        await NotificationNavigationService(
          pushHandler,
        ).handleNotificationPayload(context, type: wire, data: data);
        await tester.pump();

        expect(pushHandler.lastOrderId, inboxHandler.lastOrderId);
        expect(pushHandler.lastOrderId, 'order-123');
      }
    });

    testWidgets('unknown future type is a safe no-op', (tester) async {
      final context = await _pumpContext(tester);
      final handler = _RecordingNavigationHandler();
      final service = NotificationNavigationService(handler);

      await service.handleNotificationPayload(
        context,
        type: 'resolution.future',
        data: {'orderId': 'order-999'},
      );

      expect(handler.lastOrderId, isNull);
      expect(handler.notificationsCalls, 0);
    });
  });

  group('Resolution notification display and filter', () {
    test('every Resolution type has display metadata', () {
      const display = NotificationDisplayService();

      for (final type in _resolutionCases.values) {
        final metadata = display.getDisplayMetadata(type);
        expect(metadata.icon, isNotNull);
        expect(metadata.color, isNotNull);
      }
    });

    test('Resolution types are grouped under the Order filter', () {
      for (final type in _resolutionCases.values) {
        expect(
          NotificationFilter.order.matches(type),
          isTrue,
          reason: '${type.value} must appear in the Order filter',
        );
      }
    });

    test('resolution.opened requires seller action only while awaiting', () {
      expect(
        _notification(
          NotificationType.resolutionOpened,
          data: {'status': 'awaiting_seller'},
        ).requiresAction,
        isTrue,
      );
      expect(
        _notification(
          NotificationType.resolutionOpened,
          data: {'status': 'awaiting_seller'},
          isRead: true,
        ).requiresAction,
        isFalse,
      );
      expect(
        _notification(
          NotificationType.resolutionOpened,
          data: {'status': 'admin_review'},
        ).requiresAction,
        isFalse,
      );
    });
  });

  group('Resolution banner behavior', () {
    test('every Resolution type maps to a view-order banner action', () {
      final mapper = FCMActionMapper();

      for (final wire in _resolutionCases.keys) {
        final actions = mapper.getActionsForType(wire, {
          'orderId': 'order-123',
        });
        expect(actions, isNotNull, reason: '$wire needs a banner action');
        expect(actions!.single.action, NotificationBannerAction.viewOrder);
      }
    });

    testWidgets('banner is suppressed on the matching order detail', (
      tester,
    ) async {
      await tester.pumpWidget(_orderRouteApp());
      final context = tester.element(find.text('order-detail'));

      for (final wire in _resolutionCases.keys) {
        expect(
          FCMMessageHandler.shouldSuppressBanner(context, wire, {
            'orderId': 'order-123',
          }),
          isTrue,
          reason: '$wire must suppress its banner on the matching order',
        );
      }
    });
  });
}
