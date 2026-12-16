import 'package:equatable/equatable.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';

/// Backend-authoritative result of applying a promo code to a product context.
///
/// This is NOT an order pricing model. It only carries the product-price facts
/// the backend returned for a validated discount:
///
///   P  = subtotal (unit price × quantity, before discount)
///   D  = discount amount
///   PD = discounted product amount (P − D)
///
/// Shipping and payment fees are deliberately absent: promo eligibility never
/// depends on them, and the final order total remains the pricing token's job.
class DiscountApplication extends Equatable {
  final Discount discount;
  final int unitPrice;
  final int quantity;
  final int subtotal;
  final int discountAmount;
  final int discountedProductAmount;

  const DiscountApplication({
    required this.discount,
    required this.unitPrice,
    required this.quantity,
    required this.subtotal,
    required this.discountAmount,
    required this.discountedProductAmount,
  });

  DiscountApplication withPricing({
    required int unitPrice,
    required int quantity,
    required int subtotal,
    required int discountAmount,
    required int discountedProductAmount,
  }) {
    return DiscountApplication(
      discount: discount,
      unitPrice: unitPrice,
      quantity: quantity,
      subtotal: subtotal,
      discountAmount: discountAmount,
      discountedProductAmount: discountedProductAmount,
    );
  }

  @override
  List<Object?> get props => [
    discount,
    unitPrice,
    quantity,
    subtotal,
    discountAmount,
    discountedProductAmount,
  ];
}
