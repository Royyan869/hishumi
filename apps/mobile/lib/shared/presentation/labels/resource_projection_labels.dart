import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

/// Presentation resolver for the canonical resource vocabulary.
///
/// The projection envelope carries identity and wire state only. Every label a
/// surface renders is resolved here, against the active locale.
String resourceTypeLabel(AppLocalizations l10n, ResourceProjectionType type) {
  switch (type) {
    case ResourceProjectionType.profile:
      return l10n.resourceTypeProfile;
    case ResourceProjectionType.post:
      return l10n.resourceTypePost;
    case ResourceProjectionType.forSale:
      return l10n.resourceTypeForSale;
    case ResourceProjectionType.auction:
      return l10n.resourceTypeAuction;
    case ResourceProjectionType.order:
      return l10n.resourceTypeOrder;
  }
}

/// Human title for a projection: the payload's own title when it has one,
/// otherwise the localized resource type. Tombstones never invent a title.
String resourceProjectionTitle(
  AppLocalizations l10n,
  ResourceProjection projection,
) {
  final typeLabel = resourceTypeLabel(l10n, projection.resourceType);
  if (!projection.isLive) {
    return l10n.resourceUnavailable(typeLabel);
  }
  final raw = projection.rawTitle.trim();
  return raw.isEmpty ? typeLabel : raw;
}

/// Type label for a live projection, or the localized unavailable sentence
/// for a tombstone.
String resourceProjectionDisplayLabel(
  AppLocalizations l10n,
  ResourceProjection projection,
) {
  final typeLabel = resourceTypeLabel(l10n, projection.resourceType);
  return projection.isLive ? typeLabel : l10n.resourceUnavailable(typeLabel);
}

/// Nested resource badge (a post that references a product/auction/etc.).
String? resourceProjectionNestedLabel(
  AppLocalizations l10n,
  ResourceProjection projection,
) {
  final payload = projection.payload;
  if (payload is! PostLivePayload) return null;
  final nested = payload.nestedResource;
  return nested == null ? null : resourceTypeLabel(l10n, nested.resourceType);
}

/// Canonical Commerce lifecycle label for a projection payload.
///
/// Reads the payload's wire status VERBATIM. It never computes lifecycle from
/// time, bids, winners, or stock.
String? commerceLifecycleLabelOf(
  AppLocalizations l10n,
  ResourceProjectionPayload? payload,
) {
  return switch (payload) {
    ForSaleLivePayload p => _forSaleLifecycleLabel(l10n, p.status),
    AuctionLivePayload p => _auctionLifecycleLabel(
      l10n,
      p.lifecycle,
      p.hasWinner,
      p.settlementMethod,
    ),
    _ => null,
  };
}

String _forSaleLifecycleLabel(AppLocalizations l10n, String status) {
  switch (status) {
    case 'active':
    case 'available':
      return l10n.commerceStatusAvailable;
    case 'sold':
      return l10n.commerceStatusSold;
    case 'unavailable':
      return l10n.commerceStatusUnavailable;
    default:
      return l10n.commerceStatusUnknown;
  }
}

String _auctionLifecycleLabel(
  AppLocalizations l10n,
  String lifecycle,
  bool hasWinner,
  String? settlementMethod,
) {
  switch (lifecycle) {
    case 'scheduled':
      return l10n.auctionStatusScheduled;
    case 'active':
      return l10n.auctionStatusActive;
    case 'waiting_settlement':
      return l10n.auctionStatusWaitingSettlement;
    case 'ended':
      final sold = settlementMethod != null || hasWinner;
      return sold ? l10n.commerceStatusSold : l10n.auctionEndedNoWinner;
    case 'cancelled':
      return l10n.auctionStatusCancelled;
    default:
      return l10n.commerceStatusUnknown;
  }
}
