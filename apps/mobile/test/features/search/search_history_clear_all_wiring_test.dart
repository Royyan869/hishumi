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
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

class _FakeSearchHistoryRepository implements SearchHistoryRepository {
  _FakeSearchHistoryRepository(this._history);

  final List<SearchHistory> _history;
  final List<String> clearCalls = [];

  @override
  Future<Result<void>> clearSearchHistory(String userId) async {
    clearCalls.add(userId);
    _history.removeWhere((item) => item.userId == userId);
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
  testWidgets(
    'tapping clear all clears search history through the canonical repository path',
    (tester) async {
      const userId = 'user-1';
      const query = 'Benigoi Deluxe';

      final repository = _FakeSearchHistoryRepository([
        _searchHistoryFixture(id: 'history-1', userId: userId, query: query),
      ]);

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            currentUserIdProvider.overrideWith((ref) => userId),
            searchHistoryRepositoryProvider.overrideWithValue(repository),
            searchApiServiceProvider.overrideWithValue(
              _EmptySearchApiService(),
            ),
          ],
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            home: const SearchResultsScreen(),
          ),
        ),
      );

      await tester.pumpAndSettle();

      expect(find.text(query), findsOneWidget);
      expect(find.text('Clear All'), findsOneWidget);

      await tester.tap(find.text('Clear All'));
      await tester.pumpAndSettle();

      expect(repository.clearCalls, [userId]);
      expect(find.text(query), findsNothing);
      expect(find.text('Clear All'), findsNothing);
    },
  );
}
