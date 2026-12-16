import 'package:equatable/equatable.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/attachment/entities/share_reference.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/utils/public_kyc_wire.dart';

/// API DTO for comment response from backend
///
/// CONTRACT ALIGNMENT V1:
/// - Aligned with backend CommentResponse at:
///   backend/internal/social/post/delivery/http/comment_response.go
/// - reference is seller response only, NOT a binding offer
/// - Author info embedded in response for proper UI rendering
/// - Reply max depth = 1 (parent_id for replies)
///
/// SINGLE REFERENCE MODEL:
/// - reference uses ShareReference format (canonical cross-domain reference)
/// - targetType = "for_sale" for seller responses
class CommentMediaDto extends Equatable {
  final String id;
  final String storageKey;
  final String mediaUrl;
  final String mediaType;
  final int position;
  final String? thumbnailUrl;
  final String? blurhash;
  final String? status;

  const CommentMediaDto({
    required this.id,
    required this.storageKey,
    required this.mediaUrl,
    required this.mediaType,
    required this.position,
    this.thumbnailUrl,
    this.blurhash,
    this.status,
  });

  factory CommentMediaDto.fromJson(Map<String, dynamic> json) =>
      CommentMediaDto(
        id: json['id'] as String,
        storageKey: json['storage_key'] as String,
        mediaUrl: json['media_url'] as String,
        mediaType: json['media_type'] as String,
        position: json['position'] as int,
        thumbnailUrl: json['thumbnail_url'] as String?,
        blurhash: json['blurhash'] as String?,
        status: json['status'] as String?,
      );

  @override
  List<Object?> get props => [id, storageKey, mediaUrl, position, status];
}

class CommentDto extends Equatable {
  final String id;
  final String postId;
  final String authorId;
  // Author info embedded in response
  final String authorUsername;
  final String? authorAvatarUrl;
  final String? body;
  final String type;
  final ShareReference? reference; // Unified reference using ShareReference

  /// Canonical viewer-aware envelope for a commerce-reference comment
  /// (for_sale / auction) — LIVE payload or TOMBSTONE, resolved per viewer.
  /// Tolerant parse: a malformed envelope degrades to null, and there is NO
  /// snapshot fallback by design.
  final ResourceProjection? resourceProjection;
  final String? parentId; // Set for replies (max depth = 1)
  final List<CommentMediaDto> media; // foto+video

  /// Canonical Comment Mention occurrences. Every occurrence is preserved,
  /// including repeated mentions of the same user.
  final List<MentionOccurrence> mentions;
  final DateTime createdAt;
  final DateTime? updatedAt;
  final DateTime? deletedAt;

  /// Canonical edit marker from the backend (`edited_at`): non-null once the
  /// author has edited the comment body, null otherwise. This is the "Diedit"
  /// authority — NOT updated_at, which the backend also mutates on soft-delete
  /// and moderation restore.
  final DateTime? editedAt;

  /// E3.1 — Comment author lifecycle wire field, parsed from the nested
  /// canonical CommentAuthorCard at `author.lifecycle` with fallback to
  /// `card.author.lifecycle` for envelope shapes that may layer a
  /// PostCard wrapper. Always tolerant: null / missing / unknown is
  /// converted to `ContentLifecycle.active` at the mapper layer.
  ///
  /// Backend emits `null` today (publiccard.New leaves Lifecycle reserved-
  /// nil on comments per comment_response.go); this field exists so the
  /// mobile redaction seam is in place before any backend activation. No
  /// build_runner regeneration is needed — CommentDto.fromJson is hand-
  /// written, so the new field is read inline.
  final String? authorLifecycle;

  /// Canonical PUBLIC KYC boolean from `author.is_kyc_verified` (fallback
  /// `card.author.is_kyc_verified`). Never a legacy verification flag.
  final bool authorIsKycVerified;

  /// Embedded engagement counts from the backend list/detail envelope
  /// (`CommentResponse.engagement`): like count, direct reply count, and
  /// — when authenticated — whether the viewer liked this comment. All
  /// nullable: null means unavailable (never coerce to zero), 0 is a
  /// genuine zero. Replies carry `likeCount`; their `replyCount` is 0
  /// (no further hierarchy).
  final CommentEngagementDto? engagement;

  const CommentDto({
    required this.id,
    required this.postId,
    required this.authorId,
    required this.authorUsername,
    this.authorAvatarUrl,
    this.body,
    required this.type,
    this.reference,
    this.resourceProjection,
    this.parentId,
    this.media = const [],
    this.mentions = const [],
    required this.createdAt,
    this.updatedAt,
    this.deletedAt,
    this.editedAt,
    this.authorLifecycle,
    this.authorIsKycVerified = false,
    this.engagement,
  });

  factory CommentDto.fromJson(Map<String, dynamic> json) {
    return CommentDto(
      id: json['id'] as String,
      // C-IDENT — canonical wire key is `target_id` (backend CommentResponse),
      // mapped to the local postId field.
      postId: json['target_id'] as String,
      authorId: json['author_id'] as String,
      authorUsername: json['author_username'] as String? ?? '',
      authorAvatarUrl: json['author_avatar_url'] as String?,
      body: json['body'] as String?,
      type: json['type'] as String,
      reference: json['reference'] != null
          ? ShareReference.fromJson(json['reference'] as Map<String, dynamic>)
          : null,
      resourceProjection: _readResourceProjection(json),
      parentId: json['parent_id'] as String?,
      media:
          (json['media'] as List<dynamic>?)
              ?.map((e) => CommentMediaDto.fromJson(e as Map<String, dynamic>))
              .toList() ??
          [],
      mentions:
          (json['mentions'] as List<dynamic>?)
              ?.map(
                (e) => MentionOccurrence.fromJson(e as Map<String, dynamic>),
              )
              .toList() ??
          const [],
      createdAt: DateTime.parse(json['created_at'] as String),
      updatedAt: json['updated_at'] != null
          ? DateTime.parse(json['updated_at'] as String)
          : null,
      deletedAt: json['deleted_at'] != null
          ? DateTime.parse(json['deleted_at'] as String)
          : null,
      editedAt: json['edited_at'] != null
          ? DateTime.parse(json['edited_at'] as String)
          : null,
      authorLifecycle: _readAuthorLifecycle(json),
      authorIsKycVerified: _readAuthorKycVerified(json),
      engagement: _readEngagement(json),
    );
  }

  /// Check if this is a commerce reference comment
  bool get isCommerceReference => type == 'commerce_reference';

  /// Check if this is a normal comment
  bool get isNormal => type == 'normal';

  /// Check if this is a reply (has parent)
  bool get isReply => parentId != null;

  /// Check if this is a top-level comment (can be replied to)
  bool get isTopLevel => parentId == null;

  @override
  List<Object?> get props => [id, postId, createdAt, editedAt, engagement];
}

/// Embedded engagement counts for a comment (`CommentResponse.engagement`).
///
/// All fields nullable: null means the backend did not provide the value
/// (aggregation unavailable, or `isLiked` for anonymous readers) — never
/// coerce to zero. Parsing tolerates `num` and converts to `int`.
class CommentEngagementDto extends Equatable {
  final int? likeCount;
  final int? replyCount;
  final bool? isLiked;

  const CommentEngagementDto({this.likeCount, this.replyCount, this.isLiked});

  factory CommentEngagementDto.fromJson(Map<String, dynamic> json) {
    int? readCount(String key) {
      final v = json[key];
      return v is num ? v.toInt() : null;
    }

    final liked = json['isLiked'];
    return CommentEngagementDto(
      likeCount: readCount('likeCount'),
      replyCount: readCount('replyCount'),
      isLiked: liked is bool ? liked : null,
    );
  }

  @override
  List<Object?> get props => [likeCount, replyCount, isLiked];
}

/// Reads the embedded `engagement` envelope. Null / missing / malformed
/// degrades to null — the comment then renders without counts instead of
/// fabricated zeros.
CommentEngagementDto? _readEngagement(Map<String, dynamic> json) {
  final raw = json['engagement'];
  if (raw is! Map<String, dynamic>) return null;
  try {
    return CommentEngagementDto.fromJson(raw);
  } on FormatException {
    return null;
  }
}

/// Extract the comment-author lifecycle from the wire envelope.
///
/// Preference order:
///   1. `author.lifecycle`      — populated by publiccard.NewWithLifecycle
///                               on the comment-author card.
///   2. `card.author.lifecycle` — fallback for envelope shapes that may
///                               wrap a PostCard-style author block.
///
/// Returns null when both paths are absent. The mapper converts null
/// into `ContentLifecycle.active` via ContentLifecycleParse.fromWire.
bool _readAuthorKycVerified(Map<String, dynamic> json) {
  final direct = publicKycVerifiedFromUserCard(json['author']);
  if (direct) return true;
  final card = json['card'];
  if (card is Map<String, dynamic>) {
    return publicKycVerifiedFromUserCard(card['author']);
  }
  return false;
}

String? _readAuthorLifecycle(Map<String, dynamic> json) {
  final author = json['author'];
  if (author is Map<String, dynamic>) {
    final lc = author['lifecycle'];
    if (lc is String && lc.isNotEmpty) return lc;
  }
  final card = json['card'];
  if (card is Map<String, dynamic>) {
    final cardAuthor = card['author'];
    if (cardAuthor is Map<String, dynamic>) {
      final lc = cardAuthor['lifecycle'];
      if (lc is String && lc.isNotEmpty) return lc;
    }
  }
  return null;
}

/// Parse the canonical resource projection envelope for a commerce-reference
/// comment. Any malformed shape degrades to null — the comment then renders
/// without an envelope instead of falling back to a snapshot.
ResourceProjection? _readResourceProjection(Map<String, dynamic> json) {
  final raw = json['resource_projection'];
  if (raw is! Map<String, dynamic>) return null;
  try {
    return ResourceProjection.fromJson(raw);
  } on FormatException {
    return null;
  }
}

/// Resource reference request for creating commerce reference comments.
///
/// Identity only. Display data is resolved by the backend projection authority
/// and must never be copied into the create payload.
class ResourceReferenceRequest {
  final String resourceType;
  final String resourceId;

  const ResourceReferenceRequest({
    required this.resourceType,
    required this.resourceId,
  });

  Map<String, dynamic> toJson() => {
    'resource_type': resourceType,
    'resource_id': resourceId,
  };
}

/// Request DTO to create a commerce reference comment.
///
/// One tap = one row: an optional body plus optional foto+video ride on the
/// same commerce-reference row (backend persists both atomically).
class CreateCommerceReferenceCommentDto {
  final ResourceReferenceRequest resourceReference;
  final String? body;
  final List<CommentCreateMediaDto>? media;
  final List<MentionOccurrence> mentions;

  const CreateCommerceReferenceCommentDto({
    required this.resourceReference,
    this.body,
    this.media,
    this.mentions = const [],
  });

  Map<String, dynamic> toJson() => {
    'resource_reference': resourceReference.toJson(),
    if (body != null) 'body': body,
    if (media != null && media!.isNotEmpty)
      'media': media!.map((m) => m.toJson()).toList(),
    if (mentions.isNotEmpty)
      'mentions': mentions.map((m) => m.toJson()).toList(),
  };
}

class CommentCreateMediaDto {
  final String storageKey;
  final String mediaUrl;
  final String mediaType; // image/video
  final int position;
  final int? byteSize;
  final String? blurhash;

  const CommentCreateMediaDto({
    required this.storageKey,
    required this.mediaUrl,
    required this.mediaType,
    required this.position,
    this.byteSize,
    this.blurhash,
  });

  Map<String, dynamic> toJson() => {
    'storage_key': storageKey,
    'media_url': mediaUrl,
    'media_type': mediaType,
    'position': position,
    if (byteSize != null) 'byte_size': byteSize,
    if (blurhash != null) 'blurhash': blurhash,
  };
}

/// Request DTO to create a normal comment.
///
/// The target is the route path (`POST /posts/{id}/comments`); it is NOT part
/// of the payload. CANONICAL COMMENT CAPABILITIES V1:
/// - text: YES (body field) — optional when media present
/// - foto+video: YES via media (max 5: 4 image +1 video)
/// - commerce reference: use specialized CreateCommerceReferenceCommentDto
class CreateCommentDto {
  final String content;
  final String? parentId;
  final List<CommentCreateMediaDto>? media;
  final List<MentionOccurrence> mentions;

  const CreateCommentDto({
    required this.content,
    this.parentId,
    this.media,
    this.mentions = const [],
  });

  Map<String, dynamic> toJson() => {
    'body': content,
    if (parentId != null) 'parent_id': parentId,
    if (media != null && media!.isNotEmpty)
      'media': media!.map((m) => m.toJson()).toList(),
    if (mentions.isNotEmpty)
      'mentions': mentions.map((m) => m.toJson()).toList(),
  };
}

/// Request DTO to edit a comment.
///
/// The backend distinguishes an absent `mentions` field (relation untouched)
/// from an explicit array (atomic replacement). The edit composer always owns
/// the full occurrence set, so `mentions` is ALWAYS serialized — including an
/// empty array when every mention was removed.
class UpdateCommentDto {
  final String body;
  final List<MentionOccurrence> mentions;

  const UpdateCommentDto({required this.body, this.mentions = const []});

  Map<String, dynamic> toJson() => {
    'body': body,
    'mentions': mentions.map((m) => m.toJson()).toList(),
  };
}

/// Response DTO for paginated comments list
class ListCommentsDto {
  final List<CommentDto> comments;
  final int limit;
  final String? nextCursor;

  const ListCommentsDto({
    required this.comments,
    required this.limit,
    this.nextCursor,
  });

  factory ListCommentsDto.fromJson(Map<String, dynamic> json) {
    return ListCommentsDto(
      comments:
          (json['comments'] as List<dynamic>?)
              ?.map((e) => CommentDto.fromJson(e as Map<String, dynamic>))
              .toList() ??
          [],
      limit: json['limit'] as int? ?? 20,
      nextCursor: json['next_cursor'] as String?,
    );
  }
}

/// Response DTO for toggle like action.
class ToggleLikeDto {
  final bool liked;

  const ToggleLikeDto({required this.liked});

  factory ToggleLikeDto.fromJson(Map<String, dynamic> json) {
    return ToggleLikeDto(liked: json['liked'] as bool);
  }
}
