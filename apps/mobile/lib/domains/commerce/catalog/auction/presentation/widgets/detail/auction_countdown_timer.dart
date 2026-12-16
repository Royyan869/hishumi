/// Auction Countdown Timer
///
/// Shows remaining time for an auction.
///
/// CANONICAL COUNTDOWN (Owner-final):
/// - Open runs (active/scheduled) and the settlement deadline are rendered by
///   the shared [AuctionCountdown] core: `DD:HH:MM:SS`, one-second ticks,
///   canonical urgency, and the single zero rule (`00:00:00:00` + `Berakhir`).
/// - `scheduled` counts to `start_at`; `active` counts to `end_at`;
///   `waiting_settlement` counts to the derived settlement deadline
///   (`end_at + 24h`).
/// - Time is PRESENTATION ONLY. Backend status remains the business authority;
///   reaching zero never changes auction state by itself.
library;

import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/shared/utils/wib_time.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart';

/// Countdown/status card for the auction detail page.
///
/// Also the SINGLE winner/status authority for non-active states: renders
/// the personal final result for losing bidders on ended runs, the winner
/// claim card, and the generic no-sale / cancelled states.
class AuctionCountdownTimer extends StatelessWidget {
  final Auction auction;
  final String? currentUserId;

  /// Optional: the current user's highest bid amount on this auction, for
  /// the personal final-result card. Null when unknown or viewer has no bid.
  final int? userHighestBid;

  /// Fired at most once per countdown cycle with the target that reached zero.
  /// The detail page uses it to refresh authoritative status once per target.
  final ValueChanged<DateTime>? onCountdownReachedZero;

  /// Injectable clock for deterministic tests. Defaults to wall-clock time.
  final DateTime Function()? now;

  const AuctionCountdownTimer({
    super.key,
    required this.auction,
    this.currentUserId,
    this.userHighestBid,
    this.onCountdownReachedZero,
    this.now,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    // Open lifecycle states are pure countdowns. One canonical widget owns the
    // target, label, format, urgency and zero behavior.
    if (auction.status == AuctionStatus.active ||
        auction.status == AuctionStatus.scheduled) {
      final isScheduled = auction.status == AuctionStatus.scheduled;
      final target = isScheduled ? auction.startTime : auction.endTime;
      return AuctionCountdown(
        target: target,
        label: isScheduled
            ? context.l10n.auctionCountdownStartsIn
            : context.l10n.auctionCountdownEndsIn,
        endedLabel: isScheduled
            ? context.l10n.auctionCountdownStarted
            : context.l10n.auctionStatusEnded,
        now: now,
        onReachedZero: _reachedZero(target),
        builder: (context, snapshot) =>
            _buildCountdownBanner(context, scheme, snapshot, isScheduled),
      );
    }

    return _buildStatusBanner(context, scheme, _getDisplay(context, scheme));
  }

  VoidCallback? _reachedZero(DateTime target) {
    final callback = onCountdownReachedZero;
    if (callback == null) return null;
    return () => callback(target);
  }

  Color _urgencyColor(
    BuildContext context,
    ColorScheme scheme,
    AuctionCountdownUrgency urgency,
  ) {
    switch (urgency) {
      case AuctionCountdownUrgency.critical:
        return scheme.error;
      case AuctionCountdownUrgency.warning:
        return context.statusColors.warning;
      case AuctionCountdownUrgency.normal:
        return scheme.onSurface;
    }
  }

  /// Countdown banner for active/scheduled runs.
  Widget _buildCountdownBanner(
    BuildContext context,
    ColorScheme scheme,
    AuctionCountdownSnapshot snapshot,
    bool isScheduled,
  ) {
    return Container(
      color: isScheduled
          ? scheme.secondary.withValues(alpha: 0.12)
          : scheme.surface,
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p16,
        vertical: AppMetrics.p12,
      ),
      child: Row(
        children: [
          Icon(
            isScheduled ? Icons.schedule : Icons.access_time,
            size: AppIconSize.action,
            color: isScheduled ? scheme.secondary : scheme.onSurfaceVariant,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  snapshot.label,
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: isScheduled
                        ? FontWeight.w500
                        : FontWeight.normal,
                    color: scheme.onSurface,
                  ),
                ),
                if (isScheduled) ...[
                  const SizedBox(height: 2),
                  Text(
                    WibTime.formatDateTime(auction.startTime),
                    style: context.typeRoles.labelMicro.copyWith(
                      color: scheme.onSurface.withValues(alpha: 0.8),
                    ),
                  ),
                ],
              ],
            ),
          ),
          Text(
            snapshot.time,
            style: context.typeRoles.titleCompact.copyWith(
              fontWeight: FontWeight.bold,
              color: _urgencyColor(context, scheme, snapshot.urgency),
            ),
          ),
        ],
      ),
    );
  }

  /// Status banner for terminal/claim states. The waiting-settlement winner
  /// card embeds the same canonical countdown for its derived deadline.
  Widget _buildStatusBanner(
    BuildContext context,
    ColorScheme scheme,
    _TimerDisplay display,
  ) {
    return Container(
      color: display.backgroundColor,
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p16,
        vertical: AppMetrics.p12,
      ),
      child: Row(
        children: [
          Icon(
            display.icon,
            size: AppIconSize.action,
            color: display.iconColor,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  display.label,
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: display.fontWeight,
                    color: display.textColor,
                  ),
                ),
                if (display.countdownTarget != null) ...[
                  const SizedBox(height: 2),
                  AuctionCountdown(
                    target: display.countdownTarget!,
                    label: display.countdownLabel!,
                    endedLabel: context.l10n.auctionStatusEnded,
                    now: now,
                    onReachedZero: _reachedZero(display.countdownTarget!),
                    builder: (context, snapshot) => Text(
                      '${snapshot.label} ${snapshot.time}',
                      style: context.typeRoles.labelMicro.copyWith(
                        color: _urgencyColor(context, scheme, snapshot.urgency),
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ),
                ],
                if (display.subtitle.isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    display.subtitle,
                    style: context.typeRoles.labelMicro.copyWith(
                      color: display.textColor.withValues(alpha: 0.8),
                    ),
                  ),
                ],
                if (display.detail.isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    display.detail,
                    style: context.typeRoles.labelMicro.copyWith(
                      color: display.textColor.withValues(alpha: 0.8),
                      fontWeight: FontWeight.w500,
                    ),
                  ),
                ],
                if (display.warning != null) ...[
                  const SizedBox(height: 4),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Icon(
                        Icons.warning_amber_rounded,
                        size: AppIconSize.inlineGlyph,
                        color: context.statusColors.warning,
                      ),
                      const SizedBox(width: 4),
                      Expanded(
                        child: Text(
                          display.warning!,
                          style: context.typeRoles.labelMicro.copyWith(
                            color: context.statusColors.warning,
                            fontWeight: FontWeight.w500,
                          ),
                        ),
                      ),
                    ],
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }

  _TimerDisplay _getDisplay(BuildContext context, ColorScheme scheme) {
    // Cancelled auction
    if (auction.status == AuctionStatus.cancelled) {
      return _TimerDisplay(
        label: context.l10n.auctionMainActionCancelled,
        subtitle: context.l10n.auctionCancelledBody,
        icon: Icons.cancel,
        iconColor: scheme.onSurfaceVariant,
        textColor: scheme.onSurface,
        backgroundColor: scheme.surfaceContainerHighest,
        fontWeight: FontWeight.w500,
      );
    }

    // Waiting for Settlement - winner must complete purchase
    if (auction.status == AuctionStatus.waitingSettlement) {
      // Only show if current user is the winner
      if (currentUserId != null && auction.isUserWinner(currentUserId!)) {
        // Canonical deadline derivation: end_at + 24h (backend
        // Auction.SettlementDeadline()). Non-null by definition.
        final deadline = auction.settlementDeadline;

        return _TimerDisplay(
          label: context.l10n.auctionWinnerTitleTrophy,
          countdownTarget: deadline,
          countdownLabel: context.l10n.auctionMustSettleWithin,
          // Single winner card: amount + absolute deadline preserved from the
          // retired winner banners. Same canonical facts (currentBid,
          // settlementDeadline = end_at + 24h, rendered in WIB) —
          // no new derivation, no new authority.
          detail: context.l10n.auctionWinnerDetail(
            CurrencyUtils.formatInt(auction.currentBid.round()),
            WibTime.formatDateTime(deadline),
          ),
          // Consequence warning preserved from the retired settlement banner.
          warning: context.l10n.auctionWinnerWarning,
          icon: Icons.emoji_events,
          iconColor: context.statusColors.warning,
          textColor: scheme.onSurface,
          backgroundColor: context.statusColors.warning.withValues(alpha: 0.12),
          fontWeight: FontWeight.bold,
        );
      }

      // Non-winner view
      return _TimerDisplay(
        label: context.l10n.paymentStatusPending,
        subtitle: context.l10n.auctionWinnerPaying,
        icon: Icons.access_time,
        iconColor: context.statusColors.warning,
        textColor: scheme.onSurface,
        backgroundColor: context.statusColors.warning.withValues(alpha: 0.12),
        fontWeight: FontWeight.w500,
      );
    }

    // Auction has ended — the outcome comes from settlementMethod, not from the
    // winner id (a settled Buy Now has no winner). A settlement failure no
    // longer returns the run to a draft: it auto-reschedules to `scheduled`
    // (handled by the status branches above).
    if (auction.status == AuctionStatus.ended) {
      // Current user won the bid.
      if (currentUserId != null && auction.isUserWinner(currentUserId!)) {
        final winningBid = auction.currentBid;
        return _TimerDisplay(
          label: context.l10n.auctionWinnerTitle,
          subtitle: context.l10n.auctionWinnerAmountBody(
            CurrencyUtils.formatInt(winningBid.round()),
          ),
          icon: Icons.emoji_events,
          iconColor: context.statusColors.success,
          textColor: scheme.onSurface,
          backgroundColor: context.statusColors.success.withValues(alpha: 0.12),
          fontWeight: FontWeight.bold,
        );
      }

      // Personal final result for a bidder who did not win a sold run.
      // Rank comes from the backend wire (viewer_rank) — never recomputed
      // client-side. Shown for both bid-win and Buy Now sales: the viewer
      // had a bid standing, the run concluded as a sale, they are not the
      // bid winner.
      //
      // Final price authority follows the settlement method:
      //   bid_win → currentBid (the winning bid)
      //   buy_now → buyNowPrice (BeginBuyNowCommitment never rewrites
      //             currentBid, which still holds the last accepted bid)
      // Rank is shown ONLY for bid-win: a Buy Now sale is not won by the
      // top bidder, so "Peringkat kamu" would misattribute the outcome.
      if (auction.isSold && auction.viewerRank != null) {
        final isBuyNow =
            auction.settlementMethod == AuctionSettlementMethod.buyNow;
        final finalPrice = isBuyNow
            ? (auction.buyNowPrice ?? auction.currentBid)
            : auction.currentBid;
        final bidPart = userHighestBid != null
            ? '${context.l10n.auctionYourBidShort(CurrencyUtils.formatInt(userHighestBid!))} · '
            : '';
        final rankPart = isBuyNow
            ? ''
            : context.l10n.auctionFinalRankSuffix(auction.viewerRank!);
        return _TimerDisplay(
          label: context.l10n.auctionEndedLabel,
          subtitle:
              '$bidPart'
              '${context.l10n.auctionFinalPriceLine(CurrencyUtils.formatInt(finalPrice.round()))}'
              '$rankPart',
          icon: Icons.info_outline,
          iconColor: scheme.onSurfaceVariant,
          textColor: scheme.onSurface,
          backgroundColor: scheme.surfaceContainerHighest,
          fontWeight: FontWeight.w500,
        );
      }

      // Sold to someone else (bid-win OR Buy Now) — generic viewer (no rank).
      if (auction.isSold) {
        return _TimerDisplay(
          label: context.l10n.auctionEndedSoldTitle,
          subtitle: context.l10n.auctionEndedSoldBody,
          icon: Icons.check_circle,
          iconColor: scheme.onSurfaceVariant,
          textColor: scheme.onSurface,
          backgroundColor: scheme.surfaceContainerHighest,
          fontWeight: FontWeight.w500,
        );
      }

      // Ended without a sale.
      return _TimerDisplay(
        label: context.l10n.auctionEndedNoWinnerTitle,
        subtitle: context.l10n.auctionEndedNoWinnerBody,
        icon: Icons.info,
        iconColor: scheme.onSurfaceVariant,
        textColor: scheme.onSurface,
        backgroundColor: scheme.surfaceContainerHighest,
        fontWeight: FontWeight.w500,
      );
    }

    // Lapsed — never went live (seller market authority expired first).
    // Terminal, so there is nothing to count down.
    if (auction.status == AuctionStatus.lapsed) {
      return _TimerDisplay(
        label: context.l10n.auctionLapsedTitle,
        subtitle: context.l10n.auctionLapsedBody,
        icon: Icons.info_outline,
        iconColor: scheme.onSurfaceVariant,
        textColor: scheme.onSurface,
        backgroundColor: scheme.surfaceContainerHighest,
        fontWeight: FontWeight.w500,
      );
    }

    // Defensive fallback for a non-canonical status.
    return _TimerDisplay(
      label: context.l10n.auctionEndedTitle,
      subtitle: '',
      icon: Icons.info_outline,
      iconColor: scheme.onSurfaceVariant,
      textColor: scheme.onSurface,
      backgroundColor: scheme.surfaceContainerHighest,
      fontWeight: FontWeight.w500,
    );
  }
}

class _TimerDisplay {
  final String label;
  final String subtitle;

  /// Extra fact line (e.g. winning amount + absolute deadline on the winner
  /// card). Empty for every other state.
  final String detail;

  /// Consequence warning line (e.g. BNR trust consequence on the winner
  /// card). Null when the state carries no warning.
  final String? warning;

  /// Settlement deadline rendered by the canonical countdown when this state
  /// owns a live countdown. Null for terminal states.
  final DateTime? countdownTarget;

  /// Context label for [countdownTarget].
  final String? countdownLabel;

  final IconData icon;
  final Color iconColor;
  final Color textColor;
  final Color backgroundColor;
  final FontWeight fontWeight;

  const _TimerDisplay({
    required this.label,
    this.subtitle = '',
    this.detail = '',
    this.warning,
    this.countdownTarget,
    this.countdownLabel,
    required this.icon,
    required this.iconColor,
    required this.textColor,
    required this.backgroundColor,
    required this.fontWeight,
  });
}
