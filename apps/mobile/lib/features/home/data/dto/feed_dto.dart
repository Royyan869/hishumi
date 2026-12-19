// Feed DTOs for /api/v1/feed endpoint
// Data Transfer Objects for Feed domain API communication

import 'package:json_annotation/json_annotation.dart';
import 'package:hishumi/domains/social/post/data/dto/post_dto.dart'
    show TaggedUserDto;
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/utils/public_kyc_wire.dart';

part 'feed_dto.g.dart';

// ============================================================================
// Response DTOs
// ============================================================================

/// Feed response from /api/v1/feed endpoint
///
/// This represents the canonical feed from Feed domain:
/// - Post from followed users only
/// - Excludes blocked users
/// - Cursor-based pagination
/// - P3A: promoted items interleaved by backend
@JsonSerializable(createFactory: false)
class FeedResponseDto {
  final List<FeedItemDto> data;
  @JsonKey(name: 'next_cursor')
  final String? nextCursor;
  @JsonKey(name: 'has_more')
  final bool hasMore;

  /// P3A â€” Promoted items extracted from the interleaved data array.
  /// NOT round-tripped through json_serializable.
  @JsonKey(includeFromJson: false, includeToJson: false)
  final List<PromotedFeedItemDto> promotedItems;

  /// P3A â€” Output positions where promoted items belong in the merged feed.
  /// Computed from the already-kept organic + promoted counts, so dropping an
  /// unsupported promoted wire row does not shift the remaining promotions.
  @JsonKey(includeFromJson: false, includeToJson: false)
  final List<int> promotedSlotIndices;

  const FeedResponseDto({
    required this.data,
    this.nextCursor,
    required this.hasMore,
    this.promotedItems = const [],
    this.promotedSlotIndices = const [],
  });

  /// Hand-written factory that parses the heterogeneous data array.
  /// Organic items (type: post/repost) â†’ FeedItemDto.
  /// Promoted items (type: promoted_*) â†’ PromotedFeedItemDto with slot index.
  factory FeedResponseDto.fromJson(Map<String, dynamic> json) {
    final rawData = json['data'] as List<dynamic>? ?? [];
    final organicItems = <FeedItemDto>[];
    final promotedItems = <PromotedFeedItemDto>[];
    final promotedSlots = <int>[];

    for (int i = 0; i < rawData.length; i++) {
      final item = rawData[i];
      if (item is! Map<String, dynamic>) continue;
      final type = item['type'] as String? ?? '';
      if (type.startsWith('promoted_')) {
        // FAIL CLOSED: an unknown promoted kind is never coerced into a
        // known card. Dropping it keeps the organic feed intact without
        // rendering a promoted surface the client does not understand.
        if (!PromotedFeedItemDto.isSupportedWireType(type)) continue;
        // Slot indices are OUTPUT positions in the merged list, not raw wire
        // indices. Counting the already-kept organic + promoted items keeps
        // the interleaving correct even when an unsupported promoted item was
        // dropped above.
        promotedSlots.add(organicItems.length + promotedItems.length);
        promotedItems.add(PromotedFeedItemDto.fromJson(item));
      } else {
        organicItems.add(FeedItemDto.fromJson(item));
      }
    }

    return FeedResponseDto(
      data: organicItems,
      nextCursor: json['next_cursor'] as String?,
      hasMore: json['has_more'] as bool? ?? false,
      promotedItems: promotedItems,
      promotedSlotIndices: promotedSlots,
    );
  }

  Map<String, dynamic> toJson() => _$FeedResponseDtoToJson(this);
}

/// Single feed item from /api/v1/feed
///
/// PROJECTION DTO: Simplified content representation for Feed API.
/// This is NOT the canonical Post structure - use Post API for full entity data.
///
/// The backend Feed domain returns only essential fields for feed display.
///
/// MEDIA INTEGRATION: Includes media array from backend Feed domain.
/// Source of truth: canonical Post.media (may be simplified in feed projection)
@JsonSerializable()
class FeedItemDto {
  final String id;
  @JsonKey(name: 'author_id')
  final String authorId;
  final String type;
  final String status;
  // Canonical governance lifecycle ({active, unavailable, removed}). Separate
  // from raw `status` â€” never coerce one into the other. Tolerant of null /
  // missing / unknown (parsed at the UI boundary via ContentLifecycle.fromWire).
  final String? lifecycle;
  final String body;
  final String? title;
  final String? caption;
  // Backend intentionally omits `is_hidden` at the public boundary
  // (feed_handler.go). Default to false so a missing key does not throw.
  @JsonKey(name: 'is_hidden', defaultValue: false)
  final bool isHidden;
  @JsonKey(name: 'created_at')
  final DateTime createdAt;
  @JsonKey(name: 'updated_at')
  final DateTime updatedAt;
  @JsonKey(name: 'author_username')
  final String? authorUsername;
  @JsonKey(name: 'author_avatar')
  final String? authorAvatar;
  final String? visibility;

  // C7C â€” engagement live from backend (same authority as detail)
  @JsonKey(includeFromJson: false, includeToJson: false)
  final int? likeCount;
  @JsonKey(includeFromJson: false, includeToJson: false)
  final int? commentCount;

  // Canonical per-viewer Like state from the Post feed projection.
  // Parsed by the hand-written factory; never round-tripped.
  @JsonKey(includeFromJson: false, includeToJson: false)
  final bool? isLiked;

  // MEDIA INTEGRATION: Media from backend Feed domain
  // Contract: Sourced from content_media table
  final List<FeedMediaDto> media;

  // Canonical Post Mention occurrences. Every occurrence is preserved,
  // including repeated mentions of one user. Never derived from Tag People.
  @JsonKey(name: 'mentions')
  final List<MentionOccurrence> mentions;

  // Independent Tag People preview (max 3) + full count. Never Mention.
  @JsonKey(name: 'tagged_users_preview')
  final List<TaggedUserDto> taggedUsersPreview;
  @JsonKey(name: 'tagged_users_count')
  final int taggedUsersCount;

  // SHARE CONTRACT V1: Repost attribution fields
  /// If present, this item is a repost of the original author's content
  @JsonKey(name: 'original_author_id')
  final String? originalAuthorId;
  @JsonKey(includeFromJson: false, includeToJson: false)
  final ResourceProjection? resourceProjection;

  /// E2.1 â€” Embedded author lifecycle (canonical PublicCard.UserCard.Lifecycle).
  ///
  /// Sourced at parse time from the wire's nested `author.lifecycle` slot,
  /// with a fallback to `card.author.lifecycle` for envelope shapes that only
  /// carry the canonical PostCard. Tolerant: null / missing / unknown
  /// values are converted to [ContentLifecycle.active] at the mapper layer.
  ///
  /// This field is NOT round-tripped through the json_serializable contract;
  /// it lives outside the generated [`feed_dto.g.dart`] surface to avoid a
  /// build_runner regeneration. The hand-written [FeedItemDto.fromJson]
  /// extracts it explicitly via [_readAuthorLifecycle].
  @JsonKey(includeFromJson: false, includeToJson: false)
  final String? authorLifecycle;

  /// Canonical PUBLIC KYC boolean for the author. Parsed from
  /// `author.is_kyc_verified` (fallback `card.author.is_kyc_verified`).
  @JsonKey(includeFromJson: false, includeToJson: false)
  final bool authorIsKycVerified;

  /// FIX-3 â€” Embedded original-author lifecycle for content-type reposts.
  ///
  /// Sourced from the top-level `original_author_lifecycle` wire key emitted
  /// by feed_handler.go:hydrateOriginalAuthorLifecycles. Only present on
  /// repost rows (original_author_id != null). Tolerant: null / missing /
  /// unknown â†’ [ContentLifecycle.active] at the mapper layer.
  ///
  /// NOT round-tripped through json_serializable â€” extracted by the
  /// hand-written [FeedItemDto.fromJson] via [_readOriginalAuthorLifecycle].
  @JsonKey(includeFromJson: false, includeToJson: false)
  final String? originalAuthorLifecycle;

  const FeedItemDto({
    required this.id,
    required this.authorId,
    required this.type,
    required this.status,
    this.lifecycle,
    required this.body,
    this.title,
    this.caption,
    this.isHidden = false,
    required this.createdAt,
    required this.updatedAt,
    this.authorUsername,
    this.authorAvatar,
    this.visibility,
    this.media = const [],
    this.mentions = const [],
    this.taggedUsersPreview = const [],
    this.taggedUsersCount = 0,
    this.originalAuthorId,
    this.resourceProjection,
    this.authorLifecycle,
    this.authorIsKycVerified = false,
    this.originalAuthorLifecycle,
    this.likeCount,
    this.commentCount,
    this.isLiked,
  });

  /// Hand-written factory: delegates to the generated parser for every
  /// existing field, then layers on the E2.1 author lifecycle and the
  /// FIX-3 original-author lifecycle extracted from the wire shape.
  /// The generated parser remains the single source of truth for the
  /// contract that build_runner owns.
  factory FeedItemDto.fromJson(Map<String, dynamic> json) {
    final base = _$FeedItemDtoFromJson(json);
    final authorLc = _readAuthorLifecycle(json);
    final authorKyc = _readAuthorKycVerified(json);
    final origAuthorLc = _readOriginalAuthorLifecycle(json);
    final engagement = _readEngagement(json);
    final resourceProjection = _readResourceProjection(json);
    final lc = engagement?['likeCount'] as int?;
    final cc = engagement?['commentCount'] as int?;
    final likeCount = lc;
    final commentCount = cc;
    final isLiked = json['is_liked'] as bool?;
    final visibility = json['visibility'] as String? ?? base.visibility;
    if (authorLc == null &&
        !authorKyc &&
        origAuthorLc == null &&
        likeCount == null &&
        commentCount == null &&
        isLiked == null &&
        resourceProjection == null &&
        visibility == base.visibility) {
      return base;
    }
    return FeedItemDto(
      id: base.id,
      authorId: base.authorId,
      type: base.type,
      status: base.status,
      lifecycle: base.lifecycle,
      body: base.body,
      title: base.title,
      caption: base.caption,
      isHidden: base.isHidden,
      createdAt: base.createdAt,
      updatedAt: base.updatedAt,
      authorUsername: base.authorUsername,
      authorAvatar: base.authorAvatar,
      visibility: visibility,
      media: base.media,
      mentions: base.mentions,
      taggedUsersPreview: base.taggedUsersPreview,
      taggedUsersCount: base.taggedUsersCount,
      originalAuthorId: base.originalAuthorId,
      resourceProjection: resourceProjection ?? base.resourceProjection,
      authorLifecycle: authorLc ?? base.authorLifecycle,
      authorIsKycVerified: authorKyc || base.authorIsKycVerified,
      originalAuthorLifecycle: origAuthorLc ?? base.originalAuthorLifecycle,
      likeCount: likeCount,
      commentCount: commentCount,
      isLiked: isLiked,
    );
  }

  static Map<String, dynamic>? _readEngagement(Map<String, dynamic> json) {
    final eng = json['engagement'];
    if (eng is Map<String, dynamic>) return eng;
    return null;
  }

  Map<String, dynamic> toJson() => _$FeedItemDtoToJson(this);
}

/// E2.1 â€” Extract the embedded author lifecycle string from the feed wire.
///
/// Preference order (per E2 backend hydration topology):
///   1. `author.lifecycle`           â€” populated by feed_handler.go via
///                                      publiccard.NewWithLifecycle
///   2. `card.author.lifecycle`      â€” same value, mirrored inside the
///                                      canonical PostCard envelope
///
/// Returns null when both paths are absent / empty / not a string. The
/// mapper layer converts null into [ContentLifecycle.active] via the
/// canonical [ContentLifecycleParse.fromWire] helper.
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

/// FIX-3 â€” Extract the original-author lifecycle string from the feed wire.
///
/// Reads the top-level `original_author_lifecycle` key emitted by
/// feed_handler.go via hydrateOriginalAuthorLifecycles. Only present on
/// repost rows (original_author_id != null). Returns null when absent /
/// empty / not a string. The mapper layer converts null into
/// [ContentLifecycle.active] via [ContentLifecycleParse.fromWire].
bool _readAuthorKycVerified(Map<String, dynamic> json) {
  final author = json['author'];
  if (author is Map && author['is_kyc_verified'] is bool) {
    return publicKycVerifiedFromUserCard(author);
  }
  final card = json['card'];
  if (card is Map<String, dynamic>) {
    return publicKycVerifiedFromUserCard(card['author']);
  }
  return false;
}

String? _readOriginalAuthorLifecycle(Map<String, dynamic> json) {
  final lc = json['original_author_lifecycle'];
  if (lc is String && lc.isNotEmpty) return lc;
  return null;
}

ResourceProjection? _readResourceProjection(Map<String, dynamic> json) {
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

/// Feed media DTO from backend Feed domain
///
/// PROJECTION DTO: Simplified media for feed display.
/// Convert to MediaEntity for UI rendering, but canonical Post.media is source of truth.
@JsonSerializable()
class FeedMediaDto {
  final String url;
  final String type; // "image" or "video"
  final int position;
  @JsonKey(name: 'thumbnail_url')
  final String? thumbnailUrl;
  final String? blurhash;
  final String? status;

  const FeedMediaDto({
    required this.url,
    required this.type,
    required this.position,
    this.thumbnailUrl,
    this.blurhash,
    this.status,
  });

  factory FeedMediaDto.fromJson(Map<String, dynamic> json) => FeedMediaDto(
    url: json['url'] as String? ?? '',
    type: json['type'] as String? ?? 'image',
    position: (json['position'] as num?)?.toInt() ?? 0,
    thumbnailUrl: json['thumbnail_url'] as String?,
    blurhash: json['blurhash'] as String?,
    status: json['status'] as String?,
  );
  Map<String, dynamic> toJson() => _$FeedMediaDtoToJson(this);

  /// Convert to domain MediaEntity
  MediaEntity toMediaEntity() {
    return MediaEntity(
      id: position.toString(), // Use position as ID for feed media
      originalUrl: url,
      type: type == 'image' ? MediaType.image : MediaType.video,
      blurhash: blurhash,
      position: position,
      createdAt: DateTime.now(),
      variants: {
        if (thumbnailUrl != null && thumbnailUrl!.isNotEmpty)
          'thumbnail': thumbnailUrl!,
      },
      status: MediaProcessingStatus.fromWire(status),
    );
  }
}

// Legacy linked-item transport DTO removed.

// ============================================================================
// P3A â€” Promoted Feed Item DTO
// ============================================================================

/// DTO for promoted items injected into the feed by the backend.
///
/// Hand-written (no json_serializable) because the wire shape is entirely
/// different from organic FeedItemDto. Covers three target types:
/// - promoted_for_sale: forSale card with price
/// - promoted_auction: auction card with bidding info
/// - promoted_external: external product with URL
class PromotedFeedItemDto {
  final String type; // promoted_for_sale, promoted_auction, promoted_external
  /// Canonical contract identity (promotion_contracts.id) carried on the
  /// wire as `contract_id`. The legacy `promotion_instance_id` key is purged.
  final String contractId;
  // Canonical wire target kinds: for_sale, auction, external_ad.
  // (The historical external_product/external_creative values are archive-only and never
  // produced by new campaigns.)
  final String targetType; // for_sale, auction, external_ad

  /// Canonical exposure identity. Present ONLY on canonical promotion cards
  /// (server-issued when the card was included in the feed response). When
  /// present, impression/click acknowledgement must go to the canonical
  /// /promotions/impressions and /promotions/clicks endpoints echoing this
  /// id. A card without an exposure identity acknowledges nothing â€” the
  /// legacy /promotions/events path is purged.
  final String? canonicalExposureId;

  /// Server-issued Delivery Ticket identity. Required for QVI; the client
  /// echoes only this ticket plus viewability evidence. Contract/target/
  /// viewer/placement are derived server-side from the ticket.
  final String? canonicalTicketId;

  // Common
  final String? title;
  final String? imageUrl;
  final String? sellerUsername;
  final String? sellerFarmName;
  final String? sellerLifecycle;

  // ForSale-specific (canonical: for_sale_id from backend)
  final String? forSaleId;
  final int? pricePerUnit;

  // Auction-specific
  final String? auctionId;
  final int? startPrice;
  final int? currentBid;
  final int? buyNowPrice;
  final String? startAt;
  final String? endAt;
  final int? bidCount;
  final String? status;

  // Media contract. External products carry the persisted media kind and the
  // verified poster/thumbnail variant; an image promotion may omit both.
  final String? mediaType;
  final String? thumbnailUrl;

  // External-specific
  final String? externalUrl;
  final String? externalMediaUrl;

  /// Wire kinds the mobile promoted-card renderer can actually display.
  /// Anything else is not a renderable promoted item and is dropped at parse
  /// time (never coerced into a known card type).
  static const Set<String> supportedWireTypes = <String>{
    'promoted_for_sale',
    'promoted_auction',
    'promoted_external',
  };

  static bool isSupportedWireType(String type) =>
      supportedWireTypes.contains(type);

  const PromotedFeedItemDto({
    required this.type,
    required this.contractId,
    required this.targetType,
    this.canonicalExposureId,
    this.canonicalTicketId,
    this.title,
    this.imageUrl,
    this.sellerUsername,
    this.sellerFarmName,
    this.sellerLifecycle,
    this.forSaleId,
    this.pricePerUnit,
    this.auctionId,
    this.startPrice,
    this.currentBid,
    this.buyNowPrice,
    this.startAt,
    this.endAt,
    this.bidCount,
    this.status,
    this.mediaType,
    this.thumbnailUrl,
    this.externalUrl,
    this.externalMediaUrl,
  });

  factory PromotedFeedItemDto.fromJson(Map<String, dynamic> json) {
    return PromotedFeedItemDto(
      type: json['type'] as String? ?? '',
      contractId: json['contract_id'] as String? ?? '',
      targetType: json['target_type'] as String? ?? '',
      canonicalExposureId: json['canonical_exposure_id'] as String?,
      canonicalTicketId: json['canonical_ticket_id'] as String?,

      title: json['title'] as String?,
      imageUrl: json['image_url'] as String?,
      sellerUsername: json['seller_username'] as String?,
      sellerFarmName: json['seller_farm_name'] as String?,
      sellerLifecycle: json['seller_lifecycle'] as String?,
      forSaleId: json['for_sale_id'] as String?,
      pricePerUnit: json['price_per_unit'] as int?,
      auctionId: json['auction_id'] as String?,
      startPrice: json['start_price'] as int?,
      currentBid: json['current_bid'] as int?,
      buyNowPrice: json['buy_now_price'] as int?,
      startAt: json['start_at'] as String?,
      endAt: json['end_at'] as String?,
      bidCount: json['bid_count'] as int?,
      status: json['status'] as String?,
      mediaType: json['media_type'] as String?,
      thumbnailUrl: json['thumbnail_url'] as String?,
      externalUrl: json['external_url'] as String?,
      externalMediaUrl: json['external_media_url'] as String?,
    );
  }
}
