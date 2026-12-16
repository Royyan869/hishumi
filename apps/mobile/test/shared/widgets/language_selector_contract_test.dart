import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/widgets/language_selector.dart';

class _GuestAuthController extends AuthController {
  @override
  AuthState build() => const AuthState.unauthenticated();

  @override
  bool get shouldInitializeAuthListener => false;
}

class _UserAuthController extends AuthController {
  _UserAuthController(this.userId);

  final String userId;

  @override
  AuthState build() => AuthState.authenticated(
        AuthUser(
          id: userId,
          createdAt: DateTime.utc(2026, 1, 1),
          updatedAt: DateTime.utc(2026, 1, 1),
          email: '$userId@example.com',
          username: 'user-$userId',
          isEmailVerified: true,
          roles: const [UserRole.user],
          provider: AuthProvider.email,
        ),
        emailVerified: true,
      );

  @override
  bool get shouldInitializeAuthListener => false;
}

Widget _app({AuthController Function()? authOverride}) {
  return ProviderScope(
    overrides: [
      if (authOverride != null)
        authControllerProvider.overrideWith(authOverride),
    ],
    child: Consumer(
      builder: (context, ref, _) {
        final locale = ref.watch(localizationControllerProvider);
        return MaterialApp(
          locale: locale,
          theme: AppTheme.lightTheme,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          home: const Scaffold(body: LanguageSelectorTile()),
        );
      },
    ),
  );
}

AuthController Function() _guestOverride() => _GuestAuthController.new;

void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues({});
  });

  testWidgets(
    'language selector starts in Indonesian and switches to English',
    (tester) async {
      await tester.pumpWidget(_app(authOverride: _guestOverride()));
      await tester.pumpAndSettle();

      // Indonesian is the first-run default regardless of device locale.
      expect(find.textContaining('Bahasa Indonesia'), findsOneWidget);
      expect(find.text('Bahasa'), findsOneWidget);

      await tester.tap(find.byType(LanguageSelectorTile));
      await tester.pumpAndSettle();

      expect(find.textContaining('English'), findsOneWidget);

      await tester.tap(find.textContaining('English'));
      await tester.pumpAndSettle();

      // The whole subtree re-renders with the English catalog.
      expect(find.text('Language'), findsOneWidget);
      expect(find.textContaining('English'), findsOneWidget);
    },
  );

  testWidgets('persisted choice is restored on next start', (tester) async {
    SharedPreferences.setMockInitialValues({'app_locale': 'en'});

    await tester.pumpWidget(_app(authOverride: _guestOverride()));
    await tester.pumpAndSettle();

    expect(find.text('Language'), findsOneWidget);
  });

  testWidgets('guest change records single-use anon intent', (tester) async {
    await tester.pumpWidget(_app(authOverride: _guestOverride()));
    await tester.pumpAndSettle();

    await tester.tap(find.byType(LanguageSelectorTile));
    await tester.pumpAndSettle();
    await tester.tap(find.textContaining('English'));
    await tester.pumpAndSettle();

    expect(await LocalePendingStore().readAnonymous(), 'en');
    expect(
      await LocalePendingStore().readPending('user-A'),
      isNull,
      reason: 'guest change must not write any account pending',
    );
  });

  testWidgets('authenticated change records owning pending only',
      (tester) async {
    await tester.pumpWidget(_app(
      authOverride: () => _UserAuthController('user-A'),
    ));
    await tester.pumpAndSettle();

    await tester.tap(find.byType(LanguageSelectorTile));
    await tester.pumpAndSettle();
    await tester.tap(find.textContaining('English'));
    await tester.pumpAndSettle();

    expect(await LocalePendingStore().readPending('user-A'), 'en');
    expect(await LocalePendingStore().readPending('user-B'), isNull);
    expect(await LocalePendingStore().readAnonymous(), isNull,
        reason: 'authenticated change must not write the anon slot');
  });
}
