import 'package:flutter/material.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Displays the phone number being verified
class PhoneDisplay extends StatelessWidget {
  final String phoneNumber;

  const PhoneDisplay({super.key, required this.phoneNumber});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p16,
        vertical: AppMetrics.p12,
      ),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Icon(
            Icons.phone,
            size: AppIconSize.inlineGlyph,
            color: scheme.onSurfaceVariant,
          ),
          const SizedBox(width: 8),
          // Flexible: the formatted number must wrap instead of overflowing
          // the Row on narrow screens / large text scale (layout-proofed by
          // phone_verification_dialog_layout_test).
          Flexible(
            child: Text(
              phoneNumber,
              textAlign: TextAlign.center,
              style: context.typeRoles.titleCompact.copyWith(
                fontWeight: FontWeight.w600,
                color: scheme.onSurface,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
