// SHARED BATCH 2 (CREATE SHEET / USER SEARCH / MENTION / POPUP) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _createSheet = 'lib/shared/widgets/create_post_bottom_sheet.dart';
const _userSearch = 'lib/shared/widgets/user_search_bottom_sheet.dart';
const _mention = 'lib/shared/widgets/mentions/mention_suggestion_overlay.dart';
const _popup = 'lib/shared/widgets/popup_more_options_button.dart';
const _feedRenderers =
    'lib/features/home/presentation/providers/feed_renderers.dart';

const _copyFiles = <String, List<String>>{
  _createSheet: [
    "'Create'",
    "'Buat Post'",
    "'Cerita, showcase, atau update'",
    "'Checking seller status'",
    "'Seller tools will appear once your account data is ready.'",
    "'Mulai Jualan'",
    "'Mulai jualan koi di HiShumi'",
    "'Jual Koi (For Sale)'",
    "'Jual koi langsung atau tawar harga'",
    "'Lelang (Auction)'",
    "'Buat lelang dari mobile'",
    "'Langganan berakhir - perpanjang untuk menjual'",
    "'Langganan belum aktif - aktifkan untuk menjual'",
    "'Langganan berakhir - perpanjang untuk lelang'",
    "'Langganan belum aktif - aktifkan untuk lelang'",
    "'Perpanjang Langganan'",
    "'Aktifkan Langganan'",
    "'Perbarui langganan untuk jual dan lelang koi'",
    "'Berlangganan untuk mulai jual dan lelang koi'",
  ],
  _userSearch: [
    "'Tag People'",
    "'Search username...'",
    "' selected'",
    "'Hapus semua'",
    "'Done'",
    "'Search for users to tag'",
    "'No users found'",
    "'Maksimal ",
    "'Bersihkan'",
  ],
  _mention: [
    "'Type a username to search'",
    "'Searching users...'",
    "'Could not load users'",
    "'No users found'",
    "'Retry'",
    "'Notify all ",
  ],
  _popup: [
    "'Share Profile'",
    "'Block User'",
    "'Report User'",
    "'Edit'",
    "'Deleting...'",
    "'Cancel Auction'",
    "reportLabel = 'Report'",
    "deleteLabel = 'Delete'",
  ],
};

const _keys = <String>[
  'createSheetTitle',
  'createSheetCreatePost',
  'createSheetCreatePostSubtitle',
  'createSheetCheckingSeller',
  'createSheetCheckingSellerSubtitle',
  'createSheetStartSellingSubtitle',
  'createSheetForSale',
  'createSheetForSaleSubtitle',
  'createSheetAuction',
  'createSheetAuctionSubtitle',
  'createSheetExpiredForSale',
  'createSheetInactiveForSale',
  'createSheetExpiredAuction',
  'createSheetInactiveAuction',
  'createSheetRenewSubscription',
  'createSheetActivateSubscription',
  'createSheetRenewSubtitle',
  'createSheetActivateSubtitle',
  'userSearchSheetTitle',
  'userSearchHint',
  'userSearchSelectedCount',
  'userSearchClearAll',
  'userSearchDone',
  'userSearchPrompt',
  'userSearchEmpty',
  'userSearchMaxWarning',
  'mentionTypeUsername',
  'mentionSearching',
  'mentionLoadFailed',
  'mentionNoUsers',
  'mentionRetry',
  'mentionNotifyAll',
  'popupShareProfile',
  'popupReportLabel',
  'popupEditLabel',
  'popupDeleting',
  'popupCancelAuction',
];

const _reusedKeys = <String>[
  'sellerStateCtaStartSelling',
  'reportBlockUser',
  'chatReportUser',
  'delete',
  'discountCodeClear',
  'postReportLabel',
  'postDeleteConfirm',
];

void main() {
  test('shared 2 surfaces own no hardcoded UI copy', () {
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

  test('shared 2 surfaces resolve copy through the catalog', () {
    for (final path in _copyFiles.keys) {
      expect(
        File(path).readAsStringSync(),
        contains('l10n.'),
        reason: '$path must read copy from the l10n catalog',
      );
    }
  });

  test('popup labels are nullable catalog defaults, not baked copy', () {
    final source = File(_popup).readAsStringSync();
    expect(source, contains('this.reportLabel,'));
    expect(source, contains('this.deleteLabel,'));
    expect(source, contains('popupReportLabel'));
    expect(source, contains('deleteLabel ?? context.l10n.delete'));
  });

  test('feed renderer no longer passes literal popup labels', () {
    final source = File(_feedRenderers).readAsStringSync();
    expect(source, isNot(contains("reportLabel: 'Laporkan Post'")));
    expect(source, isNot(contains("deleteLabel: 'Hapus Post'")));
    expect(source, contains('postReportLabel'));
    expect(source, contains('postDeleteConfirm'));
  });

  test('every shared 2 key exists in both catalogs', () {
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
