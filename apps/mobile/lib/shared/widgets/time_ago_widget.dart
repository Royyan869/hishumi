import 'package:flutter/material.dart';

import 'package:hishumi/shared/presentation/labels/relative_time_labels.dart';

/// Shared relative-time widget.
///
/// Rendering authority: `context.formatRelativeTime`, which resolves the
/// canonical [RelativeTime] bucket through the localization catalog. Styling
/// presets only — NOT a mandatory timestamp widget; callers choose presentation
/// per context.
class TimeAgoWidget extends StatelessWidget {
  final DateTime dateTime;
  final TextStyle? style;
  final Color? color;
  final double? fontSize;
  final FontWeight? fontWeight;

  /// Optional single-line bound for compact compositions.
  final int? maxLines;
  final TextOverflow? overflow;

  const TimeAgoWidget({
    super.key,
    required this.dateTime,
    this.style,
    this.color,
    this.fontSize,
    this.fontWeight,
    this.maxLines,
    this.overflow,
  });

  /// Compact time ago for inline content (12sp default).
  const TimeAgoWidget.instagram({
    super.key,
    required this.dateTime,
    this.style,
    this.color,
    this.fontSize = 12,
    this.fontWeight,
    this.maxLines,
    this.overflow,
  });

  /// Larger time ago for detail surfaces (13sp default).
  const TimeAgoWidget.facebook({
    super.key,
    required this.dateTime,
    this.style,
    this.color,
    this.fontSize = 13,
    this.fontWeight,
    this.maxLines,
    this.overflow,
  });

  /// Compact format untuk card headers.
  const TimeAgoWidget.compact({
    super.key,
    required this.dateTime,
    this.style,
    this.color,
    this.fontSize = 12,
    this.fontWeight = FontWeight.w400,
    this.maxLines,
    this.overflow,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    final defaultColor = color ?? scheme.onSurfaceVariant;

    final textStyle =
        style ??
        theme.textTheme.bodySmall?.copyWith(
          color: defaultColor,
          fontSize: fontSize,
          fontWeight: fontWeight,
        );

    return Text(
      context.formatRelativeTime(dateTime),
      style: textStyle,
      maxLines: maxLines,
      overflow: overflow,
    );
  }
}
