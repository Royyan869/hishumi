import 'package:equatable/equatable.dart';

/// ============================================
/// CANONICAL ORDER PRICING — DISPLAY ONLY
/// ============================================
/// Backend Authority - Do NOT calculate pricing on client
///
/// CANONICAL MONEY MODEL:
///   P  = subtotal (unit_price × quantity, before seller discount)
///   D  = discountAmount (seller-funded product discount)
///   PD = discountedProductAmount (P − D, backend-emitted)
///   S  = shippingCost (shipping_total)
///   C  = commissionAmount (seller-side, platform commission)
///   F  = serviceFeeAmount (buyer-side, payment service fee)
///   N  = sellerNetAmount (seller-side, base − C = PD + S − C)
///
/// CANONICAL BASES:
///   buyerFundedBaseAmount = PD + S  (canonical buyer-funded base)
///   totalPayableAmount     = PD + S + F  (buyer's gross payable after payment method selection)
///
/// Source: OrderMapper._buildOrderPricing() → Order entity
/// ============================================

class OrderPricing extends Equatable {
  final double subtotal;
  final double shippingCost;
  final double commissionAmount;

  /// Canonical seller release split (PD + S − C), emitted by the backend only
  /// for the seller perspective. Always 0 for buyers (withheld server-side).
  final double sellerNetAmount;
  final double? serviceFeeAmount;
  final double? totalPayableAmount;
  final double? buyerFundedBaseAmount;

  /// Product-only discount amount from the backend preview (D).
  final double discountAmount;

  /// Product-only value after discount from the backend preview (PD).
  final double discountedProductAmount;

  const OrderPricing({
    required this.subtotal,
    required this.shippingCost,
    this.commissionAmount = 0,
    this.sellerNetAmount = 0,
    this.serviceFeeAmount,
    this.totalPayableAmount,
    this.buyerFundedBaseAmount,
    this.discountAmount = 0,
    this.discountedProductAmount = 0,
  });

  factory OrderPricing.fromBreakdown({
    required double subtotal,
    required double shippingCost,
    double commissionAmount = 0,
    double sellerNetAmount = 0,
    double? serviceFeeAmount,
    double? totalPayableAmount,
    double? buyerFundedBaseAmount,
    double discountAmount = 0,
    double discountedProductAmount = 0,
  }) {
    return OrderPricing(
      subtotal: subtotal,
      shippingCost: shippingCost,
      commissionAmount: commissionAmount,
      sellerNetAmount: sellerNetAmount,
      serviceFeeAmount: serviceFeeAmount,
      totalPayableAmount: totalPayableAmount,
      buyerFundedBaseAmount: buyerFundedBaseAmount,
      discountAmount: discountAmount,
      discountedProductAmount: discountedProductAmount,
    );
  }

  // NO DERIVED MONEY GETTERS.
  // Money is backend authority: the canonical sources are the persisted fields
  // above (`buyerFundedBaseAmount` = PD + S, `totalPayableAmount` = PD + S + F).
  // Consumers must read those fields directly — re-deriving a buyer base
  // (`subtotal + shippingCost`) or a payable total on the client is forbidden —
  // and must fail closed when the backend has not emitted them.

  @override
  List<Object?> get props => [
    subtotal,
    shippingCost,
    commissionAmount,
    sellerNetAmount,
    serviceFeeAmount,
    totalPayableAmount,
    buyerFundedBaseAmount,
    discountAmount,
    discountedProductAmount,
  ];

  OrderPricing copyWith({
    double? subtotal,
    double? shippingCost,
    double? commissionAmount,
    double? sellerNetAmount,
    double? serviceFeeAmount,
    double? totalPayableAmount,
    double? buyerFundedBaseAmount,
    double? discountAmount,
    double? discountedProductAmount,
  }) {
    return OrderPricing(
      subtotal: subtotal ?? this.subtotal,
      shippingCost: shippingCost ?? this.shippingCost,
      commissionAmount: commissionAmount ?? this.commissionAmount,
      sellerNetAmount: sellerNetAmount ?? this.sellerNetAmount,
      serviceFeeAmount: serviceFeeAmount ?? this.serviceFeeAmount,
      totalPayableAmount: totalPayableAmount ?? this.totalPayableAmount,
      buyerFundedBaseAmount:
          buyerFundedBaseAmount ?? this.buyerFundedBaseAmount,
      discountAmount: discountAmount ?? this.discountAmount,
      discountedProductAmount:
          discountedProductAmount ?? this.discountedProductAmount,
    );
  }
}
