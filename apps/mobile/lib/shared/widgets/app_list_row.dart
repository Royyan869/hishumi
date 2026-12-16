import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';

/// THE list-row authority — one row shape for Settings and the drawer.
///
/// The row owns every pixel: leading icon size, title/subtitle role, trailing
/// glyph and size, and the row padding (Flutter's default horizontal 16, the
/// same gutter as the rest of the app). A caller may only declare INTENT:
///
/// - [AppListRowTrailing.chevron] — the row opens a destination;
/// - [AppListRowTrailing.none] — the row is a menu entry (drawer) or an action.
///
/// Callers must never hand this widget a `contentPadding` or a bespoke
/// trailing icon: the old per-section copies drifted (`p24` vs `p16`,
/// `chevron_right` vs `arrow_forward_ios`) even though the rows were meant to
/// be identical.
enum AppListRowTrailing { none, chevron }

class AppListRow extends StatelessWidget {
  final IconData icon;
  final String title;
  final String? subtitle;
  final VoidCallback onTap;
  final AppListRowTrailing trailing;

  /// Overrides icon and title colour together (e.g. `scheme.error` for a
  /// destructive action, `scheme.primary` for an accent action).
  final Color? color;

  /// Overrides the leading icon only, leaving the title on `onSurface`
  /// (account-management rows accent the destructive icon, not the label).
  final Color? iconColor;

  const AppListRow({
    super.key,
    required this.icon,
    required this.title,
    this.subtitle,
    required this.onTap,
    this.trailing = AppListRowTrailing.chevron,
    this.color,
    this.iconColor,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return ListTile(
      leading: Icon(
        icon,
        size: AppIconSize.header,
        color: iconColor ?? color ?? scheme.onSurfaceVariant,
      ),
      title: Text(
        title,
        style: context.typeRoles.titleCompact.copyWith(
          color: color ?? scheme.onSurface,
          fontWeight: FontWeight.w500,
        ),
      ),
      subtitle: subtitle == null
          ? null
          : Text(
              subtitle!,
              style: context.typeRoles.bodyDense.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
      trailing: trailing == AppListRowTrailing.chevron
          ? Icon(
              Icons.chevron_right,
              size: AppIconSize.header,
              color: scheme.onSurfaceVariant,
            )
          : null,
      onTap: onTap,
    );
  }
}
