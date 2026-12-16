/// Auction Detail Bottom Bar
///
/// Bottom action bar for auction detail
library;

import 'package:flutter/material.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_viewer_capabilities.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/shared.dart';

/// Bottom bar widget for auction detail actions.
///
/// Business state only (viewer capabilities, status, trust gate). Chrome is
/// owned by [BottomActionBar].
class AuctionDetailBottomBar extends StatelessWidget {
  final Auction auction;
  final String currentUserId;
  final String currentUserName;
  final VoidCallback onChat;
  final VoidCallback onAction;
  final VoidCallback? onWinnerCheckout;
  final VoidCallback? onBrowseOtherAuctions;

  const AuctionDetailBottomBar({
    super.key,
    required this.auction,
    required this.currentUserId,
    required this.currentUserName,
    required this.onChat,
    required this.onAction,
    this.onWinnerCheckout,
    this.onBrowseOtherAuctions,
  });

  /// Whether the current user may claim a bid-win they own. SINGLE claim gate
  /// (canonical): waiting_settlement + winner. Once payment settles the run to
  /// `ended`, the claim is no longer available.
  bool get _shouldShowWinnerCheckout => auction.canUserClaim(currentUserId);

  bool get _isTerminalState {
    return auction.status == AuctionStatus.cancelled ||
        auction.status == AuctionStatus.ended ||
        auction.status == AuctionStatus.lapsed;
  }

  /// Expired-seller visibility — true when the auction's seller has lapsed
  /// subscription. Treated as a terminal state for action purposes so the
  /// bid/buy-now trigger does not open the modal. Backend rejects the
  /// underlying calls regardless; this is a UX short-circuit.
  bool get _isSellerInactive =>
      auction.sellerTrustLifecycle != ContentLifecycle.active;

  /// Canonical per-viewer action authority from the detail wire
  /// (`viewer_capabilities`). Null only on non-detail payloads
  /// (list/discovery) that do not carry viewer-scoped capabilities.
  CommerceViewerCapabilities? get _capabilities => auction.viewerCapabilities;

  /// Whether the primary bid CTA may open the action modal.
  ///
  /// VISIBILITY is channel composition: the primary affordance is always
  /// rendered for a non-owner viewer. ENABLED is the backend evaluator's
  /// `can_bid`; a guest receives false and therefore sees the SAME affordance
  /// disabled. Missing capabilities fail closed (disabled), never hidden.
  bool get _canPlaceBid => _capabilities?.canBid == true;

  /// Whether the chat action may be tapped. VISIBILITY is unconditional: Chat
  /// belongs to the auction detail action composition. ENABLED follows the
  /// backend's `can_chat`; a guest sees the same affordance disabled.
  bool get _canChat => _capabilities?.canChat == true;

  /// Get the main action button label
  String _mainActionLabel(AppLocalizations l10n) {
    // Winner checkout - highest priority
    // Frame as claiming victory rather than generic payment
    if (_shouldShowWinnerCheckout && onWinnerCheckout != null) {
      return l10n.auctionClaimNow;
    }

    // Cancelled auction
    if (auction.status == AuctionStatus.cancelled) {
      return l10n.auctionMainActionCancelled;
    }

    // Scheduled auction
    if (auction.status == AuctionStatus.scheduled) {
      return l10n.auctionStatusScheduled;
    }

    // Ended auction — distinguish sold (bid-win OR Buy Now) from ended without
    // a sale. The outcome authority is settlementMethod, NOT the winner id: a
    // settled Buy Now has no winner.
    if (auction.status == AuctionStatus.ended) {
      return auction.isSold
          ? l10n.auctionOutcomeSold
          : l10n.auctionNoWinnerLabel;
    }

    if (auction.status == AuctionStatus.waitingSettlement) {
      return l10n.auctionStatusWaitingSettlement;
    }

    if (auction.status == AuctionStatus.lapsed) {
      return l10n.auctionMainActionLapsed;
    }

    // Active auction. Buy Now is handled in modal by can_buy_now.
    return l10n.auctionPlaceBid;
  }

  /// Get the main action button callback
  VoidCallback? get _mainActionCallback {
    // SELLER TRUST GATE: Must be checked FIRST — disables ALL transaction
    // actions (winner claim, bid, buy-now) when seller subscription expired.
    // Backend Guard 6 also rejects, but this prevents a wasted round-trip.
    if (_isSellerInactive) {
      return null;
    }

    // Winner checkout
    if (_shouldShowWinnerCheckout && onWinnerCheckout != null) {
      return onWinnerCheckout;
    }

    // No action for terminal states
    if (_isTerminalState) {
      return null;
    }

    // Scheduled auction - no action yet
    if (auction.status == AuctionStatus.scheduled) {
      return null;
    }

    // Active auction — bidding only when the canonical per-viewer capability
    // allows it (buyer + can_bid). The CTA stays visible; a false capability
    // renders it disabled rather than removing it.
    if (!_canPlaceBid) {
      return null;
    }
    return onAction;
  }

  /// Check if we should show a secondary action button for terminal states
  /// TRANSACTION CLARITY: No dead-end - always provide next action
  bool get _showSecondaryAction {
    return _isTerminalState && onBrowseOtherAuctions != null;
  }

  // CTA fill is NOT decided here. The button theme owns the brand action
  // colour (`scheme.primary`), exactly like the ForSale detail bar's
  // "Beli Sekarang" — one action fill for both sale channels. A per-state
  // status tone on a CTA was a second authority (and green on "Pasang Bid"
  // made the auction bar read as a success state). Urgency keeps its status
  // tone on the countdown/timer surfaces, where it marks a real deadline.

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    // Chat affordance — VISIBILITY is channel composition (always present on
    // the non-owner auction detail). ENABLED follows `can_chat`; a guest sees
    // the same affordance disabled.
    final leading = [
      BottomBarIconAction(
        icon: Icons.chat_bubble_outline,
        label: l10n.chat,
        onPressed: _canChat ? onChat : null,
      ),
    ];

    if (_showSecondaryAction) {
      // TRANSACTION CLARITY: No dead-end - provide "Lihat Lelang Lain" button.
      // The terminal state renders as the disabled secondary; the browse CTA
      // is the brand primary (one action fill — the old `scheme.secondary`
      // fill was a second CTA colour authority).
      return BottomActionBar(
        leading: leading,
        secondary: BottomBarAction(
          label: _mainActionLabel(l10n),
          onPressed: null,
        ),
        primary: BottomBarAction(
          label: l10n.auctionBrowseOther,
          onPressed: onBrowseOtherAuctions,
        ),
      );
    }

    return BottomActionBar(
      leading: leading,
      primary: BottomBarAction(
        label: _mainActionLabel(l10n),
        onPressed: _mainActionCallback,
      ),
    );
  }
}
