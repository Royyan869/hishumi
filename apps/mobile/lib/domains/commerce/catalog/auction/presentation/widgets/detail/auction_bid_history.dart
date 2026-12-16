/// Auction Bid History
///
/// Shows list of bids for the auction.
/// Bidder identity is redacted when [AuctionBid.bidderLifecycle] is
/// degraded (unavailable/removed), providing parity with other seller/
/// bidder identity surfaces (E8.4).
library;

import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_bid.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/presentation/labels/content_lifecycle_labels.dart';
import 'package:hishumi/shared/widgets/profile_avatar.dart';
import 'package:hishumi/shared/widgets/verified_badge.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_primitives.dart';

/// Bid history widget for auction detail
class AuctionBidHistory extends StatelessWidget {
  final List<AuctionBid> bids;

  /// Canonical TRUE total bid count from the auction wire (`bid_count`). The
  /// [bids] list is bounded by its own page limit and must never be used as the
  /// displayed total.
  final int totalBids;

  const AuctionBidHistory({
    super.key,
    required this.bids,
    required this.totalBids,
  });

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    // CANONICAL SECTION FRAME — same card language as the ForSale detail.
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
          Text(
            context.l10n.auctionBidHistoryTitle(totalBids),
            style: context.typeRoles.titleSection.copyWith(
              fontWeight: FontWeight.bold,
            ),
          ),
          const SizedBox(height: 12),
          if (bids.isEmpty)
            Text(
              context.l10n.auctionBidHistoryEmpty,
              style: TextStyle(color: colorScheme.onSurfaceVariant),
            )
          else
            ListView.separated(
              shrinkWrap: true,
              physics: const NeverScrollableScrollPhysics(),
              itemCount: bids.length,
              separatorBuilder: (_, _) => const Divider(height: 1),
              itemBuilder: (context, index) {
                final bid = bids[index];
                final lifecycle = ContentLifecycleParse.fromWire(
                  bid.bidderLifecycle,
                );
                final isDegraded = lifecycle.isDegraded;
                final hasName = bid.bidderUsername.isNotEmpty && !isDegraded;
                final displayName = isDegraded
                    ? contentLifecycleRedactionLabel(context.l10n, lifecycle)
                    : (bid.bidderUsername.isNotEmpty
                          ? '@${bid.bidderUsername}'
                          : null);
                return ListTile(
                  dense: true,
                  leading: ProfileAvatar(
                    userId: bid.bidderId,
                    size: 32,
                    imageUrl: (hasName && bid.bidderAvatarUrl != null)
                        ? bid.bidderAvatarUrl
                        : null,
                  ),
                  title: displayName != null
                      ? Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Flexible(
                              child: Text(
                                displayName,
                                style: isDegraded
                                    ? const TextStyle(
                                        fontStyle: FontStyle.italic,
                                      )
                                    : null,
                              ),
                            ),
                            if (!isDegraded && bid.bidderIsKycVerified) ...[
                              const SizedBox(width: 4),
                              const VerifiedBadge(),
                            ],
                          ],
                        )
                      : null,
                  trailing: Text(
                    CurrencyUtils.formatInt(bid.amount.round()),
                    style: TextStyle(
                      fontWeight: FontWeight.bold,
                      color: context.statusColors.success,
                    ),
                  ),
                );
              },
            ),
        ],
      ),
    );
  }
}
