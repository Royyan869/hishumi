// ONBOARDING (WELCOME + SPLASH) — NEGATIVE CONTRACT.
//
// Scope 4 batch: onboarding. These surfaces own UI copy through the
// localization catalog only. This gate fails if a migrated literal returns, or
// if a catalog key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/user/preference/onboarding/presentation/screens/welcome_screen.dart',
  'lib/domains/user/preference/onboarding/presentation/screens/splash_screen.dart',
];

const _forbiddenLiterals = <String>[
  "'Tekan sekali lagi untuk keluar'",
  "'Home'",
  "'Change Theme'",
  "'HiShumi'",
  "'Indonesian Koi",
  "'Social commerce platform for",
  "'Join Now'",
  "'Already have an account? Sign In'",
  "'From koi lovers, for koi lovers'",
  "'Komunitas Koi Indonesia'",
  "'Memuat aplikasi...'",
  "'Server Tidak Bisa Dijangkau'",
  "'Gagal Memuat Data'",
  "'Tidak bisa terhubung ke server HiShumi",
  "'Coba Lagi'",
  "'Keluar'",
];

const _keys = <String>[
  'welcomeTitle',
  'welcomeSubtitle',
  'joinNow',
  'welcomeSignInCta',
  'welcomeFooter',
  'changeTheme',
  'pressBackAgainToExit',
  'splashTagline',
  'splashLoading',
  'splashServerUnreachableTitle',
  'splashServerUnreachableBody',
  'splashBackendFailureTitle',
];

void main() {
  test('onboarding surfaces own no hardcoded UI copy', () {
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

  test('every onboarding key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
