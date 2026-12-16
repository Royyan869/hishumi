/// Order Detail Handlers
///
/// Implements order action handlers for the order detail screen.
/// Uses Riverpod providers for dependency injection - no ServiceLocator.
library;

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/commerce/transaction/order/order.dart';
import 'package:hishumi/domains/finance/transaction/payment/payment.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/screens/payment_webview_screen.dart'
    show PaymentWebviewOutcome;
import 'package:hishumi/domains/finance/transaction/payment/presentation/utils/payment_initiation_labels.dart';
import 'package:hishumi/domains/social/rating/rating.dart';
import 'package:hishumi/domains/user/preference/seller/seller_di.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'payment_intent_destination.dart';
// Payment URLs are presented exclusively inside HiShumi's internal WebView.

mixin OrderDetailHandlersMixin on ConsumerState<OrderDetailScreen> {
  /// Cancel order - for both buyer and seller
  ///
  /// [reason] is optional (owner canonical 3C-2): null/empty stores NULL on
  /// the backend — never a fabricated fallback. The mutation result is the only
  /// cancellation authority. Success feedback and refresh run ONLY after the
  /// backend accepted the cancellation; a rejected mutation keeps the failure
  /// snackbar.
  Future<void> handleCancelOrder(String orderId, String? reason) async {
    final core.Result<void> result;
    try {
      result = await ref
          .read(orderProvider.notifier)
          .cancelOrder(orderId, reason);
    } catch (e, stackTrace) {
      // The request may have reached the backend. Never claim the cancellation
      // failed; refresh so the screen can settle on the actual order state.
      debugPrint('order.cancel outcome unknown: $e\n$stackTrace');
      if (!mounted) return;
      _refreshOrderAfterCancelAttempt(orderId);
      AppSnackBar.showError(context, context.l10n.orderCancelStatusUnknown);
      return;
    }

    if (!mounted) return;

    if (result.isError) {
      // A rejection is a real failure, but the order may already have moved
      // (for example a retry after a lost response). Refresh before feedback.
      _refreshOrderAfterCancelAttempt(orderId);
      AppSnackBar.showError(context, context.l10n.orderCancelFailed);
      return;
    }

    _refreshOrderAfterCancelAttempt(orderId);
    try {
      AppSnackBar.showSuccess(context, context.l10n.orderCancelSuccess);
    } catch (e) {
      // Success feedback is presentation-only; the mutation already succeeded.
      debugPrint('order.cancel success feedback failed: $e');
    }
  }

  /// Refresh after a cancel attempt. Failures here are diagnostic only — the
  /// mutation outcome is never reclassified by a refresh problem.
  void _refreshOrderAfterCancelAttempt(String orderId) {
    if (!mounted) return;
    try {
      reconcileOrderStateFromWidget(ref, orderId: orderId);
    } catch (e) {
      debugPrint('order.cancel refresh failed: $e');
    }
  }

  /// Seller: Ship order with proof.
  ///
  /// The mutation result is the only shipment authority. Post-success UI work
  /// (refresh + success feedback) is isolated so an exception there can never
  /// turn a committed shipment into "Gagal mengirim pesanan".
  Future<void> handleShipOrder(
    String orderId,
    String sellerId,
    ShippingProofData proofData,
  ) async {
    final shippingReference = proofData.shippingReference;
    if (shippingReference.isEmpty) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.orderShipReferenceRequired);
      }
      return;
    }

    final core.Result<void> result;
    try {
      result = await ref
          .read(orderProvider.notifier)
          .shipOrder(
            orderId,
            shippingReference,
            referenceType: proofData.referenceType,
            note: proofData.note,
          );
    } catch (e, stackTrace) {
      // The request may have reached the backend. Never claim the shipment
      // failed; refresh so the screen can settle on the actual order state.
      debugPrint('order.ship outcome unknown: $e\n$stackTrace');
      if (!mounted) return;
      _refreshOrderAfterShipAttempt(orderId);
      AppSnackBar.showError(context, context.l10n.orderShipStatusUnknown);
      return;
    }

    if (!mounted) return;

    if (result.isError) {
      // A rejection is a real failure, but the order may already have moved
      // (for example a retry after a lost response). Refresh before feedback.
      _refreshOrderAfterShipAttempt(orderId);
      if (!_isProvenShipFailure(result.errorCode)) {
        // Transport failures, 5xx/unknown outcomes, and unclassified errors do
        // not prove the backend rejected the mutation.
        AppSnackBar.showError(context, context.l10n.orderShipStatusUnknown);
        return;
      }
      AppSnackBar.showError(
        context,
        _shipFailureMessage(context.l10n, result.errorCode),
      );
      return;
    }

    _refreshOrderAfterShipAttempt(orderId);
    try {
      AppSnackBar.showSuccess(context, context.l10n.orderShipSuccess);
    } catch (e) {
      // Success feedback is presentation-only; the mutation already succeeded.
      debugPrint('order.ship success feedback failed: $e');
    }
  }

  /// Refresh after a ship attempt. Failures here are diagnostic only — the
  /// mutation outcome is never reclassified by a refresh problem.
  void _refreshOrderAfterShipAttempt(String orderId) {
    if (!mounted) return;
    try {
      reconcileOrderStateFromWidget(ref, orderId: orderId);
    } catch (e) {
      debugPrint('order.ship refresh failed: $e');
    }
  }

  /// Only backend error codes that unambiguously reject the mutation are
  /// treated as proven shipment failures. Transport failures and unknown /
  /// 5xx outcomes stay ambiguous until the order state is re-read.
  bool _isProvenShipFailure(String? errorCode) {
    switch (errorCode) {
      case core.invalidState:
      case core.invalidProof:
      case core.forbidden:
      case core.shipmentDeadlineExceeded:
      case core.shippingProofImmutable:
        return true;
    }
    return false;
  }

  String _shipFailureMessage(AppLocalizations l10n, String? errorCode) {
    switch (errorCode) {
      case core.invalidState:
        return l10n.orderShipInvalidState;
      case core.invalidProof:
        return l10n.orderShipInvalidProof;
      case core.shipmentDeadlineExceeded:
        return l10n.orderShipDeadlineExceeded;
      case core.shippingProofImmutable:
        return l10n.orderShipProofImmutable;
      case core.forbidden:
        return l10n.orderShipForbidden;
    }
    return l10n.orderShipFailed;
  }

  /// Buyer: Confirm receipt ("Terima Barang", POST /orders/:id/complete).
  ///
  /// The mutation result is the only completion authority. Post-success UI work
  /// (refresh + success feedback) is isolated so an exception there can never
  /// turn a committed completion into "Gagal mengonfirmasi penerimaan".
  Future<void> handleConfirmDelivery(String orderId, String buyerId) async {
    final core.Result<void> result;
    try {
      result = await ref.read(orderProvider.notifier).confirmDelivery(orderId);
    } catch (e, stackTrace) {
      // The request may have reached the backend. Never claim the completion
      // failed; refresh so the screen can settle on the actual order state.
      debugPrint('order.confirmDelivery outcome unknown: $e\n$stackTrace');
      if (!mounted) return;
      _refreshOrderAfterConfirmAttempt(orderId);
      AppSnackBar.showError(context, context.l10n.orderConfirmStatusUnknown);
      return;
    }

    if (!mounted) return;

    if (result.isError) {
      // A rejection is a real failure, but the order may already have moved
      // (for example a retry after a lost response). Refresh before feedback.
      _refreshOrderAfterConfirmAttempt(orderId);
      // Backend KYC transaction gate: present the canonical KYC_REQUIRED
      // decision and route to global Identity Verification. The order is not
      // mutated; the user explicitly retries acceptance after approval.
      if (await core.KycRequiredPresenter.handle(
        context,
        errorCode: result.errorCode,
        action: core.KycRequiredAction.buy,
      )) {
        return;
      }
      if (!_isProvenConfirmFailure(result.errorCode)) {
        // Transport failures, 5xx/unknown outcomes, and unclassified errors do
        // not prove the backend rejected the mutation.
        AppSnackBar.showError(context, context.l10n.orderConfirmStatusUnknown);
        return;
      }
      AppSnackBar.showError(
        context,
        _confirmFailureMessage(context.l10n, result.errorCode),
      );
      return;
    }

    _refreshOrderAfterConfirmAttempt(orderId);
    try {
      AppSnackBar.showSuccess(context, context.l10n.orderConfirmSuccess);
    } catch (e) {
      // Success feedback is presentation-only; the mutation already succeeded.
      debugPrint('order.confirmDelivery success feedback failed: $e');
    }
  }

  /// Refresh after a confirm-receipt attempt. Failures here are diagnostic
  /// only — the mutation outcome is never reclassified by a refresh problem.
  void _refreshOrderAfterConfirmAttempt(String orderId) {
    if (!mounted) return;
    try {
      reconcileOrderStateFromWidget(ref, orderId: orderId);
    } catch (e) {
      debugPrint('order.confirmDelivery refresh failed: $e');
    }
  }

  /// Only backend error codes that unambiguously reject the completion are
  /// treated as proven failures. Transport failures and unknown / 5xx
  /// outcomes stay ambiguous until the order state is re-read.
  bool _isProvenConfirmFailure(String? errorCode) {
    switch (errorCode) {
      case core.invalidState:
      case core.disputeActive:
      case core.invalidEscrowState:
      case core.kycRequired:
      case core.forbidden:
        return true;
    }
    return false;
  }

  String _confirmFailureMessage(AppLocalizations l10n, String? errorCode) {
    switch (errorCode) {
      case core.invalidState:
        return l10n.orderConfirmInvalidState;
      case core.disputeActive:
        return l10n.orderConfirmDisputeActive;
      case core.invalidEscrowState:
        return l10n.orderConfirmInvalidEscrow;
      case core.forbidden:
        return l10n.orderConfirmForbidden;
    }
    return l10n.orderConfirmFailed;
  }

  /// Buyer: Extend confirmation deadline (Decision V2 action)
  ///
  /// The mutation result is the only extension authority. Success feedback and
  /// refresh run ONLY after the backend accepted the extension; a rejected
  /// mutation keeps the failure snackbar. Post-success UI work is isolated so
  /// an exception there can never turn a committed extension into a failure.
  Future<void> handleExtendConfirmation(String orderId) async {
    final core.Result<void> result;
    try {
      result = await ref
          .read(orderProvider.notifier)
          .extendOrderConfirmation(orderId);
    } catch (e, stackTrace) {
      // The request may have reached the backend. Never claim the extension
      // failed; refresh so the screen can settle on the actual order state.
      debugPrint('order.extendConfirmation outcome unknown: $e\n$stackTrace');
      if (!mounted) return;
      _refreshOrderAfterExtendAttempt(orderId);
      AppSnackBar.showError(context, context.l10n.orderExtendStatusUnknown);
      return;
    }

    if (!mounted) return;

    if (result.isError) {
      // A rejection is a real failure, but the order may already have moved.
      // Refresh before feedback without ever turning the error into success.
      debugPrint(
        'order.extendConfirmation rejected: '
        '${result.errorCode ?? '-'} ${result.error ?? '-'}',
      );
      _refreshOrderAfterExtendAttempt(orderId);
      AppSnackBar.showError(context, context.l10n.orderExtendFailed);
      return;
    }

    _refreshOrderAfterExtendAttempt(orderId);
    try {
      AppSnackBar.showSuccess(context, context.l10n.orderExtendSuccess);
    } catch (e) {
      // Success feedback is presentation-only; the mutation already succeeded.
      debugPrint('order.extendConfirmation success feedback failed: $e');
    }
  }

  /// Refresh after an extend attempt. Failures here are diagnostic only — the
  /// mutation outcome is never reclassified by a refresh problem.
  void _refreshOrderAfterExtendAttempt(String orderId) {
    if (!mounted) return;
    try {
      reconcileOrderStateFromWidget(ref, orderId: orderId);
    } catch (e) {
      debugPrint('order.extendConfirmation refresh failed: $e');
    }
  }

  /// Buyer: Submit rating (canonical RatingSubmitSheet submit path).
  ///
  /// Returns true ONLY after the backend confirms the rating was created.
  /// Any failure (validation, EMAIL_VERIFICATION_REQUIRED, ALREADY_RATED,
  /// transport) surfaces an error snackbar and resolves false — never a
  /// false success.
  ///
  /// On success — and on ALREADY_RATED (stale local state correction) — the
  /// affected providers are invalidated so the order decision drops the rate
  /// action and the seller's rating surfaces refresh.
  Future<bool> handleSubmitRating(
    String orderId,
    String toUserId,
    int rating,
    String? review,
  ) async {
    // Local mirror of the backend contract (1-5); the endpoint re-validates.
    if (rating < 1 || rating > 5) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.orderRatingInvalidRange);
      }
      return false;
    }

    try {
      final result = await ref
          .read(ratingRepositoryProvider)
          .createRatingForOrder(
            orderId: orderId,
            ratingValue: rating,
            comment: review,
          );

      if (result.isError) {
        if (!mounted) return false;
        if (result.errorCode == 'EMAIL_VERIFICATION_REQUIRED') {
          // Backend-rejection handler (defense-in-depth): the backend stays
          // the single authority for EMAIL_VERIFICATION_REQUIRED.
          AppSnackBar.showError(
            context,
            context.l10n.orderRatingEmailVerification,
          );
        } else if (result.errorCode == 'ALREADY_RATED') {
          // Duplicate rejected by the canonical UNIQUE(order_id) guard —
          // correct the stale UI state so the rate action disappears.
          AppSnackBar.showError(context, context.l10n.orderRatingAlreadyRated);
          _refreshAfterRatingResolved(orderId, toUserId);
        } else {
          AppSnackBar.showError(context, context.l10n.orderRatingFailed);
        }
        return false;
      }

      if (!mounted) return false;
      AppSnackBar.showSuccess(context, context.l10n.orderRatingSuccess);
      _refreshAfterRatingResolved(orderId, toUserId);
      return true;
    } catch (e) {
      debugPrint('order.submitRating failed: $e');
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.orderRatingFailed);
      }
      return false;
    }
  }

  /// Invalidate exactly the providers a new (or already-existing) rating
  /// affects — no broader invalidation:
  /// - order detail decision: recomputes the rate action (must disappear)
  /// - seller rating summary + profile reviews list + seller performance
  ///
  /// Rating existence is not tracked client-side: the backend detail read
  /// resolves it, so re-reading the order is the whole client obligation.
  void _refreshAfterRatingResolved(String orderId, String sellerId) {
    reconcileOrderStateFromWidget(ref, orderId: orderId);
    ref.invalidate(getUserRatingSummaryProvider(userId: sellerId));
    ref.invalidate(ratingProvider);
    ref.invalidate(sellerPerformanceProvider(sellerId));
  }

  /// Buyer: Pay now - Initiates payment flow with safety mechanisms
  ///
  /// PAYMENT INITIATION FLOW WITH SAFETY:
  /// 1. Validates order is pending payment
  /// 2. Creates payment intent via backend API with idempotency key
  /// 3. Launches payment URL for external payment gateway
  /// 4. Navigates to payment result screen for status polling
  ///
  /// SAFETY MECHANISMS:
  /// - Double-tap guard via PaymentInitiationNotifier.isInitiating
  /// - Idempotency key preserved for retry scenarios
  /// - Backend authority - payment state from backend only
  /// - Explicit error handling with user-friendly messages
  Future<void> handlePayNow(Order order) async {
    // SAFETY: Validate order status before attempting payment.
    // Guard on canonical order status (not payment status) — payment status
    // may be absent/stale; order status is the authoritative lifecycle state.
    if (order.status != OrderStatus.pending) {
      if (mounted) {
        _showPaymentErrorDialog(
          order.id,
          context.l10n.orderPayInvalidStatusTitle,
          context.l10n.orderPayInvalidStatusBody,
        );
      }
      return;
    }

    // SAFETY: Validate order total.
    // Canonical payable is total_payable_amount; when the backend has not
    // emitted it we fail closed (0) and refuse to start a payment.
    final payableTotal = order.pricing.totalPayableAmount ?? 0;

    if (payableTotal <= 0) {
      if (mounted) {
        _showPaymentErrorDialog(
          order.id,
          context.l10n.orderPayInvalidTotalTitle,
          context.l10n.orderPayInvalidTotalBody,
        );
      }
      return;
    }

    // PAYMENT METHOD AUTHORITY (Phase 2 final):
    //   BOUND order  → the method selected at checkout is FIXED. Pay Now uses
    //                  it directly; the backend rejects any other, so the UI
    //                  must NOT offer alternatives.
    //   UNBOUND order (auction-claim) → no checkout selection exists; the buyer
    //                  selects a method for the first time here.
    String? selectedMethodCode = order.paymentMethodCode;

    if (selectedMethodCode == null) {
      final paymentRepo = ref.read(paymentRepositoryProvider);
      final methodsResult = await paymentRepo.getPaymentMethodOptions(order.id);
      if (!mounted) return;

      // An EMPTY list and a FAILED request are different truths and must not
      // collapse into one. Previously every failure folded to `const []`, so a
      // 500/timeout was presented as "no payment methods available" — telling
      // the buyer the catalog is empty when the request simply never arrived.
      if (methodsResult.isError) {
        _showPaymentErrorDialog(
          order.id,
          context.l10n.checkoutReadinessPaymentMethodsErrorTitle,
          methodsResult.error ?? context.l10n.orderPayMethodsUnavailableBody,
        );
        return;
      }

      final methods = methodsResult.data ?? const <PaymentMethodOption>[];
      if (methods.isEmpty) {
        _showPaymentErrorDialog(
          order.id,
          context.l10n.orderPayMethodsUnavailableTitle,
          context.l10n.orderPayMethodsUnavailableBody,
        );
        return;
      }
      selectedMethodCode = await PaymentMethodPickerSheet.show(
        context,
        methods: methods,
      );
      if (!mounted || selectedMethodCode == null) return;
    }

    // Get payment initiation notifier
    final paymentInitiationNotifier = ref.read(
      paymentInitiationProvider.notifier,
    );

    // Create payment initiation request — backend derives gross_amount and
    // buyer payment fee from the selected method (PASS_18V).
    final request = InitiatePaymentRequest(
      orderId: order.id,
      paymentMethodCode: selectedMethodCode,
      priceSnapshotId: order.priceSnapshotId,
    );

    // Initiate payment with safety mechanisms
    final intent = await paymentInitiationNotifier.initiatePayment(request);
    if (!mounted) return;

    if (intent == null) {
      // Never leave a failed tap without feedback. The notifier state is the
      // authority for the failure message; the fallback only covers the
      // in-flight guard, which deliberately returns null without a message.
      final initiationState = ref.read(paymentInitiationProvider);
      final failure = initiationState.failure;
      final message = failure != null
          ? paymentInitiationFailureMessage(
              context.l10n,
              failure,
              serverMessage: initiationState.serverMessage,
              cooldownSeconds: initiationState.cooldownSeconds,
            )
          : initiationState.isInitiating
          ? context.l10n.orderPayInProgress
          : context.l10n.orderPayCannotStart;
      AppSnackBar.showError(context, message);
      return;
    }

    // SUCCESS: Payment intent created
    // Now launch payment URL and navigate to result screen
    await _handlePaymentIntent(intent, order, selectedMethodCode);
  }

  /// Handles payment intent after successful initiation.
  ///
  /// Payment URLs are presented exclusively inside HiShumi's internal WebView
  /// (PaymentWebviewScreen). External-browser payment navigation is obsolete
  /// and must not be reintroduced. Completion remains backend-authoritative.
  Future<void> _handlePaymentIntent(
    PaymentIntent intent,
    Order order,
    String paymentMethodCode,
  ) async {
    switch (resolvePaymentIntentDestination(intent)) {
      case PaymentIntentDestination.webview:
        // The WebView returns `gatewayFinished` only when the gateway finish
        // redirect is reached. A cancel/back returns `dismissed`/null — stay on
        // this order detail surface instead of the payment-result polling
        // screen. Even `gatewayFinished` is NOT proof of payment: the result
        // screen re-reads the backend before claiming success.
        final paymentUrl = intent.paymentUrl!.trim();
        final outcome = await context.push<PaymentWebviewOutcome>(
          '/payment-webview?url=${Uri.encodeComponent(paymentUrl)}'
          '&orderId=${Uri.encodeComponent(order.id)}'
          '&paymentMethodCode=${Uri.encodeComponent(paymentMethodCode)}',
        );
        if (!mounted || outcome != PaymentWebviewOutcome.gatewayFinished) {
          return;
        }
        context.push('/payment-result/${order.id}', extra: order.orderNumber);
        return;

      case PaymentIntentDestination.statusResult:
        // Backend says the payment is already final (`paid`) and no reusable
        // URL is needed. The canonical result surface is the status authority.
        if (mounted) {
          context.push('/payment-result/${order.id}', extra: order.orderNumber);
        }
        return;

      case PaymentIntentDestination.unavailable:
        // A successful intent with no URL cannot be presented. Clear the
        // success/cooldown state so the buyer can retry immediately, then
        // explain the failure and offer the user-initiated status check.
        if (!mounted) return;
        ref.read(paymentInitiationProvider.notifier).reset();
        AppSnackBar.showError(
          context,
          context.l10n.orderPayLinkUnavailable,
          action: AppSnackBarAction(
            label: context.l10n.orderPayCheckStatusAction,
            onPressed: () {
              if (!mounted) return;
              context.push(
                '/payment-result/${order.id}',
                extra: order.orderNumber,
              );
            },
          ),
        );
        return;
    }
  }

  /// Shows error dialog for payment initiation errors
  void _showPaymentErrorDialog(String orderId, String title, String message) {
    AppDialog.info(
      context: context,
      title: title,
      message: message,
      closeLabel: context.l10n.close,
      secondaryLabel: context.l10n.orderViewMyOrders,
      onSecondary: () {
        // Navigate to order list
        context.push('/orders');
      },
    );
  }
}
