import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_embedded_product_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_source_preview_card.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/presentation/labels/resource_projection_labels.dart';
import 'package:hishumi/shared/widgets/profile_source_card.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Stream-surface card for the canonical resource projection.
///
/// Routing (single visual authority per type):
/// - LIVE Post → [PostSourcePreviewCard] (source hierarchy: author +
///   caption + 4:5 media — never re-badged as Konten/LIVE).
/// - For Sale / Auction / Order context → [CommerceEmbeddedProductCard].
/// - LIVE Profile → [ProfileSourceCard] (the canonical profile-source card
///   shared with the Chat surface).
/// - TOMBSTONE → fail-closed unavailable shell (type icon, untappable).
class PostResourceProjectionCard extends StatelessWidget {
  final ResourceProjection resourceProjection;
  final VoidCallback? onTap;
  final bool compact;

  const PostResourceProjectionCard({
    super.key,
    required this.resourceProjection,
    this.onTap,
    this.compact = false,
  });

  @override
  Widget build(BuildContext context) {
    final payload = resourceProjection.payload;
    if (resourceProjection.isLive && payload is ProfileLivePayload) {
      return ProfileSourceCard(
        userId: resourceProjection.resourceId,
        payload: payload,
        onTap: onTap ?? () => context.push(resourceProjection.canonicalPath),
        compact: compact,
      );
    }

    final resolvedTap = resourceProjection.isLive
        ? onTap ?? () => context.push(resourceProjection.canonicalPath)
        : null;

    if (isPostSourcePreviewProjection(resourceProjection)) {
      return PostSourcePreviewCard(
        projection: resourceProjection,
        onTap: resolvedTap,
        compact: compact,
      );
    }

    if (isEmbeddedCommerceProjection(resourceProjection)) {
      return CommerceEmbeddedProductCard(
        resourceProjection: resourceProjection,
        onTap: resolvedTap,
        compact: compact,
      );
    }

    // TOMBSTONE / non-product — fail-closed unavailable treatment.
    final l10n = context.l10n;
    final typeLabel = resourceTypeLabel(l10n, resourceProjection.resourceType);
    return CommerceMarketplaceCardShell(
      onTap: resolvedTap,
      compact: compact,
      semanticLabel: resourceProjectionTitle(l10n, resourceProjection),
      media: CommerceMarketplaceCardMedia(
        imageUrl: null,
        aspectRatio: 4 / 5,
        borderRadius: const BorderRadius.only(
          topLeft: Radius.circular(AppShape.r16),
          topRight: Radius.circular(AppShape.r16),
        ),
        fallback: _placeholderMedia(
          context,
          _iconForType(resourceProjection.resourceType),
        ),
      ),
      title: resourceProjectionTitle(l10n, resourceProjection),
      value: CommerceMarketplaceCardValue(
        value: typeLabel,
        caption: l10n.commerceStatusUnavailable,
        compact: compact,
      ),
      badges: [
        CommerceMarketplaceCardBadge(label: typeLabel, compact: true),
        CommerceMarketplaceCardBadge(
          label: l10n.commerceStatusUnavailable,
          compact: true,
        ),
      ],
      contentPadding: const EdgeInsets.all(AppMetrics.p12),
    );
  }

  Widget _placeholderMedia(BuildContext context, IconData icon) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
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

  IconData _iconForType(ResourceProjectionType type) {
    return switch (type) {
      ResourceProjectionType.profile => Icons.person_outline_rounded,
      ResourceProjectionType.post => Icons.article_outlined,
      ResourceProjectionType.forSale => Icons.storefront_outlined,
      ResourceProjectionType.auction => Icons.gavel_rounded,
      ResourceProjectionType.order => Icons.receipt_long_outlined,
    };
  }
}
