/// Auction Detail Screen
/// Menampilkan detail auction dengan live countdown dan bidding
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/api/api_error_codes.dart' as api_codes;
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_bid.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/checkout_intent.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_providers.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_state.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/utils/auction_action_labels.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_recommendation_providers.dart'
    show ownerOtherAuctionsProvider, similarAuctionsProvider;
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_action_modal.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_bid_history.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_bid_position_indicator.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_bid_section.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_countdown_timer.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_detail_bottom_bar.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_detail_handlers.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_detail_info.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_recommendations_section.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_seller_card.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/detail/auction_seller_settlement_monitor.dart';
import 'package:hishumi/domains/chat/chat/presentation/utils/commerce_chat_navigation.dart';
import 'package:hishumi/domains/chat/chat/presentation/models/pending_commerce_attachment.dart';
import 'package:hishumi/domains/social/share/share.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_media.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_states.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_saved_item_action_button.dart';
import 'package:hishumi/domains/system/report/domain/entities/entities.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';

/// Auction Detail Screen
///
/// Shows auction details with live countdown, bidding, buying, watching
/// Uses providers from auction_refactor
class AuctionDetailScreen extends ConsumerStatefulWidget {
  final String auctionId;

  const AuctionDetailScreen({super.key, required this.auctionId});

  @override
  ConsumerState<AuctionDetailScreen> createState() =>
      _AuctionDetailScreenState();
}

class _AuctionDetailScreenState extends ConsumerState<AuctionDetailScreen> {
  /// One status refresh per countdown target. If more than one countdown on
  /// this page ends at the same instant, only the first triggers the fetch.
  DateTime? _countdownRefreshTarget;

  /// Repeated-tap lock for the read-only Bid KYC preflight. The mutation itself
  /// is still owned by PlaceBid and its own idempotency.
  bool _isBidPreflightRunning = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _loadAuctionData());
  }

  void _loadAuctionData() {
    ref
        .read(auctionNotifierProvider.notifier)
        .loadAuctionDetails(widget.auctionId);
    ref
        .read(auctionNotifierProvider.notifier)
        .loadAuctionBids(widget.auctionId);
  }

  /// Countdown zero is presentation-only: it asks for authoritative status
  /// once and never mutates auction state locally.
  void _handleCountdownReachedZero(DateTime target) {
    if (_countdownRefreshTarget == target) return;
    _countdownRefreshTarget = target;
    _loadAuctionData();
  }

  @override
  Widget build(BuildContext context) {
    // The detail payload is viewer-scoped. Refetch when the viewer identity
    // changes (guest → authenticated, authenticated → guest, account switch);
    // unrelated auth state changes with the same identity do not reload.
    ref.listen<String>(currentUserIdProvider, (previous, next) {
      if (previous == next) return;
      _loadAuctionData();
      ref.invalidate(auctionStreamProvider(widget.auctionId));
      ref.invalidate(auctionBidsStreamProvider(widget.auctionId));
    });

    final state = ref.watch(auctionNotifierProvider);
    final auctionAsync = ref.watch(auctionStreamProvider(widget.auctionId));
    final auction = auctionAsync.when(
      data: (data) => data ?? state.selectedAuction,
      loading: () => state.selectedAuction,
      error: (_, _) => state.selectedAuction,
    );

    final bidsAsync = ref.watch(auctionBidsStreamProvider(widget.auctionId));
    final liveBids = bidsAsync.when<List<AuctionBid>>(
      data: (data) => data,
      loading: () => state.bids.cast<AuctionBid>(),
      error: (_, _) => state.bids.cast<AuctionBid>(),
    );

    final authState = ref.watch(authControllerProvider);
    final currentUserId = authState is AuthStateAuthenticated
        ? authState.user.id
        : '';
    final currentUserName = authState is AuthStateAuthenticated
        ? authState.user.username
        : '';

    if (state.isLoading && auction == null) {
      return CommerceDetailStates.loading(
        title: context.l10n.auctionDetailTitle,
      );
    }
    final failure = state.failure;
    if (failure != null && auction == null) {
      return _buildErrorScaffold(
        auctionFailureMessage(
          context.l10n,
          failure,
          minimumBid: state.minimumBid,
        ),
      );
    }
    if (auction == null) {
      return _buildNotFoundScaffold();
    }

    return _buildAuctionDetail(
      context,
      auction,
      liveBids,
      currentUserId,
      currentUserName,
    );
  }

  Widget _buildErrorScaffold(String error) {
    // TRANSACTION CLARITY: actionable, user-facing copy. The raw error never
    // reaches the screen — it stays in the notifier/log.
    String errorTitle = context.l10n.auctionLoadFailedTitle;
    String errorMessage = error;
    String actionLabel = context.l10n.retryAction;
    VoidCallback? action = _loadAuctionData;

    // Parse common error patterns and provide actionable guidance
    if (error.contains('not found') || error.contains('404')) {
      return _buildNotFoundScaffold();
    } else if (error.contains('network') || error.contains('connection')) {
      errorTitle = context.l10n.auctionConnectionErrorTitle;
      errorMessage = context.l10n.auctionConnectionErrorBody;
      actionLabel = context.l10n.retryAction;
      action = _loadAuctionData;
    } else if (error.contains('permission') || error.contains('403')) {
      errorTitle = context.l10n.auctionAccessDeniedTitle;
      errorMessage = context.l10n.auctionAccessDeniedBody;
      actionLabel = context.l10n.back;
      action = () => Navigator.pop(context);
    } else if (error.contains('expired') || error.contains('ended')) {
      errorTitle = context.l10n.auctionEndedAccessTitle;
      errorMessage = context.l10n.auctionEndedAccessBody;
      actionLabel = context.l10n.auctionBrowseOther;
      action = () => Navigator.pop(context);
    } else {
      errorMessage = context.l10n.commerceDetailLoadFailedBody;
    }

    return CommerceDetailStates.error(
      title: context.l10n.auctionDetailTitle,
      headline: errorTitle,
      message: errorMessage,
      actionLabel: actionLabel,
      onAction: action,
    );
  }

  Widget _buildNotFoundScaffold() {
    // TRANSACTION CLARITY: no dead-end — one next action.
    return CommerceDetailStates.notFound(
      title: context.l10n.auctionDetailTitle,
      headline: context.l10n.auctionNotFoundTitle,
      message: context.l10n.auctionNotFoundBody,
      actionLabel: context.l10n.back,
      onAction: () => Navigator.pop(context),
    );
  }

  Widget _buildAuctionDetail(
    BuildContext context,
    Auction auction,
    List<AuctionBid> liveBids,
    String currentUserId,
    String currentUserName,
  ) {
    final ownerOtherAuctionsAsync = ref.watch(
      ownerOtherAuctionsProvider(widget.auctionId),
    );
    final similarAuctionsAsync = ref.watch(
      similarAuctionsProvider(widget.auctionId),
    );

    final handlers = AuctionDetailHandlers(
      ref: ref,
      context: context,
      auction: auction,
      auctionId: widget.auctionId,
      onEditSuccess: () {
        ref.invalidate(auctionDetailProvider(widget.auctionId));
        ref.invalidate(auctionStreamProvider(widget.auctionId));
      },
      onCancelSuccess: () => Navigator.pop(context),
    );

    return Scaffold(
      appBar: AppBarCustom(
        title: context.l10n.auctionDetailTitle,
        showBackButton: true,
        actions: [
          // Save button — non-owners only.
          if (!_isCurrentUserTheCreator(auction) &&
              currentUserId.isNotEmpty &&
              auction.status == AuctionStatus.active)
            CommerceSavedItemActionButton(
              targetType: 'auction',
              targetId: auction.id,
              label: context.l10n.save,
              activeLabel: context.l10n.savedLabel,
              icon: Icons.bookmark_border,
              activeIcon: Icons.bookmark,
            ),
          if (currentUserId.isNotEmpty &&
              auction.status == AuctionStatus.active)
            IconButton(
              onPressed: () => _handleShareAuction(context, auction),
              icon: const Icon(Icons.share_outlined),
              tooltip: context.l10n.share,
            ),
          PopupMoreOptionsButton(
            isCreator: _isCurrentUserTheCreator(auction),
            isDeleting: false,
            contentType: PopupMoreOptionsPostType.auction,
            onEdit: null, // Disabled - auction editing is desktop-only
            // No onDelete: the backend exposes no auction DELETE endpoint;
            // a dialog-only fake delete is phantom UI. Cancel is the only
            // owner lifecycle action on this surface.
            onReport: !_isCurrentUserTheCreator(auction)
                ? () => _handleReportAuction(context, auction)
                : null,
            onCancel: auction.status == AuctionStatus.active
                ? () => handlers.handleCancel()
                : null,
          ),
        ],
      ),
      body: SafeArea(
        child: RefreshIndicator(
          onRefresh: () async => _loadAuctionData(),
          child: CustomScrollView(
            slivers: [
              // CANONICAL DETAIL SKELETON (identical to ForSale):
              // media block → title → channel sections, each a 16-margin card.
              SliverToBoxAdapter(
                child: CommerceDetailMedia(
                  media: auction.media,
                  title: auction.title,
                ),
              ),
              SliverToBoxAdapter(child: _AuctionDetailTitle(auction: auction)),
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(
                    AppMetrics.p16,
                    AppMetrics.p0,
                    AppMetrics.p16,
                    AppMetrics.p16,
                  ),
                  child: AuctionCountdownTimer(
                    auction: auction,
                    currentUserId: currentUserId.isNotEmpty
                        ? currentUserId
                        : null,
                    // Personal final-result card needs the viewer's highest
                    // bid amount (display only — rank comes from the wire).
                    userHighestBid: currentUserId.isNotEmpty
                        ? _userHighestBid(liveBids, currentUserId)
                        : null,
                    onCountdownReachedZero: _handleCountdownReachedZero,
                  ),
                ),
              ),
              // SELLER SETTLEMENT MONITOR - Show seller the winner info and status
              if (currentUserId.isNotEmpty)
                SliverToBoxAdapter(
                  child: Padding(
                    padding: const EdgeInsets.fromLTRB(
                      AppMetrics.p16,
                      AppMetrics.p0,
                      AppMetrics.p16,
                      AppMetrics.p16,
                    ),
                    child: AuctionSellerSettlementMonitor(
                      auction: auction,
                      currentUserId: currentUserId,
                      onCountdownReachedZero: _handleCountdownReachedZero,
                    ),
                  ),
                ),
              // Bid position indicator - bidder-only standing. The owner gets NO
              // viewer-directed position surface (same law as the null bottom
              // bar below): sellerId is the canonical owner identity on this
              // screen, so the whole indicator is suppressed for the owner.
              // Non-owners keep leading/outbid/noBid; guests keep no surface.
              if (currentUserId.isNotEmpty && currentUserId != auction.sellerId)
                SliverToBoxAdapter(
                  child: Padding(
                    padding: const EdgeInsets.fromLTRB(
                      AppMetrics.p16,
                      AppMetrics.p0,
                      AppMetrics.p16,
                      AppMetrics.p16,
                    ),
                    child: AuctionBidPositionIndicator(
                      auction: auction,
                      userBids: liveBids
                          .where((bid) => bid.bidderId == currentUserId)
                          .toList(),
                      currentUserId: currentUserId,
                      onBidAgain: auction.viewerCapabilities?.canBid == true
                          ? () => _showUnifiedActionModal(context, auction)
                          : null,
                    ),
                  ),
                ),
              SliverToBoxAdapter(child: AuctionBidSection(auction: auction)),
              SliverToBoxAdapter(child: AuctionDetailInfo(auction: auction)),
              SliverToBoxAdapter(child: AuctionSellerCard(auction: auction)),
              SliverToBoxAdapter(
                child: AuctionBidHistory(
                  bids: liveBids,
                  totalBids: auction.bidCount,
                ),
              ),
              SliverToBoxAdapter(
                child: Padding(
                  // Horizontal gutter only. The trailing bottom padding was a
                  // legacy content residue: the body ends at the BottomActionBar
                  // and the bar owns the bottom inset, so no body-side clearance
                  // belongs here.
                  padding: const EdgeInsets.symmetric(
                    horizontal: AppMetrics.p16,
                  ),
                  child: AuctionRecommendationsSection(
                    currentAuction: auction,
                    ownerOtherAuctions: ownerOtherAuctionsAsync,
                    similarAuctions: similarAuctionsAsync,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
      // BUSINESS TRUTH (Owner): identical to the ForSale detail — the
      // author/owner gets NO viewer-directed bottom surface. The slot
      // mirrors the surface exactly: NULL for the author, never a
      // zero-height stand-in (a non-null slot makes the Scaffold strip the
      // body's bottom system padding while reserving no region).
      //
      // ONE body law for both states (same spelling as the ForSale
      // detail): the body SafeArea above is unconditional. With a bar the
      // framework strips the body's bottom padding (`removeBottomPadding:
      // widget.bottomNavigationBar != null` in Scaffold) so the SafeArea
      // contributes NOTHING and BottomActionBar owns the live system
      // inset; with the slot null the SafeArea IS the sole bottom-inset
      // authority. No `if author` layout branch, no fixed clearance, no
      // manual inset arithmetic.
      bottomNavigationBar: _isCurrentUserTheCreator(auction)
          ? null
          : AuctionDetailBottomBar(
              auction: auction,
              currentUserId: currentUserId,
              currentUserName: currentUserName,
              onChat: () => _handleChat(auction),
              onAction: () => _showUnifiedActionModal(context, auction),
              onWinnerCheckout:
                  _shouldShowWinnerCheckout(auction, currentUserId)
                  ? () => _handleWinnerCheckout(context, auction)
                  : null,
              // TRANSACTION CLARITY: No dead-end - provide next action for terminal states
              onBrowseOtherAuctions: () => Navigator.pop(context),
            ),
    );
  }

  bool _isCurrentUserTheCreator(Auction auction) {
    final authState = ref.watch(authControllerProvider);
    return authState is AuthStateAuthenticated &&
        authState.user.id == auction.sellerId;
  }

  /// Viewer's highest bid amount across the live bid history (display only).
  /// Null when the viewer has no bid. Rank itself always comes from the wire.
  int? _userHighestBid(List<AuctionBid> bids, String userId) {
    int? best;
    for (final bid in bids) {
      if (bid.bidderId == userId && (best == null || bid.amount > best)) {
        best = bid.amount;
      }
    }
    return best;
  }

  Future<void> _handleReportAuction(
    BuildContext context,
    Auction auction,
  ) async {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      if (mounted) {
        ref.read(navigationHandlerProvider).navigateToSignIn();
      }
      return;
    }

    if (!mounted) return;
    await context.push<bool>(
      RoutePaths.reportLocation(
        targetType: ReportTargetType.auction.name,
        targetId: auction.id,
        targetTitle: auction.title,
      ),
    );
  }

  Future<void> _handleShareAuction(
    BuildContext context,
    Auction auction,
  ) async {
    final currentBid = auction.currentBid;

    // Create ShareTarget for auction
    final shareTarget = ShareTarget(
      id: auction.id,
      type: ExternalShareType.auction,
      title: auction.title,
      description: context.l10n.auctionShareCurrentBid(
        CurrencyUtils.formatInt(currentBid.round()),
      ),
      imageUrl: auction.media.previewImageUrl,
    );

    // Show share bottom sheet with internal and external sharing options
    await ShareBottomSheet.show(context: context, target: shareTarget);
  }

  Future<void> _handleChat(Auction auction) async {
    // Canonical commerce chat flow: opens/creates the buyer-seller room,
    // carries the auction as the canonical pending product attachment (sent
    // only through the composer send icon as a resourceOccurrence), and
    // handles the guest auth boundary internally (guest → canonical sign-in
    // route).
    await openCommerceChat(
      context: context,
      ref: ref,
      attachment: PendingCommerceAttachment.auction(
        auctionId: auction.id,
        title: auction.title,
        imageUrl: auction.media.previewImageUrl,
        price: auction.currentBid.round(),
      ),
      sellerId: auction.sellerId,
    );
  }

  void _showUnifiedActionModal(BuildContext context, Auction auction) {
    // AUTHORIZATION DEFENSE: the bottom bar renders the bid affordance
    // disabled whenever `can_bid` is false (guest included), so this guard is
    // NOT the guest visibility path. It remains as defense-in-depth for any
    // call site that could invoke the action without a session.
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      context.push(RoutePaths.signIn);
      return;
    }

    final isEmailVerified = ref.read(isEmailVerifiedProvider);

    if (!isEmailVerified) {
      AppSnackBar.showWarning(context, context.l10n.auctionEmailVerifyBid);
      return;
    }

    AuctionActionModal.show(
      context,
      auction: auction,
      onBidPreflightCheck: (amount) =>
          _handleBidPreflightCheck(context, auction, amount),
      onPlaceBid: (amount) => _handlePlaceBid(context, auction, amount),
      onBuyNow: () => _handleBuyNow(context, auction),
    );
  }

  /// Bid KYC preflight gate — runs BEFORE the confirmation dialog.
  ///
  /// Returns `true` when the modal may continue to `AppDialog.confirm`,
  /// `false` when the KYC warning was already presented (or the screen is
  /// gone). Transport/infrastructure failures are advisory-only: return
  /// `true` so the normal bid path continues and the mutation gate stays
  /// authoritative. The lock is held only for the preflight round-trip,
  /// never across the confirmation user think-time.
  Future<bool> _handleBidPreflightCheck(
    BuildContext context,
    Auction auction,
    int amount,
  ) async {
    if (!mounted) return false;

    // Repeated-tap lock: one preflight for this CTA press.
    if (_isBidPreflightRunning) return false;
    _isBidPreflightRunning = true;

    final loading = AppDialog.loading(context: this.context);
    try {
      bool kycRequired = false;
      try {
        final preflight = await ref
            .read(auctionRepositoryProvider)
            .bidPreflight(auctionId: auction.id, amount: amount);
        if (!mounted) return false;
        kycRequired = preflight.isSuccess && preflight.data == true;
      } catch (_) {
        // Advisory only — PlaceBid remains the final authority.
        return true;
      }

      if (!mounted) return false;

      // Close the loading overlay before the decision dialog, but keep the
      // single CTA lock held until the KYC presentation finishes. Dismissing
      // the dialog therefore cannot fall through to a bid mutation.
      loading.close();

      if (kycRequired) {
        await KycRequiredPresenter.presentRequired(
          this.context,
          action: KycRequiredAction.bid,
        );
        return false;
      }
      return true;
    } finally {
      _isBidPreflightRunning = false;
      loading.close();
    }
  }

  Future<void> _handlePlaceBid(
    BuildContext context,
    Auction auction,
    int amount,
  ) async {
    // AUTH-2 (CANONICAL AUTHORITY): read the hydrated current user from the
    // canonical authenticatedUserProvider instead of the legacy
    // authServiceProvider.getCurrentUser() wrapper — this removes the last
    // production consumer keeping the legacy IAuthenticationService alive.
    final currentUser = ref.read(authenticatedUserProvider);

    if (currentUser == null) {
      if (!mounted) return;
      ref.read(navigationHandlerProvider).navigateToSignIn();
      return;
    }

    if (!mounted) {
      return;
    }

    final l10n = context.l10n;
    final loading = AppDialog.loading(context: this.context);

    var success = false;
    try {
      success = await ref
          .read(auctionNotifierProvider.notifier)
          .placeBid(
            auctionId: auction.id,
            bidderId: currentUser.id,
            amount: amount,
          );
    } finally {
      loading.close();
    }

    if (!mounted) return;

    if (success) {
      AppSnackBar.showSuccess(
        this.context,
        l10n.auctionBidSuccess(CurrencyUtils.formatInt(amount)),
      );
    } else {
      final notifierState = ref.read(auctionNotifierProvider);
      // Backend KYC transaction gate: present the canonical KYC_REQUIRED
      // decision and route to global Identity Verification. The auction/bid
      // state is untouched and retry stays explicit after approval.
      if (await KycRequiredPresenter.handle(
        this.context,
        errorCode: notifierState.errorCode,
        action: KycRequiredAction.bid,
      )) {
        return;
      }
      // Backend-rejection handler (defense-in-depth): the backend stays the
      // single authority for EMAIL_VERIFICATION_REQUIRED. The bidding chain
      // propagates the API code via Result.errorCode →
      // AuctionNotifierState.errorCode.
      if (notifierState.errorCode == api_codes.emailVerificationRequired) {
        if (!mounted) return;
        AppSnackBar.showError(this.context, l10n.auctionEmailVerifyBidError);
        return;
      }
      // Commerce restriction family — canonical dispatch by error CODE:
      // COMMERCE_RESTRICTED → restriction snackbar,
      // MARKET_AUTHORITY_REQUIRED → canonical seller renewal.
      // (mounted is already guaranteed by the guard above the pop.)
      if (CommerceRestrictionPresenter.handle(
        this.context,
        errorCode: notifierState.errorCode,
        actionDescription: l10n.auctionActionPlaceBidDescription,
      )) {
        return;
      }
      if (notifierState.errorCode == api_codes.bnrAuctionRestricted) {
        if (!mounted) return;
        final details = notifierState.errorDetails;
        final permanentBan = details?['permanent_ban'] == true;
        String message;
        if (permanentBan) {
          message = l10n.auctionBnrPermanentBody;
        } else {
          final until = details?['restriction_until'] as String?;
          if (until != null) {
            final date = DateTime.tryParse(until);
            final formatted = date != null
                ? context.formatters.formatShortDate(date)
                : until;
            message = l10n.auctionBnrTempUntilBody(formatted);
          } else {
            message = l10n.auctionBnrTempBody;
          }
        }
        await AppDialog.info(
          context: this.context,
          title: l10n.auctionRestrictedTitle,
          message: message,
          closeLabel: l10n.understoodAction,
        );
        return;
      }
      final failure = notifierState.failure ?? AuctionFailure.bidFailed;
      AppSnackBar.showError(
        this.context,
        auctionFailureMessage(
          l10n,
          failure,
          minimumBid: notifierState.minimumBid,
        ),
      );
    }
  }

  Future<void> _handleBuyNow(BuildContext context, Auction auction) async {
    // AUTH-2 (CANONICAL AUTHORITY): hydrated current user from the canonical
    // authenticatedUserProvider instead of legacy authServiceProvider.
    final currentUser = ref.read(authenticatedUserProvider);

    if (currentUser == null) {
      if (!mounted) return;
      ref.read(navigationHandlerProvider).navigateToSignIn();
      return;
    }

    if (!(auction.viewerCapabilities?.canBuyNow ?? false)) {
      if (!mounted) return;
      AppSnackBar.showError(
        this.context,
        context.l10n.auctionBuyNowUnavailable,
      );
      return;
    }

    // SELLER TRUST GATE: Block BuyNow when seller subscription expired.
    // Auction bottom bar already disables the button, but this is defense-in-depth.
    if (auction.sellerTrustLifecycle != ContentLifecycle.active) {
      if (!mounted) return;
      AppSnackBar.showError(this.context, context.l10n.auctionSellerInactive);
      return;
    }

    if (currentUser.id == auction.sellerId) {
      if (!mounted) return;
      AppSnackBar.showError(this.context, context.l10n.auctionCannotBuyOwn);
      return;
    }

    // STATE VALIDATION: Check auction state before proceeding
    // BOUNDARY NORMALIZATION (PHASE 1D): Status-based check only, backend is authoritative
    if (auction.status != AuctionStatus.active) {
      if (!mounted) return;
      if (auction.status == AuctionStatus.ended) {
        AppSnackBar.showError(this.context, context.l10n.auctionAlreadyEnded);
      } else {
        AppSnackBar.showError(this.context, context.l10n.auctionNotActive);
      }
      return;
    }

    if (!mounted) return;

    // ONE FUNNEL: product id resolution, seller trust gate and the checkout
    // route shape are the commerce intent's job (openAuctionCheckout). The
    // detail screen builds no route and plumbs no product id of its own; the
    // path param slot (:forSaleId) carries auction.id while
    // source_type='auction' + source_id=auction.id travel as query params.
    await openAuctionCheckout(
      context,
      ref,
      AuctionCheckoutIntent(auctionId: auction.id),
    );
  }

  /// Check if current user is the auction winner
  bool _isUserWinner(Auction auction, String currentUserId) {
    if (currentUserId.isEmpty) return false;
    return auction.winnerId == currentUserId;
  }

  /// Winner-claim gate — SINGLE authority delegated to the entity so the screen
  /// and the bottom bar can never disagree. Canonically only the
  /// waiting_settlement settlement window is claimable (an `ended` bid-win is
  /// already paid).
  bool _shouldShowWinnerCheckout(Auction auction, String currentUserId) =>
      auction.canUserClaim(currentUserId);

  // ========== Bid-Win Checkout ==========

  /// Handle the auction winner's checkout entry.
  ///
  /// ONE PURCHASE FUNNEL (Owner canonical):
  /// 1. Tap "Klaim Sekarang" (winner CTA)
  /// 2. Open the SAME shared CheckoutScreen with the bid-win intent —
  ///    address, shipping, pricing preview and order creation all live there.
  /// 3. Checkout creates the Order (POST /orders bid-win, no payment method)
  ///    and hands off to Order Detail, where the PaymentMethodPicker binds the
  ///    first payment's method.
  ///
  /// The settlement window (auction end + 24h) is enforced by the backend at
  /// preview and again under lock at order creation.
  Future<void> _handleWinnerCheckout(
    BuildContext context,
    Auction auction,
  ) async {
    // SELLER TRUST GATE: Block winner checkout when seller subscription
    // expired. Bottom bar already disables the button, but this is
    // defense-in-depth.
    if (auction.sellerTrustLifecycle != ContentLifecycle.active) {
      if (!mounted) return;
      AppSnackBar.showError(this.context, context.l10n.auctionSellerInactive);
      return;
    }

    // AUTH-2 (CANONICAL AUTHORITY): hydrated current user from the canonical
    // authenticatedUserProvider instead of legacy authServiceProvider.
    final currentUser = ref.read(authenticatedUserProvider);

    if (currentUser == null) {
      if (!mounted) return;
      ref.read(navigationHandlerProvider).navigateToSignIn();
      return;
    }

    // Verify user is the winner
    if (!_isUserWinner(auction, currentUser.id)) {
      if (!mounted) return;
      AppSnackBar.showError(this.context, context.l10n.auctionNotWinner);
      return;
    }

    // Auction must have a productId for checkout integration
    if (auction.productId == null || auction.productId!.isEmpty) {
      if (!mounted) return;
      AppSnackBar.showError(
        this.context,
        context.l10n.auctionCheckoutNoProduct,
      );
      return;
    }

    if (!mounted) return;

    // ONE FUNNEL: the commerce intent resolves product id + trust gate and
    // builds the canonical checkout route with the bid-win discriminator.
    await openAuctionCheckout(
      context,
      ref,
      AuctionCheckoutIntent(auctionId: auction.id, bidWin: true),
    );
  }
}

/// Canonical detail title block — the same slot, style and spacing the
/// ForSale detail uses right under the media gallery.
class _AuctionDetailTitle extends StatelessWidget {
  final Auction auction;

  const _AuctionDetailTitle({required this.auction});

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        AppMetrics.p16,
        AppMetrics.p16,
        AppMetrics.p16,
        AppMetrics.p16,
      ),
      child: Text(
        auction.title,
        style: Theme.of(context).textTheme.headlineSmall,
      ),
    );
  }
}
