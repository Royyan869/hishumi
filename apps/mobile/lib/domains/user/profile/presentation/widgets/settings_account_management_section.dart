import 'package:flutter/material.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/shared.dart';

class SettingsAccountManagementSection extends StatelessWidget {
  final VoidCallback onSignOut;

  const SettingsAccountManagementSection({super.key, required this.onSignOut});

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final scheme = Theme.of(context).colorScheme;

    return Column(
      children: [
        AppSectionHeader(
          icon: Icons.manage_accounts,
          title: l10n.accountManagement,
        ),
        AppListRow(
          icon: Icons.logout_outlined,
          title: l10n.signOut,
          subtitle: l10n.signOutAccount,
          color: scheme.primary,
          onTap: onSignOut,
        ),
        const SizedBox(height: 32),
      ],
    );
  }
}
