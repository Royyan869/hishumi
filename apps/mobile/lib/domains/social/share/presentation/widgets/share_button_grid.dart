import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import '../../domain/entities/share_destination.dart';
import 'share_destination_extensions.dart';

/// Compact grid button for share destinations
class ShareButtonGrid extends StatelessWidget {
  final List<ShareDestination> destinations;
  final Function(ShareDestination) onTap;

  /// Destinations that are known-invalid for this target. They stay visible
  /// (the whole Share surface is never hidden) but cannot be tapped.
  final Set<ShareDestinationType> disabledDestinations;

  const ShareButtonGrid({
    super.key,
    required this.destinations,
    required this.onTap,
    this.disabledDestinations = const {},
  });

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p16,
        vertical: AppMetrics.p12,
      ),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final columns = constraints.maxWidth >= 360 ? 4 : 3;
          return GridView.builder(
            shrinkWrap: true,
            physics: const NeverScrollableScrollPhysics(),
            gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
              crossAxisCount: columns,
              crossAxisSpacing: 8,
              mainAxisSpacing: 16,
              childAspectRatio: 0.9,
            ),
            itemCount: destinations.length,
            itemBuilder: (context, index) =>
                _buildButton(context, destinations[index]),
          );
        },
      ),
    );
  }

  Widget _buildButton(BuildContext context, ShareDestination destination) {
    final scheme = Theme.of(context).colorScheme;
    final textColor = scheme.onSurface;
    final iconBgColor = scheme.surfaceContainerHighest;
    final destinationColor = destination.color;
    final disabled = disabledDestinations.contains(destination.type);

    return Opacity(
      opacity: disabled ? 0.4 : 1.0,
      child: Semantics(
        enabled: !disabled,
        child: InkWell(
          onTap: disabled ? null : () => onTap(destination),
          borderRadius: BorderRadius.circular(AppShape.r12),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              // Icon container
              Container(
                width: 56,
                height: 56,
                decoration: BoxDecoration(
                  color: destinationColor != null
                      ? destinationColor.withValues(alpha: 0.12)
                      : iconBgColor,
                  borderRadius: BorderRadius.circular(AppShape.r12),
                ),
                child: Icon(
                  destination.iconData,
                  color: destinationColor ?? scheme.onSurfaceVariant,
                  size: AppIconSize.emphasis,
                ),
              ),
              const SizedBox(height: 8),
              // Label
              Text(
                destination.label(context.l10n),
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: textColor,
                  fontWeight: FontWeight.w500,
                ),
                textAlign: TextAlign.center,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
              ),
            ],
          ),
        ),
      ),
    );
  }
}
