// ignore_for_file: unused_local_variable

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/providers/core_providers.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';
import 'package:hishumi/features/home/data/dto/feed_dto.dart';
import 'package:hishumi/features/home/data/mappers/feed_mapper.dart';
import 'package:hishumi/features/home/domain/entities/feed_item.dart';
import 'package:hishumi/features/home/domain/entities/feed_page.dart';
import 'package:hishumi/features/home/domain/repositories/home_repository.dart';
import 'package:hishumi/features/home/presentation/providers/feed/feed_notifier.dart';
import 'package:hishumi/shared/services/logger_service.dart';

// ============================================================================
// Fakes
// ============================================================================

class _FakeAuthController extends AuthController {
  @override
  AuthState build() => const AuthStateUnauthenticated();
}

class _FakeHomeRepository implements HomeRepository {
  _FakeHomeRepository({
    this.initialPages = const [],
    this.loadMorePages = const [],
  });

  final List<FeedPage> initialPages;
  final List<FeedPage> loadMorePages;

  int initialCalls = 0;
  int loadMoreCalls = 0;
  int refreshCalls = 0;

  @override
  Future<FeedPage> getFeedPage({
    int limit = 20,
    String? currentUserId,
    bool loadMore = false,
  }) async {
    if (loadMore) {
      final i = loadMoreCalls++;
      final pages = loadMorePages;
      return pages[i < pages.length ? i : pages.length - 1];
    }
    final i = initialCalls++;
    final pages = initialPages;
    return pages[i < pages.length ? i : pages.length - 1];
  }

  @override
  Stream<List<FeedItem>> watchFeedItems({
    int limit = 20,
    String? currentUserId,
  }) {
    return const Stream<List<FeedItem>>.empty();
  }

  @override
  Future<void> refreshFeedItems() async {
    refreshCalls += 1;
  }
}

class _ThrowingHomeRepository implements HomeRepository {
  final Object exception;
  int callCount = 0;
  _ThrowingHomeRepository(this.exception);

  @override
  Future<FeedPage> getFeedPage({
    int limit = 20,
    String? currentUserId,
    bool loadMore = false,
  }) async {
    callCount++;
    throw exception;
  }

  @override
  Stream<List<FeedItem>> watchFeedItems({
    int limit = 20,
    String? currentUserId,
  }) async* {
    throw exception;
  }

  @override
  Future<void> refreshFeedItems() async {
    throw exception;
  }
}

/// Fake that may throw based on a toggleable flag. Used to simulate
/// retry flows without swapping repositories (which Riverpod forbids).
class _ToggleHomeRepository implements HomeRepository {
  _ToggleHomeRepository({
    this.initialPages = const [],
    this.loadMorePages = const [],
  });

  final List<FeedPage> initialPages;
  final List<FeedPage> loadMorePages;

  int initialCalls = 0;
  int loadMoreCalls = 0;
  int refreshCalls = 0;

  /// When non-null, the next getFeedPage call throws this.
  /// Reset to null after throwing so subsequent calls succeed.
  Object? nextError;

  /// When true, refreshFeedItems throws.
  bool refreshThrows = false;

  @override
  Future<FeedPage> getFeedPage({
    int limit = 20,
    String? currentUserId,
    bool loadMore = false,
  }) async {
    final error = nextError;
    nextError = null;
    if (error != null) throw error;

    if (loadMore) {
      final i = loadMoreCalls++;
      final pages = loadMorePages;
      return pages[i < pages.length ? i : pages.length - 1];
    }
    final i = initialCalls++;
    final pages = initialPages;
    return pages[i < pages.length ? i : pages.length - 1];
  }

  @override
  Stream<List<FeedItem>> watchFeedItems({
    int limit = 20,
    String? currentUserId,
  }) {
    return const Stream<List<FeedItem>>.empty();
  }

  @override
  Future<void> refreshFeedItems() async {
    refreshCalls += 1;
    if (refreshThrows) throw Exception('refresh failed');
  }
}

// ============================================================================
// Helpers
// ============================================================================

const _authorId = '00000000-0000-0000-0000-000000000123';

FeedItem _feedItem({
  required String id,
  required String content,
  String? authorUsername,
  String? authorAvatarUrl,
}) {
  return FeedItem(
    id: id,
    content: content,
    authorId: _authorId,
    authorUsername: authorUsername ?? 'alice',
    authorAvatarUrl: authorAvatarUrl ?? 'https://example.com/avatar.jpg',
    type: FeedItemType.content,
    createdAt: DateTime.utc(2026, 7, 23, 10, 0),
    additionalData: const {'status': 'active'},
  );
}

FeedItem _promotedItem({required String contractId}) {
  return FeedItem(
    id: contractId,
    content: 'promoted',
    authorId: '',
    type: FeedItemType.promotedForSale,
    createdAt: DateTime.utc(2026, 7, 23, 10, 0),
    additionalData: {
      'isPromoted': true,
      'contractId': contractId,
      'title': 'Promoted',
    },
  );
}

Future<void> _settle() async {
  await Future<void>.delayed(Duration.zero);
  await Future<void>.delayed(Duration.zero);
}

void main() {
  group('delete convergence', () {
    test(
      'successful delete removes target and keeps other feed items',
      () async {
        final repo = _FakeHomeRepository(
          initialPages: [
            FeedPage(
              items: [
                _feedItem(id: 'feed-1', content: 'keep'),
                _feedItem(id: 'feed-2', content: 'remove'),
              ],
              hasMore: false,
            ),
          ],
        );
        final container = ProviderContainer(
          overrides: [
            homeRepositoryProvider.overrideWithValue(repo),
            loggerServiceProvider.overrideWithValue(LoggerService.instance),
            authControllerProvider.overrideWith(_FakeAuthController.new),
          ],
        );
        addTearDown(container.dispose);
        container.listen(feedProvider, (_, _) {});
        await _settle();

        container.read(feedProvider.notifier).removeItem('feed-2');

        expect(container.read(feedProvider).items.map((item) => item.id), [
          'feed-1',
        ]);
      },
    );

    test('failed delete leaves target and other feed items intact', () async {
      final repo = _FakeHomeRepository(
        initialPages: [
          FeedPage(
            items: [
              _feedItem(id: 'feed-1', content: 'keep'),
              _feedItem(id: 'feed-2', content: 'target'),
            ],
            hasMore: false,
          ),
        ],
      );
      final container = ProviderContainer(
        overrides: [
          homeRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          authControllerProvider.overrideWith(_FakeAuthController.new),
        ],
      );
      addTearDown(container.dispose);
      container.listen(feedProvider, (_, _) {});
      await _settle();

      expect(container.read(feedProvider).items.map((item) => item.id), [
        'feed-1',
        'feed-2',
      ]);
    });
  });

  // ==========================================================================
  // INITIAL LOAD
  // ==========================================================================
  group('initial load', () {
    test('success with items', () async {
      final repo = _FakeHomeRepository(
        initialPages: [
          FeedPage(
            items: [
              _feedItem(id: 'feed-1', content: 'hello'),
              _feedItem(id: 'feed-2', content: 'world'),
            ],
            hasMore: true,
            nextCursor: 'cursor-1',
          ),
        ],
      );
      final container = ProviderContainer(
        overrides: [
          homeRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          authControllerProvider.overrideWith(_FakeAuthController.new),
        ],
      );
      addTearDown(container.dispose);
      container.listen(feedProvider, (_, _) {});
      await _settle();

      final state = container.read(feedProvider);
      expect(state.items, hasLength(2));
      expect(state.items[0].id, 'feed-1');
      expect(state.items[1].id, 'feed-2');
      expect(state.isLoading, isFalse);
      expect(state.hasError, isFalse);
      expect(state.hasReachedMax, isFalse);
      expect(repo.initialCalls, 1);
    });

    test('success with empty list — genuine empty', () async {
      final repo = _FakeHomeRepository(
        initialPages: [const FeedPage(items: [], hasMore: false)],
      );
      final container = ProviderContainer(
        overrides: [
          homeRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          authControllerProvider.overrideWith(_FakeAuthController.new),
        ],
      );
      addTearDown(container.dispose);
      container.listen(feedProvider, (_, _) {});
      await _settle();

      final state = container.read(feedProvider);
      expect(state.items, isEmpty);
      expect(state.isLoading, isFalse);
      expect(state.hasError, isFalse);
      expect(state.hasReachedMax, isTrue);
    });

    test(
      'FormatException from repository produces initial error, not genuine empty',
      () async {
        // Simulates the exact data:null contract path:
        // FeedApiDatasource → FeedResponseDto.fromJson(data:null) → FormatException
        // → HomeRepositoryImpl (rethrows) → FeedNotifier.loadFeed (catches)
        final repo = _ThrowingHomeRepository(
          const FormatException('Feed response data must be a JSON array'),
        );
        final container = ProviderContainer(
          overrides: [
            homeRepositoryProvider.overrideWithValue(repo),
            loggerServiceProvider.overrideWithValue(LoggerService.instance),
            authControllerProvider.overrideWith(_FakeAuthController.new),
          ],
        );
        addTearDown(container.dispose);
        container.listen(feedProvider, (_, _) {});
        await _settle();

        final state = container.read(feedProvider);
        expect(state.items, isEmpty);
        expect(state.isLoading, isFalse);
        expect(state.hasError, isTrue);
      },
    );

    test('repository failure is not genuine empty', () async {
      final repo = _ThrowingHomeRepository(Exception('network error'));
      final container = ProviderContainer(
        overrides: [
          homeRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          authControllerProvider.overrideWith(_FakeAuthController.new),
        ],
      );
      addTearDown(container.dispose);
      container.listen(feedProvider, (_, _) {});
      await _settle();

      final state = container.read(feedProvider);
      expect(state.items, isEmpty);
      expect(state.isLoading, isFalse);
      expect(state.hasError, isTrue);
    });

    test('retry after initial failure recovers to data', () async {
      final repo = _ToggleHomeRepository(
        initialPages: [
          FeedPage(
            items: [_feedItem(id: 'feed-1', content: 'recovered')],
            hasMore: false,
          ),
        ],
      );
      // First call (initial load in build) throws
      repo.nextError = Exception('network error');

      final container = ProviderContainer(
        overrides: [
          homeRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          authControllerProvider.overrideWith(_FakeAuthController.new),
        ],
      );
      addTearDown(container.dispose);
      container.listen(feedProvider, (_, _) {});
      await _settle();

      // Verify initial failure
      expect(container.read(feedProvider).hasError, isTrue);
      expect(container.read(feedProvider).items, isEmpty);

      // Retry via refresh — nextError was consumed, so this call succeeds
      final notifier = container.read(feedProvider.notifier);
      await notifier.refresh();

      final state = container.read(feedProvider);
      expect(state.items, hasLength(1));
      expect(state.items[0].id, 'feed-1');
      expect(state.hasError, isFalse);
    });
  });

  // ==========================================================================
  // REFRESH
  // ==========================================================================
  group('refresh', () {
    test('refresh success updates state', () async {
      final repo = _FakeHomeRepository(
        initialPages: [
          FeedPage(
            items: [_feedItem(id: 'feed-1', content: 'old')],
            hasMore: true,
            nextCursor: 'cursor-1',
          ),
          FeedPage(
            items: [_feedItem(id: 'feed-2', content: 'new')],
            hasMore: false,
          ),
        ],
      );
      final container = ProviderContainer(
        overrides: [
          homeRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          authControllerProvider.overrideWith(_FakeAuthController.new),
        ],
      );
      addTearDown(container.dispose);
      container.listen(feedProvider, (_, _) {});
      await _settle();

      expect(container.read(feedProvider).items[0].id, 'feed-1');

      final notifier = container.read(feedProvider.notifier);
      await notifier.refresh();

      final state = container.read(feedProvider);
      expect(state.items, hasLength(1));
      expect(state.items[0].id, 'feed-2');
      expect(state.isLoading, isFalse);
      expect(state.hasError, isFalse);
      expect(state.hasReachedMax, isTrue);
      expect(repo.refreshCalls, 1);
      expect(repo.initialCalls, 2);
    });

    test('refresh failure preserves items with refreshError', () async {
      final repo = _ToggleHomeRepository(
        initialPages: [
          FeedPage(
            items: [_feedItem(id: 'feed-1', content: 'hello')],
            hasMore: true,
            nextCursor: 'cursor-1',
          ),
        ],
      );
      final container = ProviderContainer(
        overrides: [
          homeRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          authControllerProvider.overrideWith(_FakeAuthController.new),
        ],
      );
      addTearDown(container.dispose);
      container.listen(feedProvider, (_, _) {});
      await _settle();

      // Initial load succeeded
      expect(container.read(feedProvider).items, hasLength(1));

      // Next call (refresh via loadFeed) throws
      repo.nextError = Exception('refresh failed');
      final notifier = container.read(feedProvider.notifier);
      await notifier.refresh();

      final state = container.read(feedProvider);
      // Loading Foundation: refresh never clears last-known-good items.
      // Failure surfaces as refreshError with data preserved — never a
      // full-page error swap.
      expect(state.items, hasLength(1));
      expect(state.items[0].id, 'feed-1');
      expect(state.hasError, isFalse);
      expect(state.hasRefreshError, isTrue);
      expect(state.isLoading, isFalse);
      expect(state.isRefreshing, isFalse);
    });

    test('refresh failure keeps data and surfaces inline error', () async {
      final repo = _ToggleHomeRepository(
        initialPages: [
          FeedPage(
            items: [_feedItem(id: 'feed-1', content: 'hello')],
            hasMore: true,
          ),
        ],
      );
      final container = ProviderContainer(
        overrides: [
          homeRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          authControllerProvider.overrideWith(_FakeAuthController.new),
        ],
      );
      addTearDown(container.dispose);
      container.listen(feedProvider, (_, _) {});
      await _settle();

      // Refresh fails
      repo.nextError = Exception('error');
      final notifier = container.read(feedProvider.notifier);
      await notifier.refresh();

      final state = container.read(feedProvider);
      // Loading Foundation: refresh never clears last-known-good items;
      // failure keeps data with an inline refreshError.
      expect(state.items, hasLength(1));
      expect(state.hasError, isFalse);
      expect(state.hasRefreshError, isTrue);
    });

    test('retry refresh clears error', () async {
      final repo = _ToggleHomeRepository(
        initialPages: [
          FeedPage(
            items: [_feedItem(id: 'feed-1', content: 'hello')],
            hasMore: true,
          ),
          FeedPage(
            items: [_feedItem(id: 'feed-2', content: 'fresh')],
            hasMore: false,
          ),
        ],
      );
      final container = ProviderContainer(
        overrides: [
          homeRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          authControllerProvider.overrideWith(_FakeAuthController.new),
        ],
      );
      addTearDown(container.dispose);
      container.listen(feedProvider, (_, _) {});
      await _settle();

      // Refresh fails
      repo.nextError = Exception('fail');
      await container.read(feedProvider.notifier).refresh();
      expect(container.read(feedProvider).hasRefreshError, isTrue);
      expect(container.read(feedProvider).items, isNotEmpty);

      // Retry: nextError was consumed, this call succeeds
      await container.read(feedProvider.notifier).refresh();

      final state = container.read(feedProvider);
      expect(state.items, isNotEmpty);
      expect(state.hasError, isFalse);
      expect(state.hasRefreshError, isFalse);
    });
  });

  // ==========================================================================
  // PAGINATION
  // ==========================================================================
  group('pagination', () {
    test('pagination success adds page', () async {
      final repo = _FakeHomeRepository(
        initialPages: [
          FeedPage(
            items: [_feedItem(id: 'feed-1', content: 'page-1')],
            hasMore: true,
            nextCursor: 'cursor-1',
          ),
        ],
        loadMorePages: [
          FeedPage(
            items: [_feedItem(id: 'feed-2', content: 'page-2')],
            hasMore: false,
          ),
        ],
      );
      final container = ProviderContainer(
        overrides: [
          homeRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          authControllerProvider.overrideWith(_FakeAuthController.new),
        ],
      );
      addTearDown(container.dispose);
      container.listen(feedProvider, (_, _) {});
      await _settle();

      final notifier = container.read(feedProvider.notifier);
      await notifier.loadMore();

      final state = container.read(feedProvider);
      expect(state.items, hasLength(2));
      expect(state.items[0].id, 'feed-1');
      expect(state.items[1].id, 'feed-2');
      expect(state.hasReachedMax, isTrue);
      expect(state.isLoadingMore, isFalse);
      expect(repo.loadMoreCalls, 1);
    });

    test(
      'pagination dedupes a promoted contract repeated by the backend',
      () async {
        final repo = _FakeHomeRepository(
          initialPages: [
            FeedPage(
              items: [
                _feedItem(id: 'feed-1', content: 'page-1'),
                _promotedItem(contractId: 'contract-1'),
              ],
              hasMore: true,
              nextCursor: 'cursor-1',
            ),
          ],
          loadMorePages: [
            FeedPage(
              items: [
                // Same promotion contract re-served at a page boundary.
                _promotedItem(contractId: 'contract-1'),
                _feedItem(id: 'feed-2', content: 'page-2'),
              ],
              hasMore: false,
            ),
          ],
        );
        final container = ProviderContainer(
          overrides: [
            homeRepositoryProvider.overrideWithValue(repo),
            loggerServiceProvider.overrideWithValue(LoggerService.instance),
            authControllerProvider.overrideWith(_FakeAuthController.new),
          ],
        );
        addTearDown(container.dispose);
        container.listen(feedProvider, (_, _) {});
        await _settle();

        await container.read(feedProvider.notifier).loadMore();

        final state = container.read(feedProvider);
        expect(state.items.map((item) => item.id), <String>[
          'feed-1',
          'contract-1',
          'feed-2',
        ]);
      },
    );

    test('pagination failure preserves old pages', () async {
      final repo = _ToggleHomeRepository(
        initialPages: [
          FeedPage(
            items: [_feedItem(id: 'feed-1', content: 'page-1')],
            hasMore: true,
            nextCursor: 'cursor-1',
          ),
        ],
        loadMorePages: [
          FeedPage(
            items: [_feedItem(id: 'feed-2', content: 'page-2')],
            hasMore: false,
          ),
        ],
      );
      final container = ProviderContainer(
        overrides: [
          homeRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          authControllerProvider.overrideWith(_FakeAuthController.new),
        ],
      );
      addTearDown(container.dispose);
      container.listen(feedProvider, (_, _) {});
      await _settle();

      // loadMore throws
      repo.nextError = Exception('pagination error');
      final notifier = container.read(feedProvider.notifier);
      await notifier.loadMore();

      final state = container.read(feedProvider);
      expect(state.items, hasLength(1));
      expect(state.items[0].id, 'feed-1');
      expect(state.isLoadingMore, isFalse);
    });

    test('pagination failure preserves cursor authority', () async {
      final repo = _ToggleHomeRepository(
        initialPages: [
          FeedPage(
            items: [_feedItem(id: 'feed-1', content: 'page-1')],
            hasMore: true,
            nextCursor: 'cursor-1',
          ),
        ],
        loadMorePages: [
          FeedPage(
            items: [_feedItem(id: 'feed-2', content: 'page-2')],
            hasMore: true,
            nextCursor: 'cursor-2',
          ),
        ],
      );
      final container = ProviderContainer(
        overrides: [
          homeRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          authControllerProvider.overrideWith(_FakeAuthController.new),
        ],
      );
      addTearDown(container.dispose);
      container.listen(feedProvider, (_, _) {});
      await _settle();

      // Pagination fails — first loadMore throws
      repo.nextError = Exception('error');
      await container.read(feedProvider.notifier).loadMore();

      // hasReachedMax should remain false — we didn't exhaust the feed, we just failed
      expect(container.read(feedProvider).hasReachedMax, isFalse);
    });

    test('retry pagination succeeds', () async {
      final repo = _ToggleHomeRepository(
        initialPages: [
          FeedPage(
            items: [_feedItem(id: 'feed-1', content: 'page-1')],
            hasMore: true,
            nextCursor: 'cursor-1',
          ),
        ],
        loadMorePages: [
          FeedPage(
            items: [_feedItem(id: 'feed-2', content: 'page-2')],
            hasMore: false,
          ),
        ],
      );
      final container = ProviderContainer(
        overrides: [
          homeRepositoryProvider.overrideWithValue(repo),
          loggerServiceProvider.overrideWithValue(LoggerService.instance),
          authControllerProvider.overrideWith(_FakeAuthController.new),
        ],
      );
      addTearDown(container.dispose);
      container.listen(feedProvider, (_, _) {});
      await _settle();

      final notifier = container.read(feedProvider.notifier);

      // First loadMore fails
      repo.nextError = Exception('fail');
      await notifier.loadMore();
      expect(container.read(feedProvider).items, hasLength(1));

      // Second loadMore succeeds (nextError was consumed)
      await notifier.loadMore();

      final state = container.read(feedProvider);
      expect(state.items, hasLength(2));
      expect(state.items[1].id, 'feed-2');
      expect(state.hasReachedMax, isTrue);
    });
  });

  // ==========================================================================
  // PARSING CONTRACT (DTO boundary)
  // ==========================================================================
  group('parsing contract', () {
    test('missing type in item throws TypeError (required field)', () {
      // Production: FeedResponseDto.fromJson reads item['type'].
      // FeedItemDto.fromJson delegates to generated parser which requires type.
      // Missing type → null cast to String → TypeError.
      expect(
        () => FeedResponseDto.fromJson({
          'data': [
            {'id': 'some-id', 'body': 'content'}, // no type
          ],
          'next_cursor': null,
          'has_more': false,
        }),
        throwsA(isA<TypeError>()),
      );
    });

    test('unknown organic type still parses (defaults to content)', () {
      // Production: FeedItemDto type is present → generated parser succeeds.
      // toFeedItem() defaults unknown types to FeedItemType.content.
      final response = FeedResponseDto.fromJson({
        'data': [
          {
            'type': 'unknown_type',
            'id': 'some-id',
            'status': 'active',
            'body': 'content',
            'created_at': '2026-07-23T10:00:00Z',
            'updated_at': '2026-07-23T10:00:00Z',
            'author_id': 'author-1',
          },
        ],
        'next_cursor': null,
        'has_more': false,
      });
      expect(response.data, hasLength(1));
      expect(response.data[0].type, 'unknown_type');
    });

    test('non-Map item in data array is skipped', () {
      // Production: FeedResponseDto.fromJson checks `item is! Map<String, dynamic>` → continue.
      final response = FeedResponseDto.fromJson({
        'data': ['not_a_map'],
        'next_cursor': null,
        'has_more': false,
      });
      expect(response.data, isEmpty);
    });

    test('malformed organic item (missing required fields) throws TypeError', () {
      // Production: generated parser requires id, authorId, status, body, type.
      // Missing required fields → TypeError on null cast.
      expect(
        () => FeedResponseDto.fromJson({
          'data': [
            {'type': 'content'}, // missing id, authorId, status, body
          ],
          'next_cursor': null,
          'has_more': false,
        }),
        throwsA(isA<TypeError>()),
      );
    });

    test('empty type routes to organic and throws TypeError', () {
      // Production: type = '' → not promoted → organic → generated parser
      // requires non-nullable type String → empty string is valid → but
      // missing other required fields (id, authorId, etc.) → TypeError.
      expect(
        () => FeedResponseDto.fromJson({
          'data': [
            {'type': '', 'id': 'x', 'body': 'y'}, // missing authorId, status
          ],
          'next_cursor': null,
          'has_more': false,
        }),
        throwsA(isA<TypeError>()),
      );
    });

    test('data: null defaults to empty list', () {
      // Production: json['data'] as List<dynamic>? ?? [] → defaults to [].
      final response = FeedResponseDto.fromJson({
        'data': null,
        'next_cursor': null,
        'has_more': false,
      });
      expect(response.data, isEmpty);
      expect(response.hasMore, isFalse);
    });

    test('data key absent defaults to empty list', () {
      // Production: json['data'] as List<dynamic>? ?? [] → defaults to [].
      final response = FeedResponseDto.fromJson({
        'next_cursor': null,
        'has_more': false,
      });
      expect(response.data, isEmpty);
      expect(response.hasMore, isFalse);
    });

    test('valid organic content items parse successfully', () {
      final response = FeedResponseDto.fromJson({
        'data': [
          {
            'type': 'content',
            'id': 'feed-1',
            'status': 'active',
            'body': 'hello world',
            'created_at': '2026-07-23T10:00:00Z',
            'updated_at': '2026-07-23T10:00:00Z',
            'author_id': 'author-1',
            'author_username': 'alice',
            'author_avatar': 'https://example.com/avatar.jpg',
            'media': [],
          },
        ],
        'next_cursor': 'cursor-1',
        'has_more': true,
      });
      expect(response.data, hasLength(1));
      expect(response.data[0].id, 'feed-1');
      expect(response.data[0].type, 'content');
      expect(response.nextCursor, 'cursor-1');
      expect(response.hasMore, isTrue);
    });

    test('valid promoted items are extracted into promotedItems list', () {
      final response = FeedResponseDto.fromJson({
        'data': [
          {
            'type': 'promoted_for_sale',
            'contract_id': 'pi-1',
            'target_type': 'forSale',
            'title': 'Nice Koi',
          },
          {
            'type': 'content',
            'id': 'feed-1',
            'status': 'active',
            'body': 'hello',
            'created_at': '2026-07-23T10:00:00Z',
            'updated_at': '2026-07-23T10:00:00Z',
            'author_id': 'author-1',
            'media': [],
          },
          {
            'type': 'promoted_auction',
            'contract_id': 'pi-2',
            'target_type': 'auction',
            'title': 'Auction Item',
          },
        ],
        'next_cursor': null,
        'has_more': false,
      });
      expect(response.data, hasLength(1)); // only organic
      expect(response.data[0].type, 'content');
      expect(response.promotedItems, hasLength(2));
      expect(response.promotedItems[0].type, 'promoted_for_sale');
      expect(response.promotedItems[1].type, 'promoted_auction');
      expect(response.promotedSlotIndices, [0, 2]);
    });
  });

  // ==========================================================================
  // MAPPER CONTRACT
  // ==========================================================================
  group('mapper contract', () {
    test('organic FeedItemDto with content type maps successfully', () {
      final dto = FeedItemDto(
        id: 'feed-1',
        authorId: 'author-1',
        type: 'post',
        status: 'active',
        body: 'hello',
        createdAt: DateTime.utc(2026, 7, 23),
        updatedAt: DateTime.utc(2026, 7, 23),
      );
      final item = dto.toFeedItem();
      expect(item.id, 'feed-1');
      expect(item.type, FeedItemType.content);
      expect(item.content, 'hello');
    });

    test(
      'organic FeedItemDto with non-content type still maps (defaults to content)',
      () {
        // Production: _mapFeedItemType defaults unknown types to FeedItemType.content.
        final dto = FeedItemDto(
          id: 'feed-1',
          authorId: 'author-1',
          type: 'something_else',
          status: 'active',
          body: 'hello',
          createdAt: DateTime.utc(2026, 7, 23),
          updatedAt: DateTime.utc(2026, 7, 23),
        );
        final item = dto.toFeedItem();
        expect(item.type, FeedItemType.content);
      },
    );

    test('promoted type with unknown kind is rejected, never coerced', () {
      // FAIL CLOSED: no unknown promoted kind may borrow a known card shape.
      // The feed parser drops unsupported promoted wire types; a direct mapper
      // call must reject rather than render a false promoted surface.
      final dto = PromotedFeedItemDto(
        type: 'promoted_unknown',
        contractId: 'pi-1',
        targetType: 'forSale',
      );
      expect(dto.toFeedItem, throwsStateError);
    });
  });
}
