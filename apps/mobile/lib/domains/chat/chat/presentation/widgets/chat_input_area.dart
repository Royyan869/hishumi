import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/shared/widgets/composer_action_buttons.dart';
import 'package:hishumi/shared/widgets/pending_media_strip.dart';

/// Chat Input Area Widget
///
/// Provides text input and attachment options for sending messages.
/// Composer commerce CTAs were removed together with the room-level
/// context — the composer never decides commerce actions (O4: chat is a
/// display layer only; enforced by the purge contract test in test/).
///
/// Negotiation state/actions do NOT live here either: they belong to the
/// commerce-owned NegotiationProposalCard mounted in the message stream.
class ChatInputArea extends ConsumerStatefulWidget {
  final String chatId;
  final TextEditingController messageController;
  final Future<void> Function(String content, {MessageType type}) onSendMessage;
  final VoidCallback onAttachmentTap;

  /// True while the composer holds a pending commerce attachment. Enables
  /// resource-only sends: the always-visible send button stays enabled and
  /// submits even with an empty draft (attachment + optional text = one
  /// message).
  final bool hasPendingAttachment;

  /// Local attachments waiting to be uploaded at Send. Each item carries its own
  /// lifecycle, so the strip shows which file is uploading, done, or failed.
  final List<MediaPendingItem> pendingMedia;

  /// Removes one pending media item by index.
  final void Function(int index)? onRemovePendingMedia;

  const ChatInputArea({
    super.key,
    required this.chatId,
    required this.messageController,
    required this.onSendMessage,
    required this.onAttachmentTap,
    this.hasPendingAttachment = false,
    this.pendingMedia = const [],
    this.onRemovePendingMedia,
  });

  @override
  ConsumerState<ChatInputArea> createState() => _ChatInputAreaState();
}

class _ChatInputAreaState extends ConsumerState<ChatInputArea> {
  String? _replyToMessageId;

  @override
  void initState() {
    super.initState();
    widget.messageController.addListener(_onTextChanged);
  }

  @override
  void dispose() {
    widget.messageController.removeListener(_onTextChanged);
    super.dispose();
  }

  // Rebuild on every draft change so the always-visible send button can
  // toggle its disabled state (canonical composer action row).
  void _onTextChanged() {
    if (mounted) setState(() {});
  }

  Future<void> _handleSendMessage() async {
    final content = widget.messageController.text.trim();
    if (content.isEmpty && !widget.hasPendingAttachment) return;

    await widget.onSendMessage(content);

    if (mounted) {
      widget.messageController.clear();
      _clearReply();
    }
  }

  void _handleAttachmentTap() {
    widget.onAttachmentTap();
  }

  void _clearReply() {
    setState(() {
      _replyToMessageId = null;
    });
  }

  @override
  Widget build(BuildContext context) {
    final chatDetailState = ref.watch(chatDetailProvider(widget.chatId));
    final chat = chatDetailState.chat;
    // Sendability: an adopted room must be active; a PENDING direct chat is
    // sendable by design — the first message is the act that creates the
    // conversation server-side.
    final canSend = chat == null
        ? chatDetailState.isPendingDirectChat
        : chat.status == ChatStatus.active;

    // Room-level context was removed from the backend.
    // Commerce actions that depended on chat.context are now message-level.

    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p8,
        vertical: AppMetrics.p8,
      ),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surface,
        boxShadow: [
          BoxShadow(
            color: Theme.of(context).colorScheme.shadow.withValues(alpha: 0.05),
            blurRadius: 4,
            offset: const Offset(0, -2),
          ),
        ],
      ),
      child: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            // Commerce actions gated by room-level context were removed;
            // per-message resource projections are the canonical source.
            if (_replyToMessageId != null) _buildReplyPreview(context),
            if (widget.pendingMedia.isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(bottom: AppMetrics.p8),
                child: PendingMediaStrip(
                  items: widget.pendingMedia,
                  onRemove: (i) => widget.onRemovePendingMedia?.call(i),
                ),
              ),
            // Canonical action row: [pill] [+] [send]. The `+` lives to the
            // right of the textarea (never left), send is always visible.
            Row(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Expanded(child: _buildTextField(context, canSend)),
                const SizedBox(width: 8),
                _buildAttachmentButton(context),
                const SizedBox(width: 8),
                _buildSendButton(canSend, chatDetailState.isSending),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildReplyPreview(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: AppMetrics.p8),
      padding: const EdgeInsets.all(AppMetrics.p8),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(AppShape.r8),
      ),
      child: Row(
        children: [
          Container(
            width: 4,
            height: 40,
            decoration: BoxDecoration(
              color: Theme.of(context).colorScheme.primary,
              borderRadius: BorderRadius.circular(AppShape.r4),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  context.l10n.chatReplyingTo,
                  style: context.typeRoles.labelMicro.copyWith(
                    fontWeight: FontWeight.bold,
                  ),
                ),
                Text(
                  context.l10n.chatReplyPreviewPlaceholder,
                  style: context.typeRoles.labelMicro,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ],
            ),
          ),
          IconButton(
            icon: Icon(
              Icons.close,
              size: AppIconSize.inlineGlyph,
              semanticLabel: context.l10n.close,
            ),
            onPressed: _clearReply,
            padding: EdgeInsets.zero,
            constraints: const BoxConstraints(),
          ),
        ],
      ),
    );
  }

  /// Attach entry (`+`) of the canonical composer action row — opens the
  /// media/commerce attachment sheet owned by the chat screen.
  Widget _buildAttachmentButton(BuildContext context) {
    return ComposerAddButton(onPressed: _handleAttachmentTap);
  }

  Widget _buildTextField(BuildContext context, bool canSend) {
    return TextField(
      controller: widget.messageController,
      maxLines: 4,
      minLines: 1,
      enabled: canSend,
      decoration: AppTheme.composerDecoration(
        Theme.of(context).colorScheme,
        hintText: context.l10n.chatComposerHint,
      ),
      textCapitalization: TextCapitalization.sentences,
      onSubmitted: canSend ? (_) => _handleSendMessage() : null,
    );
  }

  /// Canonical send: always visible, disabled until the draft holds content
  /// (or a pending attachment). Voice messages do not exist (kill order).
  Widget _buildSendButton(bool canSend, bool isSending) {
    final hasDraft = widget.messageController.text.trim().isNotEmpty;
    return ComposerSendButton(
      // Locked + spinner while the thread's send lifecycle is in flight: the
      // first tap must LOOK like it did something, and a second must be
      // impossible rather than swallowed. The notifier owns that state.
      loading: isSending,
      onPressed: (canSend && (hasDraft || widget.hasPendingAttachment))
          ? _handleSendMessage
          : null,
    );
  }
}
