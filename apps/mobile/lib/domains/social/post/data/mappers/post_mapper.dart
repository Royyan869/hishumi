// Post Mapper
// Konversi antara DTO (Data Layer) dan Entity (Domain Layer)

import 'package:hishumi/domains/social/post/data/dto/post_dto.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/entities/map_location.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/domain/media_status.dart';

/// Mapper untuk Post Domain Contract Alignment V1
///
/// CONTRACT ALIGNMENT:
/// - Status mapping aligned with backend canonical status (active, deleted)
/// - Author identity (username, avatar) sourced from card.author by the DTO
///   hand-written fromJson factory; the mapper reads the already-extracted values.
class PostMapper {
  // ==========================================================================
  // DTO → Entity (Response to Domain)
  // ==========================================================================

  /// Map PostDto to Post entity
  ///
  /// CONTRACT: Backend returns canonical status (active, deleted)
  /// SHARE CONTRACT V1: Maps originalAuthorId and resourceProjection for reposts
  static Post toEntity(PostDto dto) {
    return Post(
      id: dto.id,
      post: dto.post,
      authorId: dto.authorId,
      authorUsername: dto.authorUsername,
      authorAvatarUrl: dto.authorAvatar,
      authorCity: dto.authorCity,
      authorProvince: dto.authorProvince,
      status: _mapPostStatus(dto.status),
      // D1 — canonical governance lifecycle. Backend emits this as
      // a separate top-level field. Null / missing / unknown → unavailable
      // (fail-closed, per ContentLifecycleParse.fromWire).
      lifecycle: ContentLifecycleParse.fromWire(dto.lifecycle),
      // E6 — author identity lifecycle from `card.author.lifecycle`.
      // Null / missing / unknown → unavailable (fail-closed).
      authorLifecycle: ContentLifecycleParse.fromWire(dto.authorLifecycle),
      authorIsKycVerified: dto.authorIsKycVerified,
      media: dto.media.map(_mapMediaEntity).toList(),
      tags: dto.tags,
      mentions: dto.mentions,
      taggedUsers: dto.taggedUsers
          .map(
            (tagged) => TaggedUser(
              userId: tagged.userId,
              username: tagged.username,
              avatarUrl: tagged.avatarUrl,
              position: tagged.position,
              lifecycle: ContentLifecycleParse.fromWire(tagged.lifecycle),
            ),
          )
          .toList(),
      taggedUserCount: dto.taggedUserCount,
      settings: PostSettings(visibility: _mapVisibility(dto.visibility)),
      // C7C: engagement nullable from DTO — canonical fields only.
      engagement: PostEngagement(
        likeCount: dto.engagement?.likeCount ?? 0,
        commentCount: dto.engagement?.commentCount ?? 0,
      ),
      isLiked: dto.isLiked ?? false,
      location: dto.location != null
          ? PostLocationInfo(
              label: dto.location!.label,
              mapLocation:
                  (dto.location!.latitude != null &&
                      dto.location!.longitude != null)
                  ? MapLocation(
                      label: dto.location!.label ?? '',
                      latitude: dto.location!.latitude!,
                      longitude: dto.location!.longitude!,
                    )
                  : null,
            )
          : null,
      createdAt: dto.createdAt,
      updatedAt: dto.updatedAt,
      // SHARE CONTRACT V1: Map share fields
      originalAuthorId: dto.originalAuthorId,
      resourceProjection: dto.resourceProjection,
    );
  }

  /// Map `List<PostDto>` to `List<Post>`
  static List<Post> toEntityList(List<PostDto> dtos) {
    return dtos.map(toEntity).toList();
  }

  // ==========================================================================
  // Entity → DTO (Domain to Request)
  // ==========================================================================

  /// Map Post entity to CreatePostDto
  static CreatePostDto toCreateDto(
    Post entity, {
    List<MentionOccurrence> mentions = const [],
    List<String> taggedUserIds = const [],
  }) {
    return CreatePostDto(
      post: entity.post,
      visibility: _mapVisibilityToString(entity.settings.visibility),
      media: entity.media.isNotEmpty
          ? entity.media.map(_mapMediaToDto).toList()
          : null,
      tags: entity.tags.isNotEmpty ? entity.tags : null,
      mentions: mentions.isNotEmpty ? mentions : null,
      taggedUserIds: taggedUserIds,
      location: entity.location != null
          ? PostLocationDto(
              label: entity.location!.label,
              latitude: entity.location!.validMapLocation?.latitude,
              longitude: entity.location!.validMapLocation?.longitude,
            )
          : null,
    );
  }

  /// Map Post entity to UpdatePostDto
  static UpdatePostDto toUpdateDto(Post entity) {
    return UpdatePostDto(
      post: entity.post,
      visibility: _mapVisibilityToString(entity.settings.visibility),
    );
  }

  // ==========================================================================
  // Enum Mappers - Canonical Contract
  // ==========================================================================

  /// Map backend status string to PostStatus enum
  ///
  /// Tolerant of both raw and public-lifecycle vocabulary from the backend:
  /// - "active"               -> PostStatus.active
  /// - "deleted"              -> PostStatus.deleted (raw)
  /// - "removed"              -> PostStatus.deleted (coarsened)
  /// - anything else          -> PostStatus.active (safe default; matches
  ///                              the tolerant-parse contract used by
  ///                              ContentLifecycleParse.fromWire on the
  ///                              governance lifecycle field above).
  static PostStatus _mapPostStatus(String status) {
    switch (status.toLowerCase()) {
      case 'active':
        return PostStatus.active;
      case 'deleted':
      case 'removed':
        return PostStatus.deleted;
      default:
        return PostStatus.active;
    }
  }

  static PostVisibility _mapVisibility(String visibility) {
    switch (visibility) {
      case 'public':
        return PostVisibility.public;
      case 'followers_only':
        return PostVisibility.followersOnly;
      case 'private':
        return PostVisibility.private;
      default:
        throw FormatException('Invalid visibility: $visibility');
    }
  }

  static String _mapVisibilityToString(PostVisibility visibility) {
    switch (visibility) {
      case PostVisibility.public:
        return 'public';
      case PostVisibility.followersOnly:
        return 'followers_only';
      case PostVisibility.private:
        return 'private';
    }
  }

  // ==========================================================================
  // Value Object Mappers
  // ==========================================================================

  static MediaEntity _mapMediaEntity(MediaDto dto) {
    final dimensions = (dto.width != null && dto.height != null)
        ? MediaDimensions(width: dto.width!, height: dto.height!)
        : null;

    final variants = <String, String>{};
    if (dto.thumbnailUrl != null) {
      variants['thumbnail'] = dto.thumbnailUrl!;
    }

    return MediaEntity(
      id: _generateMediaId(dto.url),
      originalUrl: dto.url,
      type: dto.type == 'video' ? MediaType.video : MediaType.image,
      blurhash: dto.blurhash,
      dimensions: dimensions,
      createdAt: DateTime.now(),
      variants: variants,
      status: MediaProcessingStatus.fromWire(dto.status),
    );
  }

  static CreatePostMediaRequestDto _mapMediaToDto(MediaEntity entity) {
    return CreatePostMediaRequestDto(
      url: entity.originalUrl,
      type: entity.type == MediaType.video ? 'video' : 'image',
      blurhash: entity.blurhash,
    );
  }

  static String _generateMediaId(String url) {
    final uri = Uri.parse(url);
    final pathSegments = uri.pathSegments;
    return pathSegments.isNotEmpty
        ? pathSegments.last.split('.').first
        : url.hashCode.toString();
  }

  // ==========================================================================
  // Search & Feed Result Mappers
  // ==========================================================================

  // toSearchResult removed: post-domain search is served by the unified
  // Search feature (features/search).

  // toFeedResult removed (BATCH C2): Post domain no longer provides feed mapping.
  // For social timeline, use Home/Feed domain's FeedItem and FeedMapper instead.
}
