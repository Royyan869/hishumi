import 'package:hishumi/features/home/domain/domain.dart'; // R3.1: Import FeedItem from home domain

/// State untuk Feed Notifier
///
/// LOADING SEMANTICS (owner-locked Loading Foundation):
/// - [isLoading] + empty [items] = first load. The page may render
///   [LoadingIndicator] as the main content state.
/// - [isRefreshing] + non-empty [items] = refresh. Last-known-good items stay
///   visible with an update indicator; the page must never swap to full-page
///   loading or full-page error while items exist.
/// - [hasError] = first-load failure only (items empty → PageErrorState).
/// - [hasRefreshError] = refresh failure with old data preserved (items stay +
///   inline refresh-failure indication, never PageErrorState).
class FeedState {
  final List<FeedItem> items;
  final bool isLoading;
  final bool isLoadingMore;
  final bool isRefreshing;
  final bool hasError;
  final bool hasRefreshError;
  final bool hasReachedMax;

  const FeedState({
    this.items = const [],
    this.isLoading = false,
    this.isLoadingMore = false,
    this.isRefreshing = false,
    this.hasError = false,
    this.hasRefreshError = false,
    this.hasReachedMax = false,
  });

  FeedState copyWith({
    List<FeedItem>? items,
    bool? isLoading,
    bool? isLoadingMore,
    bool? isRefreshing,
    bool? hasError,
    bool? hasRefreshError,
    bool clearError = false,
    bool clearRefreshError = false,
    bool? hasReachedMax,
  }) {
    return FeedState(
      items: items ?? this.items,
      isLoading: isLoading ?? this.isLoading,
      isLoadingMore: isLoadingMore ?? this.isLoadingMore,
      isRefreshing: isRefreshing ?? this.isRefreshing,
      hasError: clearError ? false : (hasError ?? this.hasError),
      hasRefreshError: clearRefreshError
          ? false
          : (hasRefreshError ?? this.hasRefreshError),
      hasReachedMax: hasReachedMax ?? this.hasReachedMax,
    );
  }

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is FeedState &&
          other.items == items &&
          other.isLoading == isLoading &&
          other.isLoadingMore == isLoadingMore &&
          other.isRefreshing == isRefreshing &&
          other.hasError == hasError &&
          other.hasRefreshError == hasRefreshError &&
          other.hasReachedMax == hasReachedMax;

  @override
  int get hashCode => Object.hash(
    items,
    isLoading,
    isLoadingMore,
    isRefreshing,
    hasError,
    hasRefreshError,
    hasReachedMax,
  );
}
