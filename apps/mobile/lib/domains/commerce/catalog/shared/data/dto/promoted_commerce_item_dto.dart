/// Wire DTO for the Commerce `promoted_items` sidecar.
///
/// Shared by the Marketplace For Sale and Auction list responses. Parsing is
/// deliberately tolerant of optional display fields, but strict about the
/// identities/kind required to render and track a card.
library;

import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';

class PromotedCommerceItemDto {
  const PromotedCommerceItemDto({
    required this.type,
    required this.contractId,
    required this.targetType,
    required this.injectAt,
    this.placement,
    this.title,
    this.imageUrl,
    this.mediaType,
    this.thumbnailUrl,
    this.forSaleId,
    this.pricePerUnit,
    this.auctionId,
    this.startPrice,
    this.currentBid,
    this.buyNowPrice,
    this.endAt,
    this.bidCount,
    this.status,
    this.externalUrl,
    this.externalMediaUrl,
    this.sellerUsername,
    this.sellerFarmName,
    this.sellerLifecycle,
    this.canonicalTicketId,
    this.canonicalExposureId,
  });

  final String type;
  final String contractId;
  final String targetType;
  final String? placement;
  final int injectAt;

  final String? title;
  final String? imageUrl;
  final String? mediaType;
  final String? thumbnailUrl;

  final String? forSaleId;
  final int? pricePerUnit;

  final String? auctionId;
  final int? startPrice;
  final int? currentBid;
  final int? buyNowPrice;
  final String? endAt;
  final int? bidCount;
  final String? status;

  final String? externalUrl;
  final String? externalMediaUrl;

  final String? sellerUsername;
  final String? sellerFarmName;
  final String? sellerLifecycle;

  final String? canonicalTicketId;
  final String? canonicalExposureId;

  factory PromotedCommerceItemDto.fromJson(Map<String, dynamic> json) {
    return PromotedCommerceItemDto(
      type: json['type'] as String? ?? '',
      contractId: json['contract_id'] as String? ?? '',
      targetType: json['target_type'] as String? ?? '',
      placement: json['placement'] as String?,
      injectAt: (json['inject_at'] as num?)?.toInt() ?? 0,
      title: json['title'] as String?,
      imageUrl: json['image_url'] as String?,
      mediaType: json['media_type'] as String?,
      thumbnailUrl: json['thumbnail_url'] as String?,
      forSaleId: json['for_sale_id'] as String?,
      pricePerUnit: (json['price_per_unit'] as num?)?.toInt(),
      auctionId: json['auction_id'] as String?,
      startPrice: (json['start_price'] as num?)?.toInt(),
      currentBid: (json['current_bid'] as num?)?.toInt(),
      buyNowPrice: (json['buy_now_price'] as num?)?.toInt(),
      endAt: json['end_at'] as String?,
      bidCount: (json['bid_count'] as num?)?.toInt(),
      status: json['status'] as String?,
      externalUrl: json['external_url'] as String?,
      externalMediaUrl: json['external_media_url'] as String?,
      sellerUsername: json['seller_username'] as String?,
      sellerFarmName: json['seller_farm_name'] as String?,
      sellerLifecycle: json['seller_lifecycle'] as String?,
      canonicalTicketId: json['canonical_ticket_id'] as String?,
      canonicalExposureId: json['canonical_exposure_id'] as String?,
    );
  }

  /// Maps to the canonical Commerce promotion entity.
  ///
  /// Returns null for an unknown promoted kind or a non-renderable identity.
  /// A malformed promoted row must never become a fake organic card nor break
  /// the surrounding organic page.
  PromotedCommerceItem? toEntity() {
    final kind = PromotedCommerceKind.fromWire(type);
    if (kind == null) return null;
    final placement = CommercePromotionPlacement.fromWire(this.placement);
    if (placement == null) return null;
    if (contractId.isEmpty) return null;

    final item = PromotedCommerceItem(
      contractId: contractId,
      kind: kind,
      placement: placement,
      injectAt: injectAt,
      title: title ?? '',
      imageUrl: imageUrl,
      mediaType: mediaType,
      thumbnailUrl: thumbnailUrl,
      forSaleId: forSaleId,
      pricePerUnit: pricePerUnit,
      auctionId: auctionId,
      startPrice: startPrice,
      currentBid: currentBid,
      buyNowPrice: buyNowPrice,
      endAt: endAt,
      bidCount: bidCount,
      status: status,
      externalUrl: externalUrl,
      externalMediaUrl: externalMediaUrl,
      sellerUsername: sellerUsername,
      sellerFarmName: sellerFarmName,
      sellerLifecycle: sellerLifecycle,
      canonicalTicketId: canonicalTicketId,
      canonicalExposureId: canonicalExposureId,
    );

    return item.hasUsableTarget ? item : null;
  }
}
