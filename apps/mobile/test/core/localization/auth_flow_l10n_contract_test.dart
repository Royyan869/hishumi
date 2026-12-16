// AUTH FLOW 2B (SIGN UP + VERIFY EMAIL + COMPLETE PROFILE + ACCOUNT RESTRICTED)
// — NEGATIVE CONTRACT.
//
// Scope 4 batch 2b. These surfaces own UI copy through the localization catalog
// only. This gate fails if a migrated literal returns, or if a catalog key
// disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/user/identity/authentication/presentation/screens/sign_up_screen.dart',
  'lib/domains/user/identity/authentication/presentation/screens/verify_email_screen.dart',
  'lib/domains/user/identity/authentication/presentation/screens/complete_profile_screen.dart',
  'lib/domains/user/identity/authentication/presentation/screens/account_restricted_screen.dart',
  'lib/domains/user/identity/authentication/presentation/widgets/username_field.dart',
];

const _forbiddenLiterals = <String>[
  "'Create Account'",
  "'Join our community today'",
  "'Create a strong password'",
  "'You must agree to Terms and Conditions'",
  "'I agree with '",
  "'Terms and Conditions'",
  "'Sign up with Google'",
  "'Already have an account? '",
  "'Akun dibuat! Email verifikasi terkirim.'",
  "'Registration failed. Please try again.'",
  "'Google sign up failed. Please try again.'",
  "'Username'",
  "'Pilih username unik'",
  "'Username tidak boleh kosong'",
  "'Username harus 3-30 karakter",
  "'Username unik untuk profil Anda'",
  "'Verifikasi Email'",
  "'Hampir selesai,",
  "'Kami mengirim tautan verifikasi",
  "'Saya Sudah Verifikasi'",
  "'Kirim Ulang dalam",
  "'Ganti Akun'",
  "'Email verifikasi telah dikirim ulang'",
  "'Gagal mengirim email verifikasi",
  "'Complete Your Profile'",
  "'Please choose a username to continue'",
  "'Complete Profile'",
  "'Signed in with: '",
  "'Username terlihat baik",
  "'Gunakan 3-30 karakter",
  "'Gagal melengkapi profil",
  "'Sign Out'",
  "'Akun Diblokir'",
  "'Akun Ditangguhkan'",
  "'Akun Anda telah diblokir",
  "'Akun Anda sedang ditangguhkan",
  "'Jika Anda merasa ini adalah kesalahan",
  "'Keluar'",
];

const _keys = <String>[
  'createAccount',
  'joinCommunityToday',
  'createStrongPassword',
  'mustAgreeTerms',
  'iAgreeWith',
  'termsAndConditions',
  'signUpWithGoogle',
  'alreadyHaveAccount',
  'registrationFailedTryAgain',
  'googleSignUpFailedTryAgain',
  'accountCreatedVerifyEmailSent',
  'usernameLabel',
  'usernameHint',
  'usernameRequired',
  'usernameFormatRule',
  'usernameHelper',
  'verifyEmailTitle',
  'verifyEmailBodyWithUsername',
  'verifyEmailBody',
  'iveVerified',
  'resendInCountdown',
  'switchAccount',
  'verificationEmailResent',
  'verificationEmailResendFailed',
  'completeYourProfile',
  'chooseUsernameToContinue',
  'completeProfileAction',
  'signedInWith',
  'usernameLooksGood',
  'usernameFormatHint',
  'completeProfileFailedTryAgain',
  'accountBannedTitle',
  'accountSuspendedTitle',
  'accountBannedBody',
  'accountSuspendedBody',
  'accountRestrictionSupportHint',
];

void main() {
  test('auth flow surfaces own no hardcoded UI copy', () {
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

  test('every auth flow key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
