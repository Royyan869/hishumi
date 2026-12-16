import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';

/// Canonical buyer-facing forSale card — a THIN channel wrapper.
///
/// CANONICAL DESIGN (owner-locked): every public commerce card is one
/// `CommerceMarketplaceCardShell` inside the shared `CommerceMarketplaceGrid`
/// (2 columns). A channel may only fill slots; it may NOT re-implement the
/// frame, typography or media badge stack.
///
/// CARD CONTRACT (owner decision 2026-09-27, media law 2026-10-14) —
/// IDENTICAL to [AuctionCard] so the promotion grid can reuse this exact
/// card for both channels:
///   media (4:5 cover — frame filled, no letterbox; video chip OVERLAY on
///   the media, negotiable listings carry the `Nego` chip at the bottom-right)
///   → title (one line) → `variety · size` (one line, when Product provides
///   it) → value (one line).
/// No badge row under the media, and NO seller identity: username and store
/// name never render on a discovery card (detail + search keep identity,
/// redaction and the seller-trust badge).
///
/// Used by every discovery / browsing surface (Marketplace, ForSaleList,
/// ProfileStore) and by future promoted For Sale placements.
///
/// NOT for seller management surfaces — use SellerForSaleManagementCard there.
class ForSaleCard extends StatelessWidget {
  final ForSale forSale;
  final VoidCallback onTap;

  const ForSaleCard({super.key, required this.forSale, required this.onTap});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    // THE canonical preview authority — one rule everywhere. media.first is
    // NOT trusted: a video-first listing would hand a video file to the
    // image decoder or an empty poster URL and render a placeholder over a
    // working image.
    final media = forSale.media.previewMedia;
    final variety = forSale.variety?.trim() ?? '';

    return CommerceMarketplaceCardShell(
      onTap: onTap,
      semanticLabel: forSale.title,
      media: _mediaSection(context, scheme, media),
      title: forSale.title,
      value: CommerceMarketplaceCardValue(
        value: forSale.formattedPrice,
        compact: true,
        identity: variety.isEmpty
            ? null
            : CommerceMarketplaceCardProductIdentity(
                variety: variety,
                sizeCm: forSale.sizeCm,
              ),
      ),
    );
  }

  /// Media block with the canonical `Nego` chip in the media primitive's
  /// bottom-right overlay slot when the listing is negotiable. The flag is
  /// product-level wire truth ([ForSale.isNegotiable]); it is never inferred
  /// locally.
  Widget _mediaSection(
    BuildContext context,
    ColorScheme scheme,
    MediaEntity? media,
  ) {
    final picked = media;
    return CommerceMarketplaceCardMedia(
      // THE canonical preview rule in ONE call — a video never reaches the
      // image decoder, and a video-first listing still shows its image.
      imageUrl: forSale.media.previewImageUrl,
      mediaType: picked?.type ?? MediaType.image,
      status: media?.status ?? MediaProcessingStatus.ready,
      fit: BoxFit.cover,
      fallback: Icon(
        Icons.image_outlined,
        size: AppIconSize.display,
        color: scheme.onSurfaceVariant,
      ),
      endOverlay: !forSale.isNegotiable
          ? null
          : FittedBox(
              fit: BoxFit.scaleDown,
              child: CommerceMarketplaceCardBadge(
                label: context.l10n.forSaleNegotiableBadge,
                compact: true,
              ),
            ),
    );
  }
}
