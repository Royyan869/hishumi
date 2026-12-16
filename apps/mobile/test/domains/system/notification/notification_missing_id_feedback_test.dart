import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart' hide NotificationEntity;
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/services/notification_navigation_service.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// N2-B: missing or invalid navigation identifiers must surface user feedback
/// (`apiFailureNotFound`) instead of a silent dead tap. No `entity_id`
/// fallback, no invented destination, no read/unread side effect (the
/// dispatcher owns no repository).
class _RecordingNavigationHandler implements NavigationHandler {
  String? lastOrderId;
  String? lastChatId;
  String? lastAuctionId;
  int notificationsCalls = 0;

  @override
  void navigateToOrderDetail(String orderId) {
    lastOrderId = orderId;
  }

  @override
  void navigateToChatConversation(String conversationId) {
    lastChatId = conversationId;
  }

  @override
  void navigateToAuction(String auctionId) {
    lastAuctionId = auctionId;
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
}) {
  return NotificationEntity(
    id: 'notif-n2b-1',
    userId: 'user-1',
    type: type,
    title: 'Title',
    body: 'Body',
    data: data,
    isRead: false,
    createdAt: DateTime(2026, 12, 13),
  );
}

Future<BuildContext> _pumpContext(WidgetTester tester) async {
  // N2-B feedback renders through context.l10n, so the test app must carry
  // the production localization delegates (see app.dart).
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

const _missingFeedback = 'The requested data was not found.';

void main() {
  group('N2-B missing identifier feedback', () {
    testWidgets('order and refund without orderId surface feedback', (
      tester,
    ) async {
      final context = await _pumpContext(tester);

      for (final type in [
        NotificationType.orderCreated,
        NotificationType.orderPaid,
        NotificationType.orderShipped,
        NotificationType.orderCompleted,
        NotificationType.orderCancelled,
        NotificationType.orderRefunded,
        NotificationType.refundOpened,
        NotificationType.refundApproved,
        NotificationType.refundRejected,
      ]) {
        final handler = _RecordingNavigationHandler();
        final service = NotificationNavigationService(handler);

        await service.handleNotificationTap(context, _notification(type));
        await tester.pump();

        expect(handler.lastOrderId, isNull);
        expect(handler.notificationsCalls, 0);
        expect(
          find.text(_missingFeedback),
          findsOneWidget,
          reason: '${type.value} without orderId must surface feedback',
        );
      }
    });

    testWidgets('invalid orderId types surface feedback without throwing', (
      tester,
    ) async {
      final context = await _pumpContext(tester);

      for (final data in [
        {'orderId': 12345},
        {'orderId': ''},
        {'orderId': '   '},
        {'order_id': 'order-123'},
      ]) {
        final handler = _RecordingNavigationHandler();
        final service = NotificationNavigationService(handler);

        await service.handleNotificationPayload(
          context,
          type: 'order.created',
          data: data,
        );
        await tester.pump();

        expect(handler.lastOrderId, isNull);
        expect(handler.notificationsCalls, 0);
        expect(find.text(_missingFeedback), findsOneWidget);
      }
    });

    testWidgets('chat without chatId surfaces feedback', (tester) async {
      final context = await _pumpContext(tester);
      final handler = _RecordingNavigationHandler();
      final service = NotificationNavigationService(handler);

      await service.handleNotificationTap(
        context,
        _notification(NotificationType.chatMessage),
      );
      await tester.pump();

      expect(handler.lastChatId, isNull);
      expect(find.text(_missingFeedback), findsOneWidget);
    });

    testWidgets('negotiation without usable chatRoomId surfaces feedback', (
      tester,
    ) async {
      final context = await _pumpContext(tester);

      for (final data in [
        <String, dynamic>{},
        {'chatRoomId': ''},
        {'chatRoomId': '   '},
        {'chatRoomId': 42},
      ]) {
        final handler = _RecordingNavigationHandler();
        final service = NotificationNavigationService(handler);

        await service.handleNotificationPayload(
          context,
          type: 'negotiation.message_sent',
          data: data,
        );
        await tester.pump();

        expect(handler.lastChatId, isNull);
        expect(find.text(_missingFeedback), findsOneWidget);
      }
    });

    testWidgets('auction without auctionId surfaces feedback', (tester) async {
      final context = await _pumpContext(tester);

      for (final wire in [
        'auction.bid.placed',
        'auction.waiting_settlement',
        'auction.ended_no_winner',
        'auction.settlement_failed.buyer',
      ]) {
        final handler = _RecordingNavigationHandler();
        final service = NotificationNavigationService(handler);

        await service.handleNotificationPayload(
          context,
          type: wire,
          data: {'id': 'notification-1'},
        );
        await tester.pump();

        expect(handler.lastAuctionId, isNull);
        expect(find.text(_missingFeedback), findsOneWidget);
      }
    });

    testWidgets('entity_id is never a navigation fallback', (tester) async {
      final context = await _pumpContext(tester);

      final cases = [
        (
          NotificationType.orderCreated,
          {'entity_id': 'order-999', 'entityId': 'order-999'},
        ),
        (
          NotificationType.chatMessage,
          {'entity_id': 'chat-999', 'entityId': 'chat-999'},
        ),
        (
          NotificationType.auctionBidPlaced,
          {'entity_id': 'auction-999', 'entityId': 'auction-999'},
        ),
        (
          NotificationType.negotiationStarted,
          {'entity_id': 'chat-999', 'entityId': 'chat-999'},
        ),
      ];

      for (final entry in cases) {
        final handler = _RecordingNavigationHandler();
        final service = NotificationNavigationService(handler);

        await service.handleNotificationTap(
          context,
          _notification(entry.$1, data: entry.$2),
        );
        await tester.pump();

        expect(handler.lastOrderId, isNull);
        expect(handler.lastChatId, isNull);
        expect(handler.lastAuctionId, isNull);
        expect(handler.notificationsCalls, 0);
        expect(find.text(_missingFeedback), findsOneWidget);
      }
    });
  });

  group('N2-B valid identifiers still navigate without feedback', () {
    testWidgets('canonical IDs open destinations with no snackbar', (
      tester,
    ) async {
      final context = await _pumpContext(tester);

      final valid = [
        (
          NotificationType.orderPaid,
          {'orderId': 'order-1'},
          'order-1',
          null,
          null,
        ),
        (
          NotificationType.refundOpened,
          {'orderId': 'order-2'},
          'order-2',
          null,
          null,
        ),
        (
          NotificationType.chatMessage,
          {'chatId': 'chat-1'},
          null,
          'chat-1',
          null,
        ),
        (
          NotificationType.negotiationAccepted,
          {'chatRoomId': 'room-1'},
          null,
          'room-1',
          null,
        ),
        (
          NotificationType.auctionWaitingSettlement,
          {'auctionId': 'auction-1'},
          null,
          null,
          'auction-1',
        ),
      ];

      for (final entry in valid) {
        final handler = _RecordingNavigationHandler();
        final service = NotificationNavigationService(handler);

        await service.handleNotificationTap(
          context,
          _notification(entry.$1, data: entry.$2),
        );
        await tester.pump();

        expect(handler.lastOrderId, entry.$3);
        expect(handler.lastChatId, entry.$4);
        expect(handler.lastAuctionId, entry.$5);
        expect(find.text(_missingFeedback), findsNothing);
      }
    });

    testWidgets('push and inbox converge for the same identifier', (
      tester,
    ) async {
      final context = await _pumpContext(tester);

      final inboxHandler = _RecordingNavigationHandler();
      await NotificationNavigationService(inboxHandler).handleNotificationTap(
        context,
        _notification(
          NotificationType.orderShipped,
          data: {'orderId': 'order-9'},
        ),
      );

      final pushHandler = _RecordingNavigationHandler();
      await NotificationNavigationService(
        pushHandler,
      ).handleNotificationPayload(
        context,
        type: 'order.shipped',
        data: {'id': 'n-1', 'type': 'order.shipped', 'orderId': 'order-9'},
      );
      await tester.pump();

      expect(pushHandler.lastOrderId, 'order-9');
      expect(pushHandler.lastOrderId, inboxHandler.lastOrderId);
      expect(find.text(_missingFeedback), findsNothing);
    });
  });
}
