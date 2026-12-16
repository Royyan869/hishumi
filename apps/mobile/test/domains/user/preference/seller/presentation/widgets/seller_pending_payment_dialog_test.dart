import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/widgets/seller_pending_payment_dialog.dart';

Widget _host() {
  return MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Builder(
      builder: (context) => Scaffold(
        body: Center(
          child: ElevatedButton(
            onPressed: () => showSellerPendingPaymentDialog(
              context: context,
              content: const SellerPendingPaymentDialogBody(timedOut: false),
            ),
            child: const Text('open'),
          ),
        ),
      ),
    ),
  );
}

Future<void> _open(WidgetTester tester) async {
  await tester.tap(find.text('open'));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 300));
}

void main() {
  group('seller pending payment dialog', () {
    testWidgets('barrier cannot dismiss the pending surface', (tester) async {
      await tester.pumpWidget(_host());
      await _open(tester);

      expect(find.text('Memproses pembayaran'), findsOneWidget);
      expect(find.text('Tutup'), findsOneWidget);
      expect(find.byType(LinearProgressIndicator), findsOneWidget);
      expect(
        find.text(
          'Kami menunggu konfirmasi pembayaran dan aktivasi seller Anda.',
        ),
        findsOneWidget,
      );

      await tester.tapAt(const Offset(5, 5));
      await tester.pump();

      expect(find.text('Memproses pembayaran'), findsOneWidget);
      expect(find.text('Tutup'), findsOneWidget);
    });

    testWidgets('Tutup closes only the pending surface', (tester) async {
      await tester.pumpWidget(_host());
      await _open(tester);

      await tester.tap(find.text('Tutup'));
      await tester.pumpAndSettle();

      expect(find.text('Memproses pembayaran'), findsNothing);
      expect(find.text('open'), findsOneWidget);
    });

    testWidgets('timed-out body keeps its explicit recovery copy', (
      tester,
    ) async {
      await tester.pumpWidget(
        MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: const Scaffold(
            body: SellerPendingPaymentDialogBody(timedOut: true),
          ),
        ),
      );
      await tester.pump();

      expect(
        find.text(
          'Pembayaran masih diproses. Anda bisa menutup dialog ini dan memeriksa lagi nanti.',
        ),
        findsOneWidget,
      );
    });

    test('both consumers share the composition and keep their polling', () {
      const consumers = <String>[
        'lib/domains/user/preference/seller/presentation/screens/'
            'seller_renewal_screen.dart',
        'lib/domains/user/preference/seller/presentation/screens/'
            'seller_upgrade_wizard_screen.dart',
      ];
      for (final path in consumers) {
        final source = File(path).readAsStringSync();
        expect(
          source,
          contains('showSellerPendingPaymentDialog('),
          reason: path,
        );
        expect(
          source,
          contains('SellerPendingPaymentDialogBody('),
          reason: path,
        );
        expect(source, contains('Timer.periodic'), reason: path);
        expect(source, isNot(contains('_RenewalPendingDialog')), reason: path);
        expect(source, isNot(contains('_PaymentPendingDialog')), reason: path);
        expect(source, isNot(contains('AlertDialog(')), reason: path);
        expect(source, isNot(contains('showDialog(')), reason: path);
      }

      final shared = File(
        'lib/domains/user/preference/seller/presentation/widgets/'
        'seller_pending_payment_dialog.dart',
      ).readAsStringSync();
      expect(shared, contains('AppDialog.info('));
      expect(shared, isNot(contains('Timer.periodic')));
      expect(shared, isNot(contains('WidgetsBindingObserver')));
      expect(shared, isNot(contains('confirmSellerRenewalPayment')));
      expect(shared, isNot(contains('confirmSellerRegistrationPayment')));
    });
  });
}
