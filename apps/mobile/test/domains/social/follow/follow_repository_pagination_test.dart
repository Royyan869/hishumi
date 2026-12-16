import 'dart:async';
import 'dart:collection';

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/follow/data/datasources/follow_api_datasource.dart';
import 'package:hishumi/domains/social/follow/data/dto/follow_api_models.dart';
import 'package:hishumi/domains/social/follow/data/repositories/api/follow_repository_api.dart';
import 'package:hishumi/domains/social/follow/domain/entities/follow_entity.dart';

class _NoopApiClient extends ApiClient {
  _NoopApiClient() : super(baseUrl: 'https://example.com');
}

/// Cursor-recording scripted datasource: every getFollowers/getFollowing
/// call is answered from a scripted queue and its cursor argument is
/// recorded verbatim so passthrough (never reconstruction) is provable.
class _CursorScriptedDatasource extends FollowApiDatasource {
  _CursorScriptedDatasource({
    required Queue<Future<Result<FollowListResponseDto>> Function()> followers,
    required Queue<Future<Result<FollowListResponseDto>> Function()> following,
  }) : _followers = followers,
       _following = following,
       super(_NoopApiClient());

  final Queue<Future<Result<FollowListResponseDto>> Function()> _followers;
  final Queue<Future<Result<FollowListResponseDto>> Function()> _following;
  final List<String?> followerCursors = [];
  final List<String?> followingCursors = [];

  @override
  Future<Result<FollowListResponseDto>> getFollowers(
    String userId, {
    int limit = 20,
    String? cursor,
  }) {
    followerCursors.add(cursor);
    return _followers.removeFirst()();
  }

  @override
  Future<Result<FollowListResponseDto>> getFollowing(
    String userId, {
    int limit = 20,
    String? cursor,
  }) {
    followingCursors.add(cursor);
    return _following.removeFirst()();
  }
}

FollowListResponseDto _page(List<String> ids, {String? nextCursor}) {
  return FollowListResponseDto(
    items: [
      for (final id in ids)
        FollowListUserCardDto(
          id: id,
          username: id,
          followersCount: 0,
          followingCount: 0,
          lifecycle: 'active',
        ),
    ],
    limit: ids.length,
    nextCursor: nextCursor,
  );
}

/// Single persistent collector for a repository list stream.
///
/// The repository cleans up its controller when the LAST listener cancels
/// (stream.onCancel), so tests must hold one live subscription for the
/// whole scenario instead of repeatedly using `stream.first`.
class _Collector {
  _Collector(Stream<List<FollowableUser>> stream) {
    _sub = stream.listen(_events.add);
  }

  final _events = <List<FollowableUser>>[];
  late final StreamSubscription<List<FollowableUser>> _sub;

  List<FollowableUser> get last => _events.last;
  int get count => _events.length;

  Future<void> waitForCount(int n) async {
    final deadline = DateTime.now().add(const Duration(seconds: 5));
    while (_events.length < n) {
      if (DateTime.now().isAfter(deadline)) {
        throw TimeoutException('expected $n emissions, got ${_events.length}');
      }
      await Future<void>.delayed(const Duration(milliseconds: 10));
    }
  }

  Future<void> dispose() => _sub.cancel();
}

void main() {
  group('follow list DTO — next_cursor wire contract', () {
    test('parses opaque next_cursor when a further page exists', () {
      final dto = FollowListResponseDto.fromFollowersJson({
        'followers': [
          {'id': 'u1', 'username': 'a'},
        ],
        'limit': 20,
        'next_cursor':
            'eyJjcmVhdGVkX2F0IjoiMjAyNi0xMC0xN1QwMDowMDowMFoiLCJ1c2VyX2lkIjoidTEifQ',
      });

      expect(dto.items, hasLength(1));
      expect(dto.limit, 20);
      expect(
        dto.nextCursor,
        'eyJjcmVhdGVkX2F0IjoiMjAyNi0xMC0xN1QwMDowMDowMFoiLCJ1c2VyX2lkIjoidTEifQ',
      );
    });

    test('last page parses next_cursor as null', () {
      final dto = FollowListResponseDto.fromFollowingJson({
        'following': [
          {'id': 'u2', 'username': 'b'},
        ],
        'limit': 20,
        'next_cursor': null,
      });

      expect(dto.items, hasLength(1));
      expect(dto.nextCursor, isNull);
    });

    test('item order and page metadata are not swapped', () {
      final dto = FollowListResponseDto.fromFollowersJson({
        'followers': [
          {'id': 'first', 'username': 'first'},
          {'id': 'second', 'username': 'second'},
        ],
        'limit': 2,
        'next_cursor': 'tok',
      });

      expect(dto.items.map((e) => e.id), ['first', 'second']);
      expect(dto.limit, 2);
      expect(dto.nextCursor, 'tok');
    });
  });

  group('FollowRepositoryApi — cursor session (followers)', () {
    test('loadMore appends page two and echoes the cursor verbatim', () async {
      final datasource = _CursorScriptedDatasource(
        followers: Queue.of([
          () => Future.value(
            Result.success(_page(['u1', 'u2'], nextCursor: 'CURSOR-A')),
          ),
          () => Future.value(Result.success(_page(['u3'], nextCursor: null))),
        ]),
        following: Queue(),
      );
      final repository = FollowRepositoryApi(datasource);

      final collector = _Collector(repository.watchFollowers('owner'));
      await collector.waitForCount(1);
      expect(collector.last.map((u) => u.id), ['u1', 'u2']);
      expect(repository.hasMoreFollowers('owner'), isTrue);

      await repository.loadMoreFollowers('owner');
      await collector.waitForCount(2);

      // Cursor passthrough: the exact backend token, never reconstructed.
      expect(datasource.followerCursors, [null, 'CURSOR-A']);
      // Items append in order; hasMore flips off at the last page.
      expect(collector.last.map((u) => u.id), ['u1', 'u2', 'u3']);
      expect(repository.hasMoreFollowers('owner'), isFalse);

      // Further load-more after the last page is a no-op success.
      await repository.loadMoreFollowers('owner');
      expect(datasource.followerCursors, [null, 'CURSOR-A']);
      await collector.dispose();
    });

    test('loadMore without an active session is a no-op success', () async {
      final datasource = _CursorScriptedDatasource(
        followers: Queue(),
        following: Queue(),
      );
      final repository = FollowRepositoryApi(datasource);

      final result = await repository.loadMoreFollowers('nobody');

      expect(result.isSuccess, isTrue);
      expect(datasource.followerCursors, isEmpty);
      expect(repository.hasMoreFollowers('nobody'), isFalse);
    });

    test('concurrent loadMore calls do not double-fetch', () async {
      final firstPage = Completer<Result<FollowListResponseDto>>();
      final datasource = _CursorScriptedDatasource(
        followers: Queue.of([
          () => Future.value(Result.success(_page(['u1'], nextCursor: 'C1'))),
          () => firstPage.future,
        ]),
        following: Queue(),
      );
      final repository = FollowRepositoryApi(datasource);

      final collector = _Collector(repository.watchFollowers('owner'));
      await collector.waitForCount(1);

      final load1 = repository.loadMoreFollowers('owner');
      final load2 = repository.loadMoreFollowers('owner'); // in-flight guard

      firstPage.complete(Result.success(_page(['u2'], nextCursor: null)));
      await load1;
      await load2;
      await collector.waitForCount(2);

      // Only one scripted page-two fetch was consumed.
      expect(datasource.followerCursors, [null, 'C1']);
      expect(collector.last.map((u) => u.id), ['u1', 'u2']);
      await collector.dispose();
    });

    test('resubscribe (refresh) resets the cursor chain to page one', () async {
      final datasource = _CursorScriptedDatasource(
        followers: Queue.of([
          () => Future.value(Result.success(_page(['u1'], nextCursor: 'OLD'))),
          () =>
              Future.value(Result.success(_page(['fresh'], nextCursor: null))),
        ]),
        following: Queue(),
      );
      final repository = FollowRepositoryApi(datasource);

      final first = _Collector(repository.watchFollowers('owner'));
      await first.waitForCount(1);
      expect(repository.hasMoreFollowers('owner'), isTrue);
      await first.dispose();

      // Refresh = resubscribe: new session, first-page cursor reset.
      final second = _Collector(repository.watchFollowers('owner'));
      await second.waitForCount(1);

      expect(datasource.followerCursors, [null, null]);
      expect(second.last.map((u) => u.id), ['fresh']);
      expect(repository.hasMoreFollowers('owner'), isFalse);
      await second.dispose();
    });

    test(
      'a load-more error preserves the emitted list and keeps hasMore',
      () async {
        final datasource = _CursorScriptedDatasource(
          followers: Queue.of([
            () => Future.value(Result.success(_page(['u1'], nextCursor: 'C1'))),
            () => Future.value(Result.error('boom-page-2')),
          ]),
          following: Queue(),
        );
        final repository = FollowRepositoryApi(datasource);

        final collector = _Collector(repository.watchFollowers('owner'));
        await collector.waitForCount(1);

        final result = await repository.loadMoreFollowers('owner');

        expect(result.isSuccess, isFalse);
        expect(result.error, 'boom-page-2');
        // Session still allows retry: the cursor chain was not advanced.
        expect(repository.hasMoreFollowers('owner'), isTrue);
        // The failed call never appended anything.
        expect(collector.count, 1);
        expect(collector.last.map((u) => u.id), ['u1']);
        // Same cursor will be retried — the failed fetch did not consume it.
        expect(datasource.followerCursors, [null, 'C1']);
        await collector.dispose();
      },
    );
  });

  group('FollowListPage entity', () {
    const page = FollowListPage(items: [], nextCursor: 'tok');
    const last = FollowListPage.empty();

    test('carries the opaque cursor and distinguishes the last page', () {
      expect(page.nextCursor, 'tok');
      expect(last.nextCursor, isNull);
      expect(last.items, isEmpty);
    });
  });
}
