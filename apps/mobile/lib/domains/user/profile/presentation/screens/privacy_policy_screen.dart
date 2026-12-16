import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Privacy Policy Screen
/// Displays the privacy policy for HiShumi platform
///
/// Size: < 200 lines (per GUIDELINES)
class PrivacyPolicyScreen extends StatelessWidget {
  const PrivacyPolicyScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    return Scaffold(
      appBar: AppBarCustom(title: l10n.privacyTitle),
      body: SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(AppMetrics.p16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              _buildHeader(context),
              const SizedBox(height: 24),
              _buildSection(
                context,
                l10n.privacyCollectTitle,
                l10n.privacyCollectBody,
              ),
              _buildSection(context, l10n.privacyUseTitle, l10n.privacyUseBody),
              _buildSection(
                context,
                l10n.privacySharingTitle,
                l10n.privacySharingBody,
              ),
              _buildSection(
                context,
                l10n.privacySecurityTitle,
                l10n.privacySecurityBody,
              ),
              _buildSection(
                context,
                l10n.privacyRetentionTitle,
                l10n.privacyRetentionBody,
              ),
              _buildSection(
                context,
                l10n.privacyRightsTitle,
                l10n.privacyRightsBody,
              ),
              _buildSection(
                context,
                l10n.privacyCookiesTitle,
                l10n.privacyCookiesBody,
              ),
              _buildSection(
                context,
                l10n.privacyThirdPartyTitle,
                l10n.privacyThirdPartyBody,
              ),
              _buildSection(
                context,
                l10n.privacyChildrenTitle,
                l10n.privacyChildrenBody,
              ),
              _buildSection(
                context,
                l10n.privacyTransfersTitle,
                l10n.privacyTransfersBody,
              ),
              _buildSection(
                context,
                l10n.privacyChangesTitle,
                l10n.privacyChangesBody,
              ),
              _buildSection(
                context,
                l10n.privacyContactTitle,
                l10n.privacyContactBody,
              ),
              const SizedBox(height: 16),
              _buildFooter(context),
              const SizedBox(height: 32),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildHeader(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          context.l10n.privacyTitle,
          style: context.typeRoles.titleProminent.copyWith(
            fontWeight: FontWeight.bold,
          ),
        ),
        const SizedBox(height: 8),
        Text(
          context.l10n.privacyLastUpdated,
          style: Theme.of(context).textTheme.bodyLarge?.copyWith(
            color: Theme.of(
              context,
            ).textTheme.bodyMedium?.color?.withValues(alpha: 0.6),
          ),
        ),
        const SizedBox(height: 16),
        Text(
          context.l10n.privacyIntro,
          style: Theme.of(context).textTheme.bodyLarge,
        ),
      ],
    );
  }

  Widget _buildSection(BuildContext context, String title, String content) {
    return Padding(
      padding: const EdgeInsets.only(bottom: AppMetrics.p24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: context.typeRoles.titleCompact.copyWith(
              fontWeight: FontWeight.bold,
            ),
          ),
          const SizedBox(height: 8),
          Text(
            content,
            style: Theme.of(context).textTheme.bodyLarge?.copyWith(height: 1.5),
          ),
        ],
      ),
    );
  }

  Widget _buildFooter(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.privacyFooterTitle,
            style: Theme.of(
              context,
            ).textTheme.bodyLarge?.copyWith(fontWeight: FontWeight.bold),
          ),
          const SizedBox(height: 8),
          Text(
            context.l10n.privacyFooterBody,
            style: Theme.of(context).textTheme.bodyLarge?.copyWith(height: 1.5),
          ),
        ],
      ),
    );
  }
}
