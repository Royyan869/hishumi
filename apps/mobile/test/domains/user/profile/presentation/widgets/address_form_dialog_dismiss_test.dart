// AddressFormDialog dismissal-protection contract.
//
// Proves that the sheet cannot be dismissed while the save operation is in
// flight, so the success/error feedback always reaches the user:
// - X button is tappable when idle (closes the sheet).
// - X button is disabled while a save is in flight.
// - PopScope blocks system back while a save is in flight.
// - Validation error keeps the sheet open.
// - Sheet is not dismissible by swipe or barrier (isDismissible/enableDrag).
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/address_form_dialog.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/providers/authenticated_account_provider.dart';
import 'package:hishumi/shared/providers/wilayah_provider_simple.dart';

AuthUser _user() => AuthUser(
  id: 'user-1',
  createdAt: DateTime.utc(2026, 8, 1),
  updatedAt: DateTime.utc(2026, 8, 1),
  email: 'test@example.com',
  username: 'tester',
  phoneNumber: '+6281234567890',
  isEmailVerified: true,
  roles: const [],
  provider: AuthProvider.email,
);

Widget _host() => ProviderScope(
  overrides: [
    authenticatedUserProvider.overrideWithValue(_user()),
    provincesProvider.overrideWith(
      (ref) async => <Province>[const Province(id: '31', name: 'DKI Jakarta')],
    ),
  ],
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(
      body: Center(
        child: Builder(
          builder: (BuildContext context) => ElevatedButton(
            onPressed: () => AddressFormDialog.show(context),
            child: const Text('open'),
          ),
        ),
      ),
    ),
  ),
);

Future<void> _openSheet(WidgetTester tester) async {
  await tester.pumpWidget(_host());
  await tester.pumpAndSettle();
  await tester.tap(find.text('open'));
  await tester.pumpAndSettle();
  expect(find.byType(AddressFormDialog), findsOneWidget);
}

void main() {
  group('AddressFormDialog dismissal protection', () {
    testWidgets('X button closes the sheet when idle', (tester) async {
      await _openSheet(tester);

      await tester.tap(find.byIcon(Icons.close));
      await tester.pumpAndSettle();

      expect(
        find.byType(AddressFormDialog),
        findsNothing,
        reason: 'X button must close the sheet when idle',
      );
    });

    testWidgets('validation error keeps the sheet open', (tester) async {
      await _openSheet(tester);

      // Tap Save without filling any field: the province null-check fires
      // first and shows an error. The sheet must stay open.
      await tester.tap(find.widgetWithText(ElevatedButton, 'Simpan Alamat'));
      await tester.pumpAndSettle();

      expect(
        find.byType(AddressFormDialog),
        findsOneWidget,
        reason: 'validation error must keep the sheet open',
      );
    });

    testWidgets('CTA button is enabled when idle', (tester) async {
      await _openSheet(tester);

      final ElevatedButton button = tester.widget<ElevatedButton>(
        find.widgetWithText(ElevatedButton, 'Simpan Alamat'),
      );
      expect(
        button.onPressed,
        isNotNull,
        reason: 'Save button must be enabled when idle',
      );
    });

    test(
      'source contract: X guarded by _isLoading, PopScope, non-dismissable',
      () {
        final String source = File(
          'lib/domains/user/profile/presentation/widgets/'
          'address_form_dialog.dart',
        ).readAsStringSync().replaceAll('\r\n', '\n');

        // X button lives in the base header's trailing slot and must be
        // gated by the submission lock published through the notifier.
        expect(
          source,
          contains('onPressed: loading'),
          reason: 'X button must be disabled while the save is in flight',
        );
        expect(
          source,
          contains('trailing:'),
          reason: 'the close action must ride the base header slot',
        );

        // PopScope must block system back during save.
        expect(
          source,
          contains('PopScope('),
          reason: 'PopScope must wrap the form',
        );
        expect(
          source,
          contains('canPop: !_isLoading'),
          reason: 'PopScope.canPop must be false during save',
        );

        // Sheet must not be dismissible by swipe or barrier.
        expect(
          source,
          contains('isDismissible: false'),
          reason: 'sheet must not be dismissible by barrier tap',
        );
        expect(
          source,
          contains('enableDrag: false'),
          reason: 'sheet must not be dismissible by drag',
        );

        // The success path uses a controlled pop(true).
        expect(
          source,
          contains('Navigator.of(context).pop(true)'),
          reason: 'success must close the sheet via pop(true)',
        );
      },
    );
  });
}
