import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_application.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/repositories/i_discount_repository.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/use_cases/create_discount_use_case.dart';

class _Repo implements IDiscountRepository {
  Discount? created;

  @override
  Future<Result<Discount>> getDiscountByCode(String code) async =>
      Result.error('not found');
  @override
  Future<Result<List<Discount>>> getSellerDiscounts(String sellerId) async =>
      Result.success(const []);
  @override
  Future<Result<DiscountApplication>> validateDiscountCode({
    required String code,
    required String sourceType,
    required String sourceId,
    required int quantity,
  }) async => Result.error('unused');
  @override
  Future<Result<Discount>> createDiscount(Discount discount) async {
    created = discount;
    return Result.success(discount);
  }

  @override
  Future<Result<Discount>> updateDiscount(
    Discount discount, {
    required bool includeStatus,
  }) async => Result.error('unused');
  @override
  Future<Result<void>> deleteDiscount(String discountId) async =>
      Result.success(null);
}

CreateDiscountParams _params(String code) => CreateDiscountParams(
  code: code,
  description: 'Weekend',
  type: DiscountType.percentage,
  value: 10,
  minPurchase: 0,
  appliesTo: DiscountAppliesTo.forSale,
  sellerId: 'seller-1',
  validUntil: DateTime(2099),
  createdBy: 'seller-1',
);

void main() {
  test(
    'create forwards the code unchanged (backend is the canonical authority)',
    () async {
      final repo = _Repo();
      final result = await CreateDiscountUseCase(repo)(_params('save10'));

      expect(result.isSuccess, isTrue);
      // The domain no longer normalizes; the backend uppercases on write. This
      // locks the boundary so a second, divergent client normalization cannot
      // creep back in unnoticed.
      expect(repo.created!.code, 'save10');
    },
  );
}
