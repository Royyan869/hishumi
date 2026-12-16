import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';

/// The chrome for a form-field STATE ROW that is not an editable control
/// (loading, empty, disabled, error). It paints the SAME box as a real field by
/// READING `inputDecorationTheme` — fill, radius, border side, padding and
/// minimum height — instead of re-spelling them.
///
/// This is what lets a wilayah dropdown keep one geometry across its data,
/// loading, empty and error states without a second local decoration authority.
class AppFieldShell extends StatelessWidget {
  const AppFieldShell({
    super.key,
    required this.child,
    this.enabled = true,
    this.error = false,
  });

  final Widget child;
  final bool enabled;
  final bool error;

  @override
  Widget build(BuildContext context) {
    final decoration = Theme.of(context).inputDecorationTheme;
    final rawBorder =
        (error
            ? decoration.errorBorder
            : enabled
            ? decoration.enabledBorder
            : decoration.disabledBorder) ??
        decoration.border;
    final border = rawBorder is OutlineInputBorder
        ? rawBorder
        : const OutlineInputBorder(borderRadius: AppShape.containerRadius);

    return Container(
      constraints: decoration.constraints,
      padding: decoration.contentPadding ?? AppMetrics.inputPadding,
      decoration: BoxDecoration(
        color: decoration.fillColor,
        borderRadius: border.borderRadius,
        border: Border.fromBorderSide(border.borderSide),
      ),
      child: child,
    );
  }
}
