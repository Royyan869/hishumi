import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';

/// Persistent commerce restriction indicator for the user's OWN profile.
///
/// AUTHORITY: [CommerceRestriction] is a backend projection (`GET /users/me`).
/// This widget only renders the verdict it receives — it never recomputes
/// `active` from the deadline. It is intentionally NOT dismissible while the
/// restriction is active.
///
/// Commerce restriction is not account suspension/ban and not a seller
/// subscription state: browsing stays available, only commerce actions are
/// blocked. The banner therefore renders as inline status, never as a gate.
class CommerceRestrictionBanner extends StatelessWidget {
  final CommerceRestriction restriction;

  const CommerceRestrictionBanner({super.key, required this.restriction});

  @override
  Widget build(BuildContext context) {
    // Only a CONFIRMED active restriction renders. Inactive historical rows and
    // unreadable ("unknown") statuses must not render an active banner.
    if (!restriction.isActive) {
      return const SizedBox.shrink();
    }

    final scheme = Theme.of(context).colorScheme;
    final warning = context.statusColors.warning;
    final until = restriction.restrictedUntil;

    final body = until == null
        ? context.l10n.commerceRestrictionBodyActive
        : context.l10n.commerceRestrictionBodyUntil(
            context.formatters.formatDateTime(until.toLocal()),
          );

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p16,
        vertical: AppMetrics.p12,
      ),
      decoration: BoxDecoration(
        color: warning.withValues(alpha: 0.12),
        border: Border(
          bottom: BorderSide(color: warning.withValues(alpha: 0.3)),
        ),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(Icons.info_outline, size: AppIconSize.action, color: warning),
          const SizedBox(width: AppMetrics.p12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  context.l10n.commerceRestrictionTitle,
                  style: context.typeRoles.titleCompact.copyWith(
                    fontWeight: FontWeight.w600,
                    color: scheme.onSurface,
                  ),
                ),
                const SizedBox(height: AppMetrics.p4),
                Text(
                  body,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: scheme.onSurface,
                  ),
                ),
                const SizedBox(height: AppMetrics.p4),
                Text(
                  context.l10n.commerceRestrictionSupportHint,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
