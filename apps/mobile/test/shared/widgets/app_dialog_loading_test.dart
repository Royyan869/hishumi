import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';

Widget _host({required void Function(BuildContext) onOpen}) {
  return MaterialApp(
    theme: AppTheme.lightTheme,
    home: Builder(
      builder: (context) => Scaffold(
        body: Center(
          child: ElevatedButton(
            onPressed: () => onOpen(context),
            child: const Text('open'),
          ),
        ),
      ),
    ),
  );
}

Future<void> _pumpLoading(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 300));
}

void main() {
  group('AppDialog.loading', () {
    testWidgets('barrier and back cannot dismiss the loading overlay', (
      tester,
    ) async {
      late AppDialogLoadingHandle handle;
      await tester.pumpWidget(
        _host(
          onOpen: (context) {
            handle = AppDialog.loading(context: context, message: 'Memuat...');
          },
        ),
      );

      await tester.tap(find.text('open'));
      await _pumpLoading(tester);
      expect(find.text('Memuat...'), findsOneWidget);
      expect(find.byType(CircularProgressIndicator), findsOneWidget);

      await tester.tapAt(const Offset(5, 5));
      await tester.pump();
      expect(find.text('Memuat...'), findsOneWidget);

      await tester.binding.handlePopRoute();
      await tester.pump();
      expect(find.text('Memuat...'), findsOneWidget);

      handle.close();
      await tester.pumpAndSettle();
      expect(find.text('Memuat...'), findsNothing);
      expect(find.text('open'), findsOneWidget);
    });

    testWidgets('close is idempotent and never pops the host route twice', (
      tester,
    ) async {
      late AppDialogLoadingHandle handle;
      await tester.pumpWidget(
        _host(
          onOpen: (context) {
            handle = AppDialog.loading(context: context);
          },
        ),
      );

      await tester.tap(find.text('open'));
      await _pumpLoading(tester);
      expect(find.byType(CircularProgressIndicator), findsOneWidget);

      handle.close();
      handle.close();
      await tester.pumpAndSettle();

      expect(find.text('open'), findsOneWidget);
      expect(find.byType(CircularProgressIndicator), findsNothing);
    });

    testWidgets('closing removes the loading route, not a route above it', (
      tester,
    ) async {
      late AppDialogLoadingHandle handle;
      late BuildContext hostContext;
      await tester.pumpWidget(
        _host(
          onOpen: (context) {
            hostContext = context;
            handle = AppDialog.loading(context: context);
          },
        ),
      );

      await tester.tap(find.text('open'));
      await _pumpLoading(tester);

      final info = AppDialog.info(
        context: hostContext,
        title: 'Above',
        message: 'Above message',
      );
      await _pumpLoading(tester);
      expect(find.text('Above'), findsOneWidget);

      handle.close();
      await tester.pump();
      expect(find.text('Above'), findsOneWidget);
      expect(find.byType(CircularProgressIndicator), findsNothing);

      await tester.tap(find.text('OK'));
      await tester.pumpAndSettle();
      await info;
      expect(find.text('open'), findsOneWidget);
    });

    test('all loading consumers use the canonical authority', () {
      const consumers = <String>[
        'lib/domains/commerce/catalog/auction/presentation/screens/'
            'auction_detail_screen.dart',
        'lib/domains/social/share/presentation/widgets/share_bottom_sheet.dart',
        'lib/domains/user/preference/seller/presentation/screens/'
            'seller_renewal_screen.dart',
        'lib/domains/user/preference/seller/presentation/screens/'
            'seller_upgrade_wizard_screen.dart',
        'lib/domains/user/profile/presentation/screens/'
            'account_management_screen.dart',
        'lib/shared/widgets/sign_out_flow.dart',
      ];
      for (final path in consumers) {
        expect(
          File(path).readAsStringSync(),
          contains('AppDialog.loading('),
          reason: '$path must use the canonical loading authority',
        );
      }

      final authority = File(
        'lib/shared/widgets/app_dialog.dart',
      ).readAsStringSync();
      expect(authority, contains('static AppDialogLoadingHandle loading('));
      expect(authority, contains('class AppDialogLoadingHandle'));
      expect(authority, contains('canPop: false'));
      expect(authority, contains('barrierDismissible: false'));

      // External share used to close loading with a blind first pop and then
      // pop the sheet. The loading is now closed by its handle, leaving only
      // the share-sheet pop.
      final share = File(
        'lib/domains/social/share/presentation/widgets/share_bottom_sheet.dart',
      ).readAsStringSync();
      expect(share, contains('loading?.close();'));
      expect(
        RegExp(r'Navigator\.pop\(hostContext\)').allMatches(share).length,
        1,
      );
      expect(share, isNot(contains('showDialog(')));
    });
  });
}
