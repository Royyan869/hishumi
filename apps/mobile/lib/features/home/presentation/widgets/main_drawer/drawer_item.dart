import 'package:flutter/material.dart';
import 'package:hishumi/shared/widgets/app_list_row.dart';

/// Reusable drawer item — the same [AppListRow] authority as Settings.
///
/// A drawer is a destination index, not a drill-down list: it never shows a
/// trailing chevron. Destructive entries colour icon and title together.
class MainDrawerItem extends StatelessWidget {
  final IconData icon;
  final String title;
  final VoidCallback onTap;
  final bool isDestructive;

  const MainDrawerItem({
    super.key,
    required this.icon,
    required this.title,
    required this.onTap,
    this.isDestructive = false,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return AppListRow(
      icon: icon,
      title: title,
      trailing: AppListRowTrailing.none,
      color: isDestructive ? scheme.error : null,
      onTap: onTap,
    );
  }
}
