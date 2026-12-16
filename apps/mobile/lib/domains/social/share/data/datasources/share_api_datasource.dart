// Share API Datasource
// HTTP operations for Share domain - Go Backend API

import 'package:hishumi/core/api/api.dart';

/// Share API Datasource
///
/// Menangani HTTP operations ke backend API untuk share functionality.
/// Isolasi dari domain logic - hanya handle request/response.
class ShareApiDatasource {
  final ApiClient _apiClient;

  ShareApiDatasource(this._apiClient);

  // ==========================================================================
  // Share to Feed Operations (Canonical Share Flow)
  // ==========================================================================

  /// Create a Share to Feed entry via the canonical Share API.
  /// POST /api/v1/shares
  ///
  /// Single resource-agnostic contract for ALL share types.
  /// - target_type is required: content | for_sale | auction | profile
  /// - target_id is the canonical ID of the shared source object
  /// - caption is optional
  /// - Attribution and preview data are server-derived, never client-supplied.
  Future<Map<String, dynamic>> createShare({
    required String targetType,
    required String targetId,
    String? caption,
  }) async {
    final requestData = <String, dynamic>{
      'target_type': targetType,
      'target_id': targetId,
      if (caption != null && caption.isNotEmpty) 'caption': caption,
    };

    final response = await _apiClient.post('/shares', data: requestData);
    return response.data['data'] as Map<String, dynamic>;
  }

  // ==========================================================================
  // Canonical resource projection (preview parity with the Feed card)
  // ==========================================================================

  /// Fetch the canonical [ResourceProjection] for a share target identity.
  ///
  /// GET /api/v1/resource-projections/:type/:id
  ///
  /// Identity only — the backend resolves visibility from the AUTHENTICATED
  /// viewer and returns the one envelope every surface renders. A target that
  /// is missing or not visible comes back as a TOMBSTONE envelope (200); that
  /// is a RESULT, not a failure.
  Future<Map<String, dynamic>> fetchResourceProjection({
    required String targetType,
    required String targetId,
  }) async {
    final response = await _apiClient.get(
      '/resource-projections/$targetType/$targetId',
    );
    return response.data['data'] as Map<String, dynamic>;
  }
}
