/// Shipping quote input sheet — the single form authority for the seller's
/// manual shipping quote (ongkir + packing, all-in).
///
/// DOMAIN AUTHORITY: Shipping (commerce). Chat never renders or owns this
/// form — it forwards the seller's intent here, exactly like checkout is
/// forwarded through openForSaleCheckout. The wire contract is
/// `POST /api/v1/chat/:chat_id/shipping-quote` (backend authoritative:
/// expiry defaults to 24h, max 7 days; one ACTIVE quote per context, prior
/// revisions are superseded server-side).
library;

import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/utils/transport_label.dart';
import 'package:hishumi/shared/shared.dart';

/// What the seller submitted: all-in cost (smallest currency unit), the
/// canonical transport type, the expedition/service label, the MANDATORY
/// kota/kabupaten destination lock, and an optional note.
typedef ShippingQuoteFormResult = ({
  int cost,
  String? note,
  String transportType,
  String courierName,
  String destinationCityId,
  String destinationProvinceId,
});

class ShippingQuoteFormSheet extends StatefulWidget {
  const ShippingQuoteFormSheet({super.key, required this.productTitle});

  final String productTitle;

  /// Opens the sheet. Returns the submitted value, or `null` when dismissed.
  static Future<ShippingQuoteFormResult?> show({
    required BuildContext context,
    required String productTitle,
  }) {
    return AppBottomSheetBase.show<ShippingQuoteFormResult>(
      context: context,
      title: context.l10n.shippingQuoteTitle,
      // EDGE-TO-EDGE BODY: the embedded footer owns the horizontal gutter;
      // the base keeps only its vertical spacing, so exactly one p16 governs
      // the field and CTA edges.
      padding: const EdgeInsets.symmetric(vertical: AppMetrics.p24),
      content: ShippingQuoteFormSheet(productTitle: productTitle),
    );
  }

  @override
  State<ShippingQuoteFormSheet> createState() => _ShippingQuoteFormSheetState();
}

class _ShippingQuoteFormSheetState extends State<ShippingQuoteFormSheet> {
  final _formKey = GlobalKey<FormState>();
  final _costController = TextEditingController();
  final _courierNameController = TextEditingController();
  final _noteController = TextEditingController();

  ShippingType? _selectedTransportType;
  Province? _selectedProvince;
  City? _selectedCity;

  @override
  void dispose() {
    _costController.dispose();
    _courierNameController.dispose();
    _noteController.dispose();
    super.dispose();
  }

  /// Submit gate: every required field must be valid BEFORE the CTA can be
  /// pressed. Field validators still paint inline errors for any invalid
  /// non-empty input.
  bool get _canSubmit {
    if (_selectedTransportType == null) return false;
    if (_courierNameController.text.trim().isEmpty) return false;
    final cost = MoneyInputFormatter.parseAmount(_costController.text.trim());
    if (cost == null || cost <= 0) return false;
    if (_selectedProvince == null || _selectedCity == null) return false;
    return true;
  }

  void _submit() {
    if (!_canSubmit) return;
    if (!(_formKey.currentState?.validate() ?? false)) return;
    final cost = MoneyInputFormatter.parseAmount(_costController.text.trim());
    final transportType = _selectedTransportType;
    final province = _selectedProvince;
    final city = _selectedCity;
    final courierName = _courierNameController.text.trim();
    if (cost == null || cost <= 0) return;
    if (transportType == null || courierName.isEmpty) return;
    if (province == null || city == null) return;
    final note = _noteController.text.trim();
    Navigator.of(context).pop((
      cost: cost,
      note: note.isEmpty ? null : note,
      transportType: transportType.name,
      courierName: courierName,
      destinationCityId: city.id,
      destinationProvinceId: province.id,
    ));
  }

  @override
  Widget build(BuildContext context) {
    // Fixed-footer sheet (same pattern as AddressFormDialog): the body bound
    // is the sheet's LIVE content allocation — the form scrolls inside it
    // while the CTA footer stays pinned. The base owns the keyboard lift +
    // system spacer, so the embedded bar reserves neither again
    // (BOTTOMSHEET-03).
    return ConstrainedBox(
      constraints: BoxConstraints(
        maxHeight: AppBottomSheetBase.contentAllocationOf(context),
      ),
      child: Column(
        children: [
          Expanded(
            child: Form(
              key: _formKey,
              child: ListView(
                // Design spacing only: the base lift owns the keyboard inset,
                // so no `+ viewInsets.bottom` tail here (second reservation).
                // Horizontal gutter belongs to this body because the fixed
                // footer owns the same p16 (base is vertical-only here).
                padding: const EdgeInsets.symmetric(horizontal: AppMetrics.p16),
                children: [
                  Text(
                    widget.productTitle,
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                  const SizedBox(height: AppMetrics.p12),
                  AppDropdownField<ShippingType>(
                    value: _selectedTransportType,
                    labelText: context.l10n.shippingTypeLabel,
                    isRequired: true,
                    hintText: context.l10n.shippingTypeHint,
                    items: ShippingType.values
                        .map(
                          (type) => DropdownMenuItem<ShippingType>(
                            value: type,
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                Text(type.emoji),
                                const SizedBox(width: AppMetrics.p8),
                                Text(transportLabel(context.l10n, type.name)),
                              ],
                            ),
                          ),
                        )
                        .toList(growable: false),
                    onChanged: (value) =>
                        setState(() => _selectedTransportType = value),
                  ),
                  const SizedBox(height: AppMetrics.p16),
                  AppTextField(
                    controller: _courierNameController,
                    labelText: context.l10n.shippingNameLabel,
                    isRequired: true,
                    hintText: context.l10n.shippingNameHint,
                    onChanged: (_) => setState(() {}),
                  ),
                  const SizedBox(height: AppMetrics.p16),
                  AppTextField(
                    controller: _costController,
                    keyboardType: TextInputType.number,
                    inputFormatters: const [MoneyInputFormatter()],
                    labelText: context.l10n.shippingQuoteCostLabel,
                    isRequired: true,
                    hintText: context.l10n.shippingQuoteCostHint,
                    onChanged: (_) => setState(() {}),
                    validator: (value) {
                      final parsed = MoneyInputFormatter.parseAmount(
                        value ?? '',
                      );
                      if (parsed == null || parsed <= 0) {
                        return context.l10n.shippingQuoteCostInvalid;
                      }
                      return null;
                    },
                  ),
                  const SizedBox(height: AppMetrics.p16),
                  // DESTINATION LOCK (kota/kabupaten level only — never kecamatan
                  // or desa): the quote only ever applies to a buyer whose address
                  // city matches this selection.
                  ProvinceDropdown(
                    selectedProvince: _selectedProvince,
                    onChanged: (province) {
                      setState(() {
                        _selectedProvince = province;
                        _selectedCity =
                            null; // cascade: cities depend on province
                      });
                    },
                    labelText: context.l10n.shippingQuoteProvinceLabel,
                    isRequired: true,
                    validator: (value) => value == null
                        ? context.l10n.shippingQuoteProvinceRequired
                        : null,
                  ),
                  const SizedBox(height: AppMetrics.p16),
                  CityDropdown(
                    selectedCity: _selectedCity,
                    selectedProvince: _selectedProvince,
                    onChanged: (city) => setState(() => _selectedCity = city),
                    labelText: context.l10n.shippingQuoteCityLabel,
                    isRequired: true,
                    validator: (value) => value == null
                        ? context.l10n.shippingQuoteCityRequired
                        : null,
                  ),
                  const SizedBox(height: AppMetrics.p16),
                  AppTextField(
                    controller: _noteController,
                    maxLines: 2,
                    labelText: context.l10n.shippingQuoteNoteLabel,
                    hintText: context.l10n.shippingQuoteNoteHint,
                  ),
                  const SizedBox(height: AppMetrics.p12),
                  // Backend truth surfaced to the seller: the quote lives 24h by
                  // default (max 7 days) and replaces any previous active quote.
                  Text(
                    context.l10n.shippingQuoteInfo,
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                      fontStyle: FontStyle.italic,
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
          ),
          // Fixed footer: the single completion CTA. Disabled until every
          // required identity/destination field is valid; the backend stays
          // the authority for the stored quote.
          BottomActionBar(
            embeddedInLiftedSheet: true,
            primary: BottomBarAction(
              label: context.l10n.shippingQuoteSendToBuyer,
              icon: Icons.local_shipping_outlined,
              onPressed: _canSubmit ? _submit : null,
            ),
          ),
        ],
      ),
    );
  }
}
