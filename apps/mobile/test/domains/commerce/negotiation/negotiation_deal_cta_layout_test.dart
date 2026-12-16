// CTA READABILITY CONTRACT — deal CTA in NegotiationProposalCard (2026-10-23).
//
// Reported defect: the "Beli dengan Harga Deal" label was cut off at the
// bottom once the negotiation reached DEAL.
//
// Proven cause: the CTA was wrapped in `SizedBox(height: 36)`, while the app
// theme gives every button 12px vertical padding (2×12 = 24) and the label's
// line box is `labelLarge` 14px × height 1.43 = 20px. 36 − 24 = 12px of
// content height for a 20px line → the paragraph was clamped to 12px and the
// glyph descenders were clipped.
//
// These tests run under AppTheme.lightTheme on purpose: Flutter's bare M3
// defaults use 8px vertical padding, which accidentally hides the defect.
// Proof: label render height must equal its intrinsic line-height, the label
// must be vertically centred in the button, and the button must be tall
// enough for padding + line at 320/360dp and at 1.3× text scale.

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/domain/entities/negotiation.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_notifier.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_providers.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_state.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/widgets/negotiation_proposal_card.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/attachment/entities/attachment.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

const _label = 'Beli dengan Harga Deal';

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

Negotiation _acceptedSession() {
  return Negotiation(
    id: 'session-1',
    chatId: 'room-1',
    forSaleId: 'for-sale-1',
    forSaleName: '',
    originalPrice: 300000,
    buyerId: 'buyer-1',
    buyerName: '',
    sellerId: 'seller-1',
    status: NegotiationStatus.accepted,
    currentOfferPrice: 250000,
    viewerCanAct: false,
    round: 2,
    agreedPrice: 225000,
    createdAt: DateTime.utc(2026, 9, 30),
    updatedAt: DateTime.utc(2026, 9, 30),
  );
}

Future<void> _pumpDealCard(
  WidgetTester tester, {
  required double viewportWidth,
  double textScale = 1.0,
}) async {
  tester.view.physicalSize = Size(viewportWidth, 900);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);

  final session = _acceptedSession();
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        currentUserIdProvider.overrideWithValue('buyer-1'),
        negotiationNotifierProvider.overrideWith(
          () => _StubNegotiationNotifier(
            NegotiationState(currentNegotiation: session),
          ),
        ),
      ],
      child: MediaQuery(
        data: MediaQueryData(
          size: Size(viewportWidth, 900),
          textScaler: TextScaler.linear(textScale),
        ),
        child: MaterialApp(
          theme: AppTheme.lightTheme,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(
            body: Align(
              alignment: Alignment.topLeft,
              // Mirror MessageBubble: maxWidth = 0.75 × viewport minus the
              // bubble's h8 content padding.
              child: ConstrainedBox(
                constraints: BoxConstraints(
                  maxWidth: viewportWidth * 0.75 - 16,
                ),
                child: const NegotiationProposalCard(
                  attachment: NegotiationProposalAttachment(
                    sessionId: 'session-1',
                    proposalSequence: 2,
                    price: 250000,
                  ),
                  isFromCurrentUser: false,
                ),
              ),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  for (final width in [320.0, 360.0, 400.0]) {
    testWidgets('deal CTA label is not clipped at ${width.toInt()}dp', (
      tester,
    ) async {
      await _pumpDealCard(tester, viewportWidth: width);

      final labelFinder = find.text(_label);
      final buttonFinder = find.byKey(const Key('negotiation_deal_buy'));
      expect(labelFinder, findsOneWidget);
      expect(buttonFinder, findsOneWidget);

      final textWidget = tester.widget<Text>(labelFinder);
      final media = MediaQuery.of(tester.element(labelFinder));
      final intrinsic = TextPainter(
        text: TextSpan(text: _label, style: textWidget.style),
        textDirection: TextDirection.ltr,
        textScaler: media.textScaler,
      )..layout();

      final labelRect = tester.getRect(labelFinder);
      final buttonRect = tester.getRect(buttonFinder);

      // 1) The paragraph occupies its full line box — the defect clamped it
      //    to 12px (height − 2×12px padding) instead of 20px.
      expect(
        labelRect.height,
        moreOrLessEquals(intrinsic.height, epsilon: 0.5),
        reason: 'label line box must not be vertically clamped',
      );

      // 2) Vertically centred in the button.
      expect(
        (labelRect.center.dy - buttonRect.center.dy).abs(),
        lessThanOrEqualTo(1.0),
        reason: 'label must be vertically centred',
      );

      // 3) Button has room for the label plus the theme's 12px vertical
      //    padding on both sides.
      expect(
        buttonRect.height,
        greaterThanOrEqualTo(labelRect.height + 24 - 0.5),
        reason: 'button height must cover vertical padding + the label line',
      );

      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('deal CTA grows instead of clipping at 1.3× text scale', (
    tester,
  ) async {
    await _pumpDealCard(tester, viewportWidth: 360, textScale: 1.3);

    final labelFinder = find.text(_label);
    final labelRect = tester.getRect(labelFinder);
    final buttonRect = tester.getRect(
      find.byKey(const Key('negotiation_deal_buy')),
    );

    final textWidget = tester.widget<Text>(labelFinder);
    final media = MediaQuery.of(tester.element(labelFinder));
    final intrinsic = TextPainter(
      text: TextSpan(text: _label, style: textWidget.style),
      textDirection: TextDirection.ltr,
      textScaler: media.textScaler,
    )..layout();

    expect(labelRect.height, moreOrLessEquals(intrinsic.height, epsilon: 0.5));
    expect((labelRect.center.dy - buttonRect.center.dy).abs(), lessThan(1.5));
    expect(buttonRect.height, greaterThan(labelRect.height + 24 - 0.5));
    expect(tester.takeException(), isNull);
  });
}
