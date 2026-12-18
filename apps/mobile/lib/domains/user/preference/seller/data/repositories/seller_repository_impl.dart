/// Seller Repository Implementation
///
/// Implements repository interface using remote datasource and mappers.
/// NO FALLBACK LOGIC - all data comes from backend API.
library;

import 'package:hishumi/core/common/result.dart';

import '../../domain/entities/seller_analytics_read.dart';
import '../../domain/entities/seller_earning_history.dart';
import '../../domain/entities/seller_performance.dart';
import '../../domain/entities/seller_earnings.dart';
import '../../domain/entities/seller_subscription.dart';
import '../../domain/entities/seller_subscription_payment_methods.dart';
import '../../domain/entities/withdrawal.dart';
import '../../domain/repositories/seller_repository.dart';
import '../dto/seller_analytics_dto.dart';
import '../dto/seller_earning_history_dto.dart';
import '../dto/withdraw_dto.dart';
import '../mappers/seller_mapper.dart';
import '../mappers/withdraw_mapper.dart';
import '../remote/seller_remote_datasource.dart';

/// Seller Repository Implementation
///
Result<T> _fail<T>(WithdrawFailure failure) =>
    Result.error(failure.name, code: failure.name);

class SellerRepositoryImpl implements SellerRepository {
  final SellerRemoteDatasource _remoteDatasource;

  SellerRepositoryImpl({required SellerRemoteDatasource remoteDatasource})
    : _remoteDatasource = remoteDatasource;

  // ============================================
  // ANALYTICS
  // ============================================

  @override
  Future<Result<SellerAnalytics>> getAnalytics(String sellerId) async {
    try {
      final json = await _remoteDatasource.getAnalytics();
      final dto = SellerAnalyticsDto.fromJson(json);
      return Result.success(
        SellerAnalytics(summary: dto.summary, products: dto.products),
      );
    } catch (e) {
      return _fail(WithdrawFailure.loadFailed);
    }
  }

  // ============================================
  // PERFORMANCE
  // ============================================

  @override
  Future<Result<SellerPerformance>> getPerformance(String sellerId) async {
    try {
      final perfJson = await _remoteDatasource.getPerformance(sellerId);
      return Result.success(
        SellerPerformanceMapper.toEntity(sellerId: sellerId, json: perfJson),
      );
    } catch (e) {
      return _fail(WithdrawFailure.loadFailed);
    }
  }

  // ============================================
  // EARNINGS
  // ============================================

  @override
  Future<Result<SellerEarnings>> getEarnings(String sellerId) async {
    try {
      final apiModel = await _remoteDatasource.getEarnings(sellerId);
      final earnings = SellerEarningsMapper.fromApiModel(
        sellerId: sellerId,
        apiModel: apiModel,
      );
      return Result.success(earnings);
    } catch (e) {
      return _fail(WithdrawFailure.loadFailed);
    }
  }

  @override
  Future<Result<SellerEarningsHistoryPage>> getEarningsHistory({
    int limit = 20,
    int offset = 0,
  }) async {
    try {
      final json = await _remoteDatasource.getEarningsHistory(
        limit: limit,
        offset: offset,
      );
      return Result.success(SellerEarningsHistoryDto.fromJson(json).toEntity());
    } catch (e) {
      return _fail(WithdrawFailure.loadFailed);
    }
  }

  @override
  Future<Result<SellerEarningRecord>> getEarningDetail(String orderId) async {
    try {
      final json = await _remoteDatasource.getEarningDetail(orderId);
      return Result.success(SellerEarningRecordDto.fromJson(json).toEntity());
    } catch (e) {
      return _fail(WithdrawFailure.loadFailed);
    }
  }

  @override
  Future<Result<List<WithdrawalRecord>>> getWithdrawalHistory({
    required String sellerId,
    int limit = 20,
    int offset = 0,
  }) async {
    try {
      // GET /withdraw/history — auth-scoped, no sellerId param needed.
      final responseJson = await _remoteDatasource.getWithdrawHistory();
      final withdrawalsList = responseJson['withdrawals'] as List<dynamic>;

      final withdrawals = withdrawalsList.map((item) {
        final json = item as Map<String, dynamic>;
        return WithdrawalRecord(
          id: json['withdrawal_id'] as String,
          amount: (json['amount'] as num).toDouble(),
          feeAmount: (json['fee_amount'] as num?)?.toDouble() ?? 0.0,
          totalDebitAmount:
              (json['total_debit_amount'] as num?)?.toDouble() ??
              ((json['amount'] as num).toDouble() +
                  ((json['fee_amount'] as num?)?.toDouble() ?? 0.0)),
          withdrawalDate:
              DateTime.tryParse(
                json['requested_at'] as String? ??
                    json['created_at'] as String? ??
                    '',
              ) ??
              DateTime.fromMillisecondsSinceEpoch(0),
          status: _parseWithdrawalRecordStatus(
            json['status'] as String? ?? 'REQUESTED',
          ),
          bankAccount: null, // not included in /withdraw/history response
        );
      }).toList();

      return Result.success(withdrawals);
    } catch (e) {
      return _fail(WithdrawFailure.historyLoadFailed);
    }
  }

  WithdrawalRecordStatus _parseWithdrawalRecordStatus(String status) {
    switch (status.toUpperCase()) {
      case 'SETTLED':
      case 'COMPLETED':
        return WithdrawalRecordStatus.success;
      case 'FAILED':
      case 'FAILED_FINAL':
      case 'FAILED_RETRYABLE':
        return WithdrawalRecordStatus.failed;
      default:
        return WithdrawalRecordStatus.pending;
    }
  }

  @override
  Future<SellerSubscriptionPaymentMethods>
  getSubscriptionPaymentMethods() async {
    final dto = await _remoteDatasource.getSubscriptionPaymentMethods();
    return SellerSubscriptionPaymentMethods(
      principalAmount: dto.principalAmount,
      currency: dto.currency,
      methods: dto.methods
          .map(
            (m) => SellerSubscriptionPaymentMethod(
              methodCode: m.methodCode,
              displayName: m.displayName,
              serviceFeeAmount: m.serviceFeeAmount,
              grossAmount: m.grossAmount,
              feeDisclosure: m.feeDisclosure,
            ),
          )
          .toList(),
    );
  }

  @override
  Future<Map<String, dynamic>> initiateSubscriptionPayment({
    required String paymentMethodCode,
  }) {
    // Passes the canonical ApiException through unchanged so screens can keep
    // distinguishing NO_ACTIVE_CONFIG from a transport failure.
    return _remoteDatasource.initiateSubscriptionPayment(
      paymentMethodCode: paymentMethodCode,
    );
  }

  // ============================================
  // SUBSCRIPTION
  // ============================================

  @override
  Future<Result<SellerSubscription>> getSubscription(String sellerId) async {
    try {
      final json = await _remoteDatasource.getSubscription(sellerId);

      final isActive =
          json['is_active'] as bool? ?? json['isActive'] as bool? ?? false;
      final yearlyFee =
          (json['yearly_fee'] as num?)?.toDouble() ??
          (json['yearlyFee'] as num?)?.toDouble() ??
          0.0;
      final startDateRaw =
          json['start_date'] as String? ??
          json['startDate'] as String? ??
          DateTime.now().toIso8601String();
      final expiryDateRaw =
          json['expiry_date'] as String? ??
          json['expiryDate'] as String? ??
          DateTime.now().toIso8601String();
      final paymentID =
          json['payment_id'] as String? ?? json['paymentId'] as String? ?? '';
      final createdAtRaw =
          json['created_at'] as String? ??
          json['createdAt'] as String? ??
          DateTime.now().toIso8601String();
      final lastRenewalRaw =
          json['last_renewal_date'] as String? ??
          json['lastRenewalDate'] as String?;

      return Result.success(
        SellerSubscription(
          isActive: isActive,
          yearlyFee: yearlyFee,
          startDate: DateTime.parse(startDateRaw),
          expiryDate: DateTime.parse(expiryDateRaw),
          status: _parseSubscriptionStatus(json['status'] as String?),
          paymentId: paymentID,
          createdAt: DateTime.parse(createdAtRaw),
          lastRenewalDate: lastRenewalRaw != null
              ? DateTime.parse(lastRenewalRaw)
              : null,
        ),
      );
    } catch (e) {
      return _fail(WithdrawFailure.loadFailed);
    }
  }

  SubscriptionStatus _parseSubscriptionStatus(String? status) {
    return SubscriptionStatusExtension.parse(status);
  }

  // ============================================
  // WITHDRAWAL
  // ============================================

  @override
  Future<Result<WithdrawResult>> requestWithdraw(
    WithdrawRequest request,
  ) async {
    try {
      if (!request.isValid) {
        if (request.isBelowMin) {
          return _fail(WithdrawFailure.belowMinimum);
        }
        if (request.exceedsMax) {
          return _fail(WithdrawFailure.aboveMaximum);
        }
        return _fail(WithdrawFailure.invalidAmount);
      }

      // Convert request to DTO
      final requestDto = WithdrawalMapper.requestToDto(request);

      // Call remote datasource
      final responseJson = await _remoteDatasource.requestWithdraw(
        requestDto.amount,
      );

      // Parse response
      final responseDto = WithdrawResponseDto.fromJson(responseJson);

      // Convert to result
      final result = WithdrawalMapper.responseToResult(responseDto);

      return Result.success(result);
    } catch (e) {
      // Classify the backend failure into the typed vocabulary.
      final errorStr = e.toString().toLowerCase();
      if (errorStr.contains('insufficient') || errorStr.contains('balance')) {
        return _fail(WithdrawFailure.insufficientBalance);
      }
      if (errorStr.contains('verified')) {
        return _fail(WithdrawFailure.notVerified);
      }
      if (errorStr.contains('bank_account_not_approved') ||
          errorStr.contains('not approved') ||
          errorStr.contains('belum disetujui')) {
        return _fail(WithdrawFailure.bankNotApproved);
      }
      if (errorStr.contains('bank')) {
        return _fail(WithdrawFailure.bankMissing);
      }
      if (errorStr.contains('minimum')) {
        return _fail(WithdrawFailure.belowMinimum);
      }
      if (errorStr.contains('maximum')) {
        return _fail(WithdrawFailure.aboveMaximum);
      }
      return _fail(WithdrawFailure.requestFailed);
    }
  }

  @override
  Future<Result<List<Withdrawal>>> getWithdrawHistory({
    int limit = 100,
    int offset = 0,
  }) async {
    try {
      final responseJson = await _remoteDatasource.getWithdrawHistory(
        limit: limit,
        offset: offset,
      );

      final historyDto = WithdrawHistoryResponseDto.fromJson(responseJson);

      final withdrawals = WithdrawalMapper.fromDtoList(historyDto.withdrawals);

      return Result.success(withdrawals);
    } catch (e) {
      return _fail(WithdrawFailure.historyLoadFailed);
    }
  }
}
