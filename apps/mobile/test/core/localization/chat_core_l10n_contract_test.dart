// CHAT BATCH 4A-1 (CHAT LIST / NEW CHAT / CARD / COMPOSER / BUBBLE) —
// NEGATIVE CONTRACT.
//
// Chat presentation surfaces own copy through the localization catalog only.
// This gate fails if a migrated literal returns, if a helper provider starts
// carrying display copy again, or if a key disappears.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/chat/chat/presentation/screens/chat_list_screen.dart',
  'lib/domains/chat/chat/presentation/screens/new_chat_screen.dart',
  'lib/domains/chat/chat/presentation/widgets/chat_card.dart',
  'lib/domains/chat/chat/presentation/widgets/chat_input_area.dart',
  'lib/domains/chat/chat/presentation/widgets/message_bubble.dart',
  'lib/domains/chat/chat/presentation/widgets/new_chat_user_list_widget.dart',
  'lib/domains/chat/chat/presentation/utils/commerce_chat_navigation.dart',
];

const _forbiddenLiterals = <String>[
  // Chat list
  "'Messages'",
  "'Mark all as read'",
  "'Search chats...'",
  "'Verifikasi email Anda untuk memulai percakapan baru.'",
  "'Delete chat'",
  "'Delete chat?'",
  "'This will delete the chat for you. The other person will still be able to see it.'",
  "'Delete'",
  "'Cancel'",
  "'Chat dihapus'",
  "'Gagal menghapus chat. Silakan coba lagi.'",
  "'User ID tidak tersedia'",
  "'Semua chat ditandai sudah dibaca'",
  // New chat
  "'Select Contact'",
  "'Please log in first'",
  "'Search name or username...'",
  "'Bersihkan'",
  "'Search user to start a chat'",
  "'Type a name or username'",
  "'Failed to search users'",
  "'User not found'",
  "'Try a different keyword'",
  // Chat card
  "'Support'",
  "'Agent: '",
  "'No messages yet'",
  "'You: '",
  "'📷 Photo'",
  "'🎥 Video'",
  "'📎 File'",
  "'💰 Nego'",
  "'🚚 Ongkir'",
  "'📎 Media'",
  // Composer
  "'Replying to...'",
  "'Message content preview...'",
  "'Type a message...'",
  "'Tutup'",
  // Message bubble
  "'Opsi produk'",
  "'Attachment'",
  "'Gagal terkirim'",
  "'Gagal terkirim · Coba lagi'",
  // New-chat user row
  "?? 'User'",
  // Commerce navigation
  "'Anda tidak dapat membuka chat untuk produk Anda sendiri'",
];

const _keys = <String>[
  'chatListTitle',
  'chatListMarkAllRead',
  'chatListSearchHint',
  'chatEmailVerifyNewConversation',
  'chatListDeleteAction',
  'chatListMarkAllReadSuccess',
  'chatListDeleteTitle',
  'chatListDeleteBody',
  'chatListDeleteConfirm',
  'chatDialogCancel',
  'chatListDeleted',
  'chatListDeleteFailed',
  'chatListUserIdUnavailable',
  'newChatTitle',
  'newChatLoginRequired',
  'newChatSearchHint',
  'newChatSearchClear',
  'newChatEmptyTitle',
  'newChatEmptyBody',
  'newChatErrorTitle',
  'newChatNoResultsTitle',
  'newChatNoResultsBody',
  'chatSupportLabel',
  'chatAgentName',
  'chatNoMessages',
  'chatYouPreview',
  'chatPreviewPhoto',
  'chatPreviewVideo',
  'chatPreviewFile',
  'chatPreviewNegotiation',
  'chatPreviewShipping',
  'chatPreviewMedia',
  'chatReplyingTo',
  'chatReplyPreviewPlaceholder',
  'chatComposerHint',
  'chatProductMenuTooltip',
  'chatAttachmentFallback',
  'chatSendFailed',
  'chatSendFailedRetry',
  'chatUnknownUser',
  'chatCannotOpenOwnProduct',
];

void main() {
  test('chat core surfaces own no hardcoded UI copy', () {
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

  test('chat helper providers carry no display copy', () {
    final source = File(
      'lib/domains/chat/chat/presentation/providers/chat_providers.dart',
    ).readAsStringSync();
    expect(source, isNot(contains("'Unknown'")));
    expect(source, isNot(contains('otherParticipantNameProvider')));
  });

  test('every chat core key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
