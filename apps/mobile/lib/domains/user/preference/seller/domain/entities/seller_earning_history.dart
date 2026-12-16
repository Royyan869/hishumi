/// Seller Earnings History Entities
///
/// Read-only projection of GET /api/v1/seller/earnings/history. The backend
/// ledger is the sole authority: the client only decodes and renders it.
library;

import 'package:equatable/equatable.dart';

/// One order whose earnings were credited to the seller's payable account.
class SellerEarningRecord extends Equatable {
  final String orderId;
  final String? orderNumber;

  /// Canonical order source: `for_sale` or `auction`.
  final String sourceType;

  /// Order lifecycle status (completed, refunded, partially_refunded, ...).
  final String orderStatus;

  /// Ledger financial outcome: `released`, `refund_adjusted`, or `refunded`.
  final String financialStatus;

  /// First SELLER_PAYABLE credit for this order.
  final DateTime creditedAt;

  /// Net amount credited to SELLER_PAYABLE for this order (after refund
  /// adjustments). Never includes the buyer payment fee.
  final double netAmount;

  // Detail breakdown (order snapshot + ledger-retained service fee).
  final double productPrice;
  final double discountAmount;
  final double discountedProductAmount;
  final double shippingTotal;
  final double sellerServiceFee;
  final bool hasRefundAdjustment;

  const SellerEarningRecord({
    required this.orderId,
    this.orderNumber,
    required this.sourceType,
    required this.orderStatus,
    required this.financialStatus,
    required this.creditedAt,
    required this.netAmount,
    this.productPrice = 0,
    this.discountAmount = 0,
    this.discountedProductAmount = 0,
    this.shippingTotal = 0,
    this.sellerServiceFee = 0,
    this.hasRefundAdjustment = false,
  });

  bool get isAuction => sourceType == 'auction';

  String get displayNumber =>
      (orderNumber != null && orderNumber!.isNotEmpty) ? orderNumber! : orderId;

  @override
  List<Object?> get props => [
    orderId,
    orderNumber,
    sourceType,
    orderStatus,
    financialStatus,
    creditedAt,
    netAmount,
    productPrice,
    discountAmount,
    discountedProductAmount,
    shippingTotal,
    sellerServiceFee,
    hasRefundAdjustment,
  ];
}

/// One page of ledger-derived seller earnings.
class SellerEarningsHistoryPage extends Equatable {
  final List<SellerEarningRecord> items;

  /// Offset for the next page, or null when this is the last page.
  final int? nextOffset;

  const SellerEarningsHistoryPage({required this.items, this.nextOffset});

  bool get hasMore => nextOffset != null;

  @override
  List<Object?> get props => [items, nextOffset];
}
