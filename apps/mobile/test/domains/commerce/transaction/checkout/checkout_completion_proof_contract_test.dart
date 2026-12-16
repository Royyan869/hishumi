// Checkout completion — shipping availability distinction.
//
// The previous HANDOFF finding (DeliveryOption dropped product_configured) is
// resolved: the repository now returns DeliveryAvailability with
// productConfigured, and the checkout picker renders distinct copy for
// "not configured" vs "outside coverage". Behavioral proof lives in
// checkout_shipping_empty_state_cta_test.dart; this source contract keeps the
// distinction from regressing.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

void main() {
  test('shipping coverage keeps unconfigured and out-of-coverage separate', () {
    final shippingSource = File(
      'lib/domains/commerce/transaction/checkout/presentation/widgets/checkout_shipping_section.dart',
    ).readAsStringSync();

    expect(shippingSource, contains('productConfigured'));
    expect(shippingSource, contains('context.l10n.checkoutSellerNoShipping'));
    expect(
      shippingSource,
      contains('context.l10n.checkoutAddressOutOfCoverage'),
    );
  });
}
