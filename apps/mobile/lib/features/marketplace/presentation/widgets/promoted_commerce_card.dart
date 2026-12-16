import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_metrics.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/presentation/labels/content_lifecycle_labels.dart';
import 'package:hishumi/shared/promotion/promotion_acknowledgement.dart';
import 'package:hishumi/shared/promotion/promotion_viewability_tracker.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/shared/widgets/external_link_interstitial.dart';
import 'package:hishumi/shared/widgets/media_tile.dart';
import 'package:hishumi/shared/widgets/promoted_badge.dart';

/// Canonical Marketplace promoted card.
///
/// Reuses the SAME frame, media authority, value rhythm, and disclosure badge
/// as organic commerce cards. It is the only renderer for the Commerce
/// `promoted_items` sidecar (Internal For Sale, Internal Auction, External).
class PromotedCommerceCard extends ConsumerWidget {
  const PromotedCommerceCard({super.key, required this.item});

  final PromotedCommerceItem item;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return PromotionViewabilityTracker(
      ticketId: item.canonicalTicketId ?? '',
      detectorKey: Key(
        'promo_imp_${item.contractId}_${item.placement.wireValue}',
      ),
      onAnalyticsImpression: () => recordCanonicalPromotionImpression(
        ref,
        item.contractId,
        item.canonicalExposureId,
      ),
      child: _buildCard(context, ref),
    );
  }

  Widget _buildCard(BuildContext context, WidgetRef ref) {
    final sellerLabel = _sellerLabel(context);
    final scheme = Theme.of(context).colorScheme;

    return CommerceMarketplaceCardShell(
      onTap: item.hasUsableTarget ? () => _handleTap(context, ref) : null,
      semanticLabel: item.title,
      media: _media(context, scheme),
      title: item.title,
      badges: const [PromotedBadge()],
      value: CommerceMarketplaceCardValue(
        value: _valueLabel(context),
        compact: true,
        trailing: item.kind == PromotedCommerceKind.auction
            ? _bidTrailing(context)
            : null,
      ),
      metadata: sellerLabel == null
          ? null
          : Row(
              children: [
                Icon(
                  Icons.storefront_outlined,
                  size: AppIconSize.inlineGlyph,
                  color: scheme.onSurfaceVariant,
                ),
                const SizedBox(width: 4),
                Expanded(
                  child: Text(
                    sellerLabel,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                      fontStyle: _sellerLifecycle().isActive
                          ? FontStyle.normal
                          : FontStyle.italic,
                    ),
                  ),
                ),
              ],
            ),
    );
  }

  Widget _media(BuildContext context, ColorScheme scheme) {
    final url = item.mediaUrl;
    final isVideo = item.mediaType?.toLowerCase() == 'video';
    if (isVideo) {
      // The poster/thumbnail is the only image-renderable asset. A video URL is
      // never handed to the image decoder.
      return AspectRatio(
        aspectRatio: CommerceMarketplaceMetrics.mediaAspectRatio,
        child: MediaTile(
          url: url ?? '',
          kind: MediaKind.video,
          thumbnailUrl: item.thumbnailUrl,
          fit: BoxFit.cover,
          errorWidget: _mediaErrorMat(scheme),
        ),
      );
    }
    final countdownTarget =
        item.kind == PromotedCommerceKind.auction &&
            item.status == 'active' &&
            item.endAt != null
        ? DateTime.tryParse(item.endAt!)
        : null;
    final thumbnail = item.thumbnailUrl?.trim();
    final displayUrl = thumbnail != null && thumbnail.isNotEmpty
        ? thumbnail
        : url;
    return CommerceMarketplaceCardMedia(
      imageUrl: displayUrl,
      fit: BoxFit.cover,
      fallback: _mediaErrorMat(scheme),
      errorWidget: _mediaErrorMat(scheme),
      endOverlay: countdownTarget == null
          ? null
          : FittedBox(
              fit: BoxFit.scaleDown,
              child: AuctionCountdown(
                target: countdownTarget,
                label: context.l10n.auctionTimeLeft,
                endedLabel: context.l10n.auctionStatusEnded,
                builder: (context, snapshot) => CommerceMarketplaceCardBadge(
                  label: snapshot.hasEnded
                      ? '${snapshot.label} ${snapshot.time}'
                      : snapshot.time,
                  compact: true,
                ),
              ),
            ),
    );
  }

  Widget _mediaErrorMat(ColorScheme scheme) {
    return ColoredBox(
      color: scheme.surfaceContainerHighest,
      child: Icon(
        Icons.image_not_supported_outlined,
        size: AppIconSize.display,
        color: scheme.onSurfaceVariant,
      ),
    );
  }

  Widget _bidTrailing(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(
          Icons.gavel,
          size: AppIconSize.inlineGlyph,
          color: scheme.onSurfaceVariant,
        ),
        const SizedBox(width: 2),
        Text(
          '${item.bidCount ?? 0}',
          style: Theme.of(context).textTheme.bodySmall?.copyWith(
            color: scheme.onSurfaceVariant,
            fontWeight: FontWeight.w700,
          ),
        ),
      ],
    );
  }

  String _valueLabel(BuildContext context) {
    switch (item.kind) {
      case PromotedCommerceKind.forSale:
        return item.pricePerUnit == null
            ? '-'
            : CurrencyUtils.formatInt(item.pricePerUnit!);
      case PromotedCommerceKind.auction:
        final currentBid = item.currentBid ?? 0;
        if (currentBid > 0) return CurrencyUtils.formatInt(currentBid);
        final startPrice = item.startPrice ?? 0;
        return context.l10n.auctionStartingBid(
          CurrencyUtils.formatInt(startPrice),
        );
      case PromotedCommerceKind.externalProduct:
        final url = item.externalUrl;
        if (url == null || url.isEmpty) return '';
        return Uri.tryParse(url)?.host ?? url;
    }
  }

  ContentLifecycle _sellerLifecycle() {
    return ContentLifecycleParse.fromWire(item.sellerLifecycle);
  }

  String? _sellerLabel(BuildContext context) {
    final username = (item.sellerUsername ?? '').trim();
    final farmName = (item.sellerFarmName ?? '').trim();
    final label = switch ((username.isEmpty, farmName.isEmpty)) {
      (true, true) => null,
      (false, true) => '@$username',
      (true, false) => farmName,
      (false, false) => '@$username • $farmName',
    };
    if (label == null) return null;
    final lifecycle = _sellerLifecycle();
    if (lifecycle.isActive) return label;
    return contentLifecycleRedactionLabel(context.l10n, lifecycle);
  }

  void _handleTap(BuildContext context, WidgetRef ref) {
    recordCanonicalPromotionClick(ref, item.canonicalExposureId);
    switch (item.kind) {
      case PromotedCommerceKind.forSale:
        final id = item.forSaleId;
        if (id != null && id.isNotEmpty) context.push('/for-sale/$id');
      case PromotedCommerceKind.auction:
        final id = item.auctionId;
        if (id != null && id.isNotEmpty) context.push('/auction/$id');
      case PromotedCommerceKind.externalProduct:
        final url = item.externalUrl;
        if (url != null && url.isNotEmpty) {
          showExternalLinkInterstitial(context, url: url);
        }
    }
  }
}
