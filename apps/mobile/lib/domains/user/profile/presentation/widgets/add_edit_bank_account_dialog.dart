import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/domains/user/profile/domain/entities/bank_account_entity.dart';
import 'package:hishumi/domains/user/profile/domain/repositories/i_bank_account_repository.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/bank_account_provider.dart'
    show bankAccountRepositoryProvider;
import 'package:hishumi/domains/user/profile/presentation/utils/bank_account_error_labels.dart';

/// Add/Edit Bank Account Dialog
/// Modal dialog for adding or editing bank account
class AddEditBankAccountDialog extends ConsumerStatefulWidget {
  final BankAccountEntity? account;
  final String userId;

  const AddEditBankAccountDialog({
    super.key,
    this.account,
    required this.userId,
  });

  /// Show the canonical form dialog. Route semantics belong to `AppDialog`.
  static Future<bool?> show(
    BuildContext context, {
    required String userId,
    BankAccountEntity? account,
  }) {
    return AppDialog.showForm<bool>(
      context: context,
      builder: (_) =>
          AddEditBankAccountDialog(userId: userId, account: account),
    );
  }

  @override
  ConsumerState<AddEditBankAccountDialog> createState() =>
      _AddEditBankAccountDialogState();
}

class _AddEditBankAccountDialogState
    extends ConsumerState<AddEditBankAccountDialog> {
  final _formKey = GlobalKey<FormState>();
  final _accountNumberController = TextEditingController();
  final _accountHolderController = TextEditingController();

  String? _selectedBankCode;
  String? _selectedBankName;
  bool _isLoading = false;

  // List of Indonesian banks (simplified - can be moved to constants or fetched from API)
  final List<BankInfo> _indonesianBanks = const [
    BankInfo(code: 'BCA', name: 'Bank Central Asia (BCA)', icon: '🏦'),
    BankInfo(code: 'MANDIRI', name: 'Bank Mandiri', icon: '🏦'),
    BankInfo(code: 'BRI', name: 'Bank Rakyat Indonesia (BRI)', icon: '🏦'),
    BankInfo(code: 'BNI', name: 'Bank Negara Indonesia (BNI)', icon: '🏦'),
    BankInfo(code: 'CIMB', name: 'CIMB Niaga', icon: '🏦'),
    BankInfo(code: 'PERMATA', name: 'Bank Permata', icon: '🏦'),
    BankInfo(code: 'DANAMON', name: 'Bank Danamon', icon: '🏦'),
    BankInfo(code: 'BTN', name: 'Bank Tabungan Negara (BTN)', icon: '🏦'),
    BankInfo(code: 'MEGA', name: 'Bank Mega', icon: '🏦'),
    BankInfo(code: 'PANIN', name: 'Bank Panin', icon: '🏦'),
    BankInfo(code: 'OCBC', name: 'OCBC NISP', icon: '🏦'),
    BankInfo(code: 'BSI', name: 'Bank Syariah Indonesia (BSI)', icon: '🏦'),
    BankInfo(code: 'MUAMALAT', name: 'Bank Muamalat', icon: '🏦'),
    BankInfo(code: 'GOPAY', name: 'GoPay', icon: '💳'),
    BankInfo(code: 'OVO', name: 'OVO', icon: '💳'),
    BankInfo(code: 'DANA', name: 'DANA', icon: '💳'),
  ];

  @override
  void initState() {
    super.initState();
    if (widget.account != null) {
      // Edit mode - populate fields
      _accountNumberController.text = widget.account!.accountNumber;
      _accountHolderController.text = widget.account!.accountHolderName;
      _selectedBankCode = widget.account!.bankCode;
      _selectedBankName = widget.account!.bankName;
    }
  }

  @override
  void dispose() {
    _accountNumberController.dispose();
    _accountHolderController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final isEdit = widget.account != null;
    final scheme = Theme.of(context).colorScheme;

    return AppDialog.form(
      title: isEdit ? l10n.bankEditTitle : l10n.bankAdd,
      leading: Container(
        padding: const EdgeInsets.all(AppMetrics.p8),
        decoration: BoxDecoration(
          color: scheme.primary.withValues(alpha: 0.1),
          borderRadius: BorderRadius.circular(AppShape.r8),
        ),
        child: Icon(
          Icons.account_balance,
          color: scheme.primary,
          size: AppIconSize.header,
        ),
      ),
      // STATE + CONTENT belong to this consumer; the shell, surface tone,
      // width, header, scroll region and action placement belong to
      // `AppDialog.form`.
      body: Form(
        key: _formKey,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            // Bank selection
            _buildBankDropdown(context),
            const SizedBox(height: AppMetrics.p16),

            // Account Number
            AppTextField(
              controller: _accountNumberController,
              labelText: l10n.accountNumber,
              isRequired: true,
              hintText: l10n.bankAccountNumberHint,
              prefixIcon: Icons.numbers,
              keyboardType: TextInputType.number,
              inputFormatters: [
                FilteringTextInputFormatter.digitsOnly,
                LengthLimitingTextInputFormatter(20),
              ],
              validator: (value) {
                if (value == null || value.isEmpty) {
                  return l10n.bankAccountNumberRequired;
                }
                if (value.length < 8) {
                  return l10n.bankAccountNumberMin;
                }
                return null;
              },
            ),
            const SizedBox(height: AppMetrics.p16),

            // Account Holder Name
            AppTextField(
              controller: _accountHolderController,
              labelText: l10n.bankAccountHolderLabel,
              isRequired: true,
              hintText: l10n.bankAccountHolderHint,
              prefixIcon: Icons.person_outline,
              textCapitalization: TextCapitalization.words,
              validator: (value) {
                if (value == null || value.isEmpty) {
                  return l10n.bankAccountHolderRequired;
                }
                if (value.length < 3) {
                  return l10n.bankAccountHolderMin;
                }
                return null;
              },
            ),
            const SizedBox(height: AppMetrics.p8),
          ],
        ),
      ),
      actions: Row(
        children: [
          Expanded(
            child: OutlinedButton(
              onPressed: () => Navigator.pop(context),
              child: Text(l10n.cancel),
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: ElevatedButton(
              onPressed: _isLoading ? null : _handleSubmit,
              child: _isLoading
                  ? SizedBox(
                      height: 20,
                      width: 20,
                      child: CircularProgressIndicator(
                        strokeWidth: 2,
                        valueColor: AlwaysStoppedAnimation(scheme.onPrimary),
                      ),
                    )
                  : Text(isEdit ? l10n.bankUpdateAction : l10n.bankAddConfirm),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildBankDropdown(BuildContext context) {
    final l10n = context.l10n;
    return AppDropdownField<String>(
      value: _selectedBankCode,
      labelText: l10n.bankLabel,
      isRequired: true,
      hintText: l10n.bankSelectHint,
      items: _indonesianBanks.map((bank) {
        return DropdownMenuItem(
          value: bank.code,
          child: Row(
            children: [
              Text(bank.icon, style: context.typeRoles.titleSection),
              const SizedBox(width: AppMetrics.p12),
              Expanded(
                child: Text(
                  bank.name,
                  style: Theme.of(context).textTheme.bodyLarge?.copyWith(
                    color: Theme.of(context).colorScheme.onSurface,
                  ),
                ),
              ),
            ],
          ),
        );
      }).toList(),
      onChanged: (value) {
        setState(() {
          _selectedBankCode = value;
          _selectedBankName = _indonesianBanks
              .firstWhere((bank) => bank.code == value)
              .name;
        });
      },
      validator: (value) {
        if (value == null || value.isEmpty) {
          return l10n.bankRequired;
        }
        return null;
      },
    );
  }

  Future<void> _handleSubmit() async {
    if (!_formKey.currentState!.validate()) return;

    final l10n = context.l10n;
    setState(() => _isLoading = true);

    final repository = ref.read(bankAccountRepositoryProvider);
    final now = DateTime.now();

    // Backend has no update endpoint for bank accounts — add-only.
    // The entity holds only fields the backend accepts: no userId/branch/alias.
    final bankAccount = BankAccountEntity(
      id: widget.account?.id ?? '',
      bankName: _selectedBankName!,
      bankCode: _selectedBankCode!,
      accountNumber: _accountNumberController.text.trim(),
      accountHolderName: _accountHolderController.text.trim(),
      isDefault: widget.account?.isDefault ?? false,
      status: BankAccountStatus.active,
      createdAt: widget.account?.createdAt ?? now,
      updatedAt: now,
    );

    // No backend update route exists — always use addBankAccount.
    final result = await repository.addBankAccount(bankAccount);

    if (!mounted) {
      setState(() => _isLoading = false);
      return;
    }

    if (result.isSuccess) {
      Navigator.pop(context, true);
      AppSnackBar.showSuccess(
        context,
        widget.account == null
            ? l10n.bankAddedSuccess
            : l10n.bankUpdatedSuccess,
      );
    } else {
      final failure =
          bankAccountFailureFromCode(result.errorCode) ??
          BankAccountFailure.saveFailed;
      AppSnackBar.showError(context, bankAccountFailureMessage(l10n, failure));
    }

    setState(() => _isLoading = false);
  }
}
