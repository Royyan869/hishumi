import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/core/core.dart';

/// Reusable user header widget with avatar, name, username, and timeago
///
/// Used across cards and detail screens for consistent user information display
class UserHeaderWidget extends ConsumerWidget {
  final String userId;
  final String name;
  final String? username;
  final String? avatarUrl;
  final DateTime createdAt;
  final VoidCallback? onTap;
  final bool showTimeAgo;
  final UserHeaderSize size;
  final bool showOnlineStatus;

  const UserHeaderWidget({
    super.key,
    required this.userId,
    required this.name,
    this.username,
    this.avatarUrl,
    required this.createdAt,
    this.onTap,
    this.showTimeAgo = true,
    this.size = UserHeaderSize.medium,
    this.showOnlineStatus = false,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        // User Avatar - Only this is tappable
        GestureDetector(onTap: onTap, child: _buildAvatar(context, ref)),
        SizedBox(width: _getSpacing()),

        // User Info - NOT tappable
        // Use Flexible instead of ConstrainedBox to allow dynamic width
        Flexible(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              // Name
              Text(
                name,
                style: _getNameStyle(theme),
                overflow: TextOverflow.ellipsis,
              ),

              // Username and TimeAgo row
              if (username != null || showTimeAgo) ...[
                SizedBox(height: _getVerticalSpacing()),
                Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    // Username
                    if (username != null) ...[
                      Flexible(
                        child: Text(
                          '@$username',
                          style: _getSecondaryStyle(theme),
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                      if (showTimeAgo) ...[
                        Text(' • ', style: _getSecondaryStyle(theme)),
                      ],
                    ],

                    // TimeAgo — secondary metadata: flex-bounded so the
                    // header can never overflow, single-line with ellipsis
                    // when horizontal space is insufficient.
                    if (showTimeAgo)
                      Flexible(
                        child: TimeAgoWidget.compact(
                          dateTime: createdAt,
                          color: scheme.onSurfaceVariant,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                  ],
                ),
              ],
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildAvatar(BuildContext context, WidgetRef ref) {
    final avatarSize = switch (size) {
      UserHeaderSize.small => 24.0,
      UserHeaderSize.medium => 40.0,
      UserHeaderSize.large => 80.0,
    };

    final avatar = HybridAvatar(
      userId: userId,
      savedAvatarUrl: avatarUrl,
      size: avatarSize,
    );

    if (!showOnlineStatus) {
      return avatar;
    }

    // Wrap with online status indicator (green dot)
    final isOnlineAsync = ref.watch(userOnlineStatusProvider(userId));
    final isOnline = isOnlineAsync.value ?? false;

    final dotSize = (avatarSize * 0.25).clamp(6.0, 12.0);

    return Stack(
      children: [
        avatar,
        if (isOnline)
          Positioned(
            right: 0,
            bottom: 0,
            child: Container(
              width: dotSize,
              height: dotSize,
              decoration: BoxDecoration(
                color: context.statusColors.success,
                shape: BoxShape.circle,
                border: Border.all(
                  color: Theme.of(context).colorScheme.surface,
                  width: 1.5,
                ),
              ),
            ),
          ),
      ],
    );
  }

  double _getSpacing() {
    switch (size) {
      case UserHeaderSize.small:
        return 8;
      case UserHeaderSize.medium:
        return 12;
      case UserHeaderSize.large:
        return 16;
    }
  }

  double _getVerticalSpacing() {
    switch (size) {
      case UserHeaderSize.small:
        return 2;
      case UserHeaderSize.medium:
        return 4;
      case UserHeaderSize.large:
        return 6;
    }
  }

  TextStyle _getNameStyle(ThemeData theme) {
    switch (size) {
      case UserHeaderSize.small:
        return theme.textTheme.bodyMedium?.copyWith(
              fontWeight: FontWeight.w600,
            ) ??
            const TextStyle();
      case UserHeaderSize.medium:
        return theme.textTheme.titleMedium?.copyWith(
              fontWeight: FontWeight.w600,
            ) ??
            const TextStyle();
      case UserHeaderSize.large:
        return theme.textTheme.titleLarge?.copyWith(
              fontWeight: FontWeight.w600,
            ) ??
            const TextStyle();
    }
  }

  TextStyle _getSecondaryStyle(ThemeData theme) {
    final baseStyle = switch (size) {
      UserHeaderSize.small => theme.textTheme.bodySmall,
      UserHeaderSize.medium => theme.textTheme.bodySmall,
      UserHeaderSize.large => theme.textTheme.bodyMedium,
    };

    return baseStyle?.copyWith(color: theme.colorScheme.onSurfaceVariant) ??
        const TextStyle();
  }
}

/// Size variants for UserHeaderWidget
enum UserHeaderSize {
  small, // For compact layouts
  medium, // Default size for cards
  large, // For detail screens or prominent displays
}
