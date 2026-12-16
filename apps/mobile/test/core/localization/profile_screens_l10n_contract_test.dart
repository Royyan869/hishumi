// PROFILE BATCH 2 (PROFILE SCREEN + ABOUT/REVIEWS/STATS/ACTIONS) — NEGATIVE
// CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String, List<String>>{
  'lib/domains/user/profile/presentation/screens/profile_screen.dart': [
    "'Showcase'",
    "'User Profile'",
    "'Pengguna tidak tersedia'",
    "'Akun ini tidak ditemukan atau sudah tidak tersedia.'",
    "'Gagal memuat ulang profil. Coba lagi.'",
    "'Tidak dapat mengirim pesan ke diri sendiri'",
    "'Gagal memuat data profil'",
    "'Loading profile...'",
    "'Tidak dapat melaporkan diri sendiri'",
  ],
  'lib/domains/user/profile/presentation/screens/profile_screen/profile_about_tab.dart':
      [
        "'About'",
        "'Informasi Farm'",
        "'Verification'",
        "'Rating & Reviews'",
        "'Contact Information'",
        "'Checking seller status...'",
        "'Farm Name'",
        "'Description'",
        "'Phone Verified'",
        "'Email Verified'",
        "'ID Verified'",
        "'Farm Verified'",
        "'Total Reviews'",
        "'Social Media'",
        "'Failed to load profile'",
        "'Tidak dapat membuka tautan'",
        "'Status Penjual'",
      ],
  'lib/domains/user/profile/presentation/widgets/profile_reviews_tab.dart': [
    "'Data belum bisa dimuat.'",
    "'Diterima'",
    "'Diberikan'",
    "'Ulangi untuk memuat daftar penilaian.'",
    "'No ratings with filter",
    "'Reset Filter'",
    "'Gagal memuat review berikutnya.'",
    "'Muat Lebih Banyak'",
    "'Rated this seller'",
    "'Verified Purchase'",
  ],
  'lib/domains/user/profile/presentation/widgets/profile_stats.dart': [
    "label: 'Followers'",
    "label: 'Following'",
    "'Rating (",
  ],
  'lib/domains/user/profile/presentation/widgets/profile_actions.dart': [
    "label: 'Edit'",
    "label: 'Share'",
    "label: 'Message'",
  ],
  'lib/domains/user/profile/presentation/shared/widgets/profile_state_view.dart':
      ["'Please wait...'", "'Try Again'"],
};

const _keys = <String>[
  'profileTabShowcase',
  'profileTabFeed',
  'profileTabReviews',
  'profileTabAbout',
  'profileTabForSale',
  'profileFallbackTitle',
  'profileUnavailableTitle',
  'profileUnavailableBody',
  'profileSettingsTooltip',
  'profileReloadFailed',
  'profileMessageSelf',
  'profileLoadFailed',
  'profileLoadingSnackbar',
  'profileAboutSectionAbout',
  'profileAboutFarmInfo',
  'profileAboutVerification',
  'profileAboutRatingReviews',
  'profileAboutContact',
  'profileCheckingSellerStatus',
  'profileFarmNameLabel',
  'profileDescriptionLabel',
  'profilePhoneVerified',
  'profileEmailVerified',
  'profileFarmVerified',
  'profileRatingLabel',
  'profileTotalReviews',
  'profileSocialMedia',
  'profileOpenLinkFailed',
  'sellerStatusTitle',
  'profileShareText',
  'profileReviewsLoadFailed',
  'profileReviewsReceived',
  'profileReviewsGiven',
  'profileReviewsRetryHint',
  'profileReviewsFilterAll',
  'profileReviewsStarFilterOne',
  'profileReviewsStarFilter',
  'profileReviewsNoMatch',
  'profileReviewsResetFilter',
  'profileReviewsLoadMoreFailed',
  'profileReviewsLoadMore',
  'profileReviewsRatedSeller',
  'profileReviewsVerifiedPurchase',
  'profileReviewsEmptyTitle',
  'profileReviewsEmptyBody',
  'profileStatFollowers',
  'profileStatFollowing',
  'profileStatRatingWithCount',
  'profileActionEdit',
  'profileActionShare',
  'profileActionMessage',
  'profileFeedRetryLater',
  'profilePleaseWait',
];

void main() {
  test('profile surfaces own no hardcoded UI copy', () {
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

  test('every profile key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
