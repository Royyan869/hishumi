/// CANONICAL EMBEDDED COMMERCE REFERENCE CARD — compact For Sale / Auction /
/// Order-reference card for STREAM surfaces (chat bubble, comment, and feed
/// product attachments).
///
/// AUTHORITY SPLIT:
/// - Discovery marketplace grid keeps [CommerceMarketplaceCardShell]
///   (media ON TOP, 4:5 cover) — this widget MUST NOT replace discovery.
/// - Promotion feed rows keep the discovery visual language (media top,
///   two-per-row) — never this horizontal card.
///
/// OWNER DESIGN (2026-10-17 layout rev):
/// ```
/// HEADER: reference type (For Sale | Lelang | Pesanan)
/// [ media 4:5 | title
///               price
///               secondary (buy-now / no-bid)
///               status row: Nego · Tersedia/Berlangsung ]  ← ONE row
/// ```
/// - Media is a REAL 4:5 frame, adaptive width.
/// - ALL reference info lives in the right column — nothing below media.
/// - Status is a SINGLE row (chips + lifecycle); never stacked per-badge.
/// - Auction price matches [AuctionCard]: bare `Rp X` / `Belum ada penawaran`
///   (NOT the text `Bid saat ini`). The projection wire does NOT carry
///   `bid_count` (backend exact auction payload keys), so gavel+count from
///   discovery [AuctionCard] cannot be shown without inventing data.
///
/// Data authority is [ResourceProjection] only. No Commerce CTA.
library;

import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_metrics.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/presentation/labels/resource_projection_labels.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// True when the projection must render through [CommerceEmbeddedProductCard]
/// (compact horizontal stream reference) rather than the vertical shell.
bool isEmbeddedCommerceProjection(ResourceProjection projection) {
  return switch (projection.resourceType) {
    ResourceProjectionType.forSale ||
    ResourceProjectionType.auction ||
    ResourceProjectionType.order => true,
    ResourceProjectionType.profile || ResourceProjectionType.post => false,
  };
}

class CommerceEmbeddedProductCard extends StatelessWidget {
  const CommerceEmbeddedProductCard({
    super.key,
    required this.resourceProjection,
    this.onTap,
    this.contentPadding,
    this.compact = false,
  });

  final ResourceProjection resourceProjection;

  /// Navigation to the canonical detail surface. Null disables tap
  /// (TOMBSTONE / unavailable). Callers never invent money or status here.
  final VoidCallback? onTap;

  /// Outer padding inside the card frame.
  final EdgeInsetsGeometry? contentPadding;

  /// Slightly tighter density for comment threads; same composition law.
  final bool compact;

  static const Key cardKey = Key('commerce_embedded_product_card');
  static const Key titleKey = Key('embedded_product_title');
  static const Key valueKey = Key('embedded_product_value');
  static const Key buyNowKey = Key('embedded_product_buy_now');
  static const Key statusRowKey = Key('embedded_product_status_row');
  static const Key mediaKey = Key('embedded_product_media');
  static const Key headerKey = Key('embedded_product_header');
  static const Key infoColumnKey = Key('embedded_product_info_column');

  @override
  Widget build(BuildContext context) {
    final projection = resourceProjection;
    final scheme = Theme.of(context).colorScheme;
    final live = projection.isLive;
    final l10n = context.l10n;

    return Semantics(
      container: true,
      button: onTap != null,
      label: resourceProjectionTitle(l10n, projection),
      child: Material(
        color: scheme.surface,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(
            CommerceMarketplaceMetrics.cardRadius,
          ),
          side: BorderSide(color: scheme.outlineVariant),
        ),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          key: cardKey,
          onTap: onTap,
          child: Padding(
            padding:
                contentPadding ??
                EdgeInsets.all(compact ? AppMetrics.p8 : AppMetrics.p12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                _Header(
                  typeLabel: resourceTypeLabel(l10n, projection.resourceType),
                ),
                const SizedBox(height: AppMetrics.p4),
                // PRIMARY: [media 4:5 | ALL product info in one column].
                _PrimaryRow(
                  projection: projection,
                  live: live,
                  compact: compact,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Transaction-type header (For Sale | Lelang). Distinct from lifecycle.
class _Header extends StatelessWidget {
  const _Header({required this.typeLabel});

  final String typeLabel;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final theme = Theme.of(context);
    return Row(
      key: CommerceEmbeddedProductCard.headerKey,
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(
          Icons.sell_outlined,
          size: AppIconSize.inlineGlyph,
          color: scheme.onSurfaceVariant,
        ),
        const SizedBox(width: AppMetrics.p4),
        Text(
          typeLabel,
          style: theme.textTheme.labelSmall?.copyWith(
            color: scheme.onSurfaceVariant,
            fontWeight: FontWeight.w700,
            letterSpacing: 0.2,
          ),
          maxLines: 1,
          softWrap: false,
          overflow: TextOverflow.ellipsis,
        ),
      ],
    );
  }
}

/// Primary composition: adaptive 4:5 media left; title, price, secondary
/// and status all in the right column (never below the media).
class _PrimaryRow extends StatelessWidget {
  const _PrimaryRow({
    required this.projection,
    required this.live,
    required this.compact,
  });

  final ResourceProjection projection;
  final bool live;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final theme = Theme.of(context);
    final l10n = context.l10n;
    final buyNow = _buyNowLine(l10n);

    return LayoutBuilder(
      builder: (context, constraints) {
        // Finite parent (bubble / feed column). Clamp media so the right
        // column always keeps a readable minimum on narrow bubbles.
        final maxW = constraints.maxWidth.isFinite
            ? constraints.maxWidth
            : 280.0;
        final mediaWidth = (maxW * (compact ? 0.24 : 0.26)).clamp(
          48.0,
          compact ? 72.0 : 84.0,
        );
        return Row(
          // Vertically center the entire info group against the 4:5 media
          // (Owner restore 2026-10-17). If the info column is taller than
          // media, Center still aligns midlines without forcing fixed height.
          crossAxisAlignment: CrossAxisAlignment.center,
          children: [
            SizedBox(
              key: CommerceEmbeddedProductCard.mediaKey,
              width: mediaWidth,
              child: AspectRatio(
                aspectRatio: 4 / 5,
                child: _buildMedia(context, live: live),
              ),
            ),
            const SizedBox(width: AppMetrics.p8),
            Expanded(
              child: KeyedSubtree(
                key: CommerceEmbeddedProductCard.infoColumnKey,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      resourceProjectionTitle(l10n, projection),
                      key: CommerceEmbeddedProductCard.titleKey,
                      style: theme.textTheme.titleSmall?.copyWith(
                        color: scheme.onSurface,
                        fontWeight: FontWeight.w700,
                        height: 1.15,
                      ),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),
                    if (projection.resourceType ==
                            ResourceProjectionType.forSale &&
                        live &&
                        projection.payload is ForSaleLivePayload &&
                        (projection.payload! as ForSaleLivePayload).visibility
                                .toLowerCase() ==
                            'private') ...[
                      const SizedBox(height: 4),
                      _PrivateVisibilityBadge(),
                    ],
                    const SizedBox(height: 4),
                    _PriceLine(projection: projection, live: live),
                    if (buyNow != null) ...[
                      const SizedBox(height: 2),
                      Text(
                        buyNow,
                        key: CommerceEmbeddedProductCard.buyNowKey,
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                          fontWeight: FontWeight.w600,
                        ),
                        maxLines: 1,
                        softWrap: false,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ],
                    if (_hasStatusRow(l10n)) ...[
                      const SizedBox(height: 4),
                      _StatusRow(projection: projection, live: live),
                    ],
                  ],
                ),
              ),
            ),
          ],
        );
      },
    );
  }

  bool _hasStatusRow(AppLocalizations l10n) {
    // A tombstone already states "unavailable" twice (title + value); a
    // third status chip only overflows narrow bubbles.
    if (!live) return false;
    final payload = projection.payload;
    if (payload is ForSaleLivePayload && payload.negotiationEnabled) {
      return true;
    }
    return commerceLifecycleLabelOf(l10n, payload)?.isNotEmpty == true;
  }

  /// Buy-now only when there is no bid yet (never mixed with current bid).
  String? _buyNowLine(AppLocalizations l10n) {
    final payload = projection.payload;
    if (!live || payload is! AuctionLivePayload) return null;
    if (payload.currentBid != null) return null;
    final buyNow = payload.buyNowPrice;
    if (buyNow == null) return null;
    return l10n.auctionBuyNow(CurrencyUtils.formatInt(buyNow));
  }

  Widget _buildMedia(BuildContext context, {required bool live}) {
    final scheme = Theme.of(context).colorScheme;
    final typeIcon = _typeIcon(projection.resourceType);

    if (!live) {
      return _typePlaceholder(context, typeIcon);
    }

    final imageUrl = projection.primaryImageUrl;
    if (imageUrl == null || imageUrl.trim().isEmpty) {
      return _typePlaceholder(context, typeIcon);
    }

    return AppImage(
      key: ValueKey('embedded-product-media:$imageUrl'),
      imageUrl: imageUrl,
      fit: BoxFit.cover,
      cacheWidth: 400,
      backgroundColor: scheme.surfaceContainerHighest,
      errorWidget: _failedMedia(context),
    );
  }

  Widget _typePlaceholder(BuildContext context, IconData icon) {
    final scheme = Theme.of(context).colorScheme;
    return ColoredBox(
      color: scheme.surfaceContainerHighest,
      child: Center(
        child: Icon(
          icon,
          color: scheme.onSurfaceVariant,
          size: AppIconSize.emphasis,
        ),
      ),
    );
  }

  Widget _failedMedia(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return ColoredBox(
      color: scheme.surfaceContainerHighest,
      child: Center(
        child: Icon(
          Icons.broken_image_outlined,
          color: scheme.onSurfaceVariant,
          size: AppIconSize.emphasis,
        ),
      ),
    );
  }

  static IconData _typeIcon(ResourceProjectionType type) {
    return switch (type) {
      ResourceProjectionType.forSale => Icons.storefront_outlined,
      ResourceProjectionType.auction => Icons.gavel_rounded,
      ResourceProjectionType.profile => Icons.person_outline_rounded,
      ResourceProjectionType.post => Icons.article_outlined,
      ResourceProjectionType.order => Icons.receipt_long_outlined,
    };
  }
}

class _PrivateVisibilityBadge extends StatelessWidget {
  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(
          Icons.lock_outline,
          size: AppIconSize.inlineGlyph,
          color: scheme.onSecondaryContainer,
        ),
        const SizedBox(width: AppMetrics.p4),
        Text(
          context.l10n.forSaleVisibilityPrivate,
          style: Theme.of(context).textTheme.labelSmall?.copyWith(
            color: scheme.onSecondaryContainer,
            fontWeight: FontWeight.w700,
          ),
        ),
      ],
    );
  }
}

/// Auction/FS money line. Matches discovery [AuctionCard] label shape:
/// bare `Rp X` (current bid) or `Belum ada penawaran` — never `Bid saat ini:`.
class _PriceLine extends StatelessWidget {
  const _PriceLine({required this.projection, required this.live});

  final ResourceProjection projection;
  final bool live;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final theme = Theme.of(context);
    return Text(
      _valueText(context.l10n),
      key: CommerceEmbeddedProductCard.valueKey,
      style: theme.textTheme.titleSmall?.copyWith(
        color: scheme.primary,
        fontWeight: FontWeight.w700,
        height: 1.1,
      ),
      maxLines: 1,
      softWrap: false,
      overflow: TextOverflow.ellipsis,
    );
  }

  String _valueText(AppLocalizations l10n) {
    if (!live) {
      return l10n.resourceValueUnavailable;
    }
    return switch (projection.payload) {
      ForSaleLivePayload p => p.formattedPrice,
      AuctionLivePayload p => _auctionPriceText(l10n, p),
      OrderLivePayload p => p.formattedTotal,
      _ => resourceProjectionDisplayLabel(l10n, projection),
    };
  }

  static String _auctionPriceText(AppLocalizations l10n, AuctionLivePayload p) {
    // Owner layout contract (2026-10-17): the primary money line is the
    // current bid, or the honest no-bid label. Buy-now is a SEPARATE line
    // (`_buyNowLine`), never mixed into this value.
    final bid = p.currentBid;
    if (bid == null) {
      return l10n.auctionNoBids;
    }
    return CurrencyUtils.formatInt(bid);
  }
}

/// Single-line status strip inside the right column:
/// optional chips (Nego / nested / TOMBSTONE) + lifecycle caption.
class _StatusRow extends StatelessWidget {
  const _StatusRow({required this.projection, required this.live});

  final ResourceProjection projection;
  final bool live;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final theme = Theme.of(context);
    final l10n = context.l10n;
    final badges = _badges(l10n);
    final caption = _captionText(l10n);

    final children = <Widget>[];
    for (var i = 0; i < badges.length; i++) {
      if (i > 0) {
        children.add(const SizedBox(width: AppMetrics.p4));
      }
      children.add(badges[i]);
    }
    if (caption.isNotEmpty) {
      if (badges.isNotEmpty) {
        children.add(const SizedBox(width: AppMetrics.p4));
      }
      children.add(
        Flexible(
          child: Text(
            caption,
            style: theme.textTheme.bodySmall?.copyWith(
              color: scheme.onSurfaceVariant,
              height: 1.1,
            ),
            maxLines: 1,
            softWrap: false,
            overflow: TextOverflow.ellipsis,
          ),
        ),
      );
    }

    return Row(
      key: CommerceEmbeddedProductCard.statusRowKey,
      mainAxisSize: MainAxisSize.min,
      children: children,
    );
  }

  List<Widget> _badges(AppLocalizations l10n) {
    final badges = <Widget>[];
    if (!live) {
      // One truthful badge is enough: the unavailable state is the whole
      // story, and a second long label overflows narrow bubbles.
      badges.add(
        CommerceMarketplaceCardBadge(
          label: l10n.commerceStatusUnavailable,
          compact: true,
        ),
      );
      return badges;
    }
    final nested = resourceProjectionNestedLabel(l10n, projection);
    if (nested != null) {
      badges.add(CommerceMarketplaceCardBadge(label: nested, compact: true));
    }
    final payload = projection.payload;
    if (payload is ForSaleLivePayload && payload.negotiationEnabled) {
      badges.add(
        CommerceMarketplaceCardBadge(
          label: l10n.commerceNegotiable,
          compact: true,
        ),
      );
    }
    return badges;
  }

  String _captionText(AppLocalizations l10n) {
    if (!live) return '';
    return commerceLifecycleLabelOf(l10n, projection.payload) ?? '';
  }
}
