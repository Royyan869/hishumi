/// Auction Remote Datasource
/// API-based data source using ApiClient
library;

import 'package:hishumi/core/api/api_failure.dart';
import 'package:dio/dio.dart';
import 'package:hishumi/core/api/api.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/auction_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/my_bids_response_dto.dart';

/// Auction Remote Datasource
///
/// Handles HTTP calls to Go backend API:
/// - GET/POST /api/v1/auctions - List/Create auctions
/// - GET/PUT /api/v1/auctions/:id - Read/Update operations
/// - POST /api/v1/auctions/:id/bid - Place bid
/// - POST /api/v1/auctions/:id/cancel - Cancel auction
///
/// NO claim endpoint exists: bid-win settlement is the shared Checkout
/// (POST /pricing/preview → POST /orders).
class AuctionRemoteDatasource extends BaseApiRepository {
  AuctionRemoteDatasource(super.apiClient, {super.logger});

  // ========== Auction CRUD Operations ==========

  /// Get list of auctions with filters
  /// Backend envelope: {"success":true,"data":{"data":[...],"next_cursor":"...","has_more":bool}}
  Future<List<AuctionDto>> getAuctions({
    String? status,
    String? sellerId,
    int limit = 20,
    String? cursor,
  }) async {
    final result = await executeRequest(
      () => apiClient.get(
        '/auctions',
        queryParameters: {
          'status': ?status,
          'seller_id': ?sellerId,
          'limit': limit,
          'cursor': ?cursor,
        },
      ),
      parser: (data) {
        // Unified envelope: handles {"data": [...]}, {"auctions": [...]}, {"for_sales": [...]}
        // Backend auction: {"data": [...], "next_cursor": ..., "has_more": ...}
        // Backend for_sale: {"for_sales": [...], "page": ..., "total": ...}
        final map = data as Map<String, dynamic>;
        final candidates = [map['data'], map['auctions'], map['for_sales']];
        for (final c in candidates) {
          if (c is List) {
            return c
                .map((e) => AuctionDto.fromJson(e as Map<String, dynamic>))
                .toList();
          }
        }
        // Nested data.data (when apiResponse.data = {"data": [...]})
        if (map['data'] is Map<String, dynamic> &&
            (map['data'] as Map)['data'] is List) {
          return ((map['data'] as Map)['data'] as List)
              .map((e) => AuctionDto.fromJson(e as Map<String, dynamic>))
              .toList();
        }
        return <AuctionDto>[];
      },
    );

    return result.fold((error) => throw Exception(error), (data) => data);
  }

  /// Marketplace Auction page: organic rows + cursor + promoted sidecar.
  ///
  /// The organic-only [getAuctions] remains for seller/detail-adjacent
  /// surfaces that have no promoted placement.
  Future<AuctionListPageDto> getAuctionPage({
    int limit = 20,
    String? cursor,
  }) async {
    final result = await executeRequest(
      () => apiClient.get(
        '/auctions',
        queryParameters: {'limit': limit, 'cursor': ?cursor},
      ),
      parser: (data) =>
          AuctionListPageDto.fromJson(data as Map<String, dynamic>),
    );

    return result.fold((error) => throw Exception(error), (page) => page);
  }

  /// Get auction by ID
  Future<AuctionDto> getAuctionById(String auctionId) async {
    final result = await executeRequest(
      () => apiClient.get('/auctions/$auctionId'),
      parser: (data) => AuctionDto.fromJson(data as Map<String, dynamic>),
    );

    return result.fold((error) => throw Exception(error), (data) => data);
  }

  /// Get multiple auctions by IDs
  ///
  /// Unsupported: backend does not expose /auctions/batch.
  Future<List<AuctionDto>> getAuctionsByIds(List<String> auctionIds) async {
    throw UnsupportedError(
      'POST /auctions/batch is not supported by backend contract.',
    );
  }

  /// Create new auction.
  ///
  /// [idempotencyKey] is the stable creation-intent identity — the SAME key
  /// is reused on every retry of one intent so the backend can deduplicate.
  Future<AuctionDto> createAuction(
    CreateAuctionDto request, {
    String? idempotencyKey,
  }) async {
    final result = await executeRequest(
      () => apiClient.post(
        '/auctions',
        data: request.toJson(),
        options: idempotencyKey != null
            ? Options(headers: {'Idempotency-Key': idempotencyKey})
            : null,
      ),
      parser: (data) => AuctionDto.fromJson(data as Map<String, dynamic>),
    );

    if (result.isError) {
      throw StructuredApiException(
        message: result.error ?? ApiFailure.unknown.name,
        code: result.errorCode,
        details: result.errorDetails,
      );
    }
    return result.data!;
  }

  /// Update auction
  Future<AuctionDto> updateAuction(
    String auctionId,
    UpdateAuctionDto request,
  ) async {
    final result = await executeRequest(
      () => apiClient.put('/auctions/$auctionId', data: request.toJson()),
      parser: (data) => AuctionDto.fromJson(data as Map<String, dynamic>),
    );

    return result.fold((error) => throw Exception(error), (data) => data);
  }

  // ========== Auction Lifecycle Operations ==========

  /// Cancel auction
  Future<void> cancelAuction(String auctionId, CancelAuctionDto request) async {
    final result = await executeVoidRequest(
      () =>
          apiClient.post('/auctions/$auctionId/cancel', data: request.toJson()),
    );

    return result.fold((error) => throw Exception(error), (data) => data);
  }

  /// Relist an auction that ended with no bids.
  ///
  /// RELIST = REPUBLISH: the backend requires the full create-form payload
  /// (fresh timing/pricing) — there is no body-less relist call and no draft
  /// detour. The backend is the authority: it rejects any auction carrying a
  /// bid, winner or bound order, so this call must surface that failure.
  Future<void> relistAuction(
    String auctionId,
    Map<String, dynamic> payload,
  ) async {
    final result = await executeVoidRequest(
      () => apiClient.post('/auctions/$auctionId/relist', data: payload),
    );

    return result.fold((error) => throw Exception(error), (data) => data);
  }

  // ========== Bidding Operations ==========

  /// Read-only Bid KYC preflight (GET /auctions/:id/bid-preflight).
  ///
  /// The proposed bid amount is mandatory: the backend evaluates its canonical
  /// completed-purchase accumulation plus this candidate against the KYC
  /// threshold. The amount is serialized as an integer query parameter.
  Future<Result<bool>> bidPreflight(
    String auctionId, {
    required int amount,
  }) async {
    final result = await executeRequest(
      () => apiClient.get(
        '/auctions/$auctionId/bid-preflight',
        queryParameters: {'amount': amount},
      ),
      parser: (data) {
        final map = data as Map<String, dynamic>;
        return map['kyc_required'] as bool? ?? false;
      },
    );
    if (result.isError) {
      return Result.error(
        result.error ?? ApiFailure.unknown.name,
        code: result.errorCode,
        details: result.errorDetails,
      );
    }
    return Result.success(result.data!);
  }

  /// Place bid on auction
  ///
  /// Returns a [Result] so the call site can read the API error
  /// code via `result.errorCode` (e.g. `EMAIL_VERIFICATION_REQUIRED`)
  /// instead of pattern-matching on the error string.
  Future<Result<BidDto>> placeBid(String auctionId, PlaceBidDto request) async {
    final result = await executeRequest(
      () => apiClient.post('/auctions/$auctionId/bid', data: request.toJson()),
      parser: (data) => BidDto.fromJson(data as Map<String, dynamic>),
    );

    if (result.isError) {
      return Result.error(
        result.error ?? ApiFailure.unknown.name,
        code: result.errorCode,
        details: result.errorDetails,
      );
    }
    return Result.success(result.data!);
  }

  /// Get bid history for auction.
  ///
  /// Canonical envelope (same as web `AuctionBidsResponse`):
  /// `GET /auctions/:id/bids` → `data: {auction_id, bids, count, total}`.
  /// Both platforms read the same `bids` slot. Backend query key is `limit`.
  Future<List<BidDto>> getBidHistory(String auctionId, {int limit = 50}) async {
    final result = await executeRequest(
      () => apiClient.get(
        '/auctions/$auctionId/bids',
        queryParameters: {'limit': limit},
      ),
      parser: (data) =>
          AuctionBidsResponseDto.fromJson(data as Map<String, dynamic>).bids,
    );

    return result.fold((error) => throw Exception(error), (data) => data);
  }

  Future<MyBidsResponseDto> getMyBidding() async {
    final result = await executeRequest(
      () => apiClient.get('/bidding'),
      parser: (data) {
        final map = data as Map<String, dynamic>;
        return MyBidsResponseDto.fromJson(map);
      },
    );
    return result.fold((error) => throw Exception(error), (data) => data);
  }
}
