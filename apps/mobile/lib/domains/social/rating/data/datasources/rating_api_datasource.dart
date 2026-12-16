import 'package:hishumi/core/api/api_failure.dart';
import 'package:hishumi/core/api/base_api_repository.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/rating/data/dto/rating_api_models.dart';
import 'package:hishumi/domains/social/rating/domain/entities/rating_entity.dart';

/// CANONICAL API Datasource for Rating operations
///
/// Provides HTTP operations aligned with backend contract.
///
/// Business Truth (LOCKED):
/// - Rating is IMMUTABLE (no update/delete after submission)
/// - Rating direction is BUYER → SELLER ONLY
/// - Only order-based ratings
/// - Single score 1-5 (int, not double)
/// - Optional comment text (no media, no helpful voting)
class RatingApiDatasource extends BaseApiRepository {
  static const String _ordersPath = '/orders';
  static const String _usersPath = '/users';

  RatingApiDatasource(super.apiClient, {super.logger});

  // ===========================================
  // CANONICAL CREATE METHODS
  // ===========================================

  /// Create a rating for an order (canonical endpoint)
  ///
  /// Endpoint: POST /api/v1/orders/{orderId}/ratings
  Future<Result<RatingApiResponse>> createRatingForOrder(
    String orderId,
    CreateRatingApiRequest request,
  ) async {
    logger?.info('Creating rating for order: $orderId');

    return executeRequest(
      () => apiClient.post(
        '$_ordersPath/$orderId/ratings',
        data: request.toJson(),
      ),
      parser: (data) =>
          RatingApiResponse.fromJson(data as Map<String, dynamic>),
    );
  }

  // ===========================================
  // CANONICAL QUERY METHODS
  // ===========================================

  /// Get ratings received by a seller
  ///
  /// Endpoint: GET /api/v1/users/{sellerId}/ratings
  ///
  /// Canonical Rating HTTP contract: keyset pagination with the OPAQUE
  /// composite [cursor] (base64url "<unix-ns>|<rating-id>" of the previous
  /// page's last item) and [limit] page size; optional [ratingValue] (1-5)
  /// server-side star filter applied BEFORE cursor/limit. The backend
  /// returns a BARE rating collection (snake_case OrderRating fields) —
  /// there is NO page/meta envelope. Use [executeListRequest] to parse the
  /// bare list.
  Future<Result<List<RatingApiResponse>>> getRatingsReceived(
    String sellerId, {
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async {
    logger?.info(
      'Getting ratings received for seller: $sellerId (limit: $limit, cursor: $cursor, ratingValue: $ratingValue)',
    );

    final queryParams = <String, dynamic>{
      'limit': limit,
      'cursor': ?cursor,
      'rating_value': ?ratingValue,
    };

    return executeListRequest(
      () => apiClient.get(
        '$_usersPath/$sellerId/ratings',
        queryParameters: queryParams,
      ),
      itemParser: RatingApiResponse.fromJson,
    );
  }

  /// Get ratings given by the profile owner (Diberikan tab).
  ///
  /// Endpoint: GET /api/v1/users/{userId}/ratings/given
  ///
  /// OWNER-SCOPED: the identity comes from the profile being viewed — never
  /// from the viewer JWT. Same pagination/filter/response contract as the
  /// other list endpoints: keyset pagination with the OPAQUE composite
  /// [cursor] (base64url "<unix-ns>|<rating-id>"), [limit] page size,
  /// optional [ratingValue] (1-5) server-side star filter applied BEFORE
  /// cursor/limit. The backend returns a BARE rating collection.
  Future<Result<List<RatingApiResponse>>> getRatingsGivenByUser(
    String userId, {
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async {
    logger?.info(
      'Getting ratings given by user: $userId (limit: $limit, cursor: $cursor, ratingValue: $ratingValue)',
    );

    final queryParams = <String, dynamic>{
      'limit': limit,
      'cursor': ?cursor,
      'rating_value': ?ratingValue,
    };

    return executeListRequest(
      () => apiClient.get(
        '$_usersPath/$userId/ratings/given',
        queryParameters: queryParams,
      ),
      itemParser: RatingApiResponse.fromJson,
    );
  }

  /// Get ratings given by the current user (buyer)
  ///
  /// Endpoint: GET /api/v1/users/me/ratings/given
  ///
  /// SELF-SCOPED ONLY: backed by the viewer JWT. Use
  /// [getRatingsGivenByUser] for profile surfaces — never this method.
  ///
  /// Canonical Rating HTTP contract: keyset pagination with the OPAQUE
  /// composite [cursor] (base64url "<unix-ns>|<rating-id>" of the previous
  /// page's last item) and [limit] page size; optional [ratingValue] (1-5)
  /// server-side star filter applied BEFORE cursor/limit. The backend
  /// returns a BARE rating collection (snake_case OrderRating fields).
  Future<Result<List<RatingApiResponse>>> getRatingsGiven({
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async {
    logger?.info(
      'Getting ratings given by current user (limit: $limit, cursor: $cursor, ratingValue: $ratingValue)',
    );

    final queryParams = <String, dynamic>{
      'limit': limit,
      'cursor': ?cursor,
      'rating_value': ?ratingValue,
    };

    return executeListRequest(
      () => apiClient.get(
        '$_usersPath/me/ratings/given',
        queryParameters: queryParams,
      ),
      itemParser: RatingApiResponse.fromJson,
    );
  }

  /// Get the aggregated rating summary for a profile owner on ONE side.
  ///
  /// Endpoints — the ONLY difference between the two sides is the request
  /// path; the response contract and the backend aggregation are shared:
  /// - received: GET /api/v1/users/{ownerId}/ratings/summary
  /// - given:    GET /api/v1/users/{ownerId}/ratings/given/summary
  Future<Result<RatingSummaryApiResponse>> getRatingSummary(
    String ownerId, {
    required RatingSummaryDirection direction,
  }) async {
    final path = direction == RatingSummaryDirection.received
        ? '$_usersPath/$ownerId/ratings/summary'
        : '$_usersPath/$ownerId/ratings/given/summary';
    logger?.info(
      'Getting ${direction.name} rating summary for owner: $ownerId',
    );

    return executeRequest(
      () => apiClient.get(path),
      parser: (data) =>
          RatingSummaryApiResponse.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Get the rating the buyer gave for a specific order.
  ///
  /// Endpoint: GET /api/v1/orders/{orderId}/ratings
  ///
  /// The backend returns 404 NOT_FOUND when the order has no rating yet —
  /// an explicit "not rated" state, NOT an error. Invalidated ratings are
  /// still returned (any rating row means the order is already rated).
  Future<Result<RatingApiResponse?>> getRatingForOrder(String orderId) async {
    logger?.info('Getting rating for order: $orderId');

    final result = await executeRequest(
      () => apiClient.get('$_ordersPath/$orderId/ratings'),
      parser: (data) =>
          RatingApiResponse.fromJson(data as Map<String, dynamic>),
    );

    if (result.isError && result.statusCode == 404) {
      // "Not rated yet" is a first-class state, not a failure.
      return Result.success(null);
    }
    if (result.isError) {
      return Result.error(
        result.error ?? ApiFailure.unknown.name,
        code: result.errorCode,
        statusCode: result.statusCode,
      );
    }
    return Result.success(result.data);
  }

  // ===========================================
  // DEPRECATED: Legacy methods for transition
  // ===========================================

  /// @deprecated Ratings are immutable
  Future<Result<RatingApiResponse>> updateRating(
    String ratingId,
    Map<String, dynamic> request,
  ) async {
    logger?.warning('Update rating called (not supported): $ratingId');
    return Result.error('Ratings are immutable and cannot be updated');
  }

  /// @deprecated Ratings are immutable
  Future<Result<void>> deleteRating(String ratingId) async {
    logger?.warning('Delete rating called (not supported): $ratingId');
    return Result.error('Ratings are immutable and cannot be deleted');
  }

  /// @deprecated Helpful voting not supported
  Future<Result<bool>> toggleRatingHelpful(String ratingId) async {
    logger?.warning('Toggle helpful called (not supported): $ratingId');
    return Result.error('Helpful voting is not supported');
  }
}
