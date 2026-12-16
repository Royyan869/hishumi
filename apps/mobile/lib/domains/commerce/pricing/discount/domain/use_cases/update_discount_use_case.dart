import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/repositories/i_discount_repository.dart';

/// Use case untuk update discount
///
/// Delegates directly to PUT /api/v1/discounts/{id}.
///
/// The BACKEND is the authority for update rules: once a discount has usage it
/// rejects changes to code/type/value/applies_to/min_purchase, and it preserves
/// the stored active status when `is_active` is omitted. The UI mirrors those
/// rules (read-only fields when currentUsageCount > 0) but is never the
/// enforcement.
///
/// No pre-fetch by ID is performed here — GET /discounts/{id} does not exist.
///
/// [includeStatus] is REQUIRED: false for a regular edit (the backend preserves
/// the stored active status) and true for an explicit activation/deactivation.
class UpdateDiscountUseCase {
  final IDiscountRepository _repository;

  UpdateDiscountUseCase(this._repository);

  Future<Result<Discount>> call(
    Discount updatedDiscount, {
    required bool includeStatus,
  }) async {
    return await _repository.updateDiscount(
      updatedDiscount,
      includeStatus: includeStatus,
    );
  }
}
