/// Seller Earnings Screen
///
/// REAL implementation using backend API
/// Shows: lifetime_earnings, available_balance, total_withdrawn
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/presentation/labels/relative_time_labels.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_earnings.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_earning_history.dart';
import 'package:hishumi/domains/user/preference/seller/seller_di.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/providers/withdraw_notifier.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/widgets/withdraw_dialog.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet.dart';
import 'package:hishumi/domains/system/support/presentation/presentation.dart'; // R3.1: Import for showPreChatFormRefactored
import 'package:hishumi/domains/user/identity/verification/verification.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/withdrawal.dart';

/// Seller Earnings Screen
///
/// Displays seller earnings from backend API:
/// - Available Balance: Withdrawable balance (matured funds only)
/// - Pending Balance: Sum of escrow amounts for shipped/delivered orders
/// - Total Withdrawn: Sum of all COMPLETED withdrawal amounts
/// - Total Earned: Total credits ever received to SELLER_PAYABLE account
class SellerEarningsScreen extends ConsumerStatefulWidget {
  const SellerEarningsScreen({super.key});

  @override
  ConsumerState<SellerEarningsScreen> createState() =>
      _SellerEarningsScreenState();
}

class _SellerEarningsScreenState extends ConsumerState<SellerEarningsScreen>
    with WidgetsBindingObserver {
  // Ledger-derived earnings history (Riwayat Penghasilan). Kept as local,
  // explicitly-paged state: the section is a ledger read surface, so it owns
  // its own pagination loading/error/empty transitions.
  final List<SellerEarningRecord> _earningItems = [];
  int? _earningNextOffset;
  bool _earningLoading = true;
  bool _earningLoadingMore = false;
  String? _earningError;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    // Earnings is a payout surface. The verification status must be available
    // before the first withdraw decision, without requiring the seller to
    // visit Seller Verification first.
    Future.microtask(() {
      if (!mounted) return;
      ref.read(userVerificationNotifierProvider.notifier).ensureLoaded();
      _loadEarningsHistory(reset: true);
    });
  }

  Future<void> _loadEarningsHistory({required bool reset}) async {
    if (reset) {
      setState(() {
        _earningLoading = true;
        _earningError = null;
      });
    } else {
      if (_earningNextOffset == null || _earningLoadingMore) return;
      setState(() => _earningLoadingMore = true);
    }

    final offset = reset ? 0 : _earningNextOffset!;

    // A contract-mismatched/fake repository (or a transport failure) must not
    // become an unhandled async error — fold it into the error branch.
    Result<SellerEarningsHistoryPage> result;
    try {
      final repository = ref.read(sellerRepositoryProvider);
      result = await repository.getEarningsHistory(offset: offset);
    } catch (_) {
      if (!mounted) return;
      setState(() {
        if (reset) {
          _earningItems.clear();
          _earningNextOffset = null;
          _earningLoading = false;
        } else {
          _earningLoadingMore = false;
        }
        _earningError = context.l10n.sellerEarningsHistoryLoadFailed;
      });
      return;
    }
    if (!mounted) return;

    result.fold(
      (_) {
        setState(() {
          if (reset) {
            _earningItems.clear();
            _earningNextOffset = null;
            _earningLoading = false;
          } else {
            _earningLoadingMore = false;
          }
          _earningError = context.l10n.sellerEarningsHistoryLoadFailed;
        });
      },
      (page) {
        setState(() {
          if (reset) {
            _earningItems
              ..clear()
              ..addAll(page.items);
          } else {
            _earningItems.addAll(page.items);
          }
          _earningNextOffset = page.nextOffset;
          _earningLoading = false;
          _earningLoadingMore = false;
          _earningError = null;
        });
      },
    );
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state != AppLifecycleState.resumed) return;
    // Admin decisions can land while the app is backgrounded. Re-read the
    // canonical status on resume; a failed refresh preserves the known value.
    ref.read(userVerificationNotifierProvider.notifier).loadStatus(force: true);
  }

  @override
  Widget build(BuildContext context) {
    final authState = ref.watch(authControllerProvider);

    if (authState is! AuthStateAuthenticated) {
      return _buildError(context.l10n.sellerEarningsNotAuthenticated);
    }

    final sellerId = authState.user.id;
    final earningsAsync = ref.watch(sellerEarningsProvider(sellerId));

    return Scaffold(
      appBar: AppBar(
        title: Text(context.l10n.sellerEarningsTitle),
        // Canonical Page Info trigger: the page owns the action, the surface
        // is the shared AppDialog.info authority.
        actions: [
          IconButton(
            icon: const Icon(Icons.help_outline),
            tooltip: context.l10n.sellerHelpTooltip,
            onPressed: () => _showSellerInfo(earningsAsync.value),
          ),
        ],
      ),
      // Canonical body-level bottom-inset authority (SAFE-AREA-23): the ONE
      // `SafeArea` consumes the live system bottom inset for the CTA-bearing
      // data body. The scroll view's explicit `p16` padding is DESIGN spacing
      // only — an explicit scroll padding never inherits MediaQuery padding —
      // and the loading/error branches have no bottom content.
      body: earningsAsync.when(
        data: (earnings) =>
            SafeArea(child: _buildEarningsPost(earnings, sellerId)),
        loading: () => _buildLoading(),
        error: (e, _) =>
            _buildError(context.l10n.sellerEarningsLoadFailed(e.toString())),
      ),
    );
  }

  Widget _buildEarningsPost(SellerEarnings earnings, String sellerId) {
    final scheme = Theme.of(context).colorScheme;
    // PASS_18H: the fee is deducted FROM the requested amount, never added
    // on top, so the balance only needs to cover the minimum requested
    // amount itself (Rp 10,000) — not minimum + fee.
    const minimumWithdrawable = 10000.0;

    return RefreshIndicator(
      onRefresh: () async {
        ref.invalidate(sellerEarningsProvider(sellerId));
        await _loadEarningsHistory(reset: true);
        await ref
            .read(userVerificationNotifierProvider.notifier)
            .loadStatus(force: true);
      },
      child: SingleChildScrollView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.all(AppMetrics.p16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            // Available Balance Card (Primary)
            _buildBalanceCard(
              title: context.l10n.sellerBalanceAvailableTitle,
              subtitle: context.l10n.sellerBalanceAvailableSubtitle,
              amount: earnings.availableBalance,
              icon: Icons.account_balance_wallet,
              color: scheme.primary,
              onTap: earnings.availableBalance >= minimumWithdrawable
                  ? () => _showWithdrawDialog(
                      earnings.availableBalance,
                      withdrawalFeeAmount: earnings.withdrawalFeeAmount,
                    )
                  : null,
            ),

            const SizedBox(height: 16),

            // Lifetime Earnings Card
            _buildBalanceCard(
              title: context.l10n.sellerLifetimeEarningsTitle,
              subtitle: context.l10n.sellerLifetimeEarningsSubtitle,
              amount: earnings.lifetimeEarnings,
              icon: Icons.trending_up,
              color: context.statusColors.success,
            ),

            const SizedBox(height: 16),

            // Total Withdrawn Card
            _buildBalanceCard(
              title: context.l10n.sellerTotalWithdrawnTitle,
              subtitle: context.l10n.sellerTotalWithdrawnSubtitle,
              amount: earnings.totalWithdrawn,
              icon: Icons.download_done,
              color: scheme.secondary,
            ),

            const SizedBox(height: 24),

            // Earnings History Section — credited income per order (ledger).
            _buildEarningsHistorySection(),

            const SizedBox(height: 24),

            // Withdrawal History Section
            _buildWithdrawalHistorySection(),

            const SizedBox(height: 24),

            // Bank Account — required for withdrawal.
            _buildManageBankAccountCard(context),

            const SizedBox(height: 24),

            // Withdrawal Button
            if (earnings.availableBalance >= minimumWithdrawable)
              _buildWithdrawButton(
                earnings.availableBalance,
                withdrawalFeeAmount: earnings.withdrawalFeeAmount,
              )
            else
              _buildMinBalanceInfo(earnings.withdrawalFeeAmount),
          ],
        ),
      ),
    );
  }

  Widget _buildBalanceCard({
    required String title,
    required String subtitle,
    required double amount,
    required IconData icon,
    required Color color,
    VoidCallback? onTap,
  }) {
    return Card(
      // Canonical card direction is flat — emphasis comes from colour,
      // never from shadow. Matches every other balance card on this screen.
      elevation: AppElevation.none,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(AppShape.r12),
        child: Padding(
          padding: const EdgeInsets.all(AppMetrics.p16),
          child: Row(
            children: [
              Container(
                width: 48,
                height: 48,
                decoration: BoxDecoration(
                  color: color.withValues(alpha: 0.1),
                  borderRadius: BorderRadius.circular(AppShape.r12),
                ),
                child: Icon(icon, color: color, size: AppIconSize.header),
              ),
              const SizedBox(width: 16),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      style: context.typeRoles.labelMicro.copyWith(
                        color: Theme.of(context).colorScheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      AppFormatters.formatCurrency(amount),
                      style: context.typeRoles.titleSection.copyWith(
                        fontWeight: FontWeight.bold,
                        color: color,
                      ),
                    ),
                    Text(
                      subtitle,
                      style: context.typeRoles.labelMicro.copyWith(
                        color: Theme.of(context).colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
              if (onTap != null)
                Icon(
                  Icons.arrow_forward_ios,
                  size: AppIconSize.inlineGlyph,
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildManageBankAccountCard(BuildContext context) {
    return Card(
      elevation: AppElevation.raised,
      child: InkWell(
        onTap: () => context.push(RoutePaths.sellerBankAccounts),
        borderRadius: BorderRadius.circular(AppShape.r12),
        child: Padding(
          padding: const EdgeInsets.all(AppMetrics.p16),
          child: Row(
            children: [
              Icon(
                Icons.account_balance,
                color: Theme.of(context).colorScheme.primary,
                size: AppIconSize.header,
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      context.l10n.sellerBankAccountCardTitle,
                      style: context.typeRoles.bodyDense.copyWith(
                        fontWeight: FontWeight.w600,
                        color: Theme.of(context).colorScheme.onSurface,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      context.l10n.sellerBankAccountCardBody,
                      style: context.typeRoles.labelMicro.copyWith(
                        color: Theme.of(context).colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
              Icon(
                Icons.arrow_forward_ios,
                size: AppIconSize.inlineGlyph,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildWithdrawButton(
    double availableBalance, {
    required double withdrawalFeeAmount,
  }) {
    return SizedBox(
      width: double.infinity,
      child: ElevatedButton(
        onPressed: () => _showWithdrawDialog(
          availableBalance,
          withdrawalFeeAmount: withdrawalFeeAmount,
        ),
        style: ElevatedButton.styleFrom(
          padding: const EdgeInsets.symmetric(vertical: AppMetrics.p16),
        ),
        child: Text(
          context.l10n.sellerWithdrawAction,
          style: Theme.of(
            context,
          ).textTheme.labelLarge?.copyWith(fontWeight: FontWeight.bold),
        ),
      ),
    );
  }

  Widget _buildMinBalanceInfo(double withdrawalFeeAmount) {
    final scheme = Theme.of(context).colorScheme;
    return Card(
      elevation: AppElevation.raised,
      color: scheme.surfaceContainer,
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p16),
        child: Row(
          children: [
            Icon(Icons.info_outline, color: scheme.onSurfaceVariant),
            const SizedBox(width: 12),
            Expanded(
              child: Text(
                context.l10n.sellerMinWithdrawInfo(
                  AppFormatters.formatCurrency(WithdrawRequest.minAmount),
                  AppFormatters.formatCurrency(withdrawalFeeAmount),
                ),
                style: context.typeRoles.bodyDense.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildLoading() {
    return const Center(child: CircularProgressIndicator());
  }

  Widget _buildError(String message) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p24),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.error_outline,
              size: AppIconSize.display,
              color: Theme.of(context).colorScheme.error,
            ),
            const SizedBox(height: 16),
            Text(
              context.l10n.sellerEarningsErrorTitle,
              style: context.typeRoles.titleSection.copyWith(
                fontWeight: FontWeight.bold,
                color: Theme.of(context).colorScheme.onSurface,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              message,
              style: context.typeRoles.bodyDense.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 24),
            ElevatedButton(
              onPressed: () {
                final authState = ref.read(authControllerProvider);
                if (authState is AuthStateAuthenticated) {
                  ref.invalidate(sellerEarningsProvider(authState.user.id));
                }
              },
              child: Text(context.l10n.retryAction),
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _showWithdrawDialog(
    double availableBalance, {
    required double withdrawalFeeAmount,
  }) async {
    final success = await showWithdrawDialog(
      context,
      availableBalance,
      withdrawalFeeAmount: withdrawalFeeAmount,
    );

    if (success && mounted) {
      // Show success message (TRUTHFUL - indicates manual processing)
      AppSnackBar.showSuccess(
        context,
        context.l10n.sellerWithdrawRequested,
        duration: const Duration(seconds: 3),
      );

      // Refresh earnings data
      final authState = ref.read(authControllerProvider);
      if (authState is AuthStateAuthenticated) {
        ref.invalidate(sellerEarningsProvider(authState.user.id));
      }
    }
  }

  /// Earnings History Section (Riwayat Penghasilan)
  ///
  /// Order-level ledger earnings, one row per credited order — distinct from
  /// the payout lifecycle shown by [ _buildWithdrawalHistorySection ].
  /// Newest credit first; tap a row to open its per-order breakdown.
  Widget _buildEarningsHistorySection() {
    final scheme = Theme.of(context).colorScheme;

    return Card(
      elevation: AppElevation.raised,
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Flexible(
                  child: Row(
                    children: [
                      Icon(
                        Icons.savings_outlined,
                        size: AppIconSize.action,
                        color: scheme.onSurfaceVariant,
                      ),
                      const SizedBox(width: 8),
                      Flexible(
                        child: Text(
                          context.l10n.sellerEarningsHistoryTitle,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: context.typeRoles.titleCompact.copyWith(
                            fontWeight: FontWeight.bold,
                            color: scheme.onSurface,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
                Flexible(
                  child: TextButton(
                    onPressed: () => _loadEarningsHistory(reset: true),
                    child: Text(
                      context.l10n.refreshAction,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 12),
            if (_earningLoading)
              const Padding(
                padding: EdgeInsets.symmetric(vertical: AppMetrics.p24),
                child: Center(child: CircularProgressIndicator()),
              )
            else if (_earningError != null && _earningItems.isEmpty)
              _buildEarningsHistoryError(scheme)
            else if (_earningItems.isEmpty)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: AppMetrics.p24),
                child: Column(
                  children: [
                    Icon(
                      Icons.receipt_long_outlined,
                      size: AppIconSize.display,
                      color: scheme.onSurfaceVariant,
                    ),
                    const SizedBox(height: 12),
                    Text(
                      context.l10n.sellerEarningsHistoryEmpty,
                      textAlign: TextAlign.center,
                      style: context.typeRoles.bodyDense.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              )
            else ...[
              Column(
                children: _earningItems
                    .map((item) => _buildEarningTile(context, item))
                    .toList(),
              ),
              if (_earningError != null) ...[
                const SizedBox(height: 8),
                _buildEarningsHistoryError(scheme),
              ],
              if (_earningNextOffset != null || _earningLoadingMore) ...[
                const SizedBox(height: 12),
                if (_earningLoadingMore)
                  const Center(child: CircularProgressIndicator())
                else
                  SizedBox(
                    width: double.infinity,
                    child: OutlinedButton(
                      onPressed: () => _loadEarningsHistory(reset: false),
                      child: Text(
                        context.l10n.sellerEarningsHistoryLoadMore,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ),
                  ),
              ],
            ],
          ],
        ),
      ),
    );
  }

  Widget _buildEarningsHistoryError(ColorScheme scheme) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: AppMetrics.p16),
      child: Row(
        children: [
          Icon(
            Icons.error_outline,
            size: AppIconSize.action,
            color: scheme.error,
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Text(
              context.l10n.sellerEarningsHistoryLoadFailed,
              style: context.typeRoles.bodyDense.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ),
          TextButton(
            onPressed: () => _loadEarningsHistory(reset: true),
            child: Text(
              context.l10n.retryAction,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildEarningTile(BuildContext context, SellerEarningRecord item) {
    final scheme = Theme.of(context).colorScheme;
    final statusColor = _earningStatusColor(context, item.financialStatus);
    final statusLabel = _earningStatusLabel(context, item.financialStatus);

    return Padding(
      padding: const EdgeInsets.symmetric(vertical: AppMetrics.p8),
      child: Material(
        color: scheme.surfaceContainerLow,
        borderRadius: BorderRadius.circular(AppShape.r8),
        child: InkWell(
          onTap: () => _showEarningDetail(item),
          borderRadius: BorderRadius.circular(AppShape.r8),
          child: Container(
            padding: const EdgeInsets.all(AppMetrics.p12),
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(AppShape.r8),
              border: Border.all(color: scheme.outlineVariant),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Flexible(
                      child: Text(
                        item.displayNumber,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: context.typeRoles.titleCompact.copyWith(
                          fontWeight: FontWeight.bold,
                          color: scheme.onSurface,
                        ),
                      ),
                    ),
                    const SizedBox(width: 12),
                    Flexible(
                      child: Text(
                        AppFormatters.formatCurrency(item.netAmount),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        textAlign: TextAlign.end,
                        style: context.typeRoles.titleCompact.copyWith(
                          fontWeight: FontWeight.bold,
                          color: item.netAmount >= 0
                              ? context.statusColors.success
                              : scheme.error,
                        ),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 8),
                Row(
                  children: [
                    Icon(
                      item.isAuction
                          ? Icons.gavel_outlined
                          : Icons.storefront_outlined,
                      size: AppIconSize.inlineGlyph,
                      color: scheme.onSurfaceVariant,
                    ),
                    const SizedBox(width: 4),
                    Flexible(
                      child: Text(
                        item.isAuction
                            ? context.l10n.sellerEarningSourceAuction
                            : context.l10n.sellerEarningSourceForSale,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: context.typeRoles.labelMicro.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                    const SizedBox(width: 12),
                    Flexible(
                      child: Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: AppMetrics.p8,
                          vertical: AppMetrics.p4,
                        ),
                        decoration: BoxDecoration(
                          color: statusColor.withValues(alpha: 0.1),
                          borderRadius: BorderRadius.circular(AppShape.r4),
                        ),
                        child: Text(
                          statusLabel,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: context.typeRoles.labelMicro.copyWith(
                            fontWeight: FontWeight.w600,
                            color: statusColor,
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 8),
                Row(
                  children: [
                    Icon(
                      Icons.calendar_today,
                      size: AppIconSize.inlineGlyph,
                      color: scheme.onSurfaceVariant,
                    ),
                    const SizedBox(width: 4),
                    Flexible(
                      child: Text(
                        context.formatters.formatDateTime(item.creditedAt),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: context.typeRoles.labelMicro.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Color _earningStatusColor(BuildContext context, String financialStatus) {
    switch (financialStatus) {
      case 'refund_adjusted':
        return context.statusColors.warning;
      case 'refunded':
        return context.statusColors.error;
      case 'released':
      default:
        return context.statusColors.success;
    }
  }

  String _earningStatusLabel(BuildContext context, String financialStatus) {
    switch (financialStatus) {
      case 'refund_adjusted':
        return context.l10n.sellerEarningStatusRefundAdjusted;
      case 'refunded':
        return context.l10n.sellerEarningStatusRefunded;
      case 'released':
      default:
        return context.l10n.sellerEarningStatusReleased;
    }
  }

  /// Per-order earning detail sheet (sheet owns geometry, this widget owns
  /// only content). Fetch is isolated to the sheet so the list stays fast.
  void _showEarningDetail(SellerEarningRecord item) {
    // Evaluation here must not throw synchronously into the tap handler —
    // fold provider creation / transport failures into the sheet's error path.
    final future = Future<Result<SellerEarningRecord>>(() async {
      try {
        final repository = ref.read(sellerRepositoryProvider);
        return await repository.getEarningDetail(item.orderId);
      } catch (_) {
        return Result<SellerEarningRecord>.error('load_failed');
      }
    });

    AppBottomSheetBase.show<void>(
      context: context,
      title: context.l10n.sellerEarningDetailTitle,
      padding: const EdgeInsets.all(AppMetrics.p16),
      content: FutureBuilder<Result<SellerEarningRecord>>(
        future: future,
        builder: (context, snapshot) {
          // `hasData`/`hasError` is the unambiguous settled signal; the
          // imported ConnectionState symbol is ambiguous here.
          if (!snapshot.hasData && !snapshot.hasError) {
            return const Padding(
              padding: EdgeInsets.symmetric(vertical: AppMetrics.p24),
              child: Center(child: CircularProgressIndicator()),
            );
          }
          final result = snapshot.data;
          final detail = result?.data;
          if (detail == null) {
            return Padding(
              padding: const EdgeInsets.symmetric(vertical: AppMetrics.p24),
              child: Text(
                context.l10n.sellerEarningsHistoryLoadFailed,
                style: context.typeRoles.bodyDense.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            );
          }
          return _EarningDetailPost(item: detail);
        },
      ),
    );
  }

  /// Withdrawal History Section
  ///
  /// Shows seller's transaction/withdrawal history with:
  /// - Date
  /// - Amount
  /// - Status (pending, processing, completed, failed)
  /// - Bank info snapshot
  Widget _buildWithdrawalHistorySection() {
    final historyAsync = ref.watch(withdrawalHistoryProvider);
    final scheme = Theme.of(context).colorScheme;

    return Card(
      elevation: AppElevation.raised,
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Flexible(
                  child: Row(
                    children: [
                      Icon(
                        Icons.history,
                        size: AppIconSize.action,
                        color: scheme.onSurfaceVariant,
                      ),
                      const SizedBox(width: 8),
                      Flexible(
                        child: Text(
                          context.l10n.sellerWithdrawalHistoryTitle,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: context.typeRoles.titleCompact.copyWith(
                            fontWeight: FontWeight.bold,
                            color: scheme.onSurface,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
                Flexible(
                  child: TextButton(
                    onPressed: () {
                      ref.invalidate(withdrawalHistoryProvider);
                    },
                    child: Text(context.l10n.refreshAction),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 12),
            historyAsync.when(
              data: (withdrawals) {
                if (withdrawals.isEmpty) {
                  return Padding(
                    padding: const EdgeInsets.symmetric(
                      vertical: AppMetrics.p24,
                    ),
                    child: Center(
                      child: Column(
                        children: [
                          Icon(
                            Icons.receipt_long_outlined,
                            size: AppIconSize.display,
                            color: scheme.onSurfaceVariant,
                          ),
                          const SizedBox(height: 12),
                          Text(
                            context.l10n.sellerWithdrawalEmpty,
                            style: context.typeRoles.bodyDense.copyWith(
                              color: scheme.onSurfaceVariant,
                            ),
                          ),
                        ],
                      ),
                    ),
                  );
                }

                return Column(
                  children: withdrawals
                      .map((w) => _buildWithdrawalTile(context, w))
                      .toList(),
                );
              },
              loading: () => const Padding(
                padding: EdgeInsets.symmetric(vertical: AppMetrics.p24),
                child: Center(child: CircularProgressIndicator()),
              ),
              error: (_, _) => Padding(
                padding: const EdgeInsets.symmetric(vertical: AppMetrics.p16),
                child: Text(
                  context.l10n.sellerWithdrawalHistoryFailed,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildWithdrawalTile(BuildContext context, Withdrawal withdrawal) {
    final scheme = Theme.of(context).colorScheme;
    final statusColor = _getStatusColor(context, withdrawal.status);
    final statusLabel = _getStatusLabel(context, withdrawal.status);

    return Padding(
      padding: const EdgeInsets.symmetric(vertical: AppMetrics.p8),
      child: Container(
        padding: const EdgeInsets.all(AppMetrics.p12),
        decoration: BoxDecoration(
          color: scheme.surfaceContainerLow,
          borderRadius: BorderRadius.circular(AppShape.r8),
          border: Border.all(color: scheme.outlineVariant),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Flexible(
                  child: Text(
                    AppFormatters.formatCurrency(withdrawal.amount),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: context.typeRoles.titleCompact.copyWith(
                      fontWeight: FontWeight.bold,
                      color: scheme.onSurface,
                    ),
                  ),
                ),
                Flexible(
                  child: Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: AppMetrics.p8,
                      vertical: AppMetrics.p4,
                    ),
                    decoration: BoxDecoration(
                      color: statusColor.withValues(alpha: 0.1),
                      borderRadius: BorderRadius.circular(AppShape.r4),
                    ),
                    child: Text(
                      statusLabel,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: context.typeRoles.labelMicro.copyWith(
                        fontWeight: FontWeight.w600,
                        color: statusColor,
                      ),
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            // Relative withdrawal timestamp + optional bank snapshot.
            // Timestamp is secondary metadata: Flexible + single-line
            // ellipsis. Bank body stays Expanded (soft ellipsis).
            // Formatter authority is context.formatRelativeTime.
            Row(
              children: [
                Icon(
                  Icons.calendar_today,
                  size: AppIconSize.inlineGlyph,
                  color: scheme.onSurfaceVariant,
                ),
                const SizedBox(width: 4),
                Flexible(
                  child: Text(
                    context.formatRelativeTime(withdrawal.createdAt),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: context.typeRoles.labelMicro.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ),
                if (withdrawal.bankNameSnapshot != null) ...[
                  const SizedBox(width: 16),
                  Icon(
                    Icons.account_balance,
                    size: AppIconSize.inlineGlyph,
                    color: scheme.onSurfaceVariant,
                  ),
                  const SizedBox(width: 4),
                  Expanded(
                    child: Text(
                      withdrawal.bankNameSnapshot!,
                      style: context.typeRoles.labelMicro.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                ],
              ],
            ),
            if (withdrawal.accountNumberSnapshot != null)
              Padding(
                padding: const EdgeInsets.only(top: AppMetrics.p4),
                child: Row(
                  children: [
                    const SizedBox(width: 18),
                    Flexible(
                      child: Text(
                        '**** ${withdrawal.accountNumberSnapshot!.substring(withdrawal.accountNumberSnapshot!.length - 4)}',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: context.typeRoles.labelMicro.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
          ],
        ),
      ),
    );
  }

  Color _getStatusColor(BuildContext context, WithdrawalStatus status) {
    switch (status) {
      case WithdrawalStatus.settled:
      case WithdrawalStatus.completed:
        return context.statusColors.success;
      case WithdrawalStatus.requested:
      case WithdrawalStatus.processing:
      case WithdrawalStatus.submitted:
      case WithdrawalStatus.settling:
      case WithdrawalStatus.pilotBlocked:
        return context.statusColors.warning;
      case WithdrawalStatus.failed:
      case WithdrawalStatus.failedRetryable:
      case WithdrawalStatus.failedFinal:
        return context.statusColors.error;
      case WithdrawalStatus.unknown:
        return Theme.of(context).colorScheme.outline;
    }
  }

  String _getStatusLabel(BuildContext context, WithdrawalStatus status) {
    final l10n = context.l10n;
    switch (status) {
      case WithdrawalStatus.requested:
        return l10n.withdrawalStatusRequested;
      case WithdrawalStatus.processing:
        return l10n.withdrawalStatusProcessing;
      case WithdrawalStatus.submitted:
        return l10n.withdrawalStatusSubmitted;
      case WithdrawalStatus.settling:
        return l10n.withdrawalStatusSettling;
      case WithdrawalStatus.settled:
      case WithdrawalStatus.completed:
        return l10n.withdrawalStatusSettled;
      case WithdrawalStatus.failed:
        return l10n.withdrawalStatusFailed;
      case WithdrawalStatus.failedRetryable:
        return l10n.withdrawalStatusFailedRetryable;
      case WithdrawalStatus.failedFinal:
        return l10n.withdrawalStatusFailedFinal;
      case WithdrawalStatus.pilotBlocked:
        return l10n.withdrawalStatusPilotBlocked;
      case WithdrawalStatus.unknown:
        return l10n.withdrawalStatusUnknown;
    }
  }

  /// Canonical Page Info / Help surface for the earnings page.
  ///
  /// The page owns the trigger; the surface is the shared `AppDialog.info`.
  /// This consolidates the detailed balance definitions, the withdrawal
  /// minimum/fee explanation, and the withdrawal help actions that used to
  /// occupy inline cards. Financial truth comes from the existing authorities
  /// ([WithdrawRequest.minAmount] and the backend-provided fee) — no new rule
  /// is introduced.
  void _showSellerInfo(SellerEarnings? earnings) {
    final feeAmount = earnings?.withdrawalFeeAmount ?? 0.0;
    AppDialog.info(
      context: context,
      title: context.l10n.sellerEarningsInfoTitle,
      content: _buildSellerInfoPost(context, feeAmount),
      closeLabel: context.l10n.close,
    );
  }

  Widget _buildSellerInfoPost(BuildContext context, double feeAmount) {
    final scheme = Theme.of(context).colorScheme;
    final authState = ref.read(authControllerProvider);
    final userId = authState is AuthStateAuthenticated
        ? authState.user.id
        : null;
    final userName = authState is AuthStateAuthenticated
        ? authState.user.username
        : null;
    final userAvatar = authState is AuthStateAuthenticated
        ? authState.user.avatarUrl
        : null;

    final feeCopy = feeAmount > 0
        ? context.l10n.sellerWithdrawalFeeCopy(
            AppFormatters.formatCurrency(feeAmount),
          )
        : '';

    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _buildSellerInfoSection(
          context,
          title: context.l10n.sellerBalanceAvailableTitle,
          body: context.l10n.sellerBalanceAvailableInfo,
        ),
        const SizedBox(height: 12),
        _buildSellerInfoSection(
          context,
          title: context.l10n.sellerWithdrawalInfoTitle,
          body: context.l10n.sellerWithdrawalInfoBody(
            AppFormatters.formatCurrency(WithdrawRequest.minAmount),
            feeCopy,
          ),
        ),
        const SizedBox(height: 16),
        Text(
          context.l10n.sellerWithdrawalHelpTitle,
          style: context.typeRoles.titleCompact.copyWith(
            fontWeight: FontWeight.bold,
            color: scheme.onSurface,
          ),
        ),
        const SizedBox(height: 4),
        Text(
          context.l10n.sellerWithdrawalHelpBody,
          style: context.typeRoles.bodyDense.copyWith(
            height: 1.5,
            color: scheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 12),
        Builder(
          builder: (dialogContext) => Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              OutlinedButton.icon(
                onPressed: () {
                  Navigator.of(dialogContext).pop();
                  context.push(RoutePaths.helpCenter);
                },
                icon: const Icon(
                  Icons.article_outlined,
                  size: AppIconSize.inlineGlyph,
                ),
                label: Text(context.l10n.sellerWithdrawalGuideAction),
              ),
              const SizedBox(height: 8),
              ElevatedButton.icon(
                onPressed: userId != null
                    ? () {
                        Navigator.of(dialogContext).pop();
                        showPreChatFormRefactored(
                          context,
                          userId: userId,
                          userName: userName ?? context.l10n.chatUnknownUser,
                          userAvatar: userAvatar,
                        );
                      }
                    : null,
                icon: const Icon(
                  Icons.support_agent,
                  size: AppIconSize.inlineGlyph,
                ),
                label: Text(context.l10n.orderContactSupport),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildSellerInfoSection(
    BuildContext context, {
    required String title,
    required String body,
  }) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          title,
          style: context.typeRoles.bodyDense.copyWith(
            fontWeight: FontWeight.w600,
            color: Theme.of(context).colorScheme.onSurface,
          ),
        ),
        const SizedBox(height: 4),
        Text(
          body,
          style: context.typeRoles.bodyDense.copyWith(
            height: 1.5,
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }
}

/// Per-order earning detail. Reuses the canonical breakdown identities from
/// Seller Order Detail (price − discount + shipping − service fee = net);
/// no new financial formula is introduced. The backend supplies the ledger
/// net and the platform commission actually retained for this order.
class _EarningDetailPost extends StatelessWidget {
  const _EarningDetailPost({required this.item});

  final SellerEarningRecord item;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final isAuction = item.isAuction;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Icon(
              isAuction ? Icons.gavel_outlined : Icons.storefront_outlined,
              size: AppIconSize.action,
              color: scheme.primary,
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Text(
                item.displayNumber,
                style: context.typeRoles.titleSection.copyWith(
                  fontWeight: FontWeight.bold,
                  color: scheme.onSurface,
                ),
              ),
            ),
          ],
        ),
        const SizedBox(height: 4),
        Text(
          isAuction
              ? context.l10n.sellerEarningSourceAuction
              : context.l10n.sellerEarningSourceForSale,
          style: context.typeRoles.labelMicro.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 4),
        Text(
          context.formatters.formatDateTime(item.creditedAt),
          style: context.typeRoles.labelMicro.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 24),

        // Product / winning-bid price
        _EarningDetailRow(
          label: isAuction
              ? context.l10n.orderPricingAuctionPriceLabel
              : context.l10n.checkoutProductPriceLabel,
          value: AppFormatters.formatCurrency(item.productPrice),
        ),
        // Seller-funded discount
        if (item.discountAmount > 0)
          _EarningDetailRow(
            label: context.l10n.orderPricingSellerDiscount,
            value: '-${AppFormatters.formatCurrency(item.discountAmount)}',
            valueColor: context.statusColors.success,
          ),
        // Shipping + packing entitlement
        if (item.shippingTotal > 0)
          _EarningDetailRow(
            label: context.l10n.checkoutShippingPackingLabel,
            value: AppFormatters.formatCurrency(item.shippingTotal),
          ),
        // Seller service fee (platform commission, ledger-retained)
        if (item.sellerServiceFee > 0)
          _EarningDetailRow(
            label: context.l10n.orderPricingSellerServiceFee,
            value: '-${AppFormatters.formatCurrency(item.sellerServiceFee)}',
            valueColor: context.statusColors.error,
          ),

        const Divider(height: 24),

        _EarningDetailRow(
          label: context.l10n.orderPricingNetEarnings,
          value: AppFormatters.formatCurrency(item.netAmount),
          valueStyle: context.typeRoles.titleSection.copyWith(
            fontWeight: FontWeight.bold,
            color: item.netAmount >= 0
                ? context.statusColors.success
                : context.statusColors.error,
          ),
          isBold: true,
        ),

        if (item.financialStatus == 'refund_adjusted') ...[
          const SizedBox(height: 12),
          Text(
            context.l10n.sellerEarningDetailRefundAdjustedNote,
            style: context.typeRoles.bodyDense.copyWith(
              height: 1.5,
              color: context.statusColors.warning,
            ),
          ),
        ] else if (item.financialStatus == 'refunded') ...[
          const SizedBox(height: 12),
          Text(
            context.l10n.sellerEarningDetailRefundedNote,
            style: context.typeRoles.bodyDense.copyWith(
              height: 1.5,
              color: context.statusColors.error,
            ),
          ),
        ],
      ],
    );
  }
}

class _EarningDetailRow extends StatelessWidget {
  const _EarningDetailRow({
    required this.label,
    required this.value,
    this.valueColor,
    this.valueStyle,
    this.isBold = false,
  });

  final String label;
  final String value;
  final Color? valueColor;
  final TextStyle? valueStyle;
  final bool isBold;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.only(bottom: AppMetrics.p8),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
            child: Text(
              label,
              maxLines: 2,
              style: context.typeRoles.bodyDense.copyWith(
                color: scheme.onSurfaceVariant,
                fontWeight: isBold ? FontWeight.w600 : FontWeight.normal,
              ),
            ),
          ),
          const SizedBox(width: 12),
          Flexible(
            child: Text(
              value,
              textAlign: TextAlign.end,
              softWrap: true,
              style:
                  valueStyle ??
                  context.typeRoles.bodyDense.copyWith(
                    color: valueColor ?? scheme.onSurfaceVariant,
                    fontWeight: isBold ? FontWeight.w600 : FontWeight.normal,
                  ),
            ),
          ),
        ],
      ),
    );
  }
}
