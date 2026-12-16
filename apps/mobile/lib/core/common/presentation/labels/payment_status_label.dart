import 'package:hishumi/core/common/types/payment_types.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation resolver for [PaymentStatus].
///
/// Payment status is domain vocabulary; it never stores language. Every
/// surface renders through this resolver so there is exactly one label
/// authority per status.
String paymentStatusLabel(AppLocalizations l10n, PaymentStatus status) {
  switch (status) {
    case PaymentStatus.pending:
      return l10n.paymentStatusPending;
    case PaymentStatus.processing:
      return l10n.paymentStatusProcessing;
    case PaymentStatus.paid:
      return l10n.paymentStatusPaid;
    case PaymentStatus.failed:
      return l10n.paymentStatusFailed;
    case PaymentStatus.expired:
      return l10n.paymentStatusExpired;
    case PaymentStatus.refunded:
      return l10n.paymentStatusRefunded;
  }
}
