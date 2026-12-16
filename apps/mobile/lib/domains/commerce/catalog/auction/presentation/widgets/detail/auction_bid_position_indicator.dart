/// Auction Bid Position Indicator
///
/// Shows user's current bid position in the auction (live runs only).
/// - Leading: User's bid is currently the highest (temporary standing).
/// - Outbid: Someone else has a higher bid (temporary standing, actionable).
/// - No bid: User hasn't placed any bid yet.
///
/// Position and rank come from backend wire fields (`current_winner_id`,
/// `viewer_rank`) — never computed from client bid history.
library;

import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_bid.dart';

/// Bid position status on an open run.
enum BidPosition {
  /// User's bid is the current highest (temporary standing).
  leading,

  /// Someone else has a higher bid (temporary standing).
  outbid,

  /// User hasn't placed any bid yet.
  noBid,
}

/// Bid position indicator widget.
///
/// Live bidder positions only (leading / outbid / noBid on an open run).
/// Terminal states (waiting_settlement / ended / ...) render NOTHING here:
/// [AuctionCountdownTimer] is the single winner/status authority for those
/// states, so this widget must never present a second winner card.
class AuctionBidPositionIndicator extends StatelessWidget {
  final Auction auction;
  final List<AuctionBid> userBids;
  final String currentUserId;
  final VoidCallback? onBidAgain;

  const AuctionBidPositionIndicator({
    super.key,
    required this.auction,
    required this.userBids,
    required this.currentUserId,
    this.onBidAgain,
  });

  /// Determine user's bid position on an open run. Only reached when the
  /// auction is active — the build gate shrinks every other lifecycle state.
  ///
  /// Authority: backend `current_winner_id` (leading) and presence of any
  /// user bid (noBid vs outbid). Rank display uses backend `viewer_rank`.
  BidPosition get _bidPosition {
    if (userBids.isEmpty && auction.viewerRank == null) {
      return BidPosition.noBid;
    }
    if (auction.winnerId == currentUserId) {
      return BidPosition.leading;
    }
    return BidPosition.outbid;
  }

  /// Display copy and tones for the current position.
  ///
  /// Tones come from the scheme authority (semantic palette only where the
  /// scheme has no role: success/warning). Text on tinted fills uses the
  /// display color derived from those same tokens via alpha — no light-only
  /// hex, no local brightness branch.
  ///
  /// Copy reflects LIVE standing only — never final win/lose language while
  /// the auction is still active.
  _BidPositionDisplay _display(BuildContext context, ColorScheme scheme) {
    switch (_bidPosition) {
      case BidPosition.leading:
        return _BidPositionDisplay(
          label: context.l10n.auctionLeaderLabel,
          icon: Icons.emoji_events,
          color: context.statusColors.success,
          backgroundColor: context.statusColors.success.withValues(alpha: 0.12),
          message: auction.viewerRank == 1
              ? context.l10n.auctionLeaderRankOneMessage
              : context.l10n.auctionLeaderMessage,
        );
      case BidPosition.outbid:
        final rank = auction.viewerRank;
        return _BidPositionDisplay(
          label: rank != null
              ? context.l10n.auctionOutbidRank(rank)
              : context.l10n.auctionOutbidMessage,
          icon: Icons.trending_up,
          color: scheme.error,
          backgroundColor: scheme.error.withValues(alpha: 0.12),
          message: context.l10n.auctionOutbidHighest(
            CurrencyUtils.formatInt(auction.currentBid.round()),
          ),
          isOutbid: true,
        );
      case BidPosition.noBid:
        return _BidPositionDisplay(
          label: context.l10n.auctionNoBidLabel,
          icon: Icons.info_outline,
          color: scheme.onSurfaceVariant,
          backgroundColor: scheme.surfaceContainerHighest,
          message: context.l10n.auctionNoBidMessage,
        );
    }
  }

  @override
  Widget build(BuildContext context) {
    // Live runs only: every non-active state (scheduled, waitingSettlement,
    // ended, cancelled, lapsed) renders nothing here. The countdown timer is
    // the single winner/status authority for those states.
    if (!auction.isActive) {
      return const SizedBox.shrink();
    }

    final scheme = Theme.of(context).colorScheme;
    final display = _display(context, scheme);

    // OUTBID AWARENESS: Special layout with action button
    if (display.isOutbid) {
      return _buildOutbidIndicator(context, display);
    }

    return Container(
      margin: const EdgeInsets.symmetric(horizontal: AppMetrics.p16),
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: display.backgroundColor,
        borderRadius: BorderRadius.circular(AppShape.r8),
        border: Border.all(
          color: display.color.withValues(alpha: 0.3),
          width: 1,
        ),
      ),
      child: Row(
        children: [
          Icon(display.icon, color: display.color, size: AppIconSize.action),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  display.label,
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: FontWeight.bold,
                    color: display.color,
                  ),
                ),
                if (display.message.isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    display.message,
                    style: context.typeRoles.labelMicro.copyWith(
                      color: display.color.withValues(alpha: 0.8),
                    ),
                  ),
                ],
              ],
            ),
          ),
          // Show user's highest bid if they have one
          if (userBids.isNotEmpty) ...[
            const SizedBox(width: 12),
            Container(
              padding: const EdgeInsets.symmetric(
                horizontal: AppMetrics.p8,
                vertical: AppMetrics.p4,
              ),
              decoration: BoxDecoration(
                color: display.color.withValues(alpha: 0.15),
                borderRadius: BorderRadius.circular(AppShape.r4),
              ),
              child: Text(
                context.l10n.auctionYourBidLine(
                  CurrencyUtils.formatInt(
                    userBids
                        .map((b) => b.amount)
                        .reduce((a, b) => a > b ? a : b)
                        .round(),
                  ),
                ),
                style: context.typeRoles.labelMicro.copyWith(
                  color: display.color,
                  fontWeight: FontWeight.w500,
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }

  /// Outbid indicator with actionable button. Temporary standing only —
  /// never final-loss language while the auction is active.
  Widget _buildOutbidIndicator(
    BuildContext context,
    _BidPositionDisplay display,
  ) {
    final userHighestBid = userBids.isNotEmpty
        ? userBids.map((b) => b.amount).reduce((a, b) => a > b ? a : b)
        : 0.0;

    return Container(
      margin: const EdgeInsets.symmetric(horizontal: AppMetrics.p16),
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: display.backgroundColor,
        borderRadius: BorderRadius.circular(AppShape.r8),
        border: Border.all(
          color: display.color.withValues(alpha: 0.4),
          width: 1.5,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Container(
                padding: const EdgeInsets.all(AppMetrics.p4),
                decoration: BoxDecoration(
                  color: display.color.withValues(alpha: 0.15),
                  shape: BoxShape.circle,
                ),
                child: Icon(
                  display.icon,
                  color: display.color,
                  size: AppIconSize.action,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      display.label,
                      style: context.typeRoles.bodyDense.copyWith(
                        fontWeight: FontWeight.bold,
                        color: display.color,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      display.message,
                      style: context.typeRoles.bodyDense.copyWith(
                        color: display.color.withValues(alpha: 0.9),
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
          // Show user's bid
          if (userBids.isNotEmpty) ...[
            const SizedBox(height: 8),
            Container(
              padding: const EdgeInsets.symmetric(
                horizontal: AppMetrics.p12,
                vertical: AppMetrics.p8,
              ),
              decoration: BoxDecoration(
                color: display.color.withValues(alpha: 0.1),
                borderRadius: BorderRadius.circular(AppShape.r8),
              ),
              child: Text(
                context.l10n.auctionYourBidShort(
                  CurrencyUtils.formatInt(userHighestBid.round()),
                ),
                style: context.typeRoles.labelMicro.copyWith(
                  color: display.color.withValues(alpha: 0.8),
                  fontWeight: FontWeight.w500,
                ),
              ),
            ),
          ],
          // Action button
          const SizedBox(height: 10),
          SizedBox(
            width: double.infinity,
            child: ElevatedButton(
              onPressed: onBidAgain,
              style: ElevatedButton.styleFrom(
                backgroundColor: display.color,
                padding: const EdgeInsets.symmetric(vertical: AppMetrics.p12),
                elevation: AppElevation.none,
              ),
              child: Text(
                context.l10n.auctionBidAgain,
                style: Theme.of(
                  context,
                ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.bold),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _BidPositionDisplay {
  final String label;
  final IconData icon;
  final Color color;
  final Color backgroundColor;
  final String message;
  final bool isOutbid;

  const _BidPositionDisplay({
    required this.label,
    required this.icon,
    required this.color,
    required this.backgroundColor,
    required this.message,
    this.isOutbid = false,
  });
}
