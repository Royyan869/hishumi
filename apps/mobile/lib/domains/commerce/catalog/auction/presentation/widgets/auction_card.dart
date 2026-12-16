import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/utils/auction_status_label.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';

/// Canonical buyer-facing auction card — a THIN channel wrapper.
///
/// CANONICAL DESIGN (owner-locked): every public commerce card is one
/// `CommerceMarketplaceCardShell` inside the shared `CommerceMarketplaceGrid`
/// (2 columns). A channel may only fill slots; it may NOT re-implement the
/// frame, typography or media badge stack.
///
/// CARD CONTRACT (owner decision 2026-09-27, media law 2026-10-14) —
/// IDENTICAL to [ForSaleCard] so the promotion grid can reuse this exact
/// card for both channels:
///   media (4:5 cover — frame filled, no letterbox; countdown/status chip
///   as an OVERLAY on the media)
///   → title (one line) → `variety · size` (one line, when Product provides
///   it) → value (one line, current bid / opening bid).
/// No badge row under the media, and NO seller identity: username and store
/// name never render on a discovery card (detail + search keep identity,
/// redaction and the seller-trust badge).
///
/// COUNTDOWN (Owner-final): an active run renders the canonical
/// [AuctionCountdown] at the BOTTOM-RIGHT of the media, ticking every second
/// in `DD:HH:MM:SS`. Terminal/scheduled runs keep the status chip in the
/// shared bottom-left overlay slot. There is exactly one auction chip on the
/// media — never a countdown plus a legacy badge.
///
/// Used by every discovery / browsing surface (Marketplace, ProfileStore) and
/// by future promoted Auction placements.
///
/// NOT for seller management surfaces.
class AuctionCard extends StatelessWidget {
  final Auction auction;
  final VoidCallback onTap;

  /// Injectable clock for deterministic tests. Defaults to wall-clock time.
  final DateTime Function()? now;

  const AuctionCard({
    super.key,
    required this.auction,
    required this.onTap,
    this.now,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final media = auction.media.previewMedia;
    final variety = auction.koiDetails.variety.trim();

    return CommerceMarketplaceCardShell(
      onTap: onTap,
      semanticLabel: auction.title,
      media: _mediaSection(context, scheme, media),
      title: auction.title,
      value: CommerceMarketplaceCardValue(
        value: _priceLabel(context.l10n),
        compact: true,
        identity: variety.isEmpty
            ? null
            : CommerceMarketplaceCardProductIdentity(
                variety: variety,
                sizeCm: auction.koiDetails.sizeInCm,
              ),
        // Gavel + bid count stay on the value line WITHOUT re-implementing the
        // card's text rhythm (one authority: CommerceMarketplaceCardValue).
        trailing: _bidTrailing(context),
      ),
    );
  }

  /// Countdown target for open runs: active → end_at, scheduled → start_at.
  /// Every other lifecycle state has no countdown.
  DateTime? get _countdownTarget => switch (auction.status) {
    AuctionStatus.active => auction.endTime,
    AuctionStatus.scheduled => auction.startTime,
    _ => null,
  };

  /// Media block with at most ONE countdown.
  ///
  /// Active runs mount the canonical countdown at the bottom-right of the
  /// media frame with no status chip. Scheduled runs keep the `Terjadwal`
  /// chip in the shared bottom-left overlay slot and add the countdown at the
  /// bottom-right. Other states keep only the status chip.
  Widget _mediaSection(
    BuildContext context,
    ColorScheme scheme,
    MediaEntity? media,
  ) {
    final target = _countdownTarget;
    final picked = media;
    return CommerceMarketplaceCardMedia(
      // THE canonical preview rule in ONE call — a video never reaches the
      // image decoder, and a video-first listing still shows its image.
      imageUrl: auction.media.previewImageUrl,
      mediaType: picked?.type ?? MediaType.image,
      status: media?.status ?? MediaProcessingStatus.ready,
      fit: BoxFit.cover,
      overlay: auction.isActive
          ? null
          : CommerceMarketplaceCardBadge(
              label: auctionStatusLabel(context.l10n, auction.status),
              compact: true,
            ),
      endOverlay: target == null
          ? null
          : FittedBox(
              fit: BoxFit.scaleDown,
              child: _countdownBadge(context, scheme, target),
            ),
      fallback: Icon(
        Icons.image_outlined,
        size: AppIconSize.display,
        color: scheme.onSurfaceVariant,
      ),
    );
  }

  Widget _countdownBadge(
    BuildContext context,
    ColorScheme scheme,
    DateTime target,
  ) {
    final isScheduled = auction.status == AuctionStatus.scheduled;
    return AuctionCountdown(
      target: target,
      label: isScheduled
          ? context.l10n.auctionCountdownStartsIn
          : context.l10n.auctionTimeLeft,
      endedLabel: isScheduled
          ? context.l10n.auctionCountdownStarted
          : context.l10n.auctionStatusEnded,
      now: now,
      builder: (context, snapshot) {
        return CommerceMarketplaceCardBadge(
          // Running: DD:HH:MM:SS (the context label lives on the widget).
          // At zero: "<endedLabel> 00:00:00:00" ("Dimulai"/"Berakhir").
          label: snapshot.hasEnded
              ? '${snapshot.label} ${snapshot.time}'
              : snapshot.time,
          backgroundColor: _badgeBackground(context, scheme, snapshot.urgency),
          foregroundColor: _badgeForeground(scheme, snapshot.urgency),
          compact: true,
        );
      },
    );
  }

  Widget _bidTrailing(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(
          Icons.gavel,
          size: AppIconSize.inlineGlyph,
          color: scheme.onSurfaceVariant,
        ),
        const SizedBox(width: 2),
        Text(
          '${auction.bidCount}',
          style: Theme.of(context).textTheme.bodySmall?.copyWith(
            color: scheme.onSurfaceVariant,
            fontWeight: FontWeight.w700,
          ),
        ),
      ],
    );
  }

  String _priceLabel(AppLocalizations l10n) {
    final currentBid = auction.currentBid;
    if (currentBid > 0) {
      return CurrencyUtils.formatInt(currentBid.round());
    }
    return l10n.auctionStartingBid(
      CurrencyUtils.formatInt(auction.startingBid.round()),
    );
  }

  Color _badgeBackground(
    BuildContext context,
    ColorScheme scheme,
    AuctionCountdownUrgency urgency,
  ) {
    switch (urgency) {
      case AuctionCountdownUrgency.critical:
        return scheme.error.withValues(alpha: 0.9);
      case AuctionCountdownUrgency.warning:
        return context.statusColors.warning.withValues(alpha: 0.9);
      case AuctionCountdownUrgency.normal:
        return scheme.surfaceContainerHighest;
    }
  }

  Color _badgeForeground(ColorScheme scheme, AuctionCountdownUrgency urgency) {
    switch (urgency) {
      case AuctionCountdownUrgency.critical:
      case AuctionCountdownUrgency.warning:
        return scheme.onPrimary;
      case AuctionCountdownUrgency.normal:
        return scheme.onSurfaceVariant;
    }
  }
}
