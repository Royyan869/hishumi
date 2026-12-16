/// Pricing Snapshot Entity — STRICT MODE READ ONLY
/// Backend source: POST /api/v1/pricing/preview
library;

import 'package:equatable/equatable.dart';

/// Pricing Snapshot — complete pricing breakdown from backend.
///
/// Phase 2E-C3 (2026-06-21): removed stale forSaleId field — backend never returns it.
class PricingSnapshot extends Equatable {
  final String token;
  final DateTime expiresAt;
  final int unitPrice;
  final int quantity;
  final int subtotal;
  final int shippingTotal;
  final int discountAmount;
  final String? discountCode;
  final String? discountType;
  final String? discountValue;
  final int escrowAmount;
  final ShippingSetupInfo? shippingSetup;
  final String addressId;
  final int? originalPrice;
  final int? totalSavings;

  int get totalAmount => escrowAmount;
  bool get hasDiscount => discountAmount > 0;
  bool get isNegotiated =>
      originalPrice != null && originalPrice! > escrowAmount;
  bool get isExpired => DateTime.now().isAfter(expiresAt);
  Duration get timeUntilExpiry =>
      isExpired ? Duration.zero : expiresAt.difference(DateTime.now());

  const PricingSnapshot({
    required this.token,
    required this.expiresAt,
    required this.unitPrice,
    required this.quantity,
    required this.subtotal,
    required this.shippingTotal,
    required this.discountAmount,
    this.discountCode,
    this.discountType,
    this.discountValue,
    required this.escrowAmount,
    this.shippingSetup,
    required this.addressId,
    this.originalPrice,
    this.totalSavings,
  });

  @override
  List<Object?> get props => [
    token,
    expiresAt,
    unitPrice,
    quantity,
    subtotal,
    shippingTotal,
    discountAmount,
    discountCode,
    discountType,
    discountValue,
    escrowAmount,
    shippingSetup,
    addressId,
    originalPrice,
    totalSavings,
  ];

  PricingSnapshot copyWith({
    String? token,
    DateTime? expiresAt,
    int? unitPrice,
    int? quantity,
    int? subtotal,
    int? shippingTotal,
    int? discountAmount,
    String? discountCode,
    String? discountType,
    String? discountValue,
    int? escrowAmount,
    ShippingSetupInfo? shippingSetup,
    String? addressId,
    int? originalPrice,
    int? totalSavings,
  }) {
    return PricingSnapshot(
      token: token ?? this.token,
      expiresAt: expiresAt ?? this.expiresAt,
      unitPrice: unitPrice ?? this.unitPrice,
      quantity: quantity ?? this.quantity,
      subtotal: subtotal ?? this.subtotal,
      shippingTotal: shippingTotal ?? this.shippingTotal,
      discountAmount: discountAmount ?? this.discountAmount,
      discountCode: discountCode ?? this.discountCode,
      discountType: discountType ?? this.discountType,
      discountValue: discountValue ?? this.discountValue,
      escrowAmount: escrowAmount ?? this.escrowAmount,
      shippingSetup: shippingSetup ?? this.shippingSetup,
      addressId: addressId ?? this.addressId,
      originalPrice: originalPrice ?? this.originalPrice,
      totalSavings: totalSavings ?? this.totalSavings,
    );
  }
}

class ShippingSetupInfo extends Equatable {
  final String id;
  final String name;
  final String transportType;

  const ShippingSetupInfo({
    required this.id,
    required this.name,
    required this.transportType,
  });

  @override
  List<Object?> get props => [id, name, transportType];
}
