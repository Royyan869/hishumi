import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/follow/data/follow_providers.dart';
import 'package:hishumi/domains/social/follow/domain/entities/follow_entity.dart';
import 'package:hishumi/domains/social/follow/domain/repositories/i_follow_repository.dart';
import 'package:hishumi/domains/social/follow/presentation/providers/follow_status_provider.dart';
import 'package:hishumi/domains/social/follow/presentation/providers/follow_stream_provider.dart';
import 'package:hishumi/domains/social/post/data/post_providers.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/post/domain/repositories/post_repository.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_engagement_realtime.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_notifier.dart';

class _CountingFollowRepo implements IFollowRepository {
  int followersCalls = 0;
  int followingCalls = 0;
  int statsCalls = 0;

  @override
  Stream<List<FollowableUser>> watchFollowers(String userId) {
    followersCalls++;
    return Stream.value(const <FollowableUser>[]);
  }

  @override
  Stream<List<FollowableUser>> watchFollowing(String userId) {
    followingCalls++;
    return Stream.value(const <FollowableUser>[]);
  }

  @override
  Stream<FollowStats> watchFollowStats(String userId) {
    statsCalls++;
    return Stream.value(
      FollowStats(
        userId: userId,
        followersCount: 0,
        followingCount: 0,
        lastUpdated: DateTime.utc(2026, 1, 1),
      ),
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _CountingPostRepo implements PostRepository {
  _CountingPostRepo(this.post);

  final Post post;
  int getPostByIdCalls = 0;

  @override
  Future<Result<Post>> getPostById(String postId) async {
    getPostByIdCalls++;
    return Result.success(post);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

// The real coordinator calls these OUTSIDE a provider build. Returning the
// callback keeps the test harness out of Riverpod's "no provider writes during
// initialization" guard while still exercising the real reconciler.
final _followReconciler = Provider<void Function()>((ref) {
  return () => reconcileFollowState(ref, userIds: const ['u1', 'u2']);
});

final _postReconciler = Provider<void Function(String)>((ref) {
  return (postId) => reconcilePostEngagement(ref, postId);
});

Post _post() => Post(
  id: 'post-1',
  post: 'body',
  authorId: 'author-1',
  status: PostStatus.active,
  engagement: const PostEngagement(),
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
);

void main() {
  test(
    'user.graph.changed re-reads the canonical follow stats/lists for BOTH users',
    () async {
      final repo = _CountingFollowRepo();
      final container = ProviderContainer(
        overrides: [followRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);

      final subscriptions = [
        container.listen(followStatsStreamProvider('u1'), (_, _) {}),
        container.listen(followStatsStreamProvider('u2'), (_, _) {}),
        container.listen(followersStreamProvider('u1'), (_, _) {}),
        container.listen(followersStreamProvider('u2'), (_, _) {}),
        container.listen(followingStreamProvider('u1'), (_, _) {}),
        container.listen(followingStreamProvider('u2'), (_, _) {}),
      ];
      await pumpEventQueue();

      expect(repo.statsCalls, 2);
      expect(repo.followersCalls, 2);
      expect(repo.followingCalls, 2);

      // The coordinator's reconciler runs on user.graph.changed.
      container.read(_followReconciler)();
      await pumpEventQueue();

      expect(repo.statsCalls, 4, reason: 'both users re-read follow stats');
      expect(repo.followersCalls, 4, reason: 'both users re-read followers');
      expect(repo.followingCalls, 4, reason: 'both users re-read following');

      for (final subscription in subscriptions) {
        subscription.close();
      }
    },
  );

  test(
    'post.engagement.changed re-reads the OPEN post detail from REST',
    () async {
      final repo = _CountingPostRepo(_post());
      final container = ProviderContainer(
        overrides: [postRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);

      final subscription = container.listen(postDetailProvider, (_, _) {});
      await container.read(postDetailProvider.notifier).fetchPost('post-1');
      await pumpEventQueue();
      expect(repo.getPostByIdCalls, 1);

      container.read(_postReconciler)('post-1');
      await pumpEventQueue();

      expect(
        repo.getPostByIdCalls,
        2,
        reason: 'the open post detail re-read the canonical post',
      );

      subscription.close();
    },
  );

  test(
    'post.engagement.changed for a DIFFERENT post leaves the open detail alone',
    () async {
      final repo = _CountingPostRepo(_post());
      final container = ProviderContainer(
        overrides: [postRepositoryProvider.overrideWithValue(repo)],
      );
      addTearDown(container.dispose);

      final subscription = container.listen(postDetailProvider, (_, _) {});
      await container.read(postDetailProvider.notifier).fetchPost('post-1');
      await pumpEventQueue();
      expect(repo.getPostByIdCalls, 1);

      container.read(_postReconciler)('post-other');
      await pumpEventQueue();

      expect(
        repo.getPostByIdCalls,
        1,
        reason: 'an event for another post must not refresh this detail',
      );

      subscription.close();
    },
  );
}
