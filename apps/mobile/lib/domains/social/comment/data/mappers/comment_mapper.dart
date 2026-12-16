import 'package:hishumi/domains/social/comment/data/dto/comment_dto.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/domain/media_status.dart';

/// Mapper for Comment DTO <-> Entity conversions.
///
/// Maps between API DTO and domain entity.
/// Commerce reference uses ShareReference and is NOT a binding offer.
/// Author info is embedded in the response for proper UI rendering.
/// Reply max depth = 1 (parent_id for replies).
class CommentMapper {
  /// Convert API DTO to Domain Entity
  static Comment toEntity(CommentDto dto) {
    return Comment(
      id: dto.id,
      authorId: dto.authorId,
      postId: dto.postId,
      authorUsername: dto.authorUsername,
      authorAvatarUrl: dto.authorAvatarUrl,
      body: dto.body,
      type: dto.type,
      reference:
          dto.reference, // Direct assignment - ShareReference is the same shape
      resourceProjection: dto.resourceProjection,
      media: dto.media
          .map(
            (item) => CommentMedia(
              id: item.id,
              mediaUrl: item.mediaUrl,
              mediaType: item.mediaType,
              position: item.position,
              thumbnailUrl: item.thumbnailUrl,
              blurhash: item.blurhash,
              status: MediaProcessingStatus.fromWire(item.status),
            ),
          )
          .toList(),
      parentId: dto.parentId,
      mentions: dto.mentions,
      createdAt: dto.createdAt,
      updatedAt: dto.updatedAt,
      deletedAt: dto.deletedAt,
      editedAt: dto.editedAt,
      // E3.1 — Tolerant parse of the comment-author lifecycle. Null /
      // unknown / missing all fall back to ContentLifecycle.active, so
      // legacy backends (where authorLifecycle is always null) continue
      // to render exactly as today.
      authorLifecycle: ContentLifecycleParse.fromWire(dto.authorLifecycle),
      authorIsKycVerified: dto.authorIsKycVerified,
      // Embedded engagement passes through verbatim: null (envelope absent)
      // stays null, and 0 stays 0 — the mapper never coerces missing to zero.
      engagement: dto.engagement == null
          ? null
          : CommentEngagement(
              likeCount: dto.engagement!.likeCount,
              replyCount: dto.engagement!.replyCount,
              isLiked: dto.engagement!.isLiked,
            ),
    );
  }

  /// Convert list of API DTOs to Domain Entities
  static List<Comment> toEntityList(List<CommentDto> dtos) {
    return dtos.map((dto) => toEntity(dto)).toList();
  }

  /// Convert Domain Entity to API DTO (for requests that need entity data)
  static CommentDto toDto(Comment entity) {
    return CommentDto(
      id: entity.id,
      postId: entity.postId,
      authorId: entity.authorId,
      authorUsername: entity.authorUsername,
      authorAvatarUrl: entity.authorAvatarUrl,
      body: entity.body,
      type: entity.type,
      reference: entity.reference,
      resourceProjection: entity.resourceProjection,
      parentId: entity.parentId,
      mentions: entity.mentions,
      createdAt: entity.createdAt,
      updatedAt: entity.updatedAt,
      deletedAt: entity.deletedAt,
      editedAt: entity.editedAt,
      engagement: entity.engagement == null
          ? null
          : CommentEngagementDto(
              likeCount: entity.engagement!.likeCount,
              replyCount: entity.engagement!.replyCount,
              isLiked: entity.engagement!.isLiked,
            ),
    );
  }
}
