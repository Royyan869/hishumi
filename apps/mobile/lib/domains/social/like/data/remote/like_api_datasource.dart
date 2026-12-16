import 'package:hishumi/core/api/base_api_repository.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/like/data/dto/like_api_models.dart';

/// API Datasource for Like operations
///
/// Provides HTTP operations for:
/// - Toggle likes on Post and comment targets
class LikeApiDatasource extends BaseApiRepository {
  static const String _basePath = '/likes';

  LikeApiDatasource(super.apiClient, {super.logger});

  // ===========================================
  // LIKE OPERATIONS
  // ===========================================

  /// Toggle like on a target
  ///
  /// Endpoint: POST /api/v1/likes/toggle
  /// Returns: {"liked": true/false}
  Future<Result<bool>> toggleLike(LikeToggleApiRequest request) async {
    logger?.info('Toggling like on ${request.targetType}: ${request.targetId}');

    return executeRequest(
      () => apiClient.post('$_basePath/toggle', data: request.toJson()),
      parser: (data) {
        if (data is Map<String, dynamic>) {
          return data['liked'] as bool? ?? false;
        }
        return false;
      },
    );
  }

  /// Toggle a comment like, returning the authoritative post-mutation state.
  ///
  /// Same endpoint as [toggleLike]; the parser additionally reads `count`
  /// so comment optimistic overrides reconcile to exactly what the server
  /// persisted — no follow-up stats fetch needed.
  Future<Result<LikeToggleResult>> toggleCommentLike(
    LikeToggleApiRequest request,
  ) async {
    logger?.info(
      'Toggling comment like on ${request.targetType}: ${request.targetId}',
    );

    return executeRequest(
      () => apiClient.post('$_basePath/toggle', data: request.toJson()),
      parser: (data) {
        if (data is Map<String, dynamic>) {
          return LikeToggleResult.fromJson(data);
        }
        return const LikeToggleResult(liked: false, count: 0);
      },
    );
  }
}
