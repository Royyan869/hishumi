import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Terms of Service Screen
/// Displays the terms of service for HiShumi platform
///
/// Size: < 200 lines (per GUIDELINES)
class TermsOfServiceScreen extends StatelessWidget {
  const TermsOfServiceScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    return Scaffold(
      appBar: AppBarCustom(title: l10n.termsTitle),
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
                l10n.termsAcceptanceTitle,
                l10n.termsAcceptanceBody,
              ),
              _buildSection(
                context,
                l10n.termsLicenseTitle,
                l10n.termsLicenseBody,
              ),
              _buildSection(
                context,
                l10n.termsAccountTitle,
                l10n.termsAccountBody,
              ),
              _buildSection(context, l10n.termsPostTitle, l10n.termsPostBody),
              _buildSection(
                context,
                l10n.termsProhibitedTitle,
                l10n.termsProhibitedBody,
              ),
              _buildSection(
                context,
                l10n.termsTransactionsTitle,
                l10n.termsTransactionsBody,
              ),
              _buildSection(
                context,
                l10n.termsPaymentTitle,
                l10n.termsPaymentBody,
              ),
              _buildSection(
                context,
                l10n.termsSellerObligationsTitle,
                l10n.termsSellerObligationsBody,
              ),
              _buildSection(
                context,
                l10n.termsBuyerObligationsTitle,
                l10n.termsBuyerObligationsBody,
              ),
              _buildSection(
                context,
                l10n.termsIntellectualPropertyTitle,
                l10n.termsIntellectualPropertyBody,
              ),
              _buildSection(
                context,
                l10n.termsLiabilityTitle,
                l10n.termsLiabilityBody,
              ),
              _buildSection(
                context,
                l10n.termsChangesTitle,
                l10n.termsChangesBody,
              ),
              _buildSection(
                context,
                l10n.termsTerminationTitle,
                l10n.termsTerminationBody,
              ),
              _buildSection(
                context,
                l10n.termsGoverningLawTitle,
                l10n.termsGoverningLawBody,
              ),
              _buildSection(
                context,
                l10n.termsContactTitle,
                l10n.termsContactBody,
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
          context.l10n.termsTitle,
          style: context.typeRoles.titleProminent.copyWith(
            fontWeight: FontWeight.bold,
          ),
        ),
        const SizedBox(height: 8),
        Text(
          context.l10n.termsLastUpdated,
          style: Theme.of(context).textTheme.bodyLarge?.copyWith(
            color: Theme.of(
              context,
            ).textTheme.bodyMedium?.color?.withValues(alpha: 0.6),
          ),
        ),
        const SizedBox(height: 16),
        Text(
          context.l10n.termsIntro,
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
            context.l10n.termsFooterTitle,
            style: Theme.of(
              context,
            ).textTheme.bodyLarge?.copyWith(fontWeight: FontWeight.bold),
          ),
          const SizedBox(height: 8),
          Text(
            context.l10n.termsFooterBody,
            style: Theme.of(context).textTheme.bodyLarge?.copyWith(height: 1.5),
          ),
        ],
      ),
    );
  }
}
