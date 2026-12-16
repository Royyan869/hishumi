import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/transaction/order/order.dart'
    as order_domain;
import 'package:hishumi/domains/commerce/transaction/order/presentation/screens/order_detail/order_action_handler.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

/// Widget test host with the canonical localization wiring (I18N-07): any
/// label resolution goes through AppLocalizations, so every pump must provide
/// delegates. Explicit locale keeps label assertions deterministic.
Widget _localizedApp({
  required Widget home,
  Locale locale = const Locale('en'),
}) {
  return MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: locale,
    home: home,
  );
}

order_domain.Order _order() {
  return order_domain.Order(
    id: 'order-1',
    buyerId: 'buyer-1',
    sellerId: 'seller-1',
    items: const [],
    status: order_domain.OrderStatus.pending,
    paymentMethodCode: 'bank_transfer',
    paymentStatus: order_domain.PaymentStatus.pending,
    shippingInfo: const order_domain.ShippingInfo(
      recipientName: 'Buyer',
      phone: '08123456789',
      address: 'Some address',
      method: order_domain.ShippingMethod.bus,
      shippingCost: 10000,
    ),
    pricing: const order_domain.OrderPricing(
      subtotal: 100000,
      shippingCost: 10000,
      commissionAmount: 0,
      buyerFundedBaseAmount: 110000,
      totalPayableAmount: 110000,
    ),
    createdAt: DateTime.utc(2026, 7, 1),
    source: order_domain.OrderSource.forSale,
  );
}

order_domain.Action _payAction() {
  return const order_domain.Action(
    type: 'pay',
    labelKey: 'action.pay_now',
    enabled: true,
    endpoint: '/api/v1/payments',
    method: 'POST',
    requiresIdempotency: true,
    financial: true,
  );
}

/// Canonical seller action after buyer payment: paid → shipped.
order_domain.Action _markShippedAction() {
  return const order_domain.Action(
    type: 'mark_shipped',
    labelKey: 'action.mark_shipped',
    enabled: true,
    endpoint: '/api/v1/orders/order-1/ship',
    method: 'POST',
    requiresIdempotency: true,
    financial: false,
  );
}

/// Stale/retired backend action: proves the client no longer gives this
/// action any shipping-reference mutation destination.
order_domain.Action _retiredUpdateTrackingAction() {
  return const order_domain.Action(
    type: 'update_tracking',
    labelKey: 'action.update_tracking',
    enabled: true,
    endpoint: '/api/v1/orders/order-1/tracking',
    method: 'PATCH',
    requiresIdempotency: true,
    financial: false,
  );
}

order_domain.Action _blockedAction() {
  return const order_domain.Action(
    type: 'example',
    labelKey: 'action.example',
    enabled: false,
    blocked: order_domain.ActionBlockedReason(
      action: 'example',
      messageKey: 'action.example.blocked',
      reason: 'Tidak tersedia saat ini',
      code: 'BLOCKED',
    ),
    endpoint: '/api/v1/orders/order-1/example',
    method: 'POST',
    requiresIdempotency: false,
    financial: false,
  );
}

order_domain.Action _unknownAction() {
  return const order_domain.Action(
    type: 'mystery',
    labelKey: 'action.mystery',
    enabled: true,
    endpoint: '/api/v1/orders/order-1/mystery',
    method: 'POST',
    requiresIdempotency: false,
    financial: false,
  );
}

order_domain.Action _completeAction() {
  return const order_domain.Action(
    type: 'complete',
    labelKey: 'action.complete',
    enabled: true,
    endpoint: '/api/v1/orders/order-1/complete',
    method: 'POST',
    requiresIdempotency: false,
    financial: true,
  );
}

order_domain.Action _extendConfirmationAction() {
  return const order_domain.Action(
    type: 'extend_confirmation',
    labelKey: 'action.extend_confirmation',
    enabled: true,
    endpoint: '/api/v1/orders/order-1/extend-confirmation',
    method: 'POST',
    requiresIdempotency: false,
    financial: false,
  );
}

order_domain.Action _contactSellerAction() {
  return const order_domain.Action(
    type: 'contact_seller',
    labelKey: 'action.chat_seller',
    enabled: true,
    endpoint: '/chat/direct/seller-1',
    method: 'POST',
    requiresIdempotency: false,
    financial: false,
  );
}

order_domain.Action _contactSupportAction() {
  return const order_domain.Action(
    type: 'contact_support',
    labelKey: 'action.contact_support',
    enabled: true,
    endpoint: '/support/tickets',
    method: 'POST',
    requiresIdempotency: false,
    financial: false,
  );
}

/// The canonical rate action the Decision V2 builder emits for a completed,
/// unrated buyer order (see backend decision_rate_action_test.go).
order_domain.Action _rateAction() {
  return const order_domain.Action(
    type: 'rate',
    labelKey: 'action.rate_seller',
    enabled: true,
    endpoint: '/api/v1/orders/order-1/ratings',
    method: 'POST',
    requiresIdempotency: false,
    financial: false,
  );
}

OrderActionHandler _handler(
  BuildContext context, {
  void Function(order_domain.Order)? onPayNow,
  void Function(String orderId, String sellerId)? onShipOrder,
  void Function(String orderId, String buyerId)? onConfirmDelivery,
  void Function(String orderId)? onExtendConfirmation,
  VoidCallback? onRequestSupport,
  VoidCallback? onChatSeller,
  Future<bool> Function(
    String orderId,
    String toUserId,
    int rating,
    String? review,
  )?
  onRate,
}) {
  return OrderActionHandler(
    order: _order(),
    context: context,
    onShipOrder: (orderId, sellerId, proofData) {
      onShipOrder?.call(orderId, sellerId);
    },
    onConfirmDelivery: onConfirmDelivery ?? (orderId, buyerId) {},
    onExtendConfirmation: onExtendConfirmation ?? (orderId) {},
    onOpenResolution: ({required orderId}) {},
    onViewResolution: () {},
    onRespondResolution: () {},
    onRate: onRate ?? (orderId, toUserId, rating, review) async => false,
    onPayNow: onPayNow ?? (_) {},
    onCancelOrder: (orderId, reason) {},
    onRequestSupport: onRequestSupport ?? () {},
    onChatSeller: onChatSeller,
  );
}

Future<BuildContext> _pumpContext(WidgetTester tester) async {
  late BuildContext capturedContext;
  await tester.pumpWidget(
    _localizedApp(
      // These flows assert the Indonesian copy the catalog owns.
      locale: const Locale('id'),
      home: Builder(
        builder: (context) {
          capturedContext = context;
          return const SizedBox.shrink();
        },
      ),
    ),
  );
  return capturedContext;
}

/// Handler host that surfaces the submitted [ShippingProofData] — the sheet's
/// only contract with the ship flow.
OrderActionHandler _handlerWithProof(
  BuildContext context, {
  required void Function(order_domain.ShippingProofData) onProof,
}) {
  return OrderActionHandler(
    order: _order(),
    context: context,
    onShipOrder: (orderId, sellerId, proofData) => onProof(proofData),
    onConfirmDelivery: (orderId, buyerId) {},
    onExtendConfirmation: (orderId) {},
    onOpenResolution: ({required orderId}) {},
    onViewResolution: () {},
    onRespondResolution: () {},
    onRate: (orderId, toUserId, rating, review) async => false,
    onPayNow: (order) {},
    onCancelOrder: (orderId, reason) {},
    onRequestSupport: () {},
  );
}

/// Opens the mark_shipped sheet and returns the CTA + reference field of the
/// canonical form.
Future<({Future<void> future, Finder submit, Finder referenceField})>
_openShippingSheet(WidgetTester tester, OrderActionHandler handler) async {
  final future = handler.handleAction(_markShippedAction());
  await tester.pumpAndSettle();
  return (
    future: future,
    submit: find.widgetWithText(ElevatedButton, 'Konfirmasi Pengiriman'),
    referenceField: find.byType(TextField).first,
  );
}

/// Balanced-brace extractor so the negative gate is bounded to the two info
/// methods instead of the whole file (which still hosts confirmations/forms).
String? _methodBody(String source, String signature) {
  final start = source.indexOf(signature);
  if (start < 0) return null;
  final open = source.indexOf('{', start);
  if (open < 0) return null;
  var depth = 0;
  for (var i = open; i < source.length; i++) {
    final ch = source[i];
    if (ch == '{') depth++;
    if (ch == '}') {
      depth--;
      if (depth == 0) return source.substring(open, i + 1);
    }
  }
  return null;
}

void main() {
  testWidgets('pay action routes to onPayNow', (tester) async {
    late BuildContext capturedContext;
    var payNowCalled = false;

    await tester.pumpWidget(
      _localizedApp(
        home: Builder(
          builder: (context) {
            capturedContext = context;
            return const SizedBox.shrink();
          },
        ),
      ),
    );

    final handler = OrderActionHandler(
      order: _order(),
      context: capturedContext,
      onShipOrder: (orderId, sellerId, proofData) {},
      onConfirmDelivery: (orderId, buyerId) {},
      onExtendConfirmation: (orderId) {},
      onOpenResolution: ({required orderId}) {},
    onViewResolution: () {},
    onRespondResolution: () {},
      onRate: (orderId, toUserId, rating, review) async => false,
      onPayNow: (order) {
        payNowCalled = true;
      },
      onCancelOrder: (orderId, reason) {},
      onRequestSupport: () {},
    );

    await handler.handleAction(_payAction());

    expect(payNowCalled, isTrue);
  });

  testWidgets('canonical seller mark_shipped routes to onShipOrder', (
    tester,
  ) async {
    final context = await _pumpContext(tester);
    final shipped = <String>[];
    final handler = _handler(
      context,
      onShipOrder: (orderId, sellerId) => shipped.add('$orderId/$sellerId'),
    );

    final future = handler.handleAction(_markShippedAction());
    await tester.pumpAndSettle();
    expect(find.text('Konfirmasi Pengiriman'), findsWidgets);
    expect(find.byType(SegmentedButton<String>), findsNothing);
    // Structured form: explicit label (the canonical " *" red-asterisk
    // RichText), a placeholder, and the instruction sentence.
    expect(
      find.text('Nomor Referensi *', findRichText: true, skipOffstage: false),
      findsOneWidget,
    );
    expect(find.text('Contoh: ABC12345'), findsOneWidget);
    expect(
      find.text(
        'Masukkan nomor resi, nomor pelacakan kurir, atau nomor referensi '
        'lain yang terkait dengan pesanan ini.',
      ),
      findsOneWidget,
    );
    // The CTA is always enabled — a tap paints the inline field error
    // (canonical form-sheet contract), it never gates on a live controller.
    final submit = find.widgetWithText(ElevatedButton, 'Konfirmasi Pengiriman');
    expect(submit, findsOneWidget);
    expect(tester.widget<ElevatedButton>(submit).enabled, isTrue);

    // Free text at the backend minimum (6) is accepted and submitted trimmed.
    await tester.enterText(
      find.byType(TextField).first,
      'Keterangan ABC 12345678',
    );
    await tester.pump();
    await tester.tap(submit);
    await tester.pumpAndSettle();
    await future;

    expect(shipped, ['order-1/seller-1']);
  });

  testWidgets(
    'retired update_tracking action never opens a reference editor or ship mutation',
    (tester) async {
      final context = await _pumpContext(tester);
      var shipCalls = 0;
      final handler = _handler(
        context,
        onShipOrder: (orderId, sellerId) => shipCalls++,
      );

      await handler.handleAction(_retiredUpdateTrackingAction());
      await tester.pumpAndSettle();

      // No shipping-reference form and no shipment mutation.
      expect(shipCalls, 0);
      expect(find.text('Update Referensi Pengiriman'), findsNothing);
      expect(find.text('Referensi Pengiriman'), findsNothing);
      expect(find.text('Konfirmasi Pengiriman'), findsNothing);

      // Unknown-action routing is the only destination; it performs no work.
      expect(find.text('Info Aksi'), findsOneWidget);
      await tester.tap(find.text('Tutup'));
      await tester.pumpAndSettle();
      expect(find.text('Info Aksi'), findsNothing);
    },
  );

  testWidgets(
    'reference input: below the minimum stays with an inline error, free '
    'text at the minimum submits trimmed',
    (tester) async {
      final context = await _pumpContext(tester);
      final proofs = <order_domain.ShippingProofData>[];
      final handler = _handlerWithProof(context, onProof: proofs.add);

      final sheet = await _openShippingSheet(tester, handler);
      // Canonical structured form: one text field for the reference, one for
      // the optional note.
      expect(find.byType(AppTextField), findsNWidgets(2));
      expect(find.text('Catatan (opsional)'), findsOneWidget);

      // 5 characters is below the backend-aligned minimum: the sheet stays
      // open with the typed value and the inline error.
      await tester.enterText(sheet.referenceField, 'abcde');
      await tester.tap(sheet.submit);
      await tester.pump();
      expect(find.text('Nomor referensi minimal 6 karakter.'), findsOneWidget);
      expect(find.text('Konfirmasi Pengiriman'), findsWidgets);
      expect(proofs, isEmpty);

      // Alphabet-only free text (no digit requirement) at the minimum is
      // accepted; the submitted reference is the trimmed value.
      await tester.enterText(sheet.referenceField, '  abcdefgh  ');
      await tester.tap(sheet.submit);
      await tester.pumpAndSettle();
      await sheet.future;

      expect(proofs.single.shippingReference, 'abcdefgh');
      expect(proofs.single.note, isNull);
    },
  );

  testWidgets(
    'reference input: digit-only free text is accepted, note stays optional',
    (tester) async {
      final context = await _pumpContext(tester);
      final proofs = <order_domain.ShippingProofData>[];
      final handler = _handlerWithProof(context, onProof: proofs.add);

      // Digit-only reference: the old digit-count rule is gone, but digits
      // remain valid input.
      var sheet = await _openShippingSheet(tester, handler);
      await tester.enterText(sheet.referenceField, '123456');
      await tester.tap(sheet.submit);
      await tester.pumpAndSettle();
      await sheet.future;
      expect(proofs.single.shippingReference, '123456');
      expect(proofs.single.note, isNull);

      // A mixed reference with a note: the note is passed through trimmed.
      sheet = await _openShippingSheet(tester, handler);
      await tester.enterText(sheet.referenceField, 'JNE-001234');
      await tester.enterText(
        find.byType(TextField).last,
        '  Titip ke satpam  ',
      );
      await tester.tap(sheet.submit);
      await tester.pumpAndSettle();
      await sheet.future;
      expect(proofs.last.shippingReference, 'JNE-001234');
      expect(proofs.last.note, 'Titip ke satpam');
    },
  );

  testWidgets('blocked action shows the info notice; OK closes it', (
    tester,
  ) async {
    late BuildContext capturedContext;
    await tester.pumpWidget(
      _localizedApp(
        locale: const Locale('id'),
        home: Builder(
          builder: (context) {
            capturedContext = context;
            return const SizedBox.shrink();
          },
        ),
      ),
    );

    await _handler(capturedContext).handleAction(_blockedAction());
    await tester.pumpAndSettle();

    expect(find.text('Aksi Tidak Tersedia'), findsOneWidget);
    expect(find.text('Tidak tersedia saat ini'), findsOneWidget);

    await tester.tap(find.text('OK'));
    await tester.pumpAndSettle();
    expect(find.text('Aksi Tidak Tersedia'), findsNothing);
  });

  testWidgets('unknown action shows the info notice; Close closes it', (
    tester,
  ) async {
    late BuildContext capturedContext;
    await tester.pumpWidget(
      _localizedApp(
        locale: const Locale('id'),
        home: Builder(
          builder: (context) {
            capturedContext = context;
            return const SizedBox.shrink();
          },
        ),
      ),
    );

    await _handler(capturedContext).handleAction(_unknownAction());
    await tester.pumpAndSettle();

    expect(find.text('Info Aksi'), findsOneWidget);
    expect(find.text('Tipe: mystery'), findsOneWidget);

    // I18N-07: raw `action.*` keys never reach the user — the dialog shows
    // the canonical localized label (resolver default = generic CTA).
    expect(find.text('Label: action.mystery'), findsNothing);
    expect(find.text('Lanjutkan'), findsOneWidget);

    await tester.tap(find.text('Tutup'));
    await tester.pumpAndSettle();
    expect(find.text('Info Aksi'), findsNothing);
  });

  test('the info notices compose through AppDialog.info only', () {
    final source = File(
      'lib/domains/commerce/transaction/order/presentation/screens/'
      'order_detail/order_action_handler.dart',
    ).readAsStringSync();

    final blocked = _methodBody(source, 'void _showBlockedMessage(');
    final unknown = _methodBody(source, 'void _showUnknownActionInfo(');
    expect(blocked, isNotNull);
    expect(unknown, isNotNull);

    for (final body in <String>[blocked!, unknown!]) {
      expect(body.contains('AlertDialog('), isFalse);
      expect(body.contains('showDialog('), isFalse);
      expect(body.contains('AppDialog.info('), isTrue);
    }
    expect(blocked.contains('closeLabel: l10n.ok'), isTrue);
    expect(unknown.contains('closeLabel: l10n.close'), isTrue);
  });

  testWidgets(
    'complete order: cancel is a no-op, confirm runs the existing completion',
    (tester) async {
      final context = await _pumpContext(tester);
      final completed = <String>[];
      final handler = _handler(
        context,
        onConfirmDelivery: (orderId, buyerId) =>
            completed.add('$orderId/$buyerId'),
      );

      final cancelFuture = handler.handleAction(_completeAction());
      await tester.pumpAndSettle();
      expect(find.text('Terima Barang'), findsOneWidget);
      expect(
        find.textContaining('pembayaran akan diteruskan ke penjual'),
        findsOneWidget,
      );
      await tester.tap(find.text('Batal'));
      await tester.pumpAndSettle();
      await cancelFuture;
      expect(completed, isEmpty);

      final confirmFuture = handler.handleAction(_completeAction());
      await tester.pumpAndSettle();
      await tester.tap(find.text('Ya, Terima Barang'));
      await tester.pumpAndSettle();
      await confirmFuture;
      expect(completed, ['order-1/buyer-1']);
    },
  );

  testWidgets(
    'extend confirmation: cancel is a no-op, confirm runs the existing extension',
    (tester) async {
      final context = await _pumpContext(tester);
      final extended = <String>[];
      final handler = _handler(
        context,
        onExtendConfirmation: (orderId) => extended.add(orderId),
      );

      final cancelFuture = handler.handleAction(_extendConfirmationAction());
      await tester.pumpAndSettle();
      expect(find.text('Perpanjang Konfirmasi'), findsOneWidget);
      await tester.tap(find.text('Batal'));
      await tester.pumpAndSettle();
      await cancelFuture;
      expect(extended, isEmpty);

      final confirmFuture = handler.handleAction(_extendConfirmationAction());
      await tester.pumpAndSettle();
      await tester.tap(find.text('Perpanjang'));
      await tester.pumpAndSettle();
      await confirmFuture;
      expect(extended, ['order-1']);
    },
  );

  testWidgets('contact_seller routes to the existing chat callback', (
    tester,
  ) async {
    final context = await _pumpContext(tester);
    var chatCalled = false;
    final handler = _handler(context, onChatSeller: () => chatCalled = true);

    await handler.handleAction(_contactSellerAction());
    await tester.pumpAndSettle();

    expect(chatCalled, isTrue);
    expect(find.text('Info Aksi'), findsNothing);
  });

  testWidgets('contact_support routes to the existing support callback', (
    tester,
  ) async {
    final context = await _pumpContext(tester);
    var supportCalled = false;
    final handler = _handler(
      context,
      onRequestSupport: () => supportCalled = true,
    );

    await handler.handleAction(_contactSupportAction());
    await tester.pumpAndSettle();

    expect(supportCalled, isTrue);
    expect(find.text('Info Aksi'), findsNothing);
  });

  testWidgets(
    'rate action opens the rating form and submits exact canonical params',
    (tester) async {
      final context = await _pumpContext(tester);
      final submissions = <String>[];
      final handler = _handler(
        context,
        onRate: (orderId, toUserId, rating, review) async {
          submissions.add('$orderId|$toUserId|$rating|$review');
          return true;
        },
      );

      final future = handler.handleAction(_rateAction());
      await tester.pumpAndSettle();

      // The canonical rating form is open (title + star picker + submit).
      expect(find.text('Beri Penilaian'), findsOneWidget);
      expect(find.text('Kirim Penilaian'), findsOneWidget);

      // Submit is disabled until a star value (1-5) is picked.
      expect(
        tester
            .widget<ElevatedButton>(
              find.widgetWithText(ElevatedButton, 'Kirim Penilaian'),
            )
            .onPressed,
        isNull,
      );

      // Pick 5 stars, add a comment, submit.
      await tester.tap(find.byTooltip('5 bintang'));
      await tester.pump();
      await tester.enterText(find.byType(TextField).first, 'mantap');
      await tester.tap(find.widgetWithText(ElevatedButton, 'Kirim Penilaian'));
      await tester.pumpAndSettle();
      await future;

      expect(submissions, ['order-1|seller-1|5|mantap']);
      // Success (onRate → true) closed the form.
      expect(find.text('Beri Penilaian'), findsNothing);
    },
  );

  testWidgets('rate action: failed submit keeps the form open', (tester) async {
    final context = await _pumpContext(tester);
    var callCount = 0;
    final handler = _handler(
      context,
      onRate: (orderId, toUserId, rating, review) async {
        callCount++;
        return false;
      },
    );

    final future = handler.handleAction(_rateAction());
    await tester.pumpAndSettle();

    await tester.tap(find.byTooltip('4 bintang'));
    await tester.pump();
    await tester.tap(find.widgetWithText(ElevatedButton, 'Kirim Penilaian'));
    await tester.pumpAndSettle();

    expect(callCount, 1);
    // Failure (onRate → false): the form stays open for retry; loading cleared.
    expect(find.text('Beri Penilaian'), findsOneWidget);
    expect(
      tester
          .widget<ElevatedButton>(
            find.widgetWithText(ElevatedButton, 'Kirim Penilaian'),
          )
          .onPressed,
      isNotNull,
    );

    // Dismiss the still-open sheet (user abandons the retry) so
    // handleAction's future can complete.
    await tester.tapAt(const Offset(10, 10));
    await tester.pumpAndSettle();
    await future;
    expect(find.text('Beri Penilaian'), findsNothing);
  });

  testWidgets('blocked action without a human reason never shows a raw key', (
    tester,
  ) async {
    late BuildContext capturedContext;
    await tester.pumpWidget(
      _localizedApp(
        home: Builder(
          builder: (context) {
            capturedContext = context;
            return const SizedBox.shrink();
          },
        ),
      ),
    );

    const action = order_domain.Action(
      type: 'example',
      labelKey: 'action.example',
      enabled: false,
      blocked: order_domain.ActionBlockedReason(
        action: 'example',
        messageKey: 'action.example.blocked',
        code: 'BLOCKED',
      ),
      endpoint: '/api/v1/orders/order-1/example',
      method: 'POST',
      requiresIdempotency: false,
      financial: false,
    );

    await _handler(capturedContext).handleAction(action);
    await tester.pumpAndSettle();

    expect(find.text('action.example.blocked'), findsNothing);
    expect(find.text('An error occurred. Please try again.'), findsOneWidget);
  });

  test('the confirmation family composes through AppDialog.confirm only', () {
    final source = File(
      'lib/domains/commerce/transaction/order/presentation/screens/'
      'order_detail/order_action_handler.dart',
    ).readAsStringSync();

    final complete = _methodBody(source, 'Future<void> _handleCompleteOrder(');
    final extend = _methodBody(
      source,
      'Future<void> _showExtendConfirmationDialog(',
    );
    expect(complete, isNotNull);
    expect(extend, isNotNull);

    for (final body in <String>[complete!, extend!]) {
      expect(body.contains('AlertDialog('), isFalse);
      expect(body.contains('showDialog('), isFalse);
      expect(body.contains('AppDialog.confirm('), isTrue);
    }
  });
}
