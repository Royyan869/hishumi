// PROFILE BATCH 3B-1 (BLOCKED USERS + PHONE VERIFICATION) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String, List<String>>{
  'lib/domains/user/profile/presentation/screens/blocked_users_screen.dart': [
    "'Blocked Users'",
    "'Please login to view blocked users'",
    "'Failed to load blocked users'",
    "'No Blocked Users'",
    "'Unblock User'",
    "'Are you sure you want to unblock @",
    "'Blokir pengguna dibuka'",
    "'Aksi belum berhasil. Coba lagi.'",
  ],
  'lib/domains/user/profile/presentation/widgets/phone_verification_dialog.dart':
      [
        "'OTP code resent successfully'",
        "'Phone Number Verification'",
        "'Nomor sudah terverifikasi di server, tetapi profil belum dapat '",
      ],
  'lib/domains/user/profile/presentation/widgets/phone_verification/verification_header.dart':
      [
        "'Enter the 6-digit code sent to you'",
        "'We will send a verification code via SMS'",
        "'Test mode: OTP code = 123456'",
      ],
  'lib/domains/user/profile/presentation/widgets/phone_verification/verification_action_buttons.dart':
      ["'Send OTP'", "'Cancel'"],
  'lib/domains/user/profile/presentation/widgets/phone_verification/otp_input_field.dart':
      ["'Tidak terima?'", "'Sending...'", "'Resend'"],
  'lib/domains/user/profile/presentation/widgets/phone_verification/otp_loading_state.dart':
      ["'Sending OTP code...'"],
};

const _keys = <String>[
  'phoneOtpResent',
  'phoneProfileRefreshFailed',
  'phoneVerificationTitle',
  'phoneEnterCode',
  'phoneCodeSentHint',
  'phoneTestMode',
  'phoneSendOtp',
  'phoneDidntReceive',
  'phoneResendCountdown',
  'phoneSending',
  'phoneResend',
  'phoneSendingOtp',
  'blockedLoginRequired',
  'blockedLoadFailed',
  'blockedEmptyTitle',
  'blockedEmptyBody',
  'blockedUnblockTitle',
  'blockedUnblockMessage',
  'blockedUnblockConfirm',
  'blockedUnblocked',
  'blockedActionFailed',
  'blockedSince',
];

void main() {
  test('blocked/phone surfaces own no hardcoded UI copy', () {
    final offenders = <String>[];
    for (final entry in _files.entries) {
      final source = File(entry.key).readAsStringSync();
      for (final literal in entry.value) {
        if (source.contains(literal)) {
          offenders.add('${entry.key}: $literal');
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason: 'move this copy into the l10n catalog: $offenders',
    );
  });

  test('every blocked/phone key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
