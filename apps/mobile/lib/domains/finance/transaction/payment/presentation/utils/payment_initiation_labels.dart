import 'package:hishumi/generated/app_localizations.dart';

import '../providers/payment_initiation_state.dart';

/// Presentation resolver for [PaymentInitiationFailure]. The notifier owns the
/// code; this is the single place that turns it into user-facing copy.
String paymentInitiationFailureMessage(
  AppLocalizations l10n,
  PaymentInitiationFailure failure, {
  String? serverMessage,
  int? cooldownSeconds,
}) {
  switch (failure) {
    case PaymentInitiationFailure.cooldown:
      return l10n.paymentInitiationCooldown(cooldownSeconds ?? 5);
    case PaymentInitiationFailure.orderIdRequired:
      return l10n.paymentInitiationOrderIdRequired;
    case PaymentInitiationFailure.paymentMethodRequired:
      return l10n.paymentInitiationPaymentMethodRequired;
    case PaymentInitiationFailure.paymentWindowClosed:
      return l10n.paymentInitiationWindowClosed;
    case PaymentInitiationFailure.invalidStatus:
      return l10n.paymentInitiationInvalidStatus;
    case PaymentInitiationFailure.referenceRequired:
      return l10n.paymentInitiationReferenceRequired;
    case PaymentInitiationFailure.transportFailure:
      return l10n.paymentInitiationTransportFailure;
    case PaymentInitiationFailure.unknown:
      final message = serverMessage?.trim() ?? '';
      return message.isNotEmpty ? message : l10n.paymentInitiationUnknown;
  }
}
