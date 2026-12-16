import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/utils/chat_identity_display.dart';
import 'package:hishumi/domains/system/support/domain/domain.dart';
import 'package:hishumi/domains/system/support/presentation/utils/support_category_label.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/widgets/count_badge.dart';
import 'package:hishumi/shared/widgets/profile_avatar.dart';
import 'package:hishumi/shared/widgets/verified_badge.dart';
import 'package:hishumi/shared/presentation/labels/relative_time_labels.dart';

/// Chat Card Widget
///
/// Displays a single chat item in the chat list.
class ChatCard extends ConsumerWidget {
  final Chat chat;
  final VoidCallback onTap;
  final VoidCallback? onLongPress;

  const ChatCard({
    super.key,
    required this.chat,
    required this.onTap,
    this.onLongPress,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final currentUserId = ref.watch(currentUserIdProvider);

    if (chat.isSupportChat) {
      return _buildSupportChatCard(context, currentUserId);
    }

    return _buildPrivateChatCard(context, currentUserId);
  }

  Widget _buildPrivateChatCard(BuildContext context, String currentUserId) {
    final otherUserId = chat.getOtherParticipantId(currentUserId);
    final otherUserAvatar = chat.participantAvatars[otherUserId];
    final unreadCount = chat.roomUnreadCount;
    final colorScheme = Theme.of(context).colorScheme;

    // E4.3 — Chat-participant lifecycle redaction via the canonical peer
    // identity resolver. Slot-persistence is preserved: the chat room
    // remains tappable (the InkWell still opens the conversation), only
    // the participant identity collapses — degraded → redaction
    // placeholder, active-but-nameless → neutral unavailable label.
    // Active + null / unknown / missing lifecycle falls through to the
    // same rendering. No UUID, prefix, or synthetic name is ever shown.
    final otherLifecycle = chat.getOtherParticipantLifecycle(currentUserId);
    final participantDegraded = otherLifecycle.isDegraded;
    final peerHandle = resolveChatPeerHandle(
      chat.participantNames,
      otherUserId,
    );
    final participantDisplayName = resolveChatPeerDisplayName(
      l10n: context.l10n,
      participantNames: chat.participantNames,
      otherUserId: otherUserId,
      lifecycle: otherLifecycle,
    );

    return InkWell(
      onTap: onTap,
      onLongPress: onLongPress,
      child: Container(
        padding: const EdgeInsets.symmetric(
          horizontal: AppMetrics.p16,
          vertical: AppMetrics.p12,
        ),
        decoration: BoxDecoration(
          border: Border(
            bottom: BorderSide(color: colorScheme.outlineVariant, width: 0.5),
          ),
        ),
        child: Row(
          children: [
            _buildAvatar(
              otherUserAvatar,
              otherUserId,
              degraded: participantDegraded,
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: _buildHeader(
                          context,
                          participantDisplayName,
                          degraded:
                              participantDegraded || peerHandle.isEmpty,
                          isKycVerified:
                              !participantDegraded &&
                              chat.getOtherParticipantKycVerified(
                                currentUserId,
                              ),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Flexible(
                        fit: FlexFit.tight,
                        child: SizedBox(
                          width: 88,
                          child: chat.updatedAt != null
                              ? _buildTimestamp(context)
                              : null,
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 4),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(
                        child: _buildLastMessage(context, currentUserId),
                      ),
                      const SizedBox(width: 8),
                      _buildTrailing(context, unreadCount),
                    ],
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildSupportChatCard(BuildContext context, String currentUserId) {
    final unreadCount = chat.roomUnreadCount;
    final colorScheme = Theme.of(context).colorScheme;

    return InkWell(
      onTap: onTap,
      onLongPress: onLongPress,
      child: Container(
        padding: const EdgeInsets.symmetric(
          horizontal: AppMetrics.p16,
          vertical: AppMetrics.p12,
        ),
        decoration: BoxDecoration(
          color: chat.supportStatus == SupportStatus.open
              ? colorScheme.secondary.withValues(alpha: 0.08)
              : null,
          border: Border(
            bottom: BorderSide(color: colorScheme.outlineVariant, width: 0.5),
          ),
        ),
        child: Row(
          children: [
            _buildSupportAvatar(context),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(child: _buildSupportHeader(context)),
                      const SizedBox(width: 8),
                      Flexible(
                        fit: FlexFit.tight,
                        child: SizedBox(
                          width: 88,
                          child: chat.updatedAt != null
                              ? _buildTimestamp(context)
                              : null,
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 4),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(
                        child: _buildLastMessage(context, currentUserId),
                      ),
                      const SizedBox(width: 8),
                      _buildTrailing(context, unreadCount),
                    ],
                  ),
                  if (chat.supportCategory != null) ...[
                    const SizedBox(height: 4),
                    _buildSupportCategoryChip(context),
                  ],
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildAvatar(String? avatarUrl, String userId, {bool degraded = false}) {
    // E4.3 — Degraded or nameless participants always render the neutral
    // fallback (no NetworkImage of a redacted account, no initials anywhere).
    // Canonical avatar: user photo or user icon.
    return ProfileAvatar(
      userId: userId,
      size: 56,
      imageUrl: (!degraded && avatarUrl != null && avatarUrl.isNotEmpty)
          ? avatarUrl
          : null,
    );
  }

  Widget _buildSupportAvatar(BuildContext context) {
    return CircleAvatar(
      radius: 28,
      backgroundColor: Theme.of(context).colorScheme.primaryContainer,
      child: Icon(
        Icons.support_agent,
        color: Theme.of(context).colorScheme.onPrimaryContainer,
      ),
    );
  }

  Widget _buildHeader(
    BuildContext context,
    String userName, {
    bool degraded = false,
    bool isKycVerified = false,
  }) {
    final colorScheme = Theme.of(context).colorScheme;
    return Row(
      children: [
        Expanded(
          child: Text(
            userName,
            style: context.typeRoles.titleCompact.copyWith(
              fontWeight: FontWeight.w600,
              // E4.3 - Degraded identity: italic + muted color so the
              // redaction placeholder is visually distinct from a real
              // username. Matches the E3.1 comment-author treatment.
              fontStyle: degraded ? FontStyle.italic : FontStyle.normal,
              color: degraded ? colorScheme.onSurfaceVariant : null,
            ),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
          ),
        ),
        if (!degraded && isKycVerified) ...[
          const SizedBox(width: 4),
          const VerifiedBadge(),
        ],
      ],
    );
  }

  Widget _buildSupportHeader(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Row(
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                context.l10n.chatSupportLabel,
                style: context.typeRoles.titleCompact.copyWith(
                  fontWeight: FontWeight.w600,
                ),
              ),
              if (chat.assignedAdminName != null)
                Text(
                  context.l10n.chatAgentName(chat.assignedAdminName!),
                  style: context.typeRoles.labelMicro.copyWith(
                    color: colorScheme.onSurfaceVariant,
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildTimestamp(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final timeStr = context.formatRelativeTime(
      chat.updatedAt ?? chat.createdAt,
    );

    return Text(
      timeStr,
      textAlign: TextAlign.end,
      style: context.typeRoles.labelMicro.copyWith(
        color: colorScheme.onSurfaceVariant,
      ),
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
    );
  }

  Widget _buildLastMessage(BuildContext context, String currentUserId) {
    final colorScheme = Theme.of(context).colorScheme;
    if (chat.lastMessage == null) {
      return Text(
        context.l10n.chatNoMessages,
        style: context.typeRoles.bodyDense.copyWith(
          color: colorScheme.onSurfaceVariant,
        ),
        maxLines: 2,
        overflow: TextOverflow.ellipsis,
      );
    }

    final message = chat.lastMessage!;
    if (message.isHidden) {
      return Text(
        context.l10n.hiddenMessageByModerator,
        style: context.typeRoles.bodyDense.copyWith(
          color: colorScheme.onSurfaceVariant,
        ),
        maxLines: 2,
        overflow: TextOverflow.ellipsis,
      );
    }

    final preview = _getMessagePreview(context.l10n, message);
    final text = message.isFromUser(currentUserId)
        ? context.l10n.chatYouPreview(preview)
        : preview;

    return Text(
      text,
      style: context.typeRoles.bodyDense.copyWith(color: colorScheme.onSurface),
      maxLines: 2,
      overflow: TextOverflow.ellipsis,
    );
  }

  String _getMessagePreview(AppLocalizations l10n, Message message) {
    switch (message.type) {
      case MessageType.image:
        return message.content.trim().isNotEmpty
            ? message.content
            : l10n.chatPreviewPhoto;
      case MessageType.video:
        return message.content.trim().isNotEmpty
            ? message.content
            : l10n.chatPreviewVideo;
      case MessageType.file:
        return message.content.trim().isNotEmpty
            ? message.content
            : l10n.chatPreviewFile;
      case MessageType.system:
        return message.content;
      case MessageType.negotiationProposal:
        return l10n.chatPreviewNegotiation;
      case MessageType.shippingQuote:
        return l10n.chatPreviewShipping;
      case MessageType.text:
        if (message.content.trim().isNotEmpty) return message.content;
        // A media-only message carries no type on the room-list wire. Use the
        // canonical has_media signal with a media-neutral label instead of
        // guessing image/video from a URL.
        if (message.hasMedia) return l10n.chatPreviewMedia;
        return message.content;
    }
  }

  Widget _buildSupportCategoryChip(BuildContext context) {
    if (chat.supportCategory == null) return const SizedBox.shrink();

    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p8,
        vertical: AppMetrics.p4,
      ),
      decoration: BoxDecoration(
        color: _getSupportCategoryColor().withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(AppShape.r4),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            _getSupportCategoryIcon(),
            size: AppIconSize.inlineGlyph,
            color: _getSupportCategoryColor(),
          ),
          const SizedBox(width: 4),
          Text(
            _getSupportCategoryLabel(context),
            style: context.typeRoles.labelMicro.copyWith(
              color: _getSupportCategoryColor(),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildTrailing(BuildContext context, int unreadCount) {
    return Column(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      crossAxisAlignment: CrossAxisAlignment.end,
      children: [
        if (unreadCount > 0)
          CountBadge(
            count: unreadCount,
            backgroundColor: Theme.of(context).colorScheme.primary,
            foregroundColor: Theme.of(context).colorScheme.onPrimary,
          )
        else if (chat.isSupportChat &&
            chat.supportStatus == SupportStatus.resolved)
          Icon(
            Icons.check_circle,
            size: AppIconSize.action,
            color: Theme.of(context).colorScheme.outline,
          ),
      ],
    );
  }

  /// CANONICAL category colour: the `CategoryConfig` palette in the support
  /// domain — the same authority the ticket list, ticket thread, and pre-chat
  /// sheet render from (one category, one colour). The old statusColors
  /// switch was a second map that collapsed nine categories into five hues
  /// and disagreed with those screens on every category.
  Color _getSupportCategoryColor() => Color(
    CategoryConfig.get(
      chat.supportCategory ?? SupportCategory.other,
    ).colorValue,
  );

  IconData _getSupportCategoryIcon() {
    return switch (chat.supportCategory) {
      SupportCategory.paymentIssue => Icons.payment,
      SupportCategory.refundRequest => Icons.currency_exchange,
      SupportCategory.orderIssue => Icons.shopping_bag,
      SupportCategory.shippingIssue => Icons.local_shipping,
      SupportCategory.accountIssue => Icons.account_circle,
      SupportCategory.productIssue => Icons.sell,
      SupportCategory.dispute => Icons.gavel,
      SupportCategory.technicalIssue => Icons.bug_report,
      SupportCategory.other || null => Icons.help_outline,
    };
  }

  /// Localized label for the support category chip — same authority as the
  /// support ticket surfaces. The raw `wireValue` is identity and must never
  /// reach the user as display text.
  String _getSupportCategoryLabel(BuildContext context) {
    return (chat.supportCategory ?? SupportCategory.other).label(context.l10n);
  }
}
