/// Payment Entity
///
/// Pure Dart entity for payment transactions.
/// No dependencies on external services or Firestore.
library;

import 'package:equatable/equatable.dart';
import 'package:hishumi/core/common/types/payment_types.dart';

/// Main payment entity
class Payment extends Equatable {
  /// Unique payment ID
  final String id;

  /// Human-readable payment number (e.g., "PAY-1706123456")
  final String paymentNumber;

  /// User ID who made the payment
  final String userId;

  /// `gross_amount` — cash after coin deduction plus the buyer fee (Rupiah).
  /// Whole Rupiah integer on the wire; never a double, never a minor unit.
  final int grossAmount;

  /// Payment status.
  ///
  /// `null` preserves the backend's canonical no-verdict wire value (`""`):
  /// no buyer-facing verdict exists for this payment row. It is never coerced
  /// into pending, paid, or failed.
  final PaymentStatus? status;

  /// Midtrans order ID (if applicable)
  final String? midtransOrderId;

  /// Midtrans transaction ID (if applicable)
  final String? midtransTransactionId;

  /// Midtrans payment type (e.g., "bank_transfer", "gopay")
  final String? midtransPaymentType;

  /// Reference type (e.g., "order", "seller_subscription")
  final String referenceType;

  /// Reference ID (ID of the related entity)
  final String? referenceId;

  /// When the payment was created
  final DateTime createdAt;

  /// When the payment was completed (nullable)
  final DateTime? paidAt;

  /// When the payment expires (nullable)
  final DateTime? expiredAt;

  /// Payment URL for redirect (nullable)
  final String? paymentUrl;

  /// Price snapshot ID from backend - SINGLE SOURCE OF TRUTH for pricing
  final String? priceSnapshotId;

  /// When the payment was last updated (from backend)
  final DateTime? updatedAt;

  const Payment({
    required this.id,
    required this.paymentNumber,
    required this.userId,
    required this.grossAmount,
    required this.status,
    required this.referenceType,
    required this.createdAt,
    this.midtransOrderId,
    this.midtransTransactionId,
    this.midtransPaymentType,
    this.referenceId,
    this.paidAt,
    this.expiredAt,
    this.paymentUrl,
    this.priceSnapshotId,
    this.updatedAt,
  });

  // No client-side business-state derivation: payment state comes from the
  // backend `status` field (PaymentStatus). Do not reintroduce
  // isValid/canPay/isCompleted/isFailed/timeRemaining getters here.

  /// Create a copy with modified fields
  Payment copyWith({
    String? id,
    String? paymentNumber,
    String? userId,
    int? grossAmount,
    PaymentStatus? status,
    String? midtransOrderId,
    String? midtransTransactionId,
    String? midtransPaymentType,
    String? referenceType,
    String? referenceId,
    DateTime? createdAt,
    DateTime? paidAt,
    DateTime? expiredAt,
    String? paymentUrl,
    String? priceSnapshotId,
    DateTime? updatedAt,
  }) {
    return Payment(
      id: id ?? this.id,
      paymentNumber: paymentNumber ?? this.paymentNumber,
      userId: userId ?? this.userId,
      grossAmount: grossAmount ?? this.grossAmount,
      status: status ?? this.status,
      midtransOrderId: midtransOrderId ?? this.midtransOrderId,
      midtransTransactionId:
          midtransTransactionId ?? this.midtransTransactionId,
      midtransPaymentType: midtransPaymentType ?? this.midtransPaymentType,
      referenceType: referenceType ?? this.referenceType,
      referenceId: referenceId ?? this.referenceId,
      createdAt: createdAt ?? this.createdAt,
      paidAt: paidAt ?? this.paidAt,
      expiredAt: expiredAt ?? this.expiredAt,
      paymentUrl: paymentUrl ?? this.paymentUrl,
      priceSnapshotId: priceSnapshotId ?? this.priceSnapshotId,
      updatedAt: updatedAt ?? this.updatedAt,
    );
  }

  @override
  List<Object?> get props => [
    id,
    paymentNumber,
    userId,
    grossAmount,
    status,
    midtransOrderId,
    midtransTransactionId,
    referenceType,
    referenceId,
    createdAt,
    paidAt,
    expiredAt,
    paymentUrl,
    priceSnapshotId,
    updatedAt,
  ];
}

/// Request to create a new payment
///
/// Matches backend CreatePaymentRequest struct:
///   order_id            uuid.UUID (required)
///   payment_method_code string    (required)
///   price_snapshot_id   *uuid.UUID
///
/// PASS_18V: the backend is the sole authority for the buyer payment fee and
/// gross amount. The client selects a canonical payment method (see
/// PaymentRepository.getPaymentMethodOptions) and sends only its code —
/// it never computes or submits a fee/gross amount.
///
/// PAY-B: there is NO `coins_to_use` here. The payment is created from the
/// order's canonical pricing-token K snapshot; the client never expresses a
/// coin intent at payment time (a payment-time K would be a competing
/// authority).
class CreatePaymentRequest {
  /// Order ID to create payment for (required)
  final String orderId;

  /// Canonical payment method code the buyer selected (required) — backend
  /// calculates the fee and gross amount from this.
  final String paymentMethodCode;

  /// Price snapshot ID from order (optional, for backend validation)
  final String? priceSnapshotId;

  const CreatePaymentRequest({
    required this.orderId,
    required this.paymentMethodCode,
    this.priceSnapshotId,
  });

  /// Validate request
  String? validate() {
    if (orderId.isEmpty) {
      return 'Order ID is required';
    }
    if (paymentMethodCode.isEmpty) {
      return 'Payment method is required';
    }
    return null;
  }

  /// Convert to JSON for API request — matches backend binding struct.
  ///
  /// There is no `coins_to_use` (nor the stale `coin_discount`) key: the
  /// payment is created from the order's canonical pricing-token K snapshot.
  Map<String, dynamic> toJson() => {
    'order_id': orderId,
    'payment_method_code': paymentMethodCode,
    if (priceSnapshotId != null) 'price_snapshot_id': priceSnapshotId,
  };
}

/// A canonical payment method option with the buyer payment fee/total the
/// backend calculated for a specific order — see GET /payments/methods.
///
/// PASS_18V: fee/total are backend-authoritative display values. The buyer
/// picks one of these before CreatePaymentRequest is sent.
class PaymentMethodOption {
  final String methodCode;
  final String displayName;
  final int buyerPaymentFeeAmount;
  final int totalPayableAmount;

  /// Backend-authored rate/formula disclosure for this exact fee base.
  /// Null means the wire did not provide a trustworthy disclosure; the picker
  /// must then show only the nominal fee.
  final PaymentFeeDisclosure? feeDisclosure;

  const PaymentMethodOption({
    required this.methodCode,
    required this.displayName,
    required this.buyerPaymentFeeAmount,
    required this.totalPayableAmount,
    this.feeDisclosure,
  });
}

/// A payment method option for a PRE-ORDER pricing token, as returned by
/// `GET /payments/pre-order-methods`. `finalPayableAmount` is the post-fee
/// amount the buyer will pay for this method — computed by the backend, never
/// by the client.
class PreOrderPaymentMethodOption {
  final String methodCode;
  final String displayName;
  final int buyerPaymentFeeAmount;
  final int finalPayableAmount;

  /// Backend fee-configuration version that produced this quote. Checkout
  /// submits it with the order so POST /orders can reject a quote whose fee
  /// formula changed after disclosure.
  final String? quoteVersion;
  final PaymentFeeDisclosure? feeDisclosure;

  const PreOrderPaymentMethodOption({
    required this.methodCode,
    required this.displayName,
    required this.buyerPaymentFeeAmount,
    required this.finalPayableAmount,
    this.quoteVersion,
    this.feeDisclosure,
  });
}

/// Canonical pre-order payment pricing for one pricing token: the immutable
/// escrow base, the resolved coin redemption, the cash base, and every enabled
/// method with its backend-computed fee and FINAL payable amount.
///
/// This is the single source the checkout reads to display the final total and
/// to know which method the buyer selected. The client performs no arithmetic.
class PreOrderPaymentPricing {
  final String pricingToken;
  final DateTime? expiresAt;
  final int escrowAmount;
  final int cashAmount;
  final String currency;
  final List<PreOrderPaymentMethodOption> methods;

  const PreOrderPaymentPricing({
    required this.pricingToken,
    required this.expiresAt,
    required this.escrowAmount,
    required this.cashAmount,
    required this.currency,
    required this.methods,
  });

  /// The selected method option, or null when none is selected/available.
  PreOrderPaymentMethodOption? optionFor(String? methodCode) {
    if (methodCode == null) return null;
    for (final m in methods) {
      if (m.methodCode == methodCode) return m;
    }
    return null;
  }
}
