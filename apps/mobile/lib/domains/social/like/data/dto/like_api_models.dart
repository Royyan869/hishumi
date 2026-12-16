// Like API Models for Go Backend Integration
//
// These models match the Go backend DTOs in:
// backend/internal/social/like/delivery/http/like_handler.go
//
// Coverage:
// - Like toggle and stats HTTP contract

import 'package:equatable/equatable.dart';

// =============================================================================
// Like Request/Response DTOs
// =============================================================================

/// Request to toggle a like
class LikeToggleApiRequest {
  final String targetId;
  final String targetType;

  const LikeToggleApiRequest({
    required this.targetId,
    required this.targetType,
  });

  Map<String, dynamic> toJson() => {
    'target_id': targetId,
    'target_type': targetType,
  };
}

/// Like toggle result carrying the authoritative post-mutation state.
///
/// Backend `POST /likes/toggle` returns `{liked, count}` (plus identity
/// fields). This is not a read model — it is the reconcile authority after
/// a mutation, so comment optimistic overrides settle to exactly what the
/// server persisted.
class LikeToggleResult extends Equatable {
  final bool liked;
  final int count;

  const LikeToggleResult({required this.liked, required this.count});

  factory LikeToggleResult.fromJson(Map<String, dynamic> json) {
    final likedValue = json['liked'];
    final countValue = json['count'];
    return LikeToggleResult(
      liked: likedValue is bool ? likedValue : false,
      count: countValue is num ? countValue.toInt() : 0,
    );
  }

  @override
  List<Object?> get props => [liked, count];
}
