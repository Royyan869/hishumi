/// ForSale Providers
///
/// Riverpod providers for forSale module.
/// Uses pure Riverpod (no get_it/ServiceLocator).
library;

import 'package:equatable/equatable.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/providers/core_providers.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/data.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_controller.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';

// =============================================================================
// DATA LAYER PROVIDERS (Dependency Injection)
// =============================================================================

/// Provider for ILoggerService (uses core provider)
final forSaleLoggerServiceProvider = Provider<ILoggerService>((ref) {
  return ref.watch(loggerServiceProvider);
});

/// Provider for ForSaleRemoteDatasource
/// Direct backend API integration - NO collection dependency
final forSaleDatasourceProvider = Provider<ForSaleRemoteDatasource>((ref) {
  final apiClient = ref.watch(apiClientProvider);
  final logger = ref.watch(forSaleLoggerServiceProvider);
  return ForSaleRemoteDatasource(apiClient, logger: logger);
});

/// Provider for ForSaleRepository implementation
/// Uses ForSaleRemoteDatasource - direct backend API integration
final forSaleRepositoryProvider = Provider<ForSaleRepository>((ref) {
  final datasource = ref.watch(forSaleDatasourceProvider);
  final logger = ref.watch(forSaleLoggerServiceProvider);
  return ForSaleRepositoryImpl(datasource: datasource, logger: logger);
});

// =============================================================================
// APPLICATION LAYER PROVIDERS
// =============================================================================

/// Provider for ForSaleController
final forSaleControllerProvider = Provider<ForSaleController>((ref) {
  final repository = ref.watch(forSaleRepositoryProvider);
  final logger = ref.watch(forSaleLoggerServiceProvider);
  return ForSaleController(repository: repository, logger: logger);
});

// =============================================================================
// READ-ONLY PROVIDERS (UI Consumption)
// =============================================================================

/// Master Variety catalog from GET /api/v1/varieties.
///
/// AutoDispose: the create form is the only consumer and the list is small;
/// refetching on each open is cheap and avoids stale catalog after a
/// backend seed update. Throws on API error so AsyncValue surfaces the
/// failure — never silently returns an empty list that the form would
/// treat as a valid master catalog.
final masterVarietiesProvider =
    FutureProvider.autoDispose<List<VarietyMasterDto>>((ref) async {
      final datasource = ref.watch(forSaleDatasourceProvider);
      final result = await datasource.listVarieties();

      return result.fold(
        (error) => throw Exception(error),
        (response) => response.varieties,
      );
    });

/// ForSales list provider params.
///
/// Mirrors [GetForSalesParams] exactly: page, limit and an optional seller
/// scope. Nothing else is expressible, because nothing else reaches the
/// backend browse contract.
class ForSalesParams extends Equatable {
  final int page;
  final int limit;
  final String? sellerId;

  const ForSalesParams({this.page = 1, this.limit = 20, this.sellerId});

  GetForSalesParams toDomainParams() {
    return GetForSalesParams(
      page: page,
      limit: limit,
      sellerId: sellerId,
    );
  }

  ForSalesParams copyWith({int? page, int? limit, String? sellerId}) {
    return ForSalesParams(
      page: page ?? this.page,
      limit: limit ?? this.limit,
      sellerId: sellerId ?? this.sellerId,
    );
  }

  @override
  List<Object?> get props => [page, limit, sellerId];
}

/// Marketplace For Sale placement: organic page + its own promoted sidecar.
///
/// This is the ONLY provider that READS the For Sale `promoted_items` sidecar.
final marketplaceForSalePageProvider = FutureProvider.autoDispose
    .family<CommercePromotionPage<ForSale>, ForSalesParams>((
      ref,
      params,
    ) async {
      final controller = ref.watch(forSaleControllerProvider);
      final result = await controller.getForSaleMarketplacePage(
        params.toDomainParams(),
      );

      return result.fold((error) => throw Exception(error), (page) => page);
    });

/// Organic projection of the canonical For Sale placement page.
///
/// Kept as a typed organic read for callers/tests that do not render promoted
/// cards. It delegates to the page provider, so there is exactly ONE fetch
/// authority and one sidecar parse.
final forSalesProvider = FutureProvider.autoDispose
    .family<List<ForSale>, ForSalesParams>((ref, params) async {
      final page = await ref.watch(
        marketplaceForSalePageProvider(params).future,
      );
      return page.items;
    });

/// ForSale detail provider.
///
/// LIFETIME: `autoDispose` with NO keepAlive. The detail SCREEN's `ref.watch`
/// is the single lifetime owner — when the screen leaves the tree the entry is
/// released.
///
/// MENGAPA `ref.keepAlive()` DIBUNUH: with `autoDispose.family` and no
/// `close()` handle, an unconditional keepAlive makes every visited
/// `forSaleId` immortal for the whole app session. Browsing N products leaked
/// N ForSale payloads (each carrying product content + seller projection) and
/// N provider elements that were never disposed — monotonically increasing
/// memory and GC pressure, felt as "the app gets heavier the longer I use it".
/// Measured: 50 visited keys → 50 permanently retained entries.
///
/// Imperative consumers (`await ref.read(forSaleDetailProvider(id).future)`
/// from checkout / shipping quote) still work and still benefit from the
/// cache while the screen is mounted; an awaited `future` also survives its
/// own completion without a keepAlive handle.
final forSaleDetailProvider = FutureProvider.autoDispose
    .family<ForSale?, String>((ref, forSaleId) async {
      final controller = ref.watch(forSaleControllerProvider);
      final result = await controller.getForSaleById(forSaleId);

      return result.fold(
        (error) => throw Exception(error),
        (forSale) => forSale,
      );
    });

/// Seller forSales provider
final sellerForSalesProvider = FutureProvider.autoDispose
    .family<List<ForSale>, SellerForSalesParams>((ref, params) async {
      final controller = ref.watch(forSaleControllerProvider);
      final result = await controller.getSellerForSales(
        params.sellerId,
        page: params.page,
        pageSize: params.pageSize,
        includeWithdrawn: params.includeWithdrawn,
      );

      return result.fold(
        (error) => throw Exception(error),
        (forSales) => forSales,
      );
    });

class SellerForSalesParams extends Equatable {
  final String sellerId;
  final int page;
  final int pageSize;

  /// Opt into the owner's full inventory history (active + sold + withdrawn).
  /// Defaults to false: public/contextual surfaces (store tab, link pickers)
  /// must never see withdrawn items.
  final bool includeWithdrawn;

  const SellerForSalesParams({
    required this.sellerId,
    this.page = 1,
    this.pageSize = 20,
    this.includeWithdrawn = false,
  });

  @override
  List<Object?> get props => [sellerId, page, pageSize, includeWithdrawn];
}
