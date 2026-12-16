import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_notifier.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/create_auction_route_contract.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/seller_auctions_pager.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/utils/auction_status_label.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/shared/utils/wib_time.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/empty_state.dart';
import 'package:hishumi/shared/widgets/loading_indicator.dart';
import 'package:hishumi/shared/widgets/page_error_state.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/seller_management_row.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';

class SellerAuctionsScreen extends ConsumerStatefulWidget {
  const SellerAuctionsScreen({super.key});

  @override
  ConsumerState<SellerAuctionsScreen> createState() =>
      _SellerAuctionsScreenState();
}

class _SellerAuctionsScreenState extends ConsumerState<SellerAuctionsScreen>
    with SingleTickerProviderStateMixin {
  /// Tab selection machinery only. `SellerAuctionsPagerState.activeFilter`
  /// remains the single business filter state; the tab merely selects it.
  late final TabController _tabController;

  @override
  void initState() {
    super.initState();
    // Mirror the existing pager filter (canonical default `null` = Semua).
    final initial = kSellerAuctionFilters.indexOf(
      ref.read(sellerAuctionsPagerProvider).activeFilter,
    );
    _tabController = TabController(
      length: kSellerAuctionFilters.length,
      initialIndex: initial < 0 ? 0 : initial,
      vsync: this,
    );
    _tabController.addListener(_handleTabChange);
  }

  @override
  void dispose() {
    _tabController.removeListener(_handleTabChange);
    _tabController.dispose();
    super.dispose();
  }

  /// Single synchronization authority for the tab bar and the pager filter.
  ///
  /// A tap (the [TabBar] animates the controller) and a horizontal swipe (the
  /// [TabBarView] page change) both land here, so the selected page can never
  /// disagree with `SellerAuctionsPager.activeFilter`. [setFilter] already
  /// no-ops on an identical filter, so the callback stays idempotent across
  /// the many notification ticks a single selection emits.
  void _handleTabChange() {
    ref
        .read(sellerAuctionsPagerProvider.notifier)
        .setFilter(kSellerAuctionFilters[_tabController.index]);
  }

  /// Two distinct empty meanings, one canonical renderer:
  /// - the seller has no auction at all → collection empty;
  /// - auctions exist but the active status tab matched none → filter empty
  ///   with a reset back to "Semua".
  Widget _buildEmptyState() {
    final state = ref.read(sellerAuctionsPagerProvider);
    final l10n = context.l10n;

    if (state.auctions.isNotEmpty) {
      return EmptyState(
        icon: Icons.filter_alt_off_outlined,
        title: l10n.emptySearchTitle,
        subtitle: l10n.emptySearchMessage,
        actionLabel: l10n.resetFilterAction,
        // Single synchronization path: moving the controller to the "Semua"
        // page (index 0) drives [_handleTabChange], which resets the pager
        // filter to null. No second filter mutation here.
        onAction: () => _tabController.index = 0,
      );
    }

    return EmptyState(
      icon: Icons.gavel_outlined,
      title: l10n.emptyAuctionTitle,
      subtitle: l10n.emptySellerAuctionMessage,
    );
  }

  @override
  Widget build(BuildContext context) {
    final authState = ref.watch(authControllerProvider);
    final pagerState = ref.watch(sellerAuctionsPagerProvider);
    final pager = ref.read(sellerAuctionsPagerProvider.notifier);

    if (authState is! AuthStateAuthenticated) {
      return Scaffold(
        appBar: AppBar(title: Text(context.l10n.sellerAuctionsTitle)),
        body: Center(child: Text(context.l10n.catalogCreateLoginBody)),
      );
    }

    final currentUser = authState.user;
    final scheme = Theme.of(context).colorScheme;

    return Scaffold(
      appBar: AppBar(
        title: Text(context.l10n.sellerAuctionsTitle),
        actions: [
          IconButton(
            tooltip: context.l10n.sellerAuctionsRefreshTooltip,
            onPressed: pager.refresh,
            icon: const Icon(Icons.refresh_outlined),
          ),
        ],
        bottom: TabBar(
          controller: _tabController,
          isScrollable: true,
          tabs: [
            for (final filter in kSellerAuctionFilters)
              Tab(text: sellerAuctionFilterLabel(context.l10n, filter)),
          ],
        ),
      ),
      // SAFE-AREA-31: the body content owns the bottom system inset —
      // this is a STANDALONE pushed route (auction_module MaterialPage),
      // so no shell bar owns it. FAB positioning stays the Scaffold
      // endFloat authority, measured outside this SafeArea.
      //
      // One page per canonical filter, each bound to the SAME [_tabController]
      // as the [TabBar] above so tap and horizontal swipe select the same page
      // and the displayed content always matches the pager's `activeFilter`.
      body: SafeArea(
        child: TabBarView(
          controller: _tabController,
          children: [
            for (final filter in kSellerAuctionFilters)
              _buildAuctionView(
                context,
                filter,
                pagerState,
                currentUser.id,
                pager,
              ),
          ],
        ),
      ),
      // Canonical page-level create entry (mirrors the For Sale management
      // page FAB). `stay` opts out of the global entry's Marketplace landing
      // so My Auctions remains active; the created auction becomes visible via
      // the notifier's canonical pager invalidation (E.3).
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () => context.push(
          RoutePaths.createAuction,
          extra: const CreateAuctionRouteArgs.stay(),
        ),
        backgroundColor: scheme.primary,
        icon: Icon(Icons.add, color: scheme.onPrimary),
        label: Text(
          context.l10n.sellerAuctionsCreateAction,
          style: TextStyle(color: scheme.onPrimary),
        ),
      ),
    );
  }

  /// One [TabBarView] page, parameterized by its canonical [filter].
  ///
  /// The page owns the exact same loading/error/empty/refresh handling as the
  /// former single scroll view; the only change is that the displayed
  /// collection is filtered by this page's status instead of the pager's live
  /// `activeFilter`. Data loading stays owned by the pager — [pager]'s
  /// `refresh`/`retryInitial`/`loadMore` and the fetch key are untouched, so
  /// switching tabs never triggers a per-tab refetch.
  Widget _buildAuctionView(
    BuildContext context,
    AuctionStatus? filter,
    SellerAuctionsPagerState pagerState,
    String currentUserId,
    SellerAuctionsPagerController pager,
  ) {
    final pageAuctions = pagerState.auctionsFor(filter);

    return RefreshIndicator(
      onRefresh: pager.refresh,
      child: CustomScrollView(
        physics: const AlwaysScrollableScrollPhysics(),
        slivers: [
          // LOADING FOUNDATION (owner-locked):
          // - No auctions yet → first-load states only: LoadingIndicator,
          //   PageErrorState, or EmptyState.
          // - Auctions present → they stay visible during refresh; the
          //   update indicator and refresh failure render inline, never as
          //   full-page loading/error.
          if (pagerState.isInitialLoading && pageAuctions.isEmpty)
            const SliverFillRemaining(
              hasScrollBody: false,
              child: Center(child: LoadingIndicator()),
            )
          else if (pagerState.hasInitialError && pagerState.auctions.isEmpty)
            SliverFillRemaining(
              hasScrollBody: false,
              // CANONICAL page-level load error (PageErrorState): safe
              // localized copy only — the raw pager initialError never
              // reaches the screen. Retry re-executes the canonical
              // initial load through the single retry authority.
              child: PageErrorState(onRetry: pager.retryInitial),
            )
          else if (pageAuctions.isEmpty)
            SliverFillRemaining(hasScrollBody: false, child: _buildEmptyState())
          else ...[
            if (pagerState.isRefreshing)
              const SliverToBoxAdapter(
                child: LinearProgressIndicator(minHeight: 2),
              ),
            if (pagerState.hasRefreshError)
              SliverToBoxAdapter(child: _buildRefreshErrorBanner(pager)),
            SliverPadding(
              padding: const EdgeInsets.fromLTRB(
                AppMetrics.p16,
                AppMetrics.p8,
                AppMetrics.p16,
                AppMetrics.p16,
              ),
              sliver: SliverList(
                delegate: SliverChildBuilderDelegate((context, index) {
                  final auction = pageAuctions[index];
                  // Rhythm lives in SellerManagementRow (bottom p12): the
                  // list adds no separators of its own.
                  return _SellerAuctionCard(
                    auction: auction,
                    currentUserId: currentUserId,
                    onOpenDetail: () =>
                        context.push(RoutePaths.auctionDetail(auction.id)),
                    onEdit:
                        (auction.status == AuctionStatus.scheduled ||
                                auction.status == AuctionStatus.active ||
                                auction.status ==
                                    AuctionStatus.waitingSettlement) &&
                            auction.sellerId == currentUserId
                        ? () => unawaited(_openEdit(context, pager, auction))
                        : null,
                    // Relist preview gate: ended with no winner. The
                    // backend re-checks bid/winner/order and may refuse.
                    onRelist:
                        auction.isRelistable &&
                            auction.sellerId == currentUserId
                        ? () => unawaited(
                            _relistAuction(context, ref, pager, auction),
                          )
                        : null,
                    onCancel:
                        (auction.status == AuctionStatus.scheduled ||
                                auction.status == AuctionStatus.active) &&
                            auction.sellerId == currentUserId
                        ? () => unawaited(
                            _cancelAuction(
                              context,
                              ref,
                              pager,
                              auction,
                              currentUserId,
                            ),
                          )
                        : null,
                  );
                }, childCount: pageAuctions.length),
              ),
            ),
          ],
          SliverToBoxAdapter(child: _buildFooter(pagerState, pager)),
        ],
      ),
    );
  }

  Future<void> _openEdit(
    BuildContext context,
    SellerAuctionsPagerController pager,
    Auction auction,
  ) async {
    // Canonical edit route: the path identifies the auction, the loaded
    // entity travels as extra, and the form still resolves `true` when saved.
    final result = await context.push<bool>(
      RoutePaths.sellerAuctionEditPath(auction.id),
      extra: auction,
    );
    if (result == true && context.mounted) {
      await pager.refresh();
    }
  }

  Future<void> _cancelAuction(
    BuildContext context,
    WidgetRef ref,
    SellerAuctionsPagerController pager,
    Auction auction,
    String currentUserId,
  ) async {
    final confirmed = await AppDialog.confirm(
      context: context,
      title: context.l10n.sellerAuctionsCancelDialogTitle,
      message: context.l10n.sellerAuctionsCancelDialogBody,
      confirmLabel: context.l10n.sellerAuctionsCancelAction,
      cancelLabel: context.l10n.cancel,
      intent: AppDialogIntent.destructive,
    );
    if (!confirmed || !context.mounted) return;

    final success = await ref
        .read(auctionNotifierProvider.notifier)
        .cancelAuction(
          auctionId: auction.id,
          sellerId: currentUserId,
          reason: 'Seller cancelled from inventory',
        );
    if (success && context.mounted) {
      await pager.refresh();
    }
  }

  Future<void> _relistAuction(
    BuildContext context,
    WidgetRef ref,
    SellerAuctionsPagerController pager,
    Auction auction,
  ) async {
    // RELIST = REPUBLISH: the backend requires the full create-form payload
    // (fresh timing/pricing), so relist opens the form screen instead of a
    // body-less call. The form owns submit + error surfacing.
    final relisted = await context.push<bool>(
      RoutePaths.sellerAuctionRelistPath(auction.id),
      extra: auction,
    );
    if (!context.mounted) return;
    if (relisted == true) {
      await pager.refresh();
    }
  }

  /// Minimum bounded refresh-failure indication: persistent inline banner
  /// with safe localized copy ([pageErrorMessage]) and a retry action that
  /// re-executes the canonical pager refresh. Not a new foundation —
  /// composition of canonical tokens for this screen, matching the Home /
  /// Chat / Search refresh banners.
  Widget _buildRefreshErrorBanner(SellerAuctionsPagerController pager) {
    final scheme = Theme.of(context).colorScheme;
    final l10n = context.l10n;
    return Semantics(
      container: true,
      liveRegion: true,
      child: Container(
        width: double.infinity,
        margin: const EdgeInsets.fromLTRB(
          AppMetrics.p16,
          AppMetrics.p12,
          AppMetrics.p16,
          AppMetrics.p4,
        ),
        padding: const EdgeInsets.symmetric(
          horizontal: AppMetrics.p12,
          vertical: AppMetrics.p8,
        ),
        decoration: BoxDecoration(
          color: scheme.errorContainer,
          borderRadius: BorderRadius.circular(AppShape.r12),
          border: Border.all(color: scheme.error),
        ),
        child: Row(
          children: [
            Icon(
              Icons.refresh_outlined,
              size: AppIconSize.action,
              color: scheme.onErrorContainer,
            ),
            const SizedBox(width: AppMetrics.p8),
            Expanded(
              child: Text(
                l10n.pageErrorMessage,
                style: context.typeRoles.bodyDense.copyWith(
                  color: scheme.onErrorContainer,
                ),
              ),
            ),
            TextButton(onPressed: pager.refresh, child: Text(l10n.retryAction)),
          ],
        ),
      ),
    );
  }

  Widget _buildFooter(
    SellerAuctionsPagerState state,
    SellerAuctionsPagerController pager,
  ) {
    final hasItems = state.visibleAuctions.isNotEmpty;
    if (!hasItems && !state.hasInitialError && !state.isInitialLoading) {
      return const SizedBox.shrink();
    }

    if (state.isLoadMoreLoading) {
      return const Padding(
        padding: EdgeInsets.only(bottom: AppMetrics.p24),
        child: Center(child: LoadingIndicator.small()),
      );
    }

    if (state.hasLoadMoreError) {
      return Padding(
        padding: const EdgeInsets.fromLTRB(
          AppMetrics.p16,
          AppMetrics.p8,
          AppMetrics.p16,
          AppMetrics.p24,
        ),
        // Load-more failure keeps its distinct inline-row semantic (the
        // loaded rows stay above; only the next page failed), but the
        // presentation is controlled canonical copy + retry — the raw
        // pager loadMoreError never reaches the screen.
        child: _LoadMoreErrorRow(pager: pager),
      );
    }

    if (!state.hasMore || state.auctions.isEmpty) {
      return const SizedBox.shrink();
    }

    return Padding(
      padding: const EdgeInsets.fromLTRB(
        AppMetrics.p16,
        AppMetrics.p8,
        AppMetrics.p16,
        AppMetrics.p24,
      ),
      child: OutlinedButton.icon(
        onPressed: pager.loadMore,
        icon: const Icon(Icons.expand_more),
        label: Text(context.l10n.sellerAuctionsLoadMore),
      ),
    );
  }
}

class _SellerAuctionCard extends StatelessWidget {
  final Auction auction;
  final String currentUserId;
  final VoidCallback onOpenDetail;
  final VoidCallback? onEdit;
  final VoidCallback? onRelist;
  final VoidCallback? onCancel;

  const _SellerAuctionCard({
    required this.auction,
    required this.currentUserId,
    required this.onOpenDetail,
    required this.onEdit,
    required this.onRelist,
    required this.onCancel,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final isOwner = auction.sellerId == currentUserId;
    // Single status-label authority: the canonical presentation resolver.
    final displayStatus = auctionStatusLabel(context.l10n, auction.status);
    final needsAction = _needsAction(auction);
    // THE canonical preview rule (proven derivative, else original; else
    // first video poster, else null).
    final imageUrl = auction.media.previewImageUrl;
    final currentBid = auction.currentBid > 0
        ? auction.currentBid
        : auction.openingBid;

    return SellerManagementRow(
      key: ValueKey('seller-auction-card-${auction.id}'),
      onTap: onOpenDetail,
      leading: SellerManagementThumbnail(
        // THE canonical preview rule — a raw video file never reaches the image
        // decoder.
        imageUrl: imageUrl,
        // Product preview: the canonical 4:5 media frame (width fixed by the
        // row slot, height derived).
        aspectRatio: 4 / 5,
      ),
      title: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            auction.title,
            style: theme.textTheme.titleMedium?.copyWith(
              fontWeight: FontWeight.w700,
            ),
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              _StatusChip(label: displayStatus),
              if (needsAction) const _ActionChip(),
              if (isOwner && auction.status == AuctionStatus.scheduled)
                _StatusChip(label: context.l10n.sellerAuctionsChipEditable),
              if (isOwner &&
                  (auction.status == AuctionStatus.active ||
                      auction.status == AuctionStatus.waitingSettlement))
                _StatusChip(
                  label: context.l10n.sellerAuctionsChipShippingEditable,
                ),
              if (isOwner && onRelist != null)
                _StatusChip(label: context.l10n.sellerAuctionsChipRelistable),
            ],
          ),
        ],
      ),
      trailing: PopupMenuButton<String>(
        onSelected: (action) {
          switch (action) {
            case 'detail':
              onOpenDetail();
              break;
            case 'edit':
              onEdit?.call();
              break;
            case 'relist':
              onRelist?.call();
              break;
            case 'cancel':
              onCancel?.call();
              break;
          }
        },
        itemBuilder: (context) {
          final items = <PopupMenuEntry<String>>[
            PopupMenuItem(
              value: 'detail',
              child: Text(context.l10n.sellerAuctionsMenuDetail),
            ),
          ];
          if (onEdit != null) {
            items.add(
              PopupMenuItem(
                value: 'edit',
                child: Text(context.l10n.sellerAuctionsMenuEdit),
              ),
            );
          }
          if (onRelist != null) {
            items.add(
              PopupMenuItem(
                value: 'relist',
                child: Text(context.l10n.sellerAuctionsMenuRelist),
              ),
            );
          }
          if (onCancel != null) {
            items.add(
              PopupMenuItem(
                value: 'cancel',
                child: Text(context.l10n.sellerAuctionsCancelAction),
              ),
            );
          }
          return items;
        },
      ),
      body: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          Wrap(
            spacing: 16,
            runSpacing: 8,
            children: [
              _MetaChip(
                icon: Icons.payments_outlined,
                label: context.l10n.sellerAuctionsOpeningBid(
                  CurrencyUtils.formatInt(auction.openingBid),
                ),
              ),
              _MetaChip(
                icon: Icons.trending_up_outlined,
                label: context.l10n.sellerAuctionsCurrentBid(
                  CurrencyUtils.formatInt(currentBid),
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          Row(
            children: [
              Icon(
                auction.status == AuctionStatus.active
                    ? Icons.access_time_outlined
                    : Icons.event_outlined,
                size: AppIconSize.inlineGlyph,
                color: theme.colorScheme.onSurfaceVariant,
              ),
              const SizedBox(width: 6),
              Expanded(
                child: Text(
                  _timelineLabel(context.l10n, auction),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            ],
          ),
          if (auction.status == AuctionStatus.waitingSettlement) ...[
            const SizedBox(height: 8),
            Text(
              context.l10n.sellerAuctionsWaitingWinner,
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ],
        ],
      ),
    );
  }

  bool _needsAction(Auction auction) {
    return auction.status == AuctionStatus.lapsed ||
        auction.status == AuctionStatus.scheduled ||
        auction.status == AuctionStatus.waitingSettlement;
  }

  String _timelineLabel(AppLocalizations l10n, Auction auction) {
    switch (auction.status) {
      case AuctionStatus.lapsed:
        return l10n.sellerAuctionsTimelineLapsed;
      case AuctionStatus.scheduled:
        return l10n.sellerAuctionsTimelineScheduled(
          WibTime.formatDateTime(auction.startTime),
        );
      case AuctionStatus.active:
      case AuctionStatus.ended:
        return l10n.sellerAuctionsTimelineEnded(
          WibTime.formatDateTime(auction.endTime),
        );
      case AuctionStatus.waitingSettlement:
        return l10n.sellerAuctionsTimelineSettleBefore(
          WibTime.formatDateTime(auction.settlementDeadline),
        );
      case AuctionStatus.cancelled:
        return l10n.sellerAuctionsTimelineHistory(
          WibTime.formatDateTime(auction.endTime),
        );
    }
  }
}

class _StatusChip extends StatelessWidget {
  final String label;

  const _StatusChip({required this.label});

  @override
  Widget build(BuildContext context) {
    return Chip(label: Text(label), visualDensity: VisualDensity.compact);
  }
}

class _ActionChip extends StatelessWidget {
  const _ActionChip();

  @override
  Widget build(BuildContext context) {
    return Chip(
      label: Text(context.l10n.sellerAuctionsChipNeedsAction),
      visualDensity: VisualDensity.compact,
      backgroundColor: Theme.of(context).colorScheme.tertiaryContainer,
    );
  }
}

class _MetaChip extends StatelessWidget {
  final IconData icon;
  final String label;

  const _MetaChip({required this.icon, required this.label});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(
          icon,
          size: AppIconSize.inlineGlyph,
          color: theme.colorScheme.onSurfaceVariant,
        ),
        const SizedBox(width: 4),
        Text(
          label,
          style: theme.textTheme.bodySmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }
}

/// Compact controlled load-more failure row: same inline-row semantic as
/// before (loaded rows stay visible; only the next page failed), but safe
/// localized copy + retry instead of the purged raw-error renderer.
/// Distinct from [PageErrorState] on purpose — that authority owns the
/// full-page first-load failure, never an inline row.
class _LoadMoreErrorRow extends StatelessWidget {
  final SellerAuctionsPagerController pager;

  const _LoadMoreErrorRow({required this.pager});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final l10n = context.l10n;
    return Semantics(
      container: true,
      liveRegion: true,
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.symmetric(
          horizontal: AppMetrics.p12,
          vertical: AppMetrics.p8,
        ),
        decoration: BoxDecoration(
          color: scheme.errorContainer,
          borderRadius: BorderRadius.circular(AppShape.r12),
          border: Border.all(color: scheme.error),
        ),
        child: Row(
          children: [
            Icon(
              Icons.expand_more,
              size: AppIconSize.action,
              color: scheme.onErrorContainer,
            ),
            const SizedBox(width: AppMetrics.p8),
            Expanded(
              child: Text(
                l10n.pageErrorMessage,
                style: context.typeRoles.bodyDense.copyWith(
                  color: scheme.onErrorContainer,
                ),
              ),
            ),
            TextButton(
              onPressed: pager.retryLoadMore,
              child: Text(l10n.retryAction),
            ),
          ],
        ),
      ),
    );
  }
}
