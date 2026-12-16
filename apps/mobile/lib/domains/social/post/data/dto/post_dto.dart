// Post DTOs
// Data Transfer Objects untuk API communication
//
// CONTRACT ALIGNMENT V1:
// - Status follows canonical contract: active, deleted
// - FIELD ALIGNMENT: Backend uses "caption" field, frontend maps via @JsonKey
// - FRONTEND-ONLY FIELDS REMOVED: shippingCity, shippingProvince

import 'package:json_annotation/json_annotation.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/utils/public_kyc_wire.dart';

part 'post_dto.g.dart';

// ============================================================================
// Request DTOs
// ============================================================================

/// Create-post media request item.
@JsonSerializable()
class CreatePostMediaRequestDto {
  final String url;
  final String type;
  final String? blurhash;

  const CreatePostMediaRequestDto({
    required this.url,
    required this.type,
    this.blurhash,
  });

  factory CreatePostMediaRequestDto.fromJson(Map<String, dynamic> json) =>
      _$CreatePostMediaRequestDtoFromJson(json);

  Map<String, dynamic> toJson() => _$CreatePostMediaRequestDtoToJson(this);
}

/// Create post request
@JsonSerializable()
class CreatePostDto {
  @JsonKey(name: 'caption')
  final String post;
  final String? visibility; // public | followers_only | private
  final List<CreatePostMediaRequestDto>? media;
  final List<String>? tags;
  @JsonKey(name: 'mentions')
  final List<MentionOccurrence>? mentions;
  @JsonKey(name: 'tagged_user_ids')
  final List<String>? taggedUserIds;
  final PostLocationDto? location;

  const CreatePostDto({
    required this.post,
    this.visibility,
    this.media,
    this.tags,
    this.mentions,
    this.taggedUserIds,
    this.location,
  });

  factory CreatePostDto.fromJson(Map<String, dynamic> json) {
    _validateVisibilityWire(json['visibility']);
    return _$CreatePostDtoFromJson(json);
  }
  Map<String, dynamic> toJson() => _$CreatePostDtoToJson(this);
}

/// Update post request
@JsonSerializable()
class UpdatePostDto {
  @JsonKey(name: 'caption')
  final String? post;
  final String? visibility;

  const UpdatePostDto({this.post, this.visibility});

  factory UpdatePostDto.fromJson(Map<String, dynamic> json) {
    _validateVisibilityWire(json['visibility']);
    return _$UpdatePostDtoFromJson(json);
  }
  Map<String, dynamic> toJson() => _$UpdatePostDtoToJson(this);
}

// ============================================================================
// Response DTOs
// ============================================================================

/// One independent Tag People row in the Post wire projection.
@JsonSerializable()
class TaggedUserDto {
  @JsonKey(name: 'user_id')
  final String userId;
  final String username;
  @JsonKey(name: 'avatar_url')
  final String? avatarUrl;
  final int position;
  final String? lifecycle;

  const TaggedUserDto({
    required this.userId,
    required this.username,
    this.avatarUrl,
    required this.position,
    this.lifecycle,
  });

  factory TaggedUserDto.fromJson(Map<String, dynamic> json) =>
      _$TaggedUserDtoFromJson(json);

  Map<String, dynamic> toJson() => _$TaggedUserDtoToJson(this);
}

/// Post response from API
///
/// CONTRACT: status field uses canonical values (active, deleted)
/// SHARE CONTRACT V1: Includes originalAuthorId and canonical resourceProjection for reposts
/// FIELD ALIGNMENT: Backend uses snake_case JSON keys; mapped via @JsonKey.
/// C7C: engagement always non-null (backend emits; mobile defaults to zero).
/// AUTHOR CONTRACT: Author identity (username, avatar_url, lifecycle) lives
/// exclusively inside card.author. The flat top-level author_username /
/// author_avatar fields are populated from card.author by the hand-written
/// fromJson factory.
@JsonSerializable()
class PostDto {
  final String id;
  @JsonKey(name: 'caption')
  final String post;
  @JsonKey(name: 'author_id')
  final String authorId;
  @JsonKey(name: 'author_username')
  final String? authorUsername;
  @JsonKey(name: 'author_avatar')
  final String? authorAvatar;
  @JsonKey(name: 'author_city')
  final String? authorCity;
  @JsonKey(name: 'author_province')
  final String? authorProvince;
  final String status; // "active" | "deleted" (canonical)
  // D1 — canonical governance lifecycle ({active, unavailable, removed}).
  // Separate from raw `status` — never coerce one into the other. Tolerant
  // of null / missing / unknown at the UI boundary via
  // ContentLifecycleParse.fromWire. Backend currently emits this same
  // coarsened vocabulary in the `status` field too, but lifecycle is the
  // canonical convergence field aligned with feed / search.
  final String? lifecycle;

  /// E6 — Embedded author lifecycle (canonical publiccard.UserCard.Lifecycle).
  ///
  /// Sourced at parse time from the wire's nested `card.author.lifecycle`
  /// slot, populated by post_handler.go via
  /// publiccard.NewWithLifecycle through the lifecycle-aware author hydrator
  /// (E6). Tolerant: null / missing / unknown → [ContentLifecycle.active] at
  /// the mapper layer via [ContentLifecycleParse.fromWire].
  ///
  /// Not round-tripped through json_serializable; the hand-written factory
  /// below extracts it via [_readPostAuthorLifecycle]. Mirrors the E2.1
  /// FeedItemDto pattern so generated parsers don't need regeneration.
  @JsonKey(includeFromJson: false, includeToJson: false)
  final String? authorLifecycle;

  /// Canonical PUBLIC KYC boolean from `card.author.is_kyc_verified`.
  /// Parsed by the hand-written factory; never from a legacy flag.
  @JsonKey(includeFromJson: false, includeToJson: false)
  final bool authorIsKycVerified;

  final String visibility;

  final List<MediaDto> media;
  @JsonKey(defaultValue: <String>[])
  final List<String> tags;
  final PostLocationDto? location;
  // C7C: engagement always present from backend (EngagementResponse).
  // Defensive null-safe: defaults to zero counts if backend ever omits.
  final PostEngagementDto? engagement;

  @JsonKey(name: 'created_at')
  final DateTime createdAt;
  @JsonKey(name: 'updated_at')
  final DateTime updatedAt;

  // User-specific flags
  @JsonKey(name: 'is_liked')
  final bool? isLiked;

  // Canonical Post Mention occurrences. Source: backend `mentions` array.
  // Every occurrence is preserved, including repeated mentions of one user.
  @JsonKey(name: 'mentions')
  final List<MentionOccurrence> mentions;

  // Independent Tag People relation — never sourced from Mention.
  @JsonKey(name: 'tagged_users')
  final List<TaggedUserDto> taggedUsers;
  @JsonKey(name: 'tagged_user_count')
  final int taggedUserCount;

  // SHARE CONTRACT V1: Repost attribution fields
  @JsonKey(name: 'original_author_id')
  final String? originalAuthorId;
  @JsonKey(includeFromJson: false, includeToJson: false)
  final ResourceProjection? resourceProjection;

  const PostDto({
    required this.id,
    required this.post,
    required this.authorId,
    this.authorUsername,
    this.authorAvatar,
    this.authorCity,
    this.authorProvince,
    required this.status,
    this.lifecycle,
    this.authorLifecycle,
    this.authorIsKycVerified = false,
    required this.visibility,
    required this.media,
    required this.tags,
    this.mentions = const [],
    this.taggedUsers = const [],
    this.taggedUserCount = 0,
    this.location,
    this.engagement,
    required this.createdAt,
    required this.updatedAt,
    this.isLiked,
    this.originalAuthorId,
    this.resourceProjection,
  });

  /// Hand-written factory. The generated parser handles scalar fields;
  /// this wrapper layers on author identity and lifecycle extracted from
  /// the canonical nested `card.author` wire shape.
  ///
  /// AUTHOR CONTRACT: The backend PostResponse does NOT emit flat
  /// `author_username` / `author_avatar` at the top level. These live
  /// exclusively inside `card.author`. The generated parser reads them
  /// as null from the flat wire; this factory overrides them with the
  /// canonical card.author values.
  factory PostDto.fromJson(Map<String, dynamic> json) {
    _validateVisibilityWire(json['visibility']);
    final base = _$PostDtoFromJson(json);

    // Extract canonical author identity from card.author.
    final cardAuthor = _readCardAuthor(json);
    final authorUsername = cardAuthor != null
        ? cardAuthor['username'] as String?
        : base.authorUsername;
    final authorAvatar = cardAuthor != null
        ? cardAuthor['avatar_url'] as String?
        : base.authorAvatar;
    final authorLifecycle = _readPostAuthorLifecycle(json);

    return PostDto(
      id: base.id,
      post: base.post,
      authorId: base.authorId,
      authorUsername: authorUsername,
      authorAvatar: authorAvatar,
      authorCity: base.authorCity,
      authorProvince: base.authorProvince,
      status: base.status,
      lifecycle: base.lifecycle,
      authorLifecycle: authorLifecycle,
      authorIsKycVerified: publicKycVerifiedFromUserCard(cardAuthor),
      visibility: base.visibility,
      media: base.media,
      tags: base.tags,
      mentions: base.mentions,
      taggedUsers: base.taggedUsers,
      taggedUserCount: base.taggedUserCount,
      location: base.location,
      engagement: base.engagement,
      createdAt: base.createdAt,
      updatedAt: base.updatedAt,
      isLiked: base.isLiked,
      originalAuthorId: base.originalAuthorId,
      resourceProjection: _readPostResourceProjection(json),
    );
  }
  Map<String, dynamic> toJson() => _$PostDtoToJson(this);
}

/// Extract the canonical `card.author` map from the post wire.
///
/// The backend PostResponse nests author identity (username, avatar_url,
/// lifecycle) inside `card.author` — NOT at the top level. This helper
/// returns the author map or null when the card/author path is absent.
Map<String, dynamic>? _readCardAuthor(Map<String, dynamic> json) {
  final card = json['card'];
  if (card is Map<String, dynamic>) {
    final cardAuthor = card['author'];
    if (cardAuthor is Map<String, dynamic>) return cardAuthor;
  }
  return null;
}

/// E6 — Extract the embedded author lifecycle string from the post
/// detail / create / update / repost wire.
///
/// Backend hydration topology (post_handler.go via
/// buildPostAuthorCardWithLifecycle):
///   - publiccard.NewWithLifecycle populates the lifecycle slot inside
///     the `card.author` object of every /posts/* success response.
///
/// Returns null when the path is absent / empty / not a string. The mapper
/// converts null into [ContentLifecycle.active] via the canonical
/// [ContentLifecycleParse.fromWire] helper.
String? _readPostAuthorLifecycle(Map<String, dynamic> json) {
  final cardAuthor = _readCardAuthor(json);
  if (cardAuthor != null) {
    final lc = cardAuthor['lifecycle'];
    if (lc is String && lc.isNotEmpty) return lc;
  }
  // Some post surfaces may also surface the lifecycle at the top-level
  // `author.lifecycle` slot (parity with /feed). Honour it as a fallback so
  // the parser stays surface-agnostic.
  final author = json['author'];
  if (author is Map<String, dynamic>) {
    final lc = author['lifecycle'];
    if (lc is String && lc.isNotEmpty) return lc;
  }
  return null;
}

ResourceProjection? _readPostResourceProjection(Map<String, dynamic> json) {
  final raw = json['resource_projection'];
  if (raw is! Map<String, dynamic>) return null;
  try {
    return ResourceProjection.fromJson(raw);
  } on FormatException {
    // Malformed projection is dropped (the envelope is display decoration);
    // the canonical wire shape is pinned by the projection ratchet test.
    return null;
  }
}

void _validateVisibilityWire(Object? raw) {
  if (raw == null) {
    return;
  }
  if (raw is! String) {
    throw const FormatException('invalid visibility wire type');
  }
  switch (raw) {
    case 'public':
    case 'followers_only':
    case 'private':
      return;
    default:
      throw FormatException('Invalid visibility: $raw');
  }
}

/// Cursor-paginated response envelope for GET /users/:id/posts (C3A backend).
///
/// Hand-written (not auto-generated) because the per-item authorLifecycle
/// extraction in [PostDto.fromJson] relies on a hand-written factory and
/// must stay consistent across all post-forSale surfaces.
class UserPostPageDto {
  final List<PostDto> data;
  final String? nextCursor;
  final bool hasMore;

  const UserPostPageDto({
    required this.data,
    required this.nextCursor,
    required this.hasMore,
  });

  factory UserPostPageDto.fromJson(Map<String, dynamic> json) {
    final rawList = json['data'];
    final items = rawList is List
        ? rawList
              .whereType<Map<String, dynamic>>()
              .map(PostDto.fromJson)
              .toList()
        : <PostDto>[];
    return UserPostPageDto(
      data: items,
      nextCursor: json['next_cursor'] as String?,
      hasMore: json['has_more'] as bool? ?? false,
    );
  }
}

// PostSearchResultDto removed: post-domain search is served by the
// unified Search feature (features/search).

// ============================================================================
// Value Object DTOs
// ============================================================================

/// Media DTO
@JsonSerializable()
class MediaDto {
  final String url;
  final String type; // "image" | "video"

  /// Backend list thumbnail: the Lambda `medium` image variant or the derived
  /// video poster frame. The wire key is snake_case — the renderer depends on
  /// this being an image-renderable URL, never the original video file.
  @JsonKey(name: 'thumbnail_url')
  final String? thumbnailUrl;
  final String? blurhash;
  final String? status;
  final int? width;
  final int? height;
  final int? duration; // for videos, in seconds

  const MediaDto({
    required this.url,
    required this.type,
    this.thumbnailUrl,
    this.blurhash,
    this.status,
    this.width,
    this.height,
    this.duration,
  });

  factory MediaDto.fromJson(Map<String, dynamic> json) => MediaDto(
    url: json['url'] as String? ?? '',
    type: json['type'] as String? ?? 'image',
    thumbnailUrl: json['thumbnail_url'] as String?,
    blurhash: json['blurhash'] as String?,
    width: (json['width'] as num?)?.toInt(),
    height: (json['height'] as num?)?.toInt(),
    duration: (json['duration'] as num?)?.toInt(),
    status: json['status'] as String?,
  );
  Map<String, dynamic> toJson() => {
    'url': url,
    'type': type,
    if (thumbnailUrl != null) 'thumbnail_url': thumbnailUrl,
    if (blurhash != null) 'blurhash': blurhash,
    if (width != null) 'width': width,
    if (height != null) 'height': height,
    if (duration != null) 'duration': duration,
    if (status != null) 'status': status,
  };
}

/// Post location DTO — the post's OWN place.
///
/// `label` is the place name the author typed/picked (never the author's
/// profile address). `latitude`/`longitude` are the OPTIONAL pin and are only
/// present when the author attached one.
@JsonSerializable()
class PostLocationDto {
  final String? label;
  final double? latitude;
  final double? longitude;

  const PostLocationDto({this.label, this.latitude, this.longitude});

  factory PostLocationDto.fromJson(Map<String, dynamic> json) =>
      _$PostLocationDtoFromJson(json);
  Map<String, dynamic> toJson() {
    final json = _$PostLocationDtoToJson(this);
    // A pin is a pair: never serialize a lone latitude/longitude.
    if (latitude == null || longitude == null) {
      json.remove('latitude');
      json.remove('longitude');
    }
    return json;
  }
}

class PostPageDto {
  final List<PostDto> data;
  final String? nextCursor;
  final bool hasMore;
  const PostPageDto({
    required this.data,
    this.nextCursor,
    required this.hasMore,
  });
  factory PostPageDto.fromJson(Map<String, dynamic> json) => PostPageDto(
    data: (json['data'] as List<dynamic>? ?? [])
        .map((e) => PostDto.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
    hasMore: json['has_more'] as bool? ?? false,
  );
}

/// One owner-deleted Post returned by GET /me/posts/trash.
///
/// The item body reuses the canonical Post wire shape. `deleted_at` and
/// `expires_at` are retention facts derived by the backend from the deletion
/// timestamp (the 30-day deadline is not stored).
class TrashPostDto {
  final PostDto post;
  final DateTime? deletedAt;
  final DateTime? expiresAt;

  const TrashPostDto({required this.post, this.deletedAt, this.expiresAt});

  factory TrashPostDto.fromJson(Map<String, dynamic> json) {
    return TrashPostDto(
      post: PostDto.fromJson(json),
      deletedAt: _parseOptionalDate(json['deleted_at']),
      expiresAt: _parseOptionalDate(json['expires_at']),
    );
  }

  static DateTime? _parseOptionalDate(Object? raw) {
    if (raw is! String || raw.isEmpty) return null;
    return DateTime.tryParse(raw);
  }
}

/// Cursor-paginated Trash envelope.
class TrashPostPageDto {
  final List<TrashPostDto> data;
  final String? nextCursor;
  final bool hasMore;

  const TrashPostPageDto({
    required this.data,
    required this.nextCursor,
    required this.hasMore,
  });

  factory TrashPostPageDto.fromJson(Map<String, dynamic> json) {
    final rawList = json['data'];
    final items = rawList is List
        ? rawList
              .whereType<Map<String, dynamic>>()
              .map(TrashPostDto.fromJson)
              .toList()
        : <TrashPostDto>[];
    return TrashPostPageDto(
      data: items,
      nextCursor: json['next_cursor'] as String?,
      hasMore: json['has_more'] as bool? ?? false,
    );
  }
}

/// Post engagement DTO
///
/// Canonical fields: likeCount, commentCount (live from backend).
/// viewCount, shareCount, saveCount, reportCount removed — backend does not
/// provide authoritative values for these fields on post.
@JsonSerializable()
class PostEngagementDto {
  final int likeCount;
  final int commentCount;

  const PostEngagementDto({this.likeCount = 0, this.commentCount = 0});

  factory PostEngagementDto.fromJson(Map<String, dynamic> json) =>
      _$PostEngagementDtoFromJson(json);
  Map<String, dynamic> toJson() => _$PostEngagementDtoToJson(this);
}
