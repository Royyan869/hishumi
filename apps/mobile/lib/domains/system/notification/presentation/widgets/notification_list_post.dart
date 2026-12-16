/// Notification List Post
///
/// Renders the loaded notification list grouped by date, with pull-to-refresh
/// and the non-destructive inline refresh-error banner. Background
/// invalidation never shows a foreground progress bar. The page-level
/// loading/error/empty states are owned by the screen; this widget only renders
/// a non-empty collection.
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart' hide NotificationEntity;
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/presentation/widgets/notification_dismissible_item.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';

import 'package:flutter/material.dart';

class NotificationListPost extends ConsumerStatefulWidget {
  final String userId;
  final List<NotificationEntity> notifications;
  final Function(NotificationEntity) onNotificationTap;

  /// True when the last refresh failed while data is still on screen.
  final bool hasRefreshError;

  /// Canonical refresh operation (re-runs the list authority).
  final Future<void> Function() onRefresh;

  const NotificationListPost({
    super.key,
    required this.userId,
    required this.notifications,
    required this.onNotificationTap,
    required this.onRefresh,
    this.hasRefreshError = false,
  });

  @override
  ConsumerState<NotificationListPost> createState() =>
      _NotificationListPostState();
}

class _NotificationListPostState extends ConsumerState<NotificationListPost> {
  String? _openId;

  @override
  Widget build(BuildContext context) {
    // Group notifications by date
    final groupedNotifications = _groupNotificationsByDate(
      widget.notifications,
    );
    // Background refresh is silent: rows stay exactly as-is. Only an actual
    // refresh failure earns an inline banner.
    final showStatus = widget.hasRefreshError;
    final statusOffset = showStatus ? 1 : 0;

    return RefreshIndicator(
      onRefresh: widget.onRefresh,
      child: ListView.builder(
        padding: const EdgeInsets.only(bottom: AppMetrics.p12),
        itemCount: groupedNotifications.length + statusOffset,
        itemBuilder: (context, index) {
          // Non-destructive refresh status: rows stay, the error banner on top.
          if (showStatus && index == 0) {
            return _buildRefreshErrorBanner(context);
          }
          final group = groupedNotifications[index - statusOffset];
          return _buildDateGroup(context, group);
        },
      ),
    );
  }

  /// Minimum bounded refresh-failure indication: persistent inline banner
  /// with safe localized copy and a retry that re-runs the canonical refresh.
  Widget _buildRefreshErrorBanner(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final l10n = context.l10n;
    return Semantics(
      container: true,
      liveRegion: true,
      child: Container(
        width: double.infinity,
        margin: const EdgeInsets.fromLTRB(
          AppMetrics.p16,
          AppMetrics.p12,
          AppMetrics.p16,
          AppMetrics.p4,
        ),
        padding: const EdgeInsets.symmetric(
          horizontal: AppMetrics.p12,
          vertical: AppMetrics.p8,
        ),
        decoration: BoxDecoration(
          color: scheme.errorContainer,
          borderRadius: BorderRadius.circular(AppShape.r12),
          border: Border.all(color: scheme.error),
        ),
        child: Row(
          children: [
            Icon(
              Icons.refresh_outlined,
              size: AppIconSize.action,
              color: scheme.onErrorContainer,
            ),
            const SizedBox(width: AppMetrics.p8),
            Expanded(
              child: Text(
                l10n.pageErrorMessage,
                style: context.typeRoles.bodyDense.copyWith(
                  color: scheme.onErrorContainer,
                ),
              ),
            ),
            TextButton(
              onPressed: widget.onRefresh,
              child: Text(l10n.retryAction),
            ),
          ],
        ),
      ),
    );
  }

  /// Group notifications by date
  List<_NotificationDateGroup> _groupNotificationsByDate(
    List<NotificationEntity> notifications,
  ) {
    final now = DateTime.now();
    final today = DateTime(now.year, now.month, now.day);
    final yesterday = today.subtract(const Duration(days: 1));
    final l10n = context.l10n;

    final groups = <_NotificationDateGroup>[];

    for (final notification in notifications) {
      final notificationDate = DateTime(
        notification.createdAt.year,
        notification.createdAt.month,
        notification.createdAt.day,
      );

      String dateLabel;
      if (notificationDate == today) {
        dateLabel = l10n.notificationDateToday;
      } else if (notificationDate == yesterday) {
        dateLabel = l10n.notificationDateYesterday;
      } else {
        dateLabel = context.formatters.formatDate(notificationDate);
      }

      // Find existing group or create new one
      final existingGroup = groups.indexWhere((g) => g.dateLabel == dateLabel);
      if (existingGroup >= 0) {
        groups[existingGroup].notifications.add(notification);
      } else {
        groups.add(
          _NotificationDateGroup(
            dateLabel: dateLabel,
            notifications: [notification],
          ),
        );
      }
    }

    return groups;
  }

  /// Build a date group with header and notifications
  Widget _buildDateGroup(BuildContext context, _NotificationDateGroup group) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        // Date header
        Padding(
          padding: const EdgeInsets.fromLTRB(
            AppMetrics.p16,
            AppMetrics.p16,
            AppMetrics.p16,
            AppMetrics.p8,
          ),
          child: Text(
            group.dateLabel,
            style: context.typeRoles.labelMicro.copyWith(
              fontWeight: FontWeight.w600,
              color: Theme.of(context).colorScheme.onSurfaceVariant,
              letterSpacing: 0.5,
            ),
          ),
        ),
        // Notifications in this group
        ...group.notifications.asMap().entries.map((entry) {
          final index = entry.key;
          final notification = entry.value;
          final isLast = index == group.notifications.length - 1;

          return NotificationDismissibleItem(
            key: ValueKey(notification.id),
            notification: notification,
            userId: widget.userId,
            isLast: isLast,
            isOpen: _openId == notification.id,
            onOpen: () => setState(() => _openId = notification.id),
            onClose: () => setState(() {
              if (_openId == notification.id) _openId = null;
            }),
            onTap: () => widget.onNotificationTap(notification),
          );
        }),
      ],
    );
  }
}

/// Date group for notifications
class _NotificationDateGroup {
  final String dateLabel;
  final List<NotificationEntity> notifications;

  _NotificationDateGroup({
    required this.dateLabel,
    required this.notifications,
  });
}
