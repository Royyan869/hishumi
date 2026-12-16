// COMMERCE BATCH 3A (DISCOUNT LIST + CARD + PROMO INPUT) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _list =
    'lib/domains/commerce/pricing/discount/presentation/screens/'
    'seller_discount_list_screen.dart';
const _card =
    'lib/domains/commerce/pricing/discount/presentation/widgets/discount_card.dart';
const _input =
    'lib/domains/commerce/pricing/discount/presentation/widgets/'
    'discount_input_field.dart';
const _contract =
    'lib/domains/commerce/pricing/discount/domain/discount_code_contract.dart';

const _files = <String, List<String>>{
  _list: [
    "'Kelola Diskon'",
    "'Please login first'",
    "'Panduan Kelola Diskon'",
    "'Active'",
    "'Expired'",
    "'Inactive'",
    "'No active discounts'",
    "'No expired discounts'",
    "'No inactive discounts'",
    "'Create Discount'",
    "'Diskon akan muncul di sini.'",
    "'Deactivate Discount'",
    "'Diskon ini sudah digunakan ",
    "'Deactivate'",
    "'Activate'",
    "'Diskon diaktifkan'",
    "'Diskon dinonaktifkan'",
    "'Delete Discount'",
    "'This discount has been used ",
    "'Are you sure you want to delete discount ",
    "'Diskon dihapus'",
    "'Discount Management Guide'",
    "'Got It'",
    "'Change discount information that has been created.'",
    "'• Discount never used:",
    "'• Discount used:",
    "'Deactivate / Activate'",
    "'Change active/inactive status of discount.'",
    "'• Activate: Discount can be used by buyers'",
    "'• Deactivate: Buyers cannot use this discount'",
    "'• If discount has been used, warning will appear when deactivating'",
    "'Permanently delete discount from system.'",
    "'• Can only delete discounts that have never been used'",
    "'• Used discounts cannot be deleted (for audit trail)'",
    "'• This action cannot be undone'",
    "'Tip: Use \"Deactivate\" to stop discount temporarily",
  ],
  _card: [
    "'For Sale'",
    "'Auction'",
    "'Both'",
    "'Expired'",
    "'Inactive'",
    "'Active'",
    "'Used: ",
    "'Expires: ",
    "'Edit'",
    "'Deactivate'",
    "'Activate'",
    "'Hapus'",
    "'% OFF'",
    "' OFF'",
  ],
  _input: [
    "'Masukkan kode promo'",
    "'Bersihkan'",
    "'Terapkan'",
    "'Memeriksa kode promo...'",
    "'Gagal memeriksa kode promo. Periksa koneksi lalu coba lagi.'",
    "'Kode promo tidak dapat digunakan.'",
  ],
  _contract: [
    "'Kode promo wajib diisi'",
    "'Kode promo hanya boleh berisi huruf A-Z dan angka 0-9'",
    "'Kode promo minimal 3 karakter'",
    "'Kode promo maksimal 20 karakter'",
  ],
};

const _keys = <String>[
  'discountManageTitle',
  'discountLoginRequired',
  'discountManageGuideTooltip',
  'discountTabActive',
  'discountTabExpired',
  'discountTabInactive',
  'discountEmptyActive',
  'discountEmptyExpired',
  'discountEmptyInactive',
  'discountEmptyBody',
  'discountCreateAction',
  'discountDeactivateTitle',
  'discountDeactivateUsedBody',
  'discountDeactivateAction',
  'discountActivateAction',
  'discountActivated',
  'discountDeactivated',
  'discountDeleteTitle',
  'discountDeleteUsedBody',
  'discountDeleteConfirmBody',
  'discountDeleted',
  'discountGuideTitle',
  'discountGuideClose',
  'discountGuideEditTitle',
  'discountGuideEditBody',
  'discountGuideEditRuleUnused',
  'discountGuideEditRuleUsed',
  'discountGuideToggleTitle',
  'discountGuideToggleBody',
  'discountGuideToggleRule1',
  'discountGuideToggleRule2',
  'discountGuideToggleRule3',
  'discountGuideDeleteBody',
  'discountGuideDeleteRule1',
  'discountGuideDeleteRule2',
  'discountGuideDeleteRule3',
  'discountGuideTip',
  'discountExpiresOn',
  'discountUsed',
  'discountUsedOfLimit',
  'discountAppliesForSale',
  'discountAppliesAuction',
  'discountAppliesBoth',
  'discountStatusExpired',
  'discountStatusInactive',
  'discountStatusActive',
  'discountValuePercentOff',
  'discountValueAmountOff',
  'discountEditAction',
  'discountCodeHint',
  'discountCodeClear',
  'discountApplyAction',
  'discountChecking',
  'discountCheckFailed',
  'discountInvalidCode',
  'discountCodeRequired',
  'discountCodeInvalidChars',
  'discountCodeTooShort',
  'discountCodeTooLong',
];

const _reusedKeys = <String>['cancel', 'delete'];

void main() {
  test('discount 3a surfaces own no hardcoded UI copy', () {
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

  test('discount 3a surfaces resolve copy through the catalog', () {
    for (final path in [_list, _card, _input]) {
      expect(
        File(path).readAsStringSync(),
        contains('l10n.'),
        reason: '$path must read copy from the l10n catalog',
      );
    }
  });

  test('the discount-code contract is typed, never display copy', () {
    final source = File(_contract).readAsStringSync();
    expect(source, contains('enum DiscountCodeError'));
    expect(
      source.contains('String? discountCodeError'),
      isFalse,
      reason: 'the domain contract must return a typed error',
    );
  });

  test('discount card money goes through the canonical formatter', () {
    final source = File(_card).readAsStringSync();
    expect(source.contains('CurrencyUtils.formatInt'), isTrue);
    expect(source.contains('formatGroupedAmount'), isFalse);
  });

  test('every discount 3a key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in [..._keys, ..._reusedKeys]) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
