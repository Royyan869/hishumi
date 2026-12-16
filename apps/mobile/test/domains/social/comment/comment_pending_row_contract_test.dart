import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/domain/repositories/comment_repository.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_notifier.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_providers.dart';
import 'package:hishumi/domains/social/post/data/post_providers.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_notifier.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';

// ============================================================================
// COMMENT PENDING ROW CONTRACT
//
// Tapping Send must be visible. The composer's row appears BEFORE the request
// and is not a `Comment`: the domain list stays server truth, so a failed send
// can never masquerade as a persisted comment. A failure stays on screen with
// its own retry instead of a snackbar the user has already missed.
// ============================================================================

const _postId = 'content_1';

class _CommentRepo implements CommentRepository {
  bool failCreate = false;
  int createCalls = 0;
  final List<String> idempotencyKeys = [];
  final List<List<MentionOccurrence>> createdMentions = [];

  @override
  Future<Result<Comment>> createComment({
    required String targetId,
    required CommentTargetType targetType,
    required String content,
    required String idempotencyKey,
    String? parentId,
    List<String> mediaUrls = const [],
    List<MentionOccurrence> mentions = const [],
  }) async {
    createCalls++;
    idempotencyKeys.add(idempotencyKey);
    createdMentions.add(List.of(mentions));
    if (failCreate) return Result.error('boom');

    return Result.success(
      Comment(
        id: 'c_$createCalls',
        authorId: 'me',
        postId: targetId,
        authorUsername: 'me',
        type: 'normal',
        createdAt: DateTime.utc(2026, 6, 1),
      ),
    );
  }

  @override
  Future<Result<Comment>> createCommerceReferenceComment({
    required String postId,
    required String resourceType,
    required String resourceId,
    required String idempotencyKey,
    String? body,
    List<String> mediaUrls = const [],
    List<MentionOccurrence> mentions = const [],
  }) async {
    createCalls++;
    idempotencyKeys.add(idempotencyKey);
    createdMentions.add(List.of(mentions));
    if (failCreate) return Result.error('boom');

    return Result.success(
      Comment(
        id: 'c_$createCalls',
        authorId: 'me',
        postId: postId,
        authorUsername: 'me',
        type: 'commerce_reference',
        body: body,
        createdAt: DateTime.utc(2026, 6, 1),
      ),
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _CountingPostRepository implements PostRepository {
  int getPostByIdCalls = 0;

  @override
  Future<Result<Post>> getPostById(String postId) async {
    getPostByIdCalls++;
    return Result.error('count refresh gate');
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

void main() {
  late _CommentRepo repo;
  late _CountingPostRepository posts;
  late ProviderContainer container;
  late ProviderSubscription<dynamic> sub;

  setUp(() {
    repo = _CommentRepo();
    posts = _CountingPostRepository();
    container = ProviderContainer(
      overrides: [
        commentRepositoryProvider.overrideWithValue(repo),
        postRepositoryProvider.overrideWithValue(posts),
      ],
    );
    sub = container.listen(commentProvider, (_, _) {});
    addTearDown(() {
      sub.close();
      container.dispose();
    });
  });

  test('a comment is on screen before the server confirms it', () async {
    final notifier = container.read(commentProvider.notifier);

    final inFlight = notifier.createComment(
      targetId: _postId,
      targetType: CommentTargetType.post,
      content: 'halo',
    );

    // The row exists while the request is still in flight — and it is NOT in the
    // domain list yet.
    expect(container.read(commentProvider).pendingComments.length, 1);
    expect(
      container.read(commentProvider).pendingComments.single.content,
      'halo',
    );
    expect(container.read(commentProvider).comments, isEmpty);

    await inFlight;

    final state = container.read(commentProvider);
    expect(state.pendingComments, isEmpty);
    expect(state.comments.map((c) => c.id), ['c_1']);
  });

  test('successful comment create refreshes the Post comment count', () async {
    final detailSub = container.listen(postDetailProvider, (_, _) {});
    addTearDown(detailSub.close);
    final baseline = posts.getPostByIdCalls;

    await container
        .read(commentProvider.notifier)
        .createComment(
          targetId: _postId,
          targetType: CommentTargetType.post,
          content: 'refresh count',
        );

    expect(posts.getPostByIdCalls, baseline + 1);
  });

  test(
    'successful commerce-reference create refreshes the count once',
    () async {
      final detailSub = container.listen(postDetailProvider, (_, _) {});
      addTearDown(detailSub.close);
      final baseline = posts.getPostByIdCalls;

      await container
          .read(commentProvider.notifier)
          .createCommerceReferenceComment(
            postId: _postId,
            resourceType: 'for_sale',
            resourceId: 'fps-1',
            pendingLabel: 'Lampiran produk',
            body: 'seller response',
          );

      expect(posts.getPostByIdCalls, baseline + 1);
    },
  );

  test(
    'failed comment create never refreshes the Post comment count',
    () async {
      repo.failCreate = true;
      final detailSub = container.listen(postDetailProvider, (_, _) {});
      addTearDown(detailSub.close);
      final baseline = posts.getPostByIdCalls;

      await container
          .read(commentProvider.notifier)
          .createComment(
            targetId: _postId,
            targetType: CommentTargetType.post,
            content: 'must fail',
          );

      expect(posts.getPostByIdCalls, baseline);
    },
  );

  test('a failed comment stays on screen, marked, and retries', () async {
    repo.failCreate = true;
    final notifier = container.read(commentProvider.notifier);

    await notifier.createComment(
      targetId: _postId,
      targetType: CommentTargetType.post,
      content: 'gagal dulu',
    );

    var state = container.read(commentProvider);
    // A failure never becomes a persisted comment.
    expect(state.comments, isEmpty);
    expect(state.pendingComments.single.failed, isTrue);
    expect(state.pendingComments.single.content, 'gagal dulu');

    repo.failCreate = false;
    await notifier.retryPendingComment(state.pendingComments.single.id);

    state = container.read(commentProvider);
    expect(state.pendingComments, isEmpty);
    expect(state.comments.map((c) => c.id), ['c_2']);
  });

  test('a retry never leaves the pending row behind as a duplicate', () async {
    repo.failCreate = true;
    final notifier = container.read(commentProvider.notifier);

    await notifier.createComment(
      targetId: _postId,
      targetType: CommentTargetType.post,
      content: 'x',
    );
    final pendingId = container.read(commentProvider).pendingComments.single.id;

    repo.failCreate = false;
    await notifier.retryPendingComment(pendingId);

    final state = container.read(commentProvider);
    expect(state.pendingComments, isEmpty);
    expect(state.comments.length, 1);
  });

  test('a normal comment retry reuses the original idempotency key', () async {
    repo.failCreate = true;
    final notifier = container.read(commentProvider.notifier);

    await notifier.createComment(
      targetId: _postId,
      targetType: CommentTargetType.post,
      content: 'retry key',
    );
    final pendingId = container.read(commentProvider).pendingComments.single.id;

    repo.failCreate = false;
    await notifier.retryPendingComment(pendingId);

    expect(repo.idempotencyKeys, hasLength(2));
    expect(repo.idempotencyKeys[0], repo.idempotencyKeys[1]);
  });

  test(
    'a commerce reference retry reuses the original idempotency key',
    () async {
      repo.failCreate = true;
      final notifier = container.read(commentProvider.notifier);

      await notifier.createCommerceReferenceComment(
        postId: _postId,
        resourceType: 'for_sale',
        resourceId: 'fps-1',
        pendingLabel: 'Lampiran produk',
        body: 'retry commerce',
      );
      final pendingId = container
          .read(commentProvider)
          .pendingComments
          .single
          .id;

      repo.failCreate = false;
      await notifier.retryPendingComment(pendingId);

      expect(repo.idempotencyKeys, hasLength(2));
      expect(repo.idempotencyKeys[0], repo.idempotencyKeys[1]);
      expect(
        container.read(commentProvider).comments.single.type,
        'commerce_reference',
      );
    },
  );

  test('a normal comment retry replays the same Mention occurrences', () async {
    repo.failCreate = true;
    final notifier = container.read(commentProvider.notifier);
    const mentions = [
      MentionOccurrence(userId: 'u1', startOffset: 4, endOffset: 6),
      MentionOccurrence(userId: 'u1', startOffset: 7, endOffset: 9),
    ];

    await notifier.createComment(
      targetId: _postId,
      targetType: CommentTargetType.post,
      content: 'hai @a @a',
      mentions: mentions,
    );
    final pendingId = container.read(commentProvider).pendingComments.single.id;

    repo.failCreate = false;
    await notifier.retryPendingComment(pendingId);

    expect(repo.createdMentions, hasLength(2));
    expect(repo.createdMentions[0], mentions);
    expect(
      repo.createdMentions[1],
      mentions,
      reason: 'retry must replay the exact occurrence set, not drop it',
    );
  });

  test(
    'a commerce-reference retry replays the same Mention occurrences',
    () async {
      repo.failCreate = true;
      final notifier = container.read(commentProvider.notifier);
      const mentions = [
        MentionOccurrence(userId: 'u1', startOffset: 4, endOffset: 6),
      ];

      await notifier.createCommerceReferenceComment(
        postId: _postId,
        resourceType: 'for_sale',
        resourceId: 'fps-1',
        pendingLabel: 'Lampiran produk',
        body: 'cek @a',
        mentions: mentions,
      );
      final pendingId = container
          .read(commentProvider)
          .pendingComments
          .single
          .id;

      repo.failCreate = false;
      await notifier.retryPendingComment(pendingId);

      expect(repo.createdMentions, hasLength(2));
      expect(repo.createdMentions[0], mentions);
      expect(repo.createdMentions[1], mentions);
    },
  );
}
