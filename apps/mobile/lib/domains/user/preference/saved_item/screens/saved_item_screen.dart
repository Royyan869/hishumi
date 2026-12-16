import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/empty_state.dart';
import 'package:hishumi/shared/widgets/loading_indicator.dart';
import 'package:hishumi/shared/widgets/page_error_state.dart';
import 'package:hishumi/domains/user/preference/saved_item/models/saved_item_model.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/providers/saved_item_query_providers.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository_provider.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';

/// Saved-items authority screen.
///
/// The list is driven by [savedItemsProvider] — the canonical seam that
/// CommerceSavedItemActionButton invalidates after every save/unsave — so the
/// page refreshes itself from ONE source instead of owning a private
/// repository instance and its own manual reload loop.
class SavedItemScreen extends ConsumerStatefulWidget {
  const SavedItemScreen({super.key});

  @override
  ConsumerState<SavedItemScreen> createState() => _SavedItemScreenState();
}

class _SavedItemScreenState extends ConsumerState<SavedItemScreen> {
  String? _selectedType;

  /// In-flight remove guard, keyed by operation owner identity
  /// (`<ownerUserId>:<wireTargetType>:<targetId>`). The owner scope keeps
  /// account A's in-flight remove from blocking account B's remove of the
  /// same target, and completion only ever clears its own key. Reset in
  /// `finally` so a failure never wedges the row.
  final Set<String> _removingKeys = <String>{};

  static String _removeKey(String ownerUserId, SavedItemModel item) =>
      '$ownerUserId:${item.targetType == TargetType.forSale ? 'for_sale' : 'auction'}:${item.targetId}';

  /// Compact saved-row media tile: the WIDTH is the slot's decision, the
  /// HEIGHT is DERIVED from the canonical 4:5 media frame so the ratio can
  /// never force the row taller than its own slot. ONE ratio authority
  /// (owner media law), not a square tile.
  static const double _thumbWidth = 56;
  static const double _thumbHeight = _thumbWidth * 5 / 4; // 70

  Future<void> _confirmRemoveItem(SavedItemModel item) async {
    // Owner pinned when the dialog opens: a stale confirmation must never
    // mutate as a different account.
    final ownerUserId = ref.read(currentUserIdProvider);
    // Fail closed for guests / signed-out states.
    if (ownerUserId.isEmpty) return;
    // Guard: a remove (or retry) for this owner+target is already in flight.
    // Prevents opening a second confirm dialog for the same row.
    if (_removingKeys.contains(_removeKey(ownerUserId, item))) return;
    final confirmed = await AppDialog.confirm(
      context: context,
      title: context.l10n.savedItemDeleteTitle,
      message: context.l10n.savedItemDeleteBody,
      confirmLabel: context.l10n.delete,
      intent: AppDialogIntent.destructive,
    );
    if (!confirmed || !mounted) return;
    // The dialog may have outlived an account switch: drop a confirmation
    // whose owner is no longer the active account instead of mutating as
    // the new account.
    if (ref.read(currentUserIdProvider) != ownerUserId) return;
    await _removeItem(item, ownerUserId: ownerUserId);
  }

  /// Remove with reconciliation: the list/count providers of the OWNING
  /// account are invalidated on BOTH paths, so the screen converges to the
  /// backend truth however the refetch lands. A failed mutation is never
  /// claimed as success and the item is never claimed as still saved — the
  /// refetched list decides. No optimistic removal: the local list is never
  /// mutated here.
  ///
  /// [ownerUserId] is the immutable operation owner, pinned by the caller
  /// (confirm dialog or snackbar retry). It is never re-read: the active
  /// account is only compared against it. A retry tapped after an account
  /// switch or logout is dropped before any DELETE is sent.
  Future<void> _removeItem(
    SavedItemModel item, {
    required String ownerUserId,
  }) async {
    // Identity is captured from the (immutable) model at call time, so a
    // snackbar retry still targets the same backend row even if the visible
    // list has already refetched and no longer contains this instance.
    final wireTargetType = item.targetType == TargetType.forSale
        ? 'for_sale'
        : 'auction';
    final targetId = item.targetId;
    final key = '$ownerUserId:$wireTargetType:$targetId';
    // In-flight guard: drop concurrent removes/retries for the same
    // owner+target. Owner scoping keeps A's operation from blocking B's
    // operation on the same target, and vice versa.
    if (_removingKeys.contains(key)) return;
    // Pre-flight owner check: the active account must still be the owner.
    // Covers retry-after-switch and retry-after-logout (owner never empty
    // here: confirm fail-closes, retry pins a non-empty owner).
    if (ownerUserId.isEmpty ||
        ref.read(currentUserIdProvider) != ownerUserId) {
      return;
    }
    setState(() => _removingKeys.add(key));
    try {
      // Localized copy captured before the async gap: context must not be
      // used for l10n after an await when the widget may be disposed.
      final removeFailedCopy = context.l10n.savedItemRemoveFailed;
      final retryLabel = context.l10n.retryAction;
      // Container captured before the async gap: ConsumerState.ref (and
      // context) must not be used after dispose; the container stays valid
      // so list/count still converge to the backend truth even if this
      // screen was popped mid-flight. The request itself is never cancelled
      // on account switch: it already carries the owner's credentials.
      final container = ProviderScope.containerOf(context, listen: false);
      final result = await ref
          .read(savedItemRepositoryProvider)
          .removeSavedItem(
            targetType: wireTargetType,
            targetId: targetId,
          );
      // Only the OWNER's providers are invalidated — never the account that
      // happens to be active when the response lands.
      container.invalidate(savedItemsProvider(ownerUserId));
      container.invalidate(savedItemsCountProvider(ownerUserId));
      if (!mounted) return;
      // Feedback belongs to the owner's context only: a response landing
      // after an account switch must not surface A's result (or A's retry
      // callback) on B's screen.
      if (ref.read(currentUserIdProvider) != ownerUserId) return;
      if (result.isError) {
        AppSnackBar.showError(
          context,
          removeFailedCopy,
          action: AppSnackBarAction(
            label: retryLabel,
            onPressed: () {
              // Snackbar actions are synchronous; the async work lives in
              // [_removeItem], which re-applies the owner check, the
              // in-flight guard, and re-issues feedback on a repeated
              // failure. The owner identity travels explicitly — the active
              // account is never adopted as the operation owner.
              if (!mounted) return;
              // ignore: unawaited_futures
              _removeItem(item, ownerUserId: ownerUserId);
            },
          ),
        );
      }
    } finally {
      // Safe reset even if the widget was disposed mid-flight: setState
      // only when still mounted, plain removal otherwise. Only this
      // operation's own key is cleared — B's in-flight guard is untouched.
      if (mounted) {
        setState(() => _removingKeys.remove(key));
      } else {
        _removingKeys.remove(key);
      }
    }
  }

  /// Clears a stale failure snackbar when the account changes. The snackbar
  /// belongs to the previous account's failure; its retry callback is
  /// already neutralized by the owner check in [_removeItem], and this keeps
  /// the stale surface from lingering on the new account's screen.
  /// `mounted` alone is not protection here: the widget stays mounted
  /// across an account switch.
  void _onAccountChanged() {
    ScaffoldMessenger.of(context).clearSnackBars();
  }

  @override
  Widget build(BuildContext context) {
    final userId = ref.watch(currentUserIdProvider);
    // Account switch drops the previous account's failure surface: the
    // snackbar (and its pinned-owner retry) belongs to the old account.
    // Mutation safety itself does not rely on this — the owner check in
    // [_removeItem] neutralizes stale callbacks even if this listener ever
    // misses — but the stale message must not linger on the new account.
    ref.listen(currentUserIdProvider, (previous, next) {
      if (previous != next) _onAccountChanged();
    });
    return Scaffold(
      appBar: AppBar(
        title: Text(context.l10n.savedItemsTitle),
        actions: [
          PopupMenuButton<String?>(
            initialValue: _selectedType,
            onSelected: (value) {
              // Client-side filter over the canonical saved-items list.
              setState(() => _selectedType = value);
            },
            itemBuilder: (context) => [
              PopupMenuItem(value: null, child: Text(context.l10n.commonAll)),
              PopupMenuItem(
                value: 'for_sale',
                child: Text(context.l10n.resourceTypeForSale),
              ),
              PopupMenuItem(
                value: 'auction',
                child: Text(context.l10n.resourceTypeAuction),
              ),
            ],
          ),
        ],
      ),
      body: ref
          .watch(savedItemsProvider(userId))
          .when(
            loading: () => const Center(child: LoadingIndicator()),
            // CANONICAL page-level error (PageErrorState): safe localized copy
            // only, the raw [error] never reaches the screen. Covers both
            // unexpected provider failures and data(Result.error).
            error: (error, stackTrace) => Center(
              child: PageErrorState(
                onRetry: () => ref.invalidate(savedItemsProvider(userId)),
              ),
            ),
            data: (result) {
              if (result.isError) {
                return Center(
                  child: PageErrorState(
                    onRetry: () =>
                        ref.invalidate(savedItemsProvider(userId)),
                  ),
                );
              }
              final allItems = result.data!;
              final l10n = context.l10n;

              // Two different meanings, two different states:
              // 1. the account saved nothing at all  → collection empty;
              // 2. items exist but this type filter matches none → filter empty.
              if (allItems.isEmpty) {
                return Center(
                  child: EmptyState(
                    icon: Icons.bookmarks_outlined,
                    title: l10n.emptySavedTitle,
                    subtitle: l10n.emptySavedMessage,
                  ),
                );
              }

              final items = _selectedType == null
                  ? allItems
                  : allItems
                        .where(
                          (item) =>
                              (item.targetType == TargetType.forSale
                                  ? 'for_sale'
                                  : 'auction') ==
                              _selectedType,
                        )
                        .toList();
              if (items.isEmpty) {
                return Center(
                  child: EmptyState(
                    icon: Icons.filter_alt_off_outlined,
                    title: l10n.emptySearchTitle,
                    subtitle: l10n.emptySearchMessage,
                    actionLabel: l10n.resetFilterAction,
                    onAction: () => setState(() => _selectedType = null),
                  ),
                );
              }
              return ListView.builder(
                itemCount: items.length,
                itemBuilder: (context, index) =>
                    _buildSavedItemCard(items[index], userId),
              );
            },
          ),
    );
  }

  Widget _buildSavedItemCard(SavedItemModel item, String userId) {
    final photoUrl = item.mediaThumbnailUrl;
    return Card(
      margin: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p16,
        vertical: AppMetrics.p8,
      ),
      child: ListTile(
        leading: photoUrl != null
            ? ClipRRect(
                borderRadius: BorderRadius.circular(AppShape.r8),
                child: AppImage(
                  imageUrl: photoUrl,
                  width: _thumbWidth,
                  height: _thumbHeight,
                  fit: BoxFit.cover,
                  errorWidget: _savedItemPlaceholder(context, item),
                ),
              )
            : _savedItemPlaceholder(context, item),
        title: Text(
          item.isForSale
              ? item.forSaleTitle ?? context.l10n.savedItemUntitled
              : item.auctionTitle ?? context.l10n.savedItemUntitled,
        ),
        subtitle: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              item.isForSale
                  ? CurrencyUtils.formatInt(item.forSalePrice ?? 0)
                  : CurrencyUtils.formatInt(
                      (item.currentBid ?? item.startPrice ?? 0).round(),
                    ),
            ),
            const SizedBox(height: 4),
            Container(
              padding: const EdgeInsets.symmetric(
                horizontal: AppMetrics.p8,
                vertical: AppMetrics.p4,
              ),
              decoration: BoxDecoration(
                color: Theme.of(
                  context,
                ).colorScheme.primary.withValues(alpha: 0.1),
                borderRadius: BorderRadius.circular(AppShape.r4),
              ),
              child: Text(
                item.isForSale
                    ? context.l10n.resourceTypeForSale
                    : context.l10n.resourceTypeAuction,
                style: Theme.of(context).textTheme.labelSmall?.copyWith(
                  color: Theme.of(context).colorScheme.primary,
                  fontWeight: FontWeight.w500,
                ),
              ),
            ),
          ],
        ),
        trailing: IconButton(
          icon: Icon(
            Icons.bookmark_remove,
            semanticLabel: context.l10n.savedItemRemoveSemantic,
          ),
          // Disabled while this account's remove for this target is in
          // flight, so the row cannot start a second operation for the same
          // backend row. Owner-scoped: another account's in-flight remove
          // for the same target does not disable this row.
          onPressed: _removingKeys.contains(_removeKey(userId, item))
              ? null
              : () => _confirmRemoveItem(item),
        ),
        onTap: () {
          // Canonical navigation seam: NavigationHandler, never a raw
          // context.push in the UI layer.
          final navigationHandler = ref.read(navigationHandlerProvider);
          if (item.isForSale) {
            navigationHandler.navigateToForSaleDetail(item.targetId);
          } else {
            navigationHandler.navigateToAuction(item.targetId);
          }
        },
      ),
    );
  }

  /// Icon fallback for saved rows without a canonical media thumbnail.
  Widget _savedItemPlaceholder(BuildContext context, SavedItemModel item) {
    return Container(
      width: _thumbWidth,
      height: _thumbHeight,
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Icon(
        item.isForSale ? Icons.list_alt : Icons.gavel,
        color: Theme.of(context).colorScheme.primary,
      ),
    );
  }
}
