/// Auction Recommendations Section
///
/// Shows other auctions from same seller and similar auctions
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/router/route_paths.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Recommendations section widget for auction detail
class AuctionRecommendationsSection extends StatelessWidget {
  final Auction currentAuction;
  final AsyncValue<List<Auction>> ownerOtherAuctions;
  final AsyncValue<List<Auction>> similarAuctions;

  const AuctionRecommendationsSection({
    super.key,
    required this.currentAuction,
    required this.ownerOtherAuctions,
    required this.similarAuctions,
  });

  @override
  Widget build(BuildContext context) {
    // Loading/error/empty all render no section. The inter-section spacer is
    // conditional so a single section never leaves a trailing/leading gap and
    // an empty recommendation block contributes zero height.
    final ownerAuctions = ownerOtherAuctions.when(
      data: (auctions) => auctions,
      loading: () => const <Auction>[],
      error: (_, _) => const <Auction>[],
    );
    final similar = similarAuctions.when(
      data: (auctions) => auctions,
      loading: () => const <Auction>[],
      error: (_, _) => const <Auction>[],
    );
    final showOwner = ownerAuctions.isNotEmpty;
    final showSimilar = similar.isNotEmpty;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (showOwner)
          _buildSection(
            context,
            context.l10n.auctionOtherFromSeller,
            ownerAuctions,
          ),
        if (showOwner && showSimilar) const SizedBox(height: 16),
        if (showSimilar)
          _buildSection(context, context.l10n.auctionSimilar, similar),
      ],
    );
  }

  Widget _buildSection(
    BuildContext context,
    String title,
    List<Auction> auctions,
  ) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          title,
          style: context.typeRoles.titleSection.copyWith(
            fontWeight: FontWeight.bold,
          ),
        ),
        const SizedBox(height: 8),
        SizedBox(
          height: AppPostSize.preview,
          child: ListView.separated(
            scrollDirection: Axis.horizontal,
            itemCount: auctions.length,
            separatorBuilder: (_, _) => const SizedBox(width: 12),
            itemBuilder: (context, index) {
              final auction = auctions[index];
              final colorScheme = Theme.of(context).colorScheme;
              return SizedBox(
                width: AppPostSize.mediaCard,
                child: Card(
                  clipBehavior: Clip.antiAlias,
                  child: InkWell(
                    // Canonical discovery behavior: a recommendation opens
                    // its auction detail — the same contract as every other
                    // auction card. The itemBuilder context carries the
                    // router, so no parent plumbing is required.
                    onTap: () =>
                        context.push(RoutePaths.auctionDetail(auction.id)),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        if (auction.media.isNotEmptyUrls)
                          Expanded(
                            child: AppImage(
                              imageUrl: auction.media.previewImageUrl,
                              width: double.infinity,
                              fit: BoxFit.cover,
                              backgroundColor:
                                  colorScheme.surfaceContainerHighest,
                              errorWidget: Container(
                                color: colorScheme.surfaceContainerHighest,
                                child: Icon(
                                  Icons.image,
                                  color: colorScheme.onSurfaceVariant,
                                ),
                              ),
                            ),
                          )
                        else
                          Expanded(
                            child: Container(
                              color: colorScheme.surfaceContainerHighest,
                              child: Icon(
                                Icons.image,
                                color: colorScheme.onSurfaceVariant,
                              ),
                            ),
                          ),
                        Padding(
                          padding: const EdgeInsets.all(AppMetrics.p8),
                          child: Text(
                            auction.title,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: context.typeRoles.titleCompact,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              );
            },
          ),
        ),
      ],
    );
  }
}
