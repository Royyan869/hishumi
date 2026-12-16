part of 'order_action_handler.dart';

class _ShippingConfirmationForm extends StatefulWidget {
  final Order order;
  final void Function(String, String, ShippingProofData) onShipOrder;

  const _ShippingConfirmationForm({
    required this.order,
    required this.onShipOrder,
  });

  @override
  State<_ShippingConfirmationForm> createState() =>
      _ShippingConfirmationFormState();
}

class _ShippingConfirmationFormState extends State<_ShippingConfirmationForm> {
  final _formKey = GlobalKey<FormState>();
  final _referenceController = TextEditingController();
  final _noteController = TextEditingController();

  /// ONE authority with the backend (`isValidTrackingNumber`, tracking proof
  /// type): free text — no digit-only rule — with this minimum length.
  static const int minReferenceLength = 6;

  @override
  void dispose() {
    _referenceController.dispose();
    _noteController.dispose();
    super.dispose();
  }

  String? _validateReference(String? value) {
    // Validated as submitted (trimmed), never on the raw buffer.
    final reference = (value ?? '').trim();
    if (reference.length < minReferenceLength) {
      return AppLocalizations.of(
        context,
      )!.orderShipReferenceMinLength(minReferenceLength);
    }
    return null;
  }

  void _submit() {
    // Field-level validation is INLINE: a failed validate() paints the
    // errors on the fields, so no Snackbar is needed here. The sheet is
    // dismissed synchronously on success; the caller performs the ship
    // mutation, so a second tap cannot target the same operation.
    if (!(_formKey.currentState?.validate() ?? false)) return;
    final note = _noteController.text.trim();
    Navigator.of(context).pop();
    widget.onShipOrder(
      widget.order.id,
      widget.order.sellerId,
      ShippingProofData(
        shippingReference: _referenceController.text.trim(),
        note: note.isEmpty ? null : note,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    // Fixed-footer sheet (same pattern as ShippingQuoteFormSheet): the body
    // bound is the sheet's LIVE content allocation — the form scrolls inside
    // it while the CTA footer stays pinned. The base owns the keyboard lift +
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
                padding: EdgeInsets.zero,
                children: [
                  Text(
                    l10n.orderShipReferenceHelp,
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                  const SizedBox(height: core.AppMetrics.p12),
                  AppTextField(
                    controller: _referenceController,
                    labelText: l10n.orderShipReferenceLabel,
                    isRequired: true,
                    hintText: l10n.orderShipReferenceHint,
                    validator: _validateReference,
                    textCapitalization: TextCapitalization.characters,
                  ),
                  const SizedBox(height: core.AppMetrics.p12),
                  AppTextField(
                    controller: _noteController,
                    maxLines: 2,
                    labelText: l10n.orderShipNoteLabel,
                    hintText: l10n.orderShipNoteHint,
                  ),
                ],
              ),
            ),
          ),
          BottomActionBar(
            embeddedInLiftedSheet: true,
            primary: BottomBarAction(
              label: l10n.orderShipConfirmTitle,
              icon: Icons.local_shipping_outlined,
              onPressed: _submit,
            ),
          ),
        ],
      ),
    );
  }
}
