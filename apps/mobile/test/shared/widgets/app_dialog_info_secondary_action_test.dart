import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';

Widget _host({required Future<void> Function(BuildContext) onOpen}) {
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

void main() {
  group('AppDialog.info secondary action', () {
    testWidgets('secondary action closes the dialog and runs its callback', (
      tester,
    ) async {
      var calls = 0;
      await tester.pumpWidget(
        _host(
          onOpen: (context) => AppDialog.info(
            context: context,
            title: 'Notice',
            message: 'Body',
            closeLabel: 'Close',
            secondaryLabel: 'Continue',
            onSecondary: () => calls++,
          ),
        ),
      );

      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();

      expect(find.text('Notice'), findsOneWidget);
      expect(find.text('Body'), findsOneWidget);
      expect(find.text('Close'), findsOneWidget);
      expect(find.text('Continue'), findsOneWidget);

      final close = tester.getCenter(find.text('Close'));
      final secondary = tester.getCenter(find.text('Continue'));
      expect(
        close.dx < secondary.dx - 1 || close.dy < secondary.dy - 1,
        isTrue,
        reason: 'the close action must precede the secondary action',
      );

      await tester.tap(find.text('Continue'));
      await tester.pumpAndSettle();

      expect(calls, 1);
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets('close action never runs the secondary callback', (
      tester,
    ) async {
      var calls = 0;
      await tester.pumpWidget(
        _host(
          onOpen: (context) => AppDialog.info(
            context: context,
            title: 'Notice',
            message: 'Body',
            closeLabel: 'Close',
            secondaryLabel: 'Continue',
            onSecondary: () => calls++,
          ),
        ),
      );

      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Close'));
      await tester.pumpAndSettle();

      expect(calls, 0);
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets('barrier dismissal never runs the secondary callback', (
      tester,
    ) async {
      var calls = 0;
      await tester.pumpWidget(
        _host(
          onOpen: (context) => AppDialog.info(
            context: context,
            title: 'Notice',
            message: 'Body',
            closeLabel: 'Close',
            secondaryLabel: 'Continue',
            onSecondary: () => calls++,
          ),
        ),
      );

      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      await tester.tapAt(const Offset(5, 5));
      await tester.pumpAndSettle();

      expect(calls, 0);
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets('info without a secondary action keeps the old single action', (
      tester,
    ) async {
      await tester.pumpWidget(
        _host(
          onOpen: (context) => AppDialog.info(
            context: context,
            title: 'Notice',
            message: 'Body',
          ),
        ),
      );

      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();

      expect(find.text('OK'), findsOneWidget);
      expect(
        find.descendant(
          of: find.byType(AlertDialog),
          matching: find.byType(TextButton),
        ),
        findsOneWidget,
      );
      expect(
        find.descendant(
          of: find.byType(AlertDialog),
          matching: find.byType(ElevatedButton),
        ),
        findsNothing,
      );
    });

    test('the migrated consumers own no raw info dialog', () {
      const consumers = <String>[
        'lib/domains/commerce/transaction/checkout/presentation/screens/'
            'checkout_screen_impl.dart',
        'lib/domains/commerce/transaction/order/presentation/screens/'
            'order_detail/order_detail_handlers.dart',
      ];
      for (final path in consumers) {
        final source = File(path).readAsStringSync();
        expect(source, contains('AppDialog.info('), reason: path);
        expect(source, contains('secondaryLabel:'), reason: path);
        expect(source, isNot(contains('AlertDialog(')), reason: path);
        expect(source, isNot(contains('showDialog(')), reason: path);
      }

      final authority = File(
        'lib/shared/widgets/app_dialog.dart',
      ).readAsStringSync();
      expect(authority, contains('String? secondaryLabel'));
      expect(authority, contains('VoidCallback? onSecondary'));
      expect(authority, contains('needs both secondaryLabel and onSecondary'));
    });
  });
}
