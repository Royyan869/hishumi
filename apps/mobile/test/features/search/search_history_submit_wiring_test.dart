import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/domain/entities/search_history.dart';
import 'package:hishumi/features/search/search/domain/repositories/search_history_repository.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart';
import 'package:hishumi/features/search/search/presentation/screens/search_results_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

class _FakeSearchHistoryRepository implements SearchHistoryRepository {
  _FakeSearchHistoryRepository(this._history);

  final List<SearchHistory> _history;
  final List<SearchHistory> savedItems = [];

  @override
  Future<Result<void>> clearSearchHistory(String userId) async {
    return Result.success(null);
  }

  @override
  Future<Result<void>> deleteSearchHistoryItem(
    String userId,
    String historyId,
  ) async {
    return Result.success(null);
  }

  @override
  Future<Result<List<SearchHistory>>> getSearchHistory(
    String userId, {
    int limit = 10,
  }) async {
    return Result.success(List<SearchHistory>.from(_history));
  }

  @override
  Future<Result<void>> saveSearchHistory(SearchHistory history) async {
    savedItems.add(history);
    _history.add(history);
    return Result.success(null);
  }
}

class _EmptySearchApiService implements SearchApiService {
  @override
  Future<PostSearchResponseDto> searchPosts({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async => PostSearchResponseDto(
    query: query,
    posts: const [],
    total: 0,
    limit: limit,
    offset: offset,
  );

  @override
  Future<AuctionSearchResponseDto> searchAuctions({
    required String query,
    int limit = 20,
    int offset = 0,
    String sortBy = 'relevance',
    String sortDir = 'desc',
    int? minPrice,
    int? maxPrice,
    String? variety,
    String? provinceId,
    String? cityId,
    SearchFilters? filters,
  }) async => AuctionSearchResponseDto(
    query: query,
    auctions: const [],
    total: 0,
    limit: limit,
    offset: offset,
  );

  @override
  Future<ForSaleSearchResponseDto> searchForSale({
    required String query,
    String? cursor,
    int limit = 20,
    int? minPrice,
    int? maxPrice,
    String? variety,
    String? provinceId,
    String? cityId,
    SearchFilters? filters,
  }) async => ForSaleSearchResponseDto(
    forSales: const [],
    nextCursor: null,
    hasMore: false,
  );

  @override
  Future<UserSearchResponseDto> searchUsers({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async => UserSearchResponseDto(
    query: query,
    users: const [],
    total: 0,
    limit: limit,
    offset: offset,
  );

  @override
  Future<List<SearchHistoryDto>> getSearchHistory({int limit = 20}) async =>
      const [];

  @override
  Future<void> clearSearchHistory() async {}

  @override
  Future<void> saveSearchHistory({required String query}) async {}

  @override
  Future<void> deleteSearchHistoryItem(String historyId) async {}
}

class _RecordingNavigationHandler extends Fake implements NavigationHandler {}

void main() {
  testWidgets('SearchResultsScreen submit saves history exactly once', (
    tester,
  ) async {
    const userId = 'user-1';
    const query = 'Kohaku';

    final repository = _FakeSearchHistoryRepository(<SearchHistory>[]);
    final navigationHandler = _RecordingNavigationHandler();

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          currentUserIdProvider.overrideWith((ref) => userId),
          searchHistoryRepositoryProvider.overrideWithValue(repository),
          navigationHandlerProvider.overrideWithValue(navigationHandler),
          searchApiServiceProvider.overrideWithValue(_EmptySearchApiService()),
        ],
        child: MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          home: const SearchResultsScreen(),
        ),
      ),
    );

    await tester.pumpAndSettle();

    final searchField = find.byType(TextField);
    expect(searchField, findsOneWidget);

    await tester.enterText(searchField, query);
    await tester.testTextInput.receiveAction(TextInputAction.search);
    await tester.pumpAndSettle();

    expect(repository.savedItems, hasLength(1));
    final savedHistory = repository.savedItems.single;
    expect(savedHistory.query, query);
    expect(savedHistory.userId, userId);
    expect(savedHistory.id, isNotEmpty);
  });
}
