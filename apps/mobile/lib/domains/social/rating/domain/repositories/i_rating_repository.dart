import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/rating/domain/entities/rating_entity.dart';

/// CANONICAL RATING REPOSITORY INTERFACE
///
/// Defines the contract for rating data operations aligned with backend.
///
/// Business Truth (LOCKED):
/// - Rating is IMMUTABLE (no update/delete after submission)
/// - Rating direction is BUYER → SELLER ONLY
/// - Only order-based ratings (no auction, service, delivery contexts)
/// - Single score 1-5 (int, not double)
/// - Optional comment text (no media, no helpful voting)
abstract interface class IRatingRepository {
  /// Create a new rating for a completed order
  ///
  /// API: POST /api/v1/orders/{orderId}/ratings
  ///
  /// Returns [Result] with:
  /// - [Rating] if successful
  /// - [Error] if:
  ///   - Order not found
  ///   - Order not completed
  ///   - User not the buyer
  ///   - Order already rated
  ///   - Rating frequency limit exceeded
  Future<Result<Rating>> createRatingForOrder({
    required String orderId,
    required int ratingValue,
    String? comment,
  });

  /// Get ratings received by a seller
  ///
  /// API: GET /api/v1/users/{sellerId}/ratings
  ///
  /// Parameters:
  /// - [sellerId]: User ID of the seller
  /// - [limit]: Max results (default 20, max 50)
  /// - [cursor]: OPAQUE composite continuation token of the previous page
  ///   (base64url "<unix-ns>|<rating-id>"; derive it from the last item via
  ///   the canonical encoder — rows sharing a timestamp are never skipped)
  /// - [ratingValue]: Optional 1-5 server-side star filter applied by the
  ///   backend BEFORE cursor/limit (filter is consistent across pages)
  ///
  /// Returns the ratings page (valid ratings only; newest first).
  Future<Result<List<Rating>>> getRatingsReceived({
    required String sellerId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  });

  /// Get ratings given by a buyer (owner-scoped, Diberikan tab).
  ///
  /// API: GET /api/v1/users/{userId}/ratings/given
  ///
  /// Parameters:
  /// - [userId]: User ID of the profile owner (buyer)
  /// - [limit]: Max results (default 20, max 50)
  /// - [cursor]: OPAQUE composite continuation token of the previous page
  ///   (base64url "<unix-ns>|<rating-id>"; derive it from the last item via
  ///   the canonical encoder — rows sharing a timestamp are never skipped)
  /// - [ratingValue]: Optional 1-5 server-side star filter applied by the
  ///   backend BEFORE cursor/limit (filter is consistent across pages)
  ///
  /// Returns the ratings page (valid ratings only; newest first).
  Future<Result<List<Rating>>> getRatingsGivenByUser({
    required String userId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  });

  /// Get ratings given by the authenticated buyer (self-scoped).
  ///
  /// API: GET /api/v1/users/me/ratings/given
  ///
  /// SELF-SCOPED ONLY: backed by the viewer JWT. Profile surfaces must use
  /// [getRatingsGivenByUser] so the Diberikan tab shows the owner's ratings.
  ///
  /// Parameters:
  /// - [limit]: Max results (default 20, max 50)
  /// - [cursor]: OPAQUE composite continuation token of the previous page
  ///   (base64url "<unix-ns>|<rating-id>"; derive it from the last item via
  ///   the canonical encoder — rows sharing a timestamp are never skipped)
  /// - [ratingValue]: Optional 1-5 server-side star filter applied by the
  ///   backend BEFORE cursor/limit (filter is consistent across pages)
  ///
  /// Returns the ratings page (valid ratings only; newest first).
  Future<Result<List<Rating>>> getRatingsGiven({
    int limit = 20,
    String? cursor,
    int? ratingValue,
  });

  /// Get the aggregated rating summary for a profile owner on ONE side.
  ///
  /// API:
  /// - [RatingSummaryDirection.received]:
  ///   GET /api/v1/users/{ownerId}/ratings/summary  (owner is seller_id)
  /// - [RatingSummaryDirection.given]:
  ///   GET /api/v1/users/{ownerId}/ratings/given/summary  (owner is buyer_id)
  ///
  /// Returns the aggregated summary: total ratings, average rating (1-5), and
  /// the distribution by star rating. The identity is the PROFILE OWNER —
  /// never the viewer.
  ///
  /// The count covers the WHOLE eligible set, independent of the list
  /// pagination cursor/page size and of the active star filter.
  ///
  /// RATING INVALIDATION: Only includes valid ratings (invalidated_at IS NULL).
  Future<Result<RatingSummary>> getRatingSummary({
    required String ownerId,
    required RatingSummaryDirection direction,
  });

  /// Get rating for a specific order
  ///
  /// API: GET /api/v1/orders/{orderId}/ratings
  ///
  /// Returns the rating for the given order ID, if one exists.
  /// Returns null when the order has not been rated yet (backend 404).
  /// Invalidated ratings are still returned — any rating row means the
  /// order is already rated (backend rejects re-rating after invalidation).
  Future<Result<Rating?>> getRatingForOrder({required String orderId});
}
