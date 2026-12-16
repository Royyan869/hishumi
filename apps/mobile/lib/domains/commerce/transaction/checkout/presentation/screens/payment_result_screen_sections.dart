part of 'payment_result_screen_impl.dart';

/// Get appropriate message based on elapsed time
String _paymentResultGetElapsedTimeMessage(
  AppLocalizations l10n,
  PaymentResultState state,
) {
  final elapsed = state.elapsed;
  if (elapsed == null) return '';

  final seconds = elapsed.inSeconds;

  if (seconds > 30) {
    return l10n.paymentResultElapsedPaidInfo;
  } else if (seconds > 15) {
    return l10n.paymentResultElapsedVerifying;
  }
  return '';
}

/// Resolve the failed state's headline and reason from the classification the
/// notifier owns. The screen never invents a verdict.
({String title, String reason}) _paymentResultFailureCopy(
  AppLocalizations l10n,
  PaymentResultFailure? failure,
) {
  switch (failure) {
    case PaymentResultFailure.orderCancelled:
      return (
        title: l10n.paymentResultTitleOrderCancelled,
        reason: l10n.paymentResultReasonOrderCancelled,
      );
    case PaymentResultFailure.orderCancelledTimeout:
      return (
        title: l10n.paymentResultTitleOrderCancelled,
        reason: l10n.paymentResultReasonOrderCancelledTimeout,
      );
    case PaymentResultFailure.orderRefunded:
      return (
        title: l10n.paymentResultTitleRefunded,
        reason: l10n.paymentResultReasonRefunded,
      );
    case PaymentResultFailure.orderPartiallyRefunded:
      return (
        title: l10n.paymentResultTitleRefunded,
        reason: l10n.paymentResultReasonPartiallyRefunded,
      );
    case PaymentResultFailure.orderExpired:
      return (
        title: l10n.paymentResultTitleExpired,
        reason: l10n.paymentResultReasonExpired,
      );
    case PaymentResultFailure.orderInvalidStatus:
      return (
        title: l10n.paymentResultTitleNotSuccessful,
        reason: l10n.paymentResultReasonOrderInvalidStatus,
      );
    case PaymentResultFailure.paymentFailed:
      return (
        title: l10n.paymentResultTitlePaymentFailed,
        reason: l10n.paymentResultReasonPaymentFailed,
      );
    case PaymentResultFailure.paymentExpired:
      return (
        title: l10n.paymentResultTitleExpired,
        reason: l10n.paymentResultReasonExpired,
      );
    case PaymentResultFailure.paymentRefunded:
      return (
        title: l10n.paymentResultTitleRefunded,
        reason: l10n.paymentResultReasonRefunded,
      );
    case PaymentResultFailure.paymentInvalidStatus:
    case null:
      return (
        title: l10n.paymentResultTitleNotSuccessful,
        reason: l10n.paymentResultFailedDefault,
      );
  }
}

// =============================================================================
// NEXT STEPS SECTION (PHASE 2 HARDENING)
// =============================================================================
/// "Apa Selanjutnya?" section shown after successful payment
/// Provides buyers with clarity on what happens next in the order journey
class _NextStepsSection extends StatelessWidget {
  const _NextStepsSection();

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    return Container(
      padding: const EdgeInsets.all(core.AppMetrics.p24),
      decoration: BoxDecoration(
        color: colorScheme.surface,
        borderRadius: BorderRadius.circular(core.AppShape.r16),
        border: Border.all(color: colorScheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Section header
          Row(
            children: [
              Container(
                padding: const EdgeInsets.all(core.AppMetrics.p8),
                decoration: BoxDecoration(
                  color: context.statusColors.success.withValues(alpha: 0.1),
                  shape: BoxShape.circle,
                ),
                child: Icon(
                  Icons.info_outline,
                  color: context.statusColors.success,
                  size: AppIconSize.action,
                ),
              ),
              const SizedBox(width: 12),
              Text(
                context.l10n.paymentResultNextStepsTitle,
                style: context.typeRoles.titleSection.copyWith(
                  fontWeight: FontWeight.bold,
                  color: colorScheme.onSurface,
                ),
              ),
            ],
          ),
          const SizedBox(height: 16),

          // Next steps list
          _NextStepItem(
            icon: Icons.store_outlined,
            title: context.l10n.paymentResultNextStepPrepareTitle,
            description: context.l10n.paymentResultNextStepPrepareBody,
          ),
          const SizedBox(height: 12),
          _NextStepItem(
            icon: Icons.local_shipping_outlined,
            title: context.l10n.paymentResultNextStepShippingTitle,
            description: context.l10n.paymentResultNextStepShippingBody,
          ),
          const SizedBox(height: 12),
          _NextStepItem(
            icon: Icons.chat_bubble_outline,
            title: context.l10n.paymentResultNextStepTrackTitle,
            description: context.l10n.paymentResultNextStepTrackBody,
          ),
        ],
      ),
    );
  }
}

/// Single next step item
class _NextStepItem extends StatelessWidget {
  final IconData icon;
  final String title;
  final String description;

  const _NextStepItem({
    required this.icon,
    required this.title,
    required this.description,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Container(
          padding: const EdgeInsets.all(core.AppMetrics.p8),
          decoration: BoxDecoration(
            color: colorScheme.secondary.withValues(alpha: 0.1),
            shape: BoxShape.circle,
          ),
          child: Icon(
            icon,
            size: AppIconSize.inlineGlyph,
            color: colorScheme.secondary,
          ),
        ),
        const SizedBox(width: 12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: context.typeRoles.titleCompact.copyWith(
                  fontWeight: FontWeight.w600,
                  color: colorScheme.onSurface,
                ),
              ),
              const SizedBox(height: 2),
              Text(
                description,
                style: context.typeRoles.bodyDense.copyWith(
                  color: colorScheme.onSurfaceVariant,
                  height: 1.4,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
