import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/auth_failure.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/utils/auth_failure_labels.dart';

/// Account Management Screen — the dedicated home for destructive account
/// actions (SECURITY 1 separation).
///
/// Moved verbatim out of [SecurityScreen]: `/settings/security` stays a hub
/// (password + doors) and never hosts these flows anymore. Dialogs,
/// reason validation, non-dismissible progress, error handling,
/// mounted/context.mounted guards, and the sign-out / re-authentication
/// branches are preserved exactly.
class AccountManagementScreen extends ConsumerStatefulWidget {
  const AccountManagementScreen({super.key});

  @override
  ConsumerState<AccountManagementScreen> createState() =>
      _AccountManagementScreenState();
}

class _AccountManagementScreenState
    extends ConsumerState<AccountManagementScreen> {
  @override
  Widget build(BuildContext context) {
    final authState = ref.watch(authControllerProvider);

    return Scaffold(
      appBar: AppBarCustom(
        title: AppLocalizations.of(context)!.accountManagement,
      ),
      body: authState is AuthStateAuthenticated
          ? _buildPost(context)
          : Center(
              child: Text(AppLocalizations.of(context)!.pleaseLoginToManage),
            ),
    );
  }

  Widget _buildPost(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final scheme = Theme.of(context).colorScheme;

    return SafeArea(
      child: ListView(
        padding: const EdgeInsets.all(AppMetrics.p24),
        children: [
          _buildSectionHeader(l10n.accountManagement),
          const SizedBox(height: 16),
          Container(
            padding: const EdgeInsets.all(AppMetrics.p24),
            decoration: BoxDecoration(
              color: scheme.surface,
              borderRadius: BorderRadius.circular(AppShape.r16),
              border: Border.all(color: scheme.outlineVariant),
            ),
            child: Column(
              children: [
                // Deactivate Account
                AppListRow(
                  icon: Icons.person_off_outlined,
                  iconColor: context.statusColors.warning,
                  title: l10n.deactivateAccount,
                  onTap: () => _showDeactivateAccountDialog(context),
                ),

                const Divider(height: 1),

                // Delete Account
                AppListRow(
                  icon: Icons.delete_forever_outlined,
                  iconColor: context.statusColors.error,
                  title: l10n.deleteAccount,
                  onTap: () => _showDeleteAccountDialog(context),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildSectionHeader(String title) {
    return Text(
      title,
      style: context.typeRoles.titleSection.copyWith(
        fontWeight: FontWeight.bold,
        color: Theme.of(context).colorScheme.onSurface,
      ),
    );
  }

  Future<void> _showDeactivateAccountDialog(BuildContext context) async {
    final l10n = AppLocalizations.of(context)!;
    final notesController = TextEditingController();
    String selectedReason = '';

    try {
      await AppDialog.showForm<void>(
        context: context,
        builder: (dialogContext) => StatefulBuilder(
          builder: (formContext, setState) => AppDialog.form(
            title: l10n.deactivateAccountTitle,
            body: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(
                  l10n.deactivateAccountDescription,
                  style: formContext.typeRoles.bodyDense,
                ),
                const SizedBox(height: 16),
                Text(
                  l10n.reasonForDeactivation,
                  style: const TextStyle(fontWeight: FontWeight.w500),
                ),
                const SizedBox(height: 8),
                Container(
                  decoration: BoxDecoration(
                    border: Border.all(
                      color: Theme.of(formContext).colorScheme.outlineVariant,
                    ),
                    borderRadius: BorderRadius.circular(AppShape.r8),
                  ),
                  child: DropdownButtonHideUnderline(
                    child: DropdownButton<String>(
                      value: selectedReason.isEmpty ? null : selectedReason,
                      hint: Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: AppMetrics.p12,
                        ),
                        child: Text(l10n.selectReason),
                      ),
                      isExpanded: true,
                      items: [
                        DropdownMenuItem(
                          value: 'privacy_concern',
                          child: Text(l10n.privacyConcerns),
                        ),
                        DropdownMenuItem(
                          value: 'not_using',
                          child: Text(l10n.notUsingApp),
                        ),
                        DropdownMenuItem(
                          value: 'technical_issues',
                          child: Text(l10n.technicalIssues),
                        ),
                        DropdownMenuItem(
                          value: 'security_concern',
                          child: Text(l10n.securityConcerns),
                        ),
                        DropdownMenuItem(
                          value: 'temporary_break',
                          child: Text(l10n.takingBreak),
                        ),
                        DropdownMenuItem(
                          value: 'other',
                          child: Text(l10n.other),
                        ),
                      ],
                      onChanged: (value) =>
                          setState(() => selectedReason = value ?? ''),
                    ),
                  ),
                ),
                const SizedBox(height: 12),
                AppTextField(
                  controller: notesController,
                  labelText: l10n.additionalNotesOptional,
                  hintText: l10n.pleaseTellUsMore,
                  maxLines: 3,
                  maxLength: 200,
                ),
              ],
            ),
            actions: OverflowBar(
              alignment: MainAxisAlignment.end,
              overflowAlignment: OverflowBarAlignment.end,
              spacing: AppMetrics.p8,
              children: [
                TextButton(
                  onPressed: () => Navigator.of(dialogContext).pop(),
                  child: Text(l10n.cancel),
                ),
                TextButton(
                  onPressed: selectedReason.isEmpty
                      ? null
                      : () async {
                          final reason = selectedReason;
                          final notes = notesController.text;
                          Navigator.of(dialogContext).pop();
                          await _performAccountDeactivation(
                            context,
                            reason,
                            notes,
                          );
                        },
                  child: Text(
                    l10n.deactivate,
                    style: TextStyle(
                      color: selectedReason.isEmpty
                          ? formContext.colorScheme.onSurfaceVariant
                          : formContext.statusColors.warning,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      );
    } finally {
      notesController.dispose();
    }
  }

  Future<void> _performAccountDeactivation(
    BuildContext context,
    String reason,
    String notes,
  ) async {
    final l10n = AppLocalizations.of(context)!;
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      ref.read(navigationHandlerProvider).navigateToSignIn();
      return;
    }

    final loading = AppDialog.loading(context: context);

    try {
      final authController = ref.read(authControllerProvider.notifier);
      final combinedReason = notes.isNotEmpty ? '$reason - $notes' : reason;

      final success = await authController.deactivateAccount(
        userId: authState.user.id,
        reason: combinedReason,
      );

      loading.close();
      if (mounted && context.mounted) {
        if (success) {
          if (!context.mounted) return;
          AppSnackBar.showSuccess(context, l10n.accountDeactivatedSuccessfully);
        } else {
          final currentState = ref.read(authControllerProvider);
          if (currentState is AuthStateError) {
            if (!context.mounted) return;
            AppSnackBar.showError(
              context,
              authFailureMessage(context.l10n, currentState.failure),
            );
          } else {
            if (!context.mounted) return;
            AppSnackBar.showError(context, l10n.failedToDeactivateAccount);
          }
        }
      }
    } catch (e) {
      debugPrint('account.deactivate failed: $e');
      loading.close();
      if (mounted && context.mounted) {
        AppSnackBar.showError(context, l10n.failedToDeactivateAccount);
      }
    }
  }

  Future<void> _showDeleteAccountDialog(BuildContext context) async {
    final l10n = AppLocalizations.of(context)!;
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.deleteAccount,
      message: l10n.deleteAccountConfirm,
      confirmLabel: l10n.delete,
      cancelLabel: l10n.cancel,
      intent: AppDialogIntent.destructive,
    );
    if (!confirmed || !context.mounted) return;
    await _performAccountDeletion(context);
  }

  Future<void> _performAccountDeletion(BuildContext context) async {
    final loading = AppDialog.loading(context: context);

    late final AuthFailure? failure;
    try {
      failure = await ref.read(authControllerProvider.notifier).deleteAccount();
    } finally {
      loading.close();
    }

    if (!context.mounted) return;

    if (failure == null) return; // success — signOut already called

    // Re-authentication required: the canonical flow is the sign-in route, not
    // a transient toast. Any other failure is shown with safe, non-technical
    // copy (never the raw backend error).
    if (failure == AuthFailure.requiresRecentLogin) {
      ref.read(navigationHandlerProvider).navigateToSignIn();
      return;
    }
    AppSnackBar.showError(context, authFailureMessage(context.l10n, failure));
  }
}
