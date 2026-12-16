import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';

/// A comment the composer is still sending.
///
/// Deliberately NOT a [Comment]: the domain list only ever holds server truth.
/// This is the composer's own in-flight row — the same idea as the pending media
/// strip — so tapping Send puts the comment on screen immediately without
/// inventing a fake domain entity, and a failed send can never masquerade as a
/// persisted comment.
class PendingComment {
  final String id;
  final String postId;
  final String content;

  /// Remote media URLs attached at Send. They are already uploaded (the
  /// composer uploads before creating the comment), so the provisional row can
  /// show the real media immediately — a media-only comment is never just a
  /// "Lampiran" label while it is in flight.
  final List<String> mediaUrls;
  final String? parentId;
  final DateTime createdAt;
  final bool failed;

  const PendingComment({
    required this.id,
    required this.postId,
    required this.content,
    required this.createdAt,
    this.mediaUrls = const [],
    this.parentId,
    this.failed = false,
  });

  PendingComment copyWith({bool? failed}) {
    return PendingComment(
      id: id,
      postId: postId,
      content: content,
      mediaUrls: mediaUrls,
      parentId: parentId,
      createdAt: createdAt,
      failed: failed ?? this.failed,
    );
  }
}

/// Typed comment-list load failure codes.
enum CommentLoadFailure { loadFailed }

/// Comment State
///
/// CONTRACT ALIGNMENT V1:
/// - Represents the state of comments in the application
/// - Pure state class - no business logic
/// - Comments keyed by target (postId + targetType) for organization
class CommentState {
  /// All loaded comments across different targets
  final List<Comment> comments;

  /// Loading indicator
  final bool isLoading;

  /// Typed load failure if any
  final CommentLoadFailure? loadFailure;

  /// Backend-authored message, rendered verbatim when present.
  final String? serverMessage;

  /// Current target being viewed
  final String? currentTargetId;

  /// Current target type
  final CommentTargetType? currentTargetType;

  /// C-CURSOR — Pagination state owned by the notifier.
  ///
  /// `nextCursor` is the backend cursor to pass to the NEXT loadMore fetch.
  /// Null means the first page has not been fetched yet. The notifier
  /// overwrites it with the page's `nextCursor` on every load; a null page
  /// cursor flips [hasMore] to false. Callers (e.g. discussion_screen) MUST
  /// NOT pass an explicit page argument; the notifier owns the cursor.
  final String? nextCursor;

  /// false once the comment list for the current target is known to be
  /// exhausted (backend returned a page with no nextCursor). Callers MUST
  /// short-circuit loadMore when this is false so the same page is not
  /// refetched indefinitely on continued scroll.
  final bool hasMore;

  /// Distinct from `isLoading` (initial load). True only while
  /// a pagination loadMore is in flight; lets the UI render an in-list
  /// spinner without rebuilding the entire list as a loading state.
  final bool isLoadingMore;

  /// Rows the composer is still sending, rendered after the server rows.
  ///
  /// Kept out of [comments] on purpose: the domain list stays server truth, and
  /// only the composer's own row is provisional.
  final List<PendingComment> pendingComments;

  /// Comment ids whose delete request is currently in flight.
  ///
  /// The single UI authority for the per-row in-flight state: while an id is
  /// present, its menu is disabled and the delete action must not be
  /// dispatched again. The id is removed on success (row leaves [comments])
  /// and on failure (row stays actionable).
  final Set<String> deletingCommentIds;

  const CommentState({
    this.comments = const [],
    this.isLoading = false,
    this.loadFailure,
    this.serverMessage,
    this.currentTargetId,
    this.currentTargetType,
    this.nextCursor,
    this.hasMore = true,
    this.isLoadingMore = false,
    this.pendingComments = const [],
    this.deletingCommentIds = const {},
  });

  /// Check if currently loading
  bool get isLoadingComments => isLoading;

  CommentState copyWith({
    List<Comment>? comments,
    List<PendingComment>? pendingComments,
    Set<String>? deletingCommentIds,
    bool? isLoading,
    CommentLoadFailure? loadFailure,
    String? serverMessage,
    String? currentTargetId,
    CommentTargetType? currentTargetType,
    String? nextCursor,
    bool? hasMore,
    bool? isLoadingMore,
  }) {
    return CommentState(
      comments: comments ?? this.comments,
      pendingComments: pendingComments ?? this.pendingComments,
      deletingCommentIds: deletingCommentIds ?? this.deletingCommentIds,
      isLoading: isLoading ?? this.isLoading,
      loadFailure: loadFailure,
      serverMessage: serverMessage,
      currentTargetId: currentTargetId ?? this.currentTargetId,
      currentTargetType: currentTargetType ?? this.currentTargetType,
      nextCursor: nextCursor ?? this.nextCursor,
      hasMore: hasMore ?? this.hasMore,
      isLoadingMore: isLoadingMore ?? this.isLoadingMore,
    );
  }
}
