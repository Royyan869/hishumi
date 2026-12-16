import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/widgets/seller_shipping_options_selector.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';

/// Shipping-only editor for one product.
///
/// This is the ONE reusable UI for product-level shipping selection. It reads
/// the seller-owned product links from the canonical product shipping endpoint,
/// renders the existing [SellerShippingSetupsSelector], and writes through the
/// same overwrite endpoint used by create. It never edits price/content or
/// global seller options.
class SellerProductShippingEditor extends ConsumerStatefulWidget {
  final String productId;
  final String? title;
  final String? helperText;
  final Future<void> Function()? onSaved;

  const SellerProductShippingEditor({
    super.key,
    required this.productId,
    this.title,
    this.helperText,
    this.onSaved,
  });

  @override
  ConsumerState<SellerProductShippingEditor> createState() =>
      _SellerProductShippingEditorState();
}

class _SellerProductShippingEditorState
    extends ConsumerState<SellerProductShippingEditor> {
  List<String>? _initialIds;
  Set<String> _selected = <String>{};
  bool _loading = true;
  bool _saving = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    final result = await ref
        .read(shippingRepositoryProvider)
        .getProductShippingSetups(widget.productId);
    if (!mounted) return;
    result.fold(
      (error) => setState(() {
        _loading = false;
        _error = error;
      }),
      (ids) => setState(() {
        _loading = false;
        _initialIds = List<String>.unmodifiable(ids);
        _selected = ids.toSet();
      }),
    );
  }

  Future<void> _save() async {
    setState(() {
      _saving = true;
      _error = null;
    });
    final result = await ref
        .read(shippingRepositoryProvider)
        .setProductShippingSetups(widget.productId, _selected.toList());
    if (!mounted) return;
    result.fold(
      (error) {
        setState(() {
          _saving = false;
          _error = error;
        });
        AppSnackBar.showError(context, error);
      },
      (_) async {
        setState(() => _saving = false);
        AppSnackBar.showSuccess(context, context.l10n.shippingSettingsSaved);
        await widget.onSaved?.call();
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (widget.title != null) ...[
          Text(
            widget.title!,
            style: context.typeRoles.titleSection.copyWith(
              fontWeight: FontWeight.bold,
            ),
          ),
          const SizedBox(height: 8),
        ],
        Text(
          widget.helperText ?? context.l10n.productShippingHint,
          style: context.typeRoles.bodyDense.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 12),
        if (_loading)
          const Padding(
            padding: EdgeInsets.symmetric(vertical: AppMetrics.p24),
            child: Center(child: CircularProgressIndicator()),
          )
        else if (_initialIds == null)
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                _error ?? context.l10n.productShippingLoadFailed,
                style: context.typeRoles.bodyDense.copyWith(
                  color: scheme.error,
                ),
              ),
              const SizedBox(height: 8),
              OutlinedButton(
                onPressed: _load,
                child: Text(context.l10n.tryAgain),
              ),
            ],
          )
        else ...[
          SellerShippingSetupsSelector(
            initialSelectedIds: _initialIds!,
            onSelectionChanged: (ids) => _selected = ids.toSet(),
          ),
          if (_error != null) ...[
            const SizedBox(height: 8),
            Text(
              _error!,
              style: context.typeRoles.bodyDense.copyWith(color: scheme.error),
            ),
          ],
          const SizedBox(height: 12),
          SizedBox(
            width: double.infinity,
            child: FilledButton(
              onPressed: _saving ? null : _save,
              child: _saving
                  ? const SizedBox(
                      width: 16,
                      height: 16,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : Text(context.l10n.saveShipping),
            ),
          ),
        ],
      ],
    );
  }
}
