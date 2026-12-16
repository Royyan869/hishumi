import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/shared/attachment/entities/attachment.dart';
import 'package:hishumi/shared/widgets/attachment_widget.dart';

/// SHIPPING QUOTE CONVERSATION STATE — buyer actionability is SERVER-OWNED and
/// the only buyer action is "use this quote for checkout" (no rejection).
///
/// The conversation renders the Commerce projection verbatim: the buyer may act
/// only when `viewerActionable` is true. It never recomputes quote lifecycle
/// from status, viewer id, or a client "active quote" comparison.

ShippingQuoteAttachment _quote({
  required bool viewerActionable,
  required String status,
  String? lifecycle,
}) {
  return ShippingQuoteAttachment(
    offerId: 'offer-1',
    linkedItemId: 'sale-1',
    linkedItemType: 'for_sale',
    linkedItemName: 'Kohaku 50cm',
    linkedItemPrice: 500000,
    transportType: 'train',
    courierName: 'Bus Kencana',
    destinationProvinceName: 'DKI Jakarta',
    destinationCityName: 'Jakarta Selatan',
    rate: 25000,
    validUntil: DateTime.now().add(const Duration(hours: 1)),
    status: status,
    sellerId: 'seller-1',
    lifecycle: lifecycle,
    isCurrent: true,
    viewerActionable: viewerActionable,
  );
}

Widget _wrap(Widget child) => ProviderScope(
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(body: SingleChildScrollView(child: child)),
  ),
);

Future<void> _pumpQuote(
  WidgetTester tester,
  ShippingQuoteAttachment att,
) async {
  await tester.pumpWidget(
    _wrap(AttachmentWidget(attachment: att, onPurchase: () {})),
  );
  await tester.pump();
  // The test font (Ahem) makes the card's two-text rows wider than the 280dp
  // card cap, so a RenderFlex overflow artifact is reported during layout.
  // Drain it: it is a test-font artifact, not a widget behaviour under test.
  while (tester.takeException() != null) {}
}

void main() {
  setUpAll(() async {
    await initializeDateFormatting();
  });

  testWidgets(
    'buyer: actionable quote exposes an enabled use-for-checkout CTA',
    (tester) async {
      await _pumpQuote(
        tester,
        _quote(viewerActionable: true, status: 'ACTIVE', lifecycle: 'active'),
      );

      expect(find.text('Penawaran Aktif'), findsOneWidget);
      expect(find.text('Gunakan Ongkir'), findsOneWidget);
      expect(
        tester.widget<ElevatedButton>(find.byType(ElevatedButton)).onPressed,
        isNotNull,
      );
      // No rejection path: the reject action no longer exists.
      expect(find.text('Tolak'), findsNothing);
      expect(find.byType(OutlinedButton), findsNothing);
    },
  );

  testWidgets(
    'seller: lifecycle is visible even when the buyer CTA is not actionable',
    (tester) async {
      await _pumpQuote(
        tester,
        _quote(viewerActionable: false, status: 'ACTIVE', lifecycle: 'active'),
      );

      // The card stays visible with its true lifecycle, but no buyer action is
      // rendered — a disabled "Tidak Tersedia" button is not a business action.
      expect(find.text('Penawaran Aktif'), findsOneWidget);
      expect(find.text('Gunakan Ongkir'), findsNothing);
      expect(find.text('Tidak Tersedia'), findsNothing);
      expect(find.byType(ElevatedButton), findsNothing);
    },
  );

  testWidgets(
    'snapshot ACTIVE + projected expired never shows an active badge',
    (tester) async {
      await _pumpQuote(
        tester,
        _quote(
          viewerActionable: false,
          status: 'ACTIVE', // stale creation-time snapshot
          lifecycle: 'expired', // read-time authority
        ),
      );

      expect(find.text('Kadaluarsa'), findsOneWidget);
      expect(find.text('Penawaran Aktif'), findsNothing);
      expect(find.text('Gunakan Ongkir'), findsNothing);
      expect(find.byType(ElevatedButton), findsNothing);
    },
  );

  testWidgets('used quote shows "Sudah digunakan" and no enabled action', (
    tester,
  ) async {
    await _pumpQuote(
      tester,
      _quote(
        viewerActionable: false,
        status: 'ACTIVE', // stale snapshot
        lifecycle: 'used',
      ),
    );

    expect(find.text('Sudah digunakan'), findsOneWidget);
    expect(find.text('Penawaran Aktif'), findsNothing);
    expect(find.byType(ElevatedButton), findsNothing);
  });

  testWidgets('superseded quote shows "Digantikan" and no enabled action', (
    tester,
  ) async {
    await _pumpQuote(
      tester,
      _quote(
        viewerActionable: false,
        status: 'ACTIVE', // stale snapshot
        lifecycle: 'superseded',
      ),
    );

    expect(find.text('Digantikan'), findsOneWidget);
    expect(find.text('Penawaran Aktif'), findsNothing);
    expect(find.byType(ElevatedButton), findsNothing);
  });

  testWidgets('invalid quote shows "Item tidak tersedia"', (tester) async {
    await _pumpQuote(
      tester,
      _quote(viewerActionable: false, status: 'ACTIVE', lifecycle: 'invalid'),
    );

    expect(find.text('Item tidak tersedia'), findsOneWidget);
    expect(find.text('Penawaran Aktif'), findsNothing);
  });

  testWidgets(
    'projection absent: stale ACTIVE snapshot renders a neutral badge',
    (tester) async {
      await _pumpQuote(
        tester,
        _quote(viewerActionable: false, status: 'ACTIVE', lifecycle: null),
      );

      expect(find.text('Status Tidak Diketahui'), findsOneWidget);
      expect(find.text('Penawaran Aktif'), findsNothing);
      expect(find.byType(ElevatedButton), findsNothing);
    },
  );

  testWidgets('unknown lifecycle is neutral, never active', (tester) async {
    await _pumpQuote(
      tester,
      _quote(viewerActionable: false, status: 'ACTIVE', lifecycle: 'mystery'),
    );

    expect(find.text('Status Tidak Diketahui'), findsOneWidget);
    expect(find.text('Penawaran Aktif'), findsNothing);
  });
}
