/// Auction State
/// Sealed classes for type-safe state management
library;

import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';

/// Typed failure vocabulary for auction operations.
///
/// Display copy lives in the ARB catalog and is resolved by presentation; the
/// state never carries sentences.
enum AuctionFailure {
  loadFailed,
  auctionEnded,
  auctionNotStarted,
  auctionInactive,
  bidBelowMinimum,
  bidOwnAuction,
  emailVerificationRequired,
  bidFailed,
  createFailed,
  updateFailed,
  cancelFailed,
  relistFailed,
}

/// Typed success vocabulary for auction operations.
enum AuctionSuccessAction { bidPlaced, created, updated, cancelled, relisted }

/// Base auction state
sealed class AuctionState {
  const AuctionState();
}

/// Initial state
class AuctionInitial extends AuctionState {
  const AuctionInitial();
}

/// Loading state
class AuctionLoading extends AuctionState {
  const AuctionLoading();
}

/// Data loaded state
class AuctionData extends AuctionState {
  final Auction auction;
  const AuctionData(this.auction);
}

/// Auction list loaded state
class AuctionListData extends AuctionState {
  final List<Auction> auctions;
  const AuctionListData(this.auctions);
}

/// Bids loaded state
class AuctionBidsData extends AuctionState {
  final List<AuctionBid> bids;
  const AuctionBidsData(this.bids);
}

/// Auction Notifier State (combined)
///
/// This is the main state class used by AuctionNotifier
/// It contains all possible states for auction operations
class AuctionNotifierState {
  final List<Auction> auctions;
  final Auction? selectedAuction;
  final List<AuctionBid> bids;
  final bool isLoading;
  final bool isPlacingBid;
  final bool isCreating;
  final bool isUpdating;
  final AuctionFailure? failure;
  final int? minimumBid;

  /// Machine-readable code for the backend failure, when present.
  final String? errorCode;

  /// Structured details from the API error response (e.g.
  /// `{"permanent_ban": true, "active_strikes": 4}`). Null when no details
  /// were provided or the error is transport-level.
  final Map<String, dynamic>? errorDetails;
  final AuctionSuccessAction? success;

  const AuctionNotifierState({
    this.auctions = const [],
    this.selectedAuction,
    this.bids = const [],
    this.isLoading = false,
    this.isPlacingBid = false,
    this.isCreating = false,
    this.isUpdating = false,
    this.failure,
    this.minimumBid,
    this.errorCode,
    this.errorDetails,
    this.success,
  });

  AuctionNotifierState copyWith({
    List<Auction>? auctions,
    Auction? selectedAuction,
    List<AuctionBid>? bids,
    bool? isLoading,
    bool? isPlacingBid,
    bool? isCreating,
    bool? isUpdating,
    AuctionFailure? failure,
    int? minimumBid,
    String? errorCode,
    Map<String, dynamic>? errorDetails,
    AuctionSuccessAction? success,
    bool clearError = false,
    bool clearSuccess = false,
  }) {
    return AuctionNotifierState(
      auctions: auctions ?? this.auctions,
      selectedAuction: selectedAuction ?? this.selectedAuction,
      bids: bids ?? this.bids,
      isLoading: isLoading ?? this.isLoading,
      isPlacingBid: isPlacingBid ?? this.isPlacingBid,
      isCreating: isCreating ?? this.isCreating,
      isUpdating: isUpdating ?? this.isUpdating,
      failure: clearError ? null : (failure ?? this.failure),
      minimumBid: clearError ? null : (minimumBid ?? this.minimumBid),
      errorCode: clearError ? null : (errorCode ?? this.errorCode),
      errorDetails: clearError ? null : (errorDetails ?? this.errorDetails),
      success: clearSuccess ? null : (success ?? this.success),
    );
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;
    return other is AuctionNotifierState &&
        other.auctions == auctions &&
        other.selectedAuction == selectedAuction &&
        other.bids == bids &&
        other.isLoading == isLoading &&
        other.isPlacingBid == isPlacingBid &&
        other.isCreating == isCreating &&
        other.isUpdating == isUpdating &&
        other.failure == failure &&
        other.minimumBid == minimumBid &&
        other.errorCode == errorCode &&
        other.errorDetails == errorDetails &&
        other.success == success;
  }

  @override
  int get hashCode =>
      auctions.hashCode ^
      selectedAuction.hashCode ^
      bids.hashCode ^
      isLoading.hashCode ^
      isPlacingBid.hashCode ^
      isCreating.hashCode ^
      isUpdating.hashCode ^
      failure.hashCode ^
      minimumBid.hashCode ^
      errorCode.hashCode ^
      errorDetails.hashCode ^
      success.hashCode;
}
