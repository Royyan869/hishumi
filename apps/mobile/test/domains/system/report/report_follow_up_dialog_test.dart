import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/system/report/presentation/widgets/report_follow_up_dialog.dart';
import 'package:hishumi/generated/app_localizations.dart';

Future<void> _open(
  WidgetTester tester, {
  required void Function(bool) onResult,
  String displayName = 'Budi',
}) async {
  await tester.pumpWidget(
    MaterialApp(
      theme: AppTheme.lightTheme,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Builder(
        builder: (context) => Scaffold(
          body: Center(
            child: ElevatedButton(
              onPressed: () async {
                final result = await showReportFollowUpDialog(
                  context: context,
                  displayName: displayName,
                );
                onResult(result);
              },
              child: const Text('open'),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.tap(find.text('open'));
  await tester.pumpAndSettle();
}

void main() {
  group('report follow-up dialog', () {
    testWidgets('composes the canonical prompt and resolves true on Block', (
      tester,
    ) async {
      bool? result;
      await _open(tester, onResult: (value) => result = value);

      expect(find.text('Laporan Terkirim'), findsOneWidget);
      expect(find.textContaining('memblokir Budi'), findsOneWidget);
      expect(find.text('Tidak, Terima Kasih'), findsOneWidget);
      expect(find.text('Blokir Pengguna'), findsOneWidget);

      await tester.tap(find.text('Blokir Pengguna'));
      await tester.pumpAndSettle();

      expect(result, isTrue);
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets('No, Thanks resolves false without a block decision', (
      tester,
    ) async {
      bool? result;
      await _open(tester, onResult: (value) => result = value);

      await tester.tap(find.text('Tidak, Terima Kasih'));
      await tester.pumpAndSettle();

      expect(result, isFalse);
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets('barrier dismissal resolves false', (tester) async {
      bool? result;
      await _open(tester, onResult: (value) => result = value);

      await tester.tapAt(const Offset(5, 5));
      await tester.pumpAndSettle();

      expect(result, isFalse);
      expect(find.byType(AlertDialog), findsNothing);
    });

    test('both consumers use the shared composition, not a local shell', () {
      const consumers = <String>[
        'lib/domains/chat/chat/presentation/screens/chat_detail_screen.dart',
        'lib/domains/user/profile/presentation/screens/profile_screen.dart',
      ];
      for (final path in consumers) {
        final source = File(path).readAsStringSync();
        expect(
          source,
          contains('showReportFollowUpDialog('),
          reason: '$path must use the shared report follow-up composition',
        );
        expect(
          source,
          isNot(contains("title: 'Laporan Terkirim'")),
          reason: '$path still restates the follow-up title',
        );
        expect(
          source,
          isNot(contains('AlertDialog(')),
          reason: '$path still builds a raw follow-up shell',
        );
        expect(
          source,
          isNot(contains('showDialog(')),
          reason: '$path still opens a raw follow-up route',
        );
      }

      final helper = File(
        'lib/domains/system/report/presentation/widgets/'
        'report_follow_up_dialog.dart',
      ).readAsStringSync();
      expect(helper, contains('AppDialog.confirm('));
      expect(helper, isNot(contains('AlertDialog(')));
      expect(helper, isNot(contains('showDialog(')));
    });
  });
}
