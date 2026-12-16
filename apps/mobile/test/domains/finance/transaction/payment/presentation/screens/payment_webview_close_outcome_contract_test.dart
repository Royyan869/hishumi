import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// Negative contract: NO payment surface may turn a WebView close/back into
/// success. Only backend-verified status may do that.
void main() {
  // Windows checkouts are CRLF (core.autocrlf=true); normalize before matching.
  String read(String path) =>
      File(path).readAsStringSync().replaceAll('\r\n', '\n');

  const orderDetail =
      'lib/domains/commerce/transaction/order/presentation/screens/'
      'order_detail/order_detail_handlers.dart';
  const paymentResult =
      'lib/domains/commerce/transaction/checkout/presentation/screens/'
      'payment_result_screen_impl.dart';
  const promotion =
      'lib/domains/commerce/pricing/promotion/presentation/screens/'
      'canonical_promotion_create_screen.dart';
  const promotionFundingSheet =
      'lib/domains/commerce/pricing/promotion/presentation/widgets/'
      'promotion_funding_payment_sheet.dart';
  const wizard =
      'lib/domains/user/preference/seller/presentation/screens/'
      'seller_upgrade_wizard_screen.dart';
  const renewal =
      'lib/domains/user/preference/seller/presentation/screens/'
      'seller_renewal_screen.dart';

  test(
    'order detail advances only on gatewayFinished, then verifies backend',
    () {
      final src = read(orderDetail);
      expect(src, contains('push<PaymentWebviewOutcome>'));
      expect(
        src,
        contains('outcome != PaymentWebviewOutcome.gatewayFinished'),
        reason: 'a dismissed/system-back WebView must stay on Order Detail',
      );
      // The next surface reconciles with the backend; it is not a success snackbar.
      final outcomeCheck = src.indexOf(
        'outcome != PaymentWebviewOutcome.gatewayFinished',
      );
      final resultPush = src.indexOf("context.push('/payment-result/");
      expect(resultPush, greaterThan(outcomeCheck));
    },
  );

  test(
    'promotion funding: the sheet owns the outcome, backend owns the verdict',
    () {
      // The WebView push moved out of the create screen into the canonical
      // funding sheet; the screen must never open the WebView on its own.
      final src = read(promotion);
      expect(
        src,
        isNot(contains('push<PaymentWebviewOutcome>')),
        reason: 'the create screen must go through the canonical funding sheet',
      );

      final sheet = read(promotionFundingSheet);
      expect(sheet, contains('push<PaymentWebviewOutcome>'));
      expect(
        sheet,
        contains('return outcome == PaymentWebviewOutcome.gatewayFinished;'),
        reason: 'a manual close must return false, never a funding claim',
      );
      expect(
        sheet,
        contains('MUST refresh the contract from the backend'),
        reason: 'the sheet reports the gateway finish only, never activation',
      );

      // Backend gate first: only a pending billing may open the sheet.
      final gateCall = src.indexOf(
        'final fundingResult = await repo.getFunding(',
      );
      final paidCall = src.indexOf(
        'final paid = await showPromotionFundingPaymentSheet(',
      );
      expect(gateCall, greaterThan(-1));
      expect(paidCall, greaterThan(-1));
      expect(
        gateCall,
        lessThan(paidCall),
        reason: 'the pending-billing gate must run before the payment sheet',
      );

      // The payment success copy is reachable only after the backend reports
      // the contract active — the WebView outcome alone never activates it.
      final activateCall = src.indexOf(
        'final activated = await _refreshUntilActive(',
      );
      final successCopy = src.indexOf(
        'AppSnackBar.showSuccess(context, l10n.promotionPaymentSuccess)',
      );
      expect(src, contains('if (paid) {'));
      expect(activateCall, greaterThan(paidCall));
      expect(successCopy, greaterThan(activateCall));
    },
  );

  test('seller flows never claim success from the WebView outcome', () {
    for (final path in [wizard, renewal]) {
      final src = read(path);
      expect(
        src,
        contains('push<PaymentWebviewOutcome>'),
        reason: '$path must receive the explicit non-success outcome',
      );
      expect(
        src.contains('completed == true') ||
            src.contains('outcome == PaymentWebviewOutcome.gatewayFinished'),
        isFalse,
        reason:
            '$path must not branch to success on the WebView result; its '
            'backend confirmation dialog owns the verdict',
      );
    }

    // The seller success copy lives behind the canonical confirmation flow.
    final renewalSrc = read(renewal);
    expect(renewalSrc, contains('confirmSellerRenewalPayment'));
    expect(renewalSrc, contains('_runCanonicalCheck'));
    expect(
      renewalSrc.indexOf('AppSnackBar.showSuccess'),
      greaterThan(renewalSrc.indexOf('Future<void> _handleRenewalSuccess')),
      reason: 'success copy is reachable only through the confirmed handler',
    );

    final wizardSrc = read(wizard);
    expect(wizardSrc, contains('_showPaymentPendingDialog'));
    expect(wizardSrc, contains('confirmSellerRegistrationPayment'));
  });

  test(
    'payment-result re-open ignores the outcome; reconciliation owns truth',
    () {
      final src = read(paymentResult);
      expect(src, contains('await context.push('));
      expect(
        src,
        isNot(contains('PaymentWebviewOutcome.gatewayFinished')),
        reason:
            'reopening from the result screen must not treat the return as a new '
            'success; the existing status checker remains the authority',
      );
      expect(src, contains('recheckOnResume'));
    },
  );

  test('no WebView caller shows success from a raw pop boolean', () {
    for (final path in [
      orderDetail,
      paymentResult,
      promotion,
      wizard,
      renewal,
    ]) {
      final src = read(path);
      expect(
        src.contains('push<bool>') || src.contains('completed == true'),
        isFalse,
        reason: '$path must use the explicit outcome, never a boolean success',
      );
    }
  });
}
