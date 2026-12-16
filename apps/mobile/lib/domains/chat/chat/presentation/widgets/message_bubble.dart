import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
// E4.3 — import AppColors directly (not via core/core.dart) to keep the
// dependency surface explicit. The chat-entities `MessageStatus` consumed by
// this widget must stay the single MessageStatus in scope.
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/utils/chat_identity_display.dart';
import 'package:hishumi/domains/chat/chat/presentation/utils/chat_lifecycle_redaction.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/chat_resource_projection_card.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/widgets/negotiation_proposal_card.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/widgets/attachment_widget.dart' as widget_lib;
import 'package:hishumi/shared/object/presentation/widgets/object_preview_card.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/widgets/media_tile.dart';
import 'package:hishumi/shared/widgets/media_viewer_widget.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';

/// Message Bubble Widget
///
/// Displays a single message in a chat.
/// Supports rendering commerce attachments (forSale, quote, negotiation).
///
/// **TRUTH HARDENING:** Automatically fetches live status for commerce attachments
/// to display honest availability/bidding status.
class MessageBubble extends ConsumerWidget {
  final Message message;
  final bool isFromUser;
  final bool showAvatar;
  final VoidCallback? onLongPress;
  final VoidCallback? onTap;
  final VoidCallback? onPurchase;

  /// DEAL → checkout intent from the commerce-owned negotiation proposal
  /// card. Wired by the chat screen, which resolves checkout (product id,
  /// trust gate, negotiation binding) — chat never handles commerce.
  final VoidCallback? onDealBuy;
  final String? currentUserId;

  /// Offered on a failed send only: the bubble itself carries the retry, so a
  /// failure never ends as a snackbar the user has already missed.
  final VoidCallback? onRetry;

  /// Product-bubble `⋮` action menu. Offered only when the surface decides the
  /// bubble refers to a product AND the viewer holds the seller capability; it
  /// is NEVER a primary CTA on the card. Null hides the affordance entirely.
  final VoidCallback? onProductMenu;

  const MessageBubble({
    super.key,
    required this.message,
    required this.isFromUser,
    this.showAvatar = true,
    this.onLongPress,
    this.onTap,
    this.onPurchase,
    this.onDealBuy,
    this.currentUserId,
    this.onRetry,
    this.onProductMenu,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Align(
      alignment: isFromUser ? Alignment.centerRight : Alignment.centerLeft,
      child: Container(
        margin: EdgeInsets.only(
          left: isFromUser ? AppMetrics.p48 : AppMetrics.p8,
          right: isFromUser ? AppMetrics.p8 : AppMetrics.p48,
          bottom: AppMetrics.p4,
          top: AppMetrics.p4,
        ),
        child: Column(
          crossAxisAlignment: isFromUser
              ? CrossAxisAlignment.end
              : CrossAxisAlignment.start,
          children: [
            GestureDetector(
              onLongPress: onLongPress,
              child: _buildBubble(context, ref),
            ),
            if (showAvatar) _buildSenderInfo(context),
          ],
        ),
      ),
    );
  }

  /// Whether the bubble body is dominated by card/attachment content that
  /// already carries its own internal padding and visual border.
  ///
  /// Covers every card path: object reference, negotiation proposal, shipping
  /// quote, location, and server-resolved resource projection.
  bool get _hasCardContent =>
      message.hasAttachment || message.resourceProjection != null;

  /// Bubble content padding adapts to the dominant content type.
  ///
  /// Card/attachment content already carries its own internal padding (p8–p12)
  /// and a visible border. The bubble therefore tightens to h8/v8 so the card
  /// fills the bubble without a double-inset gap between the bubble edge and
  /// the card frame.
  ///
  /// Plain text, media, and file content keep the generous h16/v12 reading
  /// padding — no inner card border competes with the bubble edge.
  EdgeInsets get _bubblePadding {
    if (_hasCardContent) {
      return const EdgeInsets.symmetric(
        horizontal: AppMetrics.p8,
        vertical: AppMetrics.p8,
      );
    }
    return const EdgeInsets.symmetric(
      horizontal: AppMetrics.p16,
      vertical: AppMetrics.p12,
    );
  }

  Widget _buildBubble(BuildContext context, WidgetRef ref) {
    final colorScheme = Theme.of(context).colorScheme;
    final backgroundColor = isFromUser
        ? colorScheme.primary
        : colorScheme.surfaceContainerHigh;

    final textColor = isFromUser
        ? colorScheme.onPrimary
        : colorScheme.onSurface;

    // Empty/whitespace text renders no slot: attachment/card/footer follow
    // directly without a blank text line.
    final hasText = message.content.trim().isNotEmpty;

    return Container(
      padding: _bubblePadding,
      decoration: BoxDecoration(
        color: backgroundColor,
        borderRadius: BorderRadius.circular(AppShape.r20),
      ),
      constraints: BoxConstraints(
        maxWidth: MediaQuery.of(context).size.width * 0.75,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (message.isHidden)
            _buildHiddenMessage(context, textColor)
          else ...[
            if (message.replyToId != null) _buildReplyPreview(context),
            _buildProductContext(context, ref),
            // A flat chain: each message type owns exactly one body. The old
            // nesting bound every `else if` to the inner `hasText`, making
            // media/file/system bodies unreachable.
            // A send still in flight renders the sender's own files. This
            // branch precedes the delivered-media branches because an
            // optimistic row has no server media yet.
            if (message.localMedia.isNotEmpty)
              _buildLocalMediaMessage(context, textColor)
            else if (message.type == MessageType.text)
              hasText
                  ? _buildTextMessage(context, textColor)
                  : const SizedBox.shrink()
            else if (message.type == MessageType.image ||
                message.type == MessageType.video)
              _buildMediaMessage(context, textColor)
            else if (message.type == MessageType.file)
              _buildFileMessage(context)
            else if (message.type == MessageType.system)
              _buildSystemMessage(context),
          ],
          _buildMessageFooter(context, textColor),
        ],
      ),
    );
  }

  /// Product-context section of the bubble: the resource card the message
  /// refers to (canonical projection or transport snapshot).
  ///
  /// When the surface offers the seller-only product action, a `⋮` (More)
  /// affordance is overlaid on the card's top-right corner. It is deliberately
  /// NOT a CTA inside the card: the card stays display/navigation only and the
  /// product itself is the entry context.
  Widget _buildProductContext(BuildContext context, WidgetRef ref) {
    // No product content: render nothing so the bubble column adds no slot.
    if (!message.hasAttachment && message.resourceProjection == null) {
      return const SizedBox.shrink();
    }
    final section = Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (message.hasAttachment) _buildAttachment(context, ref),
        if (message.resourceProjection != null)
          _buildResourceProjection(context),
      ],
    );

    if (onProductMenu == null) return section;

    return Stack(
      clipBehavior: Clip.none,
      children: [
        section,
        Positioned(
          top: 0,
          right: 0,
          child: IconButton(
            onPressed: onProductMenu,
            iconSize: AppIconSize.action,
            visualDensity: VisualDensity.compact,
            padding: EdgeInsets.zero,
            constraints: const BoxConstraints(minWidth: 32, minHeight: 32),
            tooltip: context.l10n.chatProductMenuTooltip,
            icon: Icon(
              Icons.more_vert,
              semanticLabel: context.l10n.chatProductMenuTooltip,
            ),
          ),
        ),
      ],
    );
  }

  Widget _buildHiddenMessage(BuildContext context, Color textColor) {
    return Text(
      context.l10n.hiddenMessageByModerator,
      style: TextStyle(
        color: textColor.withValues(alpha: 0.9),
        fontStyle: FontStyle.italic,
      ),
    );
  }

  Widget _buildTextMessage(BuildContext context, Color textColor) {
    // Long-press must reach the bubble's action sheet (copy / report). A
    // SelectableText swallows that gesture for text selection and made the
    // canonical message-options surface unreachable.
    return Text(message.content, style: TextStyle(color: textColor));
  }

  /// ONE renderer for every media message (image OR video, one or many).
  ///
  /// The backend projects an ordered `media_urls` list and the message type is
  /// derived from it on read, so the bubble never needs a per-type branch: it
  /// renders each url as a foto tile or a video tile, then the caption when the
  /// sender wrote one. A caption-less media message simply has no body.
  Widget _buildMediaMessage(BuildContext context, Color textColor) {
    final items = message.media.isNotEmpty
        ? message.media
        : [
            for (final url in message.mediaUrls)
              ChatMediaItem(
                url: url,
                type: MediaUploadOrchestrator.isVideoUrl(url)
                    ? 'video'
                    : 'image',
              ),
          ];
    if (items.isEmpty) return const SizedBox.shrink();

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (var i = 0; i < items.length; i++) ...[
          _buildMediaTile(context, items[i]),
          if (i != items.length - 1) const SizedBox(height: 8),
        ],
        if (message.content.trim().isNotEmpty) ...[
          const SizedBox(height: 8),
          _buildTextMessage(context, textColor),
        ],
      ],
    );
  }

  /// In-flight preview of the files the sender just picked.
  ///
  /// The bubble exists before the upload round trip, so these local files are
  /// the only display source until the server message replaces the row. The
  /// frame and renderer are the SAME ones a delivered media message uses.
  Widget _buildLocalMediaMessage(BuildContext context, Color textColor) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (var i = 0; i < message.localMedia.length; i++) ...[
          _buildLocalMediaTile(context, message.localMedia[i]),
          if (i != message.localMedia.length - 1) const SizedBox(height: 8),
        ],
        if (message.content.trim().isNotEmpty) ...[
          const SizedBox(height: 8),
          _buildTextMessage(context, textColor),
        ],
      ],
    );
  }

  /// One in-flight file: the SAME tile as a delivered message, plus the
  /// transport state that belongs to this row (upload progress / failure).
  Widget _buildLocalMediaTile(BuildContext context, LocalMediaPreview item) {
    final scheme = Theme.of(context).colorScheme;
    final failed = item.state == LocalMediaState.failed;
    final uploading =
        item.state == LocalMediaState.uploading ||
        item.state == LocalMediaState.waiting;

    return ClipRRect(
      borderRadius: BorderRadius.circular(AppShape.r12),
      child: AspectRatio(
        aspectRatio: 4 / 5,
        child: Stack(
          fit: StackFit.expand,
          children: [
            MediaTile(
              url: '',
              localPath: item.path,
              kind: item.isVideo ? MediaKind.video : MediaKind.image,
              status: failed
                  ? MediaProcessingStatus.failed
                  : MediaProcessingStatus.ready,
            ),
            if (uploading)
              ColoredBox(
                color: scheme.scrim.withValues(alpha: 0.32),
                child: Center(
                  child: SizedBox(
                    width: 24,
                    height: 24,
                    child: CircularProgressIndicator(
                      strokeWidth: 2,
                      value: item.progress > 0 ? item.progress : null,
                      color: scheme.onPrimary,
                    ),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }

  /// Chat media tile: 4:5 cover frame (media law 2026-10-14 — tile fully
  /// filled, no letterbox), capped height, tap opens the canonical fullscreen
  /// viewer at the tapped index — same viewer as content detail.
  Widget _buildMediaTile(BuildContext context, ChatMediaItem item) {
    final isVideo =
        item.isVideo || MediaUploadOrchestrator.isVideoUrl(item.url);
    final index = message.mediaUrls.indexOf(item.url);
    final hasPoster = item.thumbnailUrl?.trim().isNotEmpty ?? false;
    final status = isVideo && !hasPoster
        ? MediaProcessingStatus.processing
        : MediaProcessingStatus.ready;

    return GestureDetector(
      onTap: () => _openMediaViewer(context, index < 0 ? 0 : index),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(AppShape.r12),
        // ONE shared media renderer: poster when verified, play mat while the
        // video poster is processing, original/medium for images.
        child: AspectRatio(
          aspectRatio: 4 / 5,
          child: MediaTile(
            url: item.url,
            kind: isVideo ? MediaKind.video : MediaKind.image,
            thumbnailUrl: item.thumbnailUrl,
            status: status,
          ),
        ),
      ),
    );
  }

  void _openMediaViewer(BuildContext context, int initialIndex) {
    if (message.mediaUrls.isEmpty) return;
    final media = <MediaEntity>[];
    for (var i = 0; i < message.mediaUrls.length; i++) {
      final url = message.mediaUrls[i].trim();
      if (url.isEmpty) continue;
      media.add(
        MediaEntity(
          id: '${message.id}-m$i',
          originalUrl: url,
          type: MediaUploadOrchestrator.isVideoUrl(url)
              ? MediaType.video
              : MediaType.image,
          position: i,
          createdAt: DateTime.now(),
        ),
      );
    }
    if (media.isEmpty) return;
    showDialog(
      context: context,
      barrierColor: Theme.of(context).colorScheme.scrim.withValues(alpha: 0.87),
      builder: (_) => MediaViewerWidget(
        media: media,
        initialIndex: initialIndex.clamp(0, media.length - 1),
        title: message.senderName.isNotEmpty ? message.senderName : null,
      ),
    );
  }

  Widget _buildFileMessage(BuildContext context) {
    final fileName = message.content.trim().isNotEmpty
        ? message.content
        : context.l10n.chatAttachmentFallback;

    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        const Icon(Icons.attach_file, size: AppIconSize.action),
        const SizedBox(width: 8),
        Flexible(child: Text(fileName, style: context.typeRoles.bodyDense)),
        const SizedBox(width: 8),
        const Icon(Icons.download, size: AppIconSize.action),
      ],
    );
  }

  Widget _buildSystemMessage(BuildContext context) {
    return Center(
      child: Container(
        padding: const EdgeInsets.symmetric(
          horizontal: AppMetrics.p12,
          vertical: AppMetrics.p8,
        ),
        decoration: BoxDecoration(
          color: Theme.of(context).colorScheme.surfaceContainerHighest,
          borderRadius: BorderRadius.circular(AppShape.r12),
        ),
        child: Text(
          message.content,
          style: context.typeRoles.labelMicro.copyWith(
            color: Theme.of(context).colorScheme.onSurfaceVariant,
            fontStyle: FontStyle.italic,
          ),
        ),
      ),
    );
  }

  Widget _buildReplyPreview(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final replyInk = isFromUser
        ? colorScheme.onPrimary.withValues(alpha: 0.7)
        : colorScheme.onSurfaceVariant;
    return Container(
      margin: const EdgeInsets.only(bottom: AppMetrics.p8),
      padding: const EdgeInsets.all(AppMetrics.p8),
      decoration: BoxDecoration(
        color: colorScheme.onSurface.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Row(
        children: [
          Container(
            width: 4,
            height: 40,
            decoration: BoxDecoration(
              color: isFromUser
                  ? colorScheme.onPrimary.withValues(alpha: 0.5)
                  : colorScheme.onSurface.withValues(alpha: 0.2),
              borderRadius: BorderRadius.circular(AppShape.r4),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  _senderLabelForReplyPreview(),
                  style: context.typeRoles.labelMicro.copyWith(
                    color: replyInk,
                    fontWeight: FontWeight.bold,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  message.content,
                  style: context.typeRoles.labelMicro.copyWith(color: replyInk),
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildAttachment(BuildContext context, WidgetRef ref) {
    if (!message.hasAttachment) return const SizedBox.shrink();

    // ========================================================================
    // OBJECT RESOLVER INTEGRATION (SAFE MODE)
    // ========================================================================
    // Handle ShareReference (forSale, auction, content)
    // ========================================================================
    if (message.objectReference != null) {
      // The canonical authority for a resource-bearing row is the
      // server-resolved projection. When it is present, the projection card is
      // the display and the client-cached transport preview is suppressed
      // (never two representations of the same resource).
      if (message.resourceProjection != null) {
        return const SizedBox.shrink();
      }
      // No projection (e.g. rows persisted before the projection authority
      // existed): render the transport snapshot the message already carries.
      // Display-only — no resolver call, no derived status, no money.
      return Padding(
        padding: const EdgeInsets.only(bottom: AppMetrics.p8),
        child: ObjectPreviewCard(
          reference: message.objectReference!,
          onTap: onTap,
          showTypeBadge: true,
        ),
      );
    }

    // ========================================================================
    // WORKFLOW PAYLOAD ATTACHMENTS
    // ========================================================================
    // Handle Negotiation, Shipping, Location attachments
    // These use the legacy widget_lib.AttachmentWidget
    // ========================================================================

    // Handle live backend Negotiation Proposal (initial / counter).
    // NEGOTIATION ATTACHMENT PURGE (Z3): negotiation_offer and
    // negotiation_result are forbidden legacy types with no producer.
    // The card is COMMERCE-OWNED (chat only mounts it + forwards Beli).
    if (message.negotiationProposal != null) {
      return Padding(
        padding: const EdgeInsets.only(bottom: AppMetrics.p8),
        child: NegotiationProposalCard(
          attachment: message.negotiationProposal!,
          // Transport truth: whose bubble is this. The card shows CTAs only
          // on the OPPONENT's latest proposal.
          isFromCurrentUser: isFromUser,
          onDealBuy: onDealBuy,
        ),
      );
    }

    // Handle Shipping Quote attachment
    if (message.shippingQuote != null) {
      return Padding(
        padding: const EdgeInsets.only(bottom: AppMetrics.p8),
        child: widget_lib.AttachmentWidget(
          attachment: message.shippingQuote!,
          isFromCurrentUser: isFromUser,
          onTap: onTap,
          onPurchase: onPurchase,
          currentUserId: currentUserId,
        ),
      );
    }

    // Handle Location attachment
    if (message.location != null) {
      return Padding(
        padding: const EdgeInsets.only(bottom: AppMetrics.p8),
        child: widget_lib.AttachmentWidget(
          attachment: message.location!,
          isFromCurrentUser: isFromUser,
          onTap: onTap,
          onPurchase: onPurchase,
          currentUserId: currentUserId,
        ),
      );
    }

    return const SizedBox.shrink();
  }

  /// Renders the server-resolved resource projection — the resource this
  /// message is about. Display + navigation only; no Commerce business logic.
  Widget _buildResourceProjection(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: AppMetrics.p8),
      child: ChatResourceProjectionCard(
        resourceProjection: message.resourceProjection!,
      ),
    );
  }

  Widget _buildMessageFooter(BuildContext context, Color textColor) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          context.formatters.formatTime(message.createdAt),
          style: context.typeRoles.labelMicro.copyWith(
            color: textColor.withValues(alpha: 0.7),
          ),
        ),
        const SizedBox(width: 4),
        if (isFromUser) _buildMessageStatusIcon(context, textColor),
      ],
    );
  }

  Widget _buildMessageStatusIcon(BuildContext context, Color textColor) {
    IconData icon;
    Color iconColor = textColor.withValues(alpha: 0.7);

    switch (message.status) {
      case MessageStatus.sending:
        icon = Icons.schedule;
        iconColor = textColor.withValues(alpha: 0.5);
        break;
      case MessageStatus.sent:
        icon = Icons.done;
        break;
      case MessageStatus.delivered:
        icon = Icons.done_all;
        break;
      case MessageStatus.read:
        icon = Icons.done_all;
        iconColor = context.statusColors.info;
        break;
      case MessageStatus.failed:
        icon = Icons.error;
        iconColor = context.statusColors.error;
        break;
    }

    if (message.status == MessageStatus.failed) {
      return InkWell(
        onTap: onRetry,
        borderRadius: BorderRadius.circular(AppShape.r12),
        child: Tooltip(
          message: onRetry == null
              ? context.l10n.chatSendFailed
              : context.l10n.chatSendFailedRetry,
          child: Padding(
            padding: const EdgeInsets.all(AppMetrics.p4),
            child: Icon(icon, size: AppIconSize.inlineGlyph, color: iconColor),
          ),
        ),
      );
    }

    return Icon(icon, size: AppIconSize.inlineGlyph, color: iconColor);
  }

  Widget _buildSenderInfo(BuildContext context) {
    // E4.3 — Message-sender lifecycle redaction. The bubble body remains
    // visible (slot-persistence: messages from removed/suspended users
    // are NOT hidden, only the sender identity is degraded). The footer
    // label switches to the canonical redaction placeholder, rendered
    // italic + muted to match the chat-card and appbar treatments.
    // Active / null / unknown lifecycle falls through to today's
    // rendering.
    final senderDegraded = message.senderLifecycle.isDegraded;
    final displayName = senderDegraded
        ? chatLifecycleRedactionLabel(context.l10n, message.senderLifecycle)
        : _senderLabel();

    return Padding(
      padding: const EdgeInsets.only(left: AppMetrics.p4, top: AppMetrics.p4),
      child: Text(
        displayName,
        style: context.typeRoles.labelMicro.copyWith(
          color: Theme.of(context).colorScheme.onSurfaceVariant,
          fontStyle: senderDegraded ? FontStyle.italic : FontStyle.normal,
        ),
      ),
    );
  }

  String _senderLabel() {
    if (message.senderUsername.isNotEmpty) {
      return formatChatHandle(message.senderUsername);
    }

    if (message.type == MessageType.system) {
      return message.senderName;
    }

    return '';
  }

  String _senderLabelForReplyPreview() {
    final sender = _senderLabel();
    if (sender.isNotEmpty) return sender;
    if (message.type == MessageType.system) return message.senderName;
    return '';
  }
}
