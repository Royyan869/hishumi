// LAYOUT CONTRACT — NegotiationProposalCard (layout rebuild 2026-10-17).
//
// Proves the two production defects are fixed:
//  A) status chip no longer competes with the header title on one Row
//     (title stays single-line readable; chip lives on its own line);
//  B) the action pair + seller reject never soft-wrap into a vertical
//     label stack under bubble-chat widths (320 / 360 / 400 / 800).
//
// Business CTA visibility is re-asserted so a layout-only change cannot
// silently alter who sees Terima / Counter / Tolak.

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/domain/entities/negotiation.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_notifier.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_providers.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_state.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/widgets/negotiation_proposal_card.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/attachment/entities/attachment.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

class _StubNegotiationNotifier extends NegotiationNotifier {
  _StubNegotiationNotifier(this.initial, this.session);
  final NegotiationState initial;
  final Negotiation session;
  int acceptCalls = 0;

  @override
  NegotiationState build() => initial;

  @override
  Future<Result<Negotiation>> acceptOffer({
    required String chatRoomId,
    required String sessionId,
  }) async {
    acceptCalls++;
    final accepted = session.copyWith(status: NegotiationStatus.accepted);
    state = state.copyWith(currentNegotiation: accepted);
    return Result.success(accepted);
  }
}

Negotiation _session({
  required int round,
  required bool viewerCanAct,
  NegotiationStatus status = NegotiationStatus.active,
  double? agreedPrice,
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
    viewerCanAct: viewerCanAct,
    round: round,
    agreedPrice: agreedPrice,
    createdAt: DateTime.utc(2026, 9, 30),
    updatedAt: DateTime.utc(2026, 9, 30),
  );
}

NegotiationProposalAttachment _proposal(int sequence, {String? note}) {
  return NegotiationProposalAttachment(
    sessionId: 'session-1',
    proposalSequence: sequence,
    price: 250000,
    note: note,
  );
}

void _setViewport(WidgetTester tester, double width, double height) {
  tester.view.physicalSize = Size(width, height);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);
}

Future<void> _pumpCard(
  WidgetTester tester, {
  required String viewerId,
  required Negotiation session,
  required int sequence,
  required bool isFromCurrentUser,
  VoidCallback? onDealBuy,
  double viewportWidth = 360,
  double viewportHeight = 800,
  double textScale = 1.0,
  String? note,
}) async {
  _setViewport(tester, viewportWidth, viewportHeight);
  final stub = _StubNegotiationNotifier(
    NegotiationState(currentNegotiation: session),
    session,
  );
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        currentUserIdProvider.overrideWithValue(viewerId),
        negotiationNotifierProvider.overrideWith(() => stub),
      ],
      child: MediaQuery(
        data: MediaQueryData(
          size: Size(viewportWidth, viewportHeight),
          textScaler: TextScaler.linear(textScale),
        ),
        child: MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(
            body: Align(
              alignment: Alignment.topLeft,
              // Mirror MessageBubble: maxWidth ≈ 0.75×viewport minus padding,
              // so the card is exercised under real chat-bubble constraints.
              child: ConstrainedBox(
                constraints: BoxConstraints(
                  maxWidth: viewportWidth * 0.75 - 32,
                ),
                child: NegotiationProposalCard(
                  attachment: _proposal(sequence, note: note),
                  isFromCurrentUser: isFromCurrentUser,
                  onDealBuy: onDealBuy,
                ),
              ),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

/// Height of a rendered Text with the given exact label.
double _textHeight(WidgetTester tester, String label) {
  return tester.getSize(find.text(label)).height;
}

/// True when [label] occupies more than one text line at the current scale
/// (Material labelLarge / titleCompact line boxes are ≲ 28px at scale 1).
bool _isMultiLine(WidgetTester tester, String label, {double threshold = 28}) {
  return _textHeight(tester, label) > threshold;
}

void main() {
  testWidgets(
    'buyer primary pair only: Terima + Counter, no Tolak, single-line labels',
    (tester) async {
      await _pumpCard(
        tester,
        viewerId: 'buyer-1',
        session: _session(round: 2, viewerCanAct: true),
        sequence: 2,
        isFromCurrentUser: false,
      );

      expect(
        find.byKey(const Key('negotiation_action_accept')),
        findsOneWidget,
      );
      expect(
        find.byKey(const Key('negotiation_action_counter')),
        findsOneWidget,
      );
      expect(find.byKey(const Key('negotiation_action_reject')), findsNothing);
      expect(_isMultiLine(tester, 'Terima'), isFalse);
      expect(_isMultiLine(tester, 'Counter'), isFalse);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'seller three actions use primary pair + full-width Tolak; labels stay single-line at 320px',
    (tester) async {
      await _pumpCard(
        tester,
        viewerId: 'seller-1',
        session: _session(round: 3, viewerCanAct: true),
        sequence: 3,
        isFromCurrentUser: false,
        viewportWidth: 320,
      );

      expect(
        find.byKey(const Key('negotiation_action_accept')),
        findsOneWidget,
      );
      expect(
        find.byKey(const Key('negotiation_action_counter')),
        findsOneWidget,
      );
      expect(
        find.byKey(const Key('negotiation_action_reject')),
        findsOneWidget,
      );

      for (final label in ['Terima', 'Counter', 'Tolak']) {
        expect(
          _isMultiLine(tester, label),
          isFalse,
          reason: '"$label" must not soft-wrap into a vertical stack',
        );
      }

      // Primary pair shares a row (same height); reject sits on its own row
      // below (y strictly greater than the pair).
      final acceptBox = tester.getRect(
        find.byKey(const Key('negotiation_action_accept')),
      );
      final counterBox = tester.getRect(
        find.byKey(const Key('negotiation_action_counter')),
      );
      final rejectBox = tester.getRect(
        find.byKey(const Key('negotiation_action_reject')),
      );
      expect(acceptBox.top, moreOrLessEquals(counterBox.top, epsilon: 0.5));
      expect(
        acceptBox.height,
        moreOrLessEquals(counterBox.height, epsilon: 0.5),
      );
      expect(rejectBox.top, greaterThanOrEqualTo(acceptBox.bottom));

      // Comfortable touch height for each action.
      for (final box in [acceptBox, counterBox, rejectBox]) {
        expect(box.height, greaterThanOrEqualTo(40));
        expect(box.height, lessThan(72));
      }

      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'terminal expired: long chip on its own line, title single-line readable at 320px',
    (tester) async {
      await _pumpCard(
        tester,
        viewerId: 'buyer-1',
        session: _session(
          round: 2,
          viewerCanAct: false,
          status: NegotiationStatus.expired,
        ),
        sequence: 2,
        isFromCurrentUser: false,
        viewportWidth: 320,
      );

      final title = find.byKey(const Key('negotiation_header_title'));
      final chip = find.byKey(const Key('negotiation_status_chip'));
      expect(title, findsOneWidget);
      expect(chip, findsOneWidget);
      expect(find.text('Penawaran Kedaluwarsa'), findsOneWidget);

      // Title never multi-line (was the vertical character stack defect).
      expect(
        _isMultiLine(tester, 'Penawaran Balasan • Ronde 2', threshold: 28),
        isFalse,
      );
      expect(
        _isMultiLine(tester, 'Penawaran Kedaluwarsa', threshold: 28),
        isFalse,
      );

      // Chip sits BELOW the title — separate lines, not sharing a Row strip.
      final titleRect = tester.getRect(title);
      final chipRect = tester.getRect(chip);
      expect(chipRect.top, greaterThanOrEqualTo(titleRect.bottom));

      // No action row on a terminal session.
      expect(find.byKey(const Key('negotiation_action_accept')), findsNothing);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'terminal cancelled: "Penawaran Ditolak" chip readable, no actions',
    (tester) async {
      await _pumpCard(
        tester,
        viewerId: 'seller-1',
        session: _session(
          round: 1,
          viewerCanAct: false,
          status: NegotiationStatus.cancelled,
        ),
        sequence: 1,
        isFromCurrentUser: false,
        viewportWidth: 360,
      );

      expect(find.text('Penawaran Ditolak'), findsOneWidget);
      expect(_isMultiLine(tester, 'Penawaran Ditolak'), isFalse);
      expect(find.byKey(const Key('negotiation_action_accept')), findsNothing);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'accepted deal: "Disetujui" chip on its own line; buyer Beli CTA present',
    (tester) async {
      await _pumpCard(
        tester,
        viewerId: 'buyer-1',
        session: _session(
          round: 2,
          viewerCanAct: false,
          status: NegotiationStatus.accepted,
          agreedPrice: 250000,
        ),
        sequence: 2,
        isFromCurrentUser: false,
        viewportWidth: 360,
      );

      expect(find.text('Disetujui'), findsOneWidget);
      expect(find.byKey(const Key('negotiation_deal_buy')), findsOneWidget);
      expect(_isMultiLine(tester, 'Disetujui'), isFalse);
      expect(
        _isMultiLine(tester, 'Beli dengan Harga Deal', threshold: 40),
        isFalse,
      );

      final titleRect = tester.getRect(
        find.byKey(const Key('negotiation_header_title')),
      );
      final chipRect = tester.getRect(
        find.byKey(const Key('negotiation_status_chip')),
      );
      expect(chipRect.top, greaterThanOrEqualTo(titleRect.bottom));
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'long counter title stays single-line at 320px (ellipsis, not vertical stack)',
    (tester) async {
      await _pumpCard(
        tester,
        viewerId: 'buyer-1',
        session: _session(round: 12, viewerCanAct: true),
        sequence: 12,
        isFromCurrentUser: false,
        viewportWidth: 320,
      );

      final titleText = tester.widget<Text>(
        find.byKey(const Key('negotiation_header_title')),
      );
      expect(titleText.data, 'Penawaran Balasan • Ronde 12');
      expect(titleText.maxLines, 1);
      expect(_isMultiLine(tester, 'Penawaran Balasan • Ronde 12'), isFalse);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('long note does not break header or action labels at 320px', (
    tester,
  ) async {
    await _pumpCard(
      tester,
      viewerId: 'seller-1',
      session: _session(round: 2, viewerCanAct: true),
      sequence: 2,
      isFromCurrentUser: false,
      viewportWidth: 320,
      note:
          'Barang masih sealed, nego serius only, CODJakarta Selatan only please.',
    );

    expect(find.textContaining('Barang masih sealed'), findsOneWidget);
    expect(_isMultiLine(tester, 'Terima'), isFalse);
    expect(_isMultiLine(tester, 'Counter'), isFalse);
    expect(_isMultiLine(tester, 'Tolak'), isFalse);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
    'text scale 1.5 at 360px: seller labels stay single-line, no overflow',
    (tester) async {
      await _pumpCard(
        tester,
        viewerId: 'seller-1',
        session: _session(round: 2, viewerCanAct: true),
        sequence: 2,
        isFromCurrentUser: false,
        viewportWidth: 360,
        textScale: 1.5,
      );

      // At 1.5× the line box grows; still must not stack characters.
      final terimaHeight = _textHeight(tester, 'Terima');
      final counterHeight = _textHeight(tester, 'Counter');
      final tolakHeight = _textHeight(tester, 'Tolak');
      // Single line at 1.5× ≈ 30px; two lines would be ≈ 60px+.
      expect(terimaHeight, lessThan(50));
      expect(counterHeight, lessThan(50));
      expect(tolakHeight, lessThan(50));
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'normal wide viewport 800px: same structure, still single-line labels',
    (tester) async {
      await _pumpCard(
        tester,
        viewerId: 'seller-1',
        session: _session(round: 2, viewerCanAct: true),
        sequence: 2,
        isFromCurrentUser: false,
        viewportWidth: 800,
      );

      for (final label in ['Terima', 'Counter', 'Tolak']) {
        expect(_isMultiLine(tester, label), isFalse);
      }
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'buyer Terima still commits accept + onDealBuy (business contract intact)',
    (tester) async {
      var dealBuyCalls = 0;
      final stub = _StubNegotiationNotifier(
        NegotiationState(
          currentNegotiation: _session(round: 2, viewerCanAct: true),
        ),
        _session(round: 2, viewerCanAct: true),
      );
      _setViewport(tester, 360, 800);
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            currentUserIdProvider.overrideWithValue('buyer-1'),
            negotiationNotifierProvider.overrideWith(() => stub),
          ],
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: Scaffold(
              body: NegotiationProposalCard(
                attachment: _proposal(2),
                isFromCurrentUser: false,
                onDealBuy: () => dealBuyCalls++,
              ),
            ),
          ),
        ),
      );
      await tester.pump();

      await tester.tap(find.byKey(const Key('negotiation_action_accept')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));
      expect(stub.acceptCalls, 1);
      expect(dealBuyCalls, 1);
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
    },
  );
}
