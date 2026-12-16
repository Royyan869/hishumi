// PROFILE BATCH 3B-4 (BANK ACCOUNT SCREEN + ADD/EDIT DIALOG) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _screen =
    'lib/domains/user/profile/presentation/screens/bank_account_screen.dart';
const _dialog =
    'lib/domains/user/profile/presentation/widgets/'
    'add_edit_bank_account_dialog.dart';
const _card =
    'lib/domains/user/profile/presentation/widgets/bank_account_card_widget.dart';
const _empty =
    'lib/domains/user/profile/presentation/widgets/'
    'bank_account_empty_state_widget.dart';

const _files = <String, List<String>>{
  _screen: [
    "'Bank Accounts'",
    "'Please login to continue'",
    "'Failed to load bank accounts'",
    "'Error: ",
    "'Your Bank Accounts'",
    "'Add Another Account'",
    "'Delete Bank Account'",
    "'Are you sure you want to delete this bank account?",
    "'Delete'",
    "'Cancel'",
    "'Rekening bank berhasil dihapus'",
    "'Gagal menghapus rekening'",
    "'Rekening ini sudah menjadi utama'",
    "'Rekening utama diperbarui'",
    "'Gagal menetapkan rekening utama'",
  ],
  _dialog: [
    "'Edit Bank Account'",
    "'Add Bank Account'",
    "'Nomor Rekening'",
    "'Masukkan nomor rekening'",
    "'Nomor rekening wajib diisi'",
    "'Nomor rekening minimal 8 digit'",
    "'Nama Pemilik Rekening'",
    "'Masukkan nama pemilik rekening'",
    "'Nama pemilik rekening wajib diisi'",
    "'Nama minimal 3 karakter'",
    "'Batal'",
    "'Perbarui'",
    "'Tambah Rekening'",
    "'Bank'",
    "'Pilih bank'",
    "'Bank wajib dipilih'",
    "'Bank account added successfully'",
    "'Bank account updated successfully'",
    "'Gagal menyimpan rekening'",
  ],
  _card: [
    "'Rekening Utama'",
    "'Aktif'",
    "'Dihapus'",
    "'Account Number'",
    "'Account Holder'",
    "'Set as Primary'",
    "'Edit'",
    "'Delete'",
  ],
  _empty: [
    "'No Bank Account Yet'",
    "'Add your bank account to receive payments from your sales.'",
    "'Add Bank Account'",
    "'Your bank account information is encrypted and secure.'",
  ],
};

const _keys = <String>[
  'bankPrimaryAccount',
  'bankActive',
  'bankDeleted',
  'bankAccountNumber',
  'bankAccountHolder',
  'bankSetPrimary',
  'bankEdit',
  'bankEmptyTitle',
  'bankEmptyBody',
  'bankSecureNote',
  'bankAccountsTitle',
  'bankLoginRequired',
  'bankLoadFailed',
  'bankSectionTitle',
  'bankAddAnother',
  'bankDeleteTitle',
  'bankDeleteMessage',
  'bankDeletedSuccess',
  'bankDeleteFailed',
  'bankAlreadyPrimary',
  'bankPrimaryUpdated',
  'bankPrimaryFailed',
  'bankEditTitle',
  'bankAccountNumberHint',
  'bankAccountNumberRequired',
  'bankAccountNumberMin',
  'bankAccountHolderLabel',
  'bankAccountHolderHint',
  'bankAccountHolderRequired',
  'bankAccountHolderMin',
  'bankUpdateAction',
  'bankAddConfirm',
  'bankLabel',
  'bankSelectHint',
  'bankRequired',
  'bankAddedSuccess',
  'bankUpdatedSuccess',
  'bankSaveFailed',
];

const _reusedKeys = <String>[
  'cancel',
  'bankDelete',
  'bankAdd',
  'accountNumber',
];

void main() {
  test('bank surfaces own no hardcoded UI copy', () {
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

  test('bank surfaces resolve copy through the catalog', () {
    for (final path in [_screen, _dialog, _card, _empty]) {
      expect(
        File(path).readAsStringSync(),
        contains('.l10n'),
        reason: '$path must read copy from context.l10n',
      );
    }
  });

  test('bank names stay canonical proper nouns', () {
    final source = File(_dialog).readAsStringSync();
    for (final bank in const [
      'Bank Central Asia (BCA)',
      'Bank Mandiri',
      'Bank Rakyat Indonesia (BRI)',
      'Bank Syariah Indonesia (BSI)',
    ]) {
      expect(
        source.contains("'$bank'"),
        isTrue,
        reason: 'bank institution names must not be translated: $bank',
      );
    }
  });

  test('every bank key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in [..._keys, ..._reusedKeys]) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
