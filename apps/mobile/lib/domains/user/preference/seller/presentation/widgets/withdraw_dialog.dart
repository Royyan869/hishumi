/// Withdraw Dialog
///
/// Dialog for requesting a withdrawal.
/// Checks the global user KYC status before allowing withdrawal.
library;

import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/providers/withdraw_notifier.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/utils/withdraw_error_labels.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/providers/withdraw_state.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';
import 'package:hishumi/shared/utils/money_input_formatter.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';
import 'package:hishumi/domains/user/identity/verification/verification.dart';

bool hasPayoutAuthority(UserVerificationState verificationState) =>
    verificationState.isVerified;

@visibleForTesting
bool hasBackendWithdrawalFee(double withdrawalFeeAmount) =>
    withdrawalFeeAmount > 0;

@visibleForTesting
double normalizeBackendWithdrawalFee(double withdrawalFeeAmount) =>
    hasBackendWithdrawalFee(withdrawalFeeAmount) ? withdrawalFeeAmount : 0;

class WithdrawDialog extends ConsumerStatefulWidget {
  final double availableBalance;
  final double withdrawalFeeAmount;

  const WithdrawDialog({
    super.key,
    required this.availableBalance,
    required this.withdrawalFeeAmount,
  });

  @override
  ConsumerState<WithdrawDialog> createState() => _WithdrawDialogState();
}

class _WithdrawDialogState extends ConsumerState<WithdrawDialog> {
  final TextEditingController _amountController = TextEditingController();
  final FocusNode _amountFocusNode = FocusNode();
  bool _isValid = false;
  String? _errorMessage;

  // Withdrawal limits (must match backend)
  static const double minWithdrawAmount = 10000;
  static const double maxWithdrawAmount = 50000000;

  @override
  void initState() {
    super.initState();
    // Pre-fill with the full available balance. The entered amount IS the
    // requested withdrawal amount debited from the balance (PASS_18H) — the
    // fee is deducted from it at settlement, not added on top, so no
    // reservation is needed here.
    final prefillAmount = math.max(widget.availableBalance, minWithdrawAmount);
    // Canonical money display: grouped while the parsed business value stays
    // a plain int.
    _amountController.text = MoneyInputFormatter.display(prefillAmount.round());
    _amountFocusNode.requestFocus();
    _amountController.addListener(_validateAmount);
    // The withdraw surface is a business decision point: never evaluate it
    // against an uninitialised verification state.
    Future.microtask(() {
      if (!mounted) return;
      ref.read(userVerificationNotifierProvider.notifier).ensureLoaded();
    });
  }

  @override
  void dispose() {
    _amountController.dispose();
    _amountFocusNode.dispose();
    super.dispose();
  }

  void _validateAmount() {
    final text = _amountController.text.trim();
    // Canonical money parse: the mask groups with '.' while typing, so the
    // dots here are display separators, never a fractional value — the parse
    // reads the digits (`1.000.000` → 1000000) and there is no double step.
    final amount = MoneyInputFormatter.parseAmount(text);
    // PASS_18H: the entered amount is the full requested withdrawal amount
    // and is debited from the balance as-is — the fee is deducted from it
    // at settlement, not added on top.
    final totalDebit = (amount ?? 0).toDouble();

    setState(() {
      if (text.isEmpty || amount == null) {
        _isValid = false;
        _errorMessage = null;
      } else if (amount < minWithdrawAmount) {
        _isValid = false;
        _errorMessage = context.l10n.sellerWithdrawMinimumError(
          formatGroupedAmount(minWithdrawAmount.round()),
        );
      } else if (totalDebit > widget.availableBalance) {
        _isValid = false;
        _errorMessage = context.l10n.sellerWithdrawExceedsBalance;
      } else if (amount > maxWithdrawAmount) {
        _isValid = false;
        _errorMessage = context.l10n.sellerWithdrawMaximumError(
          formatGroupedAmount(maxWithdrawAmount.round()),
        );
      } else {
        _isValid = true;
        _errorMessage = null;
      }
    });
  }

  Future<void> _handleWithdraw() async {
    if (!_isValid) return;

    final amount = MoneyInputFormatter.parseAmount(_amountController.text) ?? 0;

    // Close dialog on success
    final success = await ref
        .read(withdrawNotifierProvider.notifier)
        .requestWithdraw(amount.toDouble());

    if (success && mounted) {
      Navigator.of(context).pop(true); // Return true to indicate success
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final withdrawState = ref.watch(withdrawNotifierProvider);
    final verificationState = ref.watch(userVerificationNotifierProvider);
    final enteredAmount =
        MoneyInputFormatter.parseAmount(_amountController.text)?.toDouble() ??
        0.0;
    final withdrawalFeeAmount = normalizeBackendWithdrawalFee(
      widget.withdrawalFeeAmount,
    );
    final showWithdrawalFee = hasBackendWithdrawalFee(withdrawalFeeAmount);
    // PASS_18H money model: requested amount is debited in full; the fee is
    // deducted FROM it (never added on top) to produce the net payout.
    final totalDebitAmount = enteredAmount;
    final netReceivedAmount = math.max(
      enteredAmount - withdrawalFeeAmount,
      0.0,
    );

    // Verification approval is required for payout authority.
    if (!hasPayoutAuthority(verificationState)) {
      return _buildVerificationRequiredDialog(context, verificationState);
    }

    return AlertDialog(
      // MINIMUM DIALOG LAW: at large text scale a long title plus the action
      // bar can exceed the dialog height, so title + content share one scroll
      // area and only the actions stay pinned (same contract as the
      // verification dialog below).
      scrollable: true,
      title: Row(
        children: [
          Icon(Icons.account_balance_wallet, color: scheme.primary),
          const SizedBox(width: 12),
          // MINIMUM DIALOG LAW: bound the label so the title wraps inside
          // the dialog instead of running past its right edge.
          Expanded(child: Text(context.l10n.sellerWithdrawDialogTitle)),
        ],
      ),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            // Available Balance
            Container(
              padding: const EdgeInsets.all(AppMetrics.p12),
              decoration: BoxDecoration(
                color: scheme.surfaceContainer,
                borderRadius: BorderRadius.circular(AppShape.r8),
              ),
              child: Row(
                children: [
                  // MINIMUM DIALOG LAW: both dynamic ends are bounded
                  // (CommerceDetailLabelValue pattern) so label + amount
                  // never overflow the dialog at any width or text scale.
                  Expanded(
                    flex: 4,
                    child: Text(
                      context.l10n.sellerWithdrawAvailableLabel,
                      style: context.typeRoles.bodyDense.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    flex: 6,
                    child: Text(
                      AppFormatters.formatCurrency(widget.availableBalance),
                      textAlign: TextAlign.end,
                      style: context.typeRoles.titleCompact.copyWith(
                        fontWeight: FontWeight.bold,
                        color: scheme.primary,
                      ),
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 20),

            // Amount Input
            Text(
              context.l10n.sellerWithdrawAmountTitle,
              style: context.typeRoles.bodyDense.copyWith(
                fontWeight: FontWeight.w500,
                color: scheme.onSurface,
              ),
            ),
            const SizedBox(height: 8),
            AppTextField(
              controller: _amountController,
              focusNode: _amountFocusNode,
              enabled: withdrawState is! WithdrawProcessing,
              inputFormatters: const [MoneyInputFormatter()],
              labelText: context.l10n.sellerWithdrawAmountLabel,
              prefixText: CurrencyUtils.prefix,
              errorText: _errorMessage,
              suffixIcon: _amountController.text.isNotEmpty
                  ? IconButton(
                      icon: Icon(
                        Icons.clear,
                        semanticLabel: context.l10n.sellerClearAmountSemantic,
                      ),
                      onPressed: () {
                        _amountController.clear();
                      },
                    )
                  : null,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: false,
              ),
            ),
            const SizedBox(height: 12),

            // Fee breakdown
            Container(
              padding: const EdgeInsets.all(AppMetrics.p12),
              decoration: BoxDecoration(
                color: scheme.surfaceContainer,
                borderRadius: BorderRadius.circular(AppShape.r8),
                border: Border.all(color: scheme.outlineVariant, width: 1),
              ),
              child: Column(
                children: [
                  _buildSummaryRow(
                    context.l10n.sellerWithdrawSummaryAmount,
                    AppFormatters.formatCurrency(enteredAmount),
                  ),
                  if (showWithdrawalFee) ...[
                    const SizedBox(height: 8),
                    _buildSummaryRow(
                      context.l10n.sellerWithdrawSummaryFee,
                      AppFormatters.formatCurrency(withdrawalFeeAmount),
                    ),
                    const SizedBox(height: 8),
                    _buildSummaryRow(
                      context.l10n.sellerWithdrawSummaryNet,
                      AppFormatters.formatCurrency(netReceivedAmount),
                    ),
                  ],
                  const SizedBox(height: 8),
                  _buildSummaryRow(
                    context.l10n.sellerWithdrawSummaryDebit,
                    AppFormatters.formatCurrency(totalDebitAmount),
                  ),
                ],
              ),
            ),

            const SizedBox(height: 10),

            if (showWithdrawalFee)
              Text(
                context.l10n.sellerWithdrawFeeNotice(
                  AppFormatters.formatCurrency(withdrawalFeeAmount),
                ),
                style: context.typeRoles.labelMicro.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),

            // Quick Amount Buttons
            Wrap(spacing: 8, children: _buildQuickAmountButtons()),

            const SizedBox(height: 16),

            // Payout Processing Disclosure (TRUTHFUL)
            Container(
              padding: const EdgeInsets.all(AppMetrics.p12),
              decoration: BoxDecoration(
                color: scheme.surfaceContainer,
                borderRadius: BorderRadius.circular(AppShape.r8),
                border: Border.all(color: scheme.outlineVariant, width: 1),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Icon(
                        Icons.info_outline,
                        size: AppIconSize.inlineGlyph,
                        color: scheme.onSurfaceVariant,
                      ),
                      const SizedBox(width: 8),
                      // MINIMUM DIALOG LAW: bound the label so it wraps.
                      Expanded(
                        child: Text(
                          context.l10n.sellerPayoutInfoTitle,
                          style: context.typeRoles.bodyDense.copyWith(
                            fontWeight: FontWeight.w500,
                            color: scheme.onSurface,
                          ),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  Text(
                    context.l10n.sellerPayoutInfoBody,
                    style: context.typeRoles.labelMicro.copyWith(
                      color: scheme.onSurfaceVariant,
                      height: 1.4,
                    ),
                  ),
                ],
              ),
            ),

            const SizedBox(height: 12),

            // Minimum Withdrawal Info
            Container(
              padding: const EdgeInsets.all(AppMetrics.p12),
              decoration: BoxDecoration(
                color: scheme.primary.withValues(alpha: 0.1),
                borderRadius: BorderRadius.circular(AppShape.r8),
              ),
              child: Row(
                children: [
                  Icon(
                    Icons.info_outline,
                    size: AppIconSize.inlineGlyph,
                    color: scheme.primary,
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      context.l10n.sellerWithdrawMinimumInfo(
                        formatGroupedAmount(minWithdrawAmount.round()),
                      ),
                      style: context.typeRoles.labelMicro.copyWith(
                        color: scheme.primary,
                      ),
                    ),
                  ),
                ],
              ),
            ),

            // Processing indicator
            if (withdrawState is WithdrawProcessing) ...[
              const SizedBox(height: 16),
              Row(
                children: [
                  const SizedBox(
                    width: 16,
                    height: 16,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  ),
                  const SizedBox(width: 12),
                  Text(context.l10n.sellerWithdrawProcessing),
                ],
              ),
            ],

            // Success message (TRUTHFUL - indicates manual processing)
            if (withdrawState is WithdrawSuccess) ...[
              const SizedBox(height: 16),
              Container(
                padding: const EdgeInsets.all(AppMetrics.p12),
                decoration: BoxDecoration(
                  color: context.statusColors.success.withValues(alpha: 0.1),
                  borderRadius: BorderRadius.circular(AppShape.r8),
                ),
                child: Row(
                  children: [
                    Icon(
                      Icons.check_circle,
                      color: context.statusColors.success,
                      size: AppIconSize.action,
                    ),
                    SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        context.l10n.sellerWithdrawSuccess,
                        style: context.typeRoles.bodyDense.copyWith(
                          color: context.statusColors.success,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ],

            // Error message
            if (withdrawState case WithdrawError error) ...[
              const SizedBox(height: 16),
              Container(
                padding: const EdgeInsets.all(AppMetrics.p12),
                decoration: BoxDecoration(
                  color: context.statusColors.error.withValues(alpha: 0.1),
                  borderRadius: BorderRadius.circular(AppShape.r8),
                ),
                child: Row(
                  children: [
                    Icon(
                      Icons.error_outline,
                      color: context.statusColors.error,
                      size: AppIconSize.action,
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        withdrawErrorMessage(context.l10n, error),
                        style: context.typeRoles.bodyDense.copyWith(
                          color: context.statusColors.error,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: withdrawState is WithdrawProcessing
              ? null
              : () {
                  ref.read(withdrawNotifierProvider.notifier).reset();
                  Navigator.of(context).pop();
                },
          child: Text(context.l10n.cancel),
        ),
        ElevatedButton(
          onPressed: withdrawState is WithdrawProcessing || !_isValid
              ? null
              : _handleWithdraw,
          child: withdrawState is WithdrawProcessing
              ? SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(
                    strokeWidth: 2,
                    color: scheme.onPrimary,
                  ),
                )
              : Text(context.l10n.sellerWithdrawSubmit),
        ),
      ],
    );
  }

  Widget _buildSummaryRow(String label, String value) {
    final scheme = Theme.of(context).colorScheme;
    return Row(
      children: [
        // MINIMUM DIALOG LAW: both dynamic ends are bounded
        // (CommerceDetailLabelValue pattern) so label + amount never
        // overflow the dialog at any width or text scale.
        Expanded(
          flex: 4,
          child: Text(
            label,
            style: context.typeRoles.bodyDense.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
        ),
        const SizedBox(width: 8),
        Expanded(
          flex: 6,
          child: Text(
            value,
            textAlign: TextAlign.end,
            style: context.typeRoles.bodyDense.copyWith(
              fontWeight: FontWeight.w600,
              color: scheme.onSurface,
            ),
          ),
        ),
      ],
    );
  }

  List<Widget> _buildQuickAmountButtons() {
    final availableBalance = widget.availableBalance;
    List<double> amounts = [];

    // Add common percentages
    if (availableBalance >= minWithdrawAmount) {
      if (availableBalance * 0.25 >= minWithdrawAmount) {
        amounts.add(availableBalance * 0.25);
      }
      if (availableBalance * 0.5 >= minWithdrawAmount) {
        amounts.add(availableBalance * 0.5);
      }
      if (availableBalance * 0.75 >= minWithdrawAmount) {
        amounts.add(availableBalance * 0.75);
      }
      amounts.add(availableBalance); // 100%
    }

    return amounts.map((amount) {
      return OutlinedButton(
        onPressed: () {
          _amountController.text = MoneyInputFormatter.display(amount.round());
        },
        style: OutlinedButton.styleFrom(
          padding: const EdgeInsets.symmetric(
            horizontal: AppMetrics.p12,
            vertical: AppMetrics.p8,
          ),
          minimumSize: Size.zero,
          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
        ),
        child: Text(
          amount == availableBalance
              ? context.l10n.sellerWithdrawAllAmount
              : '${(amount / availableBalance * 100).toInt()}%',
          style: Theme.of(context).textTheme.labelLarge,
        ),
      );
    }).toList();
  }

  Widget _buildVerificationRequiredDialog(
    BuildContext context,
    UserVerificationState verificationState,
  ) {
    // Unknown/loading is not a business-negative state. Never claim the
    // seller needs verification while the authoritative status is in flight.
    if (verificationState.fetchState == UserVerificationFetchState.unknown ||
        verificationState.isLoading) {
      return _buildVerificationCheckDialog(context);
    }

    // A failed request is not "not submitted". Keep the dialog neutral and
    // offer an explicit retry.
    if (verificationState.isFailure || verificationState.status == null) {
      return _buildVerificationErrorDialog(context);
    }

    final scheme = Theme.of(context).colorScheme;
    final status = verificationState.status!;
    final isRejected = status == UserVerificationStatus.rejected;

    final l10n = context.l10n;
    final title = switch (status) {
      UserVerificationStatus.approved => l10n.verificationTitleApproved,
      UserVerificationStatus.notSubmitted => l10n.verificationTitleRequired,
      UserVerificationStatus.pendingReview => l10n.verificationTitlePending,
      UserVerificationStatus.needsResubmission =>
        l10n.verificationTitleResubmit,
      UserVerificationStatus.rejected => l10n.verificationTitleRejected,
      UserVerificationStatus.suspended => l10n.verificationTitleSuspended,
      UserVerificationStatus.revoked => l10n.verificationTitleRevoked,
      UserVerificationStatus.underInvestigation =>
        l10n.verificationTitleInvestigation,
    };

    final titleIcon = switch (status) {
      UserVerificationStatus.rejected => Icons.warning,
      UserVerificationStatus.suspended => Icons.block,
      UserVerificationStatus.revoked => Icons.gpp_bad,
      UserVerificationStatus.underInvestigation => Icons.policy,
      UserVerificationStatus.pendingReview => Icons.pending,
      UserVerificationStatus.needsResubmission => Icons.edit_document,
      UserVerificationStatus.approved => Icons.verified,
      UserVerificationStatus.notSubmitted => Icons.verified_user,
    };

    final titleColor = switch (status) {
      UserVerificationStatus.rejected ||
      UserVerificationStatus.suspended ||
      UserVerificationStatus.revoked => context.statusColors.error,
      UserVerificationStatus.pendingReview ||
      UserVerificationStatus.needsResubmission ||
      UserVerificationStatus.underInvestigation => context.statusColors.warning,
      UserVerificationStatus.approved ||
      UserVerificationStatus.notSubmitted => scheme.primary,
    };

    final message = switch (status) {
      UserVerificationStatus.approved => l10n.verificationMessageApproved,
      UserVerificationStatus.notSubmitted => l10n.verificationMessageRequired,
      UserVerificationStatus.pendingReview => l10n.verificationMessagePending,
      UserVerificationStatus.needsResubmission =>
        l10n.verificationMessageResubmit,
      UserVerificationStatus.rejected => l10n.verificationMessageRejected,
      UserVerificationStatus.suspended => l10n.verificationMessageSuspended,
      UserVerificationStatus.revoked => l10n.verificationMessageRevoked,
      UserVerificationStatus.underInvestigation =>
        l10n.verificationMessageInvestigation,
    };

    final notice = switch (status) {
      UserVerificationStatus.approved => l10n.verificationNoticeApproved,
      UserVerificationStatus.notSubmitted => l10n.verificationNoticeRequired,
      UserVerificationStatus.pendingReview => l10n.verificationNoticePending,
      UserVerificationStatus.needsResubmission =>
        l10n.verificationNoticeResubmit,
      UserVerificationStatus.rejected => l10n.verificationNoticeRejected,
      UserVerificationStatus.suspended => l10n.verificationNoticeContactSupport,
      UserVerificationStatus.revoked => l10n.verificationNoticeContactSupport,
      UserVerificationStatus.underInvestigation =>
        l10n.verificationNoticeInvestigation,
    };

    final actionLabel = switch (status) {
      UserVerificationStatus.notSubmitted ||
      UserVerificationStatus.rejected => l10n.verificationActionVerify,
      UserVerificationStatus.needsResubmission =>
        l10n.verificationActionResubmit,
      UserVerificationStatus.pendingReview => l10n.verificationActionViewStatus,
      UserVerificationStatus.approved ||
      UserVerificationStatus.suspended ||
      UserVerificationStatus.revoked ||
      UserVerificationStatus.underInvestigation => null,
    };

    return AlertDialog(
      // MINIMUM DIALOG LAW: bounded height + internal scroll (the same
      // shell contract AppDialog uses) so the title and actions never
      // overflow or cover each other on short viewports or large text
      // scale; actions stay pinned.
      scrollable: true,
      title: Row(
        children: [
          Icon(titleIcon, color: titleColor),
          const SizedBox(width: 12),
          // MINIMUM DIALOG LAW: bound the label so the title wraps inside
          // the dialog instead of running past its right edge.
          Expanded(child: Text(title)),
        ],
      ),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(message),
          const SizedBox(height: 16),
          Container(
            padding: const EdgeInsets.all(AppMetrics.p12),
            decoration: BoxDecoration(
              color: titleColor.withValues(alpha: 0.1),
              borderRadius: BorderRadius.circular(AppShape.r8),
            ),
            child: Row(
              children: [
                Icon(titleIcon, color: titleColor, size: AppIconSize.action),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    notice,
                    style: context.typeRoles.labelMicro.copyWith(
                      color: isRejected ? context.statusColors.error : null,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(context.l10n.verificationLater),
        ),
        // Suspended / revoked / underInvestigation: user cannot self-serve.
        if (actionLabel != null)
          ElevatedButton(
            onPressed: () {
              Navigator.of(context).pop();
              context.push(RoutePaths.userVerification);
            },
            child: Text(actionLabel),
          ),
      ],
    );
  }

  Widget _buildVerificationCheckDialog(BuildContext context) {
    return AlertDialog(
      scrollable: true,
      title: Row(
        children: [
          Icon(
            Icons.hourglass_top,
            color: Theme.of(context).colorScheme.primary,
          ),
          const SizedBox(width: 12),
          Expanded(child: Text(context.l10n.verificationCheckingTitle)),
        ],
      ),
      content: Row(
        children: [
          const SizedBox(
            width: 20,
            height: 20,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
          const SizedBox(width: 12),
          Expanded(child: Text(context.l10n.verificationCheckingBody)),
        ],
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(context.l10n.close),
        ),
      ],
    );
  }

  Widget _buildVerificationErrorDialog(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return AlertDialog(
      scrollable: true,
      title: Row(
        children: [
          Icon(Icons.cloud_off, color: scheme.error),
          const SizedBox(width: 12),
          Expanded(child: Text(context.l10n.verificationCheckFailedTitle)),
        ],
      ),
      content: Text(context.l10n.verificationCheckFailedBody),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(context.l10n.close),
        ),
        ElevatedButton(
          onPressed: () {
            ref.read(userVerificationNotifierProvider.notifier).retry();
          },
          child: Text(context.l10n.retryAction),
        ),
      ],
    );
  }
}

/// Show withdraw dialog
///
/// Returns true if withdrawal was successful
Future<bool> showWithdrawDialog(
  BuildContext context,
  double availableBalance, {
  required double withdrawalFeeAmount,
}) {
  return showDialog<bool>(
    context: context,
    builder: (context) => WithdrawDialog(
      availableBalance: availableBalance,
      withdrawalFeeAmount: withdrawalFeeAmount,
    ),
  ).then((value) => value ?? false);
}
