library;

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/promotion_contract_dto.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/providers/canonical_promotion_providers.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment.dart'
    show PaymentMethodOption;
import 'package:hishumi/domains/finance/transaction/payment/presentation/screens/payment_webview_screen.dart'
    show PaymentWebviewOutcome;
import 'package:hishumi/domains/finance/transaction/payment/presentation/widgets/payment_method_picker_sheet.dart';
import 'package:hishumi/shared/payment/payment_method_trigger.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/presentation/labels/api_failure_labels.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';

typedef _FundingPaymentStart = ({String paymentUrl, String paymentMethodCode});

/// Opens the canonical payment method picker for one funding billing obligation
/// and, when a payment is initiated, the canonical internal payment WebView.
///
/// Returns true only when the gateway finish redirect was reached. The caller
/// MUST refresh the contract from the backend before claiming activation.
Future<bool> showPromotionFundingPaymentSheet(
  BuildContext context,
  WidgetRef ref,
  PromotionFundingDto funding, {
  int? durationDays,
}) async {
  final billing = funding.billing;
  if (billing == null || billing.status != 'pending') {
    AppSnackBar.showWarning(context, context.l10n.promotionNoPendingPayment);
    return false;
  }
  final start = await AppBottomSheetBase.show<_FundingPaymentStart>(
    context: context,
    title: context.l10n.promotionPaymentTitle,
    content: _PromotionFundingPaymentSheet(
      funding: funding,
      durationDays: durationDays,
    ),
  );
  if (start == null || start.paymentUrl.isEmpty) return false;
  if (!context.mounted) return false;
  final outcome = await context.push<PaymentWebviewOutcome>(
    '/payment-webview?url=${Uri.encodeComponent(start.paymentUrl)}'
    '&paymentMethodCode=${Uri.encodeComponent(start.paymentMethodCode)}',
  );
  return outcome == PaymentWebviewOutcome.gatewayFinished;
}

class _PromotionFundingPaymentSheet extends ConsumerStatefulWidget {
  final PromotionFundingDto funding;
  final int? durationDays;

  const _PromotionFundingPaymentSheet({
    required this.funding,
    this.durationDays,
  });

  @override
  ConsumerState<_PromotionFundingPaymentSheet> createState() =>
      _PromotionFundingPaymentSheetState();
}

class _PromotionFundingPaymentSheetState
    extends ConsumerState<_PromotionFundingPaymentSheet> {
  PromotionFundingMethodDto? _selected;
  String? _error;

  /// [_funding] is the canonical source for this sheet's method list. It is
  /// seeded from the caller's snapshot and replaced when [_reloadFunding]
  /// re-reads the canonical source, so "retry" is a real re-fetch rather than
  /// a no-op on data that can never change.
  late PromotionFundingDto _funding;
  bool _paying = false;
  bool _loadingMethods = false;

  /// [_methodsError] is set ONLY when the canonical source could not be read.
  /// It is deliberately separate from an empty [_methods]: "the backend has no
  /// enabled payment methods" and "the request failed" are different truths,
  /// and collapsing them showed buyers a retryable error for a config state
  /// that retrying can never fix.
  String? _methodsError;

  List<PromotionFundingMethodDto> get _methods => _funding.methods;

  @override
  void initState() {
    super.initState();
    _funding = widget.funding;
  }

  Future<void> _reloadFunding() async {
    if (_loadingMethods) return;
    setState(() {
      _loadingMethods = true;
      _methodsError = null;
    });
    final result = await ref
        .read(promotionContractRepositoryProvider)
        .getFunding(_funding.contractId);
    if (!mounted) return;
    setState(() {
      _loadingMethods = false;
      final data = result.data;
      if (result.isError || data == null) {
        _methodsError =
            apiFailureMessage(context.l10n, result.error) ??
            result.error ??
            context.l10n.sellerWizardPaymentMethodsLoadFailed;
        return;
      }
      _funding = data;
      // A method that vanished from the refreshed list must not stay selected.
      final stillAvailable = _selected != null &&
          data.methods.any((m) => m.methodCode == _selected!.methodCode);
      if (!stillAvailable) _selected = null;
    });
  }

  Future<void> _pickMethod() async {
    if (_methods.isEmpty) return;
    final options = _methods
        .map(
          (m) => PaymentMethodOption(
            methodCode: m.methodCode,
            displayName: m.displayName,
            buyerPaymentFeeAmount: m.serviceFeeAmount,
            totalPayableAmount: m.grossAmount,
            feeDisclosure: m.feeDisclosure,
          ),
        )
        .toList();
    final code = await PaymentMethodPickerSheet.show(
      context,
      methods: options,
      selectedMethodCode: _selected?.methodCode,
    );
    if (!mounted || code == null) return;
    for (final m in _methods) {
      if (m.methodCode == code) {
        setState(() => _selected = m);
        return;
      }
    }
  }

  Future<void> _pay() async {
    final billing = _funding.billing;
    final code = _selected?.methodCode;
    if (_paying || billing == null || code == null) return;
    setState(() {
      _paying = true;
      _error = null;
    });
    final result = await ref
        .read(promotionContractRepositoryProvider)
        .initiateBillingPayment(billingId: billing.id, paymentMethodCode: code);
    if (!mounted) return;
    setState(() => _paying = false);
    final url = result.data?.paymentUrl ?? '';
    if (result.isError || url.isEmpty) {
      setState(() {
        _error =
            apiFailureMessage(context.l10n, result.error) ??
            result.error ??
            context.l10n.promotionPaymentProcessFailed;
      });
      return;
    }
    Navigator.of(context).pop((paymentUrl: url, paymentMethodCode: code));
  }

  @override
  Widget build(BuildContext context) {
    final funding = _funding;
    final selected = _selected;
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (widget.durationDays != null)
          _textRow(
            context.l10n.promotionDurationRow,
            context.l10n.promotionDurationDays(widget.durationDays!),
          ),
        _summaryRow(
          context.l10n.promotionTotalBudget,
          funding.creditAppliedRupiah + funding.amountDueRupiah,
        ),
        _summaryRow(
          context.l10n.promotionCreditApplied,
          funding.creditAppliedRupiah,
        ),
        _summaryRow(
          context.l10n.promotionAmountDue,
          funding.amountDueRupiah,
          bold: true,
        ),
        if (funding.fundingExpiresAt.isNotEmpty) ...[
          const SizedBox(height: 8),
          Text(
            context.l10n.promotionPaymentDeadline(
              context.formatters.formatDateTime(
                DateTime.parse(funding.fundingExpiresAt).toLocal(),
              ),
            ),
            style: context.typeRoles.labelMicro.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ],
        const SizedBox(height: 8),
        Text(
          context.l10n.promotionPaymentActiveNote,
          style: context.typeRoles.labelMicro.copyWith(
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 16),
        PaymentMethodTrigger(
          label: context.l10n.promotionPaymentMethodLabel,
          selectedMethodCode: selected?.methodCode,
          selectedMethodDisplayName: selected?.displayName,
          isLoading: _loadingMethods,
          hasMethods: _methods.isNotEmpty,
          // Empty and failed are DISTINCT: an empty catalog renders the
          // non-error "unavailable" state; only a failed read sets errorMessage.
          errorMessage: _methodsError,
          onTap: () => unawaited(_pickMethod()),
          onRetry: () => unawaited(_reloadFunding()),
        ),
        if (selected != null) ...[
          const SizedBox(height: 12),
          _summaryRow(
            context.l10n.promotionServiceFee,
            selected.serviceFeeAmount,
          ),
          _summaryRow(
            context.l10n.promotionTotalPayable,
            selected.grossAmount,
            bold: true,
          ),
        ],
        if (_error != null) ...[
          const SizedBox(height: 12),
          Text(
            _error!,
            style: context.typeRoles.bodyDense.copyWith(
              color: Theme.of(context).colorScheme.primary,
            ),
          ),
        ],
        const SizedBox(height: 20),
        SizedBox(
          width: double.infinity,
          child: ElevatedButton(
            onPressed: (_paying || selected == null) ? null : _pay,
            child: _paying
                ? const SizedBox(
                    height: 20,
                    width: 20,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : Text(
                    selected == null
                        ? context.l10n.promotionSelectPaymentMethod
                        : context.l10n.promotionPayNow,
                  ),
          ),
        ),
      ],
    );
  }

  Widget _textRow(String label, String value) {
    final style = context.typeRoles.bodyDense;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: AppMetrics.p4),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          Text(label, style: style),
          Text(value, style: style),
        ],
      ),
    );
  }

  Widget _summaryRow(String label, int amount, {bool bold = false}) {
    final style = context.typeRoles.bodyDense.copyWith(
      fontWeight: bold ? FontWeight.w700 : FontWeight.w400,
    );
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: AppMetrics.p4),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          Text(label, style: style),
          Text(AppFormatters.formatCurrencyInt(amount), style: style),
        ],
      ),
    );
  }
}
