/// Commerce-owned checkout intent — the ONLY canonical way another domain
/// opens checkout for a For Sale.
///
/// OWNER RULE: chat (and any other host) is a display layer that forwards an
/// intent. The commerce authority decides what checkout requires:
/// - resolves the LIVE listing (a transient cache miss must not dead-end the
///   CTA into "ID produk belum tersedia");
/// - enforces the seller trust gate;
/// - resolves the physical product id checkout prices against;
/// - carries the negotiation binding the caller forwards (deal price).
/// No caller may re-implement any of these rules.
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/order_providers.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/entities/order_params.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';

/// One in-flight CTA preflight per sale surface. A repeated tap must not issue a
/// second request or a second navigation; the first decision owns the CTA.
final Set<String> _forSalePreflightInFlight = <String>{};

/// What a host carries per CTA: the listing id plus the deal binding it got
/// from the negotiation authority (null → checkout prices at list price).
class CheckoutIntent {
  final String forSaleId;
  final String? negotiationId;

  const CheckoutIntent({required this.forSaleId, this.negotiationId});
}

/// Opens checkout for [intent] from any host screen and returns when done.
Future<void> openForSaleCheckout(
  BuildContext context,
  WidgetRef ref,
  CheckoutIntent intent, {
  String? shippingQuoteId,
  String? chatId,
}) async {
  ForSale? forSale;
  try {
    forSale = await ref.read(forSaleDetailProvider(intent.forSaleId).future);
  } catch (_) {
    forSale = null;
  }
  if (!context.mounted) return;
  if (forSale == null) {
    AppSnackBar.showError(context, context.l10n.checkoutProductNotFound);
    return;
  }

  // SELLER TRUST GATE: fast, cached-data check only. Checkout screen (A3)
  // and backend Guard 6 remain the authoritative checks — that is exactly
  // why this gate lives here and not in the host.
  if (forSale.sellerTrustLifecycle != ContentLifecycle.active) {
    AppSnackBar.showError(context, context.l10n.checkoutSellerInactiveBody);
    return;
  }

  final productId = forSale.productId;
  if (productId == null || productId.isEmpty) {
    AppSnackBar.showError(context, context.l10n.checkoutProductIdUnavailable);
    return;
  }

  // FIRST TRANSACTION CTA PREFLIGHT: the backend decides whether this purchase
  // requires global KYC before any checkout/order flow is entered. The client
  // sends no price and computes no threshold. Network/infrastructure failures
  // are never treated as KYC: the normal flow continues and the order-creation
  // and completion gates remain authoritative.
  final preflightKey = 'for_sale:${intent.forSaleId}';
  if (!_forSalePreflightInFlight.add(preflightKey)) return;
  PurchasePreflightResult? decision;
  try {
    final preflight = await ref
        .read(orderRepositoryProvider)
        .purchasePreflight(
          PurchasePreflightParams(
            sourceType: 'for_sale',
            sourceId: intent.forSaleId,
            quantity: 1,
            negotiationId: intent.negotiationId,
          ),
        );
    if (preflight.isSuccess) decision = preflight.data;
  } catch (_) {
    // Advisory only: transport/infrastructure failures must never look like
    // KYC and must never block the normal checkout flow. Order creation and
    // completion remain the final authority.
  } finally {
    _forSalePreflightInFlight.remove(preflightKey);
  }
  if (!context.mounted) return;
  if (decision?.kycRequired == true) {
    // Stay on the detail surface; the KYC dialog is the only next step.
    await KycRequiredPresenter.presentRequired(
      context,
      action: KycRequiredAction.buy,
    );
    return;
  }

  final queryParams = <String, String>{
    'product_id': productId,
    'negotiation_id': ?intent.negotiationId,
    'shipping_quote_id': ?shippingQuoteId,
    'chat_id': ?chatId,
  };

  if (!context.mounted) return;
  context.push(
    Uri(
      path: '/checkout/${intent.forSaleId}',
      queryParameters: queryParams,
    ).toString(),
  );
}
