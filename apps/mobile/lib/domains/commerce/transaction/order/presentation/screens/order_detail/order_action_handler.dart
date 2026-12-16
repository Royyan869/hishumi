library;

import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';
import 'package:hishumi/shared/widgets/bottom_action_bar.dart';

// =============================================================================
// ORDER ACTION HANDLER - Decision V2 Contract
// =============================================================================
//
// Routes actions from backend Decision V2 contract to appropriate handlers.
// Each action contains:
// - type: Action type enum
// - endpoint: API endpoint to call
// - method: HTTP method
// - input_schema: Structured input definition
//
// The handler executes actions using backend-provided metadata,
// NOT hardcoded routing logic.
// =============================================================================

import 'package:flutter/material.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart'
    as order_domain;
import 'package:hishumi/domains/commerce/transaction/order/order.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/widgets/order_action_label_resolver.dart';
import 'package:hishumi/domains/social/rating/presentation/widgets/rating_submit_sheet.dart';
import 'package:hishumi/generated/app_localizations.dart';

part 'shipping_confirmation_form.dart';

/// Order Action Handler - routes backend actions to appropriate handlers
class OrderActionHandler {
  final Order order;
  final BuildContext context;

  // Seller action handler
  final void Function(
    String orderId,
    String sellerId,
    ShippingProofData proofData,
  )
  onShipOrder;

  // Buyer action handlers
  final void Function(String orderId, String buyerId) onConfirmDelivery;
  final void Function(String orderId) onExtendConfirmation;
  final void Function({required String orderId}) onOpenResolution;
  final VoidCallback onViewResolution;
  final VoidCallback onRespondResolution;
  // Buyer rating handler. Resolves true ONLY after the backend confirms the
  // rating (POST /orders/:id/ratings success); false on any failure. Opens
  // the canonical rating form and closes it on success.
  final Future<bool> Function(
    String orderId,
    String toUserId,
    int rating,
    String? review,
  )
  onRate;
  final void Function(Order order) onPayNow;

  /// [reason] is the buyer's optional free text (null when left empty —
  /// owner canonical 3C-2; the backend stores SQL NULL).
  final void Function(String orderId, String? reason) onCancelOrder;

  // Support handler
  final VoidCallback onRequestSupport;

  // Chat-seller destination is owned by the order detail flow. The backend
  // action type `contact_seller` (label_key `action.chat_seller`) delegates
  // here — no new navigation architecture is introduced.
  final VoidCallback? onChatSeller;

  const OrderActionHandler({
    required this.order,
    required this.context,
    required this.onShipOrder,
    required this.onConfirmDelivery,
    required this.onExtendConfirmation,
    required this.onOpenResolution,
    required this.onViewResolution,
    required this.onRespondResolution,
    required this.onRate,
    required this.onPayNow,
    required this.onCancelOrder,
    required this.onRequestSupport,
    this.onChatSeller,
  });

  /// Handle action based on backend-provided action type
  Future<void> handleAction(order_domain.Action action) async {
    // Check if action is blocked
    if (!action.enabled) {
      _showBlockedMessage(action);
      return;
    }

    // Route action based on type
    switch (action.type) {
      // Seller actions
      case 'mark_shipped':
        return _handleMarkShipped(action);

      // B4A: "Terima Barang" = complete (single click, final acceptance + escrow release)
      case 'complete':
        return _handleCompleteOrder();
      case 'open_resolution':
        return onOpenResolution(orderId: order.id);
      case 'view_resolution':
        return onViewResolution();
      case 'respond_resolution':
        return onRespondResolution();
      case 'rate':
        return _handleRate();
      case 'pay':
        return _handlePayNow();
      case 'cancel':
        return _handleCancelOrder(action);

      // Common actions
      case 'extend_confirmation':
        return _handleExtendConfirmation();

      // Backend secondary actions with an existing destination in this flow
      // (I18N-07): labels stay presentation-only, routing stays on `type`.
      case 'contact_seller':
        return _handleContactSeller(action);
      case 'contact_support':
        return onRequestSupport();

      // Unknown action - show info (localized label, never a raw `action.*`)
      default:
        _showUnknownActionInfo(action);
    }
  }

  void _handleMarkShipped(order_domain.Action action) {
    // Show shipping proof dialog
    // This dialog will collect tracking number and call onShipOrder
    _showShippingDialog(action);
  }

  Future<void> _handleCompleteOrder() async {
    final l10n = AppLocalizations.of(context)!;
    // B4A: Single-click final acceptance — releases funds to seller.
    // Must show clear confirmation dialog (financial action).
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.orderActionConfirmReceipt,
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            Icons.warning_amber_outlined,
            color: context.statusColors.warning,
            size: AppIconSize.display,
          ),
          const SizedBox(height: 16),
          Text(
            l10n.orderCompleteConfirmBody,
            style: context.typeRoles.titleCompact,
          ),
          const SizedBox(height: 8),
          Text(
            l10n.orderCompleteConfirmDetail,
            style: context.typeRoles.bodyDense.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
      confirmLabel: l10n.orderCompleteConfirmAction,
      cancelLabel: l10n.cancel,
    );
    if (confirmed) {
      onConfirmDelivery(order.id, order.buyerId);
    }
  }

  /// Buyer: submit a one-time rating for this completed order.
  ///
  /// Opens the canonical rating form (stars + optional comment). The form
  /// closes itself only after the backend confirms success; on failure it
  /// stays open (the submit handler surfaces the error via snackbar).
  Future<void> _handleRate() async {
    await RatingSubmitSheet.show(
      context: context,
      onSubmit: (ratingValue, comment) =>
          onRate(order.id, order.sellerId, ratingValue, comment),
    );
  }

  void _handlePayNow() {
    onPayNow(order);
  }

  void _handleCancelOrder(order_domain.Action action) {
    // Check if action has input schema for reason
    _showCancelDialog(action);
  }

  Future<void> _handleExtendConfirmation() {
    // Show confirmation extension dialog
    return _showExtendConfirmationDialog();
  }

  void _showBlockedMessage(order_domain.Action action) {
    final blocked = action.blocked;
    if (blocked == null) return;

    final l10n = AppLocalizations.of(context)!;
    AppDialog.info(
      context: context,
      title: l10n.orderActionNotAvailableTitle,
      // Never expose a raw backend key: fall back to the smallest existing
      // localized generic message when the backend omits a human reason.
      message: blocked.reason ?? l10n.anErrorOccurred,
      closeLabel: l10n.ok,
    );
  }

  /// `contact_seller` delegates to the chat-seller destination that already
  /// exists in the order detail flow. No evidence/API/navigation feature is
  /// created here — only routing of an existing callback.
  void _handleContactSeller(order_domain.Action action) {
    final chatSeller = onChatSeller;
    if (chatSeller != null) {
      chatSeller();
      return;
    }
    // Safe localized presentation while no callback is wired.
    _showUnknownActionInfo(action);
  }

  void _showUnknownActionInfo(order_domain.Action action) {
    final l10n = AppLocalizations.of(context)!;
    AppDialog.info(
      context: context,
      title: l10n.orderActionInfoTitle,
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(l10n.orderActionInfoType(action.type)),
          const SizedBox(height: 8),
          // Canonical localized label — raw `action.*` keys never reach UI.
          Text(resolveOrderActionLabel(l10n, action.labelKey)),
          const SizedBox(height: 8),
          Text(l10n.orderActionInfoEndpoint(action.endpoint)),
          const SizedBox(height: 8),
          Text(l10n.orderActionInfoMethod(action.method)),
          if (action.financial) ...[
            const SizedBox(height: 8),
            Text(
              l10n.orderActionInfoFinancial,
              style: const TextStyle(fontWeight: FontWeight.bold),
            ),
          ],
        ],
      ),
      closeLabel: l10n.close,
    );
  }

  void _showShippingDialog(order_domain.Action action) {
    // Canonical form sheet (same contract as ShippingQuoteFormSheet): the
    // base owns the title and the default content padding, and the form
    // carries its own fixed CTA footer via BottomActionBar — so no custom
    // padding wrap may inset the embedded bar's chrome.
    AppBottomSheetBase.show<void>(
      context: context,
      title: AppLocalizations.of(context)!.orderShipConfirmTitle,
      content: _ShippingConfirmationForm(
        order: order,
        onShipOrder: onShipOrder,
      ),
    );
  }

  void _showCancelDialog(order_domain.Action action) {
    final l10n = AppLocalizations.of(context)!;
    final reasonController = TextEditingController();

    AppDialog.showForm<void>(
      context: context,
      builder: (dialogContext) => AppDialog.form(
        title: l10n.orderActionCancelOrderOverdue,
        body: AppTextField(
          controller: reasonController,
          labelText: l10n.orderCancelReasonLabel,
          hintText: l10n.orderCancelReasonHint,
          maxLines: 3,
        ),
        actions: OverflowBar(
          alignment: MainAxisAlignment.end,
          overflowAlignment: OverflowBarAlignment.end,
          spacing: AppMetrics.p8,
          children: [
            TextButton(
              onPressed: () => Navigator.pop(dialogContext),
              child: Text(l10n.cancel),
            ),
            ElevatedButton(
              onPressed: () {
                // OWNER CANONICAL 3C-2: optional reason; empty stays null
                // (backend stores NULL — no fabricated fallback). Oversized
                // input is rejected here AND by the backend authority.
                final String? reason;
                try {
                  reason = CancelOrderParams.normalizeReason(
                    reasonController.text,
                  );
                } on ArgumentError {
                  AppSnackBar.showError(context, l10n.orderCancelReasonTooLong);
                  return;
                }
                Navigator.pop(dialogContext);
                onCancelOrder(order.id, reason);
              },
              style: ElevatedButton.styleFrom(
                backgroundColor: Theme.of(context).colorScheme.error,
              ),
              child: Text(l10n.orderActionCancelOrderOverdue),
            ),
          ],
        ),
      ),
    ).whenComplete(reasonController.dispose);
  }

  Future<void> _showExtendConfirmationDialog() async {
    final l10n = AppLocalizations.of(context)!;
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.orderActionExtendConfirmation,
      message: l10n.orderExtendConfirmBody,
      confirmLabel: l10n.orderExtendConfirmAction,
      cancelLabel: l10n.cancel,
    );
    if (confirmed) {
      // Call extend confirmation API
      onExtendConfirmation(order.id);
    }
  }
}
