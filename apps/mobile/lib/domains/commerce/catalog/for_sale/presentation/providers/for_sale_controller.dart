/// ForSale Controller
///
/// Application layer - orchestrates business logic.
/// Wraps repository calls with error handling.
library;

import 'package:hishumi/core/api/api_failure.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';

/// ForSale Controller
class ForSaleController {
  final ForSaleRepository _repository;
  final ILoggerService _logger;

  ForSaleController({
    required ForSaleRepository repository,
    required ILoggerService logger,
  }) : _repository = repository,
       _logger = logger;

  /// Returns true only when the current authenticated principal may open the
  /// create-forSale flow.
  ///
  /// CREATE = PUBLISH (OWNER CANONICAL): completing the create form publishes
  /// the for_sale to the market. The authority is therefore the FULL market
  /// authority — seller profile AND an active seller subscription. An expired
  /// seller cannot create at all; draft is never a seller-chosen outcome.
  bool canCreateForSale(AuthState authState) {
    if (authState is! AuthStateAuthenticated) {
      return false;
    }

    final user = authState.user;
    return user.hasSellerProfile == true && user.hasMarketAuthority == true;
  }

  /// Get list of forSales
  Future<Result<List<ForSale>>> getForSales(GetForSalesParams params) async {
    try {
      _logger.info('Fetching forSales', extra: {'params': params.toString()});
      final result = await _repository.getForSales(params);

      result.fold(
        (error) =>
            _logger.error('Failed to fetch forSales', extra: {'error': error}),
        (forSales) => _logger.info(
          'Successfully fetched forSales',
          extra: {'count': forSales.length},
        ),
      );

      return result;
    } catch (e, stackTrace) {
      _logger.error(
        'Unexpected error in getForSales',
        extra: {'error': e.toString(), 'stackTrace': stackTrace.toString()},
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  /// Marketplace For Sale page: organic items + the promoted sidecar for the
  /// SAME page. Never merge another page's ticket/exposure into this result.
  Future<Result<CommercePromotionPage<ForSale>>> getForSaleMarketplacePage(
    GetForSalesParams params,
  ) async {
    try {
      final result = await _repository.getForSaleMarketplacePage(params);
      result.fold(
        (error) => _logger.error(
          'Failed to fetch For Sale marketplace page',
          extra: {'error': error},
        ),
        (page) => _logger.info(
          'Successfully fetched For Sale marketplace page',
          extra: {
            'count': page.items.length,
            'promoted': page.promotedItems.length,
          },
        ),
      );
      return result;
    } catch (e, stackTrace) {
      _logger.error(
        'Unexpected error in getForSaleMarketplacePage',
        extra: {'error': e.toString(), 'stackTrace': stackTrace.toString()},
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  /// Get For Sale by ID
  Future<Result<ForSale?>> getForSaleById(String forSaleId) async {
    try {
      _logger.info('Fetching For Sale by ID', extra: {'id': forSaleId});
      final result = await _repository.getForSaleById(forSaleId);

      result.fold(
        (error) =>
            _logger.error('Failed to fetch For Sale', extra: {'error': error}),
        (forSale) => _logger.info(
          'Successfully fetched For Sale',
          extra: {'found': forSale != null},
        ),
      );

      return result;
    } catch (e, stackTrace) {
      _logger.error(
        'Unexpected error in getForSaleById',
        extra: {'error': e.toString(), 'stackTrace': stackTrace.toString()},
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  /// Get seller forSales
  Future<Result<List<ForSale>>> getSellerForSales(
    String sellerId, {
    int page = 1,
    int pageSize = 20,
    bool includeWithdrawn = false,
  }) async {
    try {
      _logger.info(
        'Fetching seller forSales',
        extra: {'sellerId': sellerId, 'page': page},
      );
      final result = await _repository.getSellerForSales(
        sellerId,
        page: page,
        pageSize: pageSize,
        includeWithdrawn: includeWithdrawn,
      );

      result.fold(
        (error) => _logger.error(
          'Failed to fetch seller forSales',
          extra: {'error': error},
        ),
        (forSales) => _logger.info(
          'Successfully fetched seller forSales',
          extra: {'count': forSales.length},
        ),
      );

      return result;
    } catch (e, stackTrace) {
      _logger.error(
        'Unexpected error in getSellerForSales',
        extra: {'error': e.toString(), 'stackTrace': stackTrace.toString()},
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  /// Create a new forSale
  ///
  /// The caller should use [canCreateForSale] to gate the UI, but this method
  /// also rechecks the current auth state before touching the repository.
  /// CREATE = PUBLISH: market authority (active subscription) is required —
  /// the backend enforces the same gate transactionally (defense in depth).
  Future<Result<ForSale>> createForSaleIfAuthorized(
    CreateForSaleRequest request,
    AuthState authState,
  ) async {
    if (authState is! AuthStateAuthenticated) {
      return Result.error('AUTH_NOT_READY', code: 'AUTH_NOT_READY');
    }

    final user = authState.user;
    if (user.hasSellerProfile != true) {
      return Result.error(
        'SELLER_PROFILE_REQUIRED',
        code: 'SELLER_PROFILE_REQUIRED',
      );
    }

    if (user.hasMarketAuthority != true) {
      // Canonical expiry axis (RF-02): capability blocks the mutation, but
      // only an ENDED subscription may claim expiry / say "Perpanjang".
      // Status 'none' / never-paid is activation, not renewal. The sub-code
      // preserves that distinction; presentation resolves the wording.
      final isExpired = user.isSellerSubscriptionExpired;
      return Result.error(
        isExpired
            ? 'SELLER_SUBSCRIPTION_EXPIRED'
            : 'SELLER_SUBSCRIPTION_INACTIVE',
        code: 'MARKET_AUTHORITY_REQUIRED',
      );
    }

    return createForSale(request);
  }

  /// Create a new forSale
  Future<Result<ForSale>> createForSale(CreateForSaleRequest request) async {
    try {
      _logger.info('Creating forSale', extra: {'title': request.title});
      final result = await _repository.createForSale(request);

      result.fold(
        (error) =>
            _logger.error('Failed to create forSale', extra: {'error': error}),
        (forSale) => _logger.info(
          'Successfully created forSale',
          extra: {'id': forSale.forSaleId},
        ),
      );

      return result;
    } catch (e, stackTrace) {
      _logger.error(
        'Unexpected error in createForSale',
        extra: {'error': e.toString(), 'stackTrace': stackTrace.toString()},
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  /// Update a For Sale
  Future<Result<ForSale>> updateForSale(
    String forSaleId,
    UpdateForSaleRequest request,
  ) async {
    try {
      _logger.info('Updating For Sale', extra: {'id': forSaleId});
      final result = await _repository.updateForSale(forSaleId, request);

      result.fold(
        (error) =>
            _logger.error('Failed to update For Sale', extra: {'error': error}),
        (forSale) => _logger.info(
          'Successfully updated For Sale',
          extra: {'id': forSale.forSaleId},
        ),
      );

      return result;
    } catch (e, stackTrace) {
      _logger.error(
        'Unexpected error in updateForSale',
        extra: {'error': e.toString(), 'stackTrace': stackTrace.toString()},
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  /// Publish a private For Sale. Backend remains the transition authority.
  Future<Result<ForSale>> publishForSale(String forSaleId) async {
    try {
      return await _repository.publishForSale(forSaleId);
    } catch (e, stackTrace) {
      _logger.error(
        'Unexpected error in publishForSale',
        extra: {'error': e.toString(), 'stackTrace': stackTrace.toString()},
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  /// Relist a withdrawn For Sale. Backend remains the transition authority:
  /// withdrawn → active with the same listing identity; sold is never relistable.
  Future<Result<ForSale>> relistForSale(String forSaleId) async {
    try {
      return await _repository.relistForSale(forSaleId);
    } catch (e, stackTrace) {
      _logger.error(
        'Unexpected error in relistForSale',
        extra: {'error': e.toString(), 'stackTrace': stackTrace.toString()},
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }

  /// Delete a For Sale
  Future<Result<void>> deleteForSale(String forSaleId) async {
    try {
      _logger.info('Deleting For Sale', extra: {'id': forSaleId});
      final result = await _repository.deleteForSale(forSaleId);

      result.fold(
        (error) =>
            _logger.error('Failed to delete For Sale', extra: {'error': error}),
        (_) => _logger.info(
          'Successfully deleted For Sale',
          extra: {'id': forSaleId},
        ),
      );

      return result;
    } catch (e, stackTrace) {
      _logger.error(
        'Unexpected error in deleteForSale',
        extra: {'error': e.toString(), 'stackTrace': stackTrace.toString()},
      );
      return Result.error(ApiFailure.unknown.name);
    }
  }
}
