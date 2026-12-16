/// Auction Repository Interface
/// Pure Dart interface - no implementation details
library;

import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_bid.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';

import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';

/// Auction Repository Interface
///
/// Defines all auction-related operations without implementation details.
/// Implementations can use API, Firestore, or any other data source.
abstract class AuctionRepository {
  // ========== Auction CRUD Operations ==========

  /// Create new auction. A Product is created inline by the backend from
  /// the item fields below — there is no productId/forSaleId parameter.
  Future<Result<Auction>> createAuction({
    required String sellerId,
    String? sellerUsername,
    String? sellerFarmName,
    String? sellerAvatar,
    required String title,
    required String description,
    required List<String> mediaUrls,
    required KoiDetails koiDetails,
    required int openingBid,
    required int bidIncrement,
    int? buyNowPrice,
    required String startMode,
    DateTime? scheduledStartAt,

    /// Absolute end instant chosen by the seller. The backend derives and
    /// validates the initial duration (1 minute .. 96 hours).
    required DateTime endAt,

    /// Preparation-time range the seller needs after checkout (default 1–3 days).
    required PreparationTime preparationTime,

    /// Optional — an empty selection publishes anyway (delivery covered via
    /// a manual shipping quote). A non-empty selection is still validated
    /// server-side for ownership + active coverage.
    List<String> shippingSetupIds = const [],

    /// Stable idempotency key for this creation intent — reused verbatim on
    /// every retry of the same intent. Sent as the Idempotency-Key header.
    String? idempotencyKey,
  });

  /// Get auction by ID
  Future<Result<Auction>> getAuctionById(String auctionId);

  /// Get multiple auctions by IDs
  Future<Result<List<Auction>>> getAuctionsByIds(List<String> auctionIds);

  /// Get active auctions with filters
  Future<Result<List<Auction>>> getActiveAuctions({
    String? variety,
    double? minSize,
    double? maxSize,
    double? maxBid,
    int limit = 20,
    String? lastAuctionId,
  });

  /// Marketplace Auction placement read: organic page + the promoted sidecar
  /// belonging to that same page and cursor.
  ///
  /// Default is organic-only for repository doubles/non-marketplace ports;
  /// the production API implementation overrides this.
  Future<Result<CommercePromotionPage<Auction>>> getAuctionMarketplacePage({
    int limit = 20,
    String? cursor,
  }) async {
    final result = await getActiveAuctions(limit: limit, lastAuctionId: cursor);
    return result.fold(
      (error) => Result.error(
        error,
        code: result.errorCode,
        statusCode: result.statusCode,
        details: result.errorDetails,
      ),
      (items) => Result.success(CommercePromotionPage<Auction>(items: items)),
    );
  }

  /// Get user's auctions (seller dashboard)
  ///
  /// `lastAuctionId` is forwarded to the API as its `cursor` query parameter,
  /// which the backend parses as an RFC3339 timestamp — the created_at of the
  /// last row the caller already holds. Despite the parameter name it is NOT
  /// an auction id. See SellerAuctionsPagerController.loadMore().
  Future<Result<List<Auction>>> getUserAuctions({
    required String sellerId,
    AuctionStatus? status,
    int limit = 20,
    String? lastAuctionId,
  });

  /// Update auction
  Future<Result<Auction>> updateAuction(
    String auctionId,
    Map<String, dynamic> updates,
  );

  /// Cancel auction (seller only)
  Future<Result<void>> cancelAuction({
    required String auctionId,
    required String sellerId,
    required String reason,
  });

  /// Relist (republish) an auction that ended with no bids, or one that
  /// lapsed before activation (seller only).
  ///
  /// The backend requires the full create-form payload (fresh timing/pricing)
  /// and rejects any auction carrying a bid, winner or bound order.
  /// Variety source is optional: nil/nil keeps the current source; when
  /// either is set the backend rewrites variety_id/variety_custom together
  /// (XOR enforced server-side).
  Future<Result<void>> relistAuction({
    required String auctionId,
    required String title,
    required String description,
    required int openingBid,
    required int bidIncrement,
    int? buyNowPrice,
    required String startMode,
    DateTime? scheduledStartAt,
    required DateTime endAt,
    String? varietyId,
    String? varietyCustom,
  });

  // ========== Bidding Operations ==========

  /// Read-only Bid KYC preflight for the "Pasang Bid" CTA.
  ///
  /// [amount] is the exact proposed bid the caller will send to PlaceBid. The
  /// backend evaluates its canonical completed-purchase accumulation plus this
  /// candidate amount against the KYC threshold. The client never derives bid
  /// eligibility or lifetime accumulation itself.
  Future<Result<bool>> bidPreflight({
    required String auctionId,
    required int amount,
  });

  /// Place bid on auction
  Future<Result<AuctionBid>> placeBid({
    required String auctionId,
    required String bidderId,
    required int amount,
  });

  /// Get auction bids
  Future<Result<List<AuctionBid>>> getAuctionBids({
    required String auctionId,
    int limit = 50,
  });

  // PASS_21C: a dedicated buyNow() RPC method was removed here — it never
  // had a working backend endpoint (POST /auctions/:id/buy-now does not
  // exist) and was confirmed unreachable from any UI. The live buy-now flow
  // (auction_detail_screen.dart._handleBuyNow) routes through the generic
  // checkout screen instead, same as any other order-creation path.

  // ========== Bid-Win Settlement ==========
  // NO claim RPC exists (purged with the claim flow). The winner completes
  // the shared Checkout: POST /pricing/preview → POST /orders (bid-win
  // branch binds the auction settlement + creates the order in one tx).

  // ========== Real-time Streams ==========
  // LIST discovery is NOT a stream — one engine (Future) with ForSale lives
  // in the presentation providers (marketplaceAuctionsProvider etc).
  // Streams are reserved for live detail surfaces only.

  /// Watch single auction (for detail screen real-time updates)
  Stream<Auction?> watchAuction(String auctionId);

  /// Watch auction bids (for real-time bid updates)
  Stream<List<AuctionBid>> watchAuctionBids(String auctionId, {int limit = 50});
}

/// Create auction request params. A Product is created inline by the
/// backend from the item fields below — there is no productId/forSaleId.
class CreateAuctionParams {
  final String sellerId;
  final String? sellerUsername;
  final String? sellerFarmName;
  final String? sellerAvatar;
  final String title;
  final String description;
  final List<String> mediaUrls;
  final KoiDetails koiDetails;
  final int openingBid;
  final int bidIncrement;
  final int? buyNowPrice;
  final String startMode;
  final DateTime? scheduledStartAt;
  final DateTime endAt;

  /// Preparation-time range the seller needs after checkout (1–3 / 4–7 / 8–15
  /// days, default 1–3).
  final PreparationTime preparationTime;

  /// Optional — an empty selection publishes anyway (delivery covered via
  /// a manual shipping quote).
  final List<String> shippingSetupIds;

  const CreateAuctionParams({
    required this.sellerId,
    this.sellerUsername,
    this.sellerFarmName,
    this.sellerAvatar,
    required this.title,
    required this.description,
    required this.mediaUrls,
    required this.koiDetails,
    required this.openingBid,
    required this.bidIncrement,
    this.buyNowPrice,
    required this.startMode,
    this.scheduledStartAt,
    required this.endAt,
    required this.preparationTime,
    this.shippingSetupIds = const [],
  });
}
