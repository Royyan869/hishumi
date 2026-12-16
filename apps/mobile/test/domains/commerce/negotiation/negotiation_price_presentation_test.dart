// PRICE PRESENTATION CONTRACT — NegotiationProposalCard (2026-10-23).
//
// Defect: the For Sale/original price was appended to the availability strip
// as micro copy (`Tersedia · Harga listing: Rp …`) and ellipsized at real
// chat-bubble widths, so users saw only the offer nominal.
//
// Canonical sources under proof:
//  - For Sale price → catalog authority (forSaleDetailProvider → ForSale.price,
//    wire `price` from `for_sales.price_per_unit`);
//  - offer price   → the proposal attachment's `price` (this message's offer);
//  - deal price    → the accepted session's `agreedPrice`.
// These three are distinct authorities and must stay visually and
// semantically separate — the card never derives one from another.

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/domain/entities/negotiation.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_notifier.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_providers.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_state.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/widgets/negotiation_proposal_card.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/attachment/entities/attachment.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

class _StubNegotiationNotifier extends NegotiationNotifier {
  _StubNegotiationNotifier(this.initial);

  final NegotiationState initial;

  @override
  NegotiationState build() => initial;

  @override
  Future<Result<Negotiation>> acceptOffer({
    required String chatRoomId,
    required String sessionId,
  }) async {
    return Result.error('not used');
  }
}

ForSale _forSale({double price = 300000}) {
  return ForSale(
    forSaleId: 'for-sale-1',
    title: 'Kucing Persia',
    description: 'Produk For Sale',
    price: price,
    stock: 1,
    inventoryModel: ForSaleInventoryModel.inventory,
    sellerId: 'seller-1',
    status: ForSaleStatus.active,
    createdAt: DateTime.utc(2026, 9, 1),
    updatedAt: DateTime.utc(2026, 9, 1),
  );
}

Negotiation _session({
  NegotiationStatus status = NegotiationStatus.active,
  double? agreedPrice,
  int round = 2,
}) {
  return Negotiation(
    id: 'session-1',
    chatId: 'room-1',
    forSaleId: 'for-sale-1',
    forSaleName: '',
    originalPrice: 300000,
    buyerId: 'buyer-1',
    buyerName: '',
    sellerId: 'seller-1',
    status: status,
    currentOfferPrice: 250000,
    viewerCanAct: true,
    round: round,
    agreedPrice: agreedPrice,
    createdAt: DateTime.utc(2026, 9, 30),
    updatedAt: DateTime.utc(2026, 9, 30),
  );
}

NegotiationProposalAttachment _proposal({
  int sequence = 2,
  int price = 250000,
  String? resourceId = 'for-sale-1',
}) {
  return NegotiationProposalAttachment(
    sessionId: 'session-1',
    proposalSequence: sequence,
    price: price,
    resourceType: resourceId == null ? null : 'forSale',
    resourceId: resourceId,
  );
}

Future<void> _pumpCard(
  WidgetTester tester, {
  required Negotiation session,
  required NegotiationProposalAttachment attachment,
  ForSale? forSale,
  double viewportWidth = 320,
}) async {
  tester.view.physicalSize = Size(viewportWidth, 900);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);

  final stub = _StubNegotiationNotifier(
    NegotiationState(currentNegotiation: session),
  );

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        currentUserIdProvider.overrideWithValue('buyer-1'),
        negotiationNotifierProvider.overrideWith(() => stub),
        forSaleDetailProvider.overrideWith((ref, forSaleId) async => forSale),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: Align(
            alignment: Alignment.topLeft,
            // Mirror MessageBubble: maxWidth ≈ 0.75×viewport minus padding.
            child: ConstrainedBox(
              constraints: BoxConstraints(maxWidth: viewportWidth * 0.75 - 32),
              child: NegotiationProposalCard(
                attachment: attachment,
                isFromCurrentUser: false,
              ),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

/// True when the rendered text occupies more than one line (i.e. it wrapped
/// or was forced into a clipped box instead of showing the whole nominal).
bool _wrapped(WidgetTester tester, Finder finder) {
  return tester.getSize(finder).height > 32;
}

void main() {
  testWidgets(
    'active proposal shows coexisting FOR SALE and OFFER nominals, both fully rendered at 320px',
    (tester) async {
      await _pumpCard(
        tester,
        session: _session(),
        attachment: _proposal(),
        forSale: _forSale(price: 300000),
      );

      // Separate semantic labels — the reference nominal is never absorbed
      // into the offer line.
      expect(find.text('Harga For Sale'), findsOneWidget);
      expect(find.text('Harga Penawaran'), findsOneWidget);

      // Both amounts present, from their own authorities.
      expect(find.text('Rp 300.000'), findsOneWidget);
      expect(find.text('Rp 250.000'), findsOneWidget);

      // Neither nominal is clipped: each renders on one line.
      expect(_wrapped(tester, find.text('Rp 300.000')), isFalse);
      expect(_wrapped(tester, find.text('Rp 250.000')), isFalse);

      // For Sale sits above the offer (product reference → proposal).
      final forSaleTop = tester.getRect(
        find.byKey(const Key('negotiation_for_sale_price')),
      );
      final offerTop = tester.getRect(
        find.byKey(const Key('negotiation_offer_price')),
      );
      expect(offerTop.top, greaterThan(forSaleTop.bottom));

      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'accepted deal keeps FOR SALE, OFFER and DEAL as three distinct nominals',
    (tester) async {
      await _pumpCard(
        tester,
        session: _session(
          status: NegotiationStatus.accepted,
          agreedPrice: 225000,
        ),
        attachment: _proposal(price: 250000),
        forSale: _forSale(price: 300000),
      );

      expect(find.text('Rp 300.000'), findsOneWidget); // For Sale
      expect(find.text('Rp 250.000'), findsOneWidget); // this round's offer
      expect(find.textContaining('Rp 225.000'), findsOneWidget); // deal

      // The deal block must not reuse the For Sale or the offer nominal.
      expect(find.textContaining('Rp 225.000'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'no resourceId (legacy payload): no For Sale line is fabricated, offer stays labeled',
    (tester) async {
      await _pumpCard(
        tester,
        session: _session(),
        attachment: _proposal(resourceId: null),
        forSale: _forSale(price: 300000),
      );

      expect(find.text('Harga For Sale'), findsNothing);
      expect(find.text('Rp 300.000'), findsNothing);
      expect(find.text('Harga Penawaran'), findsOneWidget);
      expect(find.text('Rp 250.000'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'For Sale lookup returns null (dead For Sale): no For Sale nominal is invented',
    (tester) async {
      await _pumpCard(
        tester,
        session: _session(),
        attachment: _proposal(),
        forSale: null,
      );

      expect(find.text('Harga For Sale'), findsNothing);
      expect(find.text('Harga Penawaran'), findsOneWidget);
      expect(find.text('Rp 250.000'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'counter CTA opens the shared sheet with the canonical For Sale price',
    (tester) async {
      await _pumpCard(
        tester,
        session: _session(),
        attachment: _proposal(),
        forSale: _forSale(price: 300000),
      );

      await tester.tap(find.text('Counter'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));

      final price = tester.widget<Text>(
        find.byKey(const Key('negotiation_sheet_for_sale_price')),
      );
      expect(price.data, 'Rp 300.000');
      expect(find.text('Harga For Sale saat ini'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'counter CTA without a resolved For Sale does not open a price-less form',
    (tester) async {
      await _pumpCard(
        tester,
        session: _session(),
        attachment: _proposal(),
        forSale: null,
      );

      await tester.tap(find.text('Counter'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      expect(
        find.byKey(const Key('negotiation_sheet_for_sale_price')),
        findsNothing,
      );
      expect(find.text('Harga For Sale belum tersedia'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );
}
