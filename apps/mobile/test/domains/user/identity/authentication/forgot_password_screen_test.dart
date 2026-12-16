import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _FakeForgotPasswordController extends AuthController {
  _FakeForgotPasswordController({required this.onReset});

  final Future<bool> Function(String email) onReset;
  final List<String> calls = <String>[];

  @override
  AuthState build() => const AuthState.unauthenticated();

  @override
  Future<bool> resetPassword({required String email}) {
    calls.add(email);
    return onReset(email);
  }
}

Widget _app(_FakeForgotPasswordController controller) {
  return ProviderScope(
    overrides: [authControllerProvider.overrideWith(() => controller)],
    child: MaterialApp(
      theme: AppTheme.lightTheme,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: const ForgotPasswordScreen(),
    ),
  );
}

ElevatedButton _sendButton(WidgetTester tester) {
  return tester.widget<ElevatedButton>(
    find.widgetWithText(ElevatedButton, 'Kirim Email Reset'),
  );
}

void main() {
  testWidgets('CTA readiness follows canonical email validity', (tester) async {
    final controller = _FakeForgotPasswordController(
      onReset: (_) async => true,
    );
    await tester.pumpWidget(_app(controller));
    await tester.pump();

    expect(_sendButton(tester).onPressed, isNull);

    await tester.enterText(find.byType(TextField).first, 'not-an-email');
    await tester.pump();
    expect(_sendButton(tester).onPressed, isNull);

    await tester.enterText(find.byType(TextField).first, 'user@example.com');
    await tester.pump();
    expect(_sendButton(tester).onPressed, isNotNull);
  });

  testWidgets('invalid email cannot submit and sends no reset request', (
    tester,
  ) async {
    final controller = _FakeForgotPasswordController(
      onReset: (_) async => true,
    );
    await tester.pumpWidget(_app(controller));
    await tester.pump();

    await tester.enterText(find.byType(TextField).first, 'invalid');
    await tester.pump();
    await tester.tap(find.widgetWithText(ElevatedButton, 'Kirim Email Reset'));
    await tester.pump();

    expect(controller.calls, isEmpty);
    expect(find.text('Kirim Email Reset'), findsOneWidget);
  });

  testWidgets(
    'valid submit normalizes email, shows loading, and blocks repeat',
    (tester) async {
      final gate = Completer<bool>();
      final controller = _FakeForgotPasswordController(
        onReset: (_) => gate.future,
      );
      await tester.pumpWidget(_app(controller));
      await tester.pump();

      await tester.enterText(
        find.byType(TextField).first,
        '  user@example.com  ',
      );
      await tester.pump();
      await tester.tap(
        find.widgetWithText(ElevatedButton, 'Kirim Email Reset'),
      );
      await tester.pump();

      expect(controller.calls, ['user@example.com']);
      expect(find.text('Kirim Email Reset'), findsNothing);
      expect(find.byType(CircularProgressIndicator), findsWidgets);

      gate.complete(true);
      await tester.pumpAndSettle();
      expect(find.text('Email Terkirim!'), findsOneWidget);
      expect(find.text('Kirim Ulang Email'), findsOneWidget);
    },
  );

  testWidgets('success exposes resend and returns to the form', (tester) async {
    final controller = _FakeForgotPasswordController(
      onReset: (_) async => true,
    );
    await tester.pumpWidget(_app(controller));
    await tester.pump();

    await tester.enterText(find.byType(TextField).first, 'user@example.com');
    await tester.pump();
    await tester.tap(find.widgetWithText(ElevatedButton, 'Kirim Email Reset'));
    await tester.pumpAndSettle();

    expect(find.text('Email Terkirim!'), findsOneWidget);
    await tester.tap(find.text('Kirim Ulang Email'));
    await tester.pumpAndSettle();

    expect(find.text('Kirim Email Reset'), findsOneWidget);
    final field = tester.widget<TextField>(find.byType(TextField).first);
    expect(field.controller?.text, 'user@example.com');
  });

  testWidgets('Firebase failure is visible and offers retry, never success', (
    tester,
  ) async {
    final controller = _FakeForgotPasswordController(
      onReset: (_) async => false,
    );
    await tester.pumpWidget(_app(controller));
    await tester.pump();

    await tester.enterText(find.byType(TextField).first, 'user@example.com');
    await tester.pump();
    await tester.tap(find.widgetWithText(ElevatedButton, 'Kirim Email Reset'));
    await tester.pumpAndSettle();

    expect(find.text('Email Terkirim!'), findsNothing);
    expect(find.text('Gagal mengirim email reset kata sandi.'), findsOneWidget);
    expect(find.text('Coba Lagi'), findsOneWidget);

    await tester.tap(find.text('Coba Lagi'));
    await tester.pumpAndSettle();
    expect(find.text('Kirim Email Reset'), findsOneWidget);
  });
}
