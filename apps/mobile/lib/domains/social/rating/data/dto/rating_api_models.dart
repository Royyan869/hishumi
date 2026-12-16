// CANONICAL RATING API MODELS
//
// These models match the Go backend contract from order_ratings table:
// backend/internal/domain/rating/
//
// Business Truth (LOCKED):
// - Rating is IMMUTABLE (no update/delete after submission)
// - Rating direction is BUYER → SELLER ONLY
// - Only order-based ratings
// - Single score 1-5 (int, not double)
// - Optional comment text (no media, no helpful voting)
//
// All fake/unsupported features have been removed to align with backend truth.

import 'package:equatable/equatable.dart';

// =============================================================================
// CANONICAL Rating Request/Response DTOs
// =============================================================================

/// Request to create a rating for a completed order
///
/// API: POST /api/v1/orders/{id}/ratings
class CreateRatingApiRequest {
  final int ratingValue;
  final String? comment;

  const CreateRatingApiRequest({required this.ratingValue, this.comment});

  Map<String, dynamic> toJson() => {
    'rating_value': ratingValue,
    if (comment != null) 'comment': comment,
  };

  @override
  String toString() =>
      'CreateRatingApiRequest(ratingValue: $ratingValue, comment: $comment)';
}

/// Rating response from backend
///
/// Two wire shapes feed this DTO:
/// - PRIVATE (GET /orders/{id}/ratings, participant/admin): full identity —
///   order_id / buyer_id / seller_id present.
/// - PUBLIC lists (GET /users/{id}/ratings, /users/{id}/ratings/given,
///   /users/me/ratings/given):
///   reviewer DISPLAY data only — reviewer_username / reviewer_avatar;
///   raw buyer_id / order_id are NEVER returned.
class RatingApiResponse extends Equatable {
  final String id;
  final String? orderId;
  final String? buyerId;
  final String? sellerId;
  final String? reviewerUsername;
  final String? reviewerAvatar;
  final int ratingValue;
  final String? comment;
  final DateTime createdAt;

  const RatingApiResponse({
    required this.id,
    this.orderId,
    this.buyerId,
    this.sellerId,
    this.reviewerUsername,
    this.reviewerAvatar,
    required this.ratingValue,
    this.comment,
    required this.createdAt,
  });

  /// Parse from backend JSON response
  factory RatingApiResponse.fromJson(Map<String, dynamic> json) {
    return RatingApiResponse(
      id: json['id'] as String,
      orderId: json['order_id'] as String?,
      buyerId: json['buyer_id'] as String?,
      sellerId: json['seller_id'] as String?,
      reviewerUsername: json['reviewer_username'] as String?,
      reviewerAvatar: json['reviewer_avatar'] as String?,
      ratingValue: json['rating_value'] as int,
      comment: json['comment'] as String?,
      createdAt: DateTime.parse(json['created_at'] as String),
    );
  }

  Map<String, dynamic> toJson() => {
    'id': id,
    if (orderId != null) 'order_id': orderId,
    if (buyerId != null) 'buyer_id': buyerId,
    if (sellerId != null) 'seller_id': sellerId,
    if (reviewerUsername != null) 'reviewer_username': reviewerUsername,
    if (reviewerAvatar != null) 'reviewer_avatar': reviewerAvatar,
    'rating_value': ratingValue,
    if (comment != null) 'comment': comment,
    'created_at': createdAt.toIso8601String(),
  };

  @override
  List<Object?> get props => [
    id,
    orderId,
    buyerId,
    sellerId,
    reviewerUsername,
    reviewerAvatar,
    ratingValue,
    comment,
    createdAt,
  ];
}

/// Rating summary response from backend aggregation
///
/// Served by BOTH summary endpoints — the response shape is identical; only
/// the owner column differs:
/// - GET /api/v1/users/{id}/ratings/summary        (ratings RECEIVED)
/// - GET /api/v1/users/{id}/ratings/given/summary  (ratings GIVEN)
///
/// RATING INVALIDATION: Only includes valid ratings (invalidated_at IS NULL).
/// Invalidated ratings from refunded orders are excluded from the summary.
class RatingSummaryApiResponse extends Equatable {
  final int totalRatings;
  final double averageRating;
  final int oneStarCount;
  final int twoStarCount;
  final int threeStarCount;
  final int fourStarCount;
  final int fiveStarCount;

  const RatingSummaryApiResponse({
    required this.totalRatings,
    required this.averageRating,
    required this.oneStarCount,
    required this.twoStarCount,
    required this.threeStarCount,
    required this.fourStarCount,
    required this.fiveStarCount,
  });

  /// Parse from backend JSON response
  factory RatingSummaryApiResponse.fromJson(Map<String, dynamic> json) {
    return RatingSummaryApiResponse(
      totalRatings: json['total_ratings'] as int,
      averageRating: (json['average_rating'] as num).toDouble(),
      oneStarCount: json['one_star_count'] as int,
      twoStarCount: json['two_star_count'] as int,
      threeStarCount: json['three_star_count'] as int,
      fourStarCount: json['four_star_count'] as int,
      fiveStarCount: json['five_star_count'] as int,
    );
  }

  Map<String, dynamic> toJson() => {
    'total_ratings': totalRatings,
    'average_rating': averageRating,
    'one_star_count': oneStarCount,
    'two_star_count': twoStarCount,
    'three_star_count': threeStarCount,
    'four_star_count': fourStarCount,
    'five_star_count': fiveStarCount,
  };

  /// Get distribution as a map (1-5 stars -> count)
  Map<int, int> get distribution {
    return {
      1: oneStarCount,
      2: twoStarCount,
      3: threeStarCount,
      4: fourStarCount,
      5: fiveStarCount,
    };
  }

  /// Calculate percentage of ratings that are 4-5 stars
  double get positiveRatingPercentage {
    if (totalRatings == 0) return 0.0;
    return ((fourStarCount + fiveStarCount) / totalRatings) * 100;
  }

  @override
  List<Object?> get props => [
    totalRatings,
    averageRating,
    oneStarCount,
    twoStarCount,
    threeStarCount,
    fourStarCount,
    fiveStarCount,
  ];
}
