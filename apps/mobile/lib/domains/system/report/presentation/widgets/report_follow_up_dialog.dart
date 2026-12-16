import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';

/// Canonical post-report follow-up prompt.
///
/// Owns only the shared composition and confirm/cancel result. The caller owns
/// the block side effect and the domain data needed to perform it.
Future<bool> showReportFollowUpDialog({
  required BuildContext context,
  required String displayName,
}) {
  return AppDialog.confirm(
    context: context,
    title: context.l10n.reportSubmittedTitle,
    message: context.l10n.reportFollowUpMessage(displayName),
    confirmLabel: context.l10n.reportBlockUser,
    cancelLabel: context.l10n.reportNoThanks,
  );
}
