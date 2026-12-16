import 'dart:convert';

import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/rating/domain/entities/rating_entity.dart';

// Import data layer providers (already migrated to Riverpod)
// This re-exports IRatingRepository and provides ratingRepositoryProvider
import 'package:hishumi/domains/social/rating/data/rating_providers.dart';

part 'rating_provider.g.dart';

// =============================================================================
// DATA LAYER PROVIDERS - RE-EXPORT FROM DATA LAYER
// =============================================================================
// The following providers are now imported from data/rating_providers.dart:
// - ratingApiDatasourceProvider (uses apiClientProvider from core)
// - ratingRepositoryProvider (uses apiClientProvider from core)
//
// These are pure Riverpod providers - no ServiceLocator usage.

/// Get a profile owner's RECEIVED rating summary (the profile header surface).
///
/// BOTH review subtabs carry their own summary inside the canonical
/// [ratingProvider] family (direction = received/given); this provider stays
/// the received-scoped read for the header, backed by the same canonical
/// summary contract.
@riverpod
Future<Result<RatingSummary>> getUserRatingSummary(
  Ref ref, {
  required String userId,
}) async {
  final repository = ref.watch(ratingRepositoryProvider);
  return repository.getRatingSummary(
    ownerId: userId,
    direction: RatingSummaryDirection.received,
  );
}

/// Rating List State for displaying ratings (R-07: cursor pagination +
/// server-side star filter).
///
/// - [isLoading]   = first-page/context load (tab, user, or filter change)
/// - [isLoadingMore] = load-more in flight (shown separately from first load)
/// - [error]       = first-page failure (R-03 contract)
/// - [loadMoreError] = load-more failure; existing rows stay valid
/// - [nextCursor]  = the OPAQUE composite continuation token derived from
///   the last item (base64url "<unix-ns>|<rating-id>" — the canonical
///   backend cursor; ties at a page boundary are never skipped)
/// - [starFilter]  = active server-side 1-5 filter (null = all)
/// - [hasLoadedOnce] = a first-page request completed (success or error)
class RatingListState {
  final List<Rating> ratings;
  final bool isLoading;
  final bool isLoadingMore;
  final String? error;
  final String? loadMoreError;
  final String? nextCursor;
  final bool hasMore;
  final int? starFilter;
  final bool hasLoadedOnce;
  final RatingSummary? summary;

  const RatingListState({
    this.ratings = const [],
    this.isLoading = false,
    this.isLoadingMore = false,
    this.error,
    this.loadMoreError,
    this.nextCursor,
    this.hasMore = false,
    this.starFilter,
    this.hasLoadedOnce = false,
    this.summary,
  });

  RatingListState copyWith({
    List<Rating>? ratings,
    bool? isLoading,
    bool? isLoadingMore,
    String? error,
    String? loadMoreError,
    String? nextCursor,
    bool? hasMore,
    int? starFilter,
    bool? hasLoadedOnce,
    RatingSummary? summary,
    // R-03: a plain `error: null` cannot clear a previous error through the
    // `error ?? this.error` convention — callers that reset the error (load
    // start, successful reload, clearError) must pass clearError: true.
    bool clearError = false,
    bool clearLoadMoreError = false,
    bool clearCursor = false,
  }) {
    return RatingListState(
      ratings: ratings ?? this.ratings,
      isLoading: isLoading ?? this.isLoading,
      isLoadingMore: isLoadingMore ?? this.isLoadingMore,
      error: clearError ? null : (error ?? this.error),
      loadMoreError: clearLoadMoreError
          ? null
          : (loadMoreError ?? this.loadMoreError),
      nextCursor: clearCursor ? null : (nextCursor ?? this.nextCursor),
      hasMore: hasMore ?? this.hasMore,
      starFilter: starFilter ?? this.starFilter,
      hasLoadedOnce: hasLoadedOnce ?? this.hasLoadedOnce,
      summary: summary ?? this.summary,
    );
  }
}

/// CANONICAL Rating List Notifier for the profile reviews surface.
///
/// One notifier instance per list direction — the family key IS the subtab
/// side ([RatingSummaryDirection.received] / [RatingSummaryDirection.given]).
/// The two subtabs hold fully independent list/cursor/filter/summary state,
/// so they can be mounted side by side in a TabBarView without clobbering
/// each other (each panel additionally keeps its own keep-alive).
///
/// Handles loading user ratings (received or given) with cursor pagination
/// and the server-side star filter. The cursor is the canonical backend
/// one (Unix nanoseconds of created_at, strict older-than) derived from
/// the last loaded item — the backend response carries no next_cursor by
/// contract.
///
/// Business Truth (LOCKED):
/// - Rating is IMMUTABLE (no edit/delete, no helpful voting)
/// - Rating direction is BUYER → SELLER ONLY
@riverpod
class RatingNotifier extends _$RatingNotifier {
  /// Canonical page size (matches the backend default limit).
  static const int pageSize = 20;

  String? _userId;
  late RatingSummaryDirection _direction;
  // Request generation: bumped whenever the context (user/tab/filter) resets
  // so stale in-flight responses are dropped instead of polluting the list.
  int _requestSeq = 0;

  @override
  RatingListState build(RatingSummaryDirection direction) {
    _direction = direction;
    return const RatingListState();
  }

  /// OPAQUE composite cursor for the next page, derived from the LAST item
  /// of the current page: base64url (unpadded) of "<unix-ns>|<rating-id>".
  ///
  /// This is the single canonical cursor encoding — the exact inverse of
  /// the backend's ParseListCursor (golden cross-language contract: the
  /// Go FormatListCursor and this encoder must produce identical strings).
  /// Carrying the rating id alongside the timestamp makes the continuation
  /// lexicographic, so rows sharing the boundary created_at are never
  /// skipped or duplicated.
  static String encodeListCursor(Rating last) {
    final ns = last.createdAt.microsecondsSinceEpoch * 1000;
    final raw = '$ns|${last.id}';
    return base64Url.encode(utf8.encode(raw)).replaceAll('=', '');
  }

  /// Load the first page for a user context (received or given).
  ///
  /// Resets pagination, the star filter, and stale results — a new
  /// user/tab context never reuses the previous cursor or rows.
  ///
  /// The ACTIVE side's summary is fetched alongside the page and carried in
  /// [RatingListState.summary] for the filter-chip counts. It is an
  /// INDEPENDENT source: a failed list page still keeps whatever the summary
  /// returned, and a failed summary shows no count (never the other side's).
  Future<void> loadUserRatings({required String userId}) async {
    _userId = userId;
    final direction = _direction;
    final isReceived = direction == RatingSummaryDirection.received;
    final seq = ++_requestSeq;

    state = RatingListState(isLoading: true);

    final repository = ref.read(ratingRepositoryProvider);
    final ratingsResult = await (isReceived
        ? repository.getRatingsReceived(sellerId: userId, limit: pageSize)
        : repository.getRatingsGivenByUser(userId: userId, limit: pageSize));
    if (seq != _requestSeq) return; // context changed — drop stale result

    final summaryResult = await repository.getRatingSummary(
      ownerId: userId,
      direction: direction,
    );
    if (seq != _requestSeq) return;

    if (ratingsResult.isSuccess) {
      final page = ratingsResult.data!;
      state = RatingListState(
        ratings: page,
        nextCursor: page.isEmpty ? null : encodeListCursor(page.last),
        hasMore: page.length >= pageSize,
        hasLoadedOnce: true,
        summary: summaryResult.isSuccess ? summaryResult.data : null,
      );
    } else {
      // A failed LIST page must never erase the count source: the summary is a
      // SEPARATE async source (R-03 — "summary and list load separately"), so
      // the chips keep the counts the summary returned while the list region
      // shows its own error. Dropping it here made one subtab's counts depend
      // on its list request succeeding, which is how "Diterima shows counts,
      // Diberikan shows none" could happen with a perfectly good summary.
      state = RatingListState(
        error: ratingsResult.error,
        hasLoadedOnce: true,
        summary: summaryResult.isSuccess ? summaryResult.data : null,
      );
    }
  }

  /// Change the server-side star filter (1-5, or null for all).
  ///
  /// Resets the list and cursor to the first page of the FILTERED stream —
  /// rows from the previous filter never mix in. In-flight results for the
  /// old filter are dropped via the request generation guard.
  Future<void> setFilter(int? star) async {
    if (_userId == null) return;
    if (star == state.starFilter) return;
    final seq = ++_requestSeq;
    final userId = _userId!;
    final isReceived = _direction == RatingSummaryDirection.received;
    final previousSummary = state.summary;
    // The rail is part of the already-loaded context, not the request that is
    // in flight: keep hasLoadedOnce so the filter section stays mounted while
    // the filtered first page loads. Resetting it here unmounted the whole
    // rail for the duration of every filter request, which is the chip flash.
    final wasLoadedOnce = state.hasLoadedOnce;

    state = RatingListState(
      isLoading: true,
      starFilter: star,
      summary: previousSummary,
      hasLoadedOnce: wasLoadedOnce,
    );

    final repository = ref.read(ratingRepositoryProvider);
    final ratingsResult = await (isReceived
        ? repository.getRatingsReceived(
            sellerId: userId,
            limit: pageSize,
            ratingValue: star,
          )
        : repository.getRatingsGivenByUser(
            userId: userId,
            limit: pageSize,
            ratingValue: star,
          ));
    if (seq != _requestSeq) return; // filter/context changed — drop stale

    if (ratingsResult.isSuccess) {
      final page = ratingsResult.data!;
      state = RatingListState(
        ratings: page,
        nextCursor: page.isEmpty ? null : encodeListCursor(page.last),
        hasMore: page.length >= pageSize,
        starFilter: star,
        hasLoadedOnce: true,
        summary: previousSummary,
      );
    } else {
      state = RatingListState(
        error: ratingsResult.error,
        starFilter: star,
        hasLoadedOnce: true,
        summary: previousSummary,
      );
    }
  }

  /// Load the next page and append it (deduplicated by canonical rating id).
  /// No-op while another request is in flight, at the terminal page, or
  /// before a context is loaded.
  Future<void> loadMore() async {
    final userId = _userId;
    final cursor = state.nextCursor;
    if (userId == null ||
        state.isLoading ||
        state.isLoadingMore ||
        !state.hasMore ||
        cursor == null) {
      return;
    }
    final seq = _requestSeq;
    final star = state.starFilter;
    final isReceived = _direction == RatingSummaryDirection.received;

    state = state.copyWith(isLoadingMore: true, clearLoadMoreError: true);

    final repository = ref.read(ratingRepositoryProvider);
    final result = await (isReceived
        ? repository.getRatingsReceived(
            sellerId: userId,
            limit: pageSize,
            cursor: cursor,
            ratingValue: star,
          )
        : repository.getRatingsGivenByUser(
            userId: userId,
            limit: pageSize,
            cursor: cursor,
            ratingValue: star,
          ));
    if (seq != _requestSeq) return; // context changed — drop stale page

    if (result.isSuccess) {
      final page = result.data!;
      final existingIds = {for (final r in state.ratings) r.id};
      final merged = [
        ...state.ratings,
        ...page.where((r) => !existingIds.contains(r.id)),
      ];
      state = state.copyWith(
        ratings: merged,
        nextCursor: page.isEmpty ? null : encodeListCursor(page.last),
        hasMore: page.length >= pageSize,
        isLoadingMore: false,
        clearLoadMoreError: true,
      );
    } else {
      state = state.copyWith(isLoadingMore: false, loadMoreError: result.error);
    }
  }

  /// Retry a failed load-more without touching the rows already shown.
  Future<void> retryLoadMore() async {
    state = state.copyWith(clearLoadMoreError: true);
    await loadMore();
  }

  /// Clear error
  void clearError() {
    state = state.copyWith(clearError: true);
  }
}

/// Rating Management State
class RatingManagementState {
  final bool isProcessing;
  final String? error;

  const RatingManagementState({this.isProcessing = false, this.error});

  RatingManagementState copyWith({
    bool? isProcessing,
    String? error,
    // Same contract as RatingListState.copyWith: a plain `error: null`
    // cannot clear a previous error through the `error ?? this.error`
    // convention — callers that reset the error (submit start, successful
    // submit, clearError) must pass clearError: true.
    bool clearError = false,
  }) {
    return RatingManagementState(
      isProcessing: isProcessing ?? this.isProcessing,
      error: clearError ? null : (error ?? this.error),
    );
  }
}

/// CANONICAL Rating Management Notifier
///
/// Handles creating ratings for orders.
///
/// Business Truth (LOCKED):
/// - Rating is IMMUTABLE (no edit/delete)
/// - Only order-based ratings
@riverpod
class RatingManagement extends _$RatingManagement {
  @override
  RatingManagementState build() {
    return const RatingManagementState();
  }

  /// Create new rating for an order
  Future<Rating?> createRatingForOrder({
    required String orderId,
    required int ratingValue,
    String? comment,
  }) async {
    // Domain validation
    if (ratingValue < 1 || ratingValue > 5) {
      state = state.copyWith(isProcessing: false, error: 'RATING_OUT_OF_RANGE');
      return null;
    }

    // A new submit clears any previous error before entering processing.
    state = state.copyWith(isProcessing: true, clearError: true);

    final repository = ref.read(ratingRepositoryProvider);
    final result = await repository.createRatingForOrder(
      orderId: orderId,
      ratingValue: ratingValue,
      comment: comment,
    );

    if (result.isSuccess) {
      // Success never leaves a stale error behind.
      state = state.copyWith(isProcessing: false, clearError: true);
      return result.data;
    } else {
      state = state.copyWith(isProcessing: false, error: result.error);
      return null;
    }
  }

  /// Clear error
  void clearError() {
    state = state.copyWith(clearError: true);
  }
}
