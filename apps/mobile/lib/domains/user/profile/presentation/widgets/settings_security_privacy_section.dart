import 'package:flutter/material.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/shared.dart';

/// Security & Privacy Section
/// Handles: Security, Privacy Settings, Blocked Users
///
/// Presence privacy is server-derived via `show_activity_status` – no local toggle.
class SettingsSecurityPrivacySection extends StatelessWidget {
  final Function(String) onNavigate;

  const SettingsSecurityPrivacySection({super.key, required this.onNavigate});

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;

    return Column(
      children: [
        AppSectionHeader(
          icon: Icons.security_outlined,
          title: l10n.settingsSecurityPrivacyTitle,
        ),
        AppListRow(
          icon: Icons.security_outlined,
          title: l10n.security,
          subtitle: l10n.settingsSecuritySubtitle,
          onTap: () => onNavigate('security'),
        ),
        AppListRow(
          icon: Icons.block,
          title: l10n.settingsBlockedUsersTitle,
          subtitle: l10n.settingsBlockedUsersSubtitle,
          onTap: () => onNavigate('blockedUsers'),
        ),
        AppListRow(
          icon: Icons.report_outlined,
          title: l10n.settingsMyReportsTitle,
          subtitle: l10n.settingsMyReportsSubtitle,
          onTap: () => onNavigate('myReports'),
        ),
        AppListRow(
          icon: Icons.delete_outline,
          title: l10n.postTrashTitle,
          subtitle: l10n.settingsPostTrashSubtitle,
          onTap: () => onNavigate('postTrash'),
        ),
      ],
    );
  }
}
