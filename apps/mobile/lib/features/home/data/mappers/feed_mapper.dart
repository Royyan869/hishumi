// Feed Mapper
// Converts Feed DTOs to domain FeedItem entities (PROJECTION LAYER)
//
// FEED / DISCOVERY QUALITY PASS V1
//
// CONTRACT:
// - PROJECTION MAPPER: Converts API DTOs to UI projection entities
// - This mapper handles ONLY universal social content and reposts
// - Commerce objects (auction) should NOT appear in home feed (filtered by backend)
// - Engagement counts are NOT provided by backend Feed domain
//
// NO FAKE LIVELINESS:
// - likes: 0, comments: 0 are honest placeholders
// - UI layer should hide these counts, not show "0 likes"
// - Engagement will be added when backend supports it
//
// MEDIA INTEGRATION: Maps media array from FeedItemDto to MediaEntity list

import 'package:hishumi/features/home/data/dto/feed_dto.dart';
import 'package:hishumi/features/home/domain/domain.dart'; // R3.1: Import FeedItem entity
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

/// Extension to convert [FeedItemDto] to [FeedItem]
///
/// This is a pure UI mapper - NO business logic.
/// All feed logic (following, blocking, filtering) is handled by backend Feed domain.
extension FeedItemMapper on FeedItemDto {
  /// Convert DTO to domain FeedItem
  ///
  /// QUALITY PASS NOTES:
  /// - Canonical resourceProjection and repost attribution are preserved
  /// - Status is passed through for lifecycle display
  /// - C7C: Engagement is live from backend (same authority as detail)
  /// - Canonical per-viewer Like state is carried by [isLiked]; when
  ///   [viewerAuthenticated] is true a missing wire value is a contract
  ///   violation, not a silent "unliked" projection.
  /// - Media is properly mapped from FeedMediaDto to MediaEntity
  FeedItem toFeedItem({bool viewerAuthenticated = false}) {
    // Map backend type to FeedItemType
    final feedType = _mapFeedItemType(type);

    // Check if this is a repost (has original_author_id)
    final isRepost = originalAuthorId != null;

    // MEDIA INTEGRATION: Map FeedMediaDto list to MediaEntity list
    final mediaList = media.map((dto) => dto.toMediaEntity()).toList();

    if (viewerAuthenticated && isLiked == null) {
      throw StateError(
        'Authenticated feed item $id is missing canonical is_liked',
      );
    }

    return FeedItem(
      id: id,
      content: body,
      authorId: authorId,
      authorUsername: authorUsername,
      authorAvatarUrl: authorAvatar,
      visibility: visibility,
      type: feedType,
      createdAt: createdAt,
      // MEDIA INTEGRATION: Use mapped MediaEntity list from backend
      media: mediaList,
      mentions: mentions,
      taggedUsersPreview: taggedUsersPreview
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
      taggedUsersCount: taggedUsersCount,
      // Governance lifecycle is its own field, separate from raw status.
      // Tolerant parse: null / unknown / missing → active.
      lifecycle: ContentLifecycleParse.fromWire(lifecycle),
      // E2.1 — Author identity governance lifecycle. Independent of the
      // content lifecycle above; the author may be unavailable/removed
      // while the content itself is active (in which case the renderer
      // redacts the author block without dropping the card).
      authorLifecycle: ContentLifecycleParse.fromWire(authorLifecycle),
      authorIsKycVerified: authorIsKycVerified,
      // FIX-3 — Original-author governance lifecycle for reposts. Tolerant:
      // null / missing / unknown → active (non-reposts default safely).
      originalAuthorLifecycle: ContentLifecycleParse.fromWire(
        originalAuthorLifecycle,
      ),
      isLiked: isLiked ?? false,
      engagement: PostEngagement(
        likeCount: likeCount ?? 0,
        commentCount: commentCount ?? 0,
      ),
      additionalData: {
        // SHARE CONTRACT V1: Include repost attribution data
        // This enables proper canonical repost rendering
        'isRepost': isRepost,
        'originalAuthorId': originalAuthorId,
        'resourceProjection': resourceProjection,
      },
    );
  }

  /// Map backend type string to FeedItemType enum
  ///
  /// PROJECTION CONTRACT: Backend feed wire emits 'post' / 'repost' for
  /// organic items and 'promoted_*' for injected items. The latter are
  /// dispatched by [FeedResponseDto.fromJson] before reaching this mapper,
  /// so only organic values arrive here.
  ///
  /// Falls back to content for unknown types (defensive against backend changes).
  FeedItemType _mapFeedItemType(String backendType) {
    switch (backendType.toLowerCase()) {
      // 'post' and 'repost' are backend feed wire discriminators,
      // NOT Post domain types. Both map to FeedItemType.content
      // for Feed rendering.
      case 'post':
      case 'repost':
        return FeedItemType.content;
      default:
        return FeedItemType.content;
    }
  }
}

/// Extension to convert list of FeedItemDto to list of FeedItem
extension FeedItemListMapper on List<FeedItemDto> {
  /// Convert list of DTOs to list of domain FeedItems
  List<FeedItem> toFeedItems({bool viewerAuthenticated = false}) => map(
    (dto) => dto.toFeedItem(viewerAuthenticated: viewerAuthenticated),
  ).toList();
}

// ============================================================================
// P3A — Promoted item mapper
// ============================================================================

/// Maps a [PromotedFeedItemDto] to the unified [FeedItem] entity.
///
/// Promoted items reuse the FeedItem entity with FeedItemType.promoted*
/// and target-specific data packed into [FeedItem.additionalData].
extension PromotedFeedItemMapper on PromotedFeedItemDto {
  FeedItem toFeedItem() {
    final feedType = _mapPromotedType(type);
    final sellerUsername = this.sellerUsername;
    final sellerFarmName = this.sellerFarmName;

    return FeedItem(
      id: contractId,
      content: title ?? '',
      authorId: '',
      authorUsername: sellerUsername ?? '',
      type: feedType,
      createdAt: DateTime.now(),
      additionalData: {
        'isPromoted': true,
        'targetType': targetType,
        'contractId': contractId,
        'canonicalExposureId': canonicalExposureId,
        'canonicalTicketId': canonicalTicketId,
        'title': title,
        'imageUrl': imageUrl,
        'sellerUsername': sellerUsername,
        'sellerFarmName': sellerFarmName,
        'sellerLifecycle': sellerLifecycle,
        // ForSale
        'forSaleId': forSaleId,
        'pricePerUnit': pricePerUnit,
        // Auction
        'auctionId': auctionId,
        'startPrice': startPrice,
        'currentBid': currentBid,
        'buyNowPrice': buyNowPrice,
        'startAt': startAt,
        'endAt': endAt,
        'bidCount': bidCount,
        'status': status,
        // Media contract (kind + verified poster variant when provided)
        'mediaType': mediaType,
        'thumbnailUrl': thumbnailUrl,
        // External
        'externalUrl': externalUrl,
        'externalMediaUrl': externalMediaUrl,
      },
    );
  }

  FeedItemType _mapPromotedType(String wireType) {
    switch (wireType) {
      case 'promoted_for_sale':
        return FeedItemType.promotedForSale;
      case 'promoted_auction':
        return FeedItemType.promotedAuction;
      case 'promoted_external':
        return FeedItemType.promotedExternal;
      default:
        // The parser only admits supported wire types. Reaching this branch
        // means a caller bypassed that gate; never coerce an unknown promoted
        // kind into a renderable card.
        throw StateError('Unsupported promoted wire type: $wireType');
    }
  }
}

/// Merges organic [FeedItem]s with promoted items at their canonical output
/// positions (see [FeedResponseDto.promotedSlotIndices]).
List<FeedItem> mergeFeedItems(
  List<FeedItem> organic,
  List<PromotedFeedItemDto> promoted,
  List<int> slotIndices,
) {
  if (promoted.isEmpty) return organic;

  final result = <FeedItem>[];
  int organicIdx = 0;
  int promoIdx = 0;

  for (
    int i = 0;
    organicIdx < organic.length || promoIdx < promoted.length;
    i++
  ) {
    if (promoIdx < promoted.length &&
        promoIdx < slotIndices.length &&
        i == slotIndices[promoIdx]) {
      result.add(promoted[promoIdx].toFeedItem());
      promoIdx++;
    } else if (organicIdx < organic.length) {
      result.add(organic[organicIdx]);
      organicIdx++;
    } else {
      break;
    }
  }

  // Append remaining promoted items at the end.
  for (; promoIdx < promoted.length; promoIdx++) {
    result.add(promoted[promoIdx].toFeedItem());
  }

  return result;
}
