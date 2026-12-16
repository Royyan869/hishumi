import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/mappers/search_commerce_canonical_mapper.dart';
import 'package:hishumi/features/search/search/domain/entities/search_history.dart';
import 'package:hishumi/features/search/search/domain/repositories/search_repository.dart'
    show PostSearchResult, ForSaleSearchResult, UserSearchResult;
import 'package:hishumi/shared/governance/content_lifecycle.dart';

/// Extension to convert PostSearchResultDto to domain entity
///
/// FEDERATED SEARCH CONTRACT REALIGN PACK V1:
/// Aligned with backend search response format
/// Backend provides: id, author_id, caption, media_urls, created_at
extension PostSearchResultDtoX on PostSearchResultDto {
  PostSearchResult toDomain() {
    return PostSearchResult(
      id: id,
      title: _getTitle(),
      description: caption,
      // Raw entity status placeholder. Historically /search/posts only
      // surfaced active content, so this scalar stayed 'active'. After
      // governance enforce promotion the visibility decision lives on
      // `lifecycle` below — DO NOT erase lifecycle into status, and
      // DO NOT branch UX on this `status` field.
      status: 'active',
      lifecycle: ContentLifecycleParse.fromWire(lifecycle),
      thumbnailUrl: _getThumbnailUrl(),
      price: price,
      authorId: authorId,
      authorUsername: authorUsername ?? '',
      authorAvatarUrl: authorAvatarUrl,
      // likesCount / commentsCount are intentionally omitted: /search/posts
      // does not emit engagement counts, and surfacing 0 was rendering as a
      // visible "♥ 0  💬 0" lie on every content row.
      createdAt: createdAt,
      // E9.1 — null / missing / empty / unknown → active (forward-compat).
      authorLifecycle: ContentLifecycleParse.fromWire(authorLifecycle),
    );
  }

  String _getTitle() {
    final projectionTitle = resourceProjection?.rawTitle;
    if (projectionTitle != null && projectionTitle.isNotEmpty) {
      return projectionTitle;
    }
    // Extract title from caption or generate one
    if (caption != null && caption!.isNotEmpty) {
      // Use first line of caption as title
      final lines = caption!.split('\n');
      return lines.first.length > 50
          ? '${lines.first.substring(0, 47)}...'
          : lines.first;
    }
    return 'Post';
  }

  String? _getThumbnailUrl() {
    final projectionImage = resourceProjection?.primaryImageUrl;
    if (projectionImage != null && projectionImage.isNotEmpty) {
      return projectionImage;
    }
    // The backend resolves the row's SAFE image-renderable thumbnail (Lambda
    // image variant, or the derived poster frame for a video-only row). A raw
    // `media_urls` element is NEVER used here — it can be a video file, and
    // handing a video to the image decoder is a guaranteed failure.
    return thumbnailUrl;
  }
}

/// Extension to convert ForSaleSearchResultDto to domain entity
///
/// SKINNY TRUTHFUL MAPPER — passes through ONLY fields the
/// /search/for-sale endpoint emits. No fabricated quantity / status /
/// visibility / for_sale_type / updated_at.
///
/// Owner Truth: username / farmName / fullName(KYC). Backend identity
/// scalars (`seller_username`, `seller_farm_name`, `seller_avatar_url`)
/// are passed straight through to the domain. No fullName fallback.
extension ForSaleSearchResultDtoX on ForSaleSearchResultDto {
  ForSaleSearchResult toDomain() {
    return ForSaleSearchResult(
      id: id,
      title: title,
      description: description,
      variety: variety,
      price: price,
      mediaUrls: mediaUrls,
      thumbnailUrl: thumbnailUrl,
      sellerId: sellerId,
      sellerUsername: sellerUsername,
      sellerFarmName: sellerFarmName,
      sellerAvatarUrl: sellerAvatarUrl,
      createdAt: createdAt,
      // E8.4 — null / missing / empty / unknown → active (forward-compat).
      sellerUserLifecycle: ContentLifecycleParse.fromWire(sellerUserLifecycle),
      // Trust-axis — null / missing / unknown → active (forward-compat).
      sellerTrustLifecycle: ContentLifecycleParse.fromWire(
        sellerTrustLifecycle,
      ),
      canonical: canonicalForSaleFromSearchRow(raw),
    );
  }
}

/// Extension to convert UserSearchResultDto to domain entity
///
/// FEDERATED SEARCH CONTRACT REALIGN PACK V1:
/// Aligned with backend search response format
/// Backend provides: id, username, display_name, avatar_url
extension UserSearchResultDtoX on UserSearchResultDto {
  UserSearchResult toDomain() {
    return UserSearchResult(
      id: id,
      username: username,
      avatarUrl: avatarUrl,
      bio: null, // Not provided by backend search response
      isFollowing: null, // Not provided by backend search response
      isKycVerified: isKycVerified,
    );
  }
}

/// SEARCH SURFACE PURGE V1: HashtagSearchResultDtoX removed
/// Hashtag search is not in the final search contract

/// Extension to convert SearchHistoryDto to domain entity
///
/// FEDERATED SEARCH CONTRACT REALIGN PACK V1:
/// Simplified to match backend response (id, query, created_at only)
extension SearchHistoryDtoX on SearchHistoryDto {
  SearchHistory toDomain(String userId) {
    return SearchHistory(
      id: id,
      userId: userId,
      query: query,
      searchedAt: createdAt,
    );
  }
}

/// Extension to convert SearchHistory entity to DTO
extension SearchHistoryX on SearchHistory {
  SearchHistoryDto toDto() {
    return SearchHistoryDto(id: id, query: query, createdAt: searchedAt);
  }
}
