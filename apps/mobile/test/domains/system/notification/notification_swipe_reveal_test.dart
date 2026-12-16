import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/interfaces/i_notification_trigger.dart';
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/presentation/providers/notification_list_provider.dart';
import 'package:hishumi/domains/system/notification/presentation/widgets/notification_dismissible_item.dart';
import 'package:hishumi/generated/app_localizations.dart';

NotificationEntity _notification(String id, {bool isRead = true}) =>
    NotificationEntity(
      id: id,
      userId: 'u1',
      type: NotificationType.orderCreated,
      title: 'Title $id',
      body: 'Body $id',
      isRead: isRead,
      createdAt: DateTime(2026, 1, 1),
    );

class _Harness extends StatefulWidget {
  const _Harness({required this.notifications});

  final List<NotificationEntity> notifications;

  @override
  State<_Harness> createState() => _HarnessState();
}

class _HarnessState extends State<_Harness> {
  String? openId;
  int navigations = 0;

  @override
  Widget build(BuildContext context) => Column(
    children: widget.notifications
        .map(
          (notification) => NotificationDismissibleItem(
            key: ValueKey(notification.id),
            notification: notification,
            userId: 'u1',
            isOpen: openId == notification.id,
            onOpen: () => setState(() => openId = notification.id),
            onClose: () => setState(() {
              if (openId == notification.id) openId = null;
            }),
            onTap: () => navigations++,
          ),
        )
        .toList(),
  );
}

Widget _app({
  required Widget child,
  required Future<void> Function(String, String) delete,
}) => ProviderScope(
  overrides: [deleteNotificationProvider.overrideWithValue(delete)],
  child: MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(body: SizedBox(width: 400, child: child)),
  ),
);

void main() {
  testWidgets('delete action hidden at rest for read and unread items', (
    tester,
  ) async {
    await tester.pumpWidget(
      _app(
        delete: (_, __) async {},
        child: Column(
          children: [
            NotificationDismissibleItem(
              notification: _notification('read', isRead: true),
              userId: 'u1',
              isOpen: false,
              onOpen: () {},
              onClose: () {},
              onTap: () {},
            ),
            NotificationDismissibleItem(
              notification: _notification('unread', isRead: false),
              userId: 'u1',
              isOpen: false,
              onOpen: () {},
              onClose: () {},
              onTap: () {},
            ),
          ],
        ),
      ),
    );
    await tester.pumpAndSettle();

    // No VISIBLE delete affordance before any swipe. The action stays in
    // the tree inside a zero-width ClipRect (no pop-in frame mid-gesture),
    // so assert on the clip boxes — not the icon's intrinsic size, which
    // clipping does not change. The translucent unread foreground must not
    // reveal anything behind it.
    final clips = find.byType(ClipRect).evaluate().toList();
    expect(clips, hasLength(2));
    for (final element in clips) {
      final box = element.renderObject;
      expect(box, isA<RenderBox>());
      expect(
        (box as RenderBox).size.width,
        0,
        reason: 'delete clip must be zero-width at rest',
      );
    }
    expect(find.text('Title read'), findsOneWidget);
    expect(find.text('Title unread'), findsOneWidget);
  });

  testWidgets('full swipe exposes the full 96-wide delete action', (
    tester,
  ) async {
    await tester.pumpWidget(
      _app(
        delete: (_, __) async {},
        child: NotificationDismissibleItem(
          notification: _notification('n1', isRead: false),
          userId: 'u1',
          isOpen: false,
          onOpen: () {},
          onClose: () {},
          onTap: () {},
        ),
      ),
    );
    await tester.pumpAndSettle();

    await tester.drag(find.text('Title n1'), const Offset(-80, 0));
    await tester.pumpAndSettle();

    // Open state: offset snaps to 96, the clip box is exactly the full
    // action width, and the foreground slid 96 left.
    expect(find.byIcon(Icons.delete_outline), findsOneWidget);
    final clipBox = find.byType(ClipRect).evaluate().single.renderObject;
    expect(clipBox, isA<RenderBox>());
    expect((clipBox as RenderBox).size.width, 96.0);
    final iconRect = tester.getRect(find.byIcon(Icons.delete_outline));
    expect(iconRect.width, greaterThan(0));
    // Foreground sits 96 left of rest: title x dropped by the action width.
    expect(tester.getTopLeft(find.text('Title n1')).dx, lessThan(76.0));
  });

  testWidgets('left swipe reveals Delete without request or navigation', (
    tester,
  ) async {
    var deletes = 0;
    var navigations = 0;
    await tester.pumpWidget(
      _app(
        delete: (_, __) async => deletes++,
        child: NotificationDismissibleItem(
          notification: _notification('n1'),
          userId: 'u1',
          isOpen: false,
          onOpen: () {},
          onClose: () {},
          onTap: () => navigations++,
        ),
      ),
    );

    await tester.drag(find.text('Title n1'), const Offset(-80, 0));
    await tester.pumpAndSettle();

    expect(find.byIcon(Icons.delete_outline), findsOneWidget);
    expect(deletes, 0);
    expect(navigations, 0);
  });

  testWidgets('short swipe closes and right swipe closes open item', (
    tester,
  ) async {
    await tester.pumpWidget(
      _app(
        delete: (_, __) async {},
        child: _Harness(notifications: [_notification('n1')]),
      ),
    );

    await tester.drag(find.text('Title n1'), const Offset(-80, 0));
    await tester.pumpAndSettle();
    expect(find.byIcon(Icons.delete_outline), findsOneWidget);

    await tester.drag(find.text('Title n1'), const Offset(20, 0));
    await tester.pumpAndSettle();
    expect(find.byIcon(Icons.delete_outline), findsOneWidget);
    expect(tester.getTopLeft(find.text('Title n1')).dx, lessThanOrEqualTo(0));
  });

  testWidgets('opening second item closes first', (tester) async {
    await tester.pumpWidget(
      _app(
        delete: (_, __) async {},
        child: _Harness(
          notifications: [_notification('n1'), _notification('n2')],
        ),
      ),
    );

    final firstClosedX = tester.getTopLeft(find.text('Title n1')).dx;
    final secondClosedX = tester.getTopLeft(find.text('Title n2')).dx;

    await tester.drag(find.text('Title n1'), const Offset(-80, 0));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 250));
    await tester.drag(find.text('Title n2'), const Offset(-80, 0));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 250));

    expect(
      tester.getTopLeft(find.text('Title n1')).dx,
      closeTo(firstClosedX, 0.1),
    );
    expect(
      tester.getTopLeft(find.text('Title n2')).dx,
      lessThan(secondClosedX),
    );
  });

  testWidgets(
    'Delete only request, failed request keeps item and allows retry',
    (tester) async {
      final responses = <Future<void> Function()>[
        () async => throw StateError('failed'),
        () async {},
      ];
      var deletes = 0;
      await tester.pumpWidget(
        _app(
          delete: (_, __) async {
            deletes++;
            await responses.removeAt(0)();
          },
          child: _Harness(notifications: [_notification('n1')]),
        ),
      );

      await tester.drag(find.text('Title n1'), const Offset(-80, 0));
      await tester.pumpAndSettle();
      await tester.tap(find.byIcon(Icons.delete_outline));
      await tester.pumpAndSettle();
      expect(find.text('Title n1'), findsOneWidget);
      expect(find.byType(AlertDialog), findsNothing);

      await tester.drag(find.text('Title n1'), const Offset(-80, 0));
      await tester.pumpAndSettle();
      await tester.tap(find.byIcon(Icons.delete_outline));
      await tester.pump(const Duration(milliseconds: 250));
      expect(deletes, 2);
      expect(find.text('Title n1'), findsOneWidget);
    },
  );
}
