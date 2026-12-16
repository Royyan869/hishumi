library;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart' hide NotificationEntity;
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/services/notification_navigation_service.dart';

class _RecordingNavigationHandler implements NavigationHandler {
  int verificationCalls = 0;
  int sellerDashboardCalls = 0;
  String? lastExternalProductId;
  String? lastPostId;

  @override
  void navigateToUserVerification() {
    verificationCalls += 1;
  }

  @override
  void navigateToSellerDashboard() {
    sellerDashboardCalls += 1;
  }

  // No @override: the canonical handler no longer declares external-product
  // routing (removed). Kept as a negative assertion: the service must
  // never route here (6B.2).
  void navigateToExternalProductDetail(String productId) {
    lastExternalProductId = productId;
  }

  @override
  void navigateToPostDetail(String postId) {
    lastPostId = postId;
  }

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

NotificationEntity _notification({
  required NotificationType type,
  Map<String, dynamic> data = const {},
}) {
  return NotificationEntity(
    id: 'notif-p2-1',
    userId: 'user-1',
    type: type,
    title: 'Title',
    body: 'Body',
    data: data,
    isRead: false,
    createdAt: DateTime(2026, 6, 18),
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
          path: '/post/:postId',
          builder: (context, state) {
            final postId = state.pathParameters['postId']!;
            return Scaffold(body: Text('post:$postId'));
          },
        ),
        GoRoute(
          path: '/seller/dashboard',
          builder: (context, state) =>
              const Scaffold(body: Text('seller-dashboard')),
        ),
        GoRoute(
          path: RoutePaths.userVerification,
          builder: (context, state) =>
              const Scaffold(body: Text('user-verification')),
        ),
        GoRoute(
          path: '/seller/promotions/external-products/:productId',
          builder: (context, state) {
            final productId = state.pathParameters['productId']!;
            return Scaffold(body: Text('external-product:$productId'));
          },
        ),
        GoRoute(
          path: '/seller/canonical-promotions',
          builder: (context, state) =>
              const Scaffold(body: Text('promotion-list')),
        ),
        GoRoute(
          path: '/seller/promotions/:contractId/analytics',
          builder: (context, state) {
            final contractId = state.pathParameters['contractId']!;
            return Scaffold(body: Text('analytics:$contractId'));
          },
        ),
      ],
    ),
  );
}

void main() {
  group('notification deeplink P2 contract', () {
    testWidgets('service routes identity verification and tier notifications', (
      tester,
    ) async {
      final handler = _RecordingNavigationHandler();
      final service = NotificationNavigationService(handler);

      await tester.pumpWidget(
        const MaterialApp(home: Scaffold(body: Text('notifications'))),
      );
      final context = tester.element(find.text('notifications'));

      await service.handleNotificationTap(
        context,
        _notification(type: NotificationType.userVerificationApproved),
      );
      expect(handler.verificationCalls, 1);

      await service.handleNotificationTap(
        context,
        _notification(type: NotificationType.sellerTierUpgraded),
      );
      expect(handler.sellerDashboardCalls, 1);
    });

    testWidgets('service routes promotion payloads to the contract list', (
      tester,
    ) async {
      final handler = _RecordingNavigationHandler();
      final service = NotificationNavigationService(handler);

      await tester.pumpWidget(_routerApp());
      await tester.pumpAndSettle();
      final context = tester.element(find.text('home'));

      // 6B.2: legacy external-product navigation is removed — an
      // unrecognized promotion payload lands on the list and must not
      // invent an external-product destination.
      await service.handleNotificationTap(
        context,
        _notification(
          type: NotificationType.promotion,
          data: {'externalProductId': 'ep-123'},
        ),
      );
      await tester.pumpAndSettle();
      expect(handler.lastExternalProductId, isNull);
      expect(find.text('promotion-list'), findsOneWidget);

      // 6B.2: a contract id no longer routes to analytics either — the
      // generic promotion type falls back to the list.
      await service.handleNotificationTap(
        context,
        _notification(
          type: NotificationType.promotion,
          data: {'contractId': 'contract-123'},
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('promotion-list'), findsWidgets);
      expect(find.text('analytics:contract-123'), findsNothing);
    });

    testWidgets('service routes comment targetType=comment to parent post', (
      tester,
    ) async {
      await tester.pumpWidget(_routerApp());
      await tester.pumpAndSettle();

      await NotificationNavigationService.canonical().handleNotificationPayload(
        tester.element(find.text('home')),
        type: 'comment',
        data: {
          'targetType': 'comment',
          'targetId': 'post-123',
          'comment_id': 'comment-999',
        },
      );

      await tester.pumpAndSettle();

      expect(find.text('post:post-123'), findsOneWidget);
    });
  });
}
