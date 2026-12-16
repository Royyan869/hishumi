/// Notification identity presentation policy (B3).
///
/// The ONE centralized mapping from a notification row to the identity the
/// inbox UI may render. Pure domain logic with no Flutter dependency.
///
/// Inputs are backend authorities only: the row's canonical `actorKind`,
/// the hydrated `actor` card (present solely for recipient-visible humans),
/// `actorDisplay` (backend role label for anonymized causes), and `audience`.
/// The notification *type* is deliberately NOT an input: which party is
/// visible on which row is decided by the backend producer (B2/N2-B) and
/// encoded in the row — this file never duplicates that business logic and
/// widgets must never switch on type strings.
///
/// Policy (owner-approved L-02):
/// - `user` + card            → actor name + avatar (social, chat,
///   negotiation, counterparty transactions the recipient may see).
/// - `user` without card/name → generic person fallback; no invented name.
/// - `system` / unknown kind  → HiShumi/system identity; never a user avatar.
/// - `anonymized`             → backend role label only ("Penjual", "Admin",
///   ...); never an avatar, never the other party's identity.
/// - non-personal audience    → system treatment (never leak Admin Work /
///   Admin Alert context into personal presentation).
library;

import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';

/// Renderable identity kind for one notification row.
enum NotificationIdentityKind {
  /// A person the recipient is authorized to see (avatar or fallback glyph).
  user,

  /// HiShumi/system cause (system badge, no person).
  system,

  /// Sensitive cause described only by the backend role label.
  anonymized,
}

/// Renderable identity for one notification row.
class NotificationIdentity {
  final NotificationIdentityKind kind;

  /// Actor username (user) or backend role label (anonymized). Null when no
  /// name may be shown (system rows, missing actors).
  final String? displayName;

  /// Actor avatar URL. Non-null only for `user` rows whose card carries one.
  /// System and anonymized rows never expose an avatar.
  final String? avatarUrl;

  const NotificationIdentity({
    required this.kind,
    this.displayName,
    this.avatarUrl,
  });

  /// System identity: no name, no avatar.
  static const system = NotificationIdentity(
    kind: NotificationIdentityKind.system,
  );
}

/// Centralized B3 identity policy.
class NotificationIdentityPolicy {
  const NotificationIdentityPolicy();

  /// Resolve the renderable identity for a notification entity.
  NotificationIdentity resolve(NotificationEntity entity) {
    // Audience separation: only personal rows may present a person. Any
    // other audience (admin_work, admin_alert, unknown) renders as system —
    // internal context must never leak into personal presentation.
    if (entity.audience != NotificationAudience.personal) {
      return NotificationIdentity.system;
    }

    switch (entity.actorKind) {
      case NotificationActorKind.user:
        final actor = entity.actor;
        if (actor == null || actor.id.isEmpty) {
          // Missing/deleted/unavailable actor: generic person, no name.
          // Usernames are never invented (backend username doctrine).
          return const NotificationIdentity(
            kind: NotificationIdentityKind.user,
          );
        }
        final name = actor.username.trim();
        return NotificationIdentity(
          kind: NotificationIdentityKind.user,
          displayName: name.isNotEmpty ? name : null,
          avatarUrl: actor.avatarUrl,
        );
      case NotificationActorKind.anonymized:
        // Role label only; avatar is always suppressed for sensitive causes.
        final label = entity.actorDisplay.trim();
        return NotificationIdentity(
          kind: NotificationIdentityKind.anonymized,
          displayName: label.isNotEmpty ? label : null,
        );
      case NotificationActorKind.system:
      case NotificationActorKind.unknown:
        // Unknown kinds fail closed to system: no identity claim without
        // backend authority.
        return NotificationIdentity.system;
    }
  }
}
