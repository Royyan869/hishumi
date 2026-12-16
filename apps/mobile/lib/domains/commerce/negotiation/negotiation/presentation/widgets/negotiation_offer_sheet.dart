/// Canonical negotiation offer sheet — shared by the For Sale detail Nego CTA
/// and the chat banner Counter action (single form authority for the
/// "input nominal" step of the negotiation cycle).
///
/// CANONICAL NEGOTIATION ENTRY: the offer/counter nominal is entered HERE. Nothing navigates to chat
/// and no message is sent silently — the offer is posted to the canonical
/// chat-room-scoped negotiation endpoint (`POST /chat/rooms/:id/negotiate`)
/// and this sheet reports the outcome while the detail stays on screen:
///
/// - success → sheet closes; the caller shows the "terkirim" info;
/// - failure → inline error, sheet stays open with the typed input intact.
library;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/shared/utils/money_input_formatter.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

class NegotiationOfferSheet extends StatefulWidget {
  const NegotiationOfferSheet({
    super.key,
    required this.productTitle,
    required this.forSalePrice,
    required this.onSubmit,
  });

  final String productTitle;

  /// Canonical For Sale price for THIS listing, in integer Rupiah.
  ///
  /// `null` means the caller could not resolve the listing price. The sheet
  /// renders the unavailable state and keeps submit disabled — it never
  /// fabricates a number or falls back to a negotiation snapshot.
  final int? forSalePrice;

  /// `null` → offer accepted (sheet closes, caller shows the success info).
  /// A string → failure copy rendered inline; the sheet stays open.
  final Future<String?> Function(int price) onSubmit;

  /// Opens the sheet. Returns `true` only when the offer was accepted.
  static Future<bool> show({
    required BuildContext context,
    required String productTitle,
    required int? forSalePrice,
    required Future<String?> Function(int price) onSubmit,
  }) async {
    final sent = await AppBottomSheetBase.show<bool>(
      context: context,
      title: context.l10n.negotiationSheetTitle,
      content: NegotiationOfferSheet(
        productTitle: productTitle,
        forSalePrice: forSalePrice,
        onSubmit: onSubmit,
      ),
    );
    return sent ?? false;
  }

  @override
  State<NegotiationOfferSheet> createState() => _NegotiationOfferSheetState();
}

class _NegotiationOfferSheetState extends State<NegotiationOfferSheet> {
  final _formKey = GlobalKey<FormState>();
  final _priceController = TextEditingController();
  bool _submitting = false;
  String? _failure;

  @override
  void dispose() {
    _priceController.dispose();
    super.dispose();
  }

  /// ONE validation rule for the field error and the submit gate. The CTA is
  /// therefore disabled for exactly the states the validator rejects.
  String? _validateAmount(String? value) {
    final l10n = context.l10n;
    if (value == null || value.isEmpty) {
      return l10n.negotiationOfferRequired;
    }
    final forSalePrice = widget.forSalePrice;
    if (forSalePrice == null) {
      return l10n.negotiationForSalePriceUnavailable;
    }
    final price = MoneyInputFormatter.parseAmount(value);
    if (price == null) return l10n.negotiationOfferInvalid;
    if (price <= 0) return l10n.negotiationOfferMustBePositive;
    if (price > forSalePrice) {
      return l10n.negotiationOfferExceedsListing;
    }
    return null;
  }

  bool get _canSubmit =>
      !_submitting && _validateAmount(_priceController.text) == null;

  Future<void> _submit() async {
    if (!_canSubmit) return;
    if (!(_formKey.currentState?.validate() ?? false)) return;
    // Canonical money parse — grouped display in, integer business value out.
    final price = MoneyInputFormatter.parseAmount(_priceController.text);
    if (price == null) return;
    setState(() {
      _submitting = true;
      _failure = null;
    });
    final failure = await widget.onSubmit(price);
    if (!mounted) return;
    if (failure == null) {
      Navigator.of(context).pop(true);
    } else {
      setState(() {
        _submitting = false;
        _failure = failure;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final theme = Theme.of(context);
    return Form(
      key: _formKey,
      autovalidateMode: AutovalidateMode.onUserInteraction,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            widget.productTitle,
            style: context.typeRoles.titleCompact.copyWith(
              fontWeight: FontWeight.w500,
            ),
          ),
          const SizedBox(height: AppMetrics.p4),
          if (widget.forSalePrice != null) ...[
            Text(
              l10n.negotiationCurrentListPrice,
              style: context.typeRoles.labelMicro.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: AppMetrics.p4),
            Text(
              CurrencyUtils.formatInt(widget.forSalePrice!),
              key: const Key('negotiation_sheet_for_sale_price'),
              style: context.typeRoles.titleSection.copyWith(
                fontWeight: FontWeight.w700,
                color: theme.colorScheme.primary,
              ),
            ),
          ] else
            Text(
              l10n.negotiationForSalePriceUnavailable,
              key: const Key('negotiation_sheet_for_sale_price_unavailable'),
              style: context.typeRoles.bodyDense.copyWith(
                color: theme.colorScheme.error,
              ),
            ),
          const SizedBox(height: AppMetrics.p16),
          Text(
            l10n.negotiationOfferPrompt,
            style: context.typeRoles.bodyDense.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: AppMetrics.p16),
          AppTextField(
            controller: _priceController,
            keyboardType: TextInputType.number,
            inputFormatters: [
              TextInputFormatter.withFunction(
                (oldValue, newValue) =>
                    newValue.text.contains('-') ? oldValue : newValue,
              ),
              const MoneyInputFormatter(),
            ],
            enabled: !_submitting,
            autofocus: true,
            labelText: l10n.negotiationOfferAmountLabel,
            isRequired: true,
            prefixText: CurrencyUtils.prefix,
            onChanged: (_) => setState(() {}),
            validator: _validateAmount,
          ),
          if (_failure != null) ...[
            const SizedBox(height: AppMetrics.p8),
            Text(
              _failure!,
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.error,
              ),
            ),
          ],
          const SizedBox(height: AppMetrics.p16),
          Row(
            children: [
              Expanded(
                child: OutlinedButton(
                  onPressed: _submitting
                      ? null
                      : () => Navigator.of(context).pop(false),
                  child: Text(l10n.cancel),
                ),
              ),
              const SizedBox(width: AppMetrics.p12),
              Expanded(
                child: ElevatedButton(
                  onPressed: _canSubmit ? _submit : null,
                  child: _submitting
                      ? const SizedBox(
                          height: 18,
                          width: 18,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : Text(
                          l10n.negotiationSendOffer,
                          style: const TextStyle(fontWeight: FontWeight.bold),
                        ),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
