/// For Sale Repository Interface
///
/// Repository for forSale - the For Sale selling surface over Product.
library;

import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';

/// ForSale repository interface
abstract class ForSaleRepository {
  /// Get list of forSales with optional filters
  Future<Result<List<ForSale>>> getForSales(GetForSalesParams params);

  /// Marketplace placement read: organic page + the promoted sidecar belonging
  /// to that same page.
  ///
  /// Default is organic-only for repository doubles/non-marketplace ports.
  /// The production API implementation overrides this and parses the canonical
  /// `promoted_items` sidecar.
  Future<Result<CommercePromotionPage<ForSale>>> getForSaleMarketplacePage(
    GetForSalesParams params,
  ) async {
    final result = await getForSales(params);
    return result.fold(
      (error) => Result.error(
        error,
        code: result.errorCode,
        statusCode: result.statusCode,
        details: result.errorDetails,
      ),
      (items) => Result.success(CommercePromotionPage<ForSale>(items: items)),
    );
  }

  /// Get For Sale by ID
  Future<Result<ForSale?>> getForSaleById(String forSaleId);

  /// Get forSales by seller ID.
  ///
  /// [includeWithdrawn] opts the owning seller into their full inventory
  /// history (active + sold + withdrawn). The backend excludes withdrawn by
  /// default and only honours this for the owner branch.
  Future<Result<List<ForSale>>> getSellerForSales(
    String sellerId, {
    int page,
    int pageSize,
    bool includeWithdrawn,
  });

  /// Create a new forSale.
  ///
  /// [idempotencyKey] is the stable creation-intent identity — the same key
  /// is reused on every retry of one intent so the backend can deduplicate.
  Future<Result<ForSale>> createForSale(
    CreateForSaleRequest request, {
    String? idempotencyKey,
  });

  /// Update a For Sale
  Future<Result<ForSale>> updateForSale(
    String forSaleId,
    UpdateForSaleRequest request,
  );

  /// Publish a private For Sale using its existing ID.
  Future<Result<ForSale>> publishForSale(String forSaleId);

  /// Relist a withdrawn For Sale using its existing ID (same identity,
  /// no duplicate; sold listings are never relistable).
  Future<Result<ForSale>> relistForSale(String forSaleId);

  /// Delete (withdraw) a For Sale — removes the listing from sale.
  /// Withdrawn listings stay hidden until relisted via relistForSale.
  Future<Result<void>> deleteForSale(String forSaleId);
}
