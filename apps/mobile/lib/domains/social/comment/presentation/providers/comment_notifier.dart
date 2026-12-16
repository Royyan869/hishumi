import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_providers.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_like_override_provider.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_notifier.dart';
import 'comment_failure_codes.dart';
import 'comment_state.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/domain/repositories/comment_repository.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:uuid/uuid.dart';

part 'comment_notifier.g.dart';

/// The exact request behind a pending comment row, replayed on retry.
class _PendingCommentPayload {
  final String targetId;
  final CommentTargetType targetType;
  final String content;
  final String? parentId;
  final List<String> mediaUrls;
  final List<MentionOccurrence> mentions;
  final String? resourceType;
  final String? resourceId;

  /// Localized placeholder for a media-only commerce row. Stored so a retry
  /// reproduces the same row without the notifier owning display copy.
  final String? pendingLabel;

  /// The C-IPC key of the logical creation attempt. A retry replays this exact
  /// key so the backend can replay the existing row instead of inserting one.
  final String idempotencyKey;

  const _PendingCommentPayload({
    required this.targetId,
    required this.targetType,
    required this.content,
    required this.idempotencyKey,
    this.parentId,
    this.mediaUrls = const [],
    this.mentions = const [],
    this.resourceType,
    this.resourceId,
    this.pendingLabel,
  });
}

/// Comment Notifier
///
/// CONTRACT ALIGNMENT V1:
/// - Application layer - orchestrates comment operations
/// - Comment is social interaction, NOT commerce
/// - Commerce reference is seller response only, NOT a binding offer
/// - Uses canonical Comment entity from comment domain
@riverpod
class CommentNotifier extends _$CommentNotifier {
  bool _isLoading = false;

  /// Payloads of in-flight/failed comments, keyed by the pending row id, so
  /// "Coba lagi" replays the exact same request.
  final Map<String, _PendingCommentPayload> _pendingCommentPayloads = {};
  int _pendingCommentSeq = 0;

  /// Live delete operations keyed by comment id: a second dispatch while one
  /// is running awaits the SAME request instead of firing a duplicate.
  final Map<String, Future<Result<bool>>> _deleteOperations = {};

  /// Live update (edit) operations keyed by comment id: a second dispatch while
  /// one is running awaits the SAME request instead of firing a duplicate PUT.
  final Map<String, Future<Result<Comment>>> _updateOperations = {};

  @override
  CommentState build() {
    ref.watch(commentRepositoryProvider);
    final notificationTrigger = ref.watch(notificationTriggerProvider);

    _initServices(notificationTrigger);
    return const CommentState();
  }

  void _initServices(INotificationTrigger? notificationTrigger) {
    // Notification service initialized if needed
    // Currently unused in V1 - notifications require user info which is NOT
    // embedded in the canonical Comment entity
  }

  CommentRepository get _repository => ref.read(commentRepositoryProvider);

  /// Load comments for a specific target.
  ///
  /// Canonical target: CommentTargetType.post
  ///
  /// C-CURSOR / C-ORDER PAGINATION CONTRACT:
  ///   - Consumes the canonical cursor endpoint GET /posts/:id/comments,
  ///     ordered created_at ASC (oldest-first).
  ///   - Callers MUST NOT pass an explicit `page` argument; the notifier owns
  ///     the cursor via `state.nextCursor`. The `page` parameter is retained
  ///     only for backward source-compat and is IGNORED.
  ///   - On `loadMore: false` (initial load / refresh / retry) the notifier
  ///     fetches from the start (cursor null), replaces this target's rows and
  ///     stores the page's nextCursor. On `loadMore: true` it fetches
  ///     `state.nextCursor`, dedupes by Comment.id, appends only fresh rows,
  ///     and advances nextCursor.
  ///   - `state.hasMore` is `true` only while the backend returns a non-null
  ///     nextCursor; a null nextCursor means the list is exhausted and further
  ///     loadMore calls short-circuit without an HTTP call.
  Future<void> loadComments({
    required String targetId,
    required CommentTargetType targetType,
    int page = 1,
    int limit = 20,
    bool loadMore = false,
  }) async {
    if (_isLoading) {
      return;
    }

    // Exhaustion guard: continued scroll past a known-terminal page must not
    // refire the request. Only applies in loadMore mode — fresh loads always
    // re-fetch from the start.
    if (loadMore && !state.hasMore) {
      return;
    }

    // Cursor is owned by state. Fresh loads always start at the beginning.
    final cursor = loadMore ? state.nextCursor : null;

    _isLoading = true;

    // Loading flag scoping:
    //   - fresh load with empty state → isLoading=true (full-screen spinner)
    //   - loadMore                    → isLoadingMore=true (inline spinner)
    //   - fresh load with existing state (refresh) → neither, just await
    if (!loadMore && state.comments.isEmpty) {
      state = state.copyWith(
        isLoading: true,
        loadFailure: null,
        serverMessage: null,
        currentTargetId: targetId,
        currentTargetType: targetType,
      );
    } else if (loadMore) {
      state = state.copyWith(isLoadingMore: true);
    }

    try {
      final result = await _repository.getComments(
        targetId: targetId,
        targetType: targetType,
        cursor: cursor,
        limit: limit,
      );

      if (result.isSuccess) {
        final pageResult = result.data!;
        final newComments = pageResult.comments;
        final nextCursor = pageResult.nextCursor;

        if (loadMore) {
          // Dedupe by id against the union of all currently-loaded comments
          // (across targets — cheap because Set lookup is O(1)). A server
          // replay of the same page must not produce duplicate rows.
          final existingIds = state.comments.map((c) => c.id).toSet();
          final freshRows = newComments
              .where((c) => !existingIds.contains(c.id))
              .toList();

          state = state.copyWith(
            comments: [...state.comments, ...freshRows],
            isLoading: false,
            isLoadingMore: false,
            nextCursor: nextCursor,
            // Single exhaustion authority: the backend returns no cursor when
            // the list is fully drained.
            hasMore: nextCursor != null,
          );
          // Embedded engagement is authoritative: drop overrides whose
          // server rows just arrived; others (not on this page) are kept.
          ref
              .read(commentLikeOverrideProvider.notifier)
              .syncWithServer(freshRows.map((c) => c.id));
        } else {
          // Fresh load / refresh: replace this target's comments, keep any
          // cross-target rows in state. Server order is preserved (ASC).
          final otherComments = state.comments
              .where((c) => c.postId != targetId)
              .toList();

          state = state.copyWith(
            comments: [...otherComments, ...newComments],
            isLoading: false,
            isLoadingMore: false,
            currentTargetId: targetId,
            currentTargetType: targetType,
            nextCursor: nextCursor,
            hasMore: nextCursor != null,
          );
          // Embedded engagement is authoritative: drop overrides whose
          // server rows just arrived; others (not on this page) are kept.
          ref
              .read(commentLikeOverrideProvider.notifier)
              .syncWithServer(newComments.map((c) => c.id));
        }
      } else {
        state = state.copyWith(
          isLoading: false,
          isLoadingMore: false,
          loadFailure: CommentLoadFailure.loadFailed,
          serverMessage: result.error,
        );
      }
    } catch (e) {
      state = state.copyWith(
        isLoading: false,
        isLoadingMore: false,
        loadFailure: CommentLoadFailure.loadFailed,
        serverMessage: null,
      );
    } finally {
      _isLoading = false;
    }
  }

  /// Create a new comment.
  ///
  /// ONE logical operation owns ONE idempotency key; the pending row stores it
  /// so a retry replays the same key.
  Future<Result<Comment>> createComment({
    required String targetId,
    required CommentTargetType targetType,
    required String content,
    String? parentId,
    List<String> mediaUrls = const [],
    List<MentionOccurrence> mentions = const [],
    String? targetOwnerId,
    String? currentUserId,
    String? currentUserName,
  }) {
    return _sendComment(
      targetId: targetId,
      targetType: targetType,
      content: content,
      parentId: parentId,
      mediaUrls: mediaUrls,
      mentions: mentions,
      idempotencyKey: const Uuid().v4(),
    );
  }

  Future<Result<Comment>> _sendComment({
    required String targetId,
    required CommentTargetType targetType,
    required String content,
    required String idempotencyKey,
    String? parentId,
    List<String> mediaUrls = const [],
    List<MentionOccurrence> mentions = const [],
  }) async {
    // Media can stand alone: allow empty body when media present
    if (content.trim().isEmpty && mediaUrls.isEmpty) {
      final validateCommentPost = ref.read(validateCommentPostUseCaseProvider);
      final validationResult = await validateCommentPost(content: content);
      if (validationResult.isError) {
        return Result.error(
          validationResult.error ?? '',
          code: validationResult.errorCode ?? commentValidationFailedCode,
        );
      }
    }

    // The row exists BEFORE the request does: a list that looks unchanged after
    // Send is what made the first tap feel ignored. It is dropped the moment the
    // server row arrives, and kept (marked failed) when the send fails.
    final pendingId = _beginPendingComment(
      targetId: targetId,
      targetType: targetType,
      content: content,
      parentId: parentId,
      mediaUrls: mediaUrls,
      mentions: mentions,
      idempotencyKey: idempotencyKey,
    );

    final result = await _repository.createComment(
      targetId: targetId,
      targetType: targetType,
      content: content,
      idempotencyKey: idempotencyKey,
      parentId: parentId,
      mediaUrls: mediaUrls,
      mentions: mentions,
    );

    if (result.isSuccess) {
      final newComment = result.data!;

      // C-ORDER — append at the tail to preserve backend ASC (oldest-first)
      // ordering; the comment is the newest row and belongs at the end.
      state = state.copyWith(
        pendingComments: _withoutPendingComment(pendingId),
        comments: [...state.comments, newComment],
      );
      _refreshDetailCommentCount(targetId);
      _scheduleMediaReadinessRefresh(
        targetId: targetId,
        targetType: targetType,
        mediaUrls: mediaUrls,
      );

      return Result.success(newComment);
    }

    _markPendingCommentFailed(pendingId);
    return result;
  }

  /// Retries a failed comment from its own pending row.
  ///
  /// The row is dropped here and re-created by the canonical create path, so a
  /// retry never leaves a duplicate behind. The logical idempotency key is
  /// replayed verbatim so the backend can return the existing row when the
  /// first request already committed but its response was lost.
  Future<Result<Comment>> retryPendingComment(String pendingId) async {
    final payload = _pendingCommentPayloads.remove(pendingId);
    if (payload == null) {
      return Result.error('', code: commentNothingToRetryCode);
    }

    state = state.copyWith(pendingComments: _withoutPendingComment(pendingId));

    if (payload.resourceType != null && payload.resourceId != null) {
      return _sendCommerceReferenceComment(
        postId: payload.targetId,
        resourceType: payload.resourceType!,
        resourceId: payload.resourceId!,
        pendingLabel: payload.pendingLabel,
        body: payload.content.isEmpty ? null : payload.content,
        mediaUrls: payload.mediaUrls,
        mentions: payload.mentions,
        idempotencyKey: payload.idempotencyKey,
      );
    }

    return _sendComment(
      targetId: payload.targetId,
      targetType: payload.targetType,
      content: payload.content,
      parentId: payload.parentId,
      mediaUrls: payload.mediaUrls,
      mentions: payload.mentions,
      idempotencyKey: payload.idempotencyKey,
    );
  }

  /// Shows the comment the user is sending, before the server confirms it.
  String _beginPendingComment({
    required String targetId,
    required CommentTargetType targetType,
    required String content,
    required String idempotencyKey,
    String? parentId,
    List<String> mediaUrls = const [],
    List<MentionOccurrence> mentions = const [],
    String? resourceType,
    String? resourceId,
    String? pendingLabel,
  }) {
    final pendingId =
        'pending_${DateTime.now().microsecondsSinceEpoch}_${_pendingCommentSeq++}';

    _pendingCommentPayloads[pendingId] = _PendingCommentPayload(
      targetId: targetId,
      targetType: targetType,
      content: content,
      idempotencyKey: idempotencyKey,
      parentId: parentId,
      mediaUrls: mediaUrls,
      mentions: mentions,
      resourceType: resourceType,
      resourceId: resourceId,
      pendingLabel: pendingLabel,
    );

    state = state.copyWith(
      pendingComments: [
        ...state.pendingComments,
        PendingComment(
          id: pendingId,
          postId: targetId,
          // A media-only comment still says something while it is in flight.
          content: content.isEmpty ? (pendingLabel ?? 'Lampiran') : content,
          mediaUrls: mediaUrls,
          parentId: parentId,
          createdAt: DateTime.now(),
        ),
      ],
    );

    return pendingId;
  }

  List<PendingComment> _withoutPendingComment(String pendingId) =>
      state.pendingComments.where((row) => row.id != pendingId).toList();

  /// Keeps a failed comment on screen as an actionable row instead of dropping it
  /// behind a transient message.
  void _markPendingCommentFailed(String pendingId) {
    if (!_pendingCommentPayloads.containsKey(pendingId)) return;

    state = state.copyWith(
      pendingComments: state.pendingComments
          .map((row) => row.id == pendingId ? row.copyWith(failed: true) : row)
          .toList(),
    );
  }

  /// Create a commerce reference comment (seller response).
  ///
  /// One tap = one row: [mediaUrls] ride on the same commerce-reference
  /// row (backend persists both atomically), never as a second comment.
  Future<Result<Comment>> createCommerceReferenceComment({
    required String postId,
    required String resourceType,
    required String resourceId,
    required String pendingLabel,
    String? body,
    List<String> mediaUrls = const [],
    List<MentionOccurrence> mentions = const [],
  }) {
    return _sendCommerceReferenceComment(
      postId: postId,
      resourceType: resourceType,
      resourceId: resourceId,
      pendingLabel: pendingLabel,
      body: body,
      mediaUrls: mediaUrls,
      mentions: mentions,
      idempotencyKey: const Uuid().v4(),
    );
  }

  Future<Result<Comment>> _sendCommerceReferenceComment({
    required String postId,
    required String resourceType,
    required String resourceId,
    required String idempotencyKey,
    String? pendingLabel,
    String? body,
    List<String> mediaUrls = const [],
    List<MentionOccurrence> mentions = const [],
  }) async {
    // Same provisional row as a normal comment: the seller's attach flow must not
    // look inert either.
    final pendingId = _beginPendingComment(
      targetId: postId,
      targetType: CommentTargetType.post,
      content: body ?? '',
      mediaUrls: mediaUrls,
      mentions: mentions,
      resourceType: resourceType,
      resourceId: resourceId,
      pendingLabel: pendingLabel,
      idempotencyKey: idempotencyKey,
    );

    final result = await _repository.createCommerceReferenceComment(
      postId: postId,
      resourceType: resourceType,
      resourceId: resourceId,
      idempotencyKey: idempotencyKey,
      body: body,
      mediaUrls: mediaUrls,
      mentions: mentions,
    );

    if (result.isSuccess) {
      final newComment = result.data!;

      // C-ORDER — append at the tail (ASC), same as normal comment create.
      state = state.copyWith(
        pendingComments: _withoutPendingComment(pendingId),
        comments: [...state.comments, newComment],
      );
      _refreshDetailCommentCount(postId);
      _scheduleMediaReadinessRefresh(
        targetId: postId,
        targetType: CommentTargetType.post,
        mediaUrls: mediaUrls,
      );

      return Result.success(newComment);
    }

    _markPendingCommentFailed(pendingId);
    return result;
  }

  /// Comment media uses the SAME async derivative pipeline as every surface:
  /// images render the original immediately, videos gain their poster when the
  /// readiness worker flips the row. Refresh the list shortly after success so
  /// a video-only comment does not stay on its placeholder until the user
  /// navigates away and back. No per-tile retry loop.
  void _scheduleMediaReadinessRefresh({
    required String targetId,
    required CommentTargetType targetType,
    required List<String> mediaUrls,
  }) {
    if (!mediaUrls.any(MediaUploadOrchestrator.isVideoUrl)) return;
    for (final delay in const [Duration(seconds: 6), Duration(seconds: 16)]) {
      Future<void>.delayed(delay, () {
        if (!ref.mounted) return;
        if (state.currentTargetId != targetId) return;
        loadComments(targetId: targetId, targetType: targetType);
      });
    }
  }

  /// Delete a comment (soft delete).
  ///
  /// One logical delete owns ONE in-flight slot: while a delete is running the
  /// id sits in [CommentState.deletingCommentIds] (the menu renders disabled),
  /// and a second dispatch awaits the SAME request instead of duplicating it.
  Future<Result<bool>> deleteComment(String commentId) {
    final inFlight = _deleteOperations[commentId];
    if (inFlight != null) return inFlight;

    final operation = _deleteComment(commentId);
    _deleteOperations[commentId] = operation;
    return operation;
  }

  Future<Result<bool>> _deleteComment(String commentId) async {
    state = state.copyWith(
      deletingCommentIds: {...state.deletingCommentIds, commentId},
    );

    try {
      final result = await _repository.deleteComment(commentId);

      if (result.isSuccess) {
        // The removed row's own post is the count to refresh; the comment
        // list may also carry rows from another target, so do not assume
        // the current target.
        String? targetId = state.currentTargetId;
        for (final c in state.comments) {
          if (c.id == commentId) {
            targetId = c.postId;
            break;
          }
        }

        state = state.copyWith(
          comments: state.comments.where((c) => c.id != commentId).toList(),
          deletingCommentIds: {...state.deletingCommentIds}..remove(commentId),
        );
        _refreshDetailCommentCount(targetId);
      } else {
        // The row stays on screen, actionable, and its menu re-enables.
        state = state.copyWith(
          deletingCommentIds: {...state.deletingCommentIds}..remove(commentId),
        );
      }

      return result;
    } catch (_) {
      state = state.copyWith(
        deletingCommentIds: {...state.deletingCommentIds}..remove(commentId),
      );
      return Result.error('', code: commentDeleteFailedCode);
    } finally {
      _deleteOperations.remove(commentId);
    }
  }

  /// Converges the comment-count authority after a successful delete.
  ///
  /// The count lives on `post.engagement.commentCount`, recomputed by the
  /// backend on every content GET. The ONLY canonical way to re-read it is
  /// `PostDetail.fetchPost` — never `ref.invalidate`, which would reset a
  /// live detail screen back to `PostDetailState.initial` (blank). Guarded
  /// with `ref.exists` so a discussion opened from the feed (no live detail
  /// surface) does not fetch a post nobody is watching.
  void _refreshDetailCommentCount(String? targetId) {
    if (targetId == null || !ref.exists(postDetailProvider)) return;
    ref.read(postDetailProvider.notifier).fetchPost(targetId);
  }

  /// Update a comment body (author only).
  ///
  /// One logical edit owns ONE in-flight slot: a second dispatch for the same
  /// comment id while one is running awaits the SAME request instead of firing
  /// a duplicate PUT. Invalid input is rejected BEFORE the slot is taken, so it
  /// can never leave a stale operation behind that would block a later edit.
  Future<Result<Comment>> updateComment({
    required String commentId,
    required String body,
    List<MentionOccurrence> mentions = const [],
  }) {
    final trimmed = body.trim();
    if (trimmed.isEmpty) {
      return Future.value(Result.error('', code: commentBodyEmptyCode));
    }
    // Length is measured in Unicode code points (runes), matching the backend
    // contract, so valid multilingual text is never rejected for its UTF-8
    // byte width.
    if (trimmed.runes.length > commentMaxBodyLength) {
      return Future.value(Result.error('', code: commentBodyTooLongCode));
    }

    final inFlight = _updateOperations[commentId];
    if (inFlight != null) return inFlight;

    final operation = _updateComment(
      commentId: commentId,
      body: trimmed,
      mentions: mentions,
    );
    _updateOperations[commentId] = operation;
    return operation;
  }

  Future<Result<Comment>> _updateComment({
    required String commentId,
    required String body,
    required List<MentionOccurrence> mentions,
  }) async {
    try {
      final result = await _repository.updateComment(
        commentId: commentId,
        body: body,
        mentions: mentions,
      );
      if (result.isSuccess) {
        final updated = result.data!;
        final updatedComments = state.comments
            .map((c) => c.id == commentId ? updated : c)
            .toList();
        state = state.copyWith(comments: updatedComments);
      }
      return result;
    } finally {
      // Released on every terminal outcome — success AND failure — so the row
      // can be edited again (retry) after a server error.
      _updateOperations.remove(commentId);
    }
  }

  /// Clear error state
  void clearError() {
    state = state.copyWith(loadFailure: null, serverMessage: null);
  }

  /// Reset state for new target
  void resetForTarget(String targetId, CommentTargetType targetType) {
    if (state.currentTargetId != targetId ||
        state.currentTargetType != targetType) {
      state = const CommentState();
    }
  }
}
