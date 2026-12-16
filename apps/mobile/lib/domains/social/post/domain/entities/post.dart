// Post Domain Entities
// Pure Dart entities - bebas dari Firebase, Flutter, HTTP
//
// ============================================================================
// CONTENT DOMAIN CONTRACT
// ============================================================================
//
// CONTENT = SOCIAL PUBLISHING OBJECT, NOT COMMERCE OBJECT
// - Social post sharing (stories, showcase, tips)
// - Post does NOT authorize order/payment/finance/commerce operations
//
// RESOURCE PROJECTION TRUTH:
// - Repost creates NEW Post with canonical resourceProjection (not a copy)
// - resourceProjection contains the canonical reference (resourceType + resourceId)
// - Projection payload is cached for UI only and may be stale
//
// MEDIA INTEGRATION:
// - MediaEntity is canonical media representation
// - Feed projection uses simplified media for performance
// - Always resolve canonical Post for complete media data
// ============================================================================

import 'package:equatable/equatable.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/entities/map_location.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

/// Status post - Canonical status aligned with backend
///
/// State Transition Rules:
///   - active     -> deleted
///   - deleted    -> (terminal, no transitions allowed)
///
/// Key Invariants:
///   - Once deleted, post cannot transition back
enum PostStatus {
  /// Post is published and visible (initial state for all post)
  active,

  /// Post is soft-deleted (terminal state)
  deleted;

  // displayName and description removed -- user-facing status badges are not
  // part of the Post business model. Internal status is for lifecycle
  // governance only, not presentation.

  /// Check if post is in active state (published and visible)
  bool get isActive => this == PostStatus.active;

  /// Check if post is deleted (terminal state)
  bool get isDeleted => this == PostStatus.deleted;

  /// Check if this is a terminal state (no further transitions allowed)
  bool get isTerminal => this == PostStatus.deleted;

  /// Parse a backend API string to PostStatus.
  ///
  /// Returns null for unknown/null input (fail-closed).
  ///
  /// FIX-3 -- eliminates raw magic-string comparisons at call sites.
  static PostStatus? fromApiString(String? value) {
    switch (value) {
      case 'active':
        return PostStatus.active;
      case 'deleted':
        return PostStatus.deleted;
      default:
        return null; // unknown / null -> fail-closed
    }
  }
}

// PostLinkedItemType REMOVED (HARD CLEANUP BATCH):
// Post domain now uses the canonical ResourceProjection for all cross-domain references.
// ShareTargetType.forSale and ShareTargetType.auction should be used instead.

/// Enum untuk visibility post
enum PostVisibility { public, followersOnly, private }

/// Canonical wire vocabulary for [PostVisibility].
///
/// The share surface carries this value as the original Post visibility so the
/// Public-only repost rule has exactly one source of truth — the same wire
/// value used by `FeedItem.visibility` and the Post projection.
extension PostVisibilityWire on PostVisibility {
  String get wireValue => switch (this) {
    PostVisibility.public => 'public',
    PostVisibility.followersOnly => 'followers_only',
    PostVisibility.private => 'private',
  };
}

/// Enum untuk tipe media
enum MediaType { image, video }

// ============================================================================
// Value Objects
// ============================================================================

/// Value object untuk engagement metrics
///
/// Canonical fields: likeCount, commentCount (live from backend).
/// viewCount, shareCount, saveCount, reportCount removed -- backend does not
/// provide them for post; they were always hardcoded to 0.
class PostEngagement extends Equatable {
  final int likeCount;
  final int commentCount;

  const PostEngagement({this.likeCount = 0, this.commentCount = 0});

  @override
  List<Object> get props => [likeCount, commentCount];

  PostEngagement copyWith({int? likeCount, int? commentCount}) {
    return PostEngagement(
      likeCount: likeCount ?? this.likeCount,
      commentCount: commentCount ?? this.commentCount,
    );
  }
}

/// Value object untuk settings post
///
/// Comments are always supported by Post -- there is no allowComments
/// business switch.
class PostSettings extends Equatable {
  final PostVisibility visibility;

  const PostSettings({this.visibility = PostVisibility.public});

  @override
  List<Object> get props => [visibility];

  PostSettings copyWith({PostVisibility? visibility}) {
    return PostSettings(visibility: visibility ?? this.visibility);
  }
}

/// Value object untuk lokasi post.
///
/// A post location is the PLACE the author wants to name — its own concept, not
/// the author's profile address. The label is the display authority (e.g.
/// "Agung Koi"). [mapLocation] is an OPTIONAL pin the author attached so the
/// place can be opened in the viewer; it is never required, and it never
/// replaces the label.
class PostLocationInfo extends Equatable {
  final String? label;

  /// The optional explicitly-attached map pin (post-owned). Null when the
  /// author named a place without sharing a map location.
  final MapLocation? mapLocation;

  const PostLocationInfo({this.label, this.mapLocation});

  /// Display location, or null when the post carries no place. The
  /// presentation layer owns the localized fallback.
  String? get displayLocation {
    final normalized = label?.trim();
    if (normalized == null || normalized.isEmpty) return null;
    return normalized;
  }

  /// The pin, only when it is well-formed. Never a substitute for the label.
  MapLocation? get validMapLocation =>
      mapLocation != null && mapLocation!.isValid ? mapLocation : null;

  @override
  List<Object?> get props => [label, mapLocation];

  PostLocationInfo copyWith({String? label, MapLocation? mapLocation}) {
    return PostLocationInfo(
      label: label ?? this.label,
      mapLocation: mapLocation ?? this.mapLocation,
    );
  }
}

// PostLinkedItem REMOVED (HARD CLEANUP BATCH):
// Post domain now uses the canonical ResourceProjection for all cross-domain references.
//
// MIGRATION:
// - resourceProjection.forSale / resourceProjection.auction
// - originalAuthorId preserves repost attribution
// - PostLinkedItem.description -> REMOVED (was UI-only price display, not business logic)

/// Independent Tag People projection. Tag People is never Mention.
class TaggedUser extends Equatable {
  final String userId;
  final String username;
  final String? avatarUrl;
  final int position;
  final ContentLifecycle lifecycle;

  const TaggedUser({
    required this.userId,
    required this.username,
    this.avatarUrl,
    required this.position,
    this.lifecycle = ContentLifecycle.active,
  });

  bool get isNavigable => !lifecycle.isDegraded;

  @override
  List<Object?> get props => [userId, username, avatarUrl, position, lifecycle];
}

/// PostModerationInfo removed -- no backend authority, never rendered.

/// Value object untuk media
class MediaEntity extends Equatable {
  final String id;
  final String originalUrl;
  final MediaType type;
  final String? blurhash;
  final MediaDimensions? dimensions;
  final int? position;
  final int? duration;
  final DateTime createdAt;
  final Map<String, String> variants; // key: size/type, value: url

  /// Display-derivative lifecycle shared by every surface. The backend emits
  /// `status`; a legacy payload without it reads as `processing` (images still
  /// render their original, videos render the play mat).
  final MediaProcessingStatus status;

  const MediaEntity({
    required this.id,
    required this.originalUrl,
    required this.type,
    this.blurhash,
    this.dimensions,
    this.position,
    this.duration,
    required this.createdAt,
    this.variants = const {},
    this.status = MediaProcessingStatus.ready,
  });

  /// Image-renderable preview URL, or null when this media has none.
  ///
  /// A video's [originalUrl] is the media file itself — handing it to an image
  /// renderer is a guaranteed decode failure. A video WITHOUT a real thumbnail
  /// variant therefore has NO preview URL (null) instead of silently pointing
  /// at the video; callers render their play/placeholder state instead.
  String? get thumbnailUrl =>
      variants['thumbnail'] ?? (type == MediaType.video ? null : originalUrl);

  /// Poster frame URL (video) -- falls back to the thumbnail.
  String? get posterUrl => variants['poster'] ?? thumbnailUrl;

  @override
  List<Object?> get props => [
    id,
    originalUrl,
    type,
    blurhash,
    dimensions,
    position,
    duration,
    createdAt,
    variants,
    status,
  ];

  MediaEntity copyWith({
    String? id,
    String? originalUrl,
    MediaType? type,
    String? blurhash,
    MediaDimensions? dimensions,
    int? position,
    int? duration,
    DateTime? createdAt,
    Map<String, String>? variants,
    MediaProcessingStatus? status,
  }) {
    return MediaEntity(
      id: id ?? this.id,
      originalUrl: originalUrl ?? this.originalUrl,
      type: type ?? this.type,
      blurhash: blurhash ?? this.blurhash,
      dimensions: dimensions ?? this.dimensions,
      position: position ?? this.position,
      duration: duration ?? this.duration,
      createdAt: createdAt ?? this.createdAt,
      variants: variants ?? this.variants,
      status: status ?? this.status,
    );
  }
}

/// Value object untuk media dimensions
class MediaDimensions extends Equatable {
  final int width;
  final int height;

  const MediaDimensions({required this.width, required this.height});

  /// Get aspect ratio
  double get aspectRatio => width / height;

  /// Check if portrait
  bool get isPortrait => height > width;

  /// Check if landscape
  bool get isLandscape => width > height;

  /// Check if square
  bool get isSquare => width == height;

  @override
  List<Object> get props => [width, height];

  MediaDimensions copyWith({int? width, int? height}) {
    return MediaDimensions(
      width: width ?? this.width,
      height: height ?? this.height,
    );
  }
}

// ============================================================================
// Main Entity
// ============================================================================

/// Entitas post untuk feed dalam platform koi.
///
/// Post adalah konten individual yang dapat berupa cerita,
/// sharing informasi, showcase koleksi.
/// Unified post system.
///
/// CONTRACT: Post adalah social publishing object, BUKAN commerce object.
/// - Post tidak menjadi authority untuk order/payment/finance/commerce
/// - ForSale reference comment adalah seller response, bukan status change
///
/// SHARE CONTRACT V1:
/// - Repost creates new Post with canonical resourceProjection (not a copy)
/// - Original author attribution is preserved via originalAuthorId
/// - resourceProjection contains the canonical reference to original post
class Post extends Equatable {
  final String id;
  final String post;
  final String authorId;
  final String? authorUsername;
  final String? authorAvatarUrl;
  final String? authorCity;
  final String? authorProvince;
  final PostStatus status;

  /// D1 -- canonical governance lifecycle ({active, unavailable, removed}).
  /// Separate from raw `status` -- never coerce one into the other. Defaults
  /// to active when wire is null/missing/unknown via
  /// ContentLifecycleParse.fromWire so legacy payloads keep rendering
  /// today's behavior. Detail screen reads this to render the unavailable
  /// banner / removed tombstone state when the backend evaluator emits a
  /// non-active lifecycle decision.
  final ContentLifecycle lifecycle;

  /// E6 -- canonical author identity lifecycle ({active, unavailable, removed}).
  /// Sourced from the wire's nested `card.author.lifecycle` slot populated
  /// by post_handler.go via publiccard.NewWithLifecycle through the
  /// lifecycle-aware author hydrator (E6).
  ///
  /// Independent from [lifecycle]: an active post by a suspended author
  /// renders with the post body visible but the author identity
  /// redacted. Defaults to active when wire is null/missing/unknown so
  /// legacy payloads keep rendering today's behavior.
  final ContentLifecycle authorLifecycle;

  /// Canonical PUBLIC KYC indicator for the author, sourced from the wire
  /// `card.author.is_kyc_verified` (user_verifications.status == approved).
  /// Never derived from a legacy verification flag.
  final bool authorIsKycVerified;

  /// Rich media entities with metadata.
  /// Provides blurhash for placeholders, dimensions for aspect ratio,
  /// and variants for different sizes.
  final List<MediaEntity> media;

  final List<String> tags;

  /// Canonical Post Mention occurrences. Every occurrence is preserved,
  /// including repeated mentions of the same user. Independent from Tag People.
  final List<MentionOccurrence> mentions;

  /// Independent Tag People relation ordered by selection position.
  final List<TaggedUser> taggedUsers;
  final int taggedUserCount;

  final PostSettings settings; // Visibility, comments, shares settings
  final PostEngagement engagement;

  /// Canonical per-viewer Like state from the Post projection.
  /// Backend owns the relationship; false means the viewer is not identified
  /// as having liked this Post in the current projection.
  final bool isLiked;

  final PostLocationInfo? location;
  final DateTime createdAt;
  final DateTime updatedAt;

  // SHARE CONTRACT V1: Repost attribution fields
  /// Original author ID - set when this post is a repost of another post
  final String? originalAuthorId;

  /// Canonical resource projection for linked post/card rendering.
  final ResourceProjection? resourceProjection;

  const Post({
    required this.id,
    required this.post,
    required this.authorId,
    this.authorUsername,
    this.authorAvatarUrl,
    this.authorCity,
    this.authorProvince,
    required this.status,
    this.lifecycle = ContentLifecycle.active,
    this.authorLifecycle = ContentLifecycle.active,
    this.authorIsKycVerified = false,
    this.media = const [],
    this.tags = const [],
    this.mentions = const [],
    this.taggedUsers = const [],
    this.taggedUserCount = 0,
    this.settings = const PostSettings(),
    required this.engagement,
    this.isLiked = false,
    this.location,
    required this.createdAt,
    required this.updatedAt,
    this.originalAuthorId,
    this.resourceProjection,
  });

  // ============================================================================
  // Business Logic - Canonical Contract
  // ============================================================================

  /// Business logic: Check if post is visible (active and not hidden)
  /// This is the source of truth for post visibility
  bool get isVisible => status.isActive;

  /// Business logic: Check if post has linked products
  /// Note: Post are for social post, NOT selling
  /// Products can be mentioned/linked for reference only
  bool get hasLinkedProducts => resourceProjection != null;

  bool get hasResourceProjection => resourceProjection != null;

  /// Business logic: Check if post can be edited by user
  bool canBeEditedBy(String userId) => authorId == userId && status.isActive;

  /// Business logic: Check if post is active and can receive
  /// commerce resource attachments in comments.
  bool get canReceiveForSaleResponses => status.isActive;

  // ============================================================================
  // SHARE CONTRACT V1: Repost Business Logic
  // ============================================================================

  /// Business logic: Check if this post is a repost of another post
  bool get isRepost => originalAuthorId != null;

  /// Business logic: Get the canonical ID of the original post if this is a repost
  String? get originalPostId {
    return resourceProjection?.resourceId;
  }

  @override
  List<Object?> get props => [
    id,
    post,
    authorId,
    authorUsername,
    authorAvatarUrl,
    authorCity,
    authorProvince,
    status,
    lifecycle,
    authorLifecycle,
    authorIsKycVerified,
    media,
    tags,
    mentions,
    taggedUsers,
    taggedUserCount,
    settings,
    engagement,
    isLiked,
    location,
    originalAuthorId,
    createdAt,
    updatedAt,
  ];

  Post copyWith({
    String? id,
    String? post,
    String? authorId,
    String? authorUsername,
    String? authorAvatarUrl,
    String? authorCity,
    String? authorProvince,
    PostStatus? status,
    ContentLifecycle? lifecycle,
    ContentLifecycle? authorLifecycle,
    bool? authorIsKycVerified,
    List<MediaEntity>? media,
    List<String>? tags,
    List<MentionOccurrence>? mentions,
    List<TaggedUser>? taggedUsers,
    int? taggedUserCount,
    PostSettings? settings,
    PostEngagement? engagement,
    bool? isLiked,
    PostLocationInfo? location,
    DateTime? createdAt,
    DateTime? updatedAt,
    String? originalAuthorId,
    ResourceProjection? resourceProjection,
  }) {
    return Post(
      id: id ?? this.id,
      post: post ?? this.post,
      authorId: authorId ?? this.authorId,
      authorUsername: authorUsername ?? this.authorUsername,
      authorAvatarUrl: authorAvatarUrl ?? this.authorAvatarUrl,
      authorCity: authorCity ?? this.authorCity,
      authorProvince: authorProvince ?? this.authorProvince,
      status: status ?? this.status,
      lifecycle: lifecycle ?? this.lifecycle,
      authorLifecycle: authorLifecycle ?? this.authorLifecycle,
      authorIsKycVerified: authorIsKycVerified ?? this.authorIsKycVerified,
      media: media ?? this.media,
      tags: tags ?? this.tags,
      mentions: mentions ?? this.mentions,
      taggedUsers: taggedUsers ?? this.taggedUsers,
      taggedUserCount: taggedUserCount ?? this.taggedUserCount,
      settings: settings ?? this.settings,
      engagement: engagement ?? this.engagement,
      isLiked: isLiked ?? this.isLiked,
      location: location ?? this.location,
      createdAt: createdAt ?? this.createdAt,
      updatedAt: updatedAt ?? this.updatedAt,
      originalAuthorId: originalAuthorId ?? this.originalAuthorId,
      resourceProjection: resourceProjection ?? this.resourceProjection,
    );
  }
}
