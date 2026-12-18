// Bank account form — behavior proof on the canonical `AppDialog.form` shell.
//
// What this locks:
//  * the add-only consumer builds through the canonical form category;
//  * validation keeps the dialog open and paints inline field errors;
//  * cancel closes the dialog.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/add_bank_account_dialog.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

Widget _host() => ProviderScope(
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(
      body: Builder(
        builder: (context) => Center(
          child: ElevatedButton(
            onPressed: () =>
                AddBankAccountDialog.show(context, userId: 'user-1'),
            child: const Text('open'),
          ),
        ),
      ),
    ),
  ),
);

Future<void> _open(WidgetTester tester) async {
  await tester.pumpWidget(_host());
  await tester.pumpAndSettle();
  await tester.tap(find.text('open'));
  await tester.pumpAndSettle();
  expect(find.byType(Dialog), findsOneWidget);
}

void main() {
  testWidgets('canonical shell, inline validation, cancel', (tester) async {
    await _open(tester);

    expect(find.text('Tambah Rekening Bank'), findsOneWidget);
    expect(find.byType(AppTextField), findsNWidgets(2));

    await tester.tap(find.widgetWithText(ElevatedButton, 'Tambah Rekening'));
    await tester.pumpAndSettle();
    expect(find.text('Bank wajib dipilih'), findsOneWidget);
    expect(find.text('Nomor rekening wajib diisi'), findsOneWidget);
    expect(find.text('Nama pemilik rekening wajib diisi'), findsOneWidget);
    expect(find.byType(Dialog), findsOneWidget);

    await tester.tap(find.widgetWithText(OutlinedButton, 'Batal'));
    await tester.pumpAndSettle();
    expect(find.byType(Dialog), findsNothing);
  });
}
