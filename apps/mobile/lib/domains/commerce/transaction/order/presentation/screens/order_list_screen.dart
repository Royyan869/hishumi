import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/domains/commerce/transaction/order/order.dart';

/// Compact order-row media tile — WIDTH is the slot's decision, HEIGHT is
/// DERIVED from the canonical 4:5 media frame (owner media law). The ratio
/// never forces a taller row; only the slot width decides the size.
const double _orderThumbWidth = 60;
const double _orderThumbHeight = _orderThumbWidth * 5 / 4; // 75

/// Order List Screen - Daftar pesanan untuk buyer dan seller
class OrderListScreen extends ConsumerStatefulWidget {
  final bool isSeller;

  const OrderListScreen({super.key, this.isSeller = false});

  @override
  ConsumerState<OrderListScreen> createState() => _OrderListScreenState();
}

class _OrderListScreenState extends ConsumerState<OrderListScreen>
    with SingleTickerProviderStateMixin {
  late TabController _tabController;

  @override
  void initState() {
    super.initState();
    _tabController = TabController(length: 5, vsync: this);
  }

  @override
  void dispose() {
    _tabController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    return PopScope(
      canPop: true,
      child: Scaffold(
        // Page canvas — canonical lowest tone in both modes (checkout precedent).
        backgroundColor: colorScheme.surfaceContainerLowest,
        appBar: AppBar(
          title: Text(
            widget.isSeller
                ? context.l10n.orderListSellerTitle
                : context.l10n.orderListBuyerTitle,
          ),
          leading: IconButton(
            icon: Icon(Icons.arrow_back, semanticLabel: context.l10n.back),
            onPressed: () => Navigator.of(context).pop(),
          ),
          bottom: TabBar(
            controller: _tabController,
            isScrollable: true,
            tabs: [
              Tab(text: context.l10n.orderTabAll),
              Tab(text: context.l10n.orderTabPending),
              Tab(text: context.l10n.orderTabPaid),
              Tab(text: context.l10n.orderTabShipped),
              Tab(text: context.l10n.orderTabCompleted),
            ],
          ),
        ),
        // SAFE-AREA-28 — the ONE canonical bottom system-window authority
        // on this standalone (shell-less) route: the body SafeArea wraps
        // the TabBarView so every tab's scroll viewport ends exactly at
        // the system-region start at every inset.
        body: SafeArea(
          child: TabBarView(
            controller: _tabController,
            children: [
              _buildOrderList(null),
              _buildOrderList(OrderStatus.pending),
              _buildOrderList(OrderStatus.paid),
              _buildOrderList(OrderStatus.shipped),
              _buildOrderList(OrderStatus.completed),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildOrderList(OrderStatus? status) {
    // Use centralized provider (TANGGUNG_JAWAB_MODUL compliance)
    final currentUser = ref.watch(authenticatedUserProvider);

    if (currentUser == null) {
      return Center(
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            const Icon(Icons.login, size: AppIconSize.display),
            const SizedBox(height: 16),
            Text(context.l10n.orderListLoginRequired),
            const SizedBox(height: 16),
            ElevatedButton(
              onPressed: () => Navigator.pop(context),
              child: Text(context.l10n.back),
            ),
          ],
        ),
      );
    }

    // Canonical list authority: the per-role live-stream providers.
    // `value` is the last-known-good collection — present once the first
    // emission settles, including during a resubscribe and after a failed
    // resubscribe, where the previous value is kept.
    final ordersAsync = widget.isSeller
        ? ref.watch(
            watchSellerOrdersProvider(sellerId: currentUser.id, status: status),
          )
        : ref.watch(
            watchBuyerOrdersProvider(buyerId: currentUser.id, status: status),
          );
    final orders = ordersAsync.value ?? const <Order>[];

    // LOADING FOUNDATION (owner-locked):
    // - No orders yet → first-load states only: LoadingIndicator,
    //   PageErrorState, or EmptyState.
    // - Orders present → they stay visible across resubscribe/refresh; the
    //   update indicator and refresh failure render inline, never as
    //   full-page loading/error. The stream otherwise pushes live updates
    //   itself — no duplicate polling layer exists on this surface.
    return RefreshIndicator(
      onRefresh: () => _reload(status),
      child: CustomScrollView(
        physics: const AlwaysScrollableScrollPhysics(),
        slivers: [
          if (ordersAsync.isLoading && orders.isEmpty)
            // First emission pending with no data → LoadingIndicator. Never
            // EmptyState (not yet loaded) and never a raw spinner.
            const SliverFillRemaining(
              hasScrollBody: false,
              child: Center(child: LoadingIndicator()),
            )
          else if (ordersAsync.hasError && orders.isEmpty)
            // CANONICAL page-level load error (PageErrorState): safe
            // localized copy only; the raw provider error never reaches
            // the screen. Retry resubscribes the canonical stream.
            SliverFillRemaining(
              hasScrollBody: false,
              child: PageErrorState(onRetry: () => _reload(status)),
            )
          else if (orders.isEmpty)
            SliverFillRemaining(
              hasScrollBody: false,
              child: _buildEmptyState(context, widget.isSeller, status),
            )
          else ...[
            // Background refresh (order.paid/order.shipped/order.completed/
            // reconnect/resume) keeps rows
            // visible and silent. Explicit pull-to-refresh owns its own
            // RefreshIndicator — never a second foreground progress bar.
            // Refresh failure: rows stay, inline banner with
            // retry that re-executes the canonical reload. Never a
            // full-page error here, and never a silent slide into empty.
            if (ordersAsync.hasError)
              SliverToBoxAdapter(child: _buildRefreshErrorBanner(status)),
            SliverPadding(
              padding: const EdgeInsets.all(core.AppMetrics.p16),
              sliver: SliverList(
                delegate: SliverChildBuilderDelegate((context, index) {
                  return _buildOrderCard(orders[index]);
                }, childCount: orders.length),
              ),
            ),
          ],
        ],
      ),
    );
  }

  /// Single canonical reload for this surface: initial-load retry,
  /// pull-to-refresh, and refresh-banner retry all resubscribe the active
  /// tab's stream. Failure is never rethrown or rendered raw — it stays in
  /// the provider state and renders as [PageErrorState] (no data yet) or
  /// the inline refresh banner (existing data preserved).
  Future<void> _reload(OrderStatus? status) async {
    final currentUser = ref.read(authenticatedUserProvider);
    if (currentUser == null) return;
    final pending = widget.isSeller
        ? watchSellerOrdersProvider(
            sellerId: currentUser.id,
            status: status,
          ).future
        : watchBuyerOrdersProvider(
            buyerId: currentUser.id,
            status: status,
          ).future;
    try {
      // The reloaded collection reaches the screen through the provider
      // state, not through this future — `.then((_) {})` adapts it to
      // `Future<void>` so the `unused_result` contract is satisfied while
      // failures still propagate to the `catch` below.
      await ref.refresh(pending).then((_) {});
    } catch (_) {
      // No-op: the failure remains observable via async.hasError with the
      // last-known-good collection preserved in async.value.
    }
  }

  /// Minimum bounded refresh-failure indication: persistent inline banner
  /// with safe localized copy and a retry action. Not a new foundation —
  /// composition of canonical tokens for this screen, matching the
  /// established refresh banners.
  Widget _buildRefreshErrorBanner(OrderStatus? status) {
    final colorScheme = Theme.of(context).colorScheme;
    final l10n = context.l10n;
    return Semantics(
      container: true,
      liveRegion: true,
      child: Container(
        width: double.infinity,
        margin: const EdgeInsets.fromLTRB(
          core.AppMetrics.p16,
          core.AppMetrics.p12,
          core.AppMetrics.p16,
          core.AppMetrics.p4,
        ),
        padding: const EdgeInsets.symmetric(
          horizontal: core.AppMetrics.p12,
          vertical: core.AppMetrics.p8,
        ),
        decoration: BoxDecoration(
          color: colorScheme.errorContainer,
          borderRadius: BorderRadius.circular(core.AppShape.r12),
          border: Border.all(color: colorScheme.error),
        ),
        child: Row(
          children: [
            Icon(
              Icons.refresh_outlined,
              size: AppIconSize.action,
              color: colorScheme.onErrorContainer,
            ),
            const SizedBox(width: core.AppMetrics.p8),
            Expanded(
              child: Text(
                l10n.pageErrorMessage,
                style: context.typeRoles.bodyDense.copyWith(
                  color: colorScheme.onErrorContainer,
                ),
              ),
            ),
            TextButton(
              onPressed: () => _reload(status),
              child: Text(l10n.retryAction),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildOrderCard(Order order) {
    final colorScheme = Theme.of(context).colorScheme;
    // The GET /orders list surface carries no line items (items[] is emitted
    // only by GET /orders/:id), so the tile degrades to a neutral label rather
    // than inventing an item name or crashing on `.first`.
    final firstItem = order.items.isEmpty ? null : order.items.first;

    return GestureDetector(
      onTap: () => context.push(RoutePaths.orderDetailPath(order.id)),
      child: Container(
        margin: const EdgeInsets.only(bottom: core.AppMetrics.p12),
        padding: const EdgeInsets.all(core.AppMetrics.p16),
        decoration: BoxDecoration(
          color: colorScheme.surface,
          borderRadius: BorderRadius.circular(core.AppShape.r12),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            // Header
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Expanded(
                  child: Text(
                    order.id.substring(0, 8).toUpperCase(),
                    style: context.typeRoles.labelMicro.copyWith(
                      fontWeight: FontWeight.bold,
                      color: colorScheme.onSurface,
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                // Status Badge
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: core.AppMetrics.p8,
                    vertical: core.AppMetrics.p4,
                  ),
                  decoration: BoxDecoration(
                    color: _getStatusColor(order.status).withValues(alpha: 0.1),
                    borderRadius: BorderRadius.circular(core.AppShape.r4),
                  ),
                  child: Text(
                    _getStatusLabel(context, order.status),
                    style: context.typeRoles.labelMicro.copyWith(
                      fontWeight: FontWeight.w600,
                      color: _getStatusColor(order.status),
                    ),
                  ),
                ),
                // Overdue Badge - OVERDUE ENFORCEMENT CLOSURE
                if (order.isOverdue == true &&
                    order.status == OrderStatus.paid) ...[
                  const SizedBox(width: 4),
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: core.AppMetrics.p8,
                      vertical: core.AppMetrics.p4,
                    ),
                    decoration: BoxDecoration(
                      color: _getOverdueBadgeColor(
                        order.overdueTier,
                      ).withValues(alpha: 0.15),
                      borderRadius: BorderRadius.circular(core.AppShape.r4),
                      border: Border.all(
                        color: _getOverdueBadgeColor(order.overdueTier),
                        width: 1,
                      ),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Icon(
                          Icons.warning_amber_rounded,
                          size: AppIconSize.inlineGlyph,
                          color: _getOverdueBadgeColor(order.overdueTier),
                        ),
                        const SizedBox(width: 2),
                        Text(
                          _getOverdueBadgeLabel(order.overdueTier),
                          style: context.typeRoles.labelMicro.copyWith(
                            fontWeight: FontWeight.w600,
                            color: _getOverdueBadgeColor(order.overdueTier),
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ],
            ),
            const SizedBox(height: 12),

            // Item Info
            Row(
              children: [
                ClipRRect(
                  borderRadius: BorderRadius.circular(core.AppShape.r8),
                  child: AppImage(
                    imageUrl: order.mediaThumbnailUrl,
                    width: _orderThumbWidth,
                    height: _orderThumbHeight,
                    fit: BoxFit.cover,
                    backgroundColor: colorScheme.surfaceContainerHighest,
                    errorWidget: Container(
                      width: _orderThumbWidth,
                      height: _orderThumbHeight,
                      color: colorScheme.surfaceContainerHighest,
                      child: const Icon(Icons.image_not_supported),
                    ),
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        firstItem?.name ?? context.l10n.orderFallbackTitle,
                        style: context.typeRoles.titleCompact.copyWith(
                          fontWeight: FontWeight.w600,
                          color: colorScheme.onSurface,
                        ),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                      const SizedBox(height: 4),
                      Text(
                        order.items.isEmpty
                            ? context.l10n.orderListSeeDetail
                            : order.items.length > 1
                            ? context.l10n.orderListItemCountPlural(
                                order.items.length,
                              )
                            : context.l10n.orderListItemCount(
                                order.items.length,
                              ),
                        style: context.typeRoles.labelMicro.copyWith(
                          color: colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 12),

            // Price & Action
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      context.l10n.orderListTotalPayment,
                      style: context.typeRoles.labelMicro.copyWith(
                        color: colorScheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      order.pricing.totalPayableAmount != null
                          ? CurrencyUtils.format(
                              order.pricing.totalPayableAmount!,
                            )
                          : '—',
                      style: context.typeRoles.titleCompact.copyWith(
                        fontWeight: FontWeight.bold,
                        color: colorScheme.primary,
                      ),
                    ),
                  ],
                ),
                ElevatedButton(
                  onPressed: () =>
                      context.push(RoutePaths.orderDetailPath(order.id)),
                  style: ElevatedButton.styleFrom(
                    padding: const EdgeInsets.symmetric(
                      horizontal: core.AppMetrics.p24,
                      vertical: core.AppMetrics.p12,
                    ),
                  ),
                  child: Text(context.l10n.orderListViewDetails),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  String _getStatusLabel(BuildContext context, OrderStatus status) {
    final l10n = context.l10n;
    switch (status) {
      case OrderStatus.pending:
        return l10n.orderStatusPending;
      case OrderStatus.paid:
        return l10n.orderStatusPaid;
      case OrderStatus.shipped:
        return l10n.orderStatusShipped;
      case OrderStatus.completed:
        return l10n.orderStatusCompleted;
      case OrderStatus.cancelled:
        return l10n.orderStatusCancelled;
      case OrderStatus.cancelledTimeout:
        return l10n.orderStatusCancelledTimeout;
      case OrderStatus.refunded:
        return l10n.orderStatusRefunded;
      case OrderStatus.partiallyRefunded:
        return l10n.orderStatusPartiallyRefunded;
      case OrderStatus.expired:
        return l10n.orderStatusExpired;
    }
  }

  Color _getStatusColor(OrderStatus status) {
    switch (status) {
      case OrderStatus.pending:
        return context.statusColors.warning;
      case OrderStatus.paid:
      case OrderStatus.shipped:
        return context.statusColors.info;
      case OrderStatus.completed:
        return context.statusColors.success;
      case OrderStatus.cancelled:
      case OrderStatus.cancelledTimeout:
      case OrderStatus.refunded:
        return context.statusColors.error;
      case OrderStatus.partiallyRefunded:
        return context.statusColors.info;
      case OrderStatus.expired:
        return Theme.of(context).colorScheme.onSurfaceVariant;
    }
  }

  // =============================================================================
  // OVERDUE INDICATOR HELPERS - OVERDUE ENFORCEMENT CLOSURE
  // =============================================================================

  /// Returns the color for the overdue badge based on tier.
  Color _getOverdueBadgeColor(String? overdueTier) {
    switch (overdueTier) {
      case 'overdue': // Tier 1
        return context.statusColors.warning; // Orange
      case 'severely_overdue': // Tier 2
      case 'critical_overdue': // Tier 3
        return context.statusColors.error; // Red
      default:
        return context.statusColors.warning; // Default to orange
    }
  }

  /// Returns the label for the overdue badge based on tier.
  String _getOverdueBadgeLabel(String? overdueTier) {
    switch (overdueTier) {
      case 'overdue':
        return context.l10n.orderOverdueBadgeWarning;
      case 'severely_overdue':
        return context.l10n.orderOverdueBadgeSevere;
      case 'critical_overdue':
        return context.l10n.orderOverdueBadgeCritical;
      default:
        return context.l10n.orderOverdueBadgeSevere;
    }
  }

  /// OWNER DECISION: Order empty states carry NO CTA — the previous
  /// "Explore Marketplace" button (which pushed the now-removed `/for-sale`
  /// browse route) is purged entirely. Do not reintroduce a button or an
  /// alternative navigation shortcut here.
  ///
  /// Messaging is status-aware: the All tab (status == null) may say "No
  /// Orders Yet" because a truly empty All list means the buyer has never
  /// ordered. A status-specific tab (Pending/Paid/...) must NOT claim that —
  /// orders may exist under other statuses — so it uses its own neutral copy.
  Widget _buildEmptyState(
    BuildContext context,
    bool isSeller,
    OrderStatus? status,
  ) {
    final l10n = context.l10n;
    if (isSeller) {
      // Seller incoming-orders empty state is unchanged (no CTA, owner-locked).
      return EmptyState(
        icon: Icons.storefront_outlined,
        title: l10n.emptyIncomingOrdersTitle,
        subtitle: l10n.emptyIncomingOrdersMessage,
      );
    }
    final isStatusTab = status != null;
    return EmptyState(
      icon: Icons.shopping_bag_outlined,
      title: isStatusTab
          ? l10n.emptyOrdersByStatusTitle
          : l10n.emptyOrdersTitle,
      subtitle: isStatusTab
          ? l10n.emptyOrdersByStatusMessage
          : l10n.emptyOrdersMessage,
    );
  }
}
