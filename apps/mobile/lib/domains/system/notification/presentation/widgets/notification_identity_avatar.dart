/// Notification identity avatar (B3).
///
/// Renders the leading identity visual for one resolved [NotificationIdentity]:
/// - user with avatar URL → circular actor photo with safe fallback;
/// - user without avatar   → initial-letter medallion (backend username) or a
///   generic person glyph when no name exists — never an invented identity;
/// - system                → HiShumi/system badge (tinted container + shield
///   glyph); never an arbitrary actor avatar;
/// - anonymized            → incognito glyph medallion; the role label (if any)
///   is rendered by the caller as text, never as an avatar.
///
/// Object thumbnails are deliberately NOT rendered here: the notification
/// data contract carries navigation identifiers only, and an object image
/// must never be mistaken for actor identity.
library;

import 'package:flutter/material.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/system/notification/domain/services/notification_identity_policy.dart';
import 'package:hishumi/shared/widgets/app_image.dart';

class NotificationIdentityAvatar extends StatelessWidget {
  final NotificationIdentity identity;
  final double size;

  const NotificationIdentityAvatar({
    super.key,
    required this.identity,
    this.size = 48,
  });

  @override
  Widget build(BuildContext context) {
    switch (identity.kind) {
      case NotificationIdentityKind.user:
        return _buildUser(context);
      case NotificationIdentityKind.system:
        return _buildSystem(context);
      case NotificationIdentityKind.anonymized:
        return _buildAnonymized(context);
    }
  }

  Widget _buildUser(BuildContext context) {
    final avatarUrl = identity.avatarUrl;
    if (avatarUrl != null && avatarUrl.isNotEmpty) {
      return ClipOval(
        child: AppImage(
          imageUrl: avatarUrl,
          width: size,
          height: size,
          fit: BoxFit.cover,
          isCircle: true,
          errorWidget: _fallbackGlyph(context, Icons.person_outline),
        ),
      );
    }
    final name = (identity.displayName ?? '').trim();
    if (name.isNotEmpty) {
      return _initialMedallion(context, name.characters.first.toUpperCase());
    }
    return _fallbackGlyph(context, Icons.person_outline);
  }

  Widget _buildSystem(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: scheme.primary.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(AppShape.r12),
      ),
      child: Icon(
        Icons.verified_user_outlined,
        color: scheme.primary,
        size: AppIconSize.header,
      ),
    );
  }

  Widget _buildAnonymized(BuildContext context) {
    return _fallbackGlyph(context, Icons.visibility_off_outlined);
  }

  Widget _initialMedallion(BuildContext context, String initial) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: scheme.secondaryContainer,
        shape: BoxShape.circle,
      ),
      child: Center(
        child: Text(
          initial,
          style: TextStyle(
            color: scheme.onSecondaryContainer,
            fontWeight: FontWeight.w700,
            fontSize: size * 0.4,
          ),
          maxLines: 1,
          overflow: TextOverflow.clip,
        ),
      ),
    );
  }

  Widget _fallbackGlyph(BuildContext context, IconData glyph) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHighest,
        shape: BoxShape.circle,
      ),
      child: Icon(
        glyph,
        color: scheme.onSurfaceVariant,
        size: AppIconSize.header,
      ),
    );
  }
}
