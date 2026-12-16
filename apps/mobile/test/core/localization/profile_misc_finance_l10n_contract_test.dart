// PROFILE MISC + FINANCE PAYMENT BATCH — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _terms =
    'lib/domains/user/profile/presentation/screens/terms_of_service_screen.dart';
const _privacy =
    'lib/domains/user/profile/presentation/screens/privacy_policy_screen.dart';
const _qr =
    'lib/domains/user/profile/presentation/screens/profile_qr_screen.dart';
const _ktp =
    'lib/domains/user/profile/presentation/screens/ktp_camera_screen.dart';
const _selfie =
    'lib/domains/user/profile/presentation/screens/selfie_camera_screen.dart';
const _webview =
    'lib/domains/finance/transaction/payment/presentation/screens/'
    'payment_webview_screen.dart';

const _copyFiles = <String, List<String>>{
  _terms: [
    "'Terms of Service'",
    "'1. Acceptance of Terms'",
    "'2. Use License'",
    "'3. User Account'",
    "'4. User Post'",
    "'5. Prohibited Activities'",
    "'6. Transactions'",
    "'7. Payment Terms'",
    "'8. Seller Obligations'",
    "'9. Buyer Obligations'",
    "'10. Intellectual Property'",
    "'11. Limitation of Liability'",
    "'12. Changes to Terms'",
    "'13. Termination'",
    "'14. Governing Law'",
    "'15. Contact Information'",
    "'Agreement'",
    "'By accessing and using HiShumi, you accept and agree",
    "'Last updated: January 5, 2026'",
  ],
  _privacy: [
    "'Privacy Policy'",
    "'1. Information We Collect'",
    "'2. How We Use Your Information'",
    "'3. Information Sharing'",
    "'4. Data Security'",
    "'5. Data Retention'",
    "'6. Your Rights'",
    "'7. Cookies and Tracking'",
    "'8. Third-Party Services'",
    "'9. Children",
    "'10. International Data Transfers'",
    "'11. Changes to Privacy Policy'",
    "'12. Contact Us'",
    "'Your Privacy Matters'",
    "'HISHUMI respects your privacy",
  ],
  _qr: [
    "'My QR Code'",
    "'Please login to generate QR code'",
    "'Scan to visit my profile'",
    "'Saving...'",
    "'Save to Gallery'",
    "'Share'",
    "'Tips'",
    "'Print on business cards'",
    "'Display at your booth or farm'",
    "'Share on social media'",
    "'Storage permission required'",
    r"'QR Code saved to \$location'",
    "'Gagal menyimpan. Coba lagi.'",
    "'Gagal membagikan kode QR'",
  ],
  _ktp: [
    "'Camera access denied.",
    "'No camera available'",
    "'Failed to initialize camera: ",
    "'Gagal mengambil foto. Coba lagi.'",
    "'Tutup'",
    "'Matikan senter'",
    "'Nyalakan senter'",
    "'Posisikan KTP di dalam frame'",
    "'Pastikan semua bagian KTP terlihat jelas'",
  ],
  _selfie: [
    "'Camera access denied.",
    "'No camera available'",
    "'Failed to initialize camera: ",
    "'Gagal mengambil foto. Coba lagi.'",
    "'Pegang KTP'",
    "'Tutup'",
    "'Posisikan wajah di dalam lingkaran'",
    "'Pegang KTP di samping wajah Anda'",
  ],
  _webview: [
    "'Pembayaran'",
    "'Tutup'",
    "'aplikasi pembayaran'",
    r"'Aplikasi \$label akan dibuka",
  ],
};

const _keys = <String>[
  'termsTitle',
  'termsLastUpdated',
  'termsIntro',
  'termsAcceptanceTitle',
  'termsAcceptanceBody',
  'termsLicenseTitle',
  'termsLicenseBody',
  'termsAccountTitle',
  'termsAccountBody',
  'termsPostTitle',
  'termsPostBody',
  'termsProhibitedTitle',
  'termsProhibitedBody',
  'termsTransactionsTitle',
  'termsTransactionsBody',
  'termsPaymentTitle',
  'termsPaymentBody',
  'termsSellerObligationsTitle',
  'termsSellerObligationsBody',
  'termsBuyerObligationsTitle',
  'termsBuyerObligationsBody',
  'termsIntellectualPropertyTitle',
  'termsIntellectualPropertyBody',
  'termsLiabilityTitle',
  'termsLiabilityBody',
  'termsChangesTitle',
  'termsChangesBody',
  'termsTerminationTitle',
  'termsTerminationBody',
  'termsGoverningLawTitle',
  'termsGoverningLawBody',
  'termsContactTitle',
  'termsContactBody',
  'termsFooterTitle',
  'termsFooterBody',
  'privacyTitle',
  'privacyLastUpdated',
  'privacyIntro',
  'privacyCollectTitle',
  'privacyCollectBody',
  'privacyUseTitle',
  'privacyUseBody',
  'privacySharingTitle',
  'privacySharingBody',
  'privacySecurityTitle',
  'privacySecurityBody',
  'privacyRetentionTitle',
  'privacyRetentionBody',
  'privacyRightsTitle',
  'privacyRightsBody',
  'privacyCookiesTitle',
  'privacyCookiesBody',
  'privacyThirdPartyTitle',
  'privacyThirdPartyBody',
  'privacyChildrenTitle',
  'privacyChildrenBody',
  'privacyTransfersTitle',
  'privacyTransfersBody',
  'privacyChangesTitle',
  'privacyChangesBody',
  'privacyContactTitle',
  'privacyContactBody',
  'privacyFooterTitle',
  'privacyFooterBody',
  'qrTitle',
  'qrLoginRequired',
  'qrScanHint',
  'qrSaving',
  'qrSaveToGallery',
  'qrShare',
  'qrTipsTitle',
  'qrTipBusinessCard',
  'qrTipBooth',
  'qrTipSocialMedia',
  'qrStoragePermissionRequired',
  'qrSavedTo',
  'qrSaveFailed',
  'qrShareFailed',
  'qrShareText',
  'identityCameraAccessDenied',
  'identityCameraUnavailable',
  'identityCameraInitFailed',
  'identityCameraCaptureFailed',
  'identityFlashOffSemantic',
  'identityFlashOnSemantic',
  'ktpCameraInstruction',
  'ktpCameraInstructionDetail',
  'selfieHoldKtp',
  'selfieCameraInstruction',
  'selfieCameraInstructionDetail',
  'paymentWebviewTitle',
  'paymentWebviewGuidance',
  'paymentWebviewGenericApp',
];

const _reusedKeys = <String>['close'];

void main() {
  test('profile misc + finance surfaces own no hardcoded UI copy', () {
    final offenders = <String>[];
    for (final entry in _copyFiles.entries) {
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

  test('profile misc + finance surfaces resolve copy through the catalog', () {
    for (final path in _copyFiles.keys) {
      expect(
        File(path).readAsStringSync(),
        contains('l10n.'),
        reason: '$path must read copy from the l10n catalog',
      );
    }
  });

  test('legal documents keep their full section structure in the catalog', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    // Every numbered section of both legal documents must survive verbatim
    // (bullets and newlines included), not be flattened or dropped.
    // Titles follow the Batch 3C canonical redaction (see legal-parity).
    for (final section in const [
      '1. Penerimaan & Pencatatan Persetujuan',
      '15. Informasi Kontak',
      '1. Data yang Kami Kumpulkan',
      '12. Hubungi Kami',
    ]) {
      expect(id, contains(section), reason: 'missing legal section: $section');
    }
    expect(
      id,
      contains(r'\n• Memposting konten ilegal'),
      reason: 'bullet list lost',
    );
  });

  test('every batch key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    final missing = <String>[];
    for (final key in [..._keys, ..._reusedKeys]) {
      if (!id.contains('"$key"')) missing.add('app_id.arb missing $key');
      if (!en.contains('"$key"')) missing.add('app_en.arb missing $key');
    }
    expect(missing, isEmpty, reason: missing.join(', '));
  });
}
