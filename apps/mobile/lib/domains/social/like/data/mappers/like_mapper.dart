import 'package:hishumi/domains/social/like/domain/entities/like.dart';
import 'package:hishumi/domains/social/like/data/dto/like_api_models.dart';

/// Mapper for Like API models to domain entities
///
/// ZERO LEGACY MODE: Only canonical target types accepted
class LikeMapper {
  // ===========================================
  // DOMAIN TO API
  // ===========================================

  /// Build LikeToggleApiRequest from domain data
  static LikeToggleApiRequest buildToggleRequest({
    required String targetId,
    required LikeTargetType targetType,
  }) {
    return LikeToggleApiRequest(
      targetId: targetId,
      targetType: _mapTargetTypeToString(targetType),
    );
  }

  // ===========================================
  // TYPE MAPPINGS
  // ===========================================

  /// Map domain LikeTargetType enum to API string
  ///
  /// CANONICAL POST CONTRACT: Social Post is represented as `post`.
  /// Backend validates: oneof=post comment
  static String _mapTargetTypeToString(LikeTargetType targetType) {
    switch (targetType) {
      case LikeTargetType.post:
        return 'post';
      case LikeTargetType.comment:
        return 'comment';
    }
  }
}
