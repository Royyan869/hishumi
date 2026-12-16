import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/shared/widgets/empty_state.dart';
import 'package:hishumi/shared/widgets/page_error_state.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/providers/discount_provider.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/discount_card.dart';

/// Screen untuk list semua discount milik seller
class SellerDiscountListScreen extends ConsumerStatefulWidget {
  const SellerDiscountListScreen({super.key});

  @override
  ConsumerState<SellerDiscountListScreen> createState() =>
      _SellerDiscountListScreenState();
}

class _SellerDiscountListScreenState
    extends ConsumerState<SellerDiscountListScreen>
    with SingleTickerProviderStateMixin {
  late TabController _tabController;
  bool _isToggleLoading = false;

  @override
  void initState() {
    super.initState();
    _tabController = TabController(length: 3, vsync: this);
  }

  @override
  void dispose() {
    _tabController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final authState = ref.watch(authControllerProvider);
    final currentUser = authState is AuthStateAuthenticated
        ? authState.user
        : null;

    if (currentUser == null) {
      return Scaffold(
        appBar: AppBar(title: Text(l10n.discountManageTitle)),
        body: Center(child: Text(l10n.discountLoginRequired)),
      );
    }

    final discountsAsync = ref.watch(sellerDiscountsProvider(currentUser.id));

    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.discountManageTitle),
        // Canonical Page Info trigger: the page owns the action, the
        // information surface is the canonical AppDialog.info.
        actions: [
          IconButton(
            icon: const Icon(Icons.help_outline),
            tooltip: l10n.discountManageGuideTooltip,
            onPressed: _showDiscountInfo,
          ),
        ],
        bottom: TabBar(
          controller: _tabController,
          tabs: [
            Tab(text: l10n.discountTabActive),
            Tab(text: l10n.discountTabExpired),
            Tab(text: l10n.discountTabInactive),
          ],
        ),
      ),
      body: SafeArea(
        child: discountsAsync.when(
          data: (discounts) {
            final activeDiscounts = discounts
                .where((d) => d.isActive && !d.isExpired)
                .toList();
            final expiredDiscounts = discounts
                .where((d) => d.isExpired)
                .toList();
            final inactiveDiscounts = discounts
                .where((d) => !d.isActive && !d.isExpired)
                .toList();

            return TabBarView(
              controller: _tabController,
              children: [
                _buildDiscountList(
                  context,
                  activeDiscounts,
                  l10n.discountEmptyActive,
                ),
                _buildDiscountList(
                  context,
                  expiredDiscounts,
                  l10n.discountEmptyExpired,
                ),
                _buildDiscountList(
                  context,
                  inactiveDiscounts,
                  l10n.discountEmptyInactive,
                ),
              ],
            );
          },
          loading: () => const Center(child: CircularProgressIndicator()),
          // CANONICAL page-level error (PageErrorState): safe localized copy
          // only. This screen never offered a retry action for the load
          // failure, so no onRetry is passed — behaviour unchanged.
          error: (error, stack) => const PageErrorState(),
        ),
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () => context.push(RoutePaths.sellerDiscountCreate),
        icon: const Icon(Icons.add),
        label: Text(l10n.discountCreateAction),
      ),
    );
  }

  Widget _buildDiscountList(
    BuildContext context,
    List<Discount> discounts,
    String emptyMessage,
  ) {
    if (discounts.isEmpty) {
      // Canonical empty state (shared EmptyState) — icon + title + hint,
      // not naked text like the old copy.
      return EmptyState(
        type: EmptyStateType.noData,
        icon: Icons.discount_outlined,
        title: emptyMessage,
        subtitle: context.l10n.discountEmptyBody,
      );
    }

    return ListView.builder(
      padding: const EdgeInsets.all(AppMetrics.p16),
      itemCount: discounts.length,
      itemBuilder: (context, index) {
        final discount = discounts[index];
        return DiscountCard(
          discount: discount,
          onTap: () {
            // TODO: Navigate to detail screen
          },
          onEdit: () => _handleEdit(discount),
          onToggleActive: _isToggleLoading
              ? null
              : (isActive) => _handleToggleActive(discount, isActive),
          isToggleLoading: _isToggleLoading,
          onDelete: () => _handleDelete(discount),
        );
      },
    );
  }

  void _handleEdit(Discount discount) {
    // Canonical edit route: the path identifies the discount, the loaded
    // entity travels as extra (owner-only management form).
    context.push(
      RoutePaths.sellerDiscountEditPath(discount.id),
      extra: discount,
    );
  }

  Future<void> _handleToggleActive(Discount discount, bool isActive) async {
    if (_isToggleLoading) return;
    final l10n = context.l10n;
    setState(() => _isToggleLoading = true);
    try {
      // Show confirmation if deactivating used discount
      if (!isActive && discount.currentUsageCount > 0) {
        final confirm = await AppDialog.confirm(
          context: context,
          title: l10n.discountDeactivateTitle,
          message: l10n.discountDeactivateUsedBody(discount.currentUsageCount),
          confirmLabel: l10n.discountDeactivateAction,
          cancelLabel: l10n.cancel,
        );

        if (!confirm) return;
      }

      // Create updated discount with toggled isActive status
      final updatedDiscount = Discount(
        id: discount.id,
        code: discount.code,
        description: discount.description,
        type: discount.type,
        value: discount.value,
        minPurchase: discount.minPurchase,
        totalUsageLimit: discount.totalUsageLimit,
        appliesTo: discount.appliesTo,
        sellerId: discount.sellerId,
        validUntil: discount.validUntil,
        isActive: isActive, // Toggle status
        currentUsageCount: discount.currentUsageCount,
        createdAt: discount.createdAt,
        createdBy: discount.createdBy,
      );

      final authState = ref.read(authControllerProvider);
      final currentUser = authState is AuthStateAuthenticated
          ? authState.user
          : null;

      // Explicit activation/deactivation: send the status this time.
      final updateUseCase = ref.read(updateDiscountUseCaseProvider);
      final result = await updateUseCase(updatedDiscount, includeStatus: true);

      if (!mounted) return;

      result.fold(
        (_) {
          AppSnackBar.showError(
            context,
            l10n.discountGenericError,
            duration: const Duration(seconds: 4),
          );
        },
        (updatedDiscount) {
          // Show success message
          AppSnackBar.showSuccess(
            context,
            isActive ? l10n.discountActivated : l10n.discountDeactivated,
          );

          // Refresh list
          if (currentUser != null) {
            ref.invalidate(sellerDiscountsProvider(currentUser.id));
          }
        },
      );
    } finally {
      if (mounted) setState(() => _isToggleLoading = false);
    }
  }

  Future<void> _handleDelete(Discount discount) async {
    final l10n = context.l10n;
    // A used discount can never be deleted: the dialog is a notice, not a
    // decision. An unused one is a destructive confirmation.
    if (discount.currentUsageCount > 0) {
      await AppDialog.info(
        context: context,
        title: l10n.discountDeleteTitle,
        message: l10n.discountDeleteUsedBody(discount.currentUsageCount),
        closeLabel: l10n.cancel,
      );
      return;
    }

    final confirm = await AppDialog.confirm(
      context: context,
      title: l10n.discountDeleteTitle,
      message: l10n.discountDeleteConfirmBody(discount.code),
      confirmLabel: l10n.delete,
      cancelLabel: l10n.cancel,
      intent: AppDialogIntent.destructive,
    );

    if (!confirm) return;

    final authState = ref.read(authControllerProvider);
    final currentUser = authState is AuthStateAuthenticated
        ? authState.user
        : null;

    // Call delete use case
    final deleteUseCase = ref.read(deleteDiscountUseCaseProvider);
    final result = await deleteUseCase(discount.id);

    if (!mounted) return;

    result.fold(
      (_) {
        AppSnackBar.showError(
          context,
          l10n.discountGenericError,
          duration: const Duration(seconds: 4),
        );
      },
      (_) {
        // Show success message
        AppSnackBar.showSuccess(context, l10n.discountDeleted);

        // Refresh list
        if (currentUser != null) {
          ref.invalidate(sellerDiscountsProvider(currentUser.id));
        }
      },
    );
  }

  /// Canonical Page Info / Help entry for this page.
  ///
  /// The surface is [AppDialog.info]; the page owns only the trigger and the
  /// information content (no local dialog authority).
  void _showDiscountInfo() {
    final l10n = context.l10n;
    AppDialog.info(
      context: context,
      title: l10n.discountGuideTitle,
      content: _buildDiscountInfoPost(context),
      closeLabel: l10n.discountGuideClose,
    );
  }

  Widget _buildDiscountInfoPost(BuildContext context) {
    final l10n = context.l10n;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        _buildDiscountFeatureSection(
          context: context,
          icon: Icons.edit_outlined,
          iconColor: Theme.of(context).colorScheme.onSurfaceVariant,
          title: l10n.discountGuideEditTitle,
          description: l10n.discountGuideEditBody,
          rules: [
            l10n.discountGuideEditRuleUnused,
            l10n.discountGuideEditRuleUsed,
          ],
        ),
        const SizedBox(height: 16),
        _buildDiscountFeatureSection(
          context: context,
          icon: Icons.visibility_off_outlined,
          iconColor: Theme.of(context).colorScheme.onSurfaceVariant,
          title: l10n.discountGuideToggleTitle,
          description: l10n.discountGuideToggleBody,
          rules: [
            l10n.discountGuideToggleRule1,
            l10n.discountGuideToggleRule2,
            l10n.discountGuideToggleRule3,
          ],
        ),
        const SizedBox(height: 16),
        _buildDiscountFeatureSection(
          context: context,
          icon: Icons.delete_outline,
          iconColor: context.statusColors.error,
          title: l10n.delete,
          description: l10n.discountGuideDeleteBody,
          rules: [
            l10n.discountGuideDeleteRule1,
            l10n.discountGuideDeleteRule2,
            l10n.discountGuideDeleteRule3,
          ],
        ),
        const SizedBox(height: 16),
        Container(
          padding: const EdgeInsets.all(AppMetrics.p12),
          decoration: BoxDecoration(
            color: context.statusColors.warning.withValues(alpha: 0.1),
            border: Border.all(color: context.statusColors.warning),
            borderRadius: BorderRadius.circular(AppShape.r8),
          ),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                Icons.lightbulb_outline,
                color: context.statusColors.warning,
                size: AppIconSize.action,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  l10n.discountGuideTip,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: context.statusColors.warning,
                  ),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildDiscountFeatureSection({
    required BuildContext context,
    required IconData icon,
    required Color iconColor,
    required String title,
    required String description,
    required List<String> rules,
  }) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Icon(icon, color: iconColor, size: AppIconSize.action),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                title,
                style: context.typeRoles.titleSection.copyWith(
                  fontWeight: FontWeight.bold,
                ),
                softWrap: true,
              ),
            ),
          ],
        ),
        const SizedBox(height: 8),
        Text(
          description,
          style: context.typeRoles.bodyDense.copyWith(
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
          softWrap: true,
        ),
        const SizedBox(height: 8),
        ...rules.map(
          (rule) => Padding(
            padding: const EdgeInsets.only(
              left: AppMetrics.p8,
              top: AppMetrics.p4,
            ),
            child: Text(
              rule,
              style: context.typeRoles.bodyDense.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              softWrap: true,
            ),
          ),
        ),
      ],
    );
  }
}
