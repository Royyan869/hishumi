/// Chat-stream projection card for Profile and Post references.
///
/// Routing:
/// - For Sale / Auction / Order context → [CommerceEmbeddedProductCard].
/// - LIVE Post → [PostSourcePreviewCard] (canonical source hierarchy:
///   author + caption + 4:5 media — shared with feed share; never re-badged).
/// - LIVE Profile → [ProfileSourceCard] (the canonical profile-source card
///   shared with the Post surface — never the commerce shell).
/// - TOMBSTONE → fail-closed unavailable shell.
///
/// Chat is a distribution wrapper only: sender identity lives on the
/// message bubble, never inside the content source card.
library;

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
import 'package:hishumi/generated/app_localizations.dart';

class ChatResourceProjectionCard extends StatelessWidget {
  final ResourceProjection resourceProjection;

  const ChatResourceProjectionCard({
    super.key,
    required this.resourceProjection,
  });

  @override
  Widget build(BuildContext context) {
    final onTap = resourceProjection.isLive
        ? () => context.push(resourceProjection.canonicalPath)
        : null;

    if (isEmbeddedCommerceProjection(resourceProjection)) {
      return CommerceEmbeddedProductCard(
        resourceProjection: resourceProjection,
        onTap: onTap,
        compact: true,
      );
    }

    // LIVE content → single canonical source preview (same as feed share).
    if (isPostSourcePreviewProjection(resourceProjection)) {
      return PostSourcePreviewCard(
        projection: resourceProjection,
        onTap: onTap,
        compact: true,
      );
    }

    // LIVE profile → the canonical profile-source card (shared with Post).
    final payload = resourceProjection.payload;
    if (resourceProjection.isLive && payload is ProfileLivePayload) {
      return ProfileSourceCard(
        userId: resourceProjection.resourceId,
        payload: payload,
        onTap: onTap,
        compact: true,
      );
    }

    // TOMBSTONE → fail-closed unavailable shell.
    final l10n = context.l10n;
    final typeLabel = resourceTypeLabel(l10n, resourceProjection.resourceType);
    return CommerceMarketplaceCardShell(
      onTap: null,
      compact: true,
      title: resourceProjectionTitle(l10n, resourceProjection),
      semanticLabel: resourceProjectionTitle(l10n, resourceProjection),
      media: _placeholderMedia(context, Icons.block_outlined),
      value: CommerceMarketplaceCardValue(
        value: l10n.resourceValueUnavailable,
        caption: l10n.commerceStatusUnavailable,
        compact: true,
      ),
      metadata: _buildMetadata(context, typeLabel, l10n),
      badges: _buildBadges(typeLabel, l10n),
      contentPadding: const EdgeInsets.all(AppMetrics.p12),
    );
  }

  Widget? _buildMetadata(
    BuildContext context,
    String typeLabel,
    AppLocalizations l10n,
  ) {
    final parts = <String>[typeLabel, l10n.commerceStatusUnavailable];
    return Text(
      parts.join(' - '),
      style: Theme.of(context).textTheme.bodySmall?.copyWith(
        color: Theme.of(context).colorScheme.onSurfaceVariant,
      ),
      maxLines: 2,
      overflow: TextOverflow.ellipsis,
    );
  }

  List<Widget> _buildBadges(String typeLabel, AppLocalizations l10n) {
    return [
      CommerceMarketplaceCardBadge(label: typeLabel, compact: true),
      CommerceMarketplaceCardBadge(
        label: l10n.commerceStatusUnavailable,
        compact: true,
      ),
    ];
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
}
