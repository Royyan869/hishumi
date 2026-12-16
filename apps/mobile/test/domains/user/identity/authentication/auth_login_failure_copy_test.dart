// LOGIN FAILURE VISIBILITY + CLASSIFICATION.
//
// Locks the boundary between failure families on the Login surface:
//   - credential rejection   → canonical credential copy
//   - HTTP/business rejection → "login failed" (never "cannot reach server")
//   - transport/5xx          → "cannot reach server"
//
// Also proves the modern Firebase `invalid-credential` collapse is mapped to
// the canonical credential failure instead of falling through to `unknown`.

import 'package:firebase_auth/firebase_auth.dart' hide AuthProvider;
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/data/repositories/auth_core_repository.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/auth_failure.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _SeededAuthController extends AuthController {
  _SeededAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

class _ThrowingFirebaseAuth extends Fake implements FirebaseAuth {
  _ThrowingFirebaseAuth(this.thrown);

  final Object thrown;

  @override
  Future<UserCredential> signInWithEmailAndPassword({
    required String email,
    required String password,
  }) async {
    throw thrown;
  }
}

Future<void> _pumpSignIn(WidgetTester tester, AuthState state) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(() => _SeededAuthController(state)),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const SignInScreen(),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  group('Login failure copy separation', () {
    testWidgets('wrong credentials show the canonical credential message', (
      tester,
    ) async {
      await _pumpSignIn(
        tester,
        const AuthState.error(AuthFailure.invalidCredentials),
      );

      expect(find.text('Email atau kata sandi salah!'), findsOneWidget);
      expect(
        find.text(
          'Tidak dapat menghubungi server. Periksa koneksi Anda dan coba lagi.',
        ),
        findsNothing,
      );
    });

    testWidgets('backend business/HTTP rejection is not a connectivity error', (
      tester,
    ) async {
      await _pumpSignIn(tester, const AuthState.backendFailure());

      expect(
        find.text('Gagal masuk. Periksa kredensial Anda dan coba lagi.'),
        findsOneWidget,
      );
      expect(
        find.text(
          'Tidak dapat menghubungi server. Periksa koneksi Anda dan coba lagi.',
        ),
        findsNothing,
      );
    });

    testWidgets('transport/unavailable state shows the connectivity message', (
      tester,
    ) async {
      await _pumpSignIn(tester, const AuthState.backendUnavailable());

      expect(
        find.text(
          'Tidak dapat menghubungi server. Periksa koneksi Anda dan coba lagi.',
        ),
        findsOneWidget,
      );
    });
  });

  group('Registration failure copy separation', () {
    testWidgets('transport/unavailable shows connectivity, not identity', (
      tester,
    ) async {
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            authControllerProvider.overrideWith(
              () => _SeededAuthController(const AuthState.backendUnavailable()),
            ),
          ],
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: const SignUpScreen(),
          ),
        ),
      );
      await tester.pump();

      expect(
        find.text(
          'Tidak dapat menghubungi server. Periksa koneksi Anda dan coba lagi.',
        ),
        findsOneWidget,
      );
    });

    testWidgets('backend business rejection stays a login/server failure', (
      tester,
    ) async {
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            authControllerProvider.overrideWith(
              () => _SeededAuthController(const AuthState.backendFailure()),
            ),
          ],
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: const SignUpScreen(),
          ),
        ),
      );
      await tester.pump();

      expect(
        find.text('Gagal masuk. Periksa kredensial Anda dan coba lagi.'),
        findsOneWidget,
      );
      expect(
        find.text(
          'Tidak dapat menghubungi server. Periksa koneksi Anda dan coba lagi.',
        ),
        findsNothing,
      );
    });
  });

  group('Firebase credential rejection mapping', () {
    test(
      'invalid-credential maps to invalidCredentials (not unknown)',
      () async {
        final repository = AuthCoreRepository(
          firebaseAuth: _ThrowingFirebaseAuth(
            FirebaseAuthException(
              code: 'invalid-credential',
              message: 'The supplied auth credential is incorrect.',
            ),
          ),
        );

        final result = await repository.signInWithEmail(
          email: 'a@example.com',
          password: 'wrong',
        );

        expect(result.isError, isTrue);
        expect(result.error, AuthFailure.invalidCredentials.name);
      },
    );

    test(
      'legacy wrong-password/user-not-found codes keep their identity',
      () async {
        for (final entry in <String, AuthFailure>{
          'wrong-password': AuthFailure.wrongPassword,
          'user-not-found': AuthFailure.userNotFound,
        }.entries) {
          final repository = AuthCoreRepository(
            firebaseAuth: _ThrowingFirebaseAuth(
              FirebaseAuthException(code: entry.key, message: entry.key),
            ),
          );

          final result = await repository.signInWithEmail(
            email: 'a@example.com',
            password: 'wrong',
          );

          expect(result.error, entry.value.name, reason: entry.key);
        }
      },
    );
  });
}
