import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/shared.dart';

class SettingsSupportSection extends ConsumerWidget {
  final Function(String) onNavigate;

  const SettingsSupportSection({super.key, required this.onNavigate});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = AppLocalizations.of(context)!;

    return Column(
      children: [
        AppSectionHeader(icon: Icons.support_agent, title: l10n.supportLegal),
        AppListRow(
          icon: Icons.help_outline,
          title: l10n.helpSupportTitle,
          subtitle: l10n.getHelpContactSupport,
          onTap: () => onNavigate('helpSupport'),
        ),
        // PHASE 2 HARDENING: Add "My Tickets" entry point
        AppListRow(
          icon: Icons.confirmation_number_outlined,
          title: l10n.settingsMyTicketsTitle,
          subtitle: l10n.settingsMyTicketsSubtitle,
          onTap: () => _handleMyTicketsTap(context, ref),
        ),
        AppListRow(
          icon: Icons.description_outlined,
          title: l10n.termsOfService,
          subtitle: l10n.readTermsConditions,
          onTap: () => onNavigate('termsOfService'),
        ),
        AppListRow(
          icon: Icons.privacy_tip_outlined,
          title: l10n.privacyPolicy,
          subtitle: l10n.learnDataProtection,
          onTap: () => onNavigate('privacyPolicy'),
        ),
        AppListRow(
          icon: Icons.info_outline,
          title: l10n.aboutHiShumi,
          subtitle: l10n.appVersionInformation,
          onTap: () => onNavigate('about'),
        ),
      ],
    );
  }

  // PHASE 2 HARDENING: Handle "My Tickets" tap
  void _handleMyTicketsTap(BuildContext context, WidgetRef ref) {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      ref.read(navigationHandlerProvider).navigateToSignIn();
      return;
    }

    // Open the support ticket list directly so "My Tickets" stays on the
    // support surface instead of dropping into generic chat.
    context.push(RoutePaths.supportTickets);
  }
}
