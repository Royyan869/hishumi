/// Seller Shipping Options Selector
///
/// Reusable multi-select section embedded in create_for_sale_screen,
/// seller_for_sale_shipping_screen, create_auction_screen, and the auction
/// edit screen. Loads the seller's
/// **saved** global shipping options via the canonical shipping repository
/// and lets the seller tick which ones apply to this sale surface.
///
/// Every saved option is selectable. A product only uses the options ticked
/// here — saving an option in the management surface never applies it to a
/// product automatically.
///
/// The selector does NOT call the persistence endpoint itself - the owning
/// screen decides when to persist. The selector exposes its current selection
/// through [onSelectionChanged] and renders three honest states:
///   - loading (showing a spinner)
///   - empty (seller has zero saved options -> warning banner)
///   - populated (selectable cards for each saved option, multi-select)
///
/// ADDING OPTIONS: this widget never creates a shipping option itself — that
/// is the job of the ONE canonical management surface (/seller/shipping, the
/// one-package setup screen). A single "Atur Pengiriman" affordance is
/// rendered in BOTH the empty and populated states and routes there, so a
/// seller who already has a saved option can still add another. Returning
/// from that surface re-fetches the saved list; without it the selector would
/// keep the list loaded in initState and a freshly created option would never
/// show up. An inline name+type form here is a killed design — do not add a
/// second creation path.
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart' hide ConnectionState;
import 'package:hishumi/domains/commerce/transaction/shipping/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/utils/transport_label.dart';

class SellerShippingSetupsSelector extends ConsumerStatefulWidget {
  /// Initial selection (used by edit flow when the screen knows the prior IDs;
  /// the create flow passes `const []`).
  final List<String> initialSelectedIds;

  /// Called whenever the selection changes. The full list of selected
  /// option IDs is passed each time.
  final ValueChanged<List<String>> onSelectionChanged;

  /// Optional hint text rendered under the section title.
  final String? helperText;

  const SellerShippingSetupsSelector({
    super.key,
    this.initialSelectedIds = const [],
    required this.onSelectionChanged,
    this.helperText,
  });

  @override
  ConsumerState<SellerShippingSetupsSelector> createState() =>
      _SellerShippingSetupsSelectorState();
}

class _SellerShippingSetupsSelectorState
    extends ConsumerState<SellerShippingSetupsSelector> {
  late Set<String> _selected;
  late Future<List<ShippingSetup>> _future;

  @override
  void initState() {
    super.initState();
    _selected = widget.initialSelectedIds.toSet();
    _future = _loadOptions();
  }

  /// Opens the ONE canonical surface where shipping options are authored
  /// (identity + destinations in one package). Shared by both states so there
  /// is exactly one navigation call site — never a second "add" path.
  Future<void> _openShippingManagement() async {
    await context.push(RoutePaths.sellerShipping);
    if (!mounted) return;
    // Block body on purpose: an arrow closure returns the assigned Future and
    // trips "setState() callback argument returned a Future".
    setState(() {
      _future = _loadOptions();
    });
  }

  Future<List<ShippingSetup>> _loadOptions() async {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      return const [];
    }
    final repo = ref.read(shippingRepositoryProvider);
    final result = await repo.listMyShippingSetups();
    if (result.isError) {
      throw Exception(result.error ?? 'Failed to load shipping options');
    }
    final options = result.data ?? const <ShippingSetup>[];
    return Future.wait(
      options.map((option) async {
        if (option.coverageAreas.isNotEmpty) return option;
        final detail = await repo.getShippingSetupById(option.id);
        if (detail.isSuccess && detail.data != null) return detail.data!;
        return option;
      }),
    );
  }

  void _toggle(String id) {
    setState(() {
      if (_selected.contains(id)) {
        _selected.remove(id);
      } else {
        _selected.add(id);
      }
    });
    widget.onSelectionChanged(_selected.toList(growable: false));
  }

  @override
  Widget build(BuildContext context) {
    return FutureBuilder<List<ShippingSetup>>(
      future: _future,
      builder: (context, snap) {
        if (snap.connectionState != ConnectionState.done) {
          return const _LoadingPlaceholder();
        }
        if (snap.hasError) {
          return _ErrorPlaceholder(
            message: snap.error.toString(),
            onRetry: () {
              // Same reason as _openShippingManagement: block body, never an
              // arrow closure returning the Future.
              setState(() {
                _future = _loadOptions();
              });
            },
          );
        }
        final options = snap.data ?? const [];
        if (options.isEmpty) {
          return _EmptyOptionsBanner(onManage: _openShippingManagement);
        }
        return _populated(options);
      },
    );
  }

  Widget _populated(List<ShippingSetup> options) {
    final colorScheme = Theme.of(context).colorScheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (widget.helperText != null)
          Padding(
            padding: const EdgeInsets.only(bottom: AppMetrics.p12),
            child: Text(
              widget.helperText!,
              style: context.typeRoles.bodyDense.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        // Canonical add-option affordance: present even when the seller
        // already has saved options, otherwise a listing could never gain a
        // second shipping option. Selection stays optional — an empty
        // selection publishes anyway (quote covers delivery).
        Align(
          alignment: Alignment.centerRight,
          child: TextButton.icon(
            onPressed: _openShippingManagement,
            icon: const Icon(Icons.add, size: AppIconSize.inlineGlyph),
            label: Text(context.l10n.manageShipping),
          ),
        ),
        const SizedBox(height: 4),
        for (final option in options)
          Padding(
            padding: const EdgeInsets.only(bottom: AppMetrics.p8),
            child: _ShippingOptionCard(
              key: ValueKey('shipping-option-${option.id}'),
              option: option,
              selected: _selected.contains(option.id),
              onTap: () => _toggle(option.id),
            ),
          ),
      ],
    );
  }
}

class _ShippingOptionCard extends StatelessWidget {
  final ShippingSetup option;
  final bool selected;
  final VoidCallback onTap;

  const _ShippingOptionCard({
    super.key,
    required this.option,
    required this.selected,
    required this.onTap,
  });

  String _semanticLabel(BuildContext context) {
    final parts = <String>[
      option.displayName,
      transportLabel(context.l10n, option.type.name),
      if ((option.internalNote ?? '').trim().isNotEmpty)
        context.l10n.shippingNoteLabel(option.internalNote!),
      if (option.coverageAreas.isNotEmpty)
        context.l10n.shippingCoverageSemantic(
          option.provinceCount,
          option.cityCount,
          option.specialRateCityCount,
          option.excludedCityCount,
        ),
    ];
    return parts.join(', ');
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final note = option.internalNote?.trim() ?? '';
    final hasCoverage = option.coverageAreas.isNotEmpty;

    return Semantics(
      button: true,
      selected: selected,
      label: _semanticLabel(context),
      onTapHint: selected
          ? context.l10n.deselectShippingOptionHint
          : context.l10n.selectShippingOptionHint,
      child: Material(
        color: selected
            ? scheme.primary.withValues(alpha: 0.05)
            : scheme.surface,
        clipBehavior: Clip.antiAlias,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(AppShape.r12),
          side: BorderSide(
            color: selected ? scheme.primary : scheme.outlineVariant,
            width: selected ? 2 : 1,
          ),
        ),
        child: InkWell(
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(
              AppMetrics.p12,
              AppMetrics.p12,
              AppMetrics.p8,
              AppMetrics.p12,
            ),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                CircleAvatar(
                  radius: 18,
                  backgroundColor: scheme.primary.withValues(alpha: 0.1),
                  child: Text(
                    option.emoji,
                    style: context.typeRoles.titleCompact,
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Expanded(
                            child: Text(
                              option.displayName,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: context.typeRoles.titleCompact.copyWith(
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                          ),
                          const SizedBox(width: 8),
                          Text(
                            transportLabel(context.l10n, option.type.name),
                            style: context.typeRoles.labelMicro.copyWith(
                              color: scheme.onSurfaceVariant,
                            ),
                          ),
                        ],
                      ),
                      if (note.isNotEmpty) ...[
                        const SizedBox(height: 2),
                        Text(
                          context.l10n.shippingNoteLabel(note),
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: context.typeRoles.labelMicro.copyWith(
                            fontStyle: FontStyle.italic,
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                      if (hasCoverage) ...[
                        const SizedBox(height: 6),
                        Text(
                          context.l10n.shippingCoverageSummary(
                            option.provinceCount,
                            option.cityCount,
                            option.specialRateCityCount,
                            option.excludedCityCount,
                          ),
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: context.typeRoles.labelMicro.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
                const SizedBox(width: 8),
                Icon(
                  selected ? Icons.check_box : Icons.check_box_outline_blank,
                  size: AppIconSize.action,
                  color: selected ? scheme.primary : scheme.onSurfaceVariant,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

// =============================================================================
// PLACEHOLDERS
// =============================================================================

class _LoadingPlaceholder extends StatelessWidget {
  const _LoadingPlaceholder();

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(
        vertical: AppMetrics.p16,
        horizontal: AppMetrics.p12,
      ),
      decoration: BoxDecoration(
        color: colorScheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Row(
        children: [
          const SizedBox(
            width: 18,
            height: 18,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
          const SizedBox(width: 12),
          Text(
            context.l10n.loadingShippingOptions,
            style: context.typeRoles.bodyDense.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}

class _ErrorPlaceholder extends StatelessWidget {
  final String message;
  final VoidCallback onRetry;
  const _ErrorPlaceholder({required this.message, required this.onRetry});

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: colorScheme.error.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(AppShape.r8),
        border: Border.all(color: colorScheme.error.withValues(alpha: 0.25)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.shippingOptionsLoadFailed,
            style: context.typeRoles.bodyDense.copyWith(
              fontWeight: FontWeight.w600,
              color: colorScheme.error,
            ),
          ),
          const SizedBox(height: 4),
          Text(
            message,
            style: context.typeRoles.labelMicro.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 8),
          Align(
            alignment: Alignment.centerRight,
            child: OutlinedButton(
              onPressed: onRetry,
              child: Text(context.l10n.tryAgain),
            ),
          ),
        ],
      ),
    );
  }
}

class _EmptyOptionsBanner extends StatelessWidget {
  /// Routes to the canonical management surface. Injected so this banner owns
  /// no navigation of its own — one route call site for both states.
  final VoidCallback onManage;

  const _EmptyOptionsBanner({required this.onManage});

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: context.statusColors.warning.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(AppShape.r8),
        border: Border.all(
          color: context.statusColors.warning.withValues(alpha: 0.4),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Icons.local_shipping_outlined,
                size: AppIconSize.action,
                color: context.statusColors.warning,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  context.l10n.noShippingOptionsTitle,
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: FontWeight.w600,
                    color: context.statusColors.warning,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            context.l10n.noShippingOptionsBody,
            style: context.typeRoles.labelMicro.copyWith(
              color: colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 10),
          Align(
            alignment: Alignment.centerLeft,
            child: ElevatedButton.icon(
              onPressed: onManage,
              style: ElevatedButton.styleFrom(
                visualDensity: VisualDensity.compact,
              ),
              icon: const Icon(Icons.add, size: AppIconSize.inlineGlyph),
              label: Text(context.l10n.manageShipping),
            ),
          ),
        ],
      ),
    );
  }
}
