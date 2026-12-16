import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Trailing "Tambah media" control at the end of a selected-media strip.
///
/// Same tile box as the media tiles (caller passes the strip's width/height).
/// The parent shows this only while the surface's [MediaUploadConfig] still
/// allows another pick — capacity stays owned by the orchestrator policy,
/// never by this widget.
class SelectedMediaAddTile extends StatelessWidget {
  const SelectedMediaAddTile({
    super.key,
    required this.width,
    required this.height,
    required this.onTap,
    this.semanticLabel,
  });

  final double width;
  final double height;
  final VoidCallback onTap;

  /// Optional override; when null the catalog label is used.
  final String? semanticLabel;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return SizedBox(
      width: width,
      height: height,
      child: Material(
        color: scheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(AppShape.r8),
        child: InkWell(
          onTap: onTap,
          borderRadius: BorderRadius.circular(AppShape.r8),
          child: Semantics(
            button: true,
            label: semanticLabel ?? context.l10n.mediaAddSemantic,
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(
                  Icons.add_photo_alternate,
                  size: AppIconSize.action,
                  color: scheme.onSurfaceVariant,
                ),
                const SizedBox(height: AppMetrics.p4),
                Text(
                  context.l10n.mediaAddTileLabel,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
