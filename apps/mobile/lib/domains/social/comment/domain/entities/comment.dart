import 'package:equatable/equatable.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/attachment/entities/share_reference.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/domain/media_status.dart';

/// Maximum comment body length in Unicode code points (runes) after trim.
///
/// Mirrors the backend `entity.MaxCommentBodyLength`. Both layers count code
/// points — never UTF-8 bytes or UTF-16 code units — so a multilingual body of
/// N code points is accepted regardless of its byte/unit width. The same
/// convention is used for cancel-reason length (CancelOrderParams).
const int commentMaxBodyLength = 2000;

class CommentMedia extends Equatable {
  final String id;
  final String mediaUrl;
  final String mediaType;
  final int position;
  final String? thumbnailUrl;
  final String? blurhash;
  final MediaProcessingStatus status;

  const CommentMedia({
    required this.id,
    required this.mediaUrl,
    required this.mediaType,
    required this.position,
    this.thumbnailUrl,
    this.blurhash,
    this.status = MediaProcessingStatus.ready,
  });

  bool get isVideo => mediaType == 'video';

  @override
  List<Object?> get props => [id, mediaUrl, mediaType, position, status];
}

/// Comment Entity - canonical domain entity for comments system.
///
/// Comment is a social interaction object, NOT a commerce object.
/// reference represents seller response/recommendation ONLY.
/// Does NOT represent binding offers, negotiations, or transactions.
/// Reply max depth = 1 (top-level comments can be replied, replies cannot).
///
/// SINGLE REFERENCE MODEL:
/// - reference uses ShareReference (canonical cross-domain reference)
/// - targetType = "for_sale" / "auction" / "content"
///
/// Pure domain entity - no Flutter/Firebase dependencies.
class Comment extends Equatable {
  final String id;
  final String authorId;
  final String postId;
  // Author info embedded in response for proper UI rendering
  final String authorUsername;
  final String? authorAvatarUrl;
  final String? body;
  final String type;
  final ShareReference? reference; // Unified reference using ShareReference

  /// Canonical viewer-aware envelope for the referenced commerce resource
  /// (for_sale / auction): LIVE payload or TOMBSTONE, resolved per viewer by
  /// the backend projection authority. This is the ONLY display source for a
  /// commerce-reference comment — [reference] carries identity only.
  final ResourceProjection? resourceProjection;
  final List<CommentMedia> media;

  /// Canonical Comment Mention occurrences from `mention_occurrences`.
  /// Every occurrence is preserved, including repeated mentions of one user.
  /// Independent from commerce reference and never derived from typed text.
  final List<MentionOccurrence> mentions;
  final String? parentId; // Set for replies (max depth = 1)
  final DateTime createdAt;
  final DateTime? updatedAt;
  final DateTime? deletedAt;

  /// Canonical edit marker: non-null once the author has edited the body,
  /// null when the comment has never been edited. It is independent of
  /// [updatedAt] — the backend also mutates updated_at on soft-delete and
  /// moderation restore, so it cannot indicate an edit.
  final DateTime? editedAt;

  /// E3.1 — Canonical governance lifecycle for the comment AUTHOR identity
  /// (PublicCard.UserCard.Lifecycle on the comment-author seam).
  ///
  /// Independent of [deletedAt] (which is the COMMENT's own soft-delete
  /// state, not the author's). Defaults to active for null / unknown /
  /// missing wire values so legacy backend payloads keep rendering
  /// today's behavior.
  ///
  /// Mobile preparation only — backend currently emits `null` for this
  /// field. The mobile redaction seam is wired ahead of any backend
  /// activation per E3.1 doctrine.
  final ContentLifecycle authorLifecycle;

  /// Canonical PUBLIC KYC indicator for the comment author, sourced from
  /// `author.is_kyc_verified` on the backend comment-author card.
  final bool authorIsKycVerified;

  /// Embedded engagement counts from the backend (`CommentResponse.engagement`).
  /// Null when the envelope is absent (legacy payloads); fields inside are
  /// individually nullable — null means unavailable, 0 is a genuine zero.
  final CommentEngagement? engagement;

  const Comment({
    required this.id,
    required this.authorId,
    required this.postId,
    required this.authorUsername,
    this.authorAvatarUrl,
    this.body,
    required this.type,
    this.reference,
    this.resourceProjection,
    this.media = const [],
    this.mentions = const [],
    this.parentId,
    required this.createdAt,
    this.updatedAt,
    this.deletedAt,
    this.editedAt,
    this.authorLifecycle = ContentLifecycle.active,
    this.authorIsKycVerified = false,
    this.engagement,
  });

  /// Check if this is a commerce reference comment (seller response)
  bool get isCommerceReference => type == 'commerce_reference';

  /// Check if this comment has a reference attached
  bool get hasReference => reference != null;

  /// Check if this is a normal comment
  bool get isNormal => type == 'normal';

  /// Check if this comment has been deleted (soft delete)
  bool get isDeleted => deletedAt != null;

  /// Check if this is a reply (has parent)
  bool get isReply => parentId != null;

  /// Check if this is a top-level comment (can be replied to)
  bool get isTopLevel => parentId == null;

  /// True once the author has edited this comment's body. Drives the "Diedit"
  /// indicator; the same rule applies to top-level comments and replies.
  bool get isEdited => editedAt != null;

  @override
  List<Object?> get props => [
    id,
    authorId,
    postId,
    authorUsername,
    authorAvatarUrl,
    body,
    type,
    reference,
    resourceProjection,
    media,
    mentions,
    parentId,
    createdAt,
    updatedAt,
    deletedAt,
    editedAt,
    authorLifecycle,
    engagement,
  ];

  Comment copyWith({
    String? id,
    String? authorId,
    String? postId,
    String? authorUsername,
    String? authorAvatarUrl,
    String? body,
    String? type,
    ShareReference? reference,
    ResourceProjection? resourceProjection,
    List<CommentMedia>? media,
    List<MentionOccurrence>? mentions,
    String? parentId,
    DateTime? createdAt,
    DateTime? updatedAt,
    DateTime? deletedAt,
    DateTime? editedAt,
    ContentLifecycle? authorLifecycle,
    bool? authorIsKycVerified,
    CommentEngagement? engagement,
  }) {
    return Comment(
      id: id ?? this.id,
      authorId: authorId ?? this.authorId,
      postId: postId ?? this.postId,
      authorUsername: authorUsername ?? this.authorUsername,
      authorAvatarUrl: authorAvatarUrl ?? this.authorAvatarUrl,
      body: body ?? this.body,
      type: type ?? this.type,
      reference: reference ?? this.reference,
      resourceProjection: resourceProjection ?? this.resourceProjection,
      media: media ?? this.media,
      mentions: mentions ?? this.mentions,
      parentId: parentId ?? this.parentId,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
      deletedAt: deletedAt ?? this.deletedAt,
      editedAt: editedAt ?? this.editedAt,
      authorLifecycle: authorLifecycle ?? this.authorLifecycle,
      authorIsKycVerified: authorIsKycVerified ?? this.authorIsKycVerified,
      engagement: engagement ?? this.engagement,
    );
  }
}

/// Embedded engagement counts for a comment.
///
/// All fields nullable: null means unavailable (envelope absent, aggregation
/// failed, or `isLiked` for anonymous readers) — never coerce to zero.
class CommentEngagement extends Equatable {
  final int? likeCount;
  final int? replyCount;
  final bool? isLiked;

  const CommentEngagement({this.likeCount, this.replyCount, this.isLiked});

  @override
  List<Object?> get props => [likeCount, replyCount, isLiked];
}

/// Cursor page of comments returned by the canonical list endpoint.
///
/// C-IDENT / C-CURSOR:
/// - [comments] in backend ASC (oldest-first) order.
/// - [nextCursor] is the opaque cursor to pass to the next page fetch; null
///   means the list is exhausted (the backend list carries no `total`).
class CommentPage extends Equatable {
  final List<Comment> comments;
  final String? nextCursor;

  const CommentPage({required this.comments, this.nextCursor});

  @override
  List<Object?> get props => [comments, nextCursor];
}

/// Comment type enum matching backend CommentType
///
/// Aligned with backend/internal/domain/post/entity/comment.go
enum CommentType {
  /// Normal text comment
  normal('normal'),

  /// Commerce reference comment (seller response with resource attachment)
  commerceReference('commerce_reference');

  const CommentType(this.value);
  final String value;

  static CommentType fromString(String value) {
    return CommentType.values.firstWhere(
      (type) => type.value == value,
      orElse: () => CommentType.normal,
    );
  }
}

/// Comment target type enum matching backend CommentTargetType.
///
/// Only 'post' target is canonical for V1.
enum CommentTargetType {
  /// Post — the only canonical target for V1.
  post('post');

  const CommentTargetType(this.value);
  final String value;

  static CommentTargetType fromString(String value) {
    return CommentTargetType.values.firstWhere(
      (type) => type.value == value,
      orElse: () => CommentTargetType.post,
    );
  }
}
