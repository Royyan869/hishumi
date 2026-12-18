import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/bank_account_card_widget.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/bank_account_empty_state_widget.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/add_bank_account_dialog.dart';
import 'package:hishumi/domains/user/profile/domain/entities/bank_account_entity.dart';
import 'package:hishumi/domains/user/profile/domain/repositories/i_bank_account_repository.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/bank_account_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/utils/bank_account_error_labels.dart';

/// Bank Account Management Screen untuk seller payment settings
///
/// Features:
/// - Bank account registration untuk seller payouts
/// - Multiple bank account support
/// - Account verification status
/// - Bank account validation
/// - Secure account information handling
/// - Integration dengan payment flow
class BankAccountScreen extends ConsumerStatefulWidget {
  const BankAccountScreen({super.key});

  @override
  ConsumerState<BankAccountScreen> createState() => _BankAccountScreenState();
}

class _BankAccountScreenState extends ConsumerState<BankAccountScreen> {
  @override
  void initState() {
    super.initState();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final scheme = Theme.of(context).colorScheme;
    final authState = ref.watch(authControllerProvider);

    // Get current user ID
    if (authState is! AuthStateAuthenticated) {
      return Scaffold(
        appBar: AppBarCustom(title: l10n.bankAccountsTitle),
        body: Center(child: Text(l10n.bankLoginRequired)),
      );
    }

    final userId = authState.user.id;

    // Watch bank accounts stream
    final bankAccountsAsync = ref.watch(bankAccountsStreamProvider(userId));

    return Scaffold(
      appBar: AppBarCustom(title: l10n.bankAccountsTitle),
      body: bankAccountsAsync.when(
        data: (result) {
          if (result.isError) {
            final failure =
                bankAccountFailureFromCode(result.errorCode) ??
                BankAccountFailure.loadFailed;
            return Center(
              child: Text(
                bankAccountFailureMessage(l10n, failure),
                style: TextStyle(color: scheme.onSurfaceVariant),
              ),
            );
          }

          final bankAccounts = result.data ?? [];
          return _buildPost(context, bankAccounts, userId);
        },
        loading: () => const Center(child: LoadingIndicator()),
        error: (error, stack) => Center(
          child: Text(
            l10n.bankLoadFailed,
            style: TextStyle(color: scheme.onSurfaceVariant),
          ),
        ),
      ),
    );
  }

  Widget _buildPost(
    BuildContext context,
    List<BankAccountEntity> bankAccounts,
    String userId,
  ) {
    return SafeArea(
      child: Column(
        children: [
          // Existing accounts list
          if (bankAccounts.isNotEmpty) ...[
            Expanded(
              child: ListView(
                padding: const EdgeInsets.all(AppMetrics.p24),
                children: [
                  _buildSectionHeader(context.l10n.bankSectionTitle),
                  const SizedBox(height: 16),
                  ...bankAccounts.map(
                    (account) => BankAccountCardWidget(
                      account: account,
                      onDelete: () => _deleteAccount(account),
                      onSetPrimary: () => _setPrimaryAccount(account, userId),
                    ),
                  ),
                  const SizedBox(height: 16),
                  _buildAddAccountButton(userId),
                ],
              ),
            ),
          ] else ...[
            // Empty state
            Expanded(
              child: Padding(
                padding: const EdgeInsets.all(AppMetrics.p24),
                child: BankAccountEmptyStateWidget(
                  onAddAccount: () => _showAddAccountDialog(userId),
                ),
              ),
            ),
          ],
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

  Widget _buildAddAccountButton(String userId) {
    return SizedBox(
      width: double.infinity,
      child: OutlinedButton(
        onPressed: () => _showAddAccountDialog(userId),
        child: Text(context.l10n.bankAddAnother),
      ),
    );
  }

  Future<void> _showAddAccountDialog(String userId) async {
    final added = await AddBankAccountDialog.show(context, userId: userId);
    if (added == true && mounted) {
      ref.invalidate(bankAccountsStreamProvider(userId));
    }
  }

  void _deleteAccount(BankAccountEntity account) async {
    final l10n = context.l10n;
    // Show confirmation dialog
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.bankDeleteTitle,
      message: l10n.bankDeleteMessage(account.bankName, account.accountNumber),
      confirmLabel: l10n.bankDelete,
      cancelLabel: l10n.cancel,
      intent: AppDialogIntent.destructive,
    );

    if (!confirmed || !mounted) return;

    // Perform delete
    final repository = ref.read(bankAccountRepositoryProvider);
    final result = await repository.deleteBankAccount(account.id);

    if (!mounted) return;

    if (result.isSuccess) {
      AppSnackBar.showSuccess(context, l10n.bankDeletedSuccess);
      final authState = ref.read(authControllerProvider);
      if (authState is AuthStateAuthenticated) {
        ref.invalidate(bankAccountsStreamProvider(authState.user.id));
      }
    } else {
      final failure =
          bankAccountFailureFromCode(result.errorCode) ??
          BankAccountFailure.deleteFailed;
      AppSnackBar.showError(context, bankAccountFailureMessage(l10n, failure));
    }
  }

  void _setPrimaryAccount(BankAccountEntity account, String userId) async {
    final l10n = context.l10n;
    if (account.isDefault) {
      AppSnackBar.showInfo(context, l10n.bankAlreadyPrimary);
      return;
    }

    final repository = ref.read(bankAccountRepositoryProvider);
    final result = await repository.setPrimaryBankAccount(account.id, userId);

    if (!mounted) return;

    if (result.isSuccess) {
      AppSnackBar.showSuccess(context, l10n.bankPrimaryUpdated);
      ref.invalidate(bankAccountsStreamProvider(userId));
    } else {
      final failure =
          bankAccountFailureFromCode(result.errorCode) ??
          BankAccountFailure.setPrimaryFailed;
      AppSnackBar.showError(context, bankAccountFailureMessage(l10n, failure));
    }
  }
}
