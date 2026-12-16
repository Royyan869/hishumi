import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/widgets/seller_product_shipping_editor.dart';
import 'package:hishumi/shared/widgets/page_error_state.dart';

/// Shipping-only edit surface for one For Sale product.
///
/// Content, price, stock, and lifecycle remain immutable here. The seller can
/// only replace the product-level shipping selection, using the canonical
/// product shipping endpoint and the shared seller selector.
class SellerForSaleShippingScreen extends ConsumerWidget {
  final String forSaleId;

  const SellerForSaleShippingScreen({super.key, required this.forSaleId});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = context.l10n;
    final authState = ref.watch(authControllerProvider);
    final currentUserId = switch (authState) {
      AuthStateAuthenticated(:final user) => user.id,
      _ => null,
    };
    final forSaleAsync = ref.watch(forSaleDetailProvider(forSaleId));

    return Scaffold(
      appBar: AppBar(title: Text(l10n.shippingSettingsTitle)),
      body: SafeArea(
        child: forSaleAsync.when(
          loading: () => const Center(child: CircularProgressIndicator()),
          error: (_, _) => PageErrorState(
            onRetry: () => ref.invalidate(forSaleDetailProvider(forSaleId)),
          ),
          data: (forSale) {
            if (forSale == null ||
                currentUserId == null ||
                forSale.sellerId != currentUserId) {
              return Center(
                child: Padding(
                  padding: const EdgeInsets.all(AppMetrics.p24),
                  child: Text(l10n.forSaleShippingNotFound),
                ),
              );
            }
            final productId = forSale.productId;
            if (productId == null || productId.isEmpty) {
              return Center(
                child: Padding(
                  padding: const EdgeInsets.all(AppMetrics.p24),
                  child: Text(l10n.forSaleShippingProductUnavailable),
                ),
              );
            }
            return ListView(
              padding: const EdgeInsets.all(AppMetrics.p16),
              children: [
                Text(
                  forSale.title,
                  style: context.typeRoles.titleSection.copyWith(
                    fontWeight: FontWeight.bold,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  l10n.forSaleShippingOnlyNote,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 20),
                SellerProductShippingEditor(
                  productId: productId,
                  title: l10n.forSaleShippingOptionsTitle,
                  onSaved: () async {
                    ref.invalidate(forSaleDetailProvider(forSaleId));
                  },
                ),
              ],
            );
          },
        ),
      ),
    );
  }
}
