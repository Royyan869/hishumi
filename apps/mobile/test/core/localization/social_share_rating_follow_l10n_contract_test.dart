// SOCIAL BATCH 2 (SHARE + RATING + FOLLOW) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String, List<String>>{
  'lib/domains/social/share/presentation/widgets/share_bottom_sheet.dart': [
    "'Share to Feed'",
    "'Gagal mengirim ke chat'",
    "'Berhasil dikirim ke chat'",
    "'Link disalin'",
    "'Berhasil dibagikan ke ",
    "'Gagal membagikan konten'",
  ],
  'lib/domains/social/share/presentation/widgets/share_as_post_dialog.dart': [
    "'Bagikan ke Feed'",
    "'Caption untuk Feed'",
    "'Tulis sesuatu tentang konten ini...'",
    "'Copy Link'",
    "'Lainnya'",
    "'Berhasil dibagikan ke feed'",
    "'Gagal membagikan ke feed'",
  ],
  'lib/domains/social/share/presentation/widgets/chat_room_picker_sheet.dart': [
    "'Send to Chat'",
    "'Cari pengguna...'",
    "'Gagal mencari pengguna'",
    "'Pengguna tidak ditemukan'",
    "'Gagal memuat percakapan'",
    "'Belum ada percakapan. Cari pengguna untuk mengirim share.'",
    "'Percakapan'",
  ],
  'lib/domains/social/share/presentation/widgets/share_projection_preview.dart':
      ["'Gagal memuat pratinjau'"],
  'lib/domains/social/rating/presentation/widgets/rating_submit_sheet.dart': [
    "'Beri Penilaian'",
    "'Seberapa puas kamu dengan pesanan ini?'",
    "'Pilih nilai bintang 1 sampai 5'",
    "' bintang'",
    "'Komentar'",
    "'Ceritakan pengalamanmu...'",
    "'Penilaian bersifat permanen dan tidak dapat diubah setelah dikirim.'",
    "'Kirim Penilaian'",
  ],
  'lib/domains/social/follow/presentation/screens/follow_list_screen.dart': [
    "\\'s Followers",
    "\\'s Following",
    "'Search users...'",
    "'Bersihkan'",
  ],
};

const _keys = <String>[
  'shareDestinationWhatsapp',
  'shareDestinationInstagramStory',
  'shareDestinationTelegram',
  'shareDestinationCopyLink',
  'shareDestinationEmail',
  'shareDestinationShareToFeed',
  'shareDestinationSendToChat',
  'shareDestinationMore',
  'shareSendToChatFailed',
  'shareSendToChatSuccess',
  'shareLinkCopied',
  'shareExternalSuccess',
  'shareFailed',
  'shareToFeedTitle',
  'shareCaptionLabel',
  'shareCaptionHint',
  'shareToFeedSuccess',
  'shareToFeedFailed',
  'shareToPostPublicOnlyHint',
  'sharePostPublicOnlyNotice',
  'shareFailureRepostOriginalNotPublic',
  'shareFailureOriginalNotPublic',
  'sharePickerSearchHint',
  'sharePickerSearchFailed',
  'sharePickerUserNotFound',
  'sharePickerLoadRoomsFailed',
  'sharePickerEmptyRooms',
  'sharePickerConversationFallback',
  'sharePreviewLoadFailed',
  'ratingQuestion',
  'ratingStarsSemantics',
  'ratingStarTooltip',
  'ratingCommentHint',
  'ratingPermanentNote',
  'ratingSubmit',
  'followFollowersTitle',
  'followFollowingTitle',
  'followSearchHint',
];

void main() {
  test('share/rating/follow own no hardcoded UI copy', () {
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

  test('the share destination domain entity stores no copy', () {
    final source = File(
      'lib/domains/social/share/domain/entities/share_destination.dart',
    ).readAsStringSync();
    expect(source, isNot(contains('label')));
  });

  test('every share/rating/follow key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
