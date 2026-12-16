// AUTH ENTRY (SIGN IN + FORGOT PASSWORD + SHARED AUTH WIDGETS) — NEGATIVE CONTRACT.
//
// Scope 4 batch 2a. These surfaces own UI copy through the localization catalog
// only. This gate fails if a migrated literal returns, or if a catalog key
// disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/user/identity/authentication/presentation/screens/sign_in_screen.dart',
  'lib/domains/user/identity/authentication/presentation/screens/forgot_password_screen.dart',
  'lib/domains/user/identity/authentication/presentation/shared/widgets/auth_state_view.dart',
  'lib/domains/user/identity/authentication/presentation/shared/widgets/auth_password_field.dart',
];

const _forbiddenLiterals = <String>[
  "'Welcome Back'",
  "'Sign in to your HiShumi account'",
  "'Remember me'",
  "'Forgot password?'",
  "'Sign In'",
  "'or'",
  "'Sign in with Google'",
  '"Don\'t have an account? "',
  "'Sign Up'",
  "'Password is required'",
  "'Invalid Email or Password!'",
  "'Email not registered. Please sign up first.'",
  "'Wrong password. Please check your password again.'",
  "'Invalid email format. Example: name@email.com'",
  "'Your account has been disabled. Please contact support.'",
  "'Too many login attempts. Please try again later.'",
  "'Login failed. Please check your credentials and try again.'",
  "'Cannot reach the server. Please check your connection and try again.'",
  "'Email Sent!'",
  "'Forgot Password?'",
  "'Click the link in the email to reset your password.'",
  "'Enter your email to receive a password reset link'",
  "'Password reset email has been sent!",
  "'Failed to send password reset email.'",
  "'Send Reset Email'",
  "'Resend Email'",
  "'Back to '",
  "'Please wait...'",
  "'Try Again'",
  "'Kata Sandi'",
  "'Masukkan kata sandi'",
  "'Konfirmasi Kata Sandi'",
  "'Masukkan ulang kata sandi'",
  "'Sembunyikan kata sandi'",
  "'Tampilkan kata sandi'",
  "'Passwords match'",
  "'Passwords do not match'",
  "'Tutup'",
];

const _keys = <String>[
  'welcomeBack',
  'signInSubtitle',
  'rememberMe',
  'forgotPassword',
  'signInAction',
  'authOrDivider',
  'signInWithGoogle',
  'dontHaveAccount',
  'signUpAction',
  'passwordRequired',
  'authInvalidCredentials',
  'authUserNotFound',
  'authWrongPassword',
  'authInvalidEmailFormat',
  'authUserDisabled',
  'authTooManyRequests',
  'authLoginFailed',
  'authServerUnavailable',
  'emailSentTitle',
  'forgotPasswordTitle',
  'resetEmailSentSubtitle',
  'forgotPasswordSubtitle',
  'passwordResetEmailSent',
  'passwordResetEmailFailed',
  'sendResetEmail',
  'resendEmail',
  'backToPrefix',
  'pleaseWait',
  'tryAgain',
  'authPasswordLabel',
  'authPasswordHint',
  'authConfirmPasswordLabel',
  'authConfirmPasswordHint',
  'hidePassword',
  'showPassword',
  'passwordsMatch',
  'passwordsDoNotMatch',
];

void main() {
  test('auth entry surfaces own no hardcoded UI copy', () {
    final offenders = <String>[];
    for (final path in _files) {
      final source = File(path).readAsStringSync();
      for (final literal in _forbiddenLiterals) {
        if (source.contains(literal)) {
          offenders.add('$path: $literal');
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason: 'move this copy into the l10n catalog: $offenders',
    );
  });

  test('every auth entry key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
