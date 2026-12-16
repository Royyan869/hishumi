/// ForSale Remote Datasource
///
/// API-based datasource using Go backend's /api/v1/for-sale endpoints —
/// the For Sale channel, a sibling of Auction over Product.
library;

import 'package:dio/dio.dart';
import 'package:hishumi/core/api/api.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';

/// ForSale remote datasource
///
/// Provides direct access to backend For Sale forSale API endpoints.
class ForSaleRemoteDatasource extends BaseApiRepository {
  ForSaleRemoteDatasource(super.apiClient, {super.logger});

  // ========================================
  // ForSale Query Operations
  // ========================================

  /// Get forSale by ID
  ///
  /// Backend API: GET /api/v1/for-sale/:id
  Future<Result<ForSaleResponseDto>> getForSale(String forSaleId) async {
    return executeRequest(
      () => apiClient.get('/for-sale/$forSaleId'),
      parser: (data) {
        final json = data as Map<String, dynamic>;
        final rawCapabilities = json['viewer_capabilities'];
        final hasCapabilityMap = rawCapabilities is Map<String, dynamic>;
        final dto = ForSaleResponseDto.fromJson(json);
        logger?.info(
          'For Sale detail capability observation',
          extra: {
            'forSaleId': forSaleId,
            'viewerCapabilitiesKeyPresent': json.containsKey(
              'viewer_capabilities',
            ),
            'viewerCapabilitiesMap': hasCapabilityMap,
            'viewerCapabilitiesParsed': dto.viewerCapabilities != null,
          },
        );
        return dto;
      },
    );
  }

  /// List public forSales with pagination
  ///
  /// Backend API: GET /api/v1/for-sale
  /// Query params:
  /// - page: Page number (default: 1)
  /// - limit: Results per page (default: 20, max: 100)
  /// - seller_id: Filter by seller ID (optional)
  /// - include_withdrawn: owner-inventory opt-in (optional)
  ///
  /// There is deliberately NO sort / keyword / price parameter here: the
  /// canonical browse endpoint owns ordering (newest first, deterministic)
  /// and does not accept those filters. Keyword discovery is the Search
  /// domain's job (`GET /search/for-sale`). Sending parameters the backend
  /// never binds would be a phantom capability.
  Future<Result<ForSaleListResponseDto>> listForSales({
    int page = 1,
    int limit = 20,
    String? sellerId,
    bool includeWithdrawn = false,
  }) async {
    // Build query parameters
    final queryParams = <String, dynamic>{
      'page': page,
      'limit': limit.clamp(1, 100),
      'seller_id': ?sellerId,
      // Owner inventory opt-in: the backend excludes withdrawn by default and
      // only the owning seller may request them (owner branch + seller_status).
      if (includeWithdrawn) 'include_withdrawn': true,
    };

    return executeRequest(
      () => apiClient.get('/for-sale', queryParameters: queryParams),
      parser: (data) =>
          ForSaleListResponseDto.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Get seller's forSales
  ///
  /// Backend API: GET /api/v1/for-sale?seller_id=:sellerId
  Future<Result<ForSaleListResponseDto>> getSellerForSales(
    String sellerId, {
    int page = 1,
    int limit = 20,
    bool includeWithdrawn = false,
  }) async {
    return listForSales(
      page: page,
      limit: limit,
      sellerId: sellerId,
      includeWithdrawn: includeWithdrawn,
    );
  }

  // ========================================
  // ForSale Mutations
  // ========================================

  /// Create a new forSale
  ///
  /// Backend API: POST /api/v1/for-sale
  /// [idempotencyKey] is the stable creation-intent identity — the SAME key
  /// is reused on every retry of one intent so the backend can deduplicate.
  Future<Result<ForSaleResponseDto>> createForSale(
    CreateForSaleRequestDto request, {
    String? idempotencyKey,
  }) {
    return executeRequest(
      () => apiClient.post(
        '/for-sale',
        data: request.toJson(),
        options: Options(headers: {'Idempotency-Key': idempotencyKey}),
      ),
      parser: (data) =>
          ForSaleResponseDto.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Update a forSale
  ///
  /// Backend API: PUT /api/v1/for-sale/:id
  Future<Result<ForSaleResponseDto>> updateForSale(
    String forSaleId,
    UpdateForSaleRequestDto request,
  ) async {
    return executeRequest(
      () => apiClient.put('/for-sale/$forSaleId', data: request.toJson()),
      parser: (data) =>
          ForSaleResponseDto.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Publish a private For Sale using its existing ID.
  /// Backend API: POST /api/v1/for-sale/:id/publish (empty body).
  Future<Result<ForSaleResponseDto>> publishForSale(String forSaleId) async {
    return executeRequest(
      () => apiClient.post('/for-sale/$forSaleId/publish'),
      parser: (data) =>
          ForSaleResponseDto.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Relist a withdrawn For Sale using its existing ID.
  /// Backend API: POST /api/v1/for-sale/:id/relist (empty body).
  /// Withdrawn → active with the same listing identity; visibility preserved.
  /// Sold listings are never relistable.
  Future<Result<ForSaleResponseDto>> relistForSale(String forSaleId) async {
    return executeRequest(
      () => apiClient.post('/for-sale/$forSaleId/relist'),
      parser: (data) =>
          ForSaleResponseDto.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Delete/withdraw a forSale
  ///
  /// Backend API: DELETE /api/v1/for-sale/:id
  Future<Result<void>> deleteForSale(String forSaleId) async {
    return executeVoidRequest(() => apiClient.delete('/for-sale/$forSaleId'));
  }

  // ========================================
  // Variety Master Catalog
  // ========================================

  /// List active master varieties
  ///
  /// Backend API: GET /api/v1/varieties
  /// Returns [{id, slug, display_name}] ordered by sort_order.
  /// The id is the stable UUID create/relist sends as variety_id.
  Future<Result<VarietyListResponseDto>> listVarieties() async {
    return executeRequest(
      () => apiClient.get('/varieties'),
      parser: (data) =>
          VarietyListResponseDto.fromJson(data as Map<String, dynamic>),
    );
  }
}
