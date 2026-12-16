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
            onPressed: () async {
              await onOpen(context);
            },
            child: const Text('open'),
          ),
        ),
      ),
    ),
  );
}

Future<void> _open(WidgetTester tester) async {
  await tester.tap(find.text('open'));
  await tester.pumpAndSettle();
}

void main() {
  group('simple form convergence', () {
    testWidgets('showForm resolves the action result', (tester) async {
      bool? result;
      await tester.pumpWidget(
        _host(
          onOpen: (context) async {
            result = await AppDialog.showForm<bool>(
              context: context,
              builder: (dialogContext) => AppDialog.form(
                title: 'Simple Form',
                body: const Text('Body'),
                actions: Row(
                  mainAxisAlignment: MainAxisAlignment.end,
                  children: [
                    TextButton(
                      onPressed: () => Navigator.of(dialogContext).pop(false),
                      child: const Text('Cancel'),
                    ),
                    const SizedBox(width: 8),
                    ElevatedButton(
                      onPressed: () => Navigator.of(dialogContext).pop(true),
                      child: const Text('Save'),
                    ),
                  ],
                ),
              ),
            );
          },
        ),
      );

      await _open(tester);
      expect(find.text('Simple Form'), findsOneWidget);
      expect(find.text('Body'), findsOneWidget);

      await tester.tap(find.text('Save'));
      await tester.pumpAndSettle();

      expect(result, isTrue);
      expect(find.text('Simple Form'), findsNothing);
    });

    testWidgets('cancel returns false without submitting', (tester) async {
      bool? result;
      await tester.pumpWidget(
        _host(
          onOpen: (context) async {
            result = await AppDialog.showForm<bool>(
              context: context,
              builder: (dialogContext) => AppDialog.form(
                title: 'Simple Form',
                body: const Text('Body'),
                actions: Row(
                  mainAxisAlignment: MainAxisAlignment.end,
                  children: [
                    TextButton(
                      onPressed: () => Navigator.of(dialogContext).pop(false),
                      child: const Text('Cancel'),
                    ),
                  ],
                ),
              ),
            );
          },
        ),
      );

      await _open(tester);
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();

      expect(result, isFalse);
      expect(find.text('Simple Form'), findsNothing);
    });

    testWidgets('barrier dismissal returns null without submitting', (
      tester,
    ) async {
      bool? result;
      await tester.pumpWidget(
        _host(
          onOpen: (context) async {
            result = await AppDialog.showForm<bool>(
              context: context,
              builder: (_) => AppDialog.form(
                title: 'Simple Form',
                body: const Text('Body'),
                actions: const SizedBox.shrink(),
              ),
            );
          },
        ),
      );

      await _open(tester);
      await tester.tapAt(const Offset(5, 5));
      await tester.pumpAndSettle();

      expect(result, isNull);
      expect(find.text('Simple Form'), findsNothing);
    });

    test('migrated simple-form consumers own no raw dialog shell', () {
      const consumers = <String>[
        'lib/domains/commerce/pricing/promotion/presentation/screens/'
            'external_product_management_screen.dart',
        'lib/domains/commerce/pricing/promotion/presentation/screens/'
            'external_product_detail_screen.dart',
        'lib/domains/commerce/transaction/order/presentation/screens/'
            'order_detail/order_action_handler.dart',
        'lib/domains/commerce/transaction/shipping/presentation/widgets/'
            'shipping_option_setup_screen.dart',
      ];
      for (final path in consumers) {
        final source = File(path).readAsStringSync();
        expect(source, contains('AppDialog.showForm'), reason: path);
        expect(source, contains('AppDialog.form('), reason: path);
        expect(source, isNot(contains('showDialog(')), reason: path);
        expect(source, isNot(contains('AlertDialog(')), reason: path);
      }

      // Account deactivate is migrated while the unrelated delete-account
      // confirmation remains out of scope, so only the migrated consumer is
      // asserted here.
      final account = File(
        'lib/domains/user/profile/presentation/screens/'
        'account_management_screen.dart',
      ).readAsStringSync();
      expect(account, contains('AppDialog.showForm<void>'));
      expect(account, contains('AppDialog.form('));
    });
  });
}
