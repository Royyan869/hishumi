/// Seller Shipping Setup Screen
///
/// Lets a seller manage their **global** shipping options (the seller-wide
/// catalog of shipping methods). ForSales later select a subset of these
/// options at create/edit time.
///
/// ONE-PACKAGE CONTRACT (Owner-locked): create and edit always route to the
/// canonical setup screen ([RoutePaths.sellerShippingSetup]) where the option
/// identity (jenis ekspedisi, nama ekspedisi, catatan privat seller) and its
/// destinations (provinsi + tarif all-in ongkir+packing + kualifikasi kota)
/// are authored and saved as ONE unit. The old metadata-only bottom-sheet
/// form (name + type) is a killed design and must not be reintroduced.
///
/// Reuses the existing data layer entirely:
///   - [shippingNotifierProvider] for the options list + CRUD
///   - [ShippingRepository] under the hood
///   - catalog copy via `context.l10n` for UX honesty
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/shipping_state.dart';

class SellerShippingScreen extends ConsumerStatefulWidget {
  const SellerShippingScreen({super.key});

  @override
  ConsumerState<SellerShippingScreen> createState() =>
      _SellerShippingScreenState();
}

class _SellerShippingScreenState extends ConsumerState<SellerShippingScreen> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _reload());
  }

  void _reload() {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) return;
    ref.read(shippingNotifierProvider.notifier).loadShippingSetups();
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final state = ref.watch(shippingNotifierProvider);

    return Scaffold(
      appBar: AppBar(title: Text(context.l10n.shipping)),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: _openCreateSetup,
        backgroundColor: scheme.primary,
        icon: const Icon(Icons.add),
        label: Text(context.l10n.sellerShippingAddOptionShort),
      ),
      // Canonical bar-less screen (SAFE-AREA-10): `SafeArea` is the LIVE
      // system-inset authority for this body — the explicit ListView padding
      // below would otherwise disable ScrollView's automatic MediaQuery
      // padding. FAB overlay clearance sits ABOVE this inset
      // (`contentEnd = systemInset + fabClearance`).
      body: SafeArea(
        child: RefreshIndicator(
          onRefresh: () async => _reload(),
          child: _buildBody(state),
        ),
      ),
    );
  }

  Widget _buildBody(ShippingSetupsListState state) {
    if (state is ShippingSetupsListLoading ||
        state is ShippingSetupsListInitial) {
      return const Center(child: CircularProgressIndicator());
    }
    if (state is ShippingSetupsListError) {
      return _ErrorView(message: state.message, onRetry: _reload);
    }
    if (state is ShippingSetupsListLoaded) {
      if (state.options.isEmpty) {
        return _EmptyView(onCreate: _openCreateSetup);
      }
      return ListView.separated(
        physics: const AlwaysScrollableScrollPhysics(),
        // Bottom = FAB overlay clearance only (SAFE-AREA-10): the body
        // `SafeArea` above this list owns the live system inset, so this
        // constant no longer doubles as an inset stand-in.
        padding: const EdgeInsets.fromLTRB(
          AppMetrics.p16,
          AppMetrics.p16,
          AppMetrics.p16,
          AppMetrics.fabClearance,
        ),
        itemCount: state.options.length + 1,
        separatorBuilder: (_, _) => const SizedBox(height: 8),
        itemBuilder: (context, index) {
          if (index == 0) return const _HonestyBanner();
          final opt = state.options[index - 1];
          return _OptionRow(
            option: opt,
            onTap: () => _openEditSetup(opt),
            onEdit: () => _openEditSetup(opt),
            onDelete: () => _confirmDelete(opt),
          );
        },
      );
    }
    return const SizedBox.shrink();
  }

  /// Create mode — canonical one-package setup screen.
  Future<void> _openCreateSetup() async {
    final result = await context.push<ShippingSetup>(
      RoutePaths.sellerShippingSetup,
    );
    if (!mounted) return;
    if (result != null) {
      AppSnackBar.showSuccess(context, context.l10n.sellerShippingAdded);
    }
    _reload();
  }

  /// Edit mode — hydrate the canonical setup screen from the option ID.
  Future<void> _openEditSetup(ShippingSetup opt) async {
    final result = await context.push<ShippingSetup>(
      RoutePaths.sellerShippingSetup,
      extra: opt.id,
    );
    if (!mounted) return;
    if (result != null) {
      AppSnackBar.showSuccess(context, context.l10n.sellerShippingUpdated);
    }
    _reload();
  }

  Future<void> _confirmDelete(ShippingSetup opt) async {
    // F9(a) convergence: pure destructive yes/no decision consumes the
    // canonical AppDialog.confirm grammar (same order, tone, bool contract).
    final confirmed = await AppDialog.confirm(
      context: context,
      title: context.l10n.sellerShippingDeleteTitle,
      message: context.l10n.sellerShippingDeleteBody(opt.displayName),
      confirmLabel: context.l10n.sellerShippingDelete,
      cancelLabel: context.l10n.cancel,
      intent: AppDialogIntent.destructive,
    );
    if (!confirmed || !mounted) return;
    final ok = await ref
        .read(shippingNotifierProvider.notifier)
        .deleteShippingSetup(opt.id);
    if (!mounted) return;
    if (ok) {
      AppSnackBar.showSuccess(context, context.l10n.sellerShippingDeleted);
      _reload();
    } else {
      final s = ref.read(shippingNotifierProvider);
      final msg = s is ShippingSetupsListError
          ? apiFailureMessage(context.l10n, s.message) ?? s.message
          : context.l10n.sellerShippingDeleteLinked;
      AppSnackBar.showError(context, msg);
    }
  }
}

// =============================================================================
// EMPTY / ERROR / HONESTY BANNERS
// =============================================================================

class _HonestyBanner extends StatelessWidget {
  const _HonestyBanner();

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: scheme.secondary.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: scheme.secondary.withValues(alpha: 0.25)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            Icons.info_outline,
            size: AppIconSize.action,
            color: scheme.secondary,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  context.l10n.shippingHonestySellerManaged,
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: FontWeight.w600,
                    color: scheme.onSurface,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  context.l10n.sellerShippingHonestyBody,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _EmptyView extends StatelessWidget {
  final VoidCallback onCreate;
  const _EmptyView({required this.onCreate});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      // Same FAB clearance authority as the loaded list — no second
      // magic bottom value in this screen (SAFE-AREA-10).
      padding: const EdgeInsets.fromLTRB(
        AppMetrics.p24,
        AppMetrics.p48,
        AppMetrics.p24,
        AppMetrics.fabClearance,
      ),
      children: [
        const _HonestyBanner(),
        const SizedBox(height: 32),
        Icon(
          Icons.local_shipping_outlined,
          size: AppIconSize.display,
          color: scheme.onSurfaceVariant,
        ),
        const SizedBox(height: 16),
        Text(
          context.l10n.sellerShippingEmptyTitle,
          textAlign: TextAlign.center,
          style: context.typeRoles.titleSection.copyWith(
            fontWeight: FontWeight.bold,
          ),
        ),
        const SizedBox(height: 8),
        Text(
          context.l10n.sellerShippingEmptyBody,
          textAlign: TextAlign.center,
          style: context.typeRoles.bodyDense.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 24),
        ElevatedButton.icon(
          onPressed: onCreate,
          style: ElevatedButton.styleFrom(
            padding: const EdgeInsets.symmetric(vertical: AppMetrics.p16),
          ),
          icon: const Icon(Icons.add),
          label: Text(context.l10n.sellerShippingEmptyAction),
        ),
      ],
    );
  }
}

class _ErrorView extends StatelessWidget {
  final String message;
  final VoidCallback onRetry;
  const _ErrorView({required this.message, required this.onRetry});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      // L/R/top = visual gutter; bottom = FAB overlay clearance, the SAME
      // authority as the loaded/empty states (SAFE-AREA-11) — the body
      // `SafeArea` above owns the live system inset.
      padding: const EdgeInsets.fromLTRB(
        AppMetrics.p24,
        AppMetrics.p24,
        AppMetrics.p24,
        AppMetrics.fabClearance,
      ),
      children: [
        const SizedBox(height: 80),
        Icon(
          Icons.error_outline,
          size: AppIconSize.display,
          color: context.statusColors.error,
        ),
        const SizedBox(height: 16),
        Text(
          context.l10n.sellerShippingLoadFailed,
          textAlign: TextAlign.center,
          style: context.typeRoles.titleSection.copyWith(
            fontWeight: FontWeight.bold,
          ),
        ),
        const SizedBox(height: 8),
        Text(
          apiFailureMessage(context.l10n, message) ?? message,
          textAlign: TextAlign.center,
          style: context.typeRoles.bodyDense.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 24),
        ElevatedButton(
          onPressed: onRetry,
          child: Text(context.l10n.retryAction),
        ),
      ],
    );
  }
}

// =============================================================================
// LIST ROW
// =============================================================================

class _OptionRow extends StatelessWidget {
  final ShippingSetup option;
  final VoidCallback onTap;
  final VoidCallback onEdit;
  final VoidCallback onDelete;

  const _OptionRow({
    required this.option,
    required this.onTap,
    required this.onEdit,
    required this.onDelete,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final note = option.internalNote?.trim() ?? '';
    return Card(
      elevation: AppElevation.none,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppShape.r12),
        side: BorderSide(color: scheme.outlineVariant),
      ),
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(AppShape.r12),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(
            AppMetrics.p12,
            AppMetrics.p12,
            AppMetrics.p4,
            AppMetrics.p12,
          ),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              CircleAvatar(
                radius: 22,
                backgroundColor: scheme.primary.withValues(alpha: 0.1),
                child: Text(
                  option.emoji,
                  style: context.typeRoles.titleProminent,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      option.displayName,
                      style: context.typeRoles.titleCompact.copyWith(
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    // Seller-private note: visible ONLY on seller surfaces.
                    if (note.isNotEmpty) ...[
                      const SizedBox(height: 2),
                      Text(
                        context.l10n.sellerShippingNote(note),
                        style: context.typeRoles.labelMicro.copyWith(
                          fontStyle: FontStyle.italic,
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                    const SizedBox(height: 8),
                    Wrap(
                      spacing: 12,
                      runSpacing: 4,
                      children: [
                        _CoverageMetric(
                          icon: Icons.map_outlined,
                          label: context.l10n.sellerShippingProvinceCount(
                            option.provinceCount,
                          ),
                        ),
                        _CoverageMetric(
                          icon: Icons.location_city_outlined,
                          label: context.l10n.shippingCitiesCount(
                            option.cityCount.toString(),
                          ),
                        ),
                        _CoverageMetric(
                          icon: Icons.price_change_outlined,
                          label: context.l10n.shippingSpecialRatesCount(
                            option.specialRateCityCount,
                          ),
                        ),
                        _CoverageMetric(
                          icon: Icons.block_outlined,
                          label: context.l10n.shippingInactiveCount(
                            option.excludedCityCount,
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
              PopupMenuButton<String>(
                itemBuilder: (_) => [
                  PopupMenuItem(
                    value: 'edit',
                    child: Text(context.l10n.sellerShippingEditPackage),
                  ),
                  PopupMenuItem(
                    value: 'delete',
                    child: Text(context.l10n.sellerShippingDelete),
                  ),
                ],
                onSelected: (v) {
                  if (v == 'edit') onEdit();
                  if (v == 'delete') onDelete();
                },
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _CoverageMetric extends StatelessWidget {
  final IconData icon;
  final String label;

  const _CoverageMetric({required this.icon, required this.label});

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(
          icon,
          size: AppIconSize.inlineGlyph,
          color: Theme.of(context).colorScheme.onSurfaceVariant,
        ),
        const SizedBox(width: 4),
        Text(
          label,
          style: context.typeRoles.labelMicro.copyWith(
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }
}
