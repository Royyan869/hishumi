// SOCIAL BATCH 1 (DISCUSSION/COMMENT + POST CREATE/DETAIL/TRASH + TAGGED
// PEOPLE) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String, List<String>>{
  'lib/domains/social/comment/presentation/screens/discussion_screen.dart': [
    "'Komentar • ",
    "'Belum ada komentar'",
    "'Jadilah yang pertama berkomentar!'",
    "'Gagal memuat komentar'",
    "'Tulis komentar...'",
    "'Membalas @",
    "'Edit Komentar'",
    "'Komentar diperbarui'",
    "'Gagal mengedit'",
    "'Hapus Komentar'",
    "'Yakin ingin menghapus komentar ini?'",
    "'Komentar dihapus'",
    "'Komentar hanya bisa dihapus oleh penulisnya'",
    "'Komentar tidak ditemukan'",
    "'Sesi Anda telah berakhir. Silakan masuk kembali'",
    "'Tidak ada koneksi. Periksa jaringan Anda lalu coba lagi'",
    "'Server sedang bermasalah. Coba lagi nanti'",
    "'Gagal menghapus komentar. Coba lagi'",
    "'Respons Penjual berhasil dikirim'",
    "'Verifikasi email kamu diperlukan sebelum menulis komentar.'",
  ],
  'lib/domains/social/comment/presentation/widgets/comment_card.dart': [
    "'Balas'",
    "'Respons Penjual'",
    "'Diedit'",
    "'Tidak dapat melaporkan komentar Anda sendiri'",
    "'Gagal menyukai komentar'",
  ],
  'lib/domains/social/post/presentation/screens/post_detail_screen.dart': [
    "'Post Detail'",
    "'Hapus Post?'",
    "'Post ini akan dihapus.'",
    "'Post berhasil dihapus'",
    "'Gagal menghapus post'",
    "'Tidak dapat melaporkan konten Anda sendiri'",
    "'Laporkan Post'",
    "'Konten dihapus'",
    "'Konten ini sudah tidak tersedia.'",
    "'Failed to load post'",
    "'Try Again'",
  ],
  'lib/domains/social/post/presentation/screens/post_trash_screen.dart': [
    "'Sampah'",
    "'Sampah kosong'",
    "'Post yang Anda hapus akan muncul di sini selama 30 hari.'",
    "'Tanpa teks'",
    "'Pulihkan'",
    "'Hapus permanen'",
    "'Dihapus ",
    "'Berakhir dalam ",
    "'Menunggu pembersihan otomatis'",
  ],
  'lib/domains/social/post/presentation/screens/create_post_screen.dart': [
    "'Add Hashtag'",
    "'Enter hashtag (without #)...'",
    "'Gagal mengunggah. Coba lagi.'",
    "'Post baru'",
    "'Post masuk antrean. Lihat progres di beranda'",
    "'Discard Changes?'",
    "'Filled data will be lost. Are you sure?'",
  ],
  'lib/domains/social/post/presentation/widgets/post_engagement_actions.dart': [
    "'Suka'",
    "'Batal suka'",
    "'Komentar'",
    "'Bagikan'",
  ],
  'lib/domains/social/post/presentation/widgets/post_toolbar_widget.dart': [
    "'Gallery'",
    "'Camera'",
    "'Tag'",
    "'Location'",
  ],
  'lib/domains/social/post/presentation/widgets/tagged_people_sheet.dart': [
    "'Tag People'",
    "'Belum ada pengguna yang ditandai'",
    "'Pengguna tidak tersedia'",
  ],
  'lib/domains/social/post/presentation/widgets/tagged_people_summary.dart': [
    "'Bersama '",
    "' dan '",
    "', dan '",
    "'orang lainnya'",
  ],
  'lib/domains/social/post/presentation/widgets/create_post/post_app_bar.dart':
      ["'Create Post'", "'Submit'"],
  'lib/domains/social/post/presentation/widgets/create_post/post_type_visibility_header.dart':
      ['Text(value'],
};

const _keys = <String>[
  'discussionReload',
  'discussionTitle',
  'discussionTitleWithContent',
  'discussionSellerResponseSent',
  'discussionReplySent',
  'discussionCommentSent',
  'discussionEmailVerifyRequired',
  'discussionSendFailed',
  'discussionEmptyTitle',
  'discussionEmptyBody',
  'discussionLoadFailed',
  'discussionReplyHint',
  'discussionComposerHint',
  'discussionReplyBanner',
  'discussionEditTitle',
  'discussionPendingRetry',
  'discussionUpdated',
  'discussionEditFailed',
  'discussionDeleteTitle',
  'discussionDeleteMessage',
  'discussionDeleted',
  'discussionDeleteOwnOnly',
  'discussionCommentNotFound',
  'discussionSessionExpired',
  'discussionNoConnection',
  'discussionServerError',
  'discussionDeleteFailed',
  'commentReply',
  'commentSellerBadge',
  'commentEdited',
  'commentReportSelf',
  'commentFallbackTitle',
  'commentLikeFailed',
  'commentMaxMedia',
  'commercePickerTitle',
  'commercePickerEmptyForSale',
  'commercePickerCreateNew',
  'commercePickerEmptyAuction',
  'postDetailTitle',
  'postDeleteTitle',
  'postDeleteMessage',
  'postDeleteConfirm',
  'postDeleted',
  'postDeleteFailed',
  'postReportOwn',
  'postReportLabel',
  'postRemovedTitle',
  'postRemovedBody',
  'postLoadFailed',
  'postRetry',
  'postTrashLoadMoreFailed',
  'postTrashRestored',
  'postTrashDeleteTitle',
  'postTrashDeleteMessage',
  'postTrashDeletePermanent',
  'postTrashDeletedPermanent',
  'postTrashTitle',
  'postTrashEmptyTitle',
  'postTrashEmptyBody',
  'postTrashNoText',
  'postTrashRestore',
  'postTrashDeletedOn',
  'postTrashExpired',
  'postTrashExpiresToday',
  'postTrashExpiresInDays',
  'postTrashAwaitingCleanup',
  'postTrashMediaCount',
  'postCreateAddHashtag',
  'postCreateHashtagHint',
  'postUploadFailed',
  'postNewPostDescription',
  'postQueued',
  'postCreateDiscardTitle',
  'postCreateDiscardMessage',
  'postCreateDiscardConfirm',
  'postCreateDiscardCancel',
  'postCreateTitle',
  'postCreateSubmit',
  'postUnlike',
  'postLike',
  'postCommentAction',
  'postLocationLabel',
  'postHashtagsLabel',
  'postToolbarGallery',
  'postToolbarCamera',
  'postToolbarTag',
  'postTagPeople',
  'postTagPeopleLoadFailed',
  'postTagPeopleEmpty',
  'postTaggedWith',
  'postTaggedAnd',
  'postTaggedAndList',
  'postTaggedOthers',
  'postImageLoadFailed',
  'postLikeEmailVerify',
  'postLikeFailed',
  'postVisibilityPublic',
  'postVisibilityFollowers',
  'postVisibilityPrivate',
];

void main() {
  test('social presentation owns no hardcoded UI copy', () {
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

  test('every social batch key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
