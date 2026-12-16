import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/attachment/entities/attachment.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';
import 'package:hishumi/shared/widgets/attachment_widget.dart';
import 'package:hishumi/generated/app_localizations.dart';

// WIRE SHAPE: the shipping quote attachment carries `valid_until` as an
// RFC3339 instant (offset-bearing). The card must render that instant in the
// DEVICE's local timezone, never as the raw UTC wall time.
void main() {
  setUpAll(() => initializeDateFormatting('id'));

  testWidgets(
    'shipping quote expiry renders the UTC instant in device local time',
    (tester) async {
      final utc = DateTime.parse('2026-10-26T16:32:00Z');
      expect(
        utc.isUtc,
        isTrue,
        reason: 'fixture must exercise the UTC wire shape',
      );

      await tester.pumpWidget(
        ProviderScope(
          child: MaterialApp(
            theme: AppTheme.lightTheme,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: Scaffold(
              body: SingleChildScrollView(
                child: AttachmentWidget(
                  attachment: ShippingQuoteAttachment(
                    offerId: 'offer-1',
                    linkedItemId: 'item-1',
                    linkedItemType: 'forSale',
                    linkedItemName: 'Produk',
                    linkedItemPrice: 100000,
                    transportType: 'train',
                    courierName: 'Bus Kencana',
                    rate: 25000,
                    validUntil: utc,
                    status: 'ACTIVE',
                    sellerId: 'seller-1',
                  ),
                ),
              ),
            ),
          ),
        ),
      );

      final expectedLocal = AppFormatters.forLanguageCode(
        'id',
      ).formatDateTime(utc.toLocal());
      expect(
        find.textContaining('Berlaku sampai $expectedLocal'),
        findsOneWidget,
      );

      // On a machine with a non-zero offset, prove the raw UTC wall time is
      // NOT what the buyer sees. On a UTC-only runner this assertion is vacuous.
      if (utc.toLocal().timeZoneOffset != Duration.zero) {
        expect(
          find.textContaining(
            AppFormatters.forLanguageCode('id').formatDateTime(utc),
          ),
          findsNothing,
          reason: 'the quote card must not display the raw UTC wall time',
        );
      }
    },
  );
}
