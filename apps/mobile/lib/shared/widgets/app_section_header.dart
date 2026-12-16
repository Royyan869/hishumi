import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';

/// THE section-header authority for grouped list surfaces (Settings, etc.).
///
/// One spelling: `p16 p16 p8` padding, a 20-px leading glyph, and a
/// `bodyDense` label in `onSurfaceVariant`. Before this widget the same
/// `Row(Icon + SizedBox(8) + Text)` block was copied into six Settings
/// sections, so any change had to be made six times or it drifted.
class AppSectionHeader extends StatelessWidget {
  final IconData icon;
  final String title;

  const AppSectionHeader({super.key, required this.icon, required this.title});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return Padding(
      padding: const EdgeInsets.fromLTRB(
        AppMetrics.p16,
        AppMetrics.p16,
        AppMetrics.p16,
        AppMetrics.p8,
      ),
      child: Row(
        children: [
          Icon(icon, size: AppIconSize.action, color: scheme.onSurfaceVariant),
          const SizedBox(width: AppMetrics.p8),
          Text(
            title,
            style: context.typeRoles.bodyDense.copyWith(
              fontWeight: FontWeight.w600,
              color: scheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}
