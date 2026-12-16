import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_list_selection.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'app_list_row.dart';

/// Theme Selector untuk Settings page dan drawer.
///
/// The row itself is the shared [AppListRow] authority: one glyph, one
/// padding, one title/subtitle style. [trailing] is the only surface
/// difference — the drawer is a destination index and shows no chevron.
class ThemeSelectorTile extends ConsumerWidget {
  final AppListRowTrailing trailing;

  const ThemeSelectorTile({
    super.key,
    this.trailing = AppListRowTrailing.chevron,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final themeState = ref.watch(themeControllerProvider);
    final l10n = AppLocalizations.of(context)!;
    final currentTheme = themeState.themeMode;

    return AppListRow(
      icon: currentTheme.icon,
      title: l10n.theme,
      subtitle: _getThemeDisplayName(currentTheme, l10n),
      trailing: trailing,
      onTap: () => showThemeSelectionSheet(context, ref),
    );
  }

  String _getThemeDisplayName(ThemeMode themeMode, AppLocalizations l10n) {
    switch (themeMode) {
      case ThemeMode.light:
        return l10n.lightTheme;
      case ThemeMode.dark:
        return l10n.darkTheme;
      case ThemeMode.system:
        return l10n.themeSystem;
    }
  }
}

/// Canonical theme picker sheet — single authority.
///
/// Replaces the copy-pasted sheet that lived in `welcome_screen.dart`
/// (deleted): one bottom sheet, scheme-driven, no brightness branches.
void showThemeSelectionSheet(BuildContext context, WidgetRef ref) {
  final l10n = AppLocalizations.of(context)!;
  final currentTheme = ref.read(themeControllerProvider).themeMode;

  String name(ThemeMode mode) {
    switch (mode) {
      case ThemeMode.light:
        return l10n.lightTheme;
      case ThemeMode.dark:
        return l10n.darkTheme;
      case ThemeMode.system:
        return l10n.themeSystem;
    }
  }

  // Canonical selection builder: surface, shape, handle, scroll and safe area
  // all come from the foundation — no bespoke sheet.
  AppBottomSheetListSelection.showListSelection<ThemeMode>(
    context: context,
    title: l10n.theme,
    selectedValue: currentTheme,
    items: ThemeMode.values
        .map(
          (themeMode) => ListSelectionItem<ThemeMode>(
            title: name(themeMode),
            subtitle: themeMode == ThemeMode.system
                ? l10n.themeFollowSystemHint
                : null,
            icon: themeMode.icon,
            value: themeMode,
          ),
        )
        .toList(),
  ).then((themeMode) {
    if (themeMode == null || themeMode == currentTheme || !context.mounted) {
      return;
    }
    ref.read(themeControllerProvider.notifier).setThemeMode(themeMode);
    AppSnackBar.showSuccess(
      context,
      l10n.themeChangedTo(name(themeMode)),
      duration: const Duration(seconds: 2),
    );
  });
}
