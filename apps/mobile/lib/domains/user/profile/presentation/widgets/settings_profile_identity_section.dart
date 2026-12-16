import 'package:flutter/material.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/shared.dart';

/// Profile & Identity Section
/// Handles: Profile, Personal Info, Address
class SettingsProfileIdentitySection extends StatelessWidget {
  final Function(String) onNavigate;

  const SettingsProfileIdentitySection({super.key, required this.onNavigate});

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;

    return Column(
      children: [
        AppSectionHeader(
          icon: Icons.person_outline,
          title: l10n.settingsProfileIdentityTitle,
        ),
        AppListRow(
          icon: Icons.person_outline,
          title: l10n.editProfile,
          subtitle: l10n.settingsEditProfileSubtitle,
          onTap: () => onNavigate('editProfile'),
        ),
        AppListRow(
          icon: Icons.badge_outlined,
          title: l10n.settingsPersonalInfoTitle,
          subtitle: l10n.settingsPersonalInfoSubtitle,
          onTap: () => onNavigate('personalInformation'),
        ),
        // Global identity verification (KYC). Available to every user —
        // buyer or seller — because KYC is account identity, not seller status.
        AppListRow(
          key: const Key('settings-identity-verification-row'),
          icon: Icons.verified_user_outlined,
          title: l10n.settingsIdentityVerificationTitle,
          subtitle: l10n.settingsIdentityVerificationSubtitle,
          onTap: () => onNavigate('identityVerification'),
        ),
        AppListRow(
          icon: Icons.location_on_outlined,
          title: l10n.addressListTitle,
          subtitle: l10n.settingsAddressesSubtitle,
          onTap: () => onNavigate('address'),
        ),
      ],
    );
  }
}
