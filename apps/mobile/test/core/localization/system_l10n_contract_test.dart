// SYSTEM BATCH (SUPPORT + REPORT + NOTIFICATION RESIDUALS) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _supportList =
    'lib/domains/system/support/presentation/screens/'
    'support_tickets_list_screen.dart';
const _supportThread =
    'lib/domains/system/support/presentation/screens/'
    'support_ticket_thread_screen.dart';
const _preChat =
    'lib/domains/system/support/presentation/widgets/pre_chat_form_sheet.dart';
const _supportCard =
    'lib/domains/system/support/presentation/widgets/support_ticket_card.dart';
const _reportScreen =
    'lib/domains/system/report/presentation/screens/report_screen.dart';
const _reportSubmission =
    'lib/domains/system/report/presentation/screens/report_submission_screen.dart';
const _reportReason =
    'lib/domains/system/report/presentation/widgets/report_reason_selector.dart';
const _reportDescription =
    'lib/domains/system/report/presentation/widgets/report_description_field.dart';
const _reportFollowUp =
    'lib/domains/system/report/presentation/widgets/report_follow_up_dialog.dart';
const _myReports =
    'lib/domains/system/report/presentation/screens/my_reports_screen.dart';

const _notificationListPost =
    'lib/domains/system/notification/presentation/widgets/'
    'notification_list_post.dart';
const _notificationItem =
    'lib/domains/system/notification/presentation/widgets/'
    'notification_item_widget.dart';
const _notificationBanner =
    'lib/domains/system/notification/presentation/widgets/'
    'in_app_notification_banner.dart';
const _notificationNavigation =
    'lib/domains/system/notification/services/notification_navigation_service.dart';
const _fcmActionMapper =
    'lib/domains/system/notification/services/fcm_action_mapper.dart';
const _fcmMessageHandler =
    'lib/domains/system/notification/services/fcm_message_handler.dart';
const _notificationEntity =
    'lib/domains/system/notification/domain/entities/notification_entity.dart';

const _copyFiles = <String, List<String>>{
  _supportList: [
    "'My Support Tickets'",
    "'Please login to view your support tickets'",
    "'New Ticket'",
    "'View Ticket'",
  ],
  _supportThread: [
    "'Support Ticket'",
    "'Order #",
    "'Created ",
    "'Failed to load messages'",
    "'Ticket berhasil dibuat'",
    "'Tim support kami akan segera merespon'",
    "'Tulis balasan...'",
    "'Gagal mengirim pesan'",
    "'Support Team'",
    "'Customer'",
    "'Support Agent'",
    "'System'",
  ],
  _preChat: [
    "'Jelaskan masalah Anda dan kami akan menghubungi Anda ",
    "'Kategori'",
    "'Deskripsi'",
    "'Jelaskan masalah Anda secara singkat...'",
    "'Linked to Order #",
    "'Cancel'",
    "'Create Ticket'",
    "'Buat Tiket Bantuan'",
    "'Tiket dukungan dibuat. Kami akan segera merespons!'",
    "'Gagal membuat chat dukungan'",
    "'Gagal membuka chat. Coba lagi.'",
  ],
  _supportCard: ["'Order #", "'View Ticket'"],
  _reportScreen: [
    "'Report'",
    "'Unable to load report information. Please use the report '",
  ],
  _reportSubmission: [
    "'Report'",
    "'Submit Report'",
    "'This report will be reviewed and may result in content removal.'",
    "'This report will be reviewed by our team. Enforcement requires manual review.'",
    "'Report Submitted'",
    "'Thank you for helping keep our community safe.'",
    "'What happens next:'",
    "'This usually takes 24-48 hours'",
    "'take action if it violates our guidelines'",
    "'Want to block this user to prevent further contact?'",
    "'Got it'",
    "'Gagal mengirim laporan. Coba lagi.'",
  ],
  _reportReason: ["'Why are you reporting this?'"],
  _reportDescription: [
    "'Additional details (optional)'",
    "'Provide more context to help us understand the issue...'",
    "'include personal information like phone numbers or addresses.'",
  ],
  _reportFollowUp: [
    "'Report Submitted'",
    "'Would you also like to block",
    "'Block User'",
    "'No, Thanks'",
  ],
  _myReports: ["'My Reports'", "'Filter by status'", "'All Reports'"],
  _notificationListPost: ["'Hari ini'", "'Kemarin'"],
  _notificationNavigation: [
    "'Tutup'",
    "'Mengerti'",
    "'Maintenance System'",
    "'Mulai: ",
    "'Ends: ",
    "'Support ticket data tidak ditemukan'",
  ],
  _fcmActionMapper: [
    "'Lihat'",
    "'Lihat Post'",
    "'Balas'",
    "'Lihat Lelang'",
    "'Bayar Sekarang'",
    "'Lihat Order'",
    "'Lacak Paket'",
    "'Konfirmasi Terima'",
    "'Lihat Detail'",
  ],
  _fcmMessageHandler: ["'Notification'"],
};

/// Copy-FREE data layer: these services carry identity/data only — the typed
/// action is resolved here and the localized label is rendered by the banner
/// (which has the BuildContext). Their absence of `l10n.` is the proof.
const _copyFreeFiles = <String>[_fcmActionMapper, _fcmMessageHandler];

const _supportReportKeys = <String>[
  'supportTicketsTitle',
  'supportTicketsLoginRequired',
  'supportNewTicket',
  'supportViewTicket',
  'supportTicketThreadTitle',
  'supportOrderReference',
  'supportTicketCreatedAt',
  'supportTicketLoadMessagesFailed',
  'supportTicketSendFailed',
  'supportTicketCreatedTitle',
  'supportTicketCreatedBody',
  'supportReplyHint',
  'supportSenderYou',
  'supportSenderTeam',
  'supportSenderCustomer',
  'supportSenderAgent',
  'supportSenderSystem',
  'supportCreateTicketTitle',
  'supportPreChatIntro',
  'supportFormCategoryLabel',
  'supportDescriptionLabel',
  'supportDescriptionHint',
  'supportLinkedOrder',
  'supportCreateTicketAction',
  'supportTicketCreateSuccess',
  'supportTicketCreateFailed',
  'supportOpenChatFailed',
  'reportTitle',
  'reportInvalidTarget',
  'reportSubmitAction',
  'reportWarningManualReview',
  'reportWarningV1',
  'reportSubmittedTitle',
  'reportSubmittedThanks',
  'reportSubmittedNextTitle',
  'reportSubmittedEta',
  'reportSubmittedEnforcement',
  'reportSubmittedBlockSuggestion',
  'reportGotIt',
  'reportSubmitFailed',
  'reportReasonHeader',
  'reportAdditionalDetails',
  'reportDescriptionHint',
  'reportDescriptionPrivacy',
  'reportFollowUpMessage',
  'reportBlockUser',
  'reportNoThanks',
  'reportFilterTooltip',
  'reportFilterAll',
];

const _notificationKeys = <String>[
  'notificationActionView',
  'notificationActionViewPost',
  'notificationActionReply',
  'notificationActionViewAuction',
  'notificationActionPayNow',
  'notificationActionViewOrder',
  'notificationActionTrackPackage',
  'notificationActionConfirmReceipt',
  'notificationActionViewDetail',
  'notificationMaintenanceTitle',
  'notificationMaintenanceStart',
  'notificationMaintenanceEnd',
  'notificationSupportTicketNotFound',
  'notificationUnderstood',
  'notificationDateToday',
  'notificationDateYesterday',
  'notificationDefaultTitle',
];

const _reusedKeys = <String>[
  'close',
  'chatDialogCancel',
  'settingsMyReportsTitle',
];

void main() {
  test('system surfaces own no hardcoded UI copy', () {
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

  test('system surfaces resolve copy through the catalog', () {
    for (final path in _copyFiles.keys) {
      if (_copyFreeFiles.contains(path)) continue;
      expect(
        File(path).readAsStringSync(),
        contains('l10n.'),
        reason: '$path must read copy from the l10n catalog',
      );
    }
  });

  test('notification banner actions are typed, not copy', () {
    final mapper = File(_fcmActionMapper).readAsStringSync();
    expect(mapper, contains('NotificationBannerAction.'));
    expect(mapper, isNot(contains('label:')));
    final banner = File(_notificationBanner).readAsStringSync();
    expect(banner, contains('notificationBannerActionLabel(context.l10n'));
    expect(banner, contains('notificationDefaultTitle'));
  });

  test('notification relative time uses the presentation authority', () {
    expect(
      File(_notificationItem).readAsStringSync(),
      contains('context.formatRelativeTime'),
    );
    final entity = File(_notificationEntity).readAsStringSync();
    for (final literal in const [
      "'weeks ago'",
      "'days ago'",
      "'hours ago'",
      "'minutes ago'",
      "'Just now'",
      'String get timeAgo',
    ]) {
      expect(entity, isNot(contains(literal)), reason: 'domain copy: $literal');
    }
  });

  test(
    'notification day headers use the catalog and locale date formatter',
    () {
      final source = File(_notificationListPost).readAsStringSync();
      expect(source, contains('notificationDateToday'));
      expect(source, contains('notificationDateYesterday'));
      expect(source, contains('context.formatters.formatDate'));
    },
  );

  test('every system key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    final missing = <String>[];
    for (final key in [
      ..._supportReportKeys,
      ..._notificationKeys,
      ..._reusedKeys,
    ]) {
      if (!id.contains('"$key"')) missing.add('app_id.arb missing $key');
      if (!en.contains('"$key"')) missing.add('app_en.arb missing $key');
    }
    expect(missing, isEmpty, reason: missing.join(', '));
  });
}
