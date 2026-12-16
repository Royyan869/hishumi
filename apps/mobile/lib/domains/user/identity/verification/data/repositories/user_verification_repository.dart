/// Global User Verification (KYC) Repository
///
/// Uses the canonical user-scoped verification API.
/// State model uses the canonical 8-state UserVerificationStatus entity.
library;

import 'package:hishumi/core/api/api_failure.dart';
import 'package:dio/dio.dart';
import 'package:hishumi/core/api/exceptions/api_exception.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'package:hishumi/domains/user/identity/verification/data/remote/verification_datasource.dart';
import 'package:hishumi/domains/user/identity/verification/domain/entities/user_verification_status.dart';

/// Global user verification data — wraps the canonical lifecycle status.
class UserVerificationData {
  final UserVerificationStatus status;
  final String? rejectionReason;
  final List<Map<String, dynamic>> documents;

  const UserVerificationData({
    required this.status,
    this.rejectionReason,
    this.documents = const [],
  });

  /// Parse from backend DTO. An unrecognized status is a contract error, not
  /// `not_submitted`.
  factory UserVerificationData.fromDto(VerificationStatusDto dto) {
    final status = UserVerificationStatusExtension.tryParse(dto.status);
    if (status == null) {
      throw FormatException(
        'Unrecognized user verification status: ${dto.status}',
      );
    }
    return UserVerificationData(
      status: status,
      rejectionReason: dto.reason,
      documents: dto.documents,
    );
  }
}

/// Repository for global user verification operations.
class UserVerificationRepository {
  final VerificationDatasource _datasource;
  final ILoggerService _logger;

  UserVerificationRepository({
    required VerificationDatasource datasource,
    required ILoggerService logger,
  }) : _datasource = datasource,
       _logger = logger;

  /// Get global user verification status.
  ///
  /// Only a successful HTTP 200 with a recognized lifecycle status is a
  /// business result. Transport, HTTP, envelope, and unknown-status failures
  /// are errors.
  Future<Result<UserVerificationData>> getVerificationStatus() async {
    try {
      _logger.info('Getting user verification status');

      final dto = await _datasource.getVerificationStatus();
      return Result.success(UserVerificationData.fromDto(dto));
    } on DioException catch (e, stackTrace) {
      final apiEx = e.error is ApiException ? e.error as ApiException : null;
      _logger.error(
        'Failed to get verification status',
        extra: {'error': e.toString(), 'code': apiEx?.code},
        stackTrace: stackTrace,
      );
      if (apiEx != null) {
        return Result.error(
          apiEx.message,
          code: apiEx.code,
          statusCode: apiEx.statusCode,
        );
      }
      return Result.error(ApiFailure.unknown.name);
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to get verification status',
        extra: {'error': e.toString()},
        stackTrace: stackTrace,
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  /// Submit KYC documents (KTP + selfie atomically)
  Future<Result<void>> submitKYC({
    required String fullName,
    required String nationalId,
    required String ktpStorageKey,
    required String selfieStorageKey,
  }) async {
    try {
      // Never log NIK or full name. Log only that a submission started.
      _logger.info('Submitting KYC documents');

      final request = SubmitKYCRequest(
        fullName: fullName,
        nationalId: nationalId,
        ktpStorageKey: ktpStorageKey,
        selfieStorageKey: selfieStorageKey,
      );

      await _datasource.submitKYC(request);

      _logger.info('KYC documents submitted successfully');
      return Result.success(null);
    } on DioException catch (e, stackTrace) {
      // Preserve the machine-readable error code so the call site can react
      // to known codes like EMAIL_VERIFICATION_REQUIRED / ACCOUNT_SUSPENDED /
      // ACCOUNT_BANNED / MISSING_REQUIREMENTS.
      final apiEx = e.error is ApiException ? e.error as ApiException : null;
      _logger.error(
        'Failed to submit KYC documents',
        extra: {'error': e.toString(), 'code': apiEx?.code},
        stackTrace: stackTrace,
      );
      if (apiEx != null) {
        return Result.error(
          apiEx.message,
          code: apiEx.code,
          statusCode: apiEx.statusCode,
        );
      }
      return Result.error(ApiFailure.unknown.name);
    } catch (e, stackTrace) {
      _logger.error(
        'Failed to submit KYC documents',
        extra: {'error': e.toString()},
        stackTrace: stackTrace,
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  /// Delete verification document
  Future<Result<void>> deleteDocument(String documentId) async {
    _logger.warning(
      'Delete verification document is unsupported by backend contract',
      extra: {'documentId': documentId},
    );
    throw UnsupportedError(
      'Deleting verification documents is not supported by backend contract.',
    );
  }
}
