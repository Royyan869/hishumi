// B3 — NOTIFICATION ITEM IDENTITY (widget).
//
// Proves the inbox row renders the centralized identity policy: actor name +
// avatar treatment for visible humans, system badge without a name for
// system rows, role label without avatar for anonymized rows, safe
// fallbacks for missing actors/avatars, and no person for non-personal
// audiences. The B1 title/body are asserted present verbatim throughout.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/interfaces/i_notification_trigger.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/domain/services/notification_identity_policy.dart';
import 'package:hishumi/domains/system/notification/presentation/widgets/notification_identity_avatar.dart';
import 'package:hishumi/domains/system/notification/presentation/widgets/notification_item_widget.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/widgets/app_image.dart';

const String _title = 'Someone started following you';
const String _body = 'You have a new follower';

NotificationEntity _notification({
  NotificationActorKind actorKind = NotificationActorKind.system,
  NotificationActor? actor,
  String actorDisplay = '',
  NotificationAudience audience = NotificationAudience.personal,
  NotificationType type = NotificationType.postLiked,
}) {
  return NotificationEntity(
    id: 'n-1',
    userId: 'u-1',
    type: type,
    title: _title,
    body: _body,
    isRead: false,
    createdAt: DateTime.now().subtract(const Duration(hours: 1)),
    actor: actor,
    actorKind: actorKind,
    actorDisplay: actorDisplay,
    audience: audience,
  );
}

Future<void> _pumpItem(WidgetTester tester, NotificationEntity n) async {
  await tester.pumpWidget(
    MaterialApp(
      theme: AppTheme.lightTheme,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: SingleChildScrollView(
          child: NotificationItemWidget(notification: n, onTap: () {}),
        ),
      ),
    ),
  );
  await tester.pump();
  expect(tester.takeException(), isNull);
  // B1 copy is always verbatim, regardless of identity treatment.
  expect(find.text(_title), findsOneWidget);
  expect(find.text(_body), findsOneWidget);
}

void main() {
  group('NotificationItemWidget identity', () {
    testWidgets('user with avatar shows the actor name', (tester) async {
      await _pumpItem(
        tester,
        _notification(
          actorKind: NotificationActorKind.user,
          actor: const NotificationActor(
            id: 'a-1',
            username: 'koi_farm',
            avatarUrl: 'https://cdn.test/a.png',
          ),
        ),
      );
      expect(find.text('koi_farm'), findsOneWidget);
      expect(find.byType(AppImage), findsOneWidget);
    });

    testWidgets('user without avatar shows initial medallion and name', (
      tester,
    ) async {
      await _pumpItem(
        tester,
        _notification(
          actorKind: NotificationActorKind.user,
          actor: const NotificationActor(id: 'a-1', username: 'koi_farm'),
        ),
      );
      expect(find.text('koi_farm'), findsOneWidget);
      expect(find.text('K'), findsOneWidget);
      expect(find.byType(AppImage), findsNothing);
    });

    testWidgets('user without card shows fallback glyph and no name', (
      tester,
    ) async {
      await _pumpItem(
        tester,
        _notification(actorKind: NotificationActorKind.user),
      );
      expect(find.byIcon(Icons.person_outline), findsOneWidget);
      expect(find.byType(NotificationIdentityAvatar), findsOneWidget);
    });

    testWidgets('system keeps the neutral type icon, never a person', (
      tester,
    ) async {
      await _pumpItem(
        tester,
        _notification(
          actorKind: NotificationActorKind.system,
          type: NotificationType.orderExpired,
        ),
      );
      // orderExpired maps to the cancel glyph: neutral type context, no
      // actor avatar, no actor name.
      expect(find.byIcon(Icons.cancel_outlined), findsOneWidget);
      expect(find.byType(AppImage), findsNothing);
      expect(find.byType(NotificationIdentityAvatar), findsNothing);
    });

    testWidgets('anonymized shows the role label and no avatar', (
      tester,
    ) async {
      await _pumpItem(
        tester,
        _notification(
          actorKind: NotificationActorKind.anonymized,
          actorDisplay: 'Penawar lain',
          type: NotificationType.auctionBidOutbid,
        ),
      );
      expect(find.text('Penawar lain'), findsOneWidget);
      expect(find.byType(AppImage), findsNothing);
      expect(find.byIcon(Icons.visibility_off_outlined), findsOneWidget);
    });

    testWidgets('non-personal audience never presents the person', (
      tester,
    ) async {
      await _pumpItem(
        tester,
        _notification(
          actorKind: NotificationActorKind.user,
          actor: const NotificationActor(id: 'a-1', username: 'koi_farm'),
          audience: NotificationAudience.adminWork,
        ),
      );
      expect(find.text('koi_farm'), findsNothing);
      expect(find.byType(AppImage), findsNothing);
    });

    testWidgets('identity avatar renders the system badge standalone', (
      tester,
    ) async {
      await tester.pumpWidget(
        const MaterialApp(
          home: Scaffold(
            body: NotificationIdentityAvatar(
              identity: NotificationIdentity(
                kind: NotificationIdentityKind.system,
              ),
            ),
          ),
        ),
      );
      await tester.pump();
      expect(tester.takeException(), isNull);
      expect(find.byIcon(Icons.verified_user_outlined), findsOneWidget);
      expect(find.byType(AppImage), findsNothing);
    });
  });
}
