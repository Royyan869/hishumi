// COMMERCE BATCH 3B (DISCOUNT CREATE/EDIT + FORM SECTIONS) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _create =
    'lib/domains/commerce/pricing/discount/presentation/screens/'
    'create_discount_screen.dart';
const _edit =
    'lib/domains/commerce/pricing/discount/presentation/screens/'
    'edit_discount_screen.dart';
const _basic =
    'lib/domains/commerce/pricing/discount/presentation/widgets/'
    'create_discount_form/basic_info_section.dart';
const _applies =
    'lib/domains/commerce/pricing/discount/presentation/widgets/'
    'create_discount_form/applies_to_section.dart';
const _type =
    'lib/domains/commerce/pricing/discount/presentation/widgets/'
    'create_discount_form/discount_type_section.dart';
const _limits =
    'lib/domains/commerce/pricing/discount/presentation/widgets/'
    'create_discount_form/limits_section.dart';
const _validity =
    'lib/domains/commerce/pricing/discount/presentation/widgets/'
    'create_discount_form/validity_section.dart';

const _files = <String, List<String>>{
  _create: [
    "'Pengguna tidak ditemukan'",
    "'Discount created successfully!'",
    "'Terjadi kesalahan. Coba lagi.'",
    "'Discard Changes?'",
    "'Anda memiliki perubahan yang belum disimpan. '",
    "'Discard'",
    "'Cancel'",
    "'Buat Diskon Baru'",
    "'Tutup'",
    "'Create Discount'",
  ],
  _edit: [
    "'Pengguna tidak ditemukan'",
    "'Validasi gagal'",
    "'Diskon berhasil diperbarui!'",
    "'Terjadi kesalahan. Coba lagi.'",
    "'Discard Changes?'",
    "'Anda memiliki perubahan yang belum disimpan. '",
    "'Discard'",
    "'Cancel'",
    "'Discount Already Used'",
    "'This discount has been used ",
    "'What can be changed:'",
    "'• Description'",
    "'• Extend expiry date'",
    "'• Add usage limit'",
    "'Edit Diskon'",
    "'Tutup'",
    "'Save Changes'",
  ],
  _basic: [
    "'Basic Information'",
    "'Kode Diskon'",
    "'Example: KOHAKU50'",
    "'Description (Optional)'",
    "'Example: 50% discount for all Kohaku'",
    "'Discount code cannot be changed after creation'",
  ],
  _applies: [
    "'Diskon Berlaku Untuk'",
    "'Tipe Penjualan'",
    "'Pilih tipe penjualan'",
    "'For Sale'",
    "'Lelang'",
    "'Keduanya'",
    "'Diskon berlaku untuk semua item pada tipe penjualan yang dipilih.'",
  ],
  _type: [
    "'Type & Value'",
    "'Discount Type *'",
    "'Percentage (%)'",
    "'Price Discount (Rp)'",
    "'Percentage Value (%) *'",
    "'Discount Amount (Rp) *'",
    "'Example: 50'",
    "'Example: 100000'",
    "'Discount value is required'",
    "'Value must be greater than 0'",
    "'Maximum percentage 100%'",
  ],
  _limits: [
    "'Limits'",
    "'Minimum Purchase Amount (Optional)'",
    "'Example: 100000'",
    "'Pembeli harus membeli minimal sejumlah ini untuk menggunakan kode diskon.'",
    "'Minimum purchase tidak valid'",
    "'Total Usage Limit (Optional)'",
    "'Example: 100'",
    "'Limit total usage of this code by all buyers. Leave empty for unlimited.'",
    "'Usage limit tidak valid'",
  ],
  _validity: [
    "'Expiry Date'",
    "'Expires On *'",
    "'Discount is active immediately and expires on the selected date.'",
  ],
};

const _keys = <String>[
  'discountUserNotFound',
  'discountCreateSuccess',
  'discountGenericError',
  'discountDiscardTitle',
  'discountDiscardBody',
  'discountDiscardAction',
  'discountCreateTitle',
  'discountUpdateValidationFailed',
  'discountUpdateSuccess',
  'discountUsedBannerTitle',
  'discountUsedBannerBody',
  'discountUsedBannerWhatChanges',
  'discountUsedBannerRuleDescription',
  'discountUsedBannerRuleExtend',
  'discountUsedBannerRuleAddLimit',
  'discountEditTitle',
  'discountSaveChanges',
  'discountBasicInfoTitle',
  'discountCodeLabel',
  'discountCodeHintExample',
  'discountDescriptionLabel',
  'discountDescriptionHintExample',
  'discountCodeImmutableNote',
  'discountAppliesToTitle',
  'discountSalesTypeLabel',
  'discountSalesTypeHint',
  'discountSalesTypeForSale',
  'discountSalesTypeAuction',
  'discountSalesTypeBoth',
  'discountAppliesToBody',
  'discountTypeValueTitle',
  'discountTypeLabel',
  'discountTypePercentage',
  'discountTypeFlatAmount',
  'discountPercentageValueLabel',
  'discountAmountValueLabel',
  'discountPercentageHint',
  'discountAmountHint',
  'discountValueRequired',
  'discountValuePositive',
  'discountPercentageMax',
  'discountLimitsTitle',
  'discountMinPurchaseLabel',
  'discountMinPurchaseBody',
  'discountMinPurchaseInvalid',
  'discountUsageLimitLabel',
  'discountUsageLimitHint',
  'discountUsageLimitBody',
  'discountUsageLimitInvalid',
  'discountExpiryTitle',
  'discountExpiresOnLabel',
  'discountValidityBody',
];

const _reusedKeys = <String>['cancel', 'close', 'discountCreateAction'];

void main() {
  test('discount 3b surfaces own no hardcoded UI copy', () {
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

  test('discount 3b surfaces resolve copy through the catalog', () {
    for (final path in _files.keys) {
      expect(
        File(path).readAsStringSync(),
        contains('l10n.'),
        reason: '$path must read copy from the l10n catalog',
      );
    }
  });

  test('every discount 3b key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in [..._keys, ..._reusedKeys]) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
