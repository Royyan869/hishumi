// GLOBAL IDENTITY VERIFICATION SCREEN — NEGATIVE CONTRACT.
//
// This surface owns UI copy through the localization
// catalog only. This gate fails if a migrated literal returns, or if a catalog
// key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/user/identity/verification/presentation/screens/user_verification_screen.dart',
];

const _forbiddenLiterals = <String>[
  "'Verifikasi Penjual'",
  "'Login Diperlukan'",
  "'Silakan login untuk verifikasi penjual'",
  "'Terverifikasi'",
  "'Akun penjual Anda telah diverifikasi. Anda dapat melakukan penarikan dana.'",
  "'Menunggu Verifikasi'",
  "'Dokumen Anda sedang ditinjau oleh tim kami.",
  "'Admin meminta penyesuaian dokumen. Periksa catatan dan ajukan kembali.'",
  "'Mohon periksa dokumen Anda dan ajukan kembali.",
  "'Dalam Investigasi'",
  "'Verifikasi Anda sedang dalam proses investigasi.",
  "'Verifikasi penjual Anda ditangguhkan oleh admin. Penjualan dan penarikan dana tidak tersedia.",
  "'Verifikasi penjual Anda telah dicabut secara permanen.",
  "'Belum Diverifikasi'",
  "'Verifikasi diperlukan untuk dapat menarik dana dari penjualan.'",
  "'Alasan: ",
  "'Dapatkan Bantuan'",
  "'Status Verifikasi Belum Tersedia'",
  "'Memeriksa Status Verifikasi'",
  "'Status verifikasi belum dapat dimuat. Periksa koneksi Anda lalu coba lagi.'",
  "'Sedang memeriksa status verifikasi Anda.'",
  "'Coba Lagi'",
  "'Dokumen yang Diperlukan'",
  "'Foto KTP'",
  "'Pastikan semua informasi terbaca jelas'",
  "'Foto Selfie'",
  "'Selfie memegang KTP di depan wajah'",
  "'Nama Lengkap'",
  "'Sesuai dengan KTP'",
  "'NIK'",
  "'Nomor identitas 16 digit'",
  "'Informasi Pribadi'",
  "'Nama lengkap wajib diisi'",
  "'Nama lengkap minimal 3 karakter'",
  "'16 digit nomor identitas'",
  "'NIK wajib diisi'",
  "'NIK harus 16 digit angka'",
  "'Tap untuk ambil foto KTP'",
  "'Pastikan terbaca dengan jelas'",
  "'Foto Selfie dengan KTP'",
  "'Pegang KTP di depan wajah",
  "'Tap untuk ambil foto selfie'",
  "'Memproses...'",
  "'Ajukan Verifikasi'",
  "'Dokumen Terupload'",
  "'Silakan ambil foto KTP'",
  "'Silakan ambil foto selfie dengan KTP'",
  "'Verifikasi berhasil dikirim'",
  "'Terjadi kesalahan. Coba lagi.'",
  "'Verifikasi email kamu diperlukan sebelum mengajukan verifikasi penjual.'",
  "'Akun Ditangguhkan'",
  "'Akun Anda sedang ditangguhkan.",
  "'Akun Diblokir'",
  "'Akun Anda telah diblokir dan tidak dapat mengajukan verifikasi.'",
  "'Gagal mengirim verifikasi'",
  "'Tutup'",
  "'Bantuan Verifikasi'",
  "'Verifikasi Anda ditolak. Pilih opsi di bawah:'",
  "'• Pastikan KTP terbaca jelas'",
  "'• Nama harus sesuai dengan KTP'",
  "'• NIK harus 16 digit'",
  "'Lihat Panduan'",
  "'Hubungi Support'",
  // Document type/status labels now resolve through the catalog.
  "'Menunggu Review'",
  "'Belum Diajukan'",
  "'Disetujui'",
  "'Ditolak'",
  "'Ditangguhkan'",
  "'Dicabut'",
];

const _keys = <String>[
  'verificationAppBarTitle',
  'verificationLoginRequiredBody',
  'verificationBadgeApproved',
  'verificationBannerApproved',
  'verificationBadgePending',
  'verificationBannerPending',
  'verificationBannerResubmit',
  'verificationBannerRejected',
  'verificationBadgeInvestigation',
  'verificationBannerInvestigation',
  'verificationBannerSuspended',
  'verificationBannerRevoked',
  'verificationBadgeNotSubmitted',
  'verificationBannerNotSubmitted',
  'verificationRejectionReason',
  'verificationGetHelp',
  'verificationUnavailableTitle',
  'verificationCheckingStatusTitle',
  'verificationCheckingStatusBody',
  'verificationRequiredDocsTitle',
  'verificationKtpPhoto',
  'verificationKtpHint',
  'verificationSelfiePhoto',
  'verificationSelfieHint',
  'verificationFullName',
  'verificationAsOnKtp',
  'verificationNik',
  'verificationNikDesc',
  'verificationPersonalInfoTitle',
  'verificationNameRequired',
  'verificationNameMinLength',
  'verificationNikHint',
  'verificationNikRequired',
  'verificationNikInvalid',
  'verificationKtpCaptureTitle',
  'verificationKtpCaptureHint',
  'verificationSelfieSectionTitle',
  'verificationSelfieInstruction',
  'verificationSelfieCaptureTitle',
  'verificationProcessing',
  'verificationSubmitAction',
  'verificationUploadedDocsTitle',
  'verificationKtpRequired',
  'verificationSelfieRequired',
  'verificationSubmitSuccess',
  'verificationGenericError',
  'verificationEmailRequired',
  'verificationAccountSuspendedTitle',
  'verificationAccountSuspendedBody',
  'verificationAccountBannedTitle',
  'verificationAccountBannedBody',
  'verificationSubmitFailed',
  'verificationHelpTitle',
  'verificationHelpBody',
  'verificationHelpTipKtp',
  'verificationHelpTipName',
  'verificationHelpTipNik',
  'verificationSeeGuide',
];

void main() {
  test('identity verification surface owns no hardcoded UI copy', () {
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

  test('every identity verification key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
