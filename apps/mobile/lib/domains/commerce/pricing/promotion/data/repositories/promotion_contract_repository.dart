library;

import 'package:dio/dio.dart';
import 'package:hishumi/core/api/api_failure.dart';
import 'package:hishumi/core/api/api.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/promotion_contract_dto.dart';
import 'package:uuid/uuid.dart';

abstract class PromotionContractRepository {
  /// UUID v4 generator for submission idempotency keys.
  static const _uuid = Uuid();

  /// Generates one idempotency key for one campaign-submission intent.
  ///
  /// The caller owns the lifetime: it must reuse the SAME key for every retry
  /// of that intent and mint a NEW key when the payload changes, so a lost or
  /// ambiguous response can never turn into a duplicate campaign. The key is
  /// sent as the `Idempotency-Key` header on POST /promotions/contracts.
  static String newIdempotencyKey() => _uuid.v4();

  Future<Result<PromotionContractListDto>> listMyContracts();
  Future<Result<PromotionContractDto>> getContract(String contractId);
  Future<Result<PromotionContractDto>> createContract({
    required String kind,
    required int budgetRupiah,
    required int durationDays,
    required List<String> cityIds,
    required bool nationwide,
    required List<PromotionTargetDto> targets,
    PromotionCreativeInputDto? creative,
    required String idempotencyKey,
  });

  /// GET /promotions/credit â€” seller's Kredit Promosi projection.
  Future<Result<PromotionCreditDto>> getCredit();

  /// POST /promotions/contracts/preview-funding â€” server-authoritative funding
  /// preview before creating the contract.
  Future<Result<PromotionFundingPreviewDto>> previewFunding({
    required String kind,
    required int budgetRupiah,
    required int durationDays,
    required List<String> cityIds,
    required bool nationwide,
    required List<PromotionTargetDto> targets,
    PromotionCreativeInputDto? creative,
  });

  /// GET /promotions/contracts/:id/funding â€” immutable amount due, billing id,
  /// deadline, and backend-computed payment methods.
  Future<Result<PromotionFundingDto>> getFunding(String contractId);

  /// POST /payments/billing â€” initiate payment for the existing billing
  /// obligation. The billing amount is server-owned; the client only sends the
  /// billing id and selected method code.
  Future<Result<PromotionBillingPaymentDto>> initiateBillingPayment({
    required String billingId,
    required String paymentMethodCode,
  });

  Future<Result<void>> finalizeContract(String contractId);

  /// POST /promotions/contracts/:id/cancel — seller withdraw of a
  /// cancellable campaign (backend `can_cancel`: pending_review/prepared).
  /// The response carries no contract; the caller must re-read backend truth
  /// (no optimistic status mutation).
  Future<Result<void>> cancelContract(String contractId);

  /// POST /promotions/contracts/:id/pause â€” freezes delivery.
  ///
  /// While paused nothing is delivered, no billable impression is produced, and
  /// the purchased delivery window is NOT consumed. Ownership and the
  /// active-only transition are enforced by the backend.
  Future<Result<void>> pauseContract(String contractId);

  /// POST /promotions/contracts/:id/resume â€” restores delivery.
  ///
  /// The backend re-validates every delivery precondition (seller governance,
  /// promoted object operability, remaining allocation, remaining window) and
  /// shifts `planned_finish` by the total paused duration. A refusal is
  /// surfaced as `PROMOTION_RESUME_INELIGIBLE`; it never auto-finalizes.
  Future<Result<void>> resumeContract(String contractId);

  /// GET /promotions/contracts/:id/targets â€” the canonical persisted rolling
  /// queue (read projection; the backend owns the queue).
  Future<Result<PromotionTargetListDto>> listTargets(String contractId);

  /// POST /promotions/contracts/:id/targets â€” appends one target to an existing
  /// promotion's queue (refill). Queue mutation only: it never creates a
  /// promotion, funding intent, or payment.
  Future<Result<PromotionContractTargetDto>> addTarget({
    required String contractId,
    required String targetType,
    required String targetId,
  });

  /// DELETE /promotions/contracts/:id/targets/:targetId â€” removes one target
  /// from an existing promotion's queue.
  Future<Result<void>> removeTarget({
    required String contractId,
    required String targetId,
  });
}

class PromotionContractRepositoryImpl implements PromotionContractRepository {
  final ApiClient _apiClient;
  PromotionContractRepositoryImpl(this._apiClient);

  @override
  Future<Result<PromotionContractListDto>> listMyContracts() async {
    try {
      final res = await _apiClient.get('/promotions/contracts');
      final data = res.data?['data'] as Map<String, dynamic>?;
      if (data == null) return Result.error(ApiFailure.invalidResponse.name);
      return Result.success(PromotionContractListDto.fromJson(data));
    } on ApiException catch (e) {
      return Result.error(e.message);
    } catch (e) {
      return Result.error(e.toString());
    }
  }

  @override
  Future<Result<PromotionContractDto>> getContract(String contractId) async {
    try {
      final res = await _apiClient.get('/promotions/contracts/$contractId');
      final data = res.data?['data']?['contract'] as Map<String, dynamic>?;
      if (data == null) return Result.error(ApiFailure.invalidResponse.name);
      return Result.success(PromotionContractDto.fromJson(data));
    } on ApiException catch (e) {
      return Result.error(e.message);
    } catch (e) {
      return Result.error(e.toString());
    }
  }

  @override
  Future<Result<PromotionContractDto>> createContract({
    required String kind,
    required int budgetRupiah,
    required int durationDays,
    required List<String> cityIds,
    required bool nationwide,
    required List<PromotionTargetDto> targets,
    PromotionCreativeInputDto? creative,
    required String idempotencyKey,
  }) async {
    try {
      final req = CreatePromotionContractRequestDto(
        kind: kind,
        budgetRupiah: budgetRupiah,
        durationDays: durationDays,
        cityIds: cityIds,
        nationwide: nationwide,
        targets: targets,
        creative: creative,
      );
      // The Idempotency-Key header is mandatory: the backend rejects a submit
      // without it (400 IDEMPOTENCY_KEY_REQUIRED) and replays the same key
      // with the same payload to the same campaign. The key is supplied by the
      // caller per submission intent — this method never mints one, so a retry
      // of the same intent always carries the same key.
      final res = await _apiClient.post(
        '/promotions/contracts',
        data: req.toJson(),
        options: Options(
          headers: {'Idempotency-Key': idempotencyKey},
        ),
      );
      final data = res.data?['data']?['contract'] as Map<String, dynamic>?;
      if (data == null) return Result.error(ApiFailure.invalidResponse.name);
      return Result.success(PromotionContractDto.fromJson(data));
    } on ApiException catch (e) {
      // Preserve the machine-readable code (notably IDEMPOTENCY_CONFLICT on
      // 409) so the caller can branch on it instead of treating it as a
      // generic network failure.
      return _apiError(e);
    } catch (e) {
      return Result.error(e.toString());
    }
  }

  @override
  Future<Result<PromotionCreditDto>> getCredit() async {
    try {
      final res = await _apiClient.get('/promotions/credit');
      final data = res.data?['data'] as Map<String, dynamic>?;
      if (data == null) return Result.error(ApiFailure.invalidResponse.name);
      return Result.success(PromotionCreditDto.fromJson(data));
    } on ApiException catch (e) {
      return _apiError(e);
    } catch (e) {
      return Result.error(e.toString());
    }
  }

  @override
  Future<Result<PromotionFundingPreviewDto>> previewFunding({
    required String kind,
    required int budgetRupiah,
    required int durationDays,
    required List<String> cityIds,
    required bool nationwide,
    required List<PromotionTargetDto> targets,
    PromotionCreativeInputDto? creative,
  }) async {
    try {
      final req = CreatePromotionContractRequestDto(
        kind: kind,
        budgetRupiah: budgetRupiah,
        durationDays: durationDays,
        cityIds: cityIds,
        nationwide: nationwide,
        targets: targets,
        creative: creative,
      );
      final res = await _apiClient.post(
        '/promotions/contracts/preview-funding',
        data: req.toJson(),
      );
      final data = res.data?['data']?['preview'] as Map<String, dynamic>?;
      if (data == null) return Result.error(ApiFailure.invalidResponse.name);
      return Result.success(PromotionFundingPreviewDto.fromJson(data));
    } on ApiException catch (e) {
      return _apiError(e);
    } catch (e) {
      return Result.error(e.toString());
    }
  }

  @override
  Future<Result<PromotionFundingDto>> getFunding(String contractId) async {
    try {
      final res = await _apiClient.get(
        '/promotions/contracts/$contractId/funding',
      );
      final data = res.data?['data']?['funding'] as Map<String, dynamic>?;
      if (data == null) return Result.error(ApiFailure.invalidResponse.name);
      return Result.success(PromotionFundingDto.fromJson(data));
    } on ApiException catch (e) {
      return _apiError(e);
    } catch (e) {
      return Result.error(e.toString());
    }
  }

  @override
  Future<Result<PromotionBillingPaymentDto>> initiateBillingPayment({
    required String billingId,
    required String paymentMethodCode,
  }) async {
    try {
      final res = await _apiClient.post(
        '/payments/billing',
        data: {
          'billing_id': billingId,
          'payment_method_code': paymentMethodCode,
        },
      );
      final data = res.data?['data'] as Map<String, dynamic>?;
      if (data == null) return Result.error(ApiFailure.invalidResponse.name);
      return Result.success(PromotionBillingPaymentDto.fromJson(data));
    } on ApiException catch (e) {
      return _apiError(e);
    } catch (e) {
      return Result.error(e.toString());
    }
  }

  /// Preserves the backend's machine-readable code and HTTP status.
  Result<T> _apiError<T>(ApiException e) =>
      Result.error(e.message, code: e.code, statusCode: e.statusCode);

  @override
  Future<Result<void>> finalizeContract(String contractId) async {
    return _lifecycleAction('/promotions/contracts/$contractId/finalize');
  }

  @override
  Future<Result<void>> cancelContract(String contractId) async {
    return _lifecycleAction('/promotions/contracts/$contractId/cancel');
  }

  @override
  Future<Result<void>> pauseContract(String contractId) async {
    return _lifecycleAction('/promotions/contracts/$contractId/pause');
  }

  @override
  Future<Result<void>> resumeContract(String contractId) async {
    return _lifecycleAction('/promotions/contracts/$contractId/resume');
  }

  /// One owner lifecycle mutation. The backend's machine-readable rejection
  /// code (PROMOTION_NOT_PAUSABLE / PROMOTION_NOT_RESUMABLE /
  /// PROMOTION_RESUME_INELIGIBLE / PROMOTION_ALREADY_FINALIZED) and HTTP status
  /// are preserved so the UI can explain the real reason.
  Future<Result<void>> _lifecycleAction(String path) async {
    try {
      await _apiClient.post(path);
      return Result.success(null);
    } on ApiException catch (e) {
      return _apiError(e);
    } catch (e) {
      return Result.error(e.toString());
    }
  }

  @override
  Future<Result<PromotionTargetListDto>> listTargets(String contractId) async {
    try {
      final res = await _apiClient.get(
        '/promotions/contracts/$contractId/targets',
      );
      final data = res.data?['data'] as Map<String, dynamic>?;
      if (data == null) return Result.error(ApiFailure.invalidResponse.name);
      return Result.success(PromotionTargetListDto.fromJson(data));
    } on ApiException catch (e) {
      return _apiError(e);
    } catch (e) {
      return Result.error(e.toString());
    }
  }

  @override
  Future<Result<PromotionContractTargetDto>> addTarget({
    required String contractId,
    required String targetType,
    required String targetId,
  }) async {
    try {
      final res = await _apiClient.post(
        '/promotions/contracts/$contractId/targets',
        data: {'target_type': targetType, 'target_id': targetId},
      );
      final data = res.data?['data']?['target'] as Map<String, dynamic>?;
      if (data == null) return Result.error(ApiFailure.invalidResponse.name);
      return Result.success(PromotionContractTargetDto.fromJson(data));
    } on ApiException catch (e) {
      return _apiError(e);
    } catch (e) {
      return Result.error(e.toString());
    }
  }

  @override
  Future<Result<void>> removeTarget({
    required String contractId,
    required String targetId,
  }) async {
    try {
      await _apiClient.delete(
        '/promotions/contracts/$contractId/targets/$targetId',
      );
      return Result.success(null);
    } on ApiException catch (e) {
      return _apiError(e);
    } catch (e) {
      return Result.error(e.toString());
    }
  }
}
