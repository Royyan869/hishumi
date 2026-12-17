/// Payment DTOs
///
/// Data Transfer Objects for payment API responses.
/// Handles serialization/deserialization of API data.
///
/// WIRE AUTHORITY (do not invent fields here):
///   POST /api/v1/payments        → backend/internal/serverboot/dependencies.go
///                                  CorePaymentHandler.CreatePayment
///   GET  /api/v1/payments/:id    → CorePaymentHandler.GetPayment
///   GET  /api/v1/payments/methods→ CorePaymentHandler.ListPaymentMethods
///
/// PHASE 1F: Payment domain closure - using unified PaymentStatus from core
library;

import 'package:equatable/equatable.dart';
import 'package:hishumi/core/common/types/payment_types.dart';
import '../../domain/entities/payment.dart';
import '../../domain/entities/payment_intent.dart';

/// Payment DTO from `GET /api/v1/payments/:id`.
///
/// Emitted keys (canonical, verbatim):
///   id, payment_number, user_id, gross_amount,
///   status, midtrans_order_id, midtrans_transaction_id,
///   midtrans_payment_type, reference_type, reference_id, created_at, paid_at,
///   expired_at, payment_url, price_snapshot_id, updated_at
///
/// There is NO `net_amount` on this wire: migration 000037 dropped
/// `payments.net_amount`, and the handler never re-emits it. Money is whole
/// Rupiah (int64) — never a double, never a minor unit.
class PaymentDto extends Equatable {
  final String id;
  final String paymentNumber;
  final String userId;
  final int grossAmount;
  final String status;
  final String? midtransOrderId;
  final String? midtransTransactionId;
  final String? midtransPaymentType;
  final String referenceType;
  final String? referenceId;
  final DateTime createdAt;
  final DateTime? paidAt;
  final DateTime? expiredAt;
  final String? paymentUrl;

  /// Price snapshot ID from backend - SINGLE SOURCE OF TRUTH for pricing
  final String? priceSnapshotId;

  /// When the payment was last updated (from backend)
  final DateTime? updatedAt;

  const PaymentDto({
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

  /// Parse from JSON
  factory PaymentDto.fromJson(Map<String, dynamic> json) {
    return PaymentDto(
      id: json['id'] as String,
      paymentNumber: json['payment_number'] as String? ?? '',
      userId: json['user_id'] as String,
      grossAmount: (json['gross_amount'] as num).toInt(),
      status: json['status'] as String,
      midtransOrderId: json['midtrans_order_id'] as String?,
      midtransTransactionId: json['midtrans_transaction_id'] as String?,
      midtransPaymentType: json['midtrans_payment_type'] as String?,
      referenceType: json['reference_type'] as String,
      referenceId: json['reference_id'] as String?,
      createdAt: DateTime.parse(json['created_at'] as String),
      paidAt: json['paid_at'] != null
          ? DateTime.parse(json['paid_at'] as String)
          : null,
      expiredAt: json['expired_at'] != null
          ? DateTime.parse(json['expired_at'] as String)
          : null,
      paymentUrl: json['payment_url'] as String?,
      priceSnapshotId: json['price_snapshot_id'] as String?,
      updatedAt: json['updated_at'] != null
          ? DateTime.parse(json['updated_at'] as String)
          : null,
    );
  }

  /// Convert to entity.
  ///
  /// The backend canonical wire value `""` is the intentional no-verdict
  /// status (cancel/challenge/unknown row). It maps to `null` without
  /// coercion; any other unrecognised non-empty value still fails closed via
  /// [PaymentStatus.fromString].
  Payment toEntity() {
    final wireStatus = status.trim();
    return Payment(
      id: id,
      paymentNumber: paymentNumber,
      userId: userId,
      grossAmount: grossAmount,
      status: wireStatus.isEmpty ? null : PaymentStatus.fromString(wireStatus),
      midtransOrderId: midtransOrderId,
      midtransTransactionId: midtransTransactionId,
      midtransPaymentType: midtransPaymentType,
      referenceType: referenceType,
      referenceId: referenceId,
      createdAt: createdAt,
      paidAt: paidAt,
      expiredAt: expiredAt,
      paymentUrl: paymentUrl,
      priceSnapshotId: priceSnapshotId,
      updatedAt: updatedAt,
    );
  }

  @override
  List<Object?> get props => [id, paymentNumber, status, createdAt];
}

/// Payment Intent DTO from `POST /api/v1/payments`.
///
/// Mirrors the canonical handler response exactly — see
/// `PaymentIntent` in domain/entities/payment_intent.dart for the key map.
/// The backend never emits `id`, `amount`, or `currency` on this endpoint.
class PaymentIntentDto extends Equatable {
  final String paymentId;
  final String paymentNumber;
  final String status;
  final String? paymentUrl;
  final String? paymentMethodCode;
  final int buyerPaymentFeeAmount;
  final int grossAmount;
  final String referenceType;
  final String? referenceId;
  final DateTime? expiredAt;

  const PaymentIntentDto({
    required this.paymentId,
    required this.paymentNumber,
    required this.status,
    required this.buyerPaymentFeeAmount,
    required this.grossAmount,
    required this.referenceType,
    this.paymentUrl,
    this.paymentMethodCode,
    this.referenceId,
    this.expiredAt,
  });

  /// Parse from JSON
  factory PaymentIntentDto.fromJson(Map<String, dynamic> json) {
    return PaymentIntentDto(
      paymentId: json['payment_id'] as String,
      paymentNumber: json['payment_number'] as String? ?? '',
      status: json['status'] as String,
      paymentUrl: json['payment_url'] as String?,
      paymentMethodCode: json['payment_method_code'] as String?,
      buyerPaymentFeeAmount:
          (json['buyer_payment_fee_amount'] as num?)?.toInt() ?? 0,
      grossAmount: (json['gross_amount'] as num).toInt(),
      referenceType: json['reference_type'] as String,
      referenceId: json['reference_id'] as String?,
      expiredAt: json['expired_at'] != null
          ? DateTime.parse(json['expired_at'] as String)
          : null,
    );
  }

  /// Convert to entity
  PaymentIntent toEntity() {
    return PaymentIntent(
      paymentId: paymentId,
      paymentNumber: paymentNumber,
      status: status,
      paymentUrl: paymentUrl,
      paymentMethodCode: paymentMethodCode,
      buyerPaymentFeeAmount: buyerPaymentFeeAmount,
      grossAmount: grossAmount,
      referenceType: referenceType,
      referenceId: referenceId,
      expiredAt: expiredAt,
    );
  }

  @override
  List<Object?> get props => [
    paymentId,
    paymentNumber,
    status,
    paymentUrl,
    grossAmount,
  ];
}

/// Create Payment Request DTO
///
/// Matches backend CreatePaymentRequest struct:
///   order_id            uuid.UUID (required)
///   payment_method_code string    (required)
///   price_snapshot_id   *uuid.UUID
///
/// PAY-B: no `coins_to_use` — K is fixed at Order creation and derived by the
/// backend from the pricing token snapshot.
///
/// PASS_18V: the backend is the sole authority for the buyer payment fee and
/// gross amount; the client selects a canonical payment method (see
/// PaymentRepository.getPaymentMethodOptions) and sends only its code — it
/// never computes or submits a fee/gross amount.
///
/// There is no client idempotency key on this request: POST /payments is made
/// idempotent server-side (order + active-payment reuse). Do not add one here
/// without a matching backend contract.
class CreatePaymentRequestDto {
  /// Order ID to create payment for (required)
  final String orderId;

  /// Canonical payment method code the buyer selected (required)
  final String paymentMethodCode;

  /// Price snapshot ID from order (optional, for backend validation)
  final String? priceSnapshotId;

  const CreatePaymentRequestDto({
    required this.orderId,
    required this.paymentMethodCode,
    this.priceSnapshotId,
  });

  /// Convert to JSON — matches backend binding struct
  Map<String, dynamic> toJson() => {
    'order_id': orderId,
    'payment_method_code': paymentMethodCode,
    if (priceSnapshotId != null) 'price_snapshot_id': priceSnapshotId,
  };

  /// Create from entity request
  factory CreatePaymentRequestDto.fromRequest(CreatePaymentRequest request) {
    return CreatePaymentRequestDto(
      orderId: request.orderId,
      paymentMethodCode: request.paymentMethodCode,
      priceSnapshotId: request.priceSnapshotId,
    );
  }
}

/// A single canonical payment method option with its backend-calculated
/// buyer payment fee and total, as returned by GET /payments/methods.
///
/// PASS_18V: fee/total are display-only values computed by the backend —
/// the client never recomputes them.
class PaymentMethodOptionDto {
  final String methodCode;
  final String displayName;
  final int buyerPaymentFeeAmount;
  final int totalPayableAmount;
  final PaymentFeeDisclosure? feeDisclosure;

  const PaymentMethodOptionDto({
    required this.methodCode,
    required this.displayName,
    required this.buyerPaymentFeeAmount,
    required this.totalPayableAmount,
    this.feeDisclosure,
  });

  factory PaymentMethodOptionDto.fromJson(Map<String, dynamic> json) {
    return PaymentMethodOptionDto(
      methodCode: json['method_code'] as String,
      displayName: json['display_name'] as String,
      buyerPaymentFeeAmount: (json['buyer_payment_fee_amount'] as num).toInt(),
      totalPayableAmount: (json['total_payable_amount'] as num).toInt(),
      feeDisclosure: PaymentFeeDisclosure.fromJson(json['fee_disclosure']),
    );
  }
}

/// Response wrapper for GET /payments/methods.
///
/// FIN-R01E-C: backend emits `base_amount` = order.BuyerFundedBaseAmount = PD+S
/// as the ONE canonical order amount key for this endpoint.
///
/// FIN-R01E-D: the mobile client only ever consumes the per-method options
/// (`methods[]`); the order-level `base_amount` was parsed but never read
/// downstream, so it has been purged from this DTO rather than kept "just in
/// case". If an order-level base is ever needed, re-introduce it deliberately
/// from the canonical `base_amount` wire key — never from
/// `buyer_funded_base_amount` (the persisted ORDER column, not a wire key).
class PaymentMethodOptionsDto {
  final String orderId;
  final List<PaymentMethodOptionDto> methods;

  const PaymentMethodOptionsDto({required this.orderId, required this.methods});

  factory PaymentMethodOptionsDto.fromJson(Map<String, dynamic> json) {
    return PaymentMethodOptionsDto(
      orderId: json['order_id'] as String,
      methods: (json['methods'] as List<dynamic>? ?? [])
          .map(
            (e) => PaymentMethodOptionDto.fromJson(e as Map<String, dynamic>),
          )
          .toList(),
    );
  }
}

/// A single pre-order payment method option from
/// `GET /payments/pre-order-methods`.
///
/// WIRE AUTHORITY: CorePaymentHandler.ListPreOrderPaymentMethods emits exactly
/// `method_code`, `display_name`, `buyer_payment_fee_amount`,
/// `final_payable_amount`. The final amount is post-fee and backend-computed.
class PreOrderPaymentMethodOptionDto {
  final String methodCode;
  final String displayName;
  final int buyerPaymentFeeAmount;
  final int finalPayableAmount;
  final String? quoteVersion;
  final PaymentFeeDisclosure? feeDisclosure;

  const PreOrderPaymentMethodOptionDto({
    required this.methodCode,
    required this.displayName,
    required this.buyerPaymentFeeAmount,
    required this.finalPayableAmount,
    this.quoteVersion,
    this.feeDisclosure,
  });

  factory PreOrderPaymentMethodOptionDto.fromJson(Map<String, dynamic> json) {
    final rawQuoteVersion = json['quote_version'];
    return PreOrderPaymentMethodOptionDto(
      methodCode: json['method_code'] as String,
      displayName: json['display_name'] as String,
      buyerPaymentFeeAmount:
          (json['buyer_payment_fee_amount'] as num?)?.toInt() ?? 0,
      finalPayableAmount: (json['final_payable_amount'] as num).toInt(),
      quoteVersion:
          rawQuoteVersion is String && rawQuoteVersion.trim().isNotEmpty
          ? rawQuoteVersion.trim()
          : null,
      feeDisclosure: PaymentFeeDisclosure.fromJson(json['fee_disclosure']),
    );
  }

  PreOrderPaymentMethodOption toEntity() => PreOrderPaymentMethodOption(
    methodCode: methodCode,
    displayName: displayName,
    buyerPaymentFeeAmount: buyerPaymentFeeAmount,
    finalPayableAmount: finalPayableAmount,
    quoteVersion: quoteVersion,
    feeDisclosure: feeDisclosure,
  );
}

/// Response wrapper for `GET /payments/pre-order-methods`.
///
/// WIRE AUTHORITY: `pricing_token`, `expires_at`, `escrow_amount`,
/// `cash_amount`, `currency`, `methods[]`.
class PreOrderPaymentPricingDto {
  final String pricingToken;
  final DateTime? expiresAt;
  final int escrowAmount;
  final int cashAmount;
  final String currency;
  final List<PreOrderPaymentMethodOptionDto> methods;

  const PreOrderPaymentPricingDto({
    required this.pricingToken,
    required this.expiresAt,
    required this.escrowAmount,
    required this.cashAmount,
    required this.currency,
    required this.methods,
  });

  factory PreOrderPaymentPricingDto.fromJson(Map<String, dynamic> json) {
    return PreOrderPaymentPricingDto(
      pricingToken: json['pricing_token'] as String,
      expiresAt: json['expires_at'] != null
          ? DateTime.tryParse(json['expires_at'] as String)
          : null,
      escrowAmount: (json['escrow_amount'] as num?)?.toInt() ?? 0,
      cashAmount: (json['cash_amount'] as num?)?.toInt() ?? 0,
      currency: json['currency'] as String? ?? 'IDR',
      methods: (json['methods'] as List<dynamic>? ?? [])
          .map(
            (e) => PreOrderPaymentMethodOptionDto.fromJson(
              e as Map<String, dynamic>,
            ),
          )
          .toList(),
    );
  }

  PreOrderPaymentPricing toEntity() => PreOrderPaymentPricing(
    pricingToken: pricingToken,
    expiresAt: expiresAt,
    escrowAmount: escrowAmount,
    cashAmount: cashAmount,
    currency: currency,
    methods: methods.map((m) => m.toEntity()).toList(),
  );
}
