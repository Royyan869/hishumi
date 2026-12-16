// CATALOG BATCH 2A (AUCTION TIMING AUTHORITY + RELIST + WHEEL PICKER) —
// NEGATIVE CONTRACT.
//
// `AuctionTimingRules` is a domain authority: it returns TYPED issues and owns
// no user-facing copy. Copy is resolved in presentation through the catalog.
// This gate fails if Indonesian copy returns to the domain, if a migrated
// literal returns to the presentation surfaces, or if a key disappears.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _timingRules =
    'lib/domains/commerce/catalog/auction/domain/auction_timing_rules.dart';

const _files = <String>[
  'lib/domains/commerce/catalog/auction/presentation/screens/seller_auction_relist_screen.dart',
  'lib/domains/commerce/catalog/auction/presentation/widgets/auction_wheel_time_picker.dart',
];

const _forbiddenLiterals = <String>[
  // Wheel picker
  "'Pilih Waktu (WIB)'",
  "'Batal'",
  "'Simpan'",
  "'Durasi: '",
  // Relist screen
  "'Relist Lelang'",
  "'Relist = publish ulang dengan jadwal dan harga baru. '",
  "'Judul'",
  "'Judul wajib diisi'",
  "'Judul maksimal 200 karakter'",
  "'Deskripsi'",
  "'Deskripsi maksimal 5000 karakter'",
  "'Gagal memuat daftar varietas. Periksa koneksi lalu coba lagi.'",
  "'Harga Awal'",
  "'Harga awal wajib diisi'",
  "'Harga awal harus berupa angka'",
  "'Kenaikan Bid'",
  "'Kenaikan bid wajib diisi'",
  "'Kenaikan bid harus berupa angka'",
  "'Harga Beli Sekarang'",
  "'Buy now price harus berupa angka'",
  "'Buy now price harus berupa angka bila diisi.'",
  "'Buy now minimal harga awal + 1x kenaikan bid.'",
  "'Mulai Sekarang'",
  "'Jadwalkan'",
  "'Pilih waktu mulai (WIB)'",
  "'Mulai: '",
  "'Pilih waktu berakhir (WIB)'",
  "'Berakhir: '",
  "'Relist & Tayangkan'",
  "'Lelang ini tidak bisa direlist.'",
  "'Harga awal dan kenaikan bid harus berupa angka.'",
  "'Pilih waktu berakhir lelang.'",
];

const _domainForbidden = <String>[
  // The domain authority must never carry display copy.
  'Pilih waktu mulai lelang.',
  'Waktu mulai harus di masa depan.',
  'Waktu mulai tidak boleh lebih dari 30 hari dari sekarang.',
  'Waktu berakhir harus setelah waktu mulai.',
  'Durasi lelang minimal 1 menit.',
  'Durasi lelang maksimal 4 hari.',
  ' hari ',
  ' jam ',
  ' menit ',
  'l10n',
];

const _keys = <String>[
  'auctionDurationPreview',
  'auctionEndTimeHint',
  'auctionTimingStartMissing',
  'auctionTimingStartNotFuture',
  'auctionTimingStartBeyondHorizon',
  'auctionTimingEndNotAfterStart',
  'auctionTimingDurationTooShort',
  'auctionTimingDurationTooLong',
  'auctionDurationDaysHours',
  'auctionDurationHoursMinutes',
  'auctionDurationMinutes',
  'auctionTimePickerTitle',
  'auctionRelistAppBar',
  'auctionRelistIntro',
  'auctionRelistOpeningBidInvalid',
  'auctionRelistBuyNowInvalid',
  'auctionRelistFailed',
  'auctionRelistOpeningBidNumber',
  'auctionRelistBidIncrementNumber',
  'auctionRelistBuyNowNumber',
  'auctionRelistStartPlaceholder',
  'auctionRelistStartSelected',
  'auctionRelistEndPlaceholder',
  'auctionRelistEndSelected',
  'auctionRelistSubmit',
];

void main() {
  test('auction timing domain owns typed issues, never display copy', () {
    final source = File(_timingRules).readAsStringSync();
    expect(source, contains('enum AuctionTimingIssue'));
    expect(source, contains('AuctionTimingIssue? validateEnd('));
    expect(source, contains('AuctionTimingIssue? validateScheduledStart('));
    expect(source, isNot(contains('formatDuration')));
    for (final literal in _domainForbidden) {
      expect(
        source,
        isNot(contains(literal)),
        reason: 'domain copy leaked into auction_timing_rules.dart: $literal',
      );
    }
  });

  test('auction timing presentation surfaces own no hardcoded UI copy', () {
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

  test('every auction timing key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
