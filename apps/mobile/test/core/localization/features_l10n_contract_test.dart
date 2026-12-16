// FEATURES + SHARED LEFTOVERS BATCH — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _filterSheet =
    'lib/features/search/search/presentation/widgets/search_filter_sheet.dart';
const _searchHistory =
    'lib/features/search/search/presentation/widgets/search_history_list.dart';
const _searchSuggestions =
    'lib/features/search/search/presentation/widgets/search_suggestions_list.dart';
const _globalSearchBar =
    'lib/features/search/search/presentation/widgets/global_search_bar.dart';
const _mainAppBar = 'lib/features/home/presentation/widgets/main_app_bar.dart';
const _expandable = 'lib/shared/src/widgets/expandable_text_widget.dart';
const _repost = 'lib/shared/widgets/repost_attribution_bar.dart';
const _composerButtons = 'lib/shared/widgets/composer_action_buttons.dart';
const _pendingChip = 'lib/shared/widgets/pending_commerce_chip.dart';
const _commerceStates =
    'lib/domains/commerce/catalog/shared/presentation/widgets/'
    'commerce_detail_states.dart';

const _copyFiles = <String, List<String>>{
  _filterSheet: [
    "'Filter'",
    "'Terapkan'",
    "'Filter harga'",
    "'Harga Minimum'",
    "'Harga Maksimum'",
    "'Harga tidak valid (angka ≥ 0)'",
    "'Harga minimum ≤ maksimum'",
    "'Filter varietas'",
    "'Varietas'",
    "'Gagal memuat daftar varietas.'",
    "'Filter lokasi'",
    "'Provinsi'",
    "'Kota'",
    "'Semua'",
  ],
  _searchHistory: ["'Recent Searches'", "'Clear All'", "'Hapus'"],
  _searchSuggestions: [
    "'Suggestions'",
    "'Popular'",
    "popularItemsTitle ?? 'Popular'",
  ],
  _globalSearchBar: ["'Cari koleksi, lelang, kontes...'", "'Bersihkan'"],
  _mainAppBar: [
    "'Menu'",
    "'Search'",
    "'Disimpan (For Sale & Lelang)'",
    "'My Bids / Bid Saya'",
    "'Messages'",
    "'Notifications'",
  ],
  _expandable: [
    "this.seeMoreText = 'See more'",
    "this.seeLessText = 'See less'",
    "?? 'See less'",
    "?? 'See more'",
  ],
  _repost: ["'Repost dari ", "'Repost'"],
  _composerButtons: ["'Tambah lampiran'", "this.tooltip = 'Kirim'"],
  _pendingChip: ["'Hapus lampiran'"],
  _commerceStates: [
    "String actionLabel = 'Kembali'",
    "String actionLabel = 'Coba Lagi'",
  ],
};

const _keys = <String>[
  'searchFilterTitle',
  'searchFilterApply',
  'searchFilterPrice',
  'searchFilterMinPriceLabel',
  'searchFilterMaxPriceLabel',
  'searchFilterPriceInvalid',
  'searchFilterPriceRangeInvalid',
  'searchFilterVariety',
  'searchFilterVarietyLabel',
  'searchFilterVarietyLoadFailed',
  'searchFilterLocation',
  'searchFilterProvinceLabel',
  'searchFilterCityLabel',
  'searchHistoryTitle',
  'searchHistoryClearAll',
  'searchSuggestionsTitle',
  'searchPopularTitle',
  'searchBarHint',
  'appBarMenuTooltip',
  'appBarSavedTooltip',
  'appBarMyBidsTooltip',
  'appBarMessagesTooltip',
  'appBarNotificationsTooltip',
  'expandableSeeMore',
  'expandableSeeLess',
  'repostFrom',
  'repostLabel',
  'composerAttachTooltip',
  'composerSendTooltip',
  'pendingChipRemoveTooltip',
  'commerceDetailBackAction',
  'commerceDetailRetryAction',
];

const _reusedKeys = <String>['commonAll', 'delete', 'discountCodeClear'];

void main() {
  test('features + shared leftovers own no hardcoded UI copy', () {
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

  test('features + shared leftovers resolve copy through the catalog', () {
    for (final path in _copyFiles.keys) {
      expect(
        File(path).readAsStringSync(),
        contains('l10n.'),
        reason: '$path must read copy from the l10n catalog',
      );
    }
  });

  test('widget copy defaults are nullable catalog fallbacks', () {
    expect(
      File(_expandable).readAsStringSync(),
      isNot(contains("seeMoreText = 'See more'")),
    );
    expect(
      File(_composerButtons).readAsStringSync(),
      isNot(contains("tooltip = 'Kirim'")),
    );
    expect(
      File(_searchSuggestions).readAsStringSync(),
      isNot(contains("?? 'Popular'")),
    );
    final states = File(_commerceStates).readAsStringSync();
    expect(states, contains('String? actionLabel'));
    expect(states, contains('commerceDetailBackAction'));
    expect(states, contains('commerceDetailRetryAction'));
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
