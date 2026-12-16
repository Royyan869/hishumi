import 'package:flutter/material.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Compact suggestion capsule shared by Global Search and Commerce shortcuts.
class SearchSuggestionCapsule extends StatelessWidget {
  final String label;
  final VoidCallback onPressed;

  const SearchSuggestionCapsule({
    super.key,
    required this.label,
    required this.onPressed,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return FilterChip(
      label: Text(label, maxLines: 1, overflow: TextOverflow.ellipsis),
      onSelected: (_) => onPressed(),
      showCheckmark: false,
      visualDensity: VisualDensity.compact,
      materialTapTargetSize: MaterialTapTargetSize.shrinkWrap,
      backgroundColor: scheme.surfaceContainerHigh,
      selectedColor: scheme.primary.withValues(alpha: 0.2),
      labelStyle: Theme.of(
        context,
      ).textTheme.labelLarge?.copyWith(color: scheme.onSurfaceVariant),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppShape.r20),
        side: BorderSide(color: scheme.outlineVariant),
      ),
    );
  }
}
