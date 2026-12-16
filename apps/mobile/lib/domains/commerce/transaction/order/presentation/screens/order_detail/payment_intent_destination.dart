/// Payment intent destination — the ONE contract mapping from a successful
/// `POST /payments` response to the mobile surface that may present it.
library;

import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment_intent.dart';

/// Where a successful payment intent may be presented.
enum PaymentIntentDestination {
  /// A usable gateway redirect URL exists; present it in the internal WebView.
  webview,

  /// Backend says the payment is already final (`paid`) and no reusable URL is
  /// needed; the canonical payment-result surface shows the authoritative status.
  statusResult,

  /// No URL and no final-success status. The intent cannot be presented; the
  /// caller must explain the failure, not silently enter a polling screen.
  unavailable,
}

/// Backend `PaymentIntent.status` uses the canonical wire vocabulary:
/// `paid` (settlement/capture), `pending`, `failed`, `expired`, or `''`
/// (cancel/challenge — no verdict). Only `paid` may be treated as a final
/// success without a URL.
PaymentIntentDestination resolvePaymentIntentDestination(PaymentIntent intent) {
  final url = intent.paymentUrl?.trim() ?? '';
  if (url.isNotEmpty) return PaymentIntentDestination.webview;
  if (intent.status == 'paid') return PaymentIntentDestination.statusResult;
  return PaymentIntentDestination.unavailable;
}
