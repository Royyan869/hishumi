import 'package:hishumi/domains/commerce/catalog/auction/data/dto/auction_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/mappers/auction_mapper.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/mappers/for_sale_dto_mapper.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';

/// Search → canonical commerce entity bridge.
///
/// Commerce Search must render the SAME Marketplace cards (`ForSaleCard`,
/// `AuctionCard`) and therefore needs the SAME domain entities. The Search
/// backend now emits the canonical commerce fields, so we reuse the EXISTING
/// browse parsers/mappers (`ForSaleResponseDto`→`ForSaleDtoMapper`,
/// `AuctionDto`→`AuctionMapper`) instead of duplicating a mapping authority.
///
/// The typed media block is emitted under `canonical_media` (the Search
/// contract already uses `media` for its media-ref sidecar), so it is injected
/// as the browse `media` key before parsing.
///
/// Returns null when the canonical fields are absent (legacy/synthetic
/// payload): the UI then falls back to the canonical Search row rather than
/// fabricating a domain entity from incomplete data.
ForSale? canonicalForSaleFromSearchRow(Map<String, dynamic> raw) {
  if (raw.isEmpty) return null;
  if (raw['inventory_model'] == null ||
      raw['updated_at'] == null ||
      raw['status'] == null) {
    return null;
  }
  final map = Map<String, dynamic>.of(raw);
  final typedMedia = raw['canonical_media'];
  if (typedMedia is List) map['media'] = typedMedia;
  try {
    return ForSaleDtoMapper.toEntity(ForSaleResponseDto.fromJson(map));
  } catch (_) {
    return null;
  }
}

Auction? canonicalAuctionFromSearchRow(Map<String, dynamic> raw) {
  if (raw.isEmpty) return null;
  if (raw['bid_increment'] == null || raw['updated_at'] == null) return null;
  final map = Map<String, dynamic>.of(raw);
  final typedMedia = raw['canonical_media'];
  if (typedMedia is List) map['media'] = typedMedia;
  try {
    return AuctionMapper.toEntity(AuctionDto.fromJson(map));
  } catch (_) {
    return null;
  }
}
