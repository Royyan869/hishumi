/// Dropdown State Builders
///
/// ONE authority for the states a wilayah field shows while it has no dropdown
/// to show: disabled, empty, loading, error.
///
/// The rows paint the SAME chrome as a real field by reading
/// `inputDecorationTheme` through [AppFieldShell] — no local fill, border,
/// radius or padding. The old private copies in city/district/village spelled
/// one row four times; this file is the only implementation now.
library;

import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_field_shell.dart';

/// Helper class untuk membuat state builders pada dropdown wilayah
class DropdownStateBuilders {
  const DropdownStateBuilders._();

  /// The row that STANDS IN for the field while the real dropdown is not shown.
  static Widget fieldRow({
    required List<Widget> children,
    bool enabled = true,
    bool error = false,
  }) {
    return AppFieldShell(
      enabled: enabled,
      error: error,
      child: Row(children: children),
    );
  }

  /// The optional leading icon and its gap — one spelling for four states.
  static List<Widget> _leading(
    BuildContext context,
    IconData? prefixIcon, {
    Color? color,
  }) {
    if (prefixIcon == null) return const <Widget>[];
    return <Widget>[
      Icon(
        prefixIcon,
        size: AppIconSize.header,
        color: color ?? Theme.of(context).colorScheme.onSurfaceVariant,
      ),
      const SizedBox(width: AppMetrics.p12),
    ];
  }

  static TextStyle? _textStyle(BuildContext context, Color color) =>
      Theme.of(context).textTheme.bodyLarge?.copyWith(color: color);

  /// Build disabled dropdown state
  static Widget buildDisabled({
    required BuildContext context,
    required String text,
    IconData? prefixIcon,
  }) {
    final scheme = Theme.of(context).colorScheme;
    return fieldRow(
      enabled: false,
      children: [
        ..._leading(context, prefixIcon),
        Text(text, style: _textStyle(context, scheme.onSurfaceVariant)),
      ],
    );
  }

  /// Build empty dropdown state
  static Widget buildEmpty({
    required BuildContext context,
    required String text,
    IconData? prefixIcon,
  }) {
    return buildDisabled(context: context, text: text, prefixIcon: prefixIcon);
  }

  /// Build loading dropdown state
  static Widget buildLoading({
    required BuildContext context,
    required String text,
    IconData? prefixIcon,
  }) {
    final scheme = Theme.of(context).colorScheme;
    return fieldRow(
      children: [
        ..._leading(context, prefixIcon),
        const SizedBox(
          width: AppIconSize.action,
          height: AppIconSize.action,
          child: CircularProgressIndicator(strokeWidth: 2),
        ),
        const SizedBox(width: AppMetrics.p12),
        Text(text, style: _textStyle(context, scheme.onSurfaceVariant)),
      ],
    );
  }

  /// Build error dropdown state
  static Widget buildError({
    required BuildContext context,
    required String text,
    IconData? prefixIcon,
  }) {
    final error = context.statusColors.error;
    return fieldRow(
      error: true,
      children: [
        ..._leading(context, prefixIcon, color: error),
        Icon(Icons.error_outline, color: error, size: AppIconSize.action),
        const SizedBox(width: AppMetrics.p8),
        Text(text, style: _textStyle(context, error)),
      ],
    );
  }
}
