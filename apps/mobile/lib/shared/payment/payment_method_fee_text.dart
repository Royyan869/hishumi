import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

import '../utils/app_formatters.dart';

/// Canonical fee presentation for ONE payment-method option.
///
/// The backend is the sole fee authority: [amount] is the fee it already
/// calculated for this method. This widget NEVER computes a fee, a rate, or a
/// total.
///
/// [percentageLabel] is an OPTIONAL, backend-authored secondary line from the
/// canonical `fee_disclosure.label` contract. It already reflects the method's
/// fee type, percentage/flat parts, clamps, and fee base. A missing/empty label
/// means the wire did not provide a trustworthy disclosure: render the nominal
/// fee only. Never derive this string by dividing the fee by the total.
class PaymentMethodFeeText extends StatelessWidget {
  /// Backend-calculated fee amount in Rupiah.
  final int amount;

  /// Optional authoritative percentage disclosure, e.g.
  /// "0,4% dari subtotal yang memenuhi ketentuan fee". Null means the rate or
  /// its basis is not known — the nominal amount stays the only claim.
  final String? percentageLabel;

  const PaymentMethodFeeText({
    super.key,
    required this.amount,
    this.percentageLabel,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final bool hasFee = amount > 0;
    final String? secondary = hasFee ? percentageLabel : null;
    final bool hasSecondary = secondary != null && secondary.trim().isNotEmpty;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          hasFee
              ? context.l10n.paymentFeeService(
                  AppFormatters.formatCurrencyInt(amount),
                )
              : context.l10n.paymentFeeNone,
          style: context.typeRoles.bodyDense.copyWith(color: scheme.onSurface),
          softWrap: true,
        ),
        if (hasSecondary) ...[
          const SizedBox(height: AppMetrics.p4),
          Text(
            secondary,
            style: context.typeRoles.labelMicro.copyWith(
              color: scheme.onSurfaceVariant,
            ),
            softWrap: true,
          ),
        ],
      ],
    );
  }
}
