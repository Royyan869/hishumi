import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';

/// The one composition for a seller payment that is still being confirmed.
///
/// The polling, timers, payment state and success navigation stay in each
/// consumer. This helper owns only the shared surface: title, progress body,
/// close action and non-dismissible barrier.
Future<void> showSellerPendingPaymentDialog({
  required BuildContext context,
  required Widget content,
}) {
  return AppDialog.info(
    context: context,
    title: context.l10n.sellerPendingPaymentTitle,
    content: content,
    closeLabel: context.l10n.close,
    barrierDismissible: false,
  );
}

/// Shared presentation for the pending-payment message and progress bar.
class SellerPendingPaymentDialogBody extends StatelessWidget {
  const SellerPendingPaymentDialogBody({
    super.key,
    required this.timedOut,
    this.notice,
  });

  final bool timedOut;
  final String? notice;

  @override
  Widget build(BuildContext context) {
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const LinearProgressIndicator(),
        const SizedBox(height: 16),
        Text(
          timedOut
              ? context.l10n.sellerPendingPaymentTimedOut
              : (notice ?? context.l10n.sellerPendingPaymentBody),
        ),
      ],
    );
  }
}
