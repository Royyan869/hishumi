/// Auction Notifier
/// Riverpod Notifier that replaces UseCase classes
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/auction_providers.dart'
    show auctionRepositoryProvider;
import 'auction_state.dart';
import 'seller_auctions_pager.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';

AuctionFailure _bidFailureFromCode(String? code) {
  switch (code) {
    case 'AUCTION_ENDED':
      return AuctionFailure.auctionEnded;
    case 'AUCTION_NOT_STARTED':
      return AuctionFailure.auctionNotStarted;
    case 'AUCTION_NOT_ACTIVE':
      return AuctionFailure.auctionInactive;
    case 'BID_TOO_LOW':
      return AuctionFailure.bidBelowMinimum;
    case 'EMAIL_VERIFICATION_REQUIRED':
      return AuctionFailure.emailVerificationRequired;
    default:
      return AuctionFailure.bidFailed;
  }
}

/// Auction Notifier
///
/// This notifier replaces the following UseCase classes:
/// - GetAuctionsUseCase → loadActiveAuctions, loadUserAuctions
/// - GetAuctionDetailUseCase → loadAuctionDetails
/// - PlaceBidUseCase → placeBid
/// - CreateAuctionUseCase → createAuction
/// - UpdateAuctionUseCase → updateAuction
/// - CancelAuctionUseCase → cancelAuction
/// - RelistAuction → relistAuction
///
/// Uses Riverpod Notifier for state management
class AuctionNotifier extends Notifier<AuctionNotifierState> {
  late AuctionRepository _auctionRepository;
  late ILoggerService _logger;

  // Synchronous double-submit guards for financial operations
  bool _isPlacingBid = false;

  @override
  AuctionNotifierState build() {
    // Dependencies will be injected via provider override
    // This is a placeholder - actual injection happens in provider
    _auctionRepository = ref.watch(auctionRepositoryProvider);
    _logger = ref.watch(loggerServiceProvider);

    return const AuctionNotifierState();
  }

  // ========== Auction List Operations ==========

  /// Load active auctions with filters
  Future<void> loadActiveAuctions({
    String? variety,
    double? minSize,
    double? maxSize,
    double? maxBid,
    int limit = 20,
  }) async {
    state = state.copyWith(isLoading: true, clearError: true);

    final result = await _auctionRepository.getActiveAuctions(
      variety: variety,
      minSize: minSize,
      maxSize: maxSize,
      maxBid: maxBid,
      limit: limit,
    );

    result.fold(
      (_) => state = state.copyWith(
        isLoading: false,
        failure: AuctionFailure.loadFailed,
      ),
      (auctions) => state = state.copyWith(
        auctions: auctions,
        isLoading: false,
        failure: null,
      ),
    );
  }

  /// Load user's auctions (seller dashboard)
  Future<void> loadUserAuctions({
    required String sellerId,
    AuctionStatus? status,
    int limit = 20,
  }) async {
    state = state.copyWith(isLoading: true, clearError: true);

    final result = await _auctionRepository.getUserAuctions(
      sellerId: sellerId,
      status: status,
      limit: limit,
    );

    result.fold(
      (_) => state = state.copyWith(
        isLoading: false,
        failure: AuctionFailure.loadFailed,
      ),
      (auctions) => state = state.copyWith(
        auctions: auctions,
        isLoading: false,
        failure: null,
      ),
    );
  }

  // ========== Auction Detail Operations ==========

  /// Load auction details
  Future<void> loadAuctionDetails(String auctionId) async {
    state = state.copyWith(isLoading: true, clearError: true);

    final result = await _auctionRepository.getAuctionById(auctionId);

    result.fold(
      (_) => state = state.copyWith(
        isLoading: false,
        failure: AuctionFailure.loadFailed,
      ),
      (auction) {
        state = state.copyWith(
          selectedAuction: auction,
          isLoading: false,
          failure: null,
        );

        // Note: View tracking is handled by backend automatically via GET endpoint
      },
    );
  }

  /// Load auction bids
  Future<void> loadAuctionBids(String auctionId, {int limit = 50}) async {
    final result = await _auctionRepository.getAuctionBids(
      auctionId: auctionId,
      limit: limit,
    );

    result.fold(
      (_) => state = state.copyWith(failure: AuctionFailure.loadFailed),
      (bids) => state = state.copyWith(bids: bids),
    );
  }

  // ========== Bidding Operations ==========

  /// Place bid on auction
  ///
  /// BACKEND AUTHORITY: The following validations use DERIVED PRESENTATION STATE
  /// for UX optimization (fail fast). The BACKEND is the FINAL AUTHORITY for all
  /// business decisions. These client-side checks are purely for better UX.
  ///
  /// Business Rules:
  /// - Auction must be active
  /// - Auction must not have ended
  /// - Bid amount must be >= minimum bid
  /// - User cannot bid on own auction
  Future<bool> placeBid({
    required String auctionId,
    required String bidderId,
    required int amount,
  }) async {
    // Synchronous guard - prevent double-tap
    if (_isPlacingBid) return false;
    _isPlacingBid = true;

    try {
      state = state.copyWith(isPlacingBid: true, clearError: true);

      // Get auction first for validation
      final auctionResult = await _auctionRepository.getAuctionById(auctionId);

      return auctionResult.fold(
        (_) {
          state = state.copyWith(
            isPlacingBid: false,
            failure: AuctionFailure.loadFailed,
          );
          return false;
        },
        (auction) async {
          // BOUNDARY NORMALIZATION (PHASE 1D):
          // UX pre-validation checks - backend is final authority
          // These provide better UX by failing fast before API call
          // The backend will enforce all business rules definitively

          // Validate auction is active and can accept bids
          if (!auction.isActive) {
            state = state.copyWith(
              isPlacingBid: false,
              failure: auction.status == AuctionStatus.ended
                  ? AuctionFailure.auctionEnded
                  : auction.status == AuctionStatus.scheduled
                  ? AuctionFailure.auctionNotStarted
                  : AuctionFailure.auctionInactive,
            );
            return false;
          }

          // LOCAL COMPUTATION: UX optimization - backend is final authority
          // Derived from factual fields: currentBid + bidIncrement
          // Validate bid amount
          final minimumBid = auction.currentBid + auction.bidIncrement;
          if (amount < minimumBid) {
            state = state.copyWith(
              isPlacingBid: false,
              failure: AuctionFailure.bidBelowMinimum,
              minimumBid: minimumBid.round(),
            );
            return false;
          }

          // Validate user is not seller
          if (auction.sellerId == bidderId) {
            state = state.copyWith(
              isPlacingBid: false,
              failure: AuctionFailure.bidOwnAuction,
            );
            return false;
          }

          // Log high-value bids (MVP: trust-based without escrow)
          if (amount >= 500000) {
            _logger.warning(
              'High-value bid without escrow (MVP mode)',
              extra: {
                'auctionId': auctionId,
                'bidderId': bidderId,
                'bidAmount': amount,
              },
            );
          }

          // Place bid
          final result = await _auctionRepository.placeBid(
            auctionId: auctionId,
            bidderId: bidderId,
            amount: amount,
          );

          if (result.isError) {
            state = state.copyWith(
              isPlacingBid: false,
              failure: _bidFailureFromCode(result.errorCode),
              errorCode: result.errorCode,
              errorDetails: result.errorDetails,
            );
            return false;
          }
          state = state.copyWith(
            isPlacingBid: false,
            failure: null,
            success: AuctionSuccessAction.bidPlaced,
          );
          await loadAuctionDetails(auctionId);
          await loadAuctionBids(auctionId);
          ref.invalidate(auctionStreamProvider(auctionId));
          ref.invalidate(auctionBidsStreamProvider(auctionId));
          return true;
        },
      );
    } finally {
      // Always reset guard in finally
      _isPlacingBid = false;
    }
  }

  // ========== Auction CRUD Operations ==========

  /// Create new auction. A Product is created inline by the backend from
  /// the item fields below — there is no productId/forSaleId parameter.
  Future<bool> createAuction({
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
    required DateTime endAt,
    required PreparationTime preparationTime,
    List<String> shippingSetupIds = const [],
    String? idempotencyKey,
  }) async {
    state = state.copyWith(isCreating: true, clearError: true);

    final result = await _auctionRepository.createAuction(
      sellerId: sellerId,
      sellerUsername: sellerUsername,
      sellerFarmName: sellerFarmName,
      sellerAvatar: sellerAvatar,
      title: title,
      description: description,
      mediaUrls: mediaUrls,
      koiDetails: koiDetails,
      openingBid: openingBid,
      bidIncrement: bidIncrement,
      buyNowPrice: buyNowPrice,
      startMode: startMode,
      scheduledStartAt: scheduledStartAt,
      endAt: endAt,
      preparationTime: preparationTime,
      shippingSetupIds: shippingSetupIds,
      idempotencyKey: idempotencyKey,
    );

    if (result.isError) {
      state = state.copyWith(
        isCreating: false,
        failure: AuctionFailure.createFailed,
        errorCode: result.errorCode,
        errorDetails: result.errorDetails,
      );
      return false;
    }

    state = state.copyWith(
      isCreating: false,
      failure: null,
      success: AuctionSuccessAction.created,
      selectedAuction: result.data,
    );
    // Invalidate discovery lists (one engine — Future) so marketplace/showcase reflect new auction immediately.
    try {
      ref.invalidate(marketplaceAuctionPageProvider);
      ref.invalidate(marketplaceAuctionsProvider);
      ref.invalidate(sellerAuctionsProvider(sellerId));
      // My Auctions surface — the canonical owner-inventory pager — must
      // reflect the new auction while it is alive.
      ref.invalidate(sellerAuctionsPagerProvider);
    } catch (_) {}
    return true;
  }

  /// Update auction
  Future<bool> updateAuction(
    String auctionId,
    Map<String, dynamic> updates,
  ) async {
    state = state.copyWith(isUpdating: true, clearError: true);

    final result = await _auctionRepository.updateAuction(auctionId, updates);

    return result.fold(
      (_) {
        state = state.copyWith(
          isUpdating: false,
          failure: AuctionFailure.updateFailed,
        );
        return false;
      },
      (auction) {
        state = state.copyWith(
          isUpdating: false,
          failure: null,
          success: AuctionSuccessAction.updated,
          selectedAuction: auction,
        );
        return true;
      },
    );
  }

  /// Cancel auction
  Future<bool> cancelAuction({
    required String auctionId,
    required String sellerId,
    required String reason,
  }) async {
    state = state.copyWith(isLoading: true, clearError: true);

    final result = await _auctionRepository.cancelAuction(
      auctionId: auctionId,
      sellerId: sellerId,
      reason: reason,
    );

    return result.fold(
      (_) {
        state = state.copyWith(
          isLoading: false,
          failure: AuctionFailure.cancelFailed,
        );
        return false;
      },
      (_) {
        state = state.copyWith(
          isLoading: false,
          failure: null,
          success: AuctionSuccessAction.cancelled,
        );
        // Reload auction to get updated status
        loadAuctionDetails(auctionId);
        return true;
      },
    );
  }

  /// Relist (republish) an auction that ended with no bids, or one that
  /// lapsed before activation.
  ///
  /// The backend decides whether the auction is relistable; this only reports
  /// the outcome so the caller can refresh the inventory or surface failure.
  Future<bool> relistAuction({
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
  }) async {
    state = state.copyWith(isLoading: true, clearError: true);

    final result = await _auctionRepository.relistAuction(
      auctionId: auctionId,
      title: title,
      description: description,
      openingBid: openingBid,
      bidIncrement: bidIncrement,
      buyNowPrice: buyNowPrice,
      startMode: startMode,
      scheduledStartAt: scheduledStartAt,
      endAt: endAt,
      varietyId: varietyId,
      varietyCustom: varietyCustom,
    );

    return result.fold(
      (_) {
        state = state.copyWith(
          isLoading: false,
          failure: AuctionFailure.relistFailed,
        );
        return false;
      },
      (_) {
        state = state.copyWith(
          isLoading: false,
          failure: null,
          success: AuctionSuccessAction.relisted,
        );
        loadAuctionDetails(auctionId);
        return true;
      },
    );
  }

  // ========== Utility Methods ==========

  /// Clear error
  void clearError() {
    state = state.copyWith(clearError: true);
  }

  /// Clear success message
  void clearSuccess() {
    state = state.copyWith(clearSuccess: true);
  }

  /// Reset state
  void reset() {
    state = const AuctionNotifierState();
  }
}

/// Auction Notifier Provider
final auctionNotifierProvider =
    NotifierProvider<AuctionNotifier, AuctionNotifierState>(
      AuctionNotifier.new,
    );

// ========== Unified Discovery Providers (ONE ENGINE — FutureProvider, like ForSale) ==========
// Business truth: marketplace/showcase list is discovery (scheduled+active), not live.
// Live is detail/bids only. Using FutureProvider + pull-to-refresh + invalidate
// mirrors forSalesProvider and removes Timer/StreamController complexity.

/// Marketplace Auction placement: organic page + its own promoted sidecar.
///
/// The defensible discovery cutoff is applied to the ORGANIC rows before
/// insertion, so a promoted index can never point past the visible page.
final marketplaceAuctionPageProvider =
    FutureProvider.autoDispose<CommercePromotionPage<Auction>>((ref) async {
      final repository = ref.watch(auctionRepositoryProvider);
      final result = await repository.getAuctionMarketplacePage(limit: 50);
      return result.fold((e) => throw Exception(e), (page) {
        final now = DateTime.now();
        final cutoff = now.subtract(const Duration(minutes: 5));
        return CommercePromotionPage<Auction>(
          items: page.items.where((a) => a.endTime.isAfter(cutoff)).toList(),
          promotedItems: page.promotedItems,
          hasMore: page.hasMore,
          nextCursor: page.nextCursor,
        );
      });
    });

/// Marketplace auctions — canonical organic discovery (scheduled+active, like
/// ForSale active). Replaces polling StreamProvider; immediate fetch, no Timer.
///
/// ORDERING: the backend browse order (`created_at DESC`) is preserved as-is.
/// There is deliberately NO client-side re-sort: re-ordering the newest 50 rows
/// by `endTime` produced a misleading "ending soon" order that ignored every
/// older auction still live. Sort is a search-only capability.
///
/// This is an organic projection of [marketplaceAuctionPageProvider]: one fetch
/// authority, one sidecar parse, no duplicate request.
final marketplaceAuctionsProvider = FutureProvider.autoDispose<List<Auction>>((
  ref,
) async {
  final page = await ref.watch(marketplaceAuctionPageProvider.future);
  return page.items;
});

/// Seller showcase auctions — mirrors sellerForSalesProvider (Future, not Stream).
/// Limit 50 = backend max (auction max 50, for-sale 100). 100 was 400.
final sellerAuctionsProvider = FutureProvider.autoDispose
    .family<List<Auction>, String>((ref, sellerId) async {
      final repository = ref.watch(auctionRepositoryProvider);
      final result = await repository.getUserAuctions(
        sellerId: sellerId,
        limit: 50,
      );
      return result.fold((e) => throw Exception(e), (a) => a);
    });

/// Stream provider for auction detail (real-time updates).
///
/// autoDispose: the payload is viewer-scoped (`viewer_rank`,
/// `viewer_capabilities`). When the detail screen leaves the tree — including
/// a sign-out / account switch — the stream must be torn down so the next
/// viewer never receives the previous viewer's cached snapshot. Disposal also
/// stops the repository polling loop when no live surface remains.
final auctionStreamProvider = StreamProvider.autoDispose
    .family<Auction?, String>((ref, auctionId) {
      final repository = ref.watch(auctionRepositoryProvider);
      return repository.watchAuction(auctionId);
    });

/// Stream provider for auction bids (real-time updates). Viewer-scoped for the
/// same reason as [auctionStreamProvider]; disposed with the detail screen.
final auctionBidsStreamProvider = StreamProvider.autoDispose
    .family<List<AuctionBid>, String>((ref, auctionId) {
      final repository = ref.watch(auctionRepositoryProvider);
      return repository.watchAuctionBids(auctionId, limit: 50);
    });

// ========== Future Providers (for single fetch) ==========

/// Future provider for auction detail.
///
/// LIFETIME: `autoDispose` with NO keepAlive — the detail screen's `ref.watch`
/// owns the entry, and the imperative consumers
/// (`await ref.read(auctionDetailProvider(id).future)` from checkout /
/// shipping quote) still work without a keepAlive handle.
///
/// MENGAPA `ref.keepAlive()` DIBUNUH: identical defect to
/// `forSaleDetailProvider`. An unconditional keepAlive on a
/// `FutureProvider.family` with no `close()` makes every visited `auctionId`
/// immortal for the session — browsing N auctions leaked N auction payloads
/// plus N undisposed provider elements, growing memory and GC pressure for the
/// whole session.
final auctionDetailProvider = FutureProvider.autoDispose.family<Auction?, String>((
  ref,
  auctionId,
) async {
  final repository = ref.watch(auctionRepositoryProvider);
  final result = await repository.getAuctionById(auctionId);

  return result.fold((error) => throw Exception(error), (auction) => auction);
});

/// Future provider for auction bids.
///
/// LIFETIME: `autoDispose` for the same reason as [auctionDetailProvider] —
/// a plain `FutureProvider.family` retains one entry per `auctionId` for the
/// whole session. The only consumers are the realtime reconciler
/// (`ref.invalidate`) and the detail surface; neither needs a permanent entry.
final auctionBidsProvider = FutureProvider.autoDispose
    .family<List<AuctionBid>, String>((ref, auctionId) async {
      final repository = ref.watch(auctionRepositoryProvider);
      final result = await repository.getAuctionBids(auctionId: auctionId);

      return result.fold((error) => throw Exception(error), (bids) => bids);
    });
