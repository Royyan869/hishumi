/// Canonical Commerce promotion projection.
///
/// The backend injects at most one promoted card per Marketplace page/tab via
/// the `promoted_items` sidecar. The organic array is never mutated; each
/// promoted entry carries its own `inject_at` index (0-based, insert BEFORE the
/// organic item at that index), delivery ticket, and exposure identity.
///
/// This model is the ONE Commerce parsing/insertion authority shared by the
/// For Sale and Auction placements. It carries presentation data only —
/// eligibility, delivery, ticket issuance, billing, and lifecycle remain
/// backend authority.
library;

/// Target kind encoded by the promoted wire `type` / `target_type`.
enum PromotedCommerceKind {
  forSale,
  auction,
  externalProduct;

  static PromotedCommerceKind? fromWire(String? type) {
    switch (type) {
      case 'promoted_for_sale':
        return PromotedCommerceKind.forSale;
      case 'promoted_auction':
        return PromotedCommerceKind.auction;
      case 'promoted_external':
        return PromotedCommerceKind.externalProduct;
      default:
        return null;
    }
  }

  bool get isExternal => this == PromotedCommerceKind.externalProduct;
}

/// Marketplace placement that owns a promoted sidecar.
enum CommercePromotionPlacement {
  forSale('marketplace_for_sale'),
  auction('marketplace_auction');

  const CommercePromotionPlacement(this.wireValue);

  final String wireValue;

  static CommercePromotionPlacement? fromWire(String? value) {
    switch (value) {
      case 'marketplace_for_sale':
        return CommercePromotionPlacement.forSale;
      case 'marketplace_auction':
        return CommercePromotionPlacement.auction;
      default:
        return null;
    }
  }

  /// Cross-tab separation mirrors the backend placement contract: a commerce
  /// listing stays in its own tab, while an external product creative may be
  /// delivered to either tab when the backend issued it there.
  bool accepts(PromotedCommerceKind kind) {
    switch (this) {
      case CommercePromotionPlacement.forSale:
        return kind == PromotedCommerceKind.forSale ||
            kind == PromotedCommerceKind.externalProduct;
      case CommercePromotionPlacement.auction:
        return kind == PromotedCommerceKind.auction ||
            kind == PromotedCommerceKind.externalProduct;
    }
  }
}

/// One promoted Commerce card from the backend sidecar.
class PromotedCommerceItem {
  const PromotedCommerceItem({
    required this.contractId,
    required this.kind,
    required this.placement,
    required this.injectAt,
    required this.title,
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

  /// Canonical promotion contract identity (`promotion_contracts.id`).
  final String contractId;
  final PromotedCommerceKind kind;
  final CommercePromotionPlacement placement;

  /// 0-based organic index to insert BEFORE. The client never recomputes this
  /// from already-rendered promoted cards.
  final int injectAt;

  final String title;

  /// Media contract. Internal promotions currently expose `image_url` only;
  /// external products also expose `media_type` and `thumbnail_url`.
  final String? imageUrl;
  final String? mediaType;
  final String? thumbnailUrl;

  // Internal For Sale
  final String? forSaleId;
  final int? pricePerUnit;

  // Internal Auction
  final String? auctionId;
  final int? startPrice;
  final int? currentBid;
  final int? buyNowPrice;
  final String? endAt;
  final int? bidCount;
  final String? status;

  // External product
  final String? externalUrl;
  final String? externalMediaUrl;

  // Seller identity projection (rendered with canonical lifecycle redaction).
  final String? sellerUsername;
  final String? sellerFarmName;
  final String? sellerLifecycle;

  // Server-issued delivery identity.
  final String? canonicalTicketId;
  final String? canonicalExposureId;

  bool get isExternal => kind.isExternal;

  String? get mediaUrl {
    final external = externalMediaUrl?.trim();
    if (external != null && external.isNotEmpty) return external;
    final internal = imageUrl?.trim();
    if (internal != null && internal.isNotEmpty) return internal;
    return null;
  }

  String? get targetId {
    switch (kind) {
      case PromotedCommerceKind.forSale:
        return forSaleId;
      case PromotedCommerceKind.auction:
        return auctionId;
      case PromotedCommerceKind.externalProduct:
        return externalUrl;
    }
  }

  bool get hasUsableTarget {
    final id = targetId?.trim();
    return contractId.isNotEmpty && id != null && id.isNotEmpty;
  }
}

/// One Marketplace page: organic items plus the promoted sidecar belonging to
/// the SAME page. Pagination must never carry a promoted ticket from another
/// page.
class CommercePromotionPage<T> {
  const CommercePromotionPage({
    required this.items,
    this.promotedItems = const [],
    this.hasMore = false,
    this.nextCursor,
    this.nextPage,
  });

  final List<T> items;
  final List<PromotedCommerceItem> promotedItems;
  final bool hasMore;
  final String? nextCursor;
  final int? nextPage;
}

/// One rendered Marketplace entry: either an organic domain item or a promoted
/// sidecar item. The generic keeps For Sale and Auction on one insertion
/// authority without synthesizing domain entities from promotion payloads.
sealed class CommerceMarketplaceEntry<T> {
  const CommerceMarketplaceEntry();
}

class CommerceOrganicEntry<T> extends CommerceMarketplaceEntry<T> {
  const CommerceOrganicEntry(this.item);
  final T item;
}

class CommercePromotedEntry<T> extends CommerceMarketplaceEntry<T> {
  const CommercePromotedEntry(this.item);
  final PromotedCommerceItem item;
}

/// Merges organic items with promoted sidecar items at their `inject_at`
/// positions.
///
/// Rules:
/// - organic order is preserved;
/// - `inject_at` is interpreted against the ORGANIC list, never against the
///   growing merged list;
/// - an out-of-range index is clamped to `[0, organic.length]`;
/// - a promoted item whose placement/kind does not belong to [placement] is
///   dropped (defensive contract validation, no eligibility decision);
/// - duplicate contract ids inside one page are rendered at most once.
List<CommerceMarketplaceEntry<T>> mergeCommercePromotionEntries<T>({
  required List<T> organic,
  required List<PromotedCommerceItem> promoted,
  required CommercePromotionPlacement placement,
}) {
  if (promoted.isEmpty) {
    return [for (final item in organic) CommerceOrganicEntry<T>(item)];
  }

  final byIndex = <int, List<PromotedCommerceItem>>{};
  final seenContracts = <String>{};
  for (final item in promoted) {
    if (item.placement != placement) continue;
    if (!placement.accepts(item.kind)) continue;
    if (!item.hasUsableTarget) continue;
    if (!seenContracts.add(item.contractId)) continue;
    final index = item.injectAt.clamp(0, organic.length);
    byIndex.putIfAbsent(index, () => <PromotedCommerceItem>[]).add(item);
  }

  final result = <CommerceMarketplaceEntry<T>>[];
  for (var i = 0; i <= organic.length; i++) {
    final promotedAt = byIndex[i];
    if (promotedAt != null) {
      for (final item in promotedAt) {
        result.add(CommercePromotedEntry<T>(item));
      }
    }
    if (i < organic.length) {
      result.add(CommerceOrganicEntry<T>(organic[i]));
    }
  }
  return result;
}
