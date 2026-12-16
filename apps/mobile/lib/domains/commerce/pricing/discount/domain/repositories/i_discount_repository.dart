import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_application.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';

/// Repository interface untuk Discount.
abstract class IDiscountRepository {
  Future<Result<Discount>> getDiscountByCode(String code);

  Future<Result<List<Discount>>> getSellerDiscounts(String sellerId);

  /// Validate a discount code against the backend authority.
  ///
  /// The backend resolves seller and product subtotal from the sale-surface
  /// identity; the client never supplies money or seller identity.
  Future<Result<DiscountApplication>> validateDiscountCode({
    required String code,
    required String sourceType,
    required String sourceId,
    required int quantity,
  });

  Future<Result<Discount>> createDiscount(Discount discount);

  /// Updates a discount. [includeStatus] is REQUIRED: false for a regular edit
  /// (the stored active status is preserved by the backend) and true for an
  /// explicit activation/deactivation action.
  Future<Result<Discount>> updateDiscount(
    Discount discount, {
    required bool includeStatus,
  });

  Future<Result<void>> deleteDiscount(String discountId);
}
