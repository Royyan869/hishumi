import 'package:flutter/material.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/generated/app_localizations.dart';

class SettingsAppPreferencesSection extends StatelessWidget {
  final void Function(String route)? onNavigate;

  const SettingsAppPreferencesSection({super.key, this.onNavigate});

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;

    return Column(
      children: [
        AppSectionHeader(icon: Icons.tune, title: l10n.appPreferences),
        const ThemeSelectorTile(),
        const LanguageSelectorTile(),
        if (onNavigate != null)
          AppListRow(
            icon: Icons.notifications_outlined,
            title: l10n.settingsNotificationTitle,
            subtitle: l10n.settingsNotificationSubtitle,
            onTap: () => onNavigate!('notifications'),
          ),
      ],
    );
  }
}
