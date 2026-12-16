import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';

/// Widget to display extra info for search results
///
/// AUCTION RICHNESS ACTIVATION (renderer-only, no schema change):
/// For [SearchResultType.auction] rows, surfaces metadata that the
/// repository mapper already preserves but no consumer reads:
///   - status   → "Live" / "Soon" / "Ended" badge
///   - bidCount → small gavel chip when > 0
///   - currentBid (existence) → "Bid Rp X" vs "Start Rp X" prefix
///   - startAt/endAt → canonical DD:HH:MM:SS countdown for scheduled/active
/// All auction reads are gated on [SearchResult.type] == auction —
/// forSales, users, and content rows are unchanged.
class SearchResultExtraInfo extends StatelessWidget {
  final SearchResult result;

  /// Injectable clock for deterministic tests. Defaults to wall-clock time.
  final DateTime Function()? now;

  const SearchResultExtraInfo({super.key, required this.result, this.now});

  bool get _isAuction => result.type == SearchResultType.auction;

  /// Check if result has extra info to display
  bool get hasExtraInfo {
    if (result.metadata.containsKey('price')) return true;
    if (result.metadata.containsKey('likesCount')) return true;
    if (result.metadata.containsKey('commentsCount')) return true;
    if (_isAuction) {
      if (_auctionHasStatus) return true;
      if (_auctionBidCount() > 0) return true;
      if (_auctionCountdownTarget != null) return true;
    }
    return false;
  }

  bool get _auctionHasStatus => const {
    'active',
    'scheduled',
    'ended',
  }.contains(result.metadata['status']);

  String? _auctionStatusLabel(AppLocalizations l10n) {
    final status = result.metadata['status'];
    if (status is! String) return null;
    switch (status) {
      case 'active':
        return l10n.searchAuctionBadgeLive;
      case 'scheduled':
        return l10n.searchAuctionBadgeSoon;
      case 'ended':
        return l10n.searchAuctionBadgeEnded;
      default:
        return null;
    }
  }

  Color _auctionStatusColor(BuildContext context) {
    switch (result.metadata['status']) {
      case 'active':
        return context.statusColors.success;
      case 'scheduled':
        return context.statusColors.warning;
      case 'ended':
      default:
        return Theme.of(context).colorScheme.onSurfaceVariant;
    }
  }

  int _auctionBidCount() {
    final raw = result.metadata['bidCount'];
    if (raw is int) return raw;
    if (raw is num) return raw.toInt();
    return 0;
  }

  /// Canonical countdown for an open auction row.
  ///
  /// Active counts to `endAt`; scheduled counts to `startAt`. Presentation-only:
  /// backend status remains authoritative. Null when the row is not an auction,
  /// its status owns no countdown, or the target is missing/unparseable — a
  /// scheduled row NEVER falls back to `endAt`, and malformed metadata never
  /// throws.
  ({DateTime target, bool isScheduled})? get _auctionCountdownTarget {
    if (!_isAuction) return null;
    final status = result.metadata['status'];
    final String? field = switch (status) {
      'active' => 'endAt',
      'scheduled' => 'startAt',
      _ => null,
    };
    if (field == null) return null;
    final raw = result.metadata[field];
    if (raw is! String) return null;
    final target = DateTime.tryParse(raw);
    if (target == null) return null;
    return (target: target, isScheduled: status == 'scheduled');
  }

  Color _countdownColor(BuildContext context, AuctionCountdownUrgency urgency) {
    switch (urgency) {
      case AuctionCountdownUrgency.critical:
        return Theme.of(context).colorScheme.error;
      case AuctionCountdownUrgency.warning:
        return context.statusColors.warning;
      case AuctionCountdownUrgency.normal:
        return Theme.of(context).colorScheme.onSurfaceVariant;
    }
  }

  String _priceLabel(AppLocalizations l10n, num price) {
    // Same money authority as the projection cards: CurrencyUtils owns the
    // Rupiah envelope; a search row never invents its own format.
    final formatted = CurrencyUtils.formatInt(price.toInt());
    if (!_isAuction) return formatted;
    return result.metadata['currentBid'] != null
        ? l10n.searchAuctionBidPrice(formatted)
        : l10n.searchAuctionStartPrice(formatted);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final price = result.metadata['price'] as num?;
    final likesCount = result.metadata['likesCount'] as int?;
    final commentsCount = result.metadata['commentsCount'] as int?;
    final auctionStatusLabel = _isAuction ? _auctionStatusLabel(l10n) : null;
    final countdown = _auctionCountdownTarget;
    final bidCount = _isAuction ? _auctionBidCount() : 0;

    // Wrap (not Row) so multi-chip auction rows reflow on narrow widths
    // instead of horizontally overflowing. Single-chip forSale rows and
    // 0-2-chip user/content rows render identically to the prior Row
    // because they fit on one line.
    return Wrap(
      spacing: 8,
      runSpacing: 4,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        if (price != null)
          _buildInfoChip(
            context,
            _priceLabel(l10n, price),
            context.statusColors.success,
          ),
        if (auctionStatusLabel != null)
          _buildInfoChip(
            context,
            auctionStatusLabel,
            _auctionStatusColor(context),
          ),
        if (countdown != null)
          FittedBox(
            fit: BoxFit.scaleDown,
            child: AuctionCountdown(
              target: countdown.target,
              label: countdown.isScheduled
                  ? l10n.auctionCountdownStartsIn
                  : l10n.auctionTimeLeft,
              endedLabel: countdown.isScheduled
                  ? l10n.auctionCountdownStarted
                  : l10n.auctionStatusEnded,
              now: now,
              builder: (context, snapshot) => _buildInfoChip(
                context,
                // Active keeps the compact time-only chip while running.
                // Scheduled always carries its context label. Both show the
                // zero label at zero, e.g. "Dimulai 00:00:00:00".
                countdown.isScheduled || snapshot.hasEnded
                    ? '${snapshot.label} ${snapshot.time}'
                    : snapshot.time,
                _countdownColor(context, snapshot.urgency),
              ),
            ),
          ),
        if (_isAuction && bidCount > 0)
          _buildSmallInfo(context, Icons.gavel, bidCount.toString()),
        if (likesCount != null)
          _buildSmallInfo(context, Icons.favorite, likesCount.toString()),
        if (commentsCount != null)
          _buildSmallInfo(context, Icons.comment, commentsCount.toString()),
      ],
    );
  }

  Widget _buildInfoChip(BuildContext context, String text, Color color) {
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p8,
        vertical: AppMetrics.p4,
      ),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.15),
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Text(
        text,
        style: context.typeRoles.labelMicro.copyWith(
          fontWeight: FontWeight.w600,
          color: color,
        ),
      ),
    );
  }

  Widget _buildSmallInfo(BuildContext context, IconData icon, String text) {
    final scheme = Theme.of(context).colorScheme;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(
          icon,
          size: AppIconSize.inlineGlyph,
          color: scheme.onSurfaceVariant,
        ),
        const SizedBox(width: 2),
        Text(
          text,
          style: context.typeRoles.labelMicro.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }
}
