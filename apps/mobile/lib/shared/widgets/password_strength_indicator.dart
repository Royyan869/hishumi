import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/helpers/canonical_password_strength.dart';
import 'package:hishumi/shared/presentation/labels/password_strength_label.dart';

/// Canonical password strength meter.
///
/// Consumes the single canonical strength authority
/// ([CanonicalPasswordStrength]) and renders the three-state classification
/// (Weak / Medium / Strong) with a progress bar.
///
/// - Empty password → neutral state (no bar fill, no label).
/// - Strength updates purely from [password]; the widget rebuilds whenever
///   the parent rebuilds with a new value (realtime on typing is the parent
///   screen's responsibility via controller listener / onChanged).
///
/// This is UX feedback only.  Password validity remains the authority of
/// [CanonicalPasswordPolicy]; this widget never gates submission.
class PasswordStrengthIndicator extends StatelessWidget {
  final String password;

  const PasswordStrengthIndicator({super.key, required this.password});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final level = CanonicalPasswordStrength.evaluate(password);

    // Neutral state for empty input: no classification, no "Weak" warning.
    if (level == null) {
      return const SizedBox.shrink();
    }

    final color = _colorFor(context, level);
    final progress = CanonicalPasswordStrength.progress(password);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        const SizedBox(height: 8),
        Row(
          children: [
            Expanded(
              child: LinearProgressIndicator(
                value: progress,
                backgroundColor: scheme.surfaceContainerHighest,
                valueColor: AlwaysStoppedAnimation<Color>(color),
                minHeight: 4,
              ),
            ),
            const SizedBox(width: 8),
            Text(
              passwordStrengthLabel(context.l10n, level),
              style: context.typeRoles.labelMicro.copyWith(
                fontWeight: FontWeight.w500,
                color: color,
              ),
            ),
          ],
        ),
      ],
    );
  }

  Color _colorFor(BuildContext context, PasswordStrengthLevel level) {
    final scheme = Theme.of(context).colorScheme;
    switch (level) {
      case PasswordStrengthLevel.weak:
        return scheme.error;
      case PasswordStrengthLevel.medium:
        return context.statusColors.warning;
      case PasswordStrengthLevel.strong:
        return context.statusColors.success;
    }
  }
}
