import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';

/// THE field label authority.
///
/// OWNER DECISION (2026-10-24): a standard form field always shows its label
/// ABOVE the field. The label never floats, never sits inside the field, and
/// never moves between empty / focused / filled / error states.
///
/// The required marker is a NEUTRAL asterisk. It is not red merely because the
/// field is required — red belongs to an actual error state, which the field
/// itself paints through the border and the error text.
///
/// The label is one type role ([TextTheme.labelLarge]) and one ink role. No
/// call site may restate its size, weight, colour or gap.
class AppFieldLabel extends StatelessWidget {
  const AppFieldLabel({
    super.key,
    required this.text,
    this.isRequired = false,
    this.enabled = true,
    this.trailing,
  });

  /// Label copy. Must NOT carry a `*`; required is expressed by [isRequired].
  final String text;

  /// Marks the field as required with a neutral asterisk.
  final bool isRequired;

  /// A disabled field mutes its label. Read-only stays enabled (business
  /// read-only is not the disabled state).
  final bool enabled;

  /// Optional trailing affordance aligned with the label (e.g. a verification
  /// badge or an info tooltip). The label owns the row; the caller owns the
  /// widget's meaning.
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final style = Theme.of(context).textTheme.labelLarge?.copyWith(
      color: enabled ? scheme.onSurface : scheme.onSurfaceVariant,
    );

    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Expanded(
          child: Text.rich(
            TextSpan(
              text: text,
              children: [
                if (isRequired)
                  TextSpan(
                    text: ' *',
                    style: TextStyle(color: scheme.onSurfaceVariant),
                  ),
              ],
            ),
            style: style,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
          ),
        ),
        if (trailing != null) ...[
          const SizedBox(width: AppMetrics.p8),
          trailing!,
        ],
      ],
    );
  }
}
