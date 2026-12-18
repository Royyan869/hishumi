import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/domain/entities/bank_account_entity.dart';

class BankAccountCardWidget extends StatelessWidget {
  final BankAccountEntity account;
  final VoidCallback onDelete;
  final VoidCallback onSetPrimary;

  const BankAccountCardWidget({
    super.key,
    required this.account,
    required this.onDelete,
    required this.onSetPrimary,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      margin: const EdgeInsets.only(bottom: AppMetrics.p16),
      padding: const EdgeInsets.all(AppMetrics.p24),
      decoration: BoxDecoration(
        color: scheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r16),
        border: Border.all(
          color: account.isDefault
              ? scheme.primary.withValues(alpha: 0.3)
              : scheme.outlineVariant,
        ),
        gradient: account.isDefault
            ? LinearGradient(
                colors: [
                  scheme.primary.withValues(alpha: 0.05),
                  scheme.primary.withValues(alpha: 0.02),
                ],
              )
            : null,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Container(
                padding: const EdgeInsets.all(AppMetrics.p8),
                decoration: BoxDecoration(
                  color: scheme.primary.withValues(alpha: 0.1),
                  borderRadius: BorderRadius.circular(AppShape.r8),
                ),
                child: Icon(
                  Icons.account_balance,
                  color: scheme.primary,
                  size: AppIconSize.action,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      account.bankName,
                      style: context.typeRoles.titleCompact.copyWith(
                        color: scheme.onSurface,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      account.isDefault
                          ? context.l10n.bankPrimaryAccount
                          : account.bankCode,
                      style: context.typeRoles.labelMicro.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          _buildStatusBadge(context),
          const SizedBox(height: 16),
          _buildAccountDetails(context),
          const SizedBox(height: 16),
          _buildActionButtons(context),
        ],
      ),
    );
  }

  Widget _buildStatusBadge(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    late final Color badgeColor;
    late final String statusText;
    late final IconData icon;

    switch (account.status) {
      case BankAccountStatus.pendingReview:
        badgeColor = context.statusColors.warning;
        statusText = context.l10n.bankStatusPendingReview;
        icon = Icons.hourglass_top;
      case BankAccountStatus.approved:
        badgeColor = context.statusColors.success;
        statusText = context.l10n.bankStatusApproved;
        icon = Icons.check_circle_outline;
      case BankAccountStatus.rejected:
        badgeColor = context.statusColors.error;
        statusText = context.l10n.bankStatusRejected;
        icon = Icons.cancel_outlined;
      case BankAccountStatus.deleted:
        badgeColor = scheme.outline;
        statusText = context.l10n.bankDeleted;
        icon = Icons.remove_circle_outline;
    }

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p8,
        vertical: AppMetrics.p4,
      ),
      decoration: BoxDecoration(
        color: badgeColor,
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Row(
        children: [
          Icon(icon, size: AppIconSize.inlineGlyph, color: scheme.onPrimary),
          const SizedBox(width: 6),
          Expanded(
            child: Text(
              statusText,
              style: context.typeRoles.labelMicro.copyWith(
                color: scheme.onPrimary,
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildAccountDetails(BuildContext context) {
    return Column(
      children: [
        _buildDetailRow(
          context,
          context.l10n.bankAccountNumber,
          account.accountNumber,
        ),
        const SizedBox(height: 8),
        _buildDetailRow(
          context,
          context.l10n.bankAccountHolder,
          account.accountHolderName,
        ),
      ],
    );
  }

  Widget _buildDetailRow(BuildContext context, String label, String value) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SizedBox(
          width: AppPostSize.termLabel,
          child: Text(
            label,
            style: context.typeRoles.labelMicro.copyWith(
              color: context.colorScheme.onSurfaceVariant,
              fontWeight: FontWeight.w500,
            ),
          ),
        ),
        Text(': ', style: context.typeRoles.labelMicro),
        Expanded(
          child: Text(
            value,
            style: context.typeRoles.labelMicro.copyWith(
              color: context.colorScheme.onSurface,
              fontWeight: FontWeight.w500,
            ),
          ),
        ),
      ],
    );
  }

  Widget _buildActionButtons(BuildContext context) {
    return Column(
      children: [
        if (account.canSetPrimary) ...[
          SizedBox(
            width: double.infinity,
            child: OutlinedButton(
              onPressed: onSetPrimary,
              child: Text(context.l10n.bankSetPrimary),
            ),
          ),
          const SizedBox(height: 8),
        ],
        SizedBox(
          width: double.infinity,
          child: OutlinedButton(
            onPressed: onDelete,
            child: Text(context.l10n.bankDelete),
          ),
        ),
      ],
    );
  }
}
