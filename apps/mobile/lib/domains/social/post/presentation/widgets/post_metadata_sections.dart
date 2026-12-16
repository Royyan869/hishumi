import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/address_location_view.dart';

/// Post Metadata Sections - Display location, hashtags
///
/// Reusable section widgets for displaying post metadata
class PostMetadataSections {
  /// Build location section
  static Widget buildLocationSection({
    required BuildContext context,
    required String? location,
    required VoidCallback onEdit,
    required VoidCallback onRemove,
  }) {
    if (location == null || location.isEmpty) return const SizedBox.shrink();
    final scheme = Theme.of(context).colorScheme;

    return _buildSection(
      context: context,
      icon: Icons.location_on,
      iconColor: AppColors.koiOrange,
      title: context.l10n.postLocationLabel,
      onEdit: onEdit,
      onRemove: onRemove,
      post: AddressLocationText(
        location: location,
        mode: AddressLocationMode.detail,
        style: context.typeRoles.bodyDense.copyWith(color: scheme.onSurface),
      ),
    );
  }

  /// Build hashtags section
  static Widget buildHashtagsSection({
    required BuildContext context,
    required List<String> hashtags,
    required VoidCallback onEdit,
    required Function(String) onRemove,
  }) {
    if (hashtags.isEmpty) return const SizedBox.shrink();

    return _buildSection(
      context: context,
      icon: Icons.tag,
      iconColor: Theme.of(context).colorScheme.secondary,
      title: context.l10n.postHashtagsLabel,
      onEdit: onEdit,
      post: Wrap(
        spacing: 8,
        runSpacing: 8,
        children: hashtags
            .map(
              (tag) => Chip(
                label: Text(
                  tag,
                  style: Theme.of(context).textTheme.labelLarge?.copyWith(
                    color: Theme.of(context).colorScheme.secondary,
                    fontWeight: FontWeight.w500,
                  ),
                ),
                deleteIcon: Icon(
                  Icons.close,
                  size: AppIconSize.inlineGlyph,
                  color: Theme.of(
                    context,
                  ).colorScheme.secondary.withValues(alpha: 0.7),
                ),
                onDeleted: () => onRemove(tag),
                backgroundColor: Theme.of(
                  context,
                ).colorScheme.secondary.withValues(alpha: 0.1),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(AppShape.r16),
                ),
                side: BorderSide.none,
              ),
            )
            .toList(),
      ),
    );
  }

  // Helper method to build section wrapper
  static Widget _buildSection({
    required BuildContext context,
    required IconData icon,
    required Color iconColor,
    required String title,
    required VoidCallback onEdit,
    VoidCallback? onRemove,
    required Widget post,
  }) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      margin: const EdgeInsets.only(bottom: AppMetrics.p12),
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerLow,
        borderRadius: BorderRadius.circular(AppShape.r12),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Row(
                children: [
                  Icon(icon, size: AppIconSize.action, color: iconColor),
                  const SizedBox(width: 8),
                  Text(
                    title,
                    style: context.typeRoles.titleSection.copyWith(
                      fontWeight: FontWeight.w600,
                      color: scheme.onSurface,
                    ),
                  ),
                ],
              ),
              Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  GestureDetector(
                    onTap: onEdit,
                    child: Icon(
                      Icons.edit,
                      size: AppIconSize.inlineGlyph,
                      color: scheme.onSurfaceVariant,
                      semanticLabel: context.l10n.sellerWizardEditAddress,
                    ),
                  ),
                  if (onRemove != null) ...[
                    const SizedBox(width: 12),
                    GestureDetector(
                      onTap: onRemove,
                      child: Icon(
                        Icons.close,
                        size: AppIconSize.action,
                        color: scheme.onSurfaceVariant,
                        semanticLabel: context.l10n.delete,
                      ),
                    ),
                  ],
                ],
              ),
            ],
          ),
          const SizedBox(height: 8),
          post,
        ],
      ),
    );
  }
}
