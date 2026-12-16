import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_primitives.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/providers/saved_item_query_providers.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository_provider.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';

/// Save/watch toggle with an honest unknown state.
///
/// The status lane reads [SavedItemRepository] directly (a per-item check is
/// not derivable from the list provider). `false` is only ever adopted from a
/// `is_saved: false` HTTP 200; any failure enters `checkError` and only a
/// retry of the check itself can leave it. Mutation from an unknown status is
/// forbidden; mutation failure is reconciled with exactly one re-check (never
/// a blind re-mutation, never a revert claimed as fact).
class CommerceSavedItemActionButton extends ConsumerStatefulWidget {
  final String targetType;
  final String targetId;
  final String label;
  final String activeLabel;
  final IconData icon;
  final IconData activeIcon;
  final Color? activeColor;
  final Color? inactiveColor;
  final SavedItemRepository? repository;
  final bool? initialSaved;
  final bool refreshOnInit;
  final VoidCallback? onChanged;
  final bool hideForGuests;

  const CommerceSavedItemActionButton({
    super.key,
    required this.targetType,
    required this.targetId,
    required this.label,
    required this.activeLabel,
    required this.icon,
    required this.activeIcon,
    this.activeColor,
    this.inactiveColor,
    this.repository,
    this.initialSaved,
    this.refreshOnInit = true,
    this.onChanged,
    this.hideForGuests = true,
  });

  @override
  ConsumerState<CommerceSavedItemActionButton> createState() =>
      _CommerceSavedItemActionButtonState();
}

class _CommerceSavedItemActionButtonState
    extends ConsumerState<CommerceSavedItemActionButton> {
  late final SavedItemRepository _repository;
  bool _isSaved = false;
  bool _isChecking = true;
  bool _checkFailed = false;
  bool _isToggling = false;

  /// Drops stale async responses (account switch or overlapping checks).
  int _checkGeneration = 0;

  @override
  void initState() {
    super.initState();
    _repository = widget.repository ?? ref.read(savedItemRepositoryProvider);
    if (widget.initialSaved != null && !widget.refreshOnInit) {
      _isSaved = widget.initialSaved!;
      _isChecking = false;
    } else {
      if (widget.initialSaved != null) {
        _isSaved = widget.initialSaved!;
        _isChecking = false;
      }
      _checkSavedState();
    }
  }

  Future<void> _checkSavedState() async {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      if (!mounted) return;
      setState(() {
        _isChecking = false;
        _checkFailed = false;
      });
      return;
    }

    final generation = ++_checkGeneration;
    final result = await _repository.isSaved(
      targetType: widget.targetType,
      targetId: widget.targetId,
    );

    if (!mounted || generation != _checkGeneration) return;
    setState(() {
      _isChecking = false;
      if (result.isSuccess) {
        _checkFailed = false;
        _isSaved = result.data!;
      } else {
        // Error is never folded into `false`: the previous value is kept
        // but marked unknown, and only a check retry can clear it.
        _checkFailed = true;
      }
    });
  }

  /// Account switch: drop the previous account's status immediately, return
  /// to checking, and verify the new account. Stale responses are dropped by
  /// [_checkGeneration]; mutation is blocked until the new status is known.
  void _onAccountChanged() {
    _checkGeneration++;
    setState(() {
      _isChecking = true;
      _checkFailed = false;
      _isToggling = false;
    });
    _checkSavedState();
  }

  Future<void> _toggleSaved() async {
    // checkError tap retries the check itself — never a mutation.
    if (_checkFailed && !_isChecking && !_isToggling) {
      setState(() {
        _isChecking = true;
        _checkFailed = false;
      });
      await _checkSavedState();
      return;
    }
    if (_isChecking || _isToggling) return;

    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      ref.read(navigationHandlerProvider).navigateToSignIn();
      return;
    }

    // Captured before the async gap: the account that owns this mutation.
    final requestUserId = ref.read(currentUserIdProvider);
    final generation = _checkGeneration;
    final saveFailedCopy = context.l10n.savedItemSaveFailed;
    final removeFailedCopy = context.l10n.savedItemRemoveFailed;
    final previousSaved = _isSaved;
    setState(() {
      _isToggling = true;
    });

    if (previousSaved) {
      final result = await _repository.removeSavedItem(
        targetType: widget.targetType,
        targetId: widget.targetId,
      );
      await _finishMutation(
        success: result.isSuccess,
        failureCopy: removeFailedCopy,
        intendedSaved: false,
        previousSaved: previousSaved,
        requestUserId: requestUserId,
        generation: generation,
      );
    } else {
      final result = await _repository.addSavedItem(
        targetType: widget.targetType,
        targetId: widget.targetId,
      );
      await _finishMutation(
        success: result.isSuccess,
        failureCopy: saveFailedCopy,
        intendedSaved: true,
        previousSaved: previousSaved,
        requestUserId: requestUserId,
        generation: generation,
      );
    }
  }

  /// Reconciles an uncertain mutation outcome with exactly one re-check.
  /// Never reverts to [previousSaved] as fact and never claims success.
  Future<void> _finishMutation({
    required bool success,
    required String failureCopy,
    required bool intendedSaved,
    required bool previousSaved,
    required String requestUserId,
    required int generation,
  }) async {
    if (success) {
      // Backend confirmed: adopt the intended state.
      if (!mounted || generation != _checkGeneration) {
        // Account switched mid-flight: no setState and no feedback for the
        // new account, but the owning account's list/count still refresh.
        ref.invalidate(savedItemsProvider(requestUserId));
        ref.invalidate(savedItemsCountProvider(requestUserId));
        return;
      }
      setState(() {
        _isSaved = intendedSaved;
        _isToggling = false;
      });
      ref.invalidate(savedItemsProvider(requestUserId));
      ref.invalidate(savedItemsCountProvider(requestUserId));
      widget.onChanged?.call();
      return;
    }

    // The request failed; the backend may or may not have committed.
    // Reconcile with one status re-check instead of guessing.
    final check = await _repository.isSaved(
      targetType: widget.targetType,
      targetId: widget.targetId,
    );
    if (!mounted || generation != _checkGeneration) {
      ref.invalidate(savedItemsProvider(requestUserId));
      ref.invalidate(savedItemsCountProvider(requestUserId));
      return;
    }
    if (check.isSuccess && check.data == intendedSaved) {
      // Backend did commit despite the failed response: adopt the truth.
      setState(() {
        _isSaved = intendedSaved;
        _isToggling = false;
      });
    } else if (check.isSuccess) {
      // Backend did not commit: the previous display was already correct.
      setState(() {
        _isToggling = false;
      });
      AppSnackBar.showError(context, failureCopy);
    } else {
      // Status itself is unknown: enter checkError, do not claim either way.
      setState(() {
        _checkFailed = true;
        _isToggling = false;
      });
      AppSnackBar.showError(context, failureCopy);
    }
    ref.invalidate(savedItemsProvider(requestUserId));
    ref.invalidate(savedItemsCountProvider(requestUserId));
  }

  @override
  Widget build(BuildContext context) {
    // Account switch drops the previous account's status immediately.
    ref.listen(currentUserIdProvider, (previous, next) {
      if (previous != next) _onAccountChanged();
    });
    final authState = ref.watch(authControllerProvider);
    if (widget.hideForGuests && authState is! AuthStateAuthenticated) {
      return const SizedBox.shrink();
    }

    final busy = _isChecking || _isToggling;
    final retryCopy = context.l10n.retryAction;
    return CommerceDetailAppBarActionButton(
      icon: widget.icon,
      activeIcon: widget.activeIcon,
      isActive: _isSaved,
      isLoading: busy,
      tooltip: _checkFailed ? retryCopy : (_isSaved ? widget.activeLabel : widget.label),
      semanticsLabel: _checkFailed
          ? retryCopy
          : (_isSaved ? widget.activeLabel : widget.label),
      loadingTooltip: _isSaved ? widget.activeLabel : widget.label,
      loadingSemanticsLabel: _isSaved ? widget.activeLabel : widget.label,
      onPressed: _toggleSaved,
      activeColor: widget.activeColor,
      inactiveColor: widget.inactiveColor,
    );
  }
}
