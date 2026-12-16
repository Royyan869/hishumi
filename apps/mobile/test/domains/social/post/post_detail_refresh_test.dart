import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/post/data/post_providers.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_notifier.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_state.dart';

Post _post(String id) => Post(
  id: id,
  post: 'body $id',
  authorId: 'author-1',
  status: PostStatus.active,
  engagement: const PostEngagement(),
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
);

class _ScriptedPostRepo implements PostRepository {
  Future<Result<Post>> Function(String postId)? handler;
  int calls = 0;

  @override
  Future<Result<Post>> getPostById(String postId) async {
    calls++;
    return handler!(postId);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

ProviderContainer _container(_ScriptedPostRepo repo) {
  final container = ProviderContainer(
    overrides: [postRepositoryProvider.overrideWithValue(repo)],
  );
  addTearDown(container.dispose);
  // PostDetail is auto-dispose: keep one subscription so state survives
  // across awaits without a widget listening (mirrors the screen's watch).
  final keepAlive = container.listen(postDetailProvider, (_, _) {});
  addTearDown(keepAlive.close);
  return container;
}

void main() {
  test('initial fetch emits loading then loaded', () async {
    final repo = _ScriptedPostRepo()
      ..handler = (id) async => Result.success(_post(id));
    final container = _container(repo);
    // (container disposal + keep-alive subscription in _container)

    final seen = <PostDetailState>[];
    container.listen(postDetailProvider, (_, next) => seen.add(next));

    await container.read(postDetailProvider.notifier).fetchPost('post-1');
    await pumpEventQueue();

    expect(seen, contains(isA<PostDetailLoading>()));
    expect(container.read(postDetailProvider), isA<PostDetailLoaded>());
  });

  test('refresh for the loaded post keeps content, no loading state', () async {
    final first = _post('post-1');
    final updated = first.copyWith(post: 'updated body');
    final repo = _ScriptedPostRepo()
      ..handler = (id) async => Result.success(first);
    final container = _container(repo);
    // (container disposal + keep-alive subscription in _container)

    await container.read(postDetailProvider.notifier).fetchPost('post-1');
    await pumpEventQueue();
    expect(container.read(postDetailProvider), isA<PostDetailLoaded>());

    final seen = <PostDetailState>[];
    container.listen(postDetailProvider, (_, next) => seen.add(next));

    repo.handler = (id) async => Result.success(updated);
    final result = await container
        .read(postDetailProvider.notifier)
        .fetchPost('post-1');
    await pumpEventQueue();

    expect(result.isSuccess, isTrue);
    expect(seen.whereType<PostDetailLoading>(), isEmpty,
        reason: 'refresh must not blank the loaded detail with a spinner');
    final state = container.read(postDetailProvider);
    expect(state, isA<PostDetailLoaded>());
    expect((state as PostDetailLoaded).post.post, 'updated body');
  });

  test('failed refresh keeps last content and returns the error', () async {
    final first = _post('post-1');
    final repo = _ScriptedPostRepo()
      ..handler = (id) async => Result.success(first);
    final container = _container(repo);
    // (container disposal + keep-alive subscription in _container)

    await container.read(postDetailProvider.notifier).fetchPost('post-1');
    await pumpEventQueue();

    repo.handler = (id) async => Result.error('network down');
    final result = await container
        .read(postDetailProvider.notifier)
        .fetchPost('post-1');
    await pumpEventQueue();

    expect(result.isSuccess, isFalse);
    expect(result.error, 'network down');
    final state = container.read(postDetailProvider);
    expect(state, isA<PostDetailLoaded>());
    expect((state as PostDetailLoaded).post.id, 'post-1');
  });

  test('failed initial load still falls back to error', () async {
    final repo = _ScriptedPostRepo()
      ..handler = (id) async => Result.error('network down');
    final container = _container(repo);
    // (container disposal + keep-alive subscription in _container)

    final result = await container
        .read(postDetailProvider.notifier)
        .fetchPost('post-1');
    await pumpEventQueue();

    expect(result.isSuccess, isFalse);
    expect(container.read(postDetailProvider), isA<PostDetailError>());
  });

  test('stale refresh response never overwrites newer state', () async {
    final repo = _ScriptedPostRepo();
    final container = _container(repo);
    // (container disposal + keep-alive subscription in _container)

    repo.handler = (id) async => Result.success(_post('post-1'));
    await container.read(postDetailProvider.notifier).fetchPost('post-1');
    await pumpEventQueue();

    final gate = Completer<Result<Post>>();
    var secondCalls = 0;
    repo.handler = (id) {
      if (secondCalls == 0) {
        secondCalls++;
        return gate.future;
      }
      return Future.value(Result.success(_post('post-1').copyWith(
        post: 'newer body',
      )));
    };

    final notifier = container.read(postDetailProvider.notifier);
    final stale = notifier.fetchPost('post-1');
    final fresh = notifier.fetchPost('post-1');
    gate.complete(Result.success(_post('post-1').copyWith(
      post: 'stale body',
    )));
    await Future.wait([stale, fresh]);
    await pumpEventQueue();

    final state = container.read(postDetailProvider);
    expect(state, isA<PostDetailLoaded>());
    expect((state as PostDetailLoaded).post.post, 'newer body');
  });
}
