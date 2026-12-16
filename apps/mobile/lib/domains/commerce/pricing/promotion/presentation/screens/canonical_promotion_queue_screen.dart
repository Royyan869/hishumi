library;

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/promotion_contract_dto.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/providers/canonical_promotion_providers.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/presentation/labels/api_failure_labels.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';

/// Canonical "Kelola Produk" queue screen for ONE existing INTERNAL promotion
/// contract.
///
/// AUTHORITY BOUNDARY (activation gate):
/// - The queue is read from GET /promotions/contracts/:id/targets and rendered
///   verbatim. Read has no status gate on the backend, so a non-active
///   campaign still shows its queue as information.
/// - Mutation ("Tambah Produk" → POST .../targets, delete →
///   DELETE .../targets/:targetId) is allowed only for an `active` campaign.
///   The screen fetches a fresh contract snapshot and hides the mutation
///   controls unless it reports `active`; handlers re-check before every
///   request, and the backend rejects anything earlier with
///   409 PROMOTION_TARGET_MUTATION_BEFORE_ACTIVE (surfaced, plus a snapshot
///   refresh). Loading, error, and non-active states fail closed.
/// - "Tambah Produk" NEVER creates a promotion, funding intent, or payment.
/// - After every mutation the queue provider is invalidated and re-read, so the
///   UI renders server truth â€” never optimistic local state.
///
/// An EXTERNAL promotion never reaches this screen: it promotes exactly one
/// object with no queue, no refill, and no replace (owner decision D11). The
/// list screen only offers this route for an internal contract, and the backend
/// rejects target mutation on an external contract independently.
class CanonicalPromotionQueueScreen extends ConsumerStatefulWidget {
  final String contractId;
  final String kind; // internal | external

  const CanonicalPromotionQueueScreen({
    super.key,
    required this.contractId,
    required this.kind,
  });

  @override
  ConsumerState<CanonicalPromotionQueueScreen> createState() =>
      _CanonicalPromotionQueueScreenState();
}

class _CanonicalPromotionQueueScreenState
    extends ConsumerState<CanonicalPromotionQueueScreen> {
  bool _busy = false;

  /// Fresh server truth for the mutation gate. The queue list itself is read
  /// through [promotionTargetsProvider] (read is allowed in any status); this
  /// contract snapshot exists only to decide whether mutation controls may be
  /// offered. Null while loading or when the read failed — both fail closed
  /// (no mutation controls).
  PromotionContractDto? _contract;
  bool _loadingContract = true;
  String? _contractError;

  /// UX mirror of the backend INTERNAL queue capacity. The final authority is
  /// the backend (QUEUE_FULL); an external contract is rejected outright.
  static const int _maxTargets = promotionMaxProducts;

  bool get _isExternal => widget.kind == 'external';

  /// Mutation is allowed only for an `active` campaign (canonical
  /// review-before-payment: pre-activation mutation would change the reviewed
  /// configuration; the backend rejects it with
  /// PROMOTION_TARGET_MUTATION_BEFORE_ACTIVE). This is intentionally
  /// fail-closed: loading, error, and every non-active status hide and
  /// disable the mutation controls. The backend remains the final authority.
  bool get _canMutate =>
      !_isExternal && (_contract?.isActive ?? false);

  @override
  void initState() {
    super.initState();
    _loadContract();
  }

  Future<void> _loadContract() async {
    setState(() {
      _loadingContract = true;
      _contractError = null;
    });
    // Fail closed on ANY failure (transport throw included): without a fresh
    // `active` snapshot no mutation control may appear.
    Result<PromotionContractDto>? result;
    try {
      result = await ref
          .read(promotionContractRepositoryProvider)
          .getContract(widget.contractId);
    } catch (_) {
      result = null;
    }
    if (!mounted) return;
    setState(() {
      _loadingContract = false;
      if (result != null && result.isSuccess && result.data != null) {
        _contract = result.data;
        _contractError = null;
      } else {
        _contract = null;
        _contractError =
            result?.error ?? context.l10n.promotionQueueLoadFailed;
      }
    });
  }

  String _typeLabel(String type) {
    switch (type) {
      case 'for_sale':
        return context.l10n.resourceTypeForSale;
      case 'auction':
        return context.l10n.resourceTypeAuction;
      case 'external_creative':
        return context.l10n.promotionTargetTypeExternal;
      default:
        return type;
    }
  }

  /// Surfaces the backend's canonical queue error codes as seller-facing
  /// messages; never converts a rejection into a generic success.
  String _errorMessage(Result<dynamic> result, String fallback) {
    final l10n = context.l10n;
    switch (result.errorCode) {
      case 'QUEUE_FULL':
        return l10n.promotionQueueFullError(_maxTargets);
      case 'QUEUE_DUPLICATE':
        return l10n.promotionQueueDuplicateError;
      case 'QUEUE_KIND_MISMATCH':
        return l10n.promotionQueueKindMismatch;
      case 'EXTERNAL_TARGET_IMMUTABLE':
        return l10n.promotionExternalObjectBody;
      case 'PROMOTION_TARGET_MUTATION_BEFORE_ACTIVE':
        return l10n.promotionQueueRequiresActive;
      case 'PROMOTION_ALREADY_FINALIZED':
        return l10n.promotionQueueFinalized;
      case 'CONTRACT_NOT_OWNED':
        return l10n.promotionQueueNotOwned;
      case 'CONTRACT_NOT_FOUND':
        return l10n.promotionQueueNotFound;
    }
    return apiFailureMessage(l10n, result.error) ?? result.error ?? fallback;
  }

  Future<void> _addTarget(List<PromotionContractTargetDto> current) async {
    if (_busy || current.length >= _maxTargets) return;
    // Handler-level guard: the button is hidden when mutation is disallowed,
    // but a stale visible control must never reach the backend.
    if (!_canMutate) {
      AppSnackBar.showWarning(
        context,
        context.l10n.promotionQueueRequiresActive,
      );
      return;
    }
    final pick = ref.read(promotionProductPickerProvider);
    final selection = await pick(context, ref, widget.kind);
    if (!mounted || selection == null) return;
    // UX duplicate guard; the backend remains the final authority.
    if (current.any((t) => t.targetId == selection.targetId)) {
      AppSnackBar.showWarning(
        context,
        context.l10n.promotionQueueDuplicateWarning,
      );
      return;
    }
    setState(() => _busy = true);
    final result = await ref
        .read(promotionContractRepositoryProvider)
        .addTarget(
          contractId: widget.contractId,
          targetType: selection.targetType,
          targetId: selection.targetId,
        );
    if (!mounted) return;
    setState(() => _busy = false);
    if (result.isSuccess) {
      AppSnackBar.showSuccess(context, context.l10n.promotionQueueProductAdded);
      // Render server truth: re-read the canonical queue.
      ref.invalidate(promotionTargetsProvider(widget.contractId));
    } else {
      // A before-active rejection means the gate snapshot is stale: refresh
      // it so the controls fail closed from now on. Never claim success.
      if (result.errorCode == 'PROMOTION_TARGET_MUTATION_BEFORE_ACTIVE') {
        unawaited(_loadContract());
      }
      AppSnackBar.showError(
        context,
        _errorMessage(result, context.l10n.promotionQueueAddFailed),
      );
    }
  }

  Future<void> _removeTarget(PromotionContractTargetDto target) async {
    if (_busy) return;
    // Handler-level guard, same as add: never trust a stale visible control.
    if (!_canMutate) {
      AppSnackBar.showWarning(
        context,
        context.l10n.promotionQueueRequiresActive,
      );
      return;
    }
    if (_busy) return;
    final l10n = context.l10n;
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.promotionQueueRemoveConfirmTitle,
      message: l10n.promotionQueueRemoveConfirmBody,
      confirmLabel: l10n.delete,
      cancelLabel: l10n.cancel,
    );
    if (!confirmed || !mounted) return;
    setState(() => _busy = true);
    final result = await ref
        .read(promotionContractRepositoryProvider)
        .removeTarget(contractId: widget.contractId, targetId: target.targetId);
    if (!mounted) return;
    setState(() => _busy = false);
    if (result.isSuccess) {
      AppSnackBar.showSuccess(context, l10n.promotionQueueProductRemoved);
      ref.invalidate(promotionTargetsProvider(widget.contractId));
    } else {
      if (result.errorCode == 'PROMOTION_TARGET_MUTATION_BEFORE_ACTIVE') {
        unawaited(_loadContract());
      }
      AppSnackBar.showError(
        context,
        _errorMessage(result, l10n.promotionQueueRemoveFailed),
      );
    }
  }

  /// Read-only banner: shown once the contract snapshot is known and the
  /// campaign is not active. Mutation controls are hidden in that state, but
  /// the queue itself stays readable (ListTargets has no status gate).
  bool get _showGateNote =>
      !_isExternal && !_loadingContract && !(_contract?.isActive ?? false);

  @override
  Widget build(BuildContext context) {
    // An external promotion has no queue. Rendering an empty "queue" for it
    // would imply a capability the campaign does not have, so the surface is
    // closed instead of faked. This branch shares the SAME single body
    // SafeArea authority (SAFE-AREA-38) â€” no second inset owner.
    final async = ref.watch(promotionTargetsProvider(widget.contractId));
    final targets = async.asData?.value.data?.targets;
    final full = (targets?.length ?? 0) >= _maxTargets;

    return Scaffold(
      appBar: AppBar(title: Text(context.l10n.promotionManageProducts)),
      floatingActionButton: (_isExternal || !_canMutate)
          ? null
          : FloatingActionButton.extended(
              onPressed: (_busy || targets == null || full)
                  ? null
                  : () => _addTarget(targets),
              icon: const Icon(Icons.add),
              label: Text(
                full
                    ? context.l10n.promotionQueueFullBadge
                    : context.l10n.promotionAddProduct,
              ),
            ),
      // SAFE-AREA-38: the body owns the LIVE system bottom inset exactly
      // once â€” /seller/canonical-promotions/:contractId/queue is a FLAT
      // top-level GoRoute (SellerModule), so no shell bar owns it. The
      // queue uses an EXPLICIT `ListView.padding` (design p16), which
      // disables BoxScrollView's window-padding auto-consumption, so no
      // other widget in the body can own the bottom region. `top: false`:
      // the Scaffold AppBar owns the status-bar region (the body slot's
      // top is already below the bar). The extended FAB is positioned by
      // the Scaffold endFloat layout â€” an authority outside this wrapper.
      body: SafeArea(
        top: false,
        child: _isExternal
            ? _messageState(
                context,
                title: context.l10n.promotionExternalObjectTitle,
                message: context.l10n.promotionExternalObjectBody,
              )
            : Column(
                children: [
                  if (_showGateNote) _gateNote(context),
                  Expanded(
                    child: async.when(
                      loading: () => const Center(
                        child: CircularProgressIndicator(),
                      ),
                      error: (error, _) => _messageState(
                        context,
                        title: context.l10n.promotionQueueLoadFailedTitle,
                        message: error.toString(),
                      ),
                      data: (result) {
                  if (result.isError || result.data == null) {
                    return _messageState(
                      context,
                      title: context.l10n.promotionQueueLoadFailedTitle,
                      message:
                          result.error ?? context.l10n.promotionQueueLoadFailed,
                    );
                  }
                  final list = result.data!.targets;
                  if (list.isEmpty) {
                    return _messageState(
                      context,
                      title: context.l10n.promotionQueueEmptyTitle,
                      message: context.l10n.promotionQueueEmptyBody,
                    );
                  }
                  return ListView.separated(
                    padding: const EdgeInsets.all(AppMetrics.p16),
                    itemCount: list.length,
                    separatorBuilder: (_, _) => const Divider(height: 1),
                    itemBuilder: (context, index) {
                      final t = list[index];
                      return ListTile(
                        contentPadding: EdgeInsets.zero,
                        leading: CircleAvatar(
                          radius: 12,
                          child: Text('${index + 1}'),
                        ),
                        title: Text(_typeLabel(t.targetType)),
                        subtitle: Text(
                          t.targetId,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                        trailing: _canMutate
                            ? IconButton(
                                icon: const Icon(Icons.delete_outline),
                                onPressed: _busy
                                    ? null
                                    : () => _removeTarget(t),
                              )
                            : null,
                      );
                    },
                  );
                  },
                ),
              ),
            ],
          ),
      ),
    );
  }

  /// Read-only banner for a non-active campaign: explains why mutation
  /// controls are absent while the queue stays readable. When the contract
  /// snapshot itself failed, a retry re-reads it (and the queue provider is
  /// invalidated so both reflect server truth).
  Widget _gateNote(BuildContext context) {
    final l10n = context.l10n;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surfaceContainerHighest,
      ),
      child: Row(
        children: [
          Icon(
            Icons.info_outline,
            size: AppIconSize.action,
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              l10n.promotionQueueRequiresActive,
              style: context.typeRoles.bodyDense.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
          if (_contractError != null)
            TextButton(
              onPressed: _busy
                  ? null
                  : () {
                      unawaited(_loadContract());
                      ref.invalidate(
                        promotionTargetsProvider(widget.contractId),
                      );
                    },
              child: Text(l10n.promotionAnalyticsRetry),
            ),
        ],
      ),
    );
  }

  Widget _messageState(
    BuildContext context, {
    required String title,
    required String message,
  }) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p24),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.inventory_2_outlined,
              size: AppIconSize.display,
              color: Theme.of(context).colorScheme.outline,
            ),
            const SizedBox(height: 16),
            Text(
              title,
              style: context.typeRoles.titleProminent.copyWith(
                fontWeight: FontWeight.bold,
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
          ],
        ),
      ),
    );
  }
}
