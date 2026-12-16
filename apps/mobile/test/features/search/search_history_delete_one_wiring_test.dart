import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/domain/entities/search_history.dart';
import 'package:hishumi/features/search/search/domain/repositories/search_history_repository.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart';
import 'package:hishumi/features/search/search/presentation/screens/search_results_screen.dart';
import 'package:hishumi/features/search/search/presentation/widgets/search_history_list.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

class _FakeSearchHistoryRepository implements SearchHistoryRepository {
  _FakeSearchHistoryRepository(this._history);

  final List<SearchHistory> _history;
  final List<({String userId, String historyId})> deleteCalls = [];

  @override
  Future<Result<void>> clearSearchHistory(String userId) async {
    return Result.success(null);
  }

  @override
  Future<Result<void>> deleteSearchHistoryItem(
    String userId,
    String historyId,
  ) async {
    deleteCalls.add((userId: userId, historyId: historyId));
    _history.removeWhere(
      (item) => item.userId == userId && item.id == historyId,
    );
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

SearchHistory _searchHistoryFixture({
  required String id,
  required String userId,
  required String query,
}) {
  return SearchHistory(
    id: id,
    userId: userId,
    query: query,
    searchedAt: DateTime.parse('2026-08-12T00:00:00.000Z'),
  );
}

void main() {
  testWidgets('tapping delete on a search history row deletes that row by id', (
    tester,
  ) async {
    const userId = 'user-1';
    const historyId = 'history-1';
    const query = 'Kohaku';

    final repository = _FakeSearchHistoryRepository([
      _searchHistoryFixture(id: historyId, userId: userId, query: query),
    ]);

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          currentUserIdProvider.overrideWith((ref) => userId),
          searchHistoryRepositoryProvider.overrideWithValue(repository),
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

    final historyListFinder = find.byType(SearchHistoryList);
    final historyTitleFinder = find.descendant(
      of: historyListFinder,
      matching: find.text(query),
    );
    final deleteButtonFinder = find.descendant(
      of: historyListFinder,
      matching: find.byIcon(Icons.close),
    );

    expect(historyTitleFinder, findsOneWidget);

    await tester.tap(deleteButtonFinder);
    await tester.pumpAndSettle();

    expect(repository.deleteCalls, [(userId: userId, historyId: historyId)]);
    expect(historyTitleFinder, findsNothing);
  });
}
