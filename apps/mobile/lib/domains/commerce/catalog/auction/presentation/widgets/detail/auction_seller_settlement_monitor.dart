/// Seller Settlement Monitor
///
/// Shows seller the auction winner info and settlement status after auction ends
library;

import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart';

/// Settlement status for seller display.
///
/// The monitor renders only for a COMMITTED settlement: awaiting the buyer's
/// payment (waiting_settlement) or a completed sale (ended + settlement_method).
/// A settlement failure auto-reschedules the auction to `scheduled`, where the
/// monitor hides itself.
enum SellerSettlementStatus {
  /// Waiting for winner to complete payment
  waitingSettlement,

  /// Winner has claimed/paid
  claimed,
}

/// Widget that displays auction winner information and settlement status for sellers
class AuctionSellerSettlementMonitor extends StatefulWidget {
  final Auction auction;
  final String currentUserId;

  /// Fired at most once per countdown cycle with the deadline that reached
  /// zero. The detail page uses it to refresh authoritative status once.
  final ValueChanged<DateTime>? onCountdownReachedZero;

  /// Injectable clock for deterministic tests. Defaults to wall-clock time.
  final DateTime Function()? now;

  const AuctionSellerSettlementMonitor({
    super.key,
    required this.auction,
    required this.currentUserId,
    this.onCountdownReachedZero,
    this.now,
  });

  @override
  State<AuctionSellerSettlementMonitor> createState() =>
      _AuctionSellerSettlementMonitorState();
}

class _AuctionSellerSettlementMonitorState
    extends State<AuctionSellerSettlementMonitor> {
  late SellerSettlementStatus _settlementStatus;

  @override
  void initState() {
    super.initState();
    _settlementStatus = _determineSettlementStatus();
  }

  @override
  void didUpdateWidget(AuctionSellerSettlementMonitor oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.auction.status != widget.auction.status) {
      setState(() {
        _settlementStatus = _determineSettlementStatus();
      });
    }
  }

  SellerSettlementStatus _determineSettlementStatus() {
    // waiting_settlement => awaiting the buyer's payment. Any other state that
    // reaches this monitor is a concluded settlement (ended + committed
    // settlement_method), i.e. already paid.
    if (widget.auction.isAwaitingPayment) {
      return SellerSettlementStatus.waitingSettlement;
    }
    return SellerSettlementStatus.claimed;
  }

  bool get _isSeller =>
      widget.currentUserId.isNotEmpty &&
      widget.currentUserId == widget.auction.sellerId;

  @override
  Widget build(BuildContext context) {
    // Seller-only, and only for a committed settlement (awaiting payment or a
    // completed sale). Never for an open run, an ended-without-sale run, or a
    // cancelled/lapsed run.
    if (!_isSeller) return const SizedBox.shrink();
    if (!widget.auction.isAwaitingPayment && !widget.auction.isSold) {
      return const SizedBox.shrink();
    }

    return Container(
      margin: const EdgeInsets.fromLTRB(
        AppMetrics.p16,
        AppMetrics.p12,
        AppMetrics.p16,
        AppMetrics.p12,
      ),
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: _getStatusBackgroundColor(),
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: _getStatusBorderColor(), width: 1),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Status header
          _buildStatusHeader(context),
          const SizedBox(height: 12),

          // Winner info
          _buildWinnerInfo(context),
          const SizedBox(height: 12),

          // Status-specific content
          _buildStatusPost(context),
        ],
      ),
    );
  }

  Widget _buildStatusHeader(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Row(
      children: [
        Container(
          padding: const EdgeInsets.all(AppMetrics.p8),
          decoration: BoxDecoration(
            color: _getStatusIconColor().withValues(alpha: 0.15),
            shape: BoxShape.circle,
          ),
          child: Icon(
            _getStatusIcon(),
            color: _getStatusIconColor(),
            size: AppIconSize.action,
          ),
        ),
        const SizedBox(width: 12),
        Expanded(
          child: Text(
            _getStatusTitle(),
            style: context.typeRoles.titleCompact.copyWith(
              fontWeight: FontWeight.w600,
              color: colorScheme.onSurface,
            ),
          ),
        ),
      ],
    );
  }

  Widget _buildWinnerInfo(BuildContext context) {
    // The counterparty is method-aware: a settled Buy Now has a buyer, not a
    // bid winner. Identities are not exposed on this public surface, so a
    // generic label stands in (as before) — but the label must be honest.
    final isBuyNow =
        widget.auction.settlementMethod == AuctionSettlementMethod.buyNow;
    final counterpartyLabel = isBuyNow
        ? context.l10n.buyer
        : context.l10n.auctionWinnerLabel;
    final amountLabel = isBuyNow
        ? context.l10n.auctionSettlementBuyPrice
        : context.l10n.auctionSettlementBid;
    final amount = isBuyNow
        ? (widget.auction.buyNowPrice ?? widget.auction.currentBid)
        : widget.auction.currentBid;
    final colorScheme = Theme.of(context).colorScheme;

    return Container(
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            '$counterpartyLabel:',
            style: context.typeRoles.labelMicro.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 4),
          Text(
            counterpartyLabel,
            style: context.typeRoles.titleCompact.copyWith(
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 8),
          Text(
            '$amountLabel: ${CurrencyUtils.formatInt(amount.round())}',
            style: context.typeRoles.bodyDense.copyWith(
              color: colorScheme.onSurfaceVariant,
              fontWeight: FontWeight.w500,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildStatusPost(BuildContext context) {
    switch (_settlementStatus) {
      case SellerSettlementStatus.waitingSettlement:
        return _buildWaitingSettlementPost(context);
      case SellerSettlementStatus.claimed:
        return _buildClaimedPost(context);
    }
  }

  Widget _buildWaitingSettlementPost(BuildContext context) {
    // Canonical deadline derivation: end_at + 24h (backend
    // Auction.SettlementDeadline()). Non-null by definition.
    final deadline = widget.auction.settlementDeadline;
    final colorScheme = Theme.of(context).colorScheme;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          widget.auction.settlementMethod == AuctionSettlementMethod.buyNow
              ? context.l10n.auctionWaitingPaymentFromBuyer
              : context.l10n.auctionWaitingPaymentFromWinner,
          style: context.typeRoles.bodyDense.copyWith(
            color: colorScheme.onSurface,
          ),
        ),
        const SizedBox(height: 8),
        Row(
          children: [
            Icon(
              Icons.schedule,
              size: AppIconSize.inlineGlyph,
              color: colorScheme.onSurfaceVariant,
            ),
            const SizedBox(width: 4),
            Text(
              context.l10n.auctionSettleBeforeLabel,
              style: context.typeRoles.labelMicro.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
            ),
          ],
        ),
        const SizedBox(height: 4),
        _buildCountdown(deadline),
      ],
    );
  }

  Widget _buildClaimedPost(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          context.l10n.auctionPaymentInProgress,
          style: context.typeRoles.bodyDense.copyWith(
            color: colorScheme.onSurface,
          ),
        ),
        const SizedBox(height: 12),
        // TODO: Add link to order when order_id is available
        // This requires backend to return order_id in auction response
        // or a separate API to get order info for auction
        Container(
          width: double.infinity,
          padding: const EdgeInsets.symmetric(vertical: AppMetrics.p12),
          decoration: BoxDecoration(
            color: _getStatusIconColor().withValues(alpha: 0.12),
            borderRadius: BorderRadius.circular(AppShape.r8),
          ),
          child: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Icon(
                Icons.receipt_long,
                size: AppIconSize.inlineGlyph,
                color: colorScheme.onSurface,
              ),
              const SizedBox(width: 8),
              Text(
                context.l10n.paymentResultViewOrder,
                style: context.typeRoles.bodyDense.copyWith(
                  fontWeight: FontWeight.w500,
                  color: colorScheme.onSurface,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildCountdown(DateTime deadline) {
    return AuctionCountdown(
      target: deadline,
      label: context.l10n.auctionTimeLeftShort,
      endedLabel: context.l10n.auctionStatusEnded,
      now: widget.now,
      onReachedZero: widget.onCountdownReachedZero == null
          ? null
          : () => widget.onCountdownReachedZero!(deadline),
      builder: (context, snapshot) {
        final timeColor = _urgencyColor(context, snapshot.urgency);
        // Running: "01:02:03:04 tersisa". At zero: "Berakhir 00:00:00:00".
        final text = snapshot.hasEnded
            ? '${snapshot.label} ${snapshot.time}'
            : '${snapshot.time} ${snapshot.label}';
        return Row(
          children: [
            Icon(
              Icons.access_time,
              size: AppIconSize.inlineGlyph,
              color: timeColor,
            ),
            const SizedBox(width: 4),
            Text(
              text,
              style: context.typeRoles.bodyDense.copyWith(
                fontWeight: FontWeight.w600,
                color: timeColor,
              ),
            ),
          ],
        );
      },
    );
  }

  Color _urgencyColor(BuildContext context, AuctionCountdownUrgency urgency) {
    switch (urgency) {
      case AuctionCountdownUrgency.critical:
        return Theme.of(context).colorScheme.error;
      case AuctionCountdownUrgency.warning:
        return context.statusColors.warning;
      case AuctionCountdownUrgency.normal:
        return Theme.of(context).colorScheme.onSurface;
    }
  }

  // Status-based styling helpers.
  //
  // Semantic tones (warning/success) have no scheme role, so they stay
  // palette authority; all body text uses scheme ink so it stays readable
  // in both modes. No light-only hex, no local brightness branch.
  Color _getStatusBackgroundColor() {
    switch (_settlementStatus) {
      case SellerSettlementStatus.waitingSettlement:
        return context.statusColors.warning.withValues(alpha: 0.12);
      case SellerSettlementStatus.claimed:
        return context.statusColors.success.withValues(alpha: 0.12);
    }
  }

  Color _getStatusBorderColor() {
    switch (_settlementStatus) {
      case SellerSettlementStatus.waitingSettlement:
        return context.statusColors.warning.withValues(alpha: 0.3);
      case SellerSettlementStatus.claimed:
        return context.statusColors.success.withValues(alpha: 0.3);
    }
  }

  Color _getStatusIconColor() {
    switch (_settlementStatus) {
      case SellerSettlementStatus.waitingSettlement:
        return context.statusColors.warning;
      case SellerSettlementStatus.claimed:
        return context.statusColors.success;
    }
  }

  IconData _getStatusIcon() {
    switch (_settlementStatus) {
      case SellerSettlementStatus.waitingSettlement:
        return Icons.schedule;
      case SellerSettlementStatus.claimed:
        return Icons.check_circle;
    }
  }

  String _getStatusTitle() {
    switch (_settlementStatus) {
      case SellerSettlementStatus.waitingSettlement:
        return context.l10n.paymentStatusPending;
      case SellerSettlementStatus.claimed:
        return context.l10n.auctionPaymentProcessed;
    }
  }
}
