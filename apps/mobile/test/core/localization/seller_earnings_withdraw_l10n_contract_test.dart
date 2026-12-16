// SELLER BATCH 1B (EARNINGS / WITHDRAW / PAYOUT VERIFICATION GATE) —
// NEGATIVE CONTRACT.
//
// Scope 4 seller batch 1b. These surfaces own UI copy through the
// localization catalog only. This gate fails if a migrated literal returns, or
// if a catalog key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/user/preference/seller/presentation/screens/seller_earnings_screen.dart',
  'lib/domains/user/preference/seller/presentation/widgets/withdraw_dialog.dart',
];

const _forbiddenLiterals = <String>[
  // Earnings screen
  "'User not authenticated'",
  "'Penghasilan'",
  "'Bantuan'",
  "'Gagal memuat penghasilan: ",
  "'Saldo Tersedia'",
  "'Siap ditarik'",
  "'Total Penghasilan'",
  "'Akumulasi sepanjang waktu'",
  "'Total Penarikan'",
  "'Berhasil ditarik'",
  "'Bank Account for Withdrawals'",
  "'Add or manage bank accounts used to receive payouts'",
  "'Tarik Dana'",
  "'Minimum penarikan Rp 10.000.",
  "'Error Loading Earnings'",
  "'Retry'",
  "'Permintaan pencairan dikirim. Menunggu verifikasi admin (1-3 hari kerja).'",
  "'Riwayat Penarikan'",
  "'Refresh'",
  "'Belum ada riwayat penarikan'",
  "'Gagal memuat riwayat penarikan'",
  "'Tentang Penghasilan & Penarikan'",
  "'Tutup'",
  "'Dana yang sudah jatuh tempo dan siap ditarik.'",
  "'Penarikan'",
  "'Minimum penarikan '",
  "' Biaya penarikan ",
  "'Bantuan Penarikan'",
  "'Cara menarik dana, solusi masalah pencairan, dan info batas minimum.'",
  "'Panduan Penarikan'",
  "'Hubungi Support'",
  // Withdrawal status labels
  "'Diajukan'",
  "'Diproses'",
  "'Disubmit'",
  "'Penyelesaian'",
  "'Selesai'",
  "'Gagal'",
  "'Gagal (Coba Lagi)'",
  "'Gagal Permanen'",
  "'Ditahan'",
  "'Tidak diketahui'",
  // Withdraw dialog
  "'Minimum Rp ",
  "'Exceeds available balance'",
  "'Maximum Rp ",
  "'Withdraw Funds'",
  "'Available Balance'",
  "'Withdrawal Amount'",
  "'Amount'",
  "'Bersihkan'",
  "'Jumlah withdrawal'",
  "'Biaya penarikan'",
  "'Jumlah diterima'",
  "'Total dipotong dari saldo'",
  "'Biaya penarikan ",
  "'Pencairan Dana'",
  "'Permintaan pencairan akan diproses secara manual.",
  "'Minimum pencairan: Rp ",
  "'Processing withdrawal...'",
  "'Permintaan pencairan berhasil dikirim. Menunggu proses verifikasi.'",
  "'Cancel'",
  "'Withdraw'",
  "'All'",
  // Payout verification gate
  "'Verifikasi Disetujui'",
  "'Verifikasi Diperlukan'",
  "'Verifikasi Sedang Ditinjau'",
  "'Perlu Pengajuan Ulang'",
  "'Verifikasi Ditolak'",
  "'Verifikasi Ditangguhkan'",
  "'Verifikasi Dicabut'",
  "'Akun Sedang Diinvestigasi'",
  "'Akun penjual Anda telah diverifikasi.'",
  "'Anda perlu melakukan verifikasi identitas sebelum dapat menarik dana.'",
  "'Dokumen verifikasi Anda sedang ditinjau.",
  "'Admin meminta penyesuaian dokumen. Mohon periksa dan ajukan kembali.'",
  "'Dokumen verifikasi Anda ditolak. Mohon periksa dan ajukan kembali.'",
  "'Verifikasi penjual Anda ditangguhkan oleh admin. Penarikan dana tidak tersedia.'",
  "'Verifikasi penjual Anda telah dicabut secara permanen. Penarikan dana tidak tersedia.'",
  "'Akun Anda sedang dalam proses investigasi.'",
  "'Verifikasi Anda sudah aktif. Silakan lanjutkan penarikan dana.'",
  "'Siapkan KTP dan foto selfie untuk verifikasi'",
  "'Status saat ini: menunggu review admin.'",
  "'Ajukan ulang dokumen yang diminta admin.'",
  "'Periksa dokumen lalu ajukan verifikasi kembali.'",
  "'Hubungi dukungan untuk informasi lebih lanjut.'",
  "'Verifikasi sedang ditinjau. Penarikan dana sementara tidak tersedia.'",
  "'Verifikasi Sekarang'",
  "'Ajukan Ulang'",
  "'Lihat Status'",
  "'Nanti'",
  "'Memeriksa Verifikasi'",
  "'Sedang memeriksa status verifikasi Anda. Mohon tunggu.'",
  "'Verifikasi Belum Dapat Diperiksa'",
  "'Status verifikasi belum dapat dimuat. Periksa koneksi Anda lalu coba lagi.'",
  "'Coba Lagi'",
];

const _keys = <String>[
  'sellerEarningsNotAuthenticated',
  'sellerEarningsTitle',
  'sellerHelpTooltip',
  'sellerEarningsLoadFailed',
  'sellerBalanceAvailableTitle',
  'sellerBalanceAvailableSubtitle',
  'sellerLifetimeEarningsTitle',
  'sellerLifetimeEarningsSubtitle',
  'sellerTotalWithdrawnTitle',
  'sellerTotalWithdrawnSubtitle',
  'sellerBankAccountCardTitle',
  'sellerBankAccountCardBody',
  'sellerWithdrawAction',
  'sellerMinWithdrawInfo',
  'sellerEarningsErrorTitle',
  'sellerWithdrawRequested',
  'sellerWithdrawalHistoryTitle',
  'refreshAction',
  'sellerWithdrawalEmpty',
  'sellerWithdrawalHistoryFailed',
  'withdrawalStatusRequested',
  'withdrawalStatusProcessing',
  'withdrawalStatusSubmitted',
  'withdrawalStatusSettling',
  'withdrawalStatusSettled',
  'withdrawalStatusFailed',
  'withdrawalStatusFailedRetryable',
  'withdrawalStatusFailedFinal',
  'withdrawalStatusPilotBlocked',
  'withdrawalStatusUnknown',
  'sellerEarningsInfoTitle',
  'sellerBalanceAvailableInfo',
  'sellerWithdrawalInfoTitle',
  'sellerWithdrawalInfoBody',
  'sellerWithdrawalFeeCopy',
  'sellerWithdrawalHelpTitle',
  'sellerWithdrawalHelpBody',
  'sellerWithdrawalGuideAction',
  'sellerWithdrawMinimumError',
  'sellerWithdrawExceedsBalance',
  'sellerWithdrawMaximumError',
  'sellerWithdrawDialogTitle',
  'sellerWithdrawAvailableLabel',
  'sellerWithdrawAmountTitle',
  'sellerWithdrawAmountLabel',
  'sellerClearAmountSemantic',
  'sellerWithdrawSummaryAmount',
  'sellerWithdrawSummaryFee',
  'sellerWithdrawSummaryNet',
  'sellerWithdrawSummaryDebit',
  'sellerWithdrawFeeNotice',
  'sellerPayoutInfoTitle',
  'sellerPayoutInfoBody',
  'sellerWithdrawMinimumInfo',
  'sellerWithdrawProcessing',
  'sellerWithdrawSuccess',
  'sellerWithdrawSubmit',
  'sellerWithdrawAllAmount',
  'verificationTitleApproved',
  'verificationTitleRequired',
  'verificationTitlePending',
  'verificationTitleResubmit',
  'verificationTitleRejected',
  'verificationTitleSuspended',
  'verificationTitleRevoked',
  'verificationTitleInvestigation',
  'verificationMessageApproved',
  'verificationMessageRequired',
  'verificationMessagePending',
  'verificationMessageResubmit',
  'verificationMessageRejected',
  'verificationMessageSuspended',
  'verificationMessageRevoked',
  'verificationMessageInvestigation',
  'verificationNoticeApproved',
  'verificationNoticeRequired',
  'verificationNoticePending',
  'verificationNoticeResubmit',
  'verificationNoticeRejected',
  'verificationNoticeContactSupport',
  'verificationNoticeInvestigation',
  'verificationActionVerify',
  'verificationActionResubmit',
  'verificationActionViewStatus',
  'verificationLater',
  'verificationCheckingTitle',
  'verificationCheckingBody',
  'verificationCheckFailedTitle',
  'verificationCheckFailedBody',
];

void main() {
  test('seller 1b surfaces own no hardcoded UI copy', () {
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

  test('every seller 1b key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
