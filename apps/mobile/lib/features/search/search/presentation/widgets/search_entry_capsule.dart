import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';

/// Canonical Search entry capsule.
///
/// ONE presentation authority for the two Search entry points on the main
/// shell: Home opens Global Search, Marketplace opens Commerce Search. It is a
/// tappable affordance only — it never owns query state or navigation
/// authority; the caller supplies the hint copy and the tap handler.
class SearchEntryCapsule extends StatelessWidget {
  final String hintText;
  final VoidCallback onTap;

  const SearchEntryCapsule({
    super.key,
    required this.hintText,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final radius = BorderRadius.circular(AppShape.r12);

    return Semantics(
      button: true,
      label: hintText,
      child: Material(
        color: scheme.surfaceContainerHighest,
        borderRadius: radius,
        child: InkWell(
          onTap: onTap,
          borderRadius: radius,
          child: Container(
            height: 44,
            padding: const EdgeInsets.symmetric(horizontal: AppMetrics.p12),
            decoration: BoxDecoration(
              borderRadius: radius,
              border: Border.all(color: scheme.outlineVariant),
            ),
            child: Row(
              children: [
                Icon(
                  Icons.search,
                  size: AppIconSize.action,
                  color: scheme.onSurfaceVariant,
                ),
                const SizedBox(width: AppMetrics.p8),
                Expanded(
                  child: Text(
                    hintText,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: context.typeRoles.bodyDense.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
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
