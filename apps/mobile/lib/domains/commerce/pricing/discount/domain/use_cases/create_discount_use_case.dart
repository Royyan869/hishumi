/// Create Discount Use Case
library;

import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/repositories/i_discount_repository.dart';

/// Typed create-discount failures. Presentation resolves the message from the
/// catalog; the domain never owns display copy.
enum CreateDiscountFailure {
  codeAlreadyUsed,
  expiryNotFuture,
  percentageOutOfRange,
  amountNotPositive,
  sellerIdRequired,
  unexpected,
}

Result<T> _fail<T>(CreateDiscountFailure failure) =>
    Result.error(failure.name, code: failure.name);

CreateDiscountFailure _failureFromCode(String? code) {
  for (final failure in CreateDiscountFailure.values) {
    if (failure.name == code) return failure;
  }
  return CreateDiscountFailure.unexpected;
}

class CreateDiscountUseCase {
  final IDiscountRepository _repository;

  CreateDiscountUseCase(this._repository);

  Future<Result<Discount>> call(CreateDiscountParams params) async {
    try {
      final existingDiscountResult = await _repository.getDiscountByCode(
        params.code,
      );

      if (existingDiscountResult.isSuccess) {
        final existing = existingDiscountResult.data!;
        if (existing.sellerId == params.sellerId) {
          return _fail(CreateDiscountFailure.codeAlreadyUsed);
        }
      }

      if (params.validUntil.isBefore(DateTime.now())) {
        return _fail(CreateDiscountFailure.expiryNotFuture);
      }

      if (params.type == DiscountType.percentage) {
        if (params.value <= 0 || params.value > 100) {
          return _fail(CreateDiscountFailure.percentageOutOfRange);
        }
      } else if (params.type == DiscountType.flatAmount) {
        if (params.value <= 0) {
          return _fail(CreateDiscountFailure.amountNotPositive);
        }
      }

      if (params.sellerId == null) {
        return _fail(CreateDiscountFailure.sellerIdRequired);
      }

      // The domain does NOT normalize the code: the backend is the canonical
      // authority (uppercase) for every write path. Presentation may still
      // show uppercase for UX, but normalization here would be a redundant,
      // divergent layer.
      final now = DateTime.now();
      final discount = Discount(
        id: '',
        code: params.code,
        description: params.description,
        type: params.type,
        value: params.value,
        minPurchase: params.minPurchase,
        totalUsageLimit: params.totalUsageLimit,
        appliesTo: params.appliesTo,
        sellerId: params.sellerId,
        validUntil: params.validUntil,
        isActive: true,
        currentUsageCount: 0,
        createdAt: now,
        createdBy: params.createdBy,
      );

      final result = await _repository.createDiscount(discount);
      if (result.isSuccess) return result;
      return _fail(_failureFromCode(result.errorCode));
    } catch (_) {
      return _fail(CreateDiscountFailure.unexpected);
    }
  }
}

class CreateDiscountParams {
  final String code;
  final String description;
  final DiscountType type;
  final double value;
  final double minPurchase;
  final int? totalUsageLimit;
  final DiscountAppliesTo appliesTo;
  final String? sellerId;
  final DateTime validUntil;
  final String createdBy;

  const CreateDiscountParams({
    required this.code,
    required this.description,
    required this.type,
    required this.value,
    this.minPurchase = 0.0,
    this.totalUsageLimit,
    required this.appliesTo,
    this.sellerId,
    required this.validUntil,
    required this.createdBy,
  });
}
