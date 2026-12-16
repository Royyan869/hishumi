// B3 — NOTIFICATION IDENTITY POLICY (domain + mapper contract).
//
// Pins the owner-approved L-02 identity table at the two layers that enforce
// it: NotificationIdentityPolicy (presentation mapping) and
// NotificationApiMapper (chain gate that preserves actor data only where
// permitted). No widget, no backend, no l10n involved.
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/interfaces/i_notification_trigger.dart';
import 'package:hishumi/domains/system/notification/data/mappers/notification_api_mapper.dart';
import 'package:hishumi/domains/system/notification/data/models/api/notification_api_models.dart';
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/domain/services/notification_identity_policy.dart';

NotificationEntity _entity({
  required NotificationActorKind actorKind,
  NotificationActor? actor,
  String actorDisplay = '',
  NotificationAudience audience = NotificationAudience.personal,
  NotificationType type = NotificationType.postLiked,
}) {
  return NotificationEntity(
    id: 'n-1',
    userId: 'u-1',
    type: type,
    title: 'T',
    body: 'B',
    isRead: false,
    createdAt: DateTime(2026, 1, 1),
    actor: actor,
    actorKind: actorKind,
    actorDisplay: actorDisplay,
    audience: audience,
  );
}

const _userCard = NotificationActor(
  id: 'actor-1',
  username: 'koi_farm',
  avatarUrl: 'https://cdn.test/a.png',
);

void main() {
  const policy = NotificationIdentityPolicy();

  group('NotificationIdentityPolicy', () {
    test('user with card shows name and avatar', () {
      final identity = policy.resolve(
        _entity(actorKind: NotificationActorKind.user, actor: _userCard),
      );
      expect(identity.kind, NotificationIdentityKind.user);
      expect(identity.displayName, 'koi_farm');
      expect(identity.avatarUrl, 'https://cdn.test/a.png');
    });

    test('user card without avatar shows name and no avatar', () {
      const card = NotificationActor(id: 'actor-1', username: 'koi_farm');
      final identity = policy.resolve(
        _entity(actorKind: NotificationActorKind.user, actor: card),
      );
      expect(identity.kind, NotificationIdentityKind.user);
      expect(identity.displayName, 'koi_farm');
      expect(identity.avatarUrl, isNull);
    });

    test('user with blank username shows no name and no avatar claim', () {
      const card = NotificationActor(id: 'actor-1', username: '   ');
      final identity = policy.resolve(
        _entity(actorKind: NotificationActorKind.user, actor: card),
      );
      expect(identity.kind, NotificationIdentityKind.user);
      expect(identity.displayName, isNull);
    });

    test('user without card falls back to anonymous person, no name', () {
      final identity = policy.resolve(
        _entity(actorKind: NotificationActorKind.user),
      );
      expect(identity.kind, NotificationIdentityKind.user);
      expect(identity.displayName, isNull);
      expect(identity.avatarUrl, isNull);
    });

    test('system shows system identity', () {
      final identity = policy.resolve(
        _entity(
          actorKind: NotificationActorKind.system,
          type: NotificationType.orderExpired,
        ),
      );
      expect(identity.kind, NotificationIdentityKind.system);
      expect(identity.displayName, isNull);
      expect(identity.avatarUrl, isNull);
    });

    test('unknown kind fails closed to system', () {
      final identity = policy.resolve(
        _entity(actorKind: NotificationActorKind.unknown, actor: _userCard),
      );
      expect(identity.kind, NotificationIdentityKind.system);
      expect(identity.displayName, isNull);
      expect(identity.avatarUrl, isNull);
    });

    test('anonymized shows role label only, never an avatar', () {
      final identity = policy.resolve(
        _entity(
          actorKind: NotificationActorKind.anonymized,
          actorDisplay: 'Penawar lain',
          actor: _userCard,
          type: NotificationType.auctionBidOutbid,
        ),
      );
      expect(identity.kind, NotificationIdentityKind.anonymized);
      expect(identity.displayName, 'Penawar lain');
      expect(identity.avatarUrl, isNull);
    });

    test('anonymized without label shows no name', () {
      final identity = policy.resolve(
        _entity(actorKind: NotificationActorKind.anonymized),
      );
      expect(identity.kind, NotificationIdentityKind.anonymized);
      expect(identity.displayName, isNull);
      expect(identity.avatarUrl, isNull);
    });

    test('non-personal audience suppresses user identity', () {
      for (final audience in [
        NotificationAudience.adminWork,
        NotificationAudience.adminAlert,
        NotificationAudience.unknown,
      ]) {
        final identity = policy.resolve(
          _entity(
            actorKind: NotificationActorKind.user,
            actor: _userCard,
            audience: audience,
          ),
        );
        expect(
          identity.kind,
          NotificationIdentityKind.system,
          reason: 'audience $audience must not present a person',
        );
        expect(identity.displayName, isNull);
        expect(identity.avatarUrl, isNull);
      }
    });

    test('representative family pins (kind authored by backend)', () {
      // Social / chat / negotiation / counterparty: visible person.
      for (final type in [
        NotificationType.userFollowed,
        NotificationType.postLiked,
        NotificationType.comment,
        NotificationType.postMentioned,
        NotificationType.chatMessage,
        NotificationType.negotiationStarted,
        NotificationType.orderCreated,
        NotificationType.resolutionSellerRejected,
      ]) {
        final identity = policy.resolve(
          _entity(
            actorKind: NotificationActorKind.user,
            actor: _userCard,
            type: type,
          ),
        );
        expect(
          identity.displayName,
          'koi_farm',
          reason: 'type $type must identify the person',
        );
      }
      // Outbid: anonymous.
      final outbid = policy.resolve(
        _entity(
          actorKind: NotificationActorKind.anonymized,
          actorDisplay: 'Penawar lain',
          type: NotificationType.auctionBidOutbid,
        ),
      );
      expect(outbid.kind, NotificationIdentityKind.anonymized);
      // System families: moderation, report/appeal, payment, subscription,
      // announcements — never a person.
      for (final type in [
        NotificationType.moderationPostRemoved,
        NotificationType.supportTicketWaitingUser,
        NotificationType.orderExpired,
        NotificationType.sellerSubscriptionExpired,
        NotificationType.announcement,
        NotificationType.promotionCampaignApproved,
      ]) {
        final identity = policy.resolve(
          _entity(actorKind: NotificationActorKind.system, type: type),
        );
        expect(
          identity.kind,
          NotificationIdentityKind.system,
          reason: 'type $type must use system identity',
        );
      }
    });
  });

  group('NotificationApiMapper identity gate', () {
    Map<String, dynamic> jsonOf({
      String actorKind = 'user',
      Map<String, dynamic>? actor,
      String actorDisplay = '',
      String audience = 'personal',
    }) {
      final map = <String, dynamic>{
        'id': 'n-1',
        'user_id': 'u-1',
        'type': 'post.liked',
        'title': 'T',
        'body': 'B',
        'is_read': false,
        'created_at': '2026-01-01T00:00:00Z',
        'actor_kind': actorKind,
        'actor_display': actorDisplay,
        'audience': audience,
      };
      if (actor != null) {
        map['actor'] = actor;
      }
      return map;
    }

    const actorJson = {
      'id': 'actor-1',
      'username': 'koi_farm',
      'avatar_url': 'https://cdn.test/a.png',
    };

    test('user kind preserves the actor card', () {
      final entity = NotificationApiMapper.toEntity(
        NotificationResponse.fromJson(jsonOf(actor: actorJson)),
      );
      expect(entity.actorKind, NotificationActorKind.user);
      expect(entity.actor?.username, 'koi_farm');
      expect(entity.actor?.avatarUrl, 'https://cdn.test/a.png');
      expect(entity.audience, NotificationAudience.personal);
    });

    test('system kind drops the actor object even if present', () {
      final entity = NotificationApiMapper.toEntity(
        NotificationResponse.fromJson(
          jsonOf(actorKind: 'system', actor: actorJson),
        ),
      );
      expect(entity.actorKind, NotificationActorKind.system);
      expect(entity.actor, isNull);
    });

    test('anonymized kind drops the actor object, keeps the label', () {
      final entity = NotificationApiMapper.toEntity(
        NotificationResponse.fromJson(
          jsonOf(
            actorKind: 'anonymized',
            actor: actorJson,
            actorDisplay: 'Penawar lain',
          ),
        ),
      );
      expect(entity.actorKind, NotificationActorKind.anonymized);
      expect(entity.actor, isNull);
      expect(entity.actorDisplay, 'Penawar lain');
    });

    test('blank avatar degrades to null, blank username preserved', () {
      final entity = NotificationApiMapper.toEntity(
        NotificationResponse.fromJson(
          jsonOf(
            actor: {'id': 'a', 'username': '  ', 'avatar_url': '  '},
          ),
        ),
      );
      expect(entity.actor?.avatarUrl, isNull);
      expect(entity.actor?.username, '  ');
    });

    test('missing audience defaults to personal, unknown kinds parse', () {
      final json = jsonOf()..remove('audience');
      final entity = NotificationApiMapper.toEntity(
        NotificationResponse.fromJson(json),
      );
      expect(entity.audience, NotificationAudience.personal);
      expect(
        NotificationAudience.fromString('admin_work'),
        NotificationAudience.adminWork,
      );
      expect(
        NotificationAudience.fromString('nope'),
        NotificationAudience.unknown,
      );
      expect(
        NotificationActorKind.fromString('nope'),
        NotificationActorKind.unknown,
      );
    });
  });
}
