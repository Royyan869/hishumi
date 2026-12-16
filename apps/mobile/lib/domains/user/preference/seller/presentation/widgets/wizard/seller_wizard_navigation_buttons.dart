import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/widgets/bottom_action_bar.dart';

/// Navigation buttons for Seller Wizard — content only. Chrome (surface,
/// separator, Safe Area, keyboard inset, button height, disabled language) is
/// owned by [BottomActionBar].
class SellerWizardNavigationButtons extends StatelessWidget {
  final int currentStep;
  final int totalSteps;
  final bool isCurrentStepValid;
  final bool canSubmit;

  /// Overrides the canonical primary label (e.g. "Cek status pembayaran"
  /// while a payment awaits confirmation instead of "Bayar Sekarang").
  final String? primaryLabel;
  final VoidCallback onPrevious;
  final VoidCallback onNext;
  final VoidCallback onSubmit;

  const SellerWizardNavigationButtons({
    super.key,
    required this.currentStep,
    required this.totalSteps,
    required this.isCurrentStepValid,
    required this.canSubmit,
    this.primaryLabel,
    required this.onPrevious,
    required this.onNext,
    required this.onSubmit,
  });

  @override
  Widget build(BuildContext context) {
    final isLast = currentStep == totalSteps - 1;
    return BottomActionBar(
      secondary: currentStep > 0
          ? BottomBarAction(label: context.l10n.back, onPressed: onPrevious)
          : null,
      primary: BottomBarAction(
        label:
            primaryLabel ??
            (currentStep == 0
                ? context.l10n.sellerWizardContinueData
                : isLast
                ? context.l10n.sellerWizardPayNow
                : context.l10n.sellerWizardNext),
        onPressed: isLast
            ? (canSubmit ? onSubmit : null)
            : (isCurrentStepValid ? onNext : null),
      ),
    );
  }
}
