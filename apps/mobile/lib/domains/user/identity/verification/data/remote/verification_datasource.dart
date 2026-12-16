/// Global User Verification API Datasource (Go Backend)
///
/// Uses the canonical user-scoped verification endpoints.
library;

import 'package:hishumi/core/api/api_client.dart';

/// Verification status DTO from backend canonical response.
///
/// Backend shape: GET /api/v1/verification/status
///   { "status": "<8-state-lifecycle>", "user_id": "...",
///     "submitted_at": "...", "reviewed_at": "...", "reason": "...",
///     "documents": [{ "status": "<derived from the lifecycle>" }, ...] }
class VerificationStatusDto {
  /// Canonical 8-state lifecycle value (see UserVerificationStatus entity).
  final String status;
  final String? submittedAt;
  final String? reviewedAt;
  final String? reason;
  final List<Map<String, dynamic>> documents;

  const VerificationStatusDto({
    required this.status,
    this.submittedAt,
    this.reviewedAt,
    this.reason,
    this.documents = const [],
  });

  factory VerificationStatusDto.fromJson(Map<String, dynamic> json) {
    final rawStatus = json['status'];
    if (rawStatus is! String || rawStatus.trim().isEmpty) {
      throw FormatException(
        'verification status response is missing a status value',
      );
    }

    final rawDocuments = json['documents'];
    if (rawDocuments != null && rawDocuments is! List) {
      throw FormatException('verification documents must be a list');
    }
    final documents = <Map<String, dynamic>>[];
    for (final doc in (rawDocuments as List<dynamic>? ?? const [])) {
      if (doc is! Map<String, dynamic>) {
        throw FormatException('verification document must be an object');
      }
      documents.add(<String, dynamic>{
        'id': doc['id'],
        'document_type': doc['document_type'],
        // Derived by the backend from the user verification lifecycle
        // (the single review authority). Documents have no independent
        // stored review status.
        'status': doc['status'],
        'submitted_at': doc['submitted_at'],
      });
    }

    return VerificationStatusDto(
      status: rawStatus,
      submittedAt: json['submitted_at'] as String?,
      reviewedAt: json['reviewed_at'] as String?,
      reason: json['reason'] as String?,
      documents: documents,
    );
  }
}

/// Request upload URL from the backend (KYC documents).
///
/// POST /verification/documents/upload-url
/// Returns a short-lived presigned PUT URL and the backend-assigned storage_key.
class UploadURLRequest {
  final String documentType; // 'identity_ktp' or 'identity_selfie'
  final String contentType; // 'image/jpeg', 'image/png', or 'image/webp'

  const UploadURLRequest({
    required this.documentType,
    required this.contentType,
  });

  Map<String, dynamic> toJson() => {
    'document_type': documentType,
    'content_type': contentType,
  };
}

/// Backend response for upload URL request.
class UploadURLResponse {
  final String storageKey;
  final String uploadUrl;
  final String expiresAt;

  const UploadURLResponse({
    required this.storageKey,
    required this.uploadUrl,
    required this.expiresAt,
  });

  factory UploadURLResponse.fromJson(Map<String, dynamic> json) {
    final data = json['data'] as Map<String, dynamic>? ?? json;
    return UploadURLResponse(
      storageKey: data['storage_key'] as String,
      uploadUrl: data['upload_url'] as String,
      expiresAt: data['expires_at'] as String? ?? '',
    );
  }
}

/// Submit KYC request DTO
///
/// KYC scope (owner decision): KTP + selfie only.
/// Both documents must be uploaded via /verification/documents/upload-url
/// before calling this endpoint. Pass storage_key values returned by that endpoint.
/// No document URLs are accepted — admin reads use presigned GET URLs.
class SubmitKYCRequest {
  final String fullName;
  final String nationalId;
  final String ktpStorageKey;
  final String selfieStorageKey;

  const SubmitKYCRequest({
    required this.fullName,
    required this.nationalId,
    required this.ktpStorageKey,
    required this.selfieStorageKey,
  });

  Map<String, dynamic> toJson() {
    return {
      'full_name': fullName,
      'national_id': nationalId,
      'ktp_storage_key': ktpStorageKey,
      'selfie_storage_key': selfieStorageKey,
    };
  }
}

/// Submit KYC response DTO
class SubmitKYCResponse {
  final String userStatus;
  final String message;

  const SubmitKYCResponse({required this.userStatus, required this.message});

  factory SubmitKYCResponse.fromJson(Map<String, dynamic> json) {
    final data = json['data'] as Map<String, dynamic>? ?? json;
    return SubmitKYCResponse(
      userStatus: data['user_status'] as String? ?? 'pending_review',
      message: data['message'] as String? ?? json['message'] as String? ?? '',
    );
  }
}

/// Verification V2 Datasource
///
/// API Endpoints:
/// - GET  /verification/status
/// - POST /verification/submit
class VerificationDatasource {
  final ApiClient _apiClient;

  VerificationDatasource(this._apiClient);

  /// Get verification status.
  ///
  /// GET /verification/status
  ///
  /// The canonical backend returns HTTP 200 with `status = not_submitted`
  /// when no lifecycle row exists. A 404, transport error, or malformed
  /// envelope is therefore a real failure, never a business status.
  Future<VerificationStatusDto> getVerificationStatus() async {
    final response = await _apiClient.get<Map<String, dynamic>>(
      '/verification/status',
    );

    final data = response.data?['data'];
    if (data is! Map<String, dynamic>) {
      throw FormatException(
        'verification status response is missing its data envelope',
      );
    }
    return VerificationStatusDto.fromJson(data);
  }

  /// Request a presigned PUT URL for a KYC document.
  ///
  /// POST /verification/documents/upload-url
  Future<UploadURLResponse> requestUploadURL(UploadURLRequest request) async {
    final response = await _apiClient.post<Map<String, dynamic>>(
      '/verification/documents/upload-url',
      data: request.toJson(),
    );
    if (response.data != null) {
      return UploadURLResponse.fromJson(response.data!);
    }
    throw Exception('Failed to get upload URL');
  }

  /// Submit KYC documents (KTP + selfie atomically)
  ///
  /// POST /verification/submit
  Future<SubmitKYCResponse> submitKYC(SubmitKYCRequest request) async {
    final response = await _apiClient.post<Map<String, dynamic>>(
      '/verification/submit',
      data: request.toJson(),
    );

    if (response.data != null) {
      return SubmitKYCResponse.fromJson(response.data!);
    }
    throw Exception('Failed to submit KYC documents');
  }
}
