// Bank account form — behavior proof on the canonical `AppDialog.form` shell.
//
// What this locks:
//  * the consumer builds through the canonical form category (no local shell);
//  * validation keeps the dialog open and paints inline field errors;
//  * cancel closes the dialog (result path unchanged).
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/domain/entities/bank_account_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/add_edit_bank_account_dialog.dart';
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
                AddEditBankAccountDialog.show(context, userId: 'user-1'),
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

    // Header owned by the authority; the two text fields are canonical.
    expect(find.text('Tambah Rekening Bank'), findsOneWidget);
    expect(find.byType(AppTextField), findsNWidgets(2));

    // Empty submit validates inline and keeps the dialog open.
    await tester.tap(find.widgetWithText(ElevatedButton, 'Tambah Rekening'));
    await tester.pumpAndSettle();
    expect(find.text('Bank wajib dipilih'), findsOneWidget);
    expect(find.text('Nomor rekening wajib diisi'), findsOneWidget);
    expect(find.text('Nama pemilik rekening wajib diisi'), findsOneWidget);
    expect(find.byType(Dialog), findsOneWidget);

    // Cancel closes through the pinned action.
    await tester.tap(find.widgetWithText(OutlinedButton, 'Batal'));
    await tester.pumpAndSettle();
    expect(find.byType(Dialog), findsNothing);
  });

  testWidgets('edit mode keeps the pre-filled values and title', (
    tester,
  ) async {
    await tester.pumpWidget(
      ProviderScope(
        child: MaterialApp(
          theme: AppTheme.lightTheme,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(
            body: Builder(
              builder: (context) => Center(
                child: ElevatedButton(
                  onPressed: () => AddEditBankAccountDialog.show(
                    context,
                    userId: 'user-1',
                    account: BankAccountEntity(
                      id: 'b1',
                      bankName: 'Bank Central Asia (BCA)',
                      bankCode: 'BCA',
                      accountNumber: '12345678',
                      accountHolderName: 'Ayu',
                      isDefault: false,
                      status: BankAccountStatus.active,
                      createdAt: DateTime.utc(2026, 8, 1),
                      updatedAt: DateTime.utc(2026, 8, 1),
                    ),
                  ),
                  child: const Text('open-edit'),
                ),
              ),
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('open-edit'));
    await tester.pumpAndSettle();

    expect(find.text('Ubah Rekening Bank'), findsOneWidget);
    final fields = tester
        .widgetList<TextField>(find.byType(TextField))
        .toList();
    expect(fields[0].controller!.text, '12345678');
    expect(fields[1].controller!.text, 'Ayu');
    expect(find.text('Perbarui'), findsOneWidget);
  });
}
