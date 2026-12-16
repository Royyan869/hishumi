/// Seller Earnings History DTO
///
/// Wire contract for GET /api/v1/seller/earnings/history and
/// GET /api/v1/seller/earnings/history/:order_id.
library;

import '../../domain/entities/seller_earning_history.dart';

class SellerEarningsHistoryDto {
  final List<SellerEarningRecord> earnings;
  final int? nextOffset;

  const SellerEarningsHistoryDto({required this.earnings, this.nextOffset});

  factory SellerEarningsHistoryDto.fromJson(Map<String, dynamic> json) {
    final raw = (json['earnings'] as List<dynamic>? ?? const []);
    return SellerEarningsHistoryDto(
      earnings: raw
          .map(
            (item) => SellerEarningRecordDto.fromJson(
              item as Map<String, dynamic>,
            ).toEntity(),
          )
          .toList(),
      nextOffset: (json['next_offset'] as num?)?.toInt(),
    );
  }

  SellerEarningsHistoryPage toEntity() {
    return SellerEarningsHistoryPage(items: earnings, nextOffset: nextOffset);
  }
}

class SellerEarningRecordDto {
  final String orderId;
  final String? orderNumber;
  final String sourceType;
  final String orderStatus;
  final String financialStatus;
  final int creditedAtSeconds;
  final int netAmount;
  final int productPrice;
  final int discountAmount;
  final int discountedProductAmount;
  final int shippingTotal;
  final int sellerServiceFee;
  final bool hasRefundAdjustment;

  const SellerEarningRecordDto({
    required this.orderId,
    this.orderNumber,
    required this.sourceType,
    required this.orderStatus,
    required this.financialStatus,
    required this.creditedAtSeconds,
    required this.netAmount,
    this.productPrice = 0,
    this.discountAmount = 0,
    this.discountedProductAmount = 0,
    this.shippingTotal = 0,
    this.sellerServiceFee = 0,
    this.hasRefundAdjustment = false,
  });

  factory SellerEarningRecordDto.fromJson(Map<String, dynamic> json) {
    return SellerEarningRecordDto(
      orderId: json['order_id'] as String,
      orderNumber: json['order_number'] as String?,
      sourceType: json['source_type'] as String,
      orderStatus: json['status'] as String? ?? '',
      financialStatus: json['financial_status'] as String? ?? 'released',
      creditedAtSeconds: (json['credited_at'] as num?)?.toInt() ?? 0,
      netAmount: (json['net_amount'] as num?)?.toInt() ?? 0,
      productPrice: (json['product_price'] as num?)?.toInt() ?? 0,
      discountAmount: (json['discount_amount'] as num?)?.toInt() ?? 0,
      discountedProductAmount:
          (json['discounted_product_amount'] as num?)?.toInt() ?? 0,
      shippingTotal: (json['shipping_total'] as num?)?.toInt() ?? 0,
      sellerServiceFee: (json['seller_service_fee'] as num?)?.toInt() ?? 0,
      hasRefundAdjustment: json['has_refund_adjustment'] as bool? ?? false,
    );
  }

  SellerEarningRecord toEntity() {
    return SellerEarningRecord(
      orderId: orderId,
      orderNumber: orderNumber,
      sourceType: sourceType,
      orderStatus: orderStatus,
      financialStatus: financialStatus,
      creditedAt: DateTime.fromMillisecondsSinceEpoch(
        creditedAtSeconds * 1000,
        isUtc: true,
      ).toLocal(),
      netAmount: netAmount.toDouble(),
      productPrice: productPrice.toDouble(),
      discountAmount: discountAmount.toDouble(),
      discountedProductAmount: discountedProductAmount.toDouble(),
      shippingTotal: shippingTotal.toDouble(),
      sellerServiceFee: sellerServiceFee.toDouble(),
      hasRefundAdjustment: hasRefundAdjustment,
    );
  }
}
