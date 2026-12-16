import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _SignUpReadinessController extends AuthController {
  @override
  AuthState build() => const AuthState.unauthenticated();
}

Future<void> _pumpSignUp(WidgetTester tester) async {
  tester.view.physicalSize = const Size(1080, 2400);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(_SignUpReadinessController.new),
      ],
      child: MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const SignUpScreen(),
      ),
    ),
  );
  await tester.pump();
}

Future<void> _fillCommonExceptEmail(WidgetTester tester) async {
  final fields = find.byType(TextFormField);
  await tester.enterText(fields.at(0), 'valid_user');
  await tester.pump();
  await tester.enterText(fields.at(2), 'Password1');
  await tester.pump();
  await tester.enterText(fields.at(3), 'Password1');
  await tester.pump();
}

bool _createAccountEnabled(WidgetTester tester) {
  final button = tester.widget<ElevatedButton>(
    find.widgetWithText(ElevatedButton, 'Buat Akun'),
  );
  return button.onPressed != null;
}

void main() {
  testWidgets(
    'confirm-password completion enables Create Account immediately',
    (tester) async {
      await _pumpSignUp(tester);
      final fields = find.byType(TextFormField);

      await tester.enterText(fields.at(0), 'valid_user');
      await tester.pump();
      await tester.enterText(fields.at(1), 'user@example.com');
      await tester.pump();
      await tester.enterText(fields.at(2), 'Password1');
      await tester.pump();

      await tester.ensureVisible(find.byType(Checkbox));
      await tester.tap(find.byType(Checkbox));
      await tester.pump();
      expect(_createAccountEnabled(tester), isFalse);

      // Confirm-password is the LAST field completed. Its change must rebuild
      // the parent readiness state immediately.
      await tester.enterText(fields.at(3), 'Password1');
      await tester.pump();
      expect(_createAccountEnabled(tester), isTrue);
    },
  );

  testWidgets('email completion enables Create Account immediately', (
    tester,
  ) async {
    await _pumpSignUp(tester);
    final fields = find.byType(TextFormField);

    await _fillCommonExceptEmail(tester);
    await tester.ensureVisible(find.byType(Checkbox));
    await tester.tap(find.byType(Checkbox));
    await tester.pump();
    expect(_createAccountEnabled(tester), isFalse);

    // Email is the LAST field completed.
    await tester.enterText(fields.at(1), 'user@example.com');
    await tester.pump();
    expect(_createAccountEnabled(tester), isTrue);
  });

  testWidgets('mismatched confirmation keeps Create Account disabled', (
    tester,
  ) async {
    await _pumpSignUp(tester);
    final fields = find.byType(TextFormField);

    await tester.enterText(fields.at(0), 'valid_user');
    await tester.pump();
    await tester.enterText(fields.at(1), 'user@example.com');
    await tester.pump();
    await tester.enterText(fields.at(2), 'Password1');
    await tester.pump();
    await tester.ensureVisible(find.byType(Checkbox));
    await tester.tap(find.byType(Checkbox));
    await tester.pump();
    await tester.enterText(fields.at(3), 'Password2');
    await tester.pump();

    expect(_createAccountEnabled(tester), isFalse);
  });
}
