/// Seller API Datasource
///
/// API-based datasource for seller data
library;

import 'package:hishumi/core/api/api.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'package:hishumi/domains/user/preference/seller/data/models/api/seller_api_models.dart';

/// Seller API Datasource
///
/// Handles HTTP operations for seller-related data
class SellerApiDatasource {
  final ApiClient _apiClient;
  final ILoggerService? _logger;

  SellerApiDatasource({required ApiClient apiClient, ILoggerService? logger})
    : _apiClient = apiClient,
      _logger = logger;

  // ============================================
  // EARNINGS
  // ============================================

  /// Get earnings from API
  /// Matches backend GET /api/v1/seller/earnings response.
  ///
  /// API/network/auth/server failures are propagated; they must never be
  /// converted into a zero balance.
  Future<SellerEarningsApiModel> getEarnings(String sellerId) async {
    _logger?.info('Fetching earnings for seller: $sellerId').ignore();
    final response = await _apiClient.get('/seller/earnings');
    final data = response.data['data'] as Map<String, dynamic>?;

    if (data == null) {
      throw const FormatException('Seller earnings response missing data');
    }

    return SellerEarningsApiModel.fromJson(data);
  }

  /// Get ledger-derived earnings history per order.
  /// GET /seller/earnings/history
  Future<Map<String, dynamic>> getEarningsHistory({
    int limit = 20,
    int offset = 0,
  }) async {
    final response = await _apiClient.get(
      '/seller/earnings/history',
      queryParameters: {'limit': limit, 'offset': offset},
    );
    final data = response.data['data'] as Map<String, dynamic>?;
    if (data == null) {
      throw const FormatException(
        'Seller earnings history response missing data',
      );
    }
    return data;
  }

  /// Get one credited order's earnings detail.
  /// GET /seller/earnings/history/:orderId
  Future<Map<String, dynamic>> getEarningDetail(String orderId) async {
    final response = await _apiClient.get('/seller/earnings/history/$orderId');
    final data = response.data['data'] as Map<String, dynamic>?;
    if (data == null) {
      throw const FormatException(
        'Seller earning detail response missing data',
      );
    }
    return data;
  }
}
