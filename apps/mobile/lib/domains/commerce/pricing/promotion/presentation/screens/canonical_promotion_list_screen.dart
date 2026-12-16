/// Canonical Promotion List Screen
///
/// Seller canonical promotion management list. Loads the authenticated seller's
/// own promotion contracts from GET /api/v1/promotions/contracts
/// (promotion_contracts authority) and renders the truthful lifecycle state.
///
/// ACTION AUTHORITY (backend capability flags `can_pay` / `can_cancel`):
/// - pending_review + can_cancel → Batalkan (POST /:id/cancel)
/// - prepared + can_pay         → Bayar (existing billing obligation)
/// - prepared + can_cancel      → Batalkan (POST /:id/cancel)
/// - active   → Jeda (POST /:id/pause) + Hentikan (finalize)
/// - paused   → Lanjutkan (POST /:id/resume) + Hentikan (finalize)
/// - rejected / finalizing / finalized → no lifecycle action
/// - ACTIVE INTERNAL → Kelola Produk queue refill (entry itself is gated on
///   `active`; the queue screen re-verifies a fresh contract snapshot and
///   fails closed, and the backend rejects pre-activation mutation)
/// - with delivery window (planned_start/finish persisted by activation) →
///   Lihat Analitik; without it the CTA is hidden
/// - EXTERNAL → no queue, no refill, no replace; its one object is fixed for
///   the campaign's life, so the object is displayed read-only.
///
/// Every mutation is followed by a real provider invalidation so the UI renders
/// backend truth. No optimistic status is ever written locally.
library;

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/presentation/labels/api_failure_labels.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/promotion_contract_dto.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/repositories/promotion_contract_repository.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/providers/canonical_promotion_providers.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/utils/promotion_lifecycle_labels.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/widgets/promotion_funding_payment_sheet.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';

/// Screen that lists the authenticated seller's promotion contracts.
///
/// States are truthful: loading, data (empty collection is a valid
/// successful state), and error with a working Retry. Metrics (analytics)
/// are never shown here — the list endpoint does not carry them; analytics
/// appear only after the seller opens the existing analytics screen.
class CanonicalPromotionListScreen extends ConsumerStatefulWidget {
  /// Optional contract id from an approved-campaign notification tap
  /// (`?payFor=`). The screen re-reads the CURRENT contract from the
  /// backend and opens the existing funding sheet only when backend
  /// `can_pay` is true. A stale or missing contract never opens payment
  /// and never routes to analytics — the seller stays on this list with
  /// neutral feedback.
  final String? payForContractId;

  const CanonicalPromotionListScreen({super.key, this.payForContractId});

  @override
  ConsumerState<CanonicalPromotionListScreen> createState() =>
      _CanonicalPromotionListScreenState();
}

class _CanonicalPromotionListScreenState
    extends ConsumerState<CanonicalPromotionListScreen> {
  bool _notificationPayForHandled = false;

  @override
  void initState() {
    super.initState();
    final payFor = widget.payForContractId;
    if (payFor != null && payFor.isNotEmpty) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _handleNotificationPayFor(payFor);
      });
    }
  }

  /// Current-contract authority for an approved-campaign notification tap.
  ///
  /// Fetches the latest contract via the canonical repository and opens
  /// the existing funding flow only when the CURRENT backend state permits
  /// payment (`can_pay`). The notification snapshot (`requiresPayment`,
  /// `data.status`) is never consulted. No optimistic mutation.
  Future<void> _handleNotificationPayFor(String contractId) async {
    if (_notificationPayForHandled) return;
    _notificationPayForHandled = true;
    final repo = ref.read(promotionContractRepositoryProvider);
    final refreshed = await repo.getContract(contractId);
    if (!mounted) return;
    final contract = refreshed.data;
    // Stale approved snapshot (paid, expired, cancelled, or finalized
    // since the notification was created) reports canPay == false — stay
    // on the list. A missing or inaccessible contract shows the same
    // neutral copy (no existence oracle) and never routes to analytics.
    if (refreshed.isError || contract == null || !contract.canPay) {
      AppSnackBar.showInfo(
        context,
        context.l10n.promotionNotificationOpenFallback,
      );
      return;
    }
    await openPromotionFundingFlow(ref, context, contract);
  }

  @override
  Widget build(BuildContext context) {
    final promotionsAsync = ref.watch(myPromotionContractsProvider);

    return Scaffold(
      appBar: AppBar(title: Text(context.l10n.promotionListTitle)),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () => context.push(RoutePaths.sellerPromotionContractCreate),
        icon: const Icon(Icons.add),
        label: Text(context.l10n.promotionCreateTitle),
      ),
      // SAFE-AREA-37: the body owns the LIVE system bottom inset exactly
      // once — /seller/canonical-promotions is a FLAT top-level GoRoute
      // (SellerModule), so no shell bar owns it. The list carries an
      // EXPLICIT design padding (p16), which disables BoxScrollView's
      // window-padding auto-consumption, so no other widget in the body can
      // own the bottom region. `top: false`: the Scaffold AppBar owns the
      // status-bar region (the body slot's top padding is already removed
      // for it). The extended FAB is positioned by the Scaffold endFloat
      // layout — an authority outside this wrapper.
      body: SafeArea(
        top: false,
        child: promotionsAsync.when(
          data: (result) {
            if (result.isSuccess) {
              final list = result.data!;
              if (list.contracts.isEmpty) {
                return _buildEmptyState(context);
              }
              return _buildList(context, list.contracts);
            }
            return _buildErrorState(
              context,
              ref,
              result.error ?? context.l10n.promotionListLoadFailedShort,
            );
          },
          loading: () => _buildLoadingState(context),
          error: (error, _) => _buildErrorState(context, ref, error.toString()),
        ),
      ),
    );
  }

  Widget _buildLoadingState(BuildContext context) {
    return Center(
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          const CircularProgressIndicator(),
          const SizedBox(height: 16),
          Text(context.l10n.promotionListLoading),
        ],
      ),
    );
  }

  Widget _buildEmptyState(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p24),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.campaign_outlined,
              size: AppIconSize.display,
              color: Theme.of(context).colorScheme.outline,
            ),
            const SizedBox(height: 16),
            Text(
              context.l10n.promotionListEmptyTitle,
              style: context.typeRoles.titleProminent.copyWith(
                fontWeight: FontWeight.bold,
                color: Theme.of(context).colorScheme.onSurface,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              context.l10n.promotionListEmptyBody,
              textAlign: TextAlign.center,
              style: context.typeRoles.bodyDense.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildErrorState(BuildContext context, WidgetRef ref, String message) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p24),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.error_outline,
              size: AppIconSize.display,
              color: Theme.of(context).colorScheme.primary,
            ),
            const SizedBox(height: 16),
            Text(
              context.l10n.promotionListLoadFailedTitle,
              style: context.typeRoles.titleProminent.copyWith(
                fontWeight: FontWeight.bold,
                color: Theme.of(context).colorScheme.onSurface,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              message,
              textAlign: TextAlign.center,
              style: context.typeRoles.bodyDense.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 24),
            ElevatedButton(
              onPressed: () => ref.invalidate(myPromotionContractsProvider),
              child: Text(context.l10n.retryAction),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildList(
    BuildContext context,
    List<PromotionContractDto> contracts,
  ) {
    return ListView.separated(
      padding: const EdgeInsets.all(AppMetrics.p16),
      itemCount: contracts.length,
      separatorBuilder: (context, index) => const SizedBox(height: 12),
      itemBuilder: (context, index) {
        return _PromotionListItem(
          key: ValueKey<String>(contracts[index].id),
          contract: contracts[index],
        );
      },
    );
  }
}

/// Opens the canonical funding/payment flow for [contract] using the
/// existing funding-sheet mechanism (GET .../funding + payment method
/// picker + billing WebView).
///
/// The caller must pass the CURRENT backend contract: the sheet opens only
/// for a real pending billing obligation, and activation is claimed only
/// after re-reading the contract as active. No optimistic mutation, no new
/// payment flow.
Future<void> openPromotionFundingFlow(
  WidgetRef ref,
  BuildContext context,
  PromotionContractDto contract,
) async {
  final l10n = context.l10n;
  final repo = ref.read(promotionContractRepositoryProvider);
  final fundingResult = await repo.getFunding(contract.id);
  if (!context.mounted) return;
  if (fundingResult.isError || fundingResult.data == null) {
    AppSnackBar.showError(
      context,
      apiFailureMessage(l10n, fundingResult.error) ??
          fundingResult.error ??
          l10n.promotionFundingLoadFailed,
    );
    return;
  }
  final paid = await showPromotionFundingPaymentSheet(
    context,
    ref,
    fundingResult.data!,
    durationDays: contract.durationDays,
  );
  if (!context.mounted) return;
  if (!paid) return;
  var activated = false;
  for (var attempt = 0; attempt < 5; attempt++) {
    if (attempt > 0) {
      await Future<void>.delayed(const Duration(seconds: 2));
    }
    final refreshed = await repo.getContract(contract.id);
    if (refreshed.isSuccess && refreshed.data?.isActive == true) {
      activated = true;
      break;
    }
  }
  ref.invalidate(myPromotionContractsProvider);
  ref.invalidate(promotionCreditProvider);
  if (!context.mounted) return;
  if (activated) {
    AppSnackBar.showSuccess(context, l10n.promotionPaymentSuccess);
  } else {
    AppSnackBar.showWarning(context, l10n.promotionPaymentConfirming);
  }
}

/// One canonical promotion contract row.
///
/// Lifecycle actions map to the canonical owner endpoints, gated by the
/// backend capability flags:
///   pending_review + can_cancel → Batalkan (POST /:id/cancel)
///   prepared + can_pay          → Bayar (billing obligation)
///   prepared + can_cancel       → Batalkan (POST /:id/cancel)
///   active   → Jeda (pause) + Hentikan (finalize)
///   paused   → Lanjutkan (resume) + Hentikan (finalize)
///   rejected / finalizing / finalized → no actions
/// Stopping releases unused credit to Kredit Promosi and direct-payment
/// remainder to the backend refund/reconciliation path. Pause, Resume, and
/// Cancel move no new money.
class _PromotionListItem extends ConsumerStatefulWidget {
  final PromotionContractDto contract;

  const _PromotionListItem({super.key, required this.contract});

  @override
  ConsumerState<_PromotionListItem> createState() => _PromotionListItemState();
}

class _PromotionListItemState extends ConsumerState<_PromotionListItem> {
  bool _busy = false;

  PromotionContractDto get contract => widget.contract;

  Future<void> _run(
    Future<Result<void>> Function(PromotionContractRepository repo) action,
    String successMessage, {
    String? Function(Result<void> result)? failureMessage,
  }) async {
    setState(() => _busy = true);
    final repo = ref.read(promotionContractRepositoryProvider);
    final result = await action(repo);
    if (!mounted) return;
    setState(() => _busy = false);
    if (result.isSuccess) {
      AppSnackBar.showSuccess(context, successMessage);
      // Render backend truth: re-read the contract list (and the credit
      // projection, which Stop can change through the release path).
      ref.invalidate(myPromotionContractsProvider);
      ref.invalidate(promotionCreditProvider);
    } else {
      AppSnackBar.showError(
        context,
        failureMessage?.call(result) ??
            apiFailureMessage(context.l10n, result.error) ??
            result.error ??
            context.l10n.promotionActionFailed,
      );
    }
  }

  Future<void> _payPrepared() async {
    setState(() => _busy = true);
    try {
      await openPromotionFundingFlow(ref, context, contract);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _confirmPause() async {
    final l10n = context.l10n;
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.promotionPauseConfirmTitle,
      message: l10n.promotionPauseConfirmBody,
      confirmLabel: l10n.promotionPauseAction,
      cancelLabel: l10n.cancel,
    );
    if (!confirmed) return;
    await _run(
      (repo) => repo.pauseContract(contract.id),
      l10n.promotionPaused,
      failureMessage: (result) => result.errorCode == 'PROMOTION_NOT_PAUSABLE'
          ? l10n.promotionNotPausable
          : null,
    );
  }

  Future<void> _confirmResume() async {
    final l10n = context.l10n;
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.promotionResumeConfirmTitle,
      message: l10n.promotionResumeConfirmBody,
      confirmLabel: l10n.promotionResumeAction,
      cancelLabel: l10n.cancel,
    );
    if (!confirmed) return;
    await _run(
      (repo) => repo.resumeContract(contract.id),
      l10n.promotionResumed,
      failureMessage: (result) =>
          promotionResumeFailureMessage(l10n, result.errorCode) ??
          (result.errorCode == 'PROMOTION_NOT_PAUSABLE'
              ? l10n.promotionNotPausable
              : null),
    );
  }

  Future<void> _confirmStop() async {
    final l10n = context.l10n;
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.promotionStopConfirmTitle,
      message: l10n.promotionStopConfirmBody,
      confirmLabel: l10n.promotionStopAction,
      cancelLabel: l10n.cancel,
    );
    if (!confirmed) return;
    await _run(
      (repo) => repo.finalizeContract(contract.id),
      l10n.promotionStopped,
    );
  }

  Future<void> _confirmCancel() async {
    final l10n = context.l10n;
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.promotionCancelConfirmTitle,
      message: l10n.promotionCancelConfirmBody,
      confirmLabel: l10n.promotionCancelAction,
      cancelLabel: l10n.cancel,
    );
    if (!confirmed) return;
    // The cancel response carries no contract: _run re-reads the list (and
    // credit) from the backend on success, so the rendered status is always
    // server truth — never an optimistic local mutation.
    await _run(
      (repo) => repo.cancelContract(contract.id),
      l10n.promotionCancelled,
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final isNationwide = contract.cityIds.isEmpty;
    final pausedAt = contract.pausedAt;
    final pauseCopy = promotionPauseReasonCopy(l10n, contract.pauseReason);
    final terminalReason = promotionTerminalReasonMessage(l10n, contract);
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: Theme.of(context).colorScheme.outlineVariant),
        color: Theme.of(context).colorScheme.surface,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  contract.isInternal
                      ? l10n.promotionKindInternalShort
                      : l10n.promotionKindExternalShort,
                  style: context.typeRoles.titleCompact.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              Text(
                promotionStatusLabel(l10n, contract.status),
                style: context.typeRoles.labelMicro.copyWith(
                  fontWeight: FontWeight.w600,
                  color: _statusColor(context, contract.status),
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Text(
            l10n.promotionListBudget(
              AppFormatters.formatCurrencyInt(contract.budgetRupiah),
            ),
          ),
          Text(
            l10n.promotionListCpm(
              AppFormatters.formatCurrencyInt(contract.cpmRupiah),
            ),
          ),
          if (contract.creditAppliedRupiah > 0)
            Text(
              l10n.promotionListCreditUsed(
                AppFormatters.formatCurrencyInt(contract.creditAppliedRupiah),
              ),
            ),
          if (contract.amountDueRupiah > 0)
            Text(
              l10n.promotionListAmountDue(
                AppFormatters.formatCurrencyInt(contract.amountDueRupiah),
              ),
            ),
          if (contract.isPrepared && contract.fundingExpiresAt.isNotEmpty)
            Text(
              l10n.promotionPaymentDeadline(
                context.formatters.formatDateTime(
                  DateTime.parse(contract.fundingExpiresAt).toLocal(),
                ),
              ),
            ),
          if (!contract.isPrepared &&
              contract.plannedStart != null &&
              contract.plannedFinish != null)
            Text(
              l10n.promotionListPeriod(
                context.formatters.formatDate(
                  DateTime.parse(contract.plannedStart!).toLocal(),
                ),
                context.formatters.formatDate(
                  DateTime.parse(contract.plannedFinish!).toLocal(),
                ),
              ),
            ),
          if (contract.isPaused && pausedAt != null)
            Text(
              l10n.promotionPausedSince(
                context.formatters.formatDateTime(
                  DateTime.parse(pausedAt).toLocal(),
                ),
              ),
            ),
          Text(
            l10n.promotionListGeography(
              isNationwide
                  ? l10n.promotionNationwideShort
                  : contract.cityIds.join(', '),
            ),
          ),
          Text(
            l10n.promotionListCreated(
              context.formatters.formatDate(
                DateTime.parse(contract.createdAt).toLocal(),
              ),
            ),
          ),
          // Pending review: the campaign was submitted and is waiting for the
          // Admin decision. No payment action exists in this state.
          if (contract.isPendingReview) ...[
            const SizedBox(height: 8),
            _LifecycleNote(
              title: promotionStatusLabel(l10n, contract.status),
              body: promotionPendingReviewExplanation(l10n),
              icon: Icons.hourglass_empty,
            ),
          ],
          // Rejected: show the Admin-persisted reason verbatim when present;
          // a null/empty reason renders the neutral default copy, never an
          // invented cause.
          if (contract.isRejected) ...[
            const SizedBox(height: 8),
            _LifecycleNote(
              title: l10n.promotionRejectionReasonTitle,
              body: promotionRejectionReasonMessage(l10n, contract),
              icon: Icons.info_outline,
            ),
          ],
          // Pause reason comes from the backend (`pause_reason`). Null/unknown
          // values fall back to neutral facts-only copy; no cause is invented.
          if (contract.isPaused) ...[
            const SizedBox(height: 8),
            _LifecycleNote(
              title: pauseCopy.label,
              body:
                  pauseCopy.body ?? promotionPausedExplanation(l10n, contract),
              icon: pauseCopy.isWarning
                  ? Icons.warning_amber_rounded
                  : Icons.pause_circle_outline,
            ),
          ],
          // Terminal reason: only when the backend actually recorded one.
          if (terminalReason != null) ...[
            const SizedBox(height: 8),
            _LifecycleNote(
              title: l10n.promotionTerminalReasonTitle,
              body: terminalReason,
              icon: Icons.info_outline,
            ),
          ],
          const SizedBox(height: 12),
          // Refill exists ONLY for an ACTIVE internal rolling queue.
          // Pre-activation mutation would change the reviewed configuration
          // (backend PROMOTION_TARGET_MUTATION_BEFORE_ACTIVE); the queue
          // screen additionally gates on a fresh contract snapshot and fails
          // closed. An external campaign promotes exactly one fixed object
          // (no refill, no replace).
          if (contract.isInternal && contract.isActive)
            SizedBox(
              width: double.infinity,
              child: OutlinedButton.icon(
                onPressed: () {
                  context.push(
                    '${RoutePaths.sellerCanonicalPromotionQueuePath(contract.id)}'
                    '?kind=${contract.kind}',
                  );
                },
                icon: const Icon(
                  Icons.inventory_2_outlined,
                  size: AppIconSize.action,
                ),
                label: Text(l10n.promotionManageProducts),
              ),
            ),
          if (contract.isInternal && contract.isActive)
            const SizedBox(height: 8),
          // Analytics is relevant only when the campaign has (or had) a
          // delivery window: the backend persists planned_start/finish on
          // approval-driven activation, so a null window proves no delivery
          // facts can exist. Pre-approval and never-activated campaigns never
          // offer this CTA. Status text alone is never the criterion.
          if (contract.hasDeliveryWindow)
            SizedBox(
              width: double.infinity,
              child: OutlinedButton.icon(
                onPressed: () {
                  context.push(
                    RoutePaths.sellerCanonicalPromotionAnalyticsPath(
                      contract.id,
                    ),
                  );
                },
                icon: const Icon(
                  Icons.analytics_outlined,
                  size: AppIconSize.action,
                ),
                label: Text(l10n.promotionViewAnalytics),
              ),
            ),
          ..._lifecycleActions(context),
        ],
      ),
    );
  }

  /// Canonical owner lifecycle actions for this contract's status.
  ///
  /// Capability authority is the backend (`can_pay` / `can_cancel` on the
  /// contract projection). Local status is only used to select the layout;
  /// a capability that is false or absent never renders its action. The
  /// backend remains the authority and every rejection is surfaced truthfully.
  List<Widget> _lifecycleActions(BuildContext context) {
    final l10n = context.l10n;
    switch (contract.status) {
      case 'pending_review':
        // Cancel is offered only when the backend says so; the cancel route
        // re-reads server truth on success (no optimistic mutation).
        if (!contract.canCancel) return const [];
        return [
          const SizedBox(height: 8),
          SizedBox(
            width: double.infinity,
            child: OutlinedButton(
              onPressed: _busy ? null : _confirmCancel,
              child: Text(l10n.promotionCancelAction),
            ),
          ),
        ];
      case 'prepared':
        // can_pay and can_cancel are backend verdicts: no local amount or
        // status rule substitutes for them (e.g. a due>0 row with
        // can_pay=false shows no Pay action).
        if (!contract.canPay && !contract.canCancel) return const [];
        return [
          const SizedBox(height: 8),
          Row(
            children: [
              if (contract.canPay)
                Expanded(
                  child: ElevatedButton(
                    onPressed: _busy ? null : _payPrepared,
                    child: Text(l10n.promotionPay),
                  ),
                ),
              if (contract.canPay) const SizedBox(width: 8),
              if (contract.canCancel)
                Expanded(
                  child: OutlinedButton(
                    onPressed: _busy ? null : _confirmCancel,
                    child: Text(l10n.promotionCancelAction),
                  ),
                ),
            ],
          ),
        ];
      case 'active':
        return [
          const SizedBox(height: 8),
          Row(
            children: [
              Expanded(
                child: OutlinedButton(
                  onPressed: _busy ? null : _confirmPause,
                  child: Text(l10n.promotionPauseAction),
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: OutlinedButton(
                  onPressed: _busy ? null : _confirmStop,
                  child: Text(l10n.promotionStopAction),
                ),
              ),
            ],
          ),
        ];
      case 'paused':
        return [
          const SizedBox(height: 8),
          Row(
            children: [
              Expanded(
                child: ElevatedButton(
                  onPressed: _busy ? null : _confirmResume,
                  child: Text(l10n.promotionResumeAction),
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: OutlinedButton(
                  onPressed: _busy ? null : _confirmStop,
                  child: Text(l10n.promotionStopAction),
                ),
              ),
            ],
          ),
        ];
      default:
        return const [];
    }
  }

  static Color _statusColor(BuildContext context, String status) {
    switch (status) {
      case 'active':
        return context.statusColors.success;
      case 'paused':
        return context.statusColors.warning;
      case 'finalized':
        return Theme.of(context).colorScheme.outline;
      default:
        return context.statusColors.info;
    }
  }
}

/// One explanatory block rendered only from backend-provided facts.
class _LifecycleNote extends StatelessWidget {
  const _LifecycleNote({
    required this.title,
    required this.body,
    required this.icon,
  });

  final String title;
  final String body;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(AppShape.r8),
        color: scheme.surfaceContainerHighest,
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, size: AppIconSize.action, color: scheme.onSurfaceVariant),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  body,
                  style: context.typeRoles.bodyDense.copyWith(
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
