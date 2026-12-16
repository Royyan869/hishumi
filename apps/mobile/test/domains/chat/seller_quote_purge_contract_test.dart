// Seller-quote purge contract — Owner decision 2026-09-26.
//
// The chat seller-quote feature (special price offer from seller to buyer,
// Pass 1D-F1 era) was deleted TO ROOT — not just the UI:
//   - composer props (onSendQuote / onStartNegotiation / onBuyNow),
//   - chat_seller_quote_cta_test.dart,
//   - checkout's QUOTE_UNAVAILABLE / 'seller quote' runtime branch,
//   - CheckoutHonestyMessages.quoteUnavailable*,
//   - every doc/comment reference in chat + checkout.
//
// What shares the name but is NOT this feature and MUST stay alive:
//   - shipping quote (ongkir) — a separate, required feature owned by the
//     Shipping Commerce domain. Its symbols include
//     `CheckoutReadiness.shippingQuoteUnavailable` and the wire code
//     `SHIPPING_QUOTE_UNAVAILABLE`; neither is a seller-quote resurrection.
//   - auction settlement seller quote in the backend (SellerQuoteProvided),
//     which is the auction's "seller provided a private SHIPPING quote" flag.
//   - negotiation (nominal form via the commerce-owned NegotiationOfferSheet
//     — nego authority, Owner O4).
//
// These negative contracts make resurrection fail CI: any future agent that
// reintroduces seller-quote symbols in chat or checkout breaks this test.
// (CTA nego / "Beli Sekarang" contracts are intentionally NOT part of this
// file — they await the Owner's separate card-CTA decision.)

import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// Seller-quote symbols that must never reappear in chat or checkout code.
/// Comments are included on purpose: doc rot is how dead features come back.
///
/// The two `unavailable` tokens are LEFT-ANCHORED so they cannot match a
/// longer, differently-owned identifier:
///   - `(?<![A-Za-z0-9_])quoteUnavailable` still catches a standalone
///     `quoteUnavailable` and the deleted constants
///     `CheckoutHonestyMessages.quoteUnavailableTitle/Message`, but NOT
///     `shippingQuoteUnavailable` (preceded by `g`).
///   - `(?<![A-Za-z0-9_])QUOTE_UNAVAILABLE` still catches the deleted error
///     code literal, but NOT `SHIPPING_QUOTE_UNAVAILABLE` (preceded by `_`).
/// Do not add a trailing word boundary: the deleted seller-quote constants
/// continued with `Title`/`Message`.
final RegExp _forbidden = RegExp(
  r'onSendQuote|onStartNegotiation|onBuyNow|seller[\s_]?quote'
  r'|(?<![A-Za-z0-9_])quoteUnavailable'
  r'|(?<![A-Za-z0-9_])QUOTE_UNAVAILABLE',
  caseSensitive: false,
);

/// Whether a single line still carries a Seller Quote symbol.
///
/// Exposed as a predicate (rather than being inlined into [_violations]) so the
/// negative contract can prove both directions: seller-quote symbols are
/// caught, while shipping-quote spellings are spared.
bool _isSellerQuoteLine(String line) => _forbidden.hasMatch(line);

List<File> _dartFiles(String dir) {
  final root = Directory(dir);
  if (!root.existsSync()) {
    // Thrown instead of expect(): this helper also runs in main() body,
    // outside any test zone.
    throw StateError('seller-quote scan scope missing: $dir');
  }
  return root
      .listSync(recursive: true)
      .whereType<File>()
      .where((f) => f.path.endsWith('.dart'))
      .toList();
}

List<String> _violations(List<File> files) {
  final hits = <String>[];
  for (final file in files) {
    final lines = file.readAsStringSync().split('\n');
    for (var i = 0; i < lines.length; i++) {
      if (_isSellerQuoteLine(lines[i])) {
        hits.add('${file.path}:${i + 1}: ${lines[i].trim()}');
      }
    }
  }
  return hits;
}

void main() {
  final chatLibFiles = _dartFiles('lib/domains/chat');
  final checkoutLibFiles = _dartFiles(
    'lib/domains/commerce/transaction/checkout',
  );

  group('Seller quote purged to root (Owner 2026-09-26)', () {
    test('scan scope is real (positive proof the scan covers code)', () {
      expect(chatLibFiles, isNotEmpty);
      expect(checkoutLibFiles, isNotEmpty);
      // The composer must be inside the scanned scope.
      expect(
        chatLibFiles.any((f) => f.path.endsWith('chat_input_area.dart')),
        isTrue,
      );
    });

    test('chat domain contains zero seller-quote symbols', () {
      expect(
        _violations(chatLibFiles),
        isEmpty,
        reason:
            'Seller quote is deleted to root — do not reintroduce composer '
            'quote/buy/nego CTA props or seller-quote code in the chat domain.',
      );
    });

    test('checkout contains zero seller-quote symbols', () {
      expect(
        _violations(checkoutLibFiles),
        isEmpty,
        reason:
            "Checkout's seller-quote branch was dead (backend never emits "
            'QUOTE_UNAVAILABLE / "seller quote") and was purged — do not '
            'reintroduce it.',
      );
    });

    test(
      'negative contract catches seller quote but spares shipping quote',
      () {
        // Seller-quote spellings from the deleted feature are still forbidden.
        expect(
          _isSellerQuoteLine('CheckoutHonestyMessages.quoteUnavailableTitle'),
          isTrue,
        );
        expect(
          _isSellerQuoteLine('CheckoutHonestyMessages.quoteUnavailableMessage'),
          isTrue,
        );
        expect(_isSellerQuoteLine("code: 'QUOTE_UNAVAILABLE',"), isTrue);
        expect(_isSellerQuoteLine('onSendQuote: _sendQuote,'), isTrue);
        expect(
          _isSellerQuoteLine('onStartNegotiation: _startNegotiation,'),
          isTrue,
        );
        expect(_isSellerQuoteLine('seller_quote'), isTrue);
        expect(_isSellerQuoteLine('seller quote'), isTrue);

        // Shipping-quote spellings belong to the required ongkir feature and
        // must never be reported as seller-quote resurrection.
        expect(_isSellerQuoteLine('  shippingQuoteUnavailable,'), isFalse);
        expect(
          _isSellerQuoteLine(
            '      case CheckoutReadiness.shippingQuoteUnavailable:',
          ),
          isFalse,
        );
        expect(_isSellerQuoteLine('SHIPPING_QUOTE_UNAVAILABLE'), isFalse);
        expect(_isSellerQuoteLine("'SHIPPING_QUOTE_UNAVAILABLE'"), isFalse);
        expect(
          _isSellerQuoteLine('CheckoutReadiness.shippingQuoteAddressMismatch,'),
          isFalse,
        );
      },
    );
  });

  group('Neighbors that share the name but stay alive', () {
    test('commerce NegotiationOfferSheet owns the nego form — nego is '
        'NOT seller quote', () {
      final screen = File(
        'lib/domains/chat/chat/presentation/screens/chat_detail_screen.dart',
      ).readAsStringSync();
      // The homegrown dialog is gone; the canonical commerce sheet is what
      // chat forwards the nego intent to.
      expect(screen, contains('NegotiationOfferSheet.show'));
      expect(screen, isNot(contains('Kirim Tawaran')));
    });

    test('shipping quote (ongkir) is owned by the Shipping domain — chat only '
        'forwards an explicit seller intent (Owner decision)', () {
      // Negative proof: the chat-side write path was a competing authority and
      // is killed end-to-end. Chat never calls the create endpoint itself.
      final chatRepo = File(
        'lib/domains/chat/chat/data/repositories/chat_repository_impl.dart',
      ).readAsStringSync();
      expect(chatRepo, isNot(contains('createShippingQuote')));

      // The obsolete generic product-card "Kirim Ongkir" entry stays purged:
      // the generic product reference card is display/navigation only.
      final card = File(
        'lib/domains/chat/chat/presentation/widgets/'
        'chat_resource_projection_card.dart',
      ).readAsStringSync();
      expect(card, isNot(contains('Kirim Ongkir')));
      expect(card, isNot(contains('onQuoteShipping')));

      // Positive proof: the Commerce (Shipping) domain owns the form + wire,
      // invoked through the canonical seller intent.
      final intent = File(
        'lib/domains/commerce/transaction/shipping/presentation/'
        'shipping_quote_intent.dart',
      ).readAsStringSync();
      expect(intent, contains('openSellerShippingQuoteSheet'));
      expect(intent, contains('buildShippingQuoteRequest'));

      // Static guardrail: chat exposes the seller-only explicit intent (never
      // the generic product card). The gate is the canonical Commerce
      // ownership projection (`viewerCanOfferShippingQuote`), NOT the generic
      // attach-product permission (`canAccessSellerFeatures`) that gates the
      // composer's "Lampirkan Produk" action.
      final screen = File(
        'lib/domains/chat/chat/presentation/screens/chat_detail_screen.dart',
      ).readAsStringSync();
      expect(screen, contains('Penawaran Ongkir'));
      expect(screen, contains('openSellerShippingQuoteSheet'));
      expect(screen, contains('viewerCanOfferShippingQuote'));
      expect(screen, contains('canOfferShippingQuote'));
      // Ownership capability must never be the Shipping Quote offer gate.
      expect(
        screen,
        isNot(contains('return projection.viewerCapabilities.canManage;')),
      );
      expect(
        screen,
        contains('if (!viewerCanOfferShippingQuote(message)) return;'),
      );
    });
  });
}
