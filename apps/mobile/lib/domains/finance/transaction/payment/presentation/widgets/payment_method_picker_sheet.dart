/// Payment Method Picker Sheet (PASS_18V)
///
/// Shows the canonical payment methods for a specific payment obligation, each
/// already carrying the backend-calculated fee. The buyer picks one; the
/// selected method_code is what gets sent to the payment-creation endpoint.
///
/// Backend is the sole fee authority — this widget only renders the number the
/// backend already computed. It never calculates a fee, rate, or total. The
/// per-row total is deliberately NOT shown: the transaction total belongs to
/// the surrounding summary/confirmation, not to every method option.
library;

import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/shared.dart';
import '../../domain/entities/payment.dart';

/// Payment method selection.
///
/// Presentation authority is the canonical selection family — this file owns
/// NO bottom-sheet renderer, no surface, no shape, no handle. The business
/// data (backend-computed fee) and the returned `methodCode` contract are
/// unchanged.
class PaymentMethodPickerSheet {
  PaymentMethodPickerSheet._();

  /// Opens the canonical payment-method selection sheet and returns the chosen
  /// `methodCode`, or null if the buyer dismissed it.
  static Future<String?> show(
    BuildContext context, {
    required List<PaymentMethodOption> methods,
    String? selectedMethodCode,
  }) {
    return AppBottomSheetListSelection.showListSelection<String>(
      context: context,
      title: context.l10n.paymentMethodPickerTitle,
      selectedValue: selectedMethodCode,
      items: [
        for (final m in methods)
          ListSelectionItem<String>(
            title: m.displayName,
            // The backend-authored fee_disclosure.label is the ONLY permitted
            // percentage/formula claim. It already reflects the method's fee
            // type, base, and clamps. A missing disclosure stays nominal-only.
            // Never derive a percentage by dividing this fee by the total.
            subtitleWidget: PaymentMethodFeeText(
              amount: m.buyerPaymentFeeAmount,
              percentageLabel: m.feeDisclosure?.label,
            ),
            leading: PaymentMethodIcon(
              visual: PaymentMethodVisuals.visual(m.methodCode),
            ),
            value: m.methodCode,
          ),
      ],
    );
  }
}
