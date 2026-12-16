import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';
import 'package:hishumi/domains/social/like/domain/repositories/like_repository.dart';
import 'package:hishumi/domains/social/like/data/mappers/like_mapper.dart';
import 'package:hishumi/domains/social/like/data/remote/like_api_datasource.dart';

/// API-based implementation of LikeRepository
///
/// Handles Like mutations through the Go backend API.
/// Industry standard: optimistic UI (0ms) + server reconcile.
///
/// There is NO polling timer. Cross-user convergence for the OPEN post detail /
/// comment thread arrives through the app-root RealtimeCoordinator
/// (`post.engagement.changed`), which re-reads REST through the canonical
/// Post/Comment providers.
class LikeRepositoryImpl implements LikeRepository {
  final LikeApiDatasource _datasource;
  final ILoggerService? _logger;

  LikeRepositoryImpl(this._datasource, {ILoggerService? logger})
    : _logger = logger;

  // ===========================================
  // LIKE OPERATIONS
  // ===========================================

  @override
  Future<Result<bool>> toggleLike({
    required String targetId,
    required LikeTargetType targetType,
    required String userId,
  }) async {
    _logger?.info('Toggling like on $targetType: $targetId');

    final request = LikeMapper.buildToggleRequest(
      targetId: targetId,
      targetType: targetType,
    );

    // Pass datasource Result through verbatim so the error code
    // (e.g. EMAIL_VERIFICATION_REQUIRED) reaches the notifier and call sites.
    return _datasource.toggleLike(request);
  }

  @override
  Future<Result<LikeToggleOutcome>> toggleCommentLike({
    required String targetId,
    required LikeTargetType targetType,
    required String userId,
  }) async {
    _logger?.info('Toggling comment like on $targetType: $targetId');

    final request = LikeMapper.buildToggleRequest(
      targetId: targetId,
      targetType: targetType,
    );

    final result = await _datasource.toggleCommentLike(request);
    return result.fold(
      (error) => Result.error(error),
      (response) => Result.success(
        LikeToggleOutcome(liked: response.liked, count: response.count),
      ),
    );
  }
}
