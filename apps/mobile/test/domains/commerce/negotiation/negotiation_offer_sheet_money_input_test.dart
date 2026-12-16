// End-to-end money-input proof on a live consumer: the negotiation offer
// sheet. Typing digits must display Indonesian thousands grouping, and the
// submitted business value must be the plain integer (no display punctuation,
// no double).
//
// STEP 4: the sheet also owns the For Sale price reference, live validation,
// and the submit gate for BOTH initial offers and counteroffers (they share
// this one form authority).
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/widgets/negotiation_offer_sheet.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Pushes the sheet as a second route so the success path can pop safely.
Future<void> _openSheet(
  WidgetTester tester, {
  required Future<String?> Function(int price) onSubmit,
  int? forSalePrice = 500000,
  String productTitle = 'Koi Kohaku 50cm',
}) async {
  final key = GlobalKey<NavigatorState>();
  await tester.pumpWidget(
    MaterialApp(
      navigatorKey: key,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: const Scaffold(body: SizedBox.shrink()),
    ),
  );
  key.currentState!.push(
    MaterialPageRoute<void>(
      builder: (_) => Scaffold(
        body: NegotiationOfferSheet(
          productTitle: productTitle,
          forSalePrice: forSalePrice,
          onSubmit: onSubmit,
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

ElevatedButton _submitButton(WidgetTester tester) {
  return tester.widget<ElevatedButton>(find.byType(ElevatedButton));
}

Future<void> _enter(WidgetTester tester, String text) async {
  await tester.enterText(find.byType(TextFormField), text);
  await tester.pump();
}

void main() {
  testWidgets('typing 1000000 shows 1.000.000 and submits 1000000', (
    tester,
  ) async {
    int? submitted;
    await _openSheet(
      tester,
      forSalePrice: 5000000,
      onSubmit: (price) async {
        submitted = price;
        return null; // accepted
      },
    );

    await _enter(tester, '1000000');

    final field = tester.widget<TextFormField>(find.byType(TextFormField));
    expect(
      field.controller!.text,
      '1.000.000',
      reason: 'the money mask groups while typing',
    );

    await tester.tap(find.text('Kirim Penawaran'));
    await tester.pumpAndSettle();

    expect(
      submitted,
      1000000,
      reason: 'the submitted value is the punctuation-free integer',
    );
  });

  testWidgets('a partial amount keeps its exact numeric value', (tester) async {
    int? submitted;
    await _openSheet(
      tester,
      onSubmit: (price) async {
        submitted = price;
        return 'rejected';
      },
    );

    await _enter(tester, '50000');
    await tester.tap(find.text('Kirim Penawaran'));
    await tester.pump();

    expect(submitted, 50000);
    // Failure keeps the sheet open with the typed (grouped) input intact.
    expect(find.text('50.000'), findsOneWidget);
    expect(find.text('rejected'), findsOneWidget);
  });

  testWidgets('the sheet shows the canonical For Sale price', (tester) async {
    await _openSheet(
      tester,
      forSalePrice: 500000,
      productTitle: 'Koi Kohaku 50cm',
      onSubmit: (_) async => null,
    );

    expect(find.text('Harga For Sale saat ini'), findsOneWidget);
    expect(
      find.byKey(const Key('negotiation_sheet_for_sale_price')),
      findsOneWidget,
    );
    expect(find.text('Rp 500.000'), findsOneWidget);
  });

  testWidgets('counteroffer form uses the same canonical price line', (
    tester,
  ) async {
    await _openSheet(
      tester,
      forSalePrice: 450000,
      productTitle: 'Penawaran Balasan • Ronde 2',
      onSubmit: (_) async => null,
    );

    expect(find.text('Harga For Sale saat ini'), findsOneWidget);
    expect(find.text('Rp 450.000'), findsOneWidget);
  });

  testWidgets(
    'missing For Sale price renders unavailable and keeps submit disabled',
    (tester) async {
      await _openSheet(tester, forSalePrice: null, onSubmit: (_) async => null);

      expect(
        find.byKey(const Key('negotiation_sheet_for_sale_price_unavailable')),
        findsOneWidget,
      );
      expect(find.text('Harga For Sale belum tersedia'), findsOneWidget);

      await _enter(tester, '400000');
      expect(find.text('Harga For Sale belum tersedia'), findsWidgets);
      expect(_submitButton(tester).onPressed, isNull);
    },
  );

  testWidgets(
    'empty input keeps submit disabled and shows no premature error',
    (tester) async {
      await _openSheet(tester, onSubmit: (_) async => null);

      expect(_submitButton(tester).onPressed, isNull);
      expect(find.text('Masukkan harga tawaran'), findsNothing);
    },
  );

  testWidgets('zero and negative amounts cannot be submitted', (tester) async {
    await _openSheet(tester, onSubmit: (_) async => null);

    await _enter(tester, '0');
    expect(_submitButton(tester).onPressed, isNull);
    expect(find.text('Harga harus lebih dari 0'), findsOneWidget);

    await _enter(tester, '-5000');
    // The local sign guard rejects the edit; nothing is silently turned into
    // a positive 5000.
    final field = tester.widget<TextFormField>(find.byType(TextFormField));
    expect(field.controller!.text, '0');
    expect(_submitButton(tester).onPressed, isNull);
  });

  testWidgets('amounts below and equal to the For Sale price enable submit', (
    tester,
  ) async {
    await _openSheet(tester, forSalePrice: 500000, onSubmit: (_) async => null);

    await _enter(tester, '400000');
    expect(_submitButton(tester).onPressed, isNotNull);

    await _enter(tester, '500000');
    expect(_submitButton(tester).onPressed, isNotNull);
    expect(
      find.text('Tawaran tidak boleh melebihi harga For Sale saat ini'),
      findsNothing,
    );
  });

  testWidgets(
    'amount above the For Sale price shows feedback and disables submit',
    (tester) async {
      await _openSheet(
        tester,
        forSalePrice: 500000,
        onSubmit: (_) async => null,
      );

      await _enter(tester, '500001');
      expect(
        find.text('Tawaran tidak boleh melebihi harga For Sale saat ini'),
        findsOneWidget,
      );
      expect(_submitButton(tester).onPressed, isNull);

      // Invalid → valid updates the SAME button without a rebuild trigger.
      await _enter(tester, '500000');
      expect(
        find.text('Tawaran tidak boleh melebihi harga For Sale saat ini'),
        findsNothing,
      );
      expect(_submitButton(tester).onPressed, isNotNull);

      // Valid → invalid updates it back.
      await _enter(tester, '500001');
      expect(_submitButton(tester).onPressed, isNull);
    },
  );

  testWidgets('submit is disabled while the request is in flight', (
    tester,
  ) async {
    final completer = Completer<String?>();
    var calls = 0;
    await _openSheet(
      tester,
      onSubmit: (_) {
        calls += 1;
        return completer.future;
      },
    );

    await _enter(tester, '400000');
    expect(_submitButton(tester).onPressed, isNotNull);

    await tester.tap(find.text('Kirim Penawaran'));
    await tester.pump();

    expect(calls, 1);
    expect(_submitButton(tester).onPressed, isNull);

    // A second tap cannot start another request while the first is pending.
    await tester.tap(find.byType(ElevatedButton));
    await tester.pump();
    expect(calls, 1);

    completer.complete('Gagal dari server');
    await tester.pumpAndSettle();
    expect(find.text('Gagal dari server'), findsOneWidget);
    expect(_submitButton(tester).onPressed, isNotNull);
  });
}
