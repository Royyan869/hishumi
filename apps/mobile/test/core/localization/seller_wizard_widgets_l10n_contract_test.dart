// SELLER BATCH 2B (WIZARD PREVIEW / HELPERS / NAVIGATION / STEP 2) —
// NEGATIVE CONTRACT.
//
// Scope 4 seller batch 2b. These surfaces own UI copy through the
// localization catalog only. This gate fails if a migrated literal returns, or
// if a catalog key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/user/preference/seller/presentation/widgets/wizard/seller_wizard_preview_widget.dart',
  'lib/domains/user/preference/seller/presentation/widgets/wizard/seller_wizard_helpers.dart',
  'lib/domains/user/preference/seller/presentation/widgets/wizard/seller_wizard_navigation_buttons.dart',
  'lib/domains/user/preference/seller/presentation/widgets/wizard/seller_wizard_step2_widget.dart',
];

const _forbiddenLiterals = <String>[
  // Preview
  "'Preview & Confirmation'",
  "'Review the package, account data, and store details before you continue to payment.'",
  "'Package & Fee'",
  "'Fee'",
  "'Duration'",
  "' days'",
  "'Account Prerequisites'",
  "'Username'",
  "'Email Status'",
  "'Verified'",
  "'Not verified'",
  "'Phone'",
  "'Alamat Utama'",
  "'Store Information'",
  "'Store/Farm Name'",
  'I agree to the Seller Terms and understand that seller authority starts',
  // Exit confirmation
  "'Cancel Registration?'",
  "'You have unsaved changes. Are you sure you want to exit?'",
  "'Exit'",
  "'Continue Filling'",
  // Navigation
  "'Kembali'",
  "'Lanjut Lengkapi Data'",
  "'Bayar Sekarang'",
  "'Lanjut'",
  // Store step
  "'Informasi Toko/Farm'",
  "'Isi nama toko/farm dan unggah logo atau foto opsional jika tersedia.'",
  "'Logo/Foto Opsional'",
];

const _keys = <String>[
  'sellerWizardPreviewTitle',
  'sellerWizardPreviewBody',
  'sellerWizardPackageFeeTitle',
  'sellerWizardFeeLabel',
  'sellerWizardDurationLabel',
  'sellerWizardDurationDays',
  'sellerWizardAccountPrereqTitle',
  'sellerWizardUsernameLabel',
  'sellerWizardEmailStatusLabel',
  'sellerWizardVerified',
  'sellerWizardNotVerified',
  'sellerWizardPhoneLabel',
  'sellerWizardPrimaryAddressLabel',
  'sellerWizardStoreInfoTitle',
  'sellerWizardStoreNameLabel',
  'sellerWizardTermsAgreement',
  'sellerWizardExitTitle',
  'sellerWizardExitBody',
  'sellerWizardExitConfirm',
  'sellerWizardExitCancel',
  'sellerWizardContinueData',
  'sellerWizardPayNow',
  'sellerWizardNext',
  'sellerWizardStoreStepTitle',
  'sellerWizardStoreStepBody',
  'sellerWizardStorePhotoOptional',
];

void main() {
  test('seller wizard widgets own no hardcoded UI copy', () {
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

  test('every seller wizard widget key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
