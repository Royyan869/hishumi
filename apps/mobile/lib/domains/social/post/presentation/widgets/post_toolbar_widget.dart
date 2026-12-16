import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/count_badge.dart';

/// Post Toolbar Widget - Action toolbar for post creation
///
/// Features:
/// - Quick media actions (Gallery, Camera)
/// - Tag people
/// - Add location (Post only - Request uses auto location)
/// Note: Settings moved to header (visibility dropdown & allow comments switch)
class PostToolbarWidget extends StatelessWidget {
  final VoidCallback onGalleryTap;
  final VoidCallback onCameraTap;
  final VoidCallback onTagPeopleTap;
  final VoidCallback onLocationTap;
  final int taggedPeopleCount;
  final bool hasLocation;

  const PostToolbarWidget({
    super.key,
    required this.onGalleryTap,
    required this.onCameraTap,
    required this.onTagPeopleTap,
    required this.onLocationTap,
    this.taggedPeopleCount = 0,
    this.hasLocation = false,
  });

  @override
  Widget build(BuildContext context) {
    // Height is CONTENT-DRIVEN on purpose. A hand-summed literal height
    // (this used to be `height: 60`) has no slack budget in the foundation
    // ladder, so any step move in the type roles overflows the icon+label
    // column. Let the row size itself from the roles instead.
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p8,
        vertical: AppMetrics.p8,
      ),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.spaceEvenly,
        children: [
          _ToolbarIcon(
            icon: Icons.photo_library,
            color: context.statusColors.success,
            label: context.l10n.postToolbarGallery,
            onTap: onGalleryTap,
          ),
          _ToolbarIcon(
            icon: Icons.camera_alt,
            color: Theme.of(context).colorScheme.secondary,
            label: context.l10n.postToolbarCamera,
            onTap: onCameraTap,
          ),
          _ToolbarIcon(
            icon: Icons.person_add,
            color: Theme.of(context).colorScheme.primary,
            label: context.l10n.postToolbarTag,
            count: taggedPeopleCount > 0 ? taggedPeopleCount : null,
            onTap: onTagPeopleTap,
          ),
          _ToolbarIcon(
            icon: Icons.location_on,
            color: AppColors.koiOrange,
            label: context.l10n.postLocationLabel,
            showCheck: hasLocation,
            onTap: onLocationTap,
          ),
        ],
      ),
    );
  }
}

/// Individual toolbar icon widget
class _ToolbarIcon extends StatelessWidget {
  final IconData icon;
  final Color color;
  final String label;
  final VoidCallback onTap;
  final int? count;
  final bool showCheck;

  const _ToolbarIcon({
    required this.icon,
    required this.color,
    required this.label,
    required this.onTap,
    this.count,
    this.showCheck = false,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final iconWidget = count != null && count! > 0
        ? CountBadgeOverlay(
            count: count!,
            backgroundColor: scheme.primary,
            foregroundColor: scheme.onPrimary,
            child: Icon(icon, size: AppIconSize.action, color: color),
          )
        : Icon(icon, size: AppIconSize.action, color: color);

    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(AppShape.r8),
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: AppMetrics.p4,
          vertical: AppMetrics.p4,
        ),
        child: Stack(
          clipBehavior: Clip.none,
          children: [
            Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                iconWidget,
                const SizedBox(height: 2),
                Text(
                  label,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: scheme.onSurfaceVariant,
                    fontWeight: FontWeight.w500,
                  ),
                ),
              ],
            ),
            if (showCheck)
              Positioned(
                right: -4,
                top: -2,
                child: Container(
                  padding: const EdgeInsets.all(AppMetrics.p4),
                  decoration: BoxDecoration(
                    color: scheme.primary,
                    shape: BoxShape.circle,
                  ),
                  constraints: const BoxConstraints(
                    minWidth: 14,
                    minHeight: 14,
                  ),
                  child: Text(
                    '✓',
                    style: context.typeRoles.labelMicro.copyWith(
                      color: scheme.onPrimary,
                      fontWeight: FontWeight.bold,
                    ),
                    textAlign: TextAlign.center,
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}
