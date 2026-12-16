/// Auction Bid Section
///
/// Single canonical price card for the auction detail: Open Bid, bid increment,
/// current bid, and Buy Now when available.
library;

import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_primitives.dart';

/// Bid section widget for auction detail
class AuctionBidSection extends StatelessWidget {
  final Auction auction;

  const AuctionBidSection({super.key, required this.auction});

  @override
  Widget build(BuildContext context) {
    final currentBid = auction.currentBid;
    final colorScheme = Theme.of(context).colorScheme;

    // CANONICAL SECTION FRAME — the same 16-margin card language the ForSale
    // detail uses, so both detail surfaces read as one design.
    return CommerceDetailSectionCard(
      margin: const EdgeInsets.fromLTRB(
        AppMetrics.p16,
        AppMetrics.p0,
        AppMetrics.p16,
        AppMetrics.p16,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text(
                context.l10n.auctionOpenBidLabel,
                style: context.typeRoles.labelMicro.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
              Text(
                CurrencyUtils.formatInt(auction.openingBid.round()),
                style: context.typeRoles.titleCompact.copyWith(
                  fontWeight: FontWeight.w500,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text(
                context.l10n.auctionBidIncrementLabel,
                style: context.typeRoles.labelMicro.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
              Text(
                CurrencyUtils.formatInt(auction.bidIncrement.round()),
                style: context.typeRoles.titleCompact.copyWith(
                  fontWeight: FontWeight.w500,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text(
                context.l10n.auctionCurrentBidLabel,
                style: context.typeRoles.labelMicro.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
              Text(
                CurrencyUtils.formatInt(currentBid.round()),
                style: context.typeRoles.titleProminent.copyWith(
                  fontWeight: FontWeight.bold,
                  // Money uses the brand price role — the same authority the
                  // ForSale detail price headline reads from.
                  color: colorScheme.primary,
                ),
              ),
            ],
          ),
          if (auction.buyNowPrice != null) ...[
            const SizedBox(height: 8),
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Text(
                  context.l10n.auctionBuyNowLabel,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: colorScheme.onSurfaceVariant,
                  ),
                ),
                Text(
                  CurrencyUtils.formatInt(auction.buyNowPrice!.round()),
                  style: context.typeRoles.titleCompact.copyWith(
                    fontWeight: FontWeight.w500,
                    color: colorScheme.secondary,
                  ),
                ),
              ],
            ),
          ],
          const SizedBox(height: 8),
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text(
                context.l10n.auctionBidCountLabel,
                style: context.typeRoles.labelMicro.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
              Text(
                '${auction.bidCount}',
                style: context.typeRoles.titleCompact.copyWith(
                  fontWeight: FontWeight.w500,
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
