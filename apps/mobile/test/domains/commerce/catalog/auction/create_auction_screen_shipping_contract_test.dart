import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// OPTIONAL-SHIPPING: locks the create-auction screen's shipping-option
/// contract — `shipping_setup_ids` is optional (owner canonical). The screen
/// reuses the selector to collect an optional selection, forwards it to the
/// create call, and never blocks submit on an empty selection. Delivery
/// without options is covered via a manual shipping quote.
///
/// Follows the same source-text contract convention as the sibling timing
/// contract test (no existing widget-pump harness exists for this screen to
/// extend).
void main() {
  test(
    'CreateAuctionScreen reuses SellerShippingSetupsSelector and forwards an optional selection',
    () {
      final source = File(
        'lib/domains/commerce/catalog/auction/presentation/screens/create_auction_screen.dart',
      ).readAsStringSync();

      // Reuses the existing reusable selector rather than a bespoke widget.
      expect(
        source,
        contains(
          "import 'package:hishumi/domains/commerce/transaction/shipping/presentation/widgets/seller_shipping_options_selector.dart';",
        ),
      );
      expect(source, contains('SellerShippingSetupsSelector('));
      expect(source, contains('_selectedShippingSetupIds'));

      // Empty selection must NOT block submit: no empty-selection guard and
      // no shipping term in the completeness gate.
      expect(source, isNot(contains('_selectedShippingSetupIds.isEmpty')));
      expect(source, isNot(contains('_selectedShippingSetupIds.isNotEmpty')));

      // Selected IDs actually reach the notifier call — as an immutable
      // snapshot, so media/shipping edits mid-submission cannot change it.
      expect(
        source,
        contains(
          'shippingSetupIds: List<String>.of(_selectedShippingSetupIds)',
        ),
      );
    },
  );

  test(
    'CreateAuctionScreen has no edit-mode surface (PASS_21C: removed dead auctionToEdit branch)',
    () {
      final source = File(
        'lib/domains/commerce/catalog/auction/presentation/screens/create_auction_screen.dart',
      ).readAsStringSync();

      // auctionToEdit/_isEditMode were dead end-to-end (no route ever passed
      // an auction to edit, and no repository method had any other caller
      // either) and were removed outright rather than kept as an unreachable
      // fail-closed stub. Regression guard against silently reintroducing a
      // half-wired edit surface. (The class-level history comment above is
      // allowed to mention the removed name in prose.)
      expect(source, isNot(contains('final Auction? auctionToEdit')));
      expect(source, isNot(contains('widget.auctionToEdit')));
      expect(source, isNot(contains('bool get _isEditMode')));
    },
  );
}
