/// My ForSales Screen
///
/// Seller-facing screen to view and manage their own forSales.
/// Shows only forSales owned by the current seller.
/// Deleted/withdrawn forSales are hidden by default.
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/presentation/labels/relative_time_labels.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/shared/widgets/empty_state.dart';
import 'package:hishumi/shared/widgets/loading_indicator.dart';
import 'package:hishumi/shared/widgets/page_error_state.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/utils/for_sale_status_label.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/seller_management_row.dart';

/// Canonical My For Sale filter choices, in presentation order.
///
/// `null` is the synthetic "Semua Status" choice (no status restriction); the
/// remaining entries are the canonical [ForSaleStatus] values. This list is the
/// single source for tab identity, order, selected state and labels.
const List<ForSaleStatus?> _kMyForSaleFilters = <ForSaleStatus?>[
  null,
  ForSaleStatus.active,
  ForSaleStatus.sold,
  ForSaleStatus.withdrawn,
];

/// My ForSales Screen
///
/// Shows seller's own forSales with management actions:
/// - View forSale details
/// - Edit shipping selection (active only; content/price stay immutable)
/// - Delete forSale (soft delete - marks as withdrawn, hidden from default view)
class MyForSalesScreen extends ConsumerStatefulWidget {
  const MyForSalesScreen({super.key});

  @override
  ConsumerState<MyForSalesScreen> createState() => _MyForSalesScreenState();
}

class _MyForSalesScreenState extends ConsumerState<MyForSalesScreen>
    with SingleTickerProviderStateMixin {
  /// Default to showing only active forSales (excludes withdrawn/deleted).
  /// This is the single canonical filter state; the tabs only mutate it.
  ForSaleStatus? _statusFilter = ForSaleStatus.active;

  late final TabController _tabController;

  int get _selectedFilterIndex => _kMyForSaleFilters.indexOf(_statusFilter);

  @override
  void initState() {
    super.initState();
    _tabController = TabController(
      length: _kMyForSaleFilters.length,
      initialIndex: _selectedFilterIndex,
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

  /// Single synchronization authority for the tab bar and the domain filter.
  ///
  /// A tap (the [TabBar] animates the controller) and a horizontal swipe (the
  /// [TabBarView] page change) both land here, so [_statusFilter] can never
  /// disagree with the visible page. The guard makes the callback idempotent
  /// across the many notification ticks a single selection emits, avoiding
  /// duplicate `setState` work.
  void _handleTabChange() {
    final filter = _kMyForSaleFilters[_tabController.index];
    if (_statusFilter != filter) {
      setState(() => _statusFilter = filter);
    }
  }

  /// Single params authority for this management surface. Every read,
  /// refresh, retry, and post-delete invalidation goes through this exact
  /// key (page 1, pageSize 50, owner-inventory opt-in), so an invalidation
  /// can never miss the watched provider via a mismatched page size.
  ///
  /// includeWithdrawn: true — this is the owner's own management surface,
  /// so the status filter must be able to reach the canonical `withdrawn`
  /// state. The default filter (active) still hides withdrawn items until
  /// the seller asks for them.
  SellerForSalesParams _params(String sellerId) => SellerForSalesParams(
    sellerId: sellerId,
    page: 1,
    pageSize: 50,
    includeWithdrawn: true,
  );

  /// Single canonical reload: initial load, pull-to-refresh, every retry,
  /// and post-delete invalidation are this one operation. Failure is never
  /// rethrown or rendered raw — it stays in the provider state and renders
  /// as [PageErrorState] (no data yet) or the inline refresh banner
  /// (existing data preserved).
  Future<void> _reload(SellerForSalesParams params) async {
    try {
      // The reloaded collection reaches the screen through the provider
      // state, not through this future — `.then((_) {})` adapts it to
      // `Future<void>` so the `unused_result` contract is satisfied while
      // failures still propagate to the `catch` below.
      await ref.refresh(sellerForSalesProvider(params).future).then((_) {});
    } catch (_) {
      // No-op: the failure remains observable via async.hasError with the
      // last-known-good collection preserved in async.value.
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final scheme = Theme.of(context).colorScheme;
    final authState = ref.watch(authControllerProvider);

    if (authState is! AuthStateAuthenticated) {
      return _buildAuthRequired(context);
    }

    final sellerId = authState.user.id;
    final params = _params(sellerId);
    final forSalesAsync = ref.watch(sellerForSalesProvider(params));

    // Last-known-good collection. Present once the first request settles —
    // including during a refresh and after a failed refresh, where the
    // previous value is kept alongside the in-flight/failed state.
    final forSales = forSalesAsync.value ?? const <ForSale>[];

    return Scaffold(
      backgroundColor: scheme.surfaceContainerLowest,
      appBar: AppBar(
        title: Text(l10n.myForSalesScreenTitle),
        bottom: TabBar(
          controller: _tabController,
          isScrollable: true,
          tabs: [
            for (final filter in _kMyForSaleFilters)
              Tab(text: myForSaleFilterLabel(context.l10n, filter)),
          ],
        ),
      ),
      // LOADING FOUNDATION (owner-locked):
      // - No collection yet → first-load states only: LoadingIndicator,
      //   PageErrorState, or EmptyState.
      // - Collection present → it stays visible during refresh; the update
      //   indicator and refresh failure render inline, never as full-page
      //   loading/error.
      // SAFE-AREA-32: the body content owns the bottom system inset —
      // /seller/for-sale is a STANDALONE pushed route (ForSaleModule
      // top-level GoRoute, no shell bar), so no shell owns it. FAB
      // positioning stays the Scaffold endFloat authority, measured
      // OUTSIDE this SafeArea (never conflated with body inset).
      //
      // One page per canonical filter, each bound to the SAME [_tabController]
      // as the [TabBar] above so tap and horizontal swipe select the same page
      // and the visible content always matches [_statusFilter].
      body: SafeArea(
        child: TabBarView(
          controller: _tabController,
          children: [
            for (final filter in _kMyForSaleFilters)
              _buildFilterView(
                context,
                filter,
                forSalesAsync,
                forSales,
                params,
              ),
          ],
        ),
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () => _createNewForSale(context),
        backgroundColor: scheme.primary,
        icon: Icon(Icons.add, color: scheme.onPrimary),
        label: Text(
          context.l10n.createForSaleAction,
          style: TextStyle(color: scheme.onPrimary),
        ),
      ),
    );
  }

  /// One [TabBarView] page, parameterized by its canonical [filter].
  ///
  /// The page owns the exact same loading/error/empty/refresh handling as the
  /// former single scroll view; the only change is that the local status
  /// filter is the page's filter rather than the shared [_statusFilter]. The
  /// watched provider key ([params]) is untouched, so switching tabs never
  /// refetches the collection.
  Widget _buildFilterView(
    BuildContext context,
    ForSaleStatus? filter,
    AsyncValue<List<ForSale>> forSalesAsync,
    List<ForSale> forSales,
    SellerForSalesParams params,
  ) {
    // Apply status filter: show all if null, otherwise filter by this page's
    // status. Default is active, so withdrawn (deleted) For Sale stay hidden
    // until the seller opens the Withdrawn page.
    final filteredForSales = filter == null
        ? forSales
        : forSales.where((l) => l.status == filter).toList();

    return RefreshIndicator(
      onRefresh: () => _reload(params),
      child: CustomScrollView(
        physics: const AlwaysScrollableScrollPhysics(),
        slivers: [
          if (forSalesAsync.isLoading && forSales.isEmpty)
            // First request with no data → LoadingIndicator. Never
            // EmptyState (not yet loaded) and never a raw spinner.
            const SliverFillRemaining(
              hasScrollBody: false,
              child: Center(child: LoadingIndicator()),
            )
          else if (forSalesAsync.hasError && forSales.isEmpty)
            // CANONICAL page-level load error (PageErrorState): safe
            // localized copy only; the raw provider error never reaches
            // the screen. Retry re-executes the canonical reload.
            SliverFillRemaining(
              hasScrollBody: false,
              child: PageErrorState(onRetry: () => _reload(params)),
            )
          else if (filteredForSales.isEmpty)
            SliverFillRemaining(
              hasScrollBody: false,
              child: _buildEmptyState(
                context,
                collectionEmpty: forSales.isEmpty,
              ),
            )
          else ...[
            // Refresh with existing data: rows stay, update indication on top.
            if (forSalesAsync.isLoading)
              const SliverToBoxAdapter(
                child: LinearProgressIndicator(minHeight: 2),
              ),
            // Refresh failure: rows stay, inline banner with retry that
            // re-executes the canonical reload. Never a full-page error here.
            if (forSalesAsync.hasError)
              SliverToBoxAdapter(child: _buildRefreshErrorBanner(params)),
            SliverPadding(
              padding: const EdgeInsets.all(AppMetrics.p16),
              sliver: SliverList(
                delegate: SliverChildBuilderDelegate((context, index) {
                  final forSale = filteredForSales[index];
                  return _SellerForSaleManagementCard(
                    forSale: forSale,
                    onTap: () => _viewForSaleDetail(context, forSale.forSaleId),
                    onManageShipping: forSale.status == ForSaleStatus.active
                        ? () => _openShippingEditor(context, forSale)
                        : null,
                    onPublish: forSale.visibility == ForSaleVisibility.private
                        ? () => _publishForSale(context, forSale)
                        : null,
                    onRelist: forSale.canBeRelisted
                        ? () => _relistForSale(context, forSale)
                        : null,
                    onDelete: () => _deleteForSale(context, forSale),
                  );
                }, childCount: filteredForSales.length),
              ),
            ),
          ],
        ],
      ),
    );
  }

  /// Minimum bounded refresh-failure indication: persistent inline banner
  /// with safe localized copy ([pageErrorMessage]) and a retry action that
  /// re-executes the canonical reload. Not a new foundation — composition
  /// of canonical tokens for this screen, matching the Home / Chat /
  /// Search / Seller Auctions refresh banners.
  Widget _buildRefreshErrorBanner(SellerForSalesParams params) {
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
            TextButton(
              onPressed: () => _reload(params),
              child: Text(l10n.retryAction),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildAuthRequired(BuildContext context) {
    final l10n = context.l10n;
    return Scaffold(
      body: Center(
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.lock_outline,
              size: AppIconSize.display,
              color: Theme.of(context).colorScheme.primary,
            ),
            const SizedBox(height: 16),
            Text(
              l10n.myForSalesLoginTitle,
              style: context.typeRoles.titleProminent.copyWith(
                fontWeight: FontWeight.bold,
              ),
            ),
            const SizedBox(height: 8),
            Text(l10n.myForSalesLoginBody),
          ],
        ),
      ),
    );
  }

  /// Two distinct states, one renderer:
  /// - the seller has never listed anything → first-use empty with the ONE
  ///   primary action (create). The persistent FAB stays the screen-level
  ///   affordance, this is the state-level action.
  /// - listings exist but the active status tab matched none → filter empty
  ///   with a reset that returns to "Semua Status".
  Widget _buildEmptyState(
    BuildContext context, {
    required bool collectionEmpty,
  }) {
    final l10n = context.l10n;

    if (!collectionEmpty) {
      return EmptyState(
        icon: Icons.filter_alt_off_outlined,
        title: l10n.emptySearchTitle,
        subtitle: l10n.emptySearchMessage,
        actionLabel: l10n.resetFilterAction,
        // Single synchronization path: moving the controller to the synthetic
        // "Semua Status" page (index 0) drives [_handleTabChange], which
        // resets [_statusFilter] to null. No second filter mutation here.
        onAction: () => _tabController.index = 0,
      );
    }

    return EmptyState(
      icon: Icons.inventory_2_outlined,
      title: l10n.myForSalesTitle,
      subtitle: l10n.firstUseForSaleMessage,
      actionLabel: l10n.createForSaleAction,
      onAction: () => _createNewForSale(context),
    );
  }

  void _viewForSaleDetail(BuildContext context, String forSaleId) {
    context.push(
      RoutePaths.forSaleDetail.replaceFirst(':forSaleId', forSaleId),
    );
  }

  Future<void> _openShippingEditor(
    BuildContext context,
    ForSale forSale,
  ) async {
    await context.push<bool>(
      RoutePaths.sellerForSaleShippingPath(forSale.forSaleId),
    );
  }

  void _createNewForSale(BuildContext context) {
    context.push(RoutePaths.createForSale);
  }

  Future<void> _publishForSale(BuildContext context, ForSale forSale) async {
    final l10n = context.l10n;
    final confirmed = await AppDialog.confirm(
      context: context,
      title: 'Publikasikan penawaran?',
      message:
          'Penawaran ini akan berubah menjadi Public dan dapat ditemukan oleh pengguna lain di marketplace. Penawaran tetap menggunakan listing yang sama.',
      confirmLabel: 'Publikasikan',
      cancelLabel: l10n.cancel,
    );
    if (!confirmed || !mounted) return;

    final result = await ref
        .read(forSaleControllerProvider)
        .publishForSale(forSale.forSaleId);
    if (!mounted) return;
    await result.fold(
      (_) async {
        AppSnackBar.showError(context, l10n.pageErrorMessage);
        await _reload(_params(forSale.sellerId));
      },
      (_) async {
        AppSnackBar.showSuccess(context, 'Penawaran berhasil dipublikasikan.');
        await _reload(_params(forSale.sellerId));
      },
    );
  }

  Future<void> _relistForSale(BuildContext context, ForSale forSale) async {
    final confirmed = await AppDialog.confirm(
      context: context,
      title: 'Tayangkan ulang penawaran?',
      message:
          'Penawaran ini akan kembali aktif dengan listing yang sama (tanpa duplikat) dan dapat ditemukan lagi oleh pengguna lain di marketplace.',
      confirmLabel: 'Tayangkan ulang',
      cancelLabel: 'Batal',
    );
    if (!confirmed || !mounted) return;

    final result = await ref
        .read(forSaleControllerProvider)
        .relistForSale(forSale.forSaleId);
    if (!mounted) return;
    await result.fold(
      (_) async {
        AppSnackBar.showError(context, 'Penawaran gagal ditayangkan ulang.');
        await _reload(_params(forSale.sellerId));
      },
      (_) async {
        AppSnackBar.showSuccess(context, 'Penawaran berhasil ditayangkan ulang.');
        await _reload(_params(forSale.sellerId));
      },
    );
  }

  Future<void> _deleteForSale(BuildContext context, ForSale forSale) async {
    final l10n = context.l10n;
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.myForSaleDeleteTitle,
      message: l10n.myForSaleDeleteMessage(forSale.title),
      confirmLabel: l10n.myForSaleDeleteConfirm,
      cancelLabel: l10n.cancel,
      intent: AppDialogIntent.destructive,
    );

    if (confirmed && mounted) {
      final controller = ref.read(forSaleControllerProvider);
      final result = await controller.deleteForSale(forSale.forSaleId);

      if (mounted) {
        await result.fold(
          (_) async {
            AppSnackBar.showError(context, l10n.myForSaleDeleteFailed);
          },
          (_) async {
            AppSnackBar.showSuccess(context, l10n.myForSaleDeleted);
            // Canonical invalidation: the single reload path with the single
            // params authority — the watched key (page 1, pageSize 50,
            // owner-inventory opt-in) is rebuilt, so the collection is fresh.
            // A reload failure is not swallowed: it renders as the inline
            // refresh banner with retry, data preserved.
            await _reload(_params(forSale.sellerId));
          },
        );
      }
    }
  }
}

/// ForSale Card for My ForSales
class _SellerForSaleManagementCard extends StatelessWidget {
  final ForSale forSale;
  final VoidCallback onTap;
  final VoidCallback? onManageShipping;
  final VoidCallback? onPublish;
  final VoidCallback? onRelist;
  final VoidCallback onDelete;

  const _SellerForSaleManagementCard({
    required this.forSale,
    required this.onTap,
    required this.onManageShipping,
    required this.onPublish,
    required this.onRelist,
    required this.onDelete,
  });

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    return SellerManagementRow(
      onTap: onTap,
      leading: SellerManagementThumbnail(
        // THE canonical preview rule (proven derivative, else original; else
        // first video poster, else null) — one authority everywhere.
        imageUrl: forSale.media.previewImageUrl,
        // Product preview: the canonical 4:5 media frame (width fixed by the
        // row slot, height derived — never a forced tall composition).
        aspectRatio: 4 / 5,
      ),
      title: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Title row with status
          Row(
            children: [
              Expanded(
                child: Text(
                  forSale.title,
                  style: context.typeRoles.titleCompact.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              _StatusBadge(status: forSale.status),
              const SizedBox(width: AppMetrics.p4),
              _VisibilityBadge(visibility: forSale.visibility),
            ],
          ),
          if ((forSale.variety ?? '').trim().isNotEmpty) ...[
            const SizedBox(height: 4),
            CommerceMarketplaceCardProductIdentity(
              variety: forSale.variety,
              sizeCm: forSale.sizeCm,
            ),
          ],
          const SizedBox(height: 4),
          // Price
          Text(
            forSale.formattedPrice,
            style: context.typeRoles.titleCompact.copyWith(
              color: Theme.of(context).colorScheme.primary,
              fontWeight: FontWeight.bold,
            ),
          ),
          const SizedBox(height: 4),
          // Date
          Text(
            l10n.forSaleCreatedAt(
              context.formatRelativeTime(forSale.createdAt),
            ),
            style: context.typeRoles.labelMicro.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
      // Listing model is explicit authority. Unique never shows a stock value;
      // inventory keeps its model even when remaining stock is 1 (or 0).
      body: Row(
        children: [
          _InventoryModelBadge(model: forSale.inventoryModel),
          if (forSale.inventoryModel == ForSaleInventoryModel.inventory) ...[
            const SizedBox(width: AppMetrics.p8),
            Text(
              l10n.forSaleStockRemaining(forSale.stock),
              style: context.typeRoles.labelMicro.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ],
        ],
      ),
      trailing: PopupMenuButton<String>(
        onSelected: (value) {
          if (value == 'publish') {
            onPublish?.call();
          } else if (value == 'relist') {
            onRelist?.call();
          } else if (value == 'shipping') {
            onManageShipping?.call();
          } else if (value == 'delete') {
            onDelete();
          }
        },
        itemBuilder: (context) => [
          if (onPublish != null)
            PopupMenuItem(
              value: 'publish',
              child: Row(
                children: [
                  const Icon(Icons.public_outlined),
                  const SizedBox(width: 12),
                  Text('Publikasikan'),
                ],
              ),
            ),
          if (onRelist != null)
            PopupMenuItem(
              value: 'relist',
              child: Row(
                children: [
                  const Icon(Icons.replay_outlined),
                  const SizedBox(width: 12),
                  Text('Tayangkan ulang'),
                ],
              ),
            ),
          if (onManageShipping != null)
            PopupMenuItem(
              value: 'shipping',
              child: Row(
                children: [
                  const Icon(Icons.local_shipping_outlined),
                  const SizedBox(width: 12),
                  Text(l10n.shipping),
                ],
              ),
            ),
          PopupMenuItem(
            value: 'delete',
            child: Row(
              children: [
                Icon(
                  Icons.delete,
                  size: AppIconSize.action,
                  color: Theme.of(context).colorScheme.error,
                ),
                SizedBox(width: 12),
                Text(
                  l10n.delete,
                  style: TextStyle(color: Theme.of(context).colorScheme.error),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// Explicit listing model badge. The model comes from the persisted
/// [ForSaleInventoryModel]; it is never inferred from stock/quantity.
class _InventoryModelBadge extends StatelessWidget {
  final ForSaleInventoryModel model;

  const _InventoryModelBadge({required this.model});

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final label = switch (model) {
      ForSaleInventoryModel.unique => context.l10n.forSaleInventoryModelUnique,
      ForSaleInventoryModel.inventory =>
        context.l10n.forSaleInventoryModelInventory,
    };
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p8,
        vertical: AppMetrics.p4,
      ),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(AppShape.r8),
        border: Border.all(color: colorScheme.outlineVariant),
      ),
      child: Text(
        label,
        style: context.typeRoles.labelMicro.copyWith(
          fontWeight: FontWeight.w600,
          color: colorScheme.onSurfaceVariant,
        ),
      ),
    );
  }
}

class _VisibilityBadge extends StatelessWidget {
  final ForSaleVisibility visibility;

  const _VisibilityBadge({required this.visibility});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p8,
        vertical: AppMetrics.p4,
      ),
      decoration: BoxDecoration(
        color: visibility == ForSaleVisibility.private
            ? scheme.secondaryContainer
            : scheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (visibility == ForSaleVisibility.private) ...[
            const Icon(Icons.lock_outline, size: AppIconSize.inlineGlyph),
            const SizedBox(width: AppMetrics.p4),
          ],
          Text(
            forSaleVisibilityLabel(context.l10n, visibility),
            style: context.typeRoles.labelMicro.copyWith(
              fontWeight: FontWeight.w600,
            ),
          ),
        ],
      ),
    );
  }
}

/// Status Badge Widget
class _StatusBadge extends StatelessWidget {
  final ForSaleStatus status;

  const _StatusBadge({required this.status});

  @override
  Widget build(BuildContext context) {
    // Single label authority: the canonical presentation resolver.
    // This widget only owns the status -> color mapping, never the label.
    final label = forSaleStatusLabel(context.l10n, status);

    Color color;
    final scheme = Theme.of(context).colorScheme;
    switch (status) {
      case ForSaleStatus.active:
        color = context.statusColors.success;
        break;
      case ForSaleStatus.withdrawn:
        color = scheme.onSurfaceVariant;
        break;
      case ForSaleStatus.sold:
        color = scheme.primary;
        break;
    }

    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p8,
        vertical: AppMetrics.p4,
      ),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Text(
        label,
        style: context.typeRoles.labelMicro.copyWith(
          fontWeight: FontWeight.w600,
          color: color,
        ),
      ),
    );
  }
}
