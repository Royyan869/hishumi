// B2 — post.tagged notification contract.
//
// The backend produces `post.tagged` (handlePostTagged) with the same data
// shape as `post.mentioned` ({targetId, targetType: post}). The mobile
// catalog, display family, banner action, and destination decision match
// the mention family exactly.

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/interfaces/i_notification_trigger.dart';
import 'package:hishumi/core/navigation/navigation_handler.dart';
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/domain/services/notification_display_service.dart';
import 'package:hishumi/domains/system/notification/presentation/models/notification_banner_action.dart';
import 'package:hishumi/domains/system/notification/services/fcm_action_mapper.dart';
import 'package:hishumi/domains/system/notification/services/notification_navigation_service.dart';

class _FakeNavigationHandler extends Fake implements NavigationHandler {
  final List<String> postIds = [];
  int notifications = 0;

  @override
  void navigateToPostDetail(String postId) {
    postIds.add(postId);
  }

  @override
  void navigateToNotifications() {
    notifications += 1;
  }
}

void main() {
  test('post.tagged is a canonical NotificationType', () {
    expect(
      NotificationType.tryFromString('post.tagged'),
      NotificationType.postTagged,
    );
    expect(
      NotificationType.fromString('post.tagged'),
      NotificationType.postTagged,
    );
  });

  test('post.tagged uses the mention display family', () {
    const service = NotificationDisplayService();
    final metadata = service.getDisplayMetadata(NotificationType.postTagged);
    expect(metadata.icon, NotificationDisplayIcon.alternateEmail);
    expect(metadata.color, NotificationDisplayColor.deepOrange);
  });

  test('FCM action mapper exposes the canonical View action', () {
    final actions = FCMActionMapper().getActionsForType(
      'post.tagged',
      const {'targetId': 'post-1', 'targetType': 'post'},
    );
    expect(actions, isNotNull);
    expect(actions, hasLength(1));
    expect(actions!.single.action, NotificationBannerAction.view);
  });

  testWidgets('in-app tap navigates to the Post, never a second route table', (
    tester,
  ) async {
    final navigation = _FakeNavigationHandler();
    final service = NotificationNavigationService(navigation);
    late BuildContext context;
    await tester.pumpWidget(
      MaterialApp(
        home: Builder(
          builder: (ctx) {
            context = ctx;
            return const SizedBox.shrink();
          },
        ),
      ),
    );

    final entity = NotificationEntity(
      id: 'n-1',
      userId: 'viewer',
      type: NotificationType.postTagged,
      title: 'Tagged You',
      body: 'Someone tagged you in a post',
      data: const {'targetId': 'post-1', 'targetType': 'post'},
      isRead: false,
      createdAt: DateTime.utc(2026, 12, 14),
    );

    await service.handleNotificationTap(context, entity);

    expect(navigation.postIds, ['post-1']);
    expect(navigation.notifications, 0);
  });

  testWidgets('push payload resolves through the same destination decision', (
    tester,
  ) async {
    final navigation = _FakeNavigationHandler();
    final service = NotificationNavigationService(navigation);
    late BuildContext context;
    await tester.pumpWidget(
      MaterialApp(
        home: Builder(
          builder: (ctx) {
            context = ctx;
            return const SizedBox.shrink();
          },
        ),
      ),
    );

    await service.handleNotificationPayload(
      context,
      type: 'post.tagged',
      data: const {'targetId': 'post-9', 'targetType': 'post'},
    );

    expect(navigation.postIds, ['post-9']);
  });

  testWidgets('missing target falls back to the notification list', (
    tester,
  ) async {
    final navigation = _FakeNavigationHandler();
    final service = NotificationNavigationService(navigation);
    late BuildContext context;
    await tester.pumpWidget(
      MaterialApp(
        home: Builder(
          builder: (ctx) {
            context = ctx;
            return const SizedBox.shrink();
          },
        ),
      ),
    );

    await service.handleNotificationPayload(
      context,
      type: 'post.tagged',
      data: const {},
    );

    expect(navigation.postIds, isEmpty);
    expect(navigation.notifications, 1);
  });
}
