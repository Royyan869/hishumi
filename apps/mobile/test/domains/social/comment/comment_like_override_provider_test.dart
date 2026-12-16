import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_like_override_provider.dart';

ProviderContainer _container() {
  final container = ProviderContainer();
  addTearDown(container.dispose);
  return container;
}

void main() {
  group('CommentLikeOverride store', () {
    test('empty store exposes no override', () {
      final container = _container();
      expect(container.read(commentLikeOverrideProvider), isEmpty);
      expect(
        container.read(
          commentLikeOverrideProvider.select((m) => m['missing']),
        ),
        isNull,
      );
    });

    test('setOptimistic stages liked flip with clamped count', () {
      final container = _container();
      final store = container.read(commentLikeOverrideProvider.notifier);

      expect(
        store.setOptimistic(commentId: 'c1', baseLiked: false, baseCount: 3),
        isTrue,
      );
      final entry = container.read(commentLikeOverrideProvider)['c1']!;
      expect(entry.liked, isTrue);
      expect(entry.count, 4);
      expect(entry.inFlight, isTrue);

      // Unlike from 1 → 0 (floor, never negative).
      expect(
        store.setOptimistic(commentId: 'c2', baseLiked: true, baseCount: 1),
        isTrue,
      );
      final down = container.read(commentLikeOverrideProvider)['c2']!;
      expect(down.liked, isFalse);
      expect(down.count, 0);
    });

    test('duplicate mutation on same id is rejected while in flight', () {
      final container = _container();
      final store = container.read(commentLikeOverrideProvider.notifier);

      expect(
        store.setOptimistic(commentId: 'c1', baseLiked: false, baseCount: 3),
        isTrue,
      );
      // Second tap before reconcile: ignored, original optimistic kept.
      expect(
        store.setOptimistic(commentId: 'c1', baseLiked: false, baseCount: 3),
        isFalse,
      );
      expect(container.read(commentLikeOverrideProvider)['c1']!.count, 4);
    });

    test('mutations on different ids do not block each other', () {
      final container = _container();
      final store = container.read(commentLikeOverrideProvider.notifier);

      expect(
        store.setOptimistic(commentId: 'a', baseLiked: false, baseCount: 1),
        isTrue,
      );
      expect(
        store.setOptimistic(commentId: 'b', baseLiked: true, baseCount: 5),
        isTrue,
      );
      final state = container.read(commentLikeOverrideProvider);
      expect(state['a']!.count, 2);
      expect(state['b']!.count, 4);
    });

    test('setAuthoritative settles values and clears in-flight', () {
      final container = _container();
      final store = container.read(commentLikeOverrideProvider.notifier);

      store.setOptimistic(commentId: 'c1', baseLiked: false, baseCount: 3);
      store.setAuthoritative(commentId: 'c1', liked: true, count: 9);

      final entry = container.read(commentLikeOverrideProvider)['c1']!;
      expect(entry.liked, isTrue);
      expect(entry.count, 9);
      expect(entry.inFlight, isFalse);

      // A new tap is accepted again after settle.
      expect(
        store.setOptimistic(commentId: 'c1', baseLiked: true, baseCount: 9),
        isTrue,
      );
    });

    test('clear rolls back to embedded (entry removed)', () {
      final container = _container();
      final store = container.read(commentLikeOverrideProvider.notifier);

      store.setOptimistic(commentId: 'c1', baseLiked: false, baseCount: 3);
      store.clear('c1');
      expect(container.read(commentLikeOverrideProvider).containsKey('c1'), isFalse);

      // Clearing a missing id is a no-op.
      store.clear('absent');
    });

    test('syncWithServer drops overrides for fresh ids, keeps others', () {
      final container = _container();
      final store = container.read(commentLikeOverrideProvider.notifier);

      store.setOptimistic(commentId: 'fresh-1', baseLiked: false, baseCount: 1);
      store.setOptimistic(commentId: 'stale-9', baseLiked: true, baseCount: 2);
      // Finish one op so sync behavior is independent of in-flight state.
      store.setAuthoritative(commentId: 'stale-9', liked: false, count: 1);

      store.syncWithServer(['fresh-1', 'other']);

      final state = container.read(commentLikeOverrideProvider);
      expect(state.containsKey('fresh-1'), isFalse);
      expect(state['stale-9'], isNotNull);
    });

    test('syncWithServer with empty page changes nothing', () {
      final container = _container();
      final store = container.read(commentLikeOverrideProvider.notifier);

      store.setOptimistic(commentId: 'c1', baseLiked: false, baseCount: 1);
      store.syncWithServer([]);
      expect(container.read(commentLikeOverrideProvider).containsKey('c1'), isTrue);
    });

    test('rebuild-safe: reading state never mutates it', () {
      final container = _container();
      final store = container.read(commentLikeOverrideProvider.notifier);
      store.setOptimistic(commentId: 'c1', baseLiked: false, baseCount: 3);

      final first = container.read(commentLikeOverrideProvider);
      final second = container.read(commentLikeOverrideProvider);
      expect(identical(first, second), isTrue);
      expect(first['c1']!.count, 4);
    });
  });
}
