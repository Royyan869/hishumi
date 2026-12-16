// CHAT BATCH 4A-2 (CHAT DETAIL + ATTACHMENT LABELS + DAY PILL) — NEGATIVE
// CONTRACT.
//
// Chat detail owns copy through the localization catalog only, the day pill
// uses localized labels plus the canonical locale-aware date formatter, and the
// attachment data layer never fabricates display copy.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _screen =
    'lib/domains/chat/chat/presentation/screens/chat_detail_screen.dart';
const _attachmentMapper =
    'lib/domains/chat/attachment/mappers/attachment_mapper.dart';

const _forbiddenLiterals = <String>[
  "'Chat'",
  "'Loading...'",
  "'Info dukungan'",
  "'Info chat'",
  "'Online'",
  "'Failed to load messages'",
  "'Retry'",
  "'No messages yet'",
  "'Send a message to start the conversation'",
  "'Verifikasi email kamu diperlukan sebelum mengirim pesan.'",
  "'Tidak dapat mengirim pesan. Anda telah diblokir oleh pengguna ini.'",
  "'Gagal mengirim pesan. Silakan coba lagi.'",
  "'Gagal mengirim pesan. Coba lagi.'",
  "'Gagal menyinkronkan percakapan setelah koneksi pulih.'",
  "'Coba lagi'",
  "'Kirim pesan pembuka terlebih dahulu untuk melampirkan foto atau video.'",
  "'Lampirkan Produk'",
  "'For Sale atau Lelang'",
  "'Penawaran Ongkir'",
  "'Ongkir manual untuk pembeli ini'",
  "'Lampiran pesanan'",
  "'Lampiran produk'",
  "'Gagal membuka produk. Coba lagi.'",
  "'Gagal membuka For Sale. Coba lagi.'",
  "'Gagal membuka checkout'",
  "'Tawaran negosiasi terkirim'",
  "'Gagal mengirim tawaran. Coba lagi.'",
  "'Report Message'",
  "'Copy'",
  "'Pesan disalin'",
  "'ID: '",
  "'Report User'",
  "'Block'",
  "'Gagal memuat info chat'",
  "'Tidak dapat melaporkan diri sendiri'",
  "'Category: '",
  "'Status: '",
  "'Order ID: '",
  "'N/A'",
  "'this user'",
  "'Gagal memblokir. Coba lagi.'",
  "'Gagal membuka blokir. Coba lagi.'",
  "'Today'",
  "'Yesterday'",
];

const _keys = <String>[
  'chatDetailTitle',
  'chatLoading',
  'chatSupportInfoSemantic',
  'chatInfoSemantic',
  'chatOnline',
  'chatFailedLoadMessages',
  'chatRetry',
  'chatEmptyThreadBody',
  'chatEmailVerifySend',
  'chatBlockedCannotSend',
  'chatSendFailedRetryable',
  'chatSendFailedShort',
  'chatRecoveryFailed',
  'chatRetryLower',
  'chatAttachFirstMessageMedia',
  'chatAttachProduct',
  'chatAttachProductSubtitle',
  'chatShippingQuoteAction',
  'chatShippingQuoteSubtitle',
  'chatAuctionQuoteLabel',
  'chatAttachmentOrderCaption',
  'chatAttachmentProductCaption',
  'chatOpenProductFailed',
  'chatOpenForSaleFailed',
  'chatOpenCheckoutFailed',
  'chatNegotiationOfferSent',
  'chatNegotiationOfferFailed',
  'chatReportMessage',
  'chatCopyAction',
  'chatMessageCopied',
  'chatReportUser',
  'chatBlockAction',
  'chatLoadInfoFailed',
  'chatCannotReportSelf',
  'chatSupportInfoCategory',
  'chatSupportInfoStatus',
  'chatSupportInfoOrderId',
  'chatNotAvailable',
  'chatBlockConfirmTitle',
  'chatBlockConsequenceView',
  'chatBlockConsequenceVisibility',
  'chatBlockConsequenceChatHidden',
  'chatBlockConsequenceFollowRemoved',
  'chatBlockedSuccess',
  'chatBlockFailed',
  'chatUnknownDisplayName',
  'chatUnblockedSuccess',
  'chatUnblockFailed',
  'chatDayToday',
  'chatDayYesterday',
];

void main() {
  test('chat detail owns no hardcoded UI copy', () {
    final source = File(_screen).readAsStringSync();
    final offenders = <String>[
      for (final literal in _forbiddenLiterals)
        if (source.contains(literal)) literal,
    ];
    expect(
      offenders,
      isEmpty,
      reason: 'move this copy into the l10n catalog: $offenders',
    );
  });

  test('day pill uses catalog labels and the canonical date formatter', () {
    final source = File(_screen).readAsStringSync();
    expect(source, contains('context.l10n.chatDayToday'));
    expect(source, contains('context.l10n.chatDayYesterday'));
    expect(source, contains('context.formatters.formatDate('));
    expect(source, isNot(contains(r'${dateTime.day}/${dateTime.month}')));
  });

  test('attachment data layer never fabricates display copy', () {
    final source = File(_attachmentMapper).readAsStringSync();
    expect(source, isNot(contains("'Penawaran Lelang'")));
    expect(source, isNot(contains("'Penawaran Ongkir'")));
  });

  test('every chat detail key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}
