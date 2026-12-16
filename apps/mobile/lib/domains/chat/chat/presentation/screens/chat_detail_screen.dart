import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_resource_occurrence_request.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/presentation/models/pending_commerce_attachment.dart';
import 'package:hishumi/domains/chat/chat/presentation/utils/chat_identity_display.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/chat_input_area.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/message_bubble.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';
import 'package:hishumi/shared/widgets/verified_badge.dart';
import 'package:hishumi/core/media/media_upload_config.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/shared/presentation/labels/block_action_labels.dart';
import 'package:hishumi/shared/providers/block_state_provider.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/create_for_sale_route_contract.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/checkout_intent.dart';
// Display-title source for the pending commerce chip: chat reads commerce
// data for DISPLAY only — commerce decisions (pricing, trust gate, checkout)
// stay behind openForSaleCheckout / the negotiation authority.
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/commerce_resource_picker.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/resource_identity.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/checkout_intent.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/shipping_quote_intent.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_providers.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/widgets/negotiation_offer_sheet.dart';
import 'package:hishumi/domains/system/report/domain/entities/entities.dart';
import 'package:hishumi/domains/system/report/presentation/widgets/report_follow_up_dialog.dart';
import 'package:hishumi/domains/system/support/presentation/utils/support_category_label.dart';
import 'package:hishumi/domains/system/support/presentation/utils/support_status_label.dart';

@visibleForTesting
class ShippingQuoteCheckoutTarget {
  /// Non-null for for-sale path; null for auction path.
  final String? forSaleId;

  /// Non-null for auction path; null for for-sale path.
  final String? auctionId;

  const ShippingQuoteCheckoutTarget({this.forSaleId, this.auctionId});
}

/// Resolves the shipping-quote host SURFACE only: which commerce entry chat
/// must forward. Everything beyond the surface id — product id resolution,
/// seller trust gate, route construction — is Commerce's job, never chat's:
/// the for-sale path forwards to [openForSaleCheckout]; the auction winner
/// path forwards to the SAME shared Checkout via the bid-win auction intent
/// (`openAuctionCheckout` + `AuctionCheckoutIntent(bidWin: true)`), carrying
/// the quote + conversation provenance.
@visibleForTesting
Future<ShippingQuoteCheckoutTarget?> resolveShippingQuoteCheckoutTarget({
  required ShippingQuoteAttachment shippingQuote,
}) async {
  final linkedItemType = shippingQuote.linkedItemType.toLowerCase();
  if (linkedItemType == 'auction') {
    // Canonical identity: source_id = auction.id
    final auctionId = shippingQuote.linkedItemId.trim();
    if (auctionId.isEmpty) return null;
    return ShippingQuoteCheckoutTarget(auctionId: auctionId);
  }

  final forSaleId = shippingQuote.linkedItemId.trim();
  if (forSaleId.isEmpty) return null;

  return ShippingQuoteCheckoutTarget(forSaleId: forSaleId);
}

/// Resolves the seller shipping-quote target a PRODUCT BUBBLE refers to — the
/// identity + display title only — from the canonical, viewer-scoped resource
/// projection (LIVE for_sale / auction). Null when the message is not a LIVE
/// product bubble.
///
/// The product bubble is the Commerce CONTEXT and is valid regardless of who
/// sent it. Whether the action is OFFERED is a SEPARATE, server-decided
/// authorization ([viewerCanOfferShippingQuote]); this function never computes
/// ownership or eligibility.
@visibleForTesting
SellerShippingQuoteTarget? sellerShippingQuoteTargetForMessage(
  Message message,
) {
  final projection = message.resourceProjection;
  if (projection == null || !projection.isLive) return null;
  switch (projection.resourceType) {
    case ResourceProjectionType.forSale:
      return SellerShippingQuoteTarget.forSale(
        forSaleId: projection.resourceId,
        title: projection.rawTitle,
      );
    case ResourceProjectionType.auction:
      return SellerShippingQuoteTarget.auction(
        auctionId: projection.resourceId,
        title: projection.rawTitle,
      );
    case ResourceProjectionType.profile:
    case ResourceProjectionType.post:
    case ResourceProjectionType.order:
      return null;
  }
}

/// Canonical Commerce authorization for the product-bubble `⋮` →
/// "Penawaran Ongkir" action.
///
/// The authorization is the SERVER-PROJECTED viewer capability
/// `resource_projection.viewer_capabilities.can_offer_shipping_quote`,
/// evaluated by the Shipping commerce authority for THIS conversation (owner +
/// participant + listing/auction state + auction winner). The bubble SENDER,
/// the viewer's platform role, listing status, and winner identity are NEVER
/// consulted by Chat.
///
/// `can_manage` is ownership for other owner-only product actions; it is NOT a
/// fallback for Shipping Quote eligibility.
///
/// Fail-closed: a product bubble without a LIVE projection, or whose capability
/// is false/null/missing/malformed, exposes no action.
@visibleForTesting
bool viewerCanOfferShippingQuote(Message message) {
  final projection = message.resourceProjection;
  if (projection == null || !projection.isLive) return false;
  return projection.viewerCapabilities.canOfferShippingQuote;
}

/// Order reference display: at most 8 leading characters, mirroring the
/// support-domain order reference convention (`linkedOrderId.substring(0, 8)`
/// in support surfaces). The internal id is never mutated or shortened —
/// this is display-only.
@visibleForTesting
String shortChatOrderReference(String orderId) {
  final trimmed = orderId.trim();
  if (trimmed.length <= 8) return trimmed;
  return trimmed.substring(0, 8);
}

/// Pending commerce attachment held by the composer — the canonical
/// [PendingCommerceAttachment]: identity + display snapshot only.
/// Chat never stores commerce payload data; the server re-resolves the
/// viewer-aware projection at send.
///
/// Chat Detail Screen
///
/// **DOMAIN BOUNDARY:**
/// - This screen is a THIN UI LAYER - displays chat messages and handles user input
/// - Business logic is delegated to appropriate domain services
/// - Negotiation → NegotiationNotifier (features/negotiation/)
/// - Chat does NOT make commerce decisions - only triggers domain actions
/// - State is managed by providers (chatDetailProvider, etc)
///
/// **COMMERCE FLOW:**
/// 1. User triggers action (nego, quote, purchase) from UI
/// 2. UI calls the appropriate domain service directly
/// 3. Domain service processes and returns result
/// 4. UI displays result (success/error) and updates state
///
/// **DO NOT:**
/// - Add business decision logic here - delegate to domain services
/// - Make state mutations outside of providers
/// - Process pricing, availability, or validation - these belong in domain
class ChatDetailScreen extends ConsumerStatefulWidget {
  /// The adopted conversation id. Required unless [otherUserId] is provided
  /// (pending direct chat).
  final String? chatId;

  /// PENDING DIRECT CHAT entry: the conversation is addressed by the OTHER
  /// USER's id and does not exist yet (or is resolved read-only on open).
  /// Nothing is persisted until the first message is accepted; opening this
  /// screen never creates a conversation.
  final String? otherUserId;

  /// Order id carried by order surfaces. Non-fatal: once a room is adopted
  /// (resolved on open or created by the first send), the screen links the
  /// order to it for commerce continuity — same semantics the previous
  /// order-chat opener had.
  final String? orderId;

  final String? initialMessage;

  /// Pending product attachment delivered by the canonical commerce chat
  /// opener (openCommerceChat). It seeds the SAME composer pending state used
  /// by `Lampirkan Produk`; the user sends it through the composer send icon
  /// only — the chip carries no send CTA.
  final PendingCommerceAttachment? pendingCommerce;

  /// Draft text delivered by a commerce opener that ALREADY knows why the user
  /// is entering Chat (the Checkout uncovered-shipping shortcut). It PRE-FILLS
  /// the composer textarea and is NEVER auto-sent — the composer send icon
  /// stays the one send authority. Every other Chat entry leaves this null.
  final String? draftMessage;

  const ChatDetailScreen({
    super.key,
    this.chatId,
    this.otherUserId,
    this.orderId,
    this.initialMessage,
    this.pendingCommerce,
    this.draftMessage,
  }) : assert(
         chatId != null || otherUserId != null,
         'ChatDetailScreen requires either a chatId or an otherUserId',
       );

  @override
  ConsumerState<ChatDetailScreen> createState() => _ChatDetailScreenState();
}

class _ChatDetailScreenState extends ConsumerState<ChatDetailScreen> {
  final ScrollController _scrollController = ScrollController();
  final TextEditingController _messageController = TextEditingController();

  /// Provider family key for this thread: the adopted room id, or the
  /// canonical pending-direct key when the screen was opened by user id.
  String get _providerKey =>
      widget.chatId ?? ChatDetail.pendingDirectKey(widget.otherUserId!);

  /// True while the thread has no adopted room and must not create one on
  /// open/load — the first successful send is the only act that persists the
  /// conversation.
  bool get _isPendingDirect => widget.chatId == null;

  /// The adopted room id for room-scoped actions reachable from message
  /// bubbles (negotiation, shipping quotes, checkout provenance). Null only
  /// in a still-pending thread, which has no bubbles to act on.
  String? get _adoptedRoomId =>
      ref.read(chatDetailProvider(_providerKey)).chat?.id;

  // Concurrency guards to prevent race conditions
  bool _isLoadingData = false;
  bool _isLoadingMore = false;

  // Pending commerce attachment (composer "Lampirkan Produk" and every chat
  // entry point) — identity + display snapshot only. Chat never resolves
  // commerce data beyond display; the resource is sent on Send as a
  // resourceOccurrence (O4: chat is a display layer that delegates to
  // commerce authority).
  PendingCommerceAttachment? _pendingCommerce;

  /// Local media waiting to be uploaded at Send (canonical deferred upload).
  final List<MediaPendingItem> _pendingMedia = [];

  @override
  void initState() {
    super.initState();
    // Seed the canonical pending attachment delivered by openCommerceChat so
    // the entry point lands in the SAME composer lifecycle as a picker attach.
    _pendingCommerce = widget.pendingCommerce;
    // Pre-fill the composer for the ONE entry point that knows the question the
    // buyer is about to ask (Checkout uncovered-shipping). It is a draft only:
    // the user still owns Send. No other entry passes a draft.
    final draft = widget.draftMessage;
    if (draft != null && draft.isNotEmpty) {
      _messageController.text = draft;
      _messageController.selection = TextSelection.collapsed(
        offset: draft.length,
      );
    }
    // Conversation open is issued after the first frame: chatDetailProvider is
    // autoDispose, so the canonical read must run once the screen's build has
    // attached its listener to the room state. Same ordering as the deep-link
    // send below.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      _loadChatData();
    });
    _scrollController.addListener(_onScroll);

    // Send initial message if provided (for deep links)
    if (widget.initialMessage != null && widget.initialMessage!.isNotEmpty) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        _sendInitialMessage();
      });
    }
  }

  Future<void> _sendInitialMessage() async {
    try {
      final notifier = ref.read(chatDetailProvider(_providerKey).notifier);
      final userId = ref.read(currentUserIdProvider);
      final user = _getCurrentUserName(context);

      final result = await notifier.sendMessage(
        senderId: userId,
        senderName: user,
        content: widget.initialMessage!,
      );

      if (result == null && mounted) {
        // Message send failed - show error to user
        final chatState = ref.read(chatDetailProvider(_providerKey));
        // Backend-rejection handler (defense-in-depth): the backend stays
        // the single authority for EMAIL_VERIFICATION_REQUIRED.
        if (chatState.errorCode == 'EMAIL_VERIFICATION_REQUIRED') {
          if (!context.mounted) return;
          AppSnackBar.showError(context, context.l10n.chatEmailVerifySend);
          return;
        }
        final errorMessage = chatState.failure == ChatDetailFailure.sendBlocked
            ? context.l10n.chatBlockedCannotSend
            : context.l10n.chatSendFailedRetryable;
        AppSnackBar.showError(context, errorMessage);
      }
    } catch (e) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.chatSendFailedShort);
      }
    }
  }

  @override
  void dispose() {
    _scrollController.dispose();
    _messageController.dispose();
    super.dispose();
  }

  void _onScroll() {
    if (!_scrollController.hasClients) return;
    final position = _scrollController.position;
    // reverse: true → the newest message sits at minScrollExtent (bottom) and
    // the OLDEST at maxScrollExtent (top). Only the top edge may request older
    // history; the bottom edge must never trigger a history page.
    if (position.maxScrollExtent <= 0) return;
    if (position.extentAfter > 1) return;
    _loadMoreMessages();
  }

  /// Chat media uses the same async derivative pipeline as every surface:
  /// the video poster is persisted by the backend readiness worker a few
  /// seconds after the message lands. Refresh the thread so the poster appears
  /// in place — no navigation, no per-tile retry loop.
  void _scheduleMediaRefresh() {
    for (final delay in const [Duration(seconds: 6), Duration(seconds: 16)]) {
      Future<void>.delayed(delay, () {
        if (!mounted) return;
        unawaited(_loadChatData());
      });
    }
  }

  Future<void> _loadChatData() async {
    // Guard against concurrent calls
    if (_isLoadingData) return;

    try {
      _isLoadingData = true;
      final notifier = ref.read(chatDetailProvider(_providerKey).notifier);
      final userId = ref.read(currentUserIdProvider);

      // READ TRIGGER STEP 1: resolve the room before touching messages.
      // A pending-direct conversation stays pending until an existing room is
      // found; a failed room read must not produce a read acknowledgement.
      final roomReady = await notifier.loadChat(userId);
      if (!roomReady) return;

      // READ TRIGGER STEP 2: load the canonical latest page.
      final messagesReady = await notifier.loadMessages(userId);

      // READ TRIGGER STEP 3: acknowledge only after the page was merged into
      // state AND the thread has actually rendered it. The server owns the
      // read timestamp; the client sends none.
      if (messagesReady && userId.isNotEmpty) {
        final detail = ref.read(chatDetailProvider(_providerKey));
        if (detail.messages.isNotEmpty &&
            detail.chat != null &&
            detail.chat!.roomUnreadCount > 0) {
          await WidgetsBinding.instance.endOfFrame;
          if (!mounted) return;
          await notifier.markAsRead(userId);
        }
      }

      // PER-ROOM negotiation session load — the sticky banner is scoped to
      // THIS room. Loading (and exact-CLEARING) on every open kills the
      // cross-room stale-session leak (copyWith(null) could not clear).
      // A still-pending direct chat has no room to scope a session to.
      final adoptedRoomId = ref.read(chatDetailProvider(_providerKey)).chat?.id;
      if (adoptedRoomId != null) {
        await ref
            .read(negotiationNotifierProvider.notifier)
            .getNegotiation(chatRoomId: adoptedRoomId);
      }

      // ORDER↔CHAT CONTINUITY: order surfaces deliver an order id; link it to
      // the adopted room (non-fatal — same contract as the previous opener).
      final orderId = widget.orderId;
      if (orderId != null) {
        await ref
            .read(chatDetailProvider(_providerKey).notifier)
            .ensureOrderLinked(orderId);
      }
    } catch (e) {
      // Error will be reflected in state - UI will show error view
      // State already handles the error through notifier's error handling
      // No need to swallow here
    } finally {
      _isLoadingData = false;
    }
  }

  Future<void> _retryThreadRecovery() async {
    final notifier = ref.read(chatDetailProvider(_providerKey).notifier);
    final userId = ref.read(currentUserIdProvider);
    await notifier.recoverAfterReconnect(userId);
  }

  Widget _buildRecoveryBanner(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Material(
      color: scheme.errorContainer,
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: AppMetrics.p16,
          vertical: AppMetrics.p8,
        ),
        child: Row(
          children: [
            Icon(
              Icons.sync_problem,
              size: AppIconSize.action,
              color: scheme.onErrorContainer,
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                context.l10n.chatRecoveryFailed,
                style: Theme.of(
                  context,
                ).textTheme.bodySmall?.copyWith(color: scheme.onErrorContainer),
              ),
            ),
            TextButton(
              onPressed: _retryThreadRecovery,
              child: Text(context.l10n.chatRetryLower),
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _loadMoreMessages() async {
    // Guard against concurrent pagination requests
    if (_isLoadingMore) return;

    try {
      _isLoadingMore = true;
      final notifier = ref.read(chatDetailProvider(_providerKey).notifier);
      final userId = ref.read(currentUserIdProvider);
      await notifier.loadMoreMessages(userId);
    } catch (e) {
      // Error will be reflected in state through notifier's error handling
      // Pagination errors are handled at state level
    } finally {
      _isLoadingMore = false;
    }
  }

  /// Brings the thread to its newest edge.
  ///
  /// The list renders with `reverse: true`, so the newest message is index 0 and
  /// sits at scroll offset 0 — the bottom edge is `minScrollExtent`. Animating
  /// to `maxScrollExtent` did the opposite: it scrolled to the OLDEST message at
  /// the top, landing the user in history right after they sent.
  void _scrollToBottom() {
    if (!_scrollController.hasClients) return;
    _scrollController.animateTo(
      _scrollController.position.minScrollExtent,
      duration: AppMotion.settled,
      curve: Curves.easeOut,
    );
  }

  @override
  Widget build(BuildContext context) {
    final chatDetailState = ref.watch(chatDetailProvider(_providerKey));
    final chat = chatDetailState.chat;

    // Check if the other user is blocked. Membership is tri-state:
    // UNKNOWN (loading/error, or no resolvable peer) disables the composer
    // instead of assuming unblocked. Only confirmed `unblocked` may send.
    String? otherUserId;
    if (chat != null && !chat.isSupportChat) {
      try {
        final currentUserId = ref.read(currentUserIdProvider);
        otherUserId = chat.getOtherParticipantId(currentUserId);
      } catch (_) {
        otherUserId = null;
      }
    }
    // PENDING DIRECT CHAT: the peer is known by id even before a room exists,
    // so the local block state can still suppress the composer on open.
    otherUserId ??= widget.otherUserId;
    final BlockMembership blockMembership;
    if (otherUserId == null) {
      // No resolvable peer: support chats never gate on user blocks, while a
      // not-yet-resolved peer stays UNKNOWN until it resolves.
      blockMembership =
          (chat != null && chat.isSupportChat)
              ? BlockMembership.unblocked
              : BlockMembership.unknown;
    } else {
      blockMembership = blockMembershipOf(
        ref.watch(blockedUserIdsProvider),
        otherUserId,
      );
    }
    final isBlocked = blockMembership == BlockMembership.blocked;
    final canInteract = blockMembership == BlockMembership.unblocked;
    // `isBlocked` implies a resolved peer, but keep the type-system proof
    // local so the banner call below never receives null.
    final blockedPeerId = isBlocked ? otherUserId : null;

    return Scaffold(
      appBar: _buildAppBar(context, chatDetailState),
      body: Column(
        children: [
          // Blocked User Banner (shows when user is blocked)
          if (blockedPeerId != null)
            _buildBlockedUserBanner(context, blockedPeerId),

          // Honest reconnect state: the last known good thread stays visible,
          // but never claims to be synced while reconciliation is running or
          // after it failed.
          if (chatDetailState.isRecovering)
            const LinearProgressIndicator(minHeight: 2),
          if (chatDetailState.recoveryFailure != null)
            _buildRecoveryBanner(context),

          Expanded(child: _buildMessagesList(context, chatDetailState)),

          // Pending product attachment chip — the ONE pending state for every
          // entry point (picker, For Sale detail, Auction detail, checkout).
          // Stays until removed or sent; never auto-sends and carries no send
          // CTA of its own.
          if (canInteract && _pendingCommerce != null)
            _buildCommerceAttachmentChip(context),
          // Disable input unless the block status is confirmed unblocked
          // (blocked or UNKNOWN both hide the composer).
          if (canInteract) _buildInputArea(context),
        ],
      ),
    );
  }

  PreferredSizeWidget _buildAppBar(
    BuildContext context,
    ChatDetailState state,
  ) {
    final chat = state.chat;

    return AppBar(
      title: _buildAppBarTitle(context, chat),
      actions: [
        if (chat?.isSupportChat == true)
          IconButton(
            icon: Icon(
              chat?.supportStatus == SupportStatus.resolved
                  ? Icons.check_circle
                  : Icons.help_outline,
              semanticLabel: context.l10n.chatSupportInfoSemantic,
            ),
            onPressed: () => _showSupportInfo(context, chat),
          )
        else
          IconButton(
            icon: Icon(
              Icons.info_outline,
              semanticLabel: context.l10n.chatInfoSemantic,
            ),
            onPressed: () => _showChatInfo(context, chat),
          ),
      ],
    );
  }

  Widget _buildAppBarTitle(BuildContext context, Chat? chat) {
    if (chat == null) {
      // A pending direct chat has no room summary yet: a plain title beats a
      // lying "Loading..." — nothing is being fetched that could resolve it.
      return Text(
        widget.otherUserId != null
            ? context.l10n.chatDetailTitle
            : context.l10n.chatLoading,
      );
    }

    if (chat.isSupportChat) {
      // Support chat: the agent/admin avatar leads the title row. Admin is
      // never a seller — single personal avatar, no dual layout.
      final adminId = chat.assignedToAdmin;
      final adminAvatar = adminId != null
          ? chat.participantAvatars[adminId]
          : null;

      return Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          ProfileAvatar(userId: adminId ?? '', size: 36, imageUrl: adminAvatar),
          const SizedBox(width: 10),
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(context.l10n.chatSupportLabel),
              if (chat.assignedAdminName != null)
                Text(
                  context.l10n.chatAgentName(chat.assignedAdminName!),
                  style: Theme.of(context).textTheme.bodySmall,
                ),
            ],
          ),
        ],
      );
    }

    try {
      final userId = ref.read(currentUserIdProvider);
      final otherUserId = chat.getOtherParticipantId(userId);
      // PRESENCE IS OPTIONAL DECORATION — IDENTITY IS CANONICAL.
      // A presence provider in error state (e.g. transport not wired) must
      // never collapse the whole title into the generic fallback; the peer
      // handle has to keep rendering. Isolate the watch.
      var isOnline = false;
      try {
        isOnline = ref.watch(isUserOnlineProvider(otherUserId));
      } catch (_) {
        isOnline = false;
      }

      // Identity via the canonical peer resolver (chat_identity_display):
      // degraded → redaction; active-but-nameless → neutral unavailable
      // label; never a UUID-derived fallback. Visual rules (italic
      // placeholder, badge suppression, avatar redaction, presence
      // suppression) match the chat-card and message-bubble treatment.
      // Slot-persistence: the chat itself remains open and readable; only
      // the participant identity in the appbar is degraded.
      final otherLifecycle = chat.getOtherParticipantLifecycle(userId);
      final participantDegraded = otherLifecycle.isDegraded;
      final peerHandle = resolveChatPeerHandle(
        chat.participantNames,
        otherUserId,
      );
      final displayName = resolveChatPeerDisplayName(
        l10n: context.l10n,
        participantNames: chat.participantNames,
        otherUserId: otherUserId,
        lifecycle: otherLifecycle,
      );
      final otherUserAvatar = chat.participantAvatars[otherUserId];

      // AppBar identity is ONE clickable surface (avatar + username share a
      // single callback/navigation to the canonical profile route). Back and
      // Info keep their independent callbacks; the rest of the AppBar is not
      // clickable.
      return InkWell(
        key: const ValueKey('chatAppBarIdentity'),
        onTap: () => _openOtherUserProfile(context, otherUserId),
        borderRadius: BorderRadius.circular(AppShape.r12),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            ProfileAvatar(
              userId: otherUserId,
              size: 36,
              // E4.3 parity: degraded identity never surfaces a network image.
              imageUrl: participantDegraded ? null : otherUserAvatar,
            ),
            const SizedBox(width: 10),
            Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Flexible(
                      child: Text(
                        displayName,
                        overflow: TextOverflow.ellipsis,
                        style: participantDegraded || peerHandle.isEmpty
                            ? TextStyle(
                                fontStyle: FontStyle.italic,
                                color: Theme.of(
                                  context,
                                ).colorScheme.onSurfaceVariant,
                              )
                            : null,
                      ),
                    ),
                    if (!participantDegraded &&
                        peerHandle.isNotEmpty &&
                        chat.getOtherParticipantKycVerified(userId)) ...[
                      const SizedBox(width: 4),
                      const VerifiedBadge(),
                    ],
                  ],
                ),
                if (isOnline && !participantDegraded)
                  Text(
                    context.l10n.chatOnline,
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                      color: context.statusColors.success,
                    ),
                  ),
              ],
            ),
          ],
        ),
      );
    } catch (_) {
      return Text(context.l10n.chatDetailTitle);
    }
  }

  Widget _buildMessagesList(BuildContext context, ChatDetailState state) {
    final messages = state.messages;

    if (messages.isEmpty) {
      // An UNLOADED thread is not an empty thread. Until the canonical open
      // sequence completes (room resolved + latest page loaded, or a pending
      // conversation confirmed to have no room) the screen must not claim
      // "No messages yet" — that false empty state was the pending-direct
      // race symptom.
      if (state.failure != null) {
        return _buildErrorView();
      }

      if (state.recoveryFailure != null) {
        return _buildErrorView();
      }

      if (state.isLoading || !state.hasLoadedThread) {
        return const Center(child: CircularProgressIndicator());
      }

      return _buildEmptyView(context);
    }

    // Resource display authority lives on each message: a row renders its
    // server-resolved projection when it has one, otherwise the transport
    // snapshot it already carries. Nothing is resolved client-side.
    return _MessageListWidget(
      messages: messages,
      hasMoreMessages: state.hasMoreMessages,
      scrollController: _scrollController,
      currentUserId: ref.read(currentUserIdProvider),
      onLongPress: _showMessageOptions,
      onForSaleTap: _navigateToForSaleDetail,
      onPurchase: (message) =>
          _handleCommerceAction(context, message, 'purchase'),
      onDealBuy: _handleDealBuy,
      onRetry: _handleRetrySend,
      // The `⋮` product action is authorized by the SERVER-PROJECTED viewer
      // Commerce capability (see viewerCanOfferShippingQuote), never by the
      // viewer's platform role.
      onOfferShippingQuote: _showProductBubbleActions,
    );
  }

  Widget _buildErrorView() {
    return Center(
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Icon(
            Icons.error_outline,
            size: AppIconSize.display,
            color: context.statusColors.error,
          ),
          const SizedBox(height: 16),
          Text(
            context.l10n.chatFailedLoadMessages,
            style: Theme.of(context).textTheme.titleLarge,
          ),
          const SizedBox(height: 16),
          ElevatedButton(
            onPressed: _loadChatData,
            child: Text(context.l10n.chatRetry),
          ),
        ],
      ),
    );
  }

  Widget _buildEmptyView(BuildContext context) {
    return Center(
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Icon(
            Icons.chat_bubble_outline,
            size: AppIconSize.display,
            color: Theme.of(context).colorScheme.outline,
          ),
          const SizedBox(height: 16),
          Text(
            context.l10n.chatNoMessages,
            style: Theme.of(context).textTheme.titleLarge,
          ),
          const SizedBox(height: 8),
          Text(
            context.l10n.chatEmptyThreadBody,
            style: Theme.of(context).textTheme.bodyMedium?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildInputArea(BuildContext context) {
    return ChatInputArea(
      chatId: _providerKey,
      messageController: _messageController,
      onSendMessage: _handleSendMessage,
      onAttachmentTap: _handleAttachmentTap,
      hasPendingAttachment:
          _pendingCommerce != null || _pendingMedia.isNotEmpty,
      pendingMedia: _pendingMedia,
      onRemovePendingMedia: (i) => setState(() => _pendingMedia.removeAt(i)),
    );
  }

  Future<void> _handleSendMessage(
    String content, {
    MessageType type = MessageType.text,
  }) async {
    final pending = _pendingCommerce;
    final media = List<MediaPendingItem>.from(_pendingMedia);
    // Empty text is only valid as an attachment-only send.
    if (content.trim().isEmpty && pending == null && media.isEmpty) return;

    try {
      // The composer releases the draft and its selection immediately: the
      // send lifecycle (notifier) owns them from here — upload, persist and
      // retry all happen under ONE idempotency key.
      if (mounted) {
        _messageController.clear();
        setState(() {
          _pendingMedia.clear();
          _pendingCommerce = null;
        });
      }

      final notifier = ref.read(chatDetailProvider(_providerKey).notifier);
      final userId = ref.read(currentUserIdProvider);
      final user = _getCurrentUserName(context);

      final result = await notifier.sendMessage(
        senderId: userId,
        senderName: user,
        content: content,
        type: type,
        attachments: media,
        resourceOccurrence: pending?.toSendRequest(),
      );

      if (result != null) {
        _scrollToBottom();
        if (media.isNotEmpty) {
          _scheduleMediaRefresh();
        }
        // ORDER↔CHAT CONTINUITY after the first message adopts (or joined) a
        // room — non-fatal, same contract as on open.
        final orderId = widget.orderId;
        if (orderId != null) {
          await notifier.ensureOrderLinked(orderId);
        }
      } else if (mounted) {
        final chatState = ref.read(chatDetailProvider(_providerKey));
        AppSnackBar.showError(
          context,
          chatState.failure == ChatDetailFailure.sendBlocked
              ? context.l10n.chatBlockedCannotSend
              : context.l10n.chatSendFailedRetryable,
        );
      }
    } catch (e) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.chatSendFailedShort);
      }
    }
  }

  /// Retries a failed send from its own bubble. The notifier replays the stored
  /// payload, so nothing has to be re-typed or re-picked.
  Future<void> _handleRetrySend(Message message) async {
    await ref
        .read(chatDetailProvider(_providerKey).notifier)
        .retrySend(message.id);
  }

  String _getCurrentUserName(BuildContext context) {
    // TODO: Get from auth provider
    return context.l10n.identityUnavailable;
  }

  Future<void> _handleAttachmentTap() async {
    // The picker itself is not a persistence action. A pending direct thread
    // is persisted only after the user selects media (or chooses Create For
    // Sale), never merely by opening the attachment sheet.
    // MEDIA NEEDS A ROOM, THE PRODUCT DOES NOT.
    //
    // Media uploads are room-scoped (register → upload → attach), so a still
    // pending direct chat has no media target until the first message creates
    // the conversation. The commerce product reference is NOT room-scoped — it
    // rides the message as a resourceOccurrence — so the product entry must
    // stay available as the FIRST message (owner decision). One canonical
    // sheet, two independent gates: media by room lifecycle, product by seller
    // capability.
    final pendingDirect =
        _isPendingDirect &&
        ref.read(chatDetailProvider(_providerKey)).isPendingDirectChat;

    // "Lampirkan Produk" is a SELLER-only capability: a non-seller must never
    // see it (owner decision) — the same gate the comment composer applies.
    final authState = ref.read(authControllerProvider);
    final isSeller =
        authState is AuthStateAuthenticated &&
        PermissionHelper.canAccessSellerFeatures(authState.user);

    // Pending-direct + non-seller: no media target yet and no product
    // capability, so there is nothing to attach before the first message.
    if (pendingDirect && !isSeller) {
      AppSnackBar.showWarning(
        context,
        context.l10n.chatAttachFirstMessageMedia,
      );
      return;
    }

    MediaUploadOrchestrator.showAttachSheet(
      context: context,
      config: MediaUploadConfig.forChat,
      // Room-scoped media is unavailable until the first message creates the
      // conversation; the product reference is not room-scoped.
      mediaEnabled: !pendingDirect,
      current: MediaUploadOrchestrator.countsOfFiles(
        _pendingMedia.map((e) => e.file),
      ),
      extraActions: isSeller
          ? [
              MediaSheetAction(
                icon: Icons.storefront,
                label: context.l10n.chatAttachProduct,
                subtitle: context.l10n.chatAttachProductSubtitle,
                onTap: _showCommercePicker,
              ),
            ]
          : const [],
      onPicked: (files) async {
        if (!mounted) return;
        if (_isPendingDirect && files.isNotEmpty) {
          final userId = ref.read(currentUserIdProvider);
          final roomId = await ref
              .read(chatDetailProvider(_providerKey).notifier)
              .ensurePersistedDirectRoom(userId);
          if (!mounted || roomId == null) {
            if (mounted) {
              AppSnackBar.showError(context, context.l10n.chatSendFailedShort);
            }
            return;
          }
        }
        setState(() => _pendingMedia.addAll(files.map(MediaPendingItem.new)));
      },
    );
  }

  /// Seller-only explicit Commerce intent: offer a manual shipping quote for
  /// the product this bubble refers to. The PRODUCT BUBBLE is the Commerce
  /// context — the seller does not pick a listing: the target is the product
  /// reference the bubble already carries, whether the buyer or the seller
  /// originally sent it. Chat forwards the intent to the Shipping domain entry
  /// ([openSellerShippingQuoteSheet]); the form, physical-product resolution,
  /// the wire and every business rule stay in Commerce.
  Future<void> _offerShippingQuote(SellerShippingQuoteTarget target) async {
    await openSellerShippingQuoteSheet(
      context: context,
      ref: ref,
      chatRoomId: _adoptedRoomId ?? widget.chatId ?? '',
      target: target,
      onSuccess: () async {
        if (mounted) await _loadChatData();
      },
    );
  }

  /// Opens the product-bubble action menu (`⋮` → More). The ONE canonical
  /// product-context action is "Penawaran Ongkir" for the product this bubble
  /// refers to. It is never a primary CTA on the card.
  Future<void> _showProductBubbleActions(Message message) async {
    // Defense-in-depth: the canonical projected ownership gate must hold even
    // if this handler is ever reached by another path.
    if (!viewerCanOfferShippingQuote(message)) return;
    final target = sellerShippingQuoteTargetForMessage(message);
    if (target == null) return;

    await AppBottomSheetActions.showActions<void>(
      context: context,
      actions: [
        BottomSheetAction<void>(
          title: context.l10n.chatShippingQuoteAction,
          subtitle: context.l10n.chatShippingQuoteSubtitle,
          icon: Icons.local_shipping_outlined,
          onPressed: () {
            Navigator.of(context).pop();
            unawaited(_offerShippingQuote(target));
          },
        ),
      ],
    );
  }

  /// Opens the canonical commerce resource picker. A selection only becomes
  /// a pending composer attachment — nothing is sent until the user taps
  /// Send (pending-until-Send authority).
  Future<void> _showCommercePicker() async {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) return;
    // Seller-only capability (defense in depth: the entry is not offered to
    // non-sellers either).
    if (!PermissionHelper.canAccessSellerFeatures(authState.user)) return;
    final currentUserId = authState.user.id;

    final selection = await CommerceResourcePicker.show(
      context,
      sellerId: currentUserId,
      selectedResourceId: _pendingCommerce?.resourceId,
      onCreateNewForSale: () async {
        Navigator.of(context).pop(); // close picker
        if (!mounted) return;

        // Chat NEVER supplies a recipient. On an explicit Create action a
        // pending direct thread first obtains its canonical persisted room;
        // failure stops navigation rather than falling back to a fake/public
        // chat context.
        var room = ref.read(chatDetailProvider(_providerKey)).chat;
        if (room == null && _isPendingDirect) {
          final roomId = await ref
              .read(chatDetailProvider(_providerKey).notifier)
              .ensurePersistedDirectRoom(currentUserId);
          if (!mounted || roomId == null) {
            if (mounted) {
              AppSnackBar.showError(
                context,
                context.l10n.chatCreateForSaleRequiresPersistedRoom,
              );
            }
            return;
          }
          room = ref.read(chatDetailProvider(_providerKey)).chat;
        }
        if (room == null) return;

        // Only a backend `direct` room may offer/create Private. Negotiation
        // and support rooms (or an unknown room type) use the outside-Chat
        // Public path with NO chat_room_id.
        final routeArgs = room.isDirectRoom
            ? CreateForSaleRouteArgs.chatDirectCommerce(chatRoomId: room.id)
            : const CreateForSaleRouteArgs.chatNonDirectCommerce();

        final result = await context.pushNamed(
          RouteNames.createForSale,
          extra: routeArgs,
        );
        if (!mounted) return;
        // Only the canonical CreatedForSaleResult attaches: null / raw
        // ForSale / unknown shapes attach nothing (route contract).
        if (result is CreatedForSaleResult) {
          await _attachCreatedForSale(result.forSaleId);
        }
      },
    );

    // Cancel/dismiss keeps any existing pending attachment untouched.
    if (!mounted || selection == null) return;
    setState(() {
      _pendingCommerce = PendingCommerceAttachment(
        resourceType: selection.resource.resourceType == ResourceType.auction
            ? ChatResourceOccurrenceResourceType.auction
            : ChatResourceOccurrenceResourceType.forSale,
        resourceId: selection.resource.resourceId,
        title: selection.title,
        imageUrl: selection.imageUrl,
        price: selection.price,
      );
    });
  }

  /// Resolves ONLY the display snapshot for a freshly created for-sale, then
  /// attaches it as the pending composer selection.
  Future<void> _attachCreatedForSale(String forSaleId) async {
    final result = await ref
        .read(forSaleControllerProvider)
        .getForSaleById(forSaleId);
    if (!mounted) return;
    final data = result.isSuccess ? result.data : null;
    setState(() {
      _pendingCommerce = PendingCommerceAttachment(
        resourceType: ChatResourceOccurrenceResourceType.forSale,
        resourceId: forSaleId,
        title: data?.title ?? forSaleId,
        imageUrl: data != null ? data.media.previewImageUrl : null,
        price: data?.price.toInt(),
      );
    });
  }

  /// Pending commerce attachment chip above the composer: canonical
  /// [PendingCommerceChip], removable, never auto-sends.
  Widget _buildCommerceAttachmentChip(BuildContext context) {
    final pending = _pendingCommerce!;
    return Container(
      padding: const EdgeInsets.fromLTRB(
        AppMetrics.p16,
        AppMetrics.p8,
        AppMetrics.p16,
        AppMetrics.p0,
      ),
      child: PendingCommerceChip(
        title: pending.title,
        imageUrl: pending.imageUrl,
        price: pending.price,
        caption:
            pending.resourceType == ChatResourceOccurrenceResourceType.order
            ? context.l10n.chatAttachmentOrderCaption
            : context.l10n.chatAttachmentProductCaption,
        onRemove: () {
          setState(() {
            _pendingCommerce = null;
          });
        },
      ),
    );
  }

  /// Navigate to for-sale detail screen when user taps on attachment
  ///
  /// **CANONICAL NAVIGATION PATH:** Always uses targetId from ShareReference (the canonical reference)
  /// to navigate to ForSaleDetailScreen. Preview data in attachment is NOT used
  /// for navigation - screen will fetch fresh data from backend.
  ///
  /// **FINAL CLEANUP:** Updated to accept ShareReference directly (extends Attachment).
  void _navigateToForSaleDetail(ShareReference item) {
    // Validate for-sale ID before navigation
    if (item.targetId.isEmpty) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.chatOpenProductFailed);
      }
      return;
    }

    try {
      context.push(RoutePaths.forSaleDetailPath(item.targetId));
    } catch (e) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.chatOpenForSaleFailed);
      }
    }
  }

  Future<void> _handleShippingQuotePurchase(
    BuildContext context,
    ShippingQuoteAttachment shippingQuote,
  ) async {
    final l10n = context.l10n;
    final target = await resolveShippingQuoteCheckoutTarget(
      shippingQuote: shippingQuote,
    );

    if (target == null) {
      if (!mounted) return;
      AppSnackBar.showError(this.context, l10n.chatOpenCheckoutFailed);
      return;
    }

    if (target.auctionId != null) {
      // Auction shipping quote (settlement context): the canonical winner
      // path is the SAME shared Checkout with the bid-win intent. Chat
      // forwards the intent WITH the quote + conversation provenance; the
      // commerce authority resolves the auction, product id and trust gate,
      // and POST /orders consumes the quote via the ONE ShippingQuote
      // authority inside order creation.
      await openAuctionCheckout(
        this.context,
        ref,
        AuctionCheckoutIntent(
          auctionId: target.auctionId!,
          bidWin: true,
          shippingQuoteId: shippingQuote.offerId,
          chatId: _adoptedRoomId ?? widget.chatId,
        ),
      );
      return;
    }

    // N3 convergence: accepted negotiation of THIS room binds the deal
    // price into checkout (single authority: _acceptedNegotiationIdFor).
    _navigateToCheckout(
      target.forSaleId!,
      negotiationId: _acceptedNegotiationIdFor(target.forSaleId),
      shippingQuoteId: shippingQuote.offerId,
      chatId: _adoptedRoomId ?? widget.chatId,
    );
  }

  /// DEAL PRICE BINDING — pure forwarder. The rule ("which accepted
  /// session binds this product's deal price") belongs to the commerce
  /// negotiation authority; chat only carries the returned id to checkout.
  String? _acceptedNegotiationIdFor(String? forSaleId) {
    if (forSaleId == null || forSaleId.isEmpty) return null;
    try {
      return ref
          .read(negotiationNotifierProvider.notifier)
          .acceptedNegotiationIdFor(forSaleId);
    } catch (_) {
      // best-effort; negotiation provider unavailable → no binding
      return null;
    }
  }

  /// DEAL → checkout intent from the commerce proposal card: chat resolves
  /// NOTHING — the commerce authority owns product id, trust gate and pricing.
  void _handleDealBuy(Message message) {
    final att = message.negotiationProposal;
    final forSaleId = att?.resourceId;
    if (forSaleId == null || forSaleId.isEmpty) return;
    unawaited(
      openForSaleCheckout(
        context,
        ref,
        CheckoutIntent(
          forSaleId: forSaleId,
          negotiationId: _acceptedNegotiationIdFor(forSaleId),
        ),
      ),
    );
  }

  void _handleCommerceAction(
    BuildContext context,
    Message message,
    String action,
  ) {
    // **SHIPPING QUOTE FIX:** Handle shipping quote attachments
    if (message.shippingQuote != null && action == 'purchase') {
      unawaited(_handleShippingQuotePurchase(context, message.shippingQuote!));
      return;
    }

    if (message.objectReference == null) return;

    final shareReference = message.objectReference!;

    // **FINAL CLEANUP:** ShareReference is now the standard attachment type
    _handleShareReferenceAction(context, shareReference, action);
  }

  /// **FINAL CLEANUP:** Handle ShareReference directly (extends Attachment now)
  void _handleShareReferenceAction(
    BuildContext context,
    ShareReference shareRef,
    String action,
  ) {
    if (shareRef.targetType == ShareTargetType.forSale) {
      if (action == 'negotiate') {
        _showNegotiationDialogForShareReference(context, shareRef);
      } else if (action == 'purchase') {
        _navigateToCheckout(
          shareRef.targetId,
          negotiationId: _acceptedNegotiationIdFor(shareRef.targetId),
        );
      }
    }
  }

  /// **FINAL CLEANUP:** Nego intent for a ShareReference — the nominal form
  /// is the commerce-owned NegotiationOfferSheet (single form authority);
  /// chat only forwards the offer to the negotiation authority and reports
  /// the outcome. No dialog, no navigation (owner rule: chat never handles
  /// commerce).
  void _showNegotiationDialogForShareReference(
    BuildContext context,
    ShareReference shareRef,
  ) {
    if (shareRef.targetType != ShareTargetType.forSale) return;

    final l10n = context.l10n;
    NegotiationOfferSheet.show(
      context: context,
      productTitle: shareRef.preview.title,
      // This legacy share-reference entry has no canonical listing price in
      // its transport preview. The sheet renders the unavailable state and
      // keeps submit disabled rather than fabricating a reference.
      forSalePrice: null,
      onSubmit: (price) => _submitNegotiationOffer(shareRef.targetId, price),
    ).then((sent) {
      if (!sent || !mounted) return;
      AppSnackBar.showSuccess(this.context, l10n.chatNegotiationOfferSent);
    });
  }

  /// Forwards the offer to the commerce negotiation authority. `null` means
  /// accepted (the sheet closes); a string is the inline failure copy.
  Future<String?> _submitNegotiationOffer(String forSaleId, int price) async {
    final failureCopy = context.l10n.chatNegotiationOfferFailed;
    try {
      final result = await ref
          .read(negotiationNotifierProvider.notifier)
          .createNegotiation(
            chatRoomId: _adoptedRoomId ?? widget.chatId ?? '',
            forSaleId: forSaleId,
            price: price,
          );
      if (result.isSuccess) {
        // The proposal MESSAGE is produced asynchronously (outbox → chat
        // consumer), so it does not exist the instant this POST returns.
        // Reload once past the dispatch window so the card lands in the
        // already-open conversation instead of waiting for the next entry.
        unawaited(
          Future<void>.delayed(const Duration(seconds: 2), () {
            if (mounted) unawaited(_loadChatData());
          }),
        );
        return null;
      }
      return failureCopy;
    } catch (_) {
      return failureCopy;
    }
  }

  /// For-sale checkout is opened ONLY through the commerce-owned intent
  /// (openForSaleCheckout): product resolution, seller trust gate and pricing
  /// are commerce decisions. Chat forwards ids and context, nothing else.
  Future<void> _navigateToCheckout(
    String forSaleId, {
    String? negotiationId,
    String? shippingQuoteId,
    String? chatId,
  }) {
    return openForSaleCheckout(
      context,
      ref,
      CheckoutIntent(forSaleId: forSaleId, negotiationId: negotiationId),
      shippingQuoteId: shippingQuoteId,
      chatId: chatId,
    );
  }

  void _showMessageOptions(Message message) {
    final isFromUser = message.isFromUser(ref.read(currentUserIdProvider));

    AppBottomSheetActions.showActions<void>(
      context: context,
      actions: [
        // Report option (shown for messages from other users)
        if (!isFromUser)
          BottomSheetAction<void>(
            title: context.l10n.chatReportMessage,
            icon: Icons.report,
            onPressed: () {
              Navigator.of(context).pop();
              _handleReportMessage(context, message);
            },
          ),
        BottomSheetAction<void>(
          title: context.l10n.chatCopyAction,
          icon: Icons.copy,
          onPressed: () {
            Navigator.of(context).pop();
            _handleCopyMessage(message);
          },
        ),
      ],
    );
  }

  /// Handle report message
  ///
  /// Allows reporting a specific message with context about the sender.
  Future<void> _handleReportMessage(
    BuildContext context,
    Message message,
  ) async {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      if (mounted) {
        ref.read(navigationHandlerProvider).navigateToSignIn();
      }
      return;
    }

    // Get chat info for context
    final chat = ref.read(chatDetailProvider(_providerKey)).chat;
    if (chat == null) return;

    // Open the canonical report destination with message context.
    // Canonical moderation (SLICE 2): chat_message is NOT a canonical target.
    // The message sender's user profile is the canonical report subject;
    // message context is carried in the report description.
    await context.push<bool>(
      RoutePaths.reportLocation(
        targetType: ReportTargetType.user.name,
        targetId: message.senderId,
      ),
    );
  }

  void _handleCopyMessage(Message message) {
    // TODO: Implement copy to clipboard
    AppSnackBar.showInfo(context, context.l10n.chatMessageCopied);
  }

  /// Canonical profile navigation for the chat peer. Single callback shared
  /// by the AppBar identity surface and the bottomsheet identity row — avatar
  /// and username never navigate independently. Uses the canonical
  /// `/user/:userId` route with the OTHER user id (never the current user).
  void _openOtherUserProfile(BuildContext context, String otherUserId) {
    if (otherUserId.isEmpty) return;
    String currentUserId = '';
    try {
      currentUserId = ref.read(currentUserIdProvider);
    } catch (_) {
      currentUserId = '';
    }
    if (currentUserId.isNotEmpty && otherUserId == currentUserId) return;
    context.push('/user/$otherUserId');
  }

  void _showChatInfo(BuildContext context, Chat? chat) {
    if (chat == null) return;

    try {
      final userId = ref.read(currentUserIdProvider);
      final otherUserId = chat.getOtherParticipantId(userId);
      final otherLifecycle = chat.getOtherParticipantLifecycle(userId);
      final participantDegraded = otherLifecycle.isDegraded;
      // Identity parity with the AppBar via the canonical peer resolver:
      // degraded → redaction; missing → neutral unavailable label.
      // No UUID (full or prefix) is ever displayed.
      final displayLabel = resolveChatPeerDisplayName(
        l10n: context.l10n,
        participantNames: chat.participantNames,
        otherUserId: otherUserId,
        lifecycle: otherLifecycle,
      );
      final peerHandle = resolveChatPeerHandle(
        chat.participantNames,
        otherUserId,
      );
      final labelMuted = participantDegraded || peerHandle.isEmpty;
      final otherUserAvatar = participantDegraded
          ? null
          : chat.participantAvatars[otherUserId];
      final scheme = Theme.of(context).colorScheme;

      AppBottomSheetBase.show<void>(
        context: context,
        padding: const EdgeInsets.fromLTRB(
          AppMetrics.p16,
          AppMetrics.p0,
          AppMetrics.p16,
          AppMetrics.p16,
        ),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            // Identity row — ONE clickable surface to the peer profile.
            // No UUID, no database id, no internal metadata.
            _buildChatInfoSheetRow(
              context: context,
              key: const ValueKey('chatInfoIdentityRow'),
              title: displayLabel,
              titleColor: labelMuted ? scheme.onSurfaceVariant : null,
              italic: labelMuted,
              leading: ProfileAvatar(
                userId: otherUserId,
                size: 40,
                imageUrl: otherUserAvatar,
                showShadow: false,
              ),
              onTap: () {
                Navigator.of(context).pop();
                _openOtherUserProfile(context, otherUserId);
              },
            ),
            _buildChatInfoSheetRow(
              context: context,
              title: context.l10n.chatReportUser,
              leading: _buildChatInfoSheetIcon(scheme, Icons.report),
              onTap: () {
                Navigator.of(context).pop();
                _handleReportUser(context, otherUserId, displayLabel);
              },
            ),
            _buildChatInfoSheetRow(
              context: context,
              title: context.l10n.chatBlockAction,
              leading: _buildChatInfoSheetIcon(scheme, Icons.block),
              onTap: () {
                Navigator.of(context).pop();
                _handleBlockUser(context, otherUserId, displayLabel);
              },
            ),
            const SizedBox(height: 8),
            Container(
              width: double.infinity,
              height: 1,
              color: scheme.outlineVariant,
            ),
            const SizedBox(height: 8),
            _buildChatInfoSheetRow(
              context: context,
              title: context.l10n.bottomSheetCancel,
              titleColor: scheme.onSurfaceVariant,
              onTap: () => Navigator.of(context).pop(),
            ),
          ],
        ),
      );
    } catch (e) {
      // Failed to show chat info - log and optionally show to user
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.chatLoadInfoFailed);
      }
    }
  }

  /// Icon tile mirroring the canonical action-sheet visual grammar
  /// (40px tinted box, `AppShape.r12`, primary ink).
  Widget _buildChatInfoSheetIcon(ColorScheme scheme, IconData icon) {
    return Container(
      width: 40,
      height: 40,
      decoration: BoxDecoration(
        color: scheme.primary.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(AppShape.r12),
      ),
      child: Icon(icon, color: scheme.primary, size: AppIconSize.action),
    );
  }

  /// Single sheet row: leading visual + title + chevron. Same touch target
  /// grammar as [AppBottomSheetActions] (full-width InkWell, `p16` vertical).
  Widget _buildChatInfoSheetRow({
    required BuildContext context,
    required String title,
    required VoidCallback onTap,
    Widget? leading,
    Color? titleColor,
    bool italic = false,
    Key? key,
  }) {
    final scheme = Theme.of(context).colorScheme;
    return Material(
      color: Colors.transparent,
      child: InkWell(
        key: key,
        onTap: onTap,
        borderRadius: BorderRadius.circular(AppShape.r12),
        child: Container(
          width: double.infinity,
          padding: const EdgeInsets.symmetric(vertical: AppMetrics.p16),
          child: Row(
            children: [
              if (leading != null) ...[leading, const SizedBox(width: 16)],
              Expanded(
                child: Text(
                  title,
                  style: context.typeRoles.titleCompact.copyWith(
                    fontWeight: FontWeight.w500,
                    color: titleColor ?? scheme.onSurface,
                    fontStyle: italic ? FontStyle.italic : FontStyle.normal,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              Icon(
                Icons.chevron_right,
                color: scheme.onSurfaceVariant,
                size: AppIconSize.action,
              ),
            ],
          ),
        ),
      ),
    );
  }

  /// Handle report user from chat context
  ///
  /// Allows reporting a user from chat with context about the conversation.
  /// The chat ID is included in the description for moderator context.
  Future<void> _handleReportUser(
    BuildContext context,
    String targetUserId,
    String targetUserName,
  ) async {
    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      if (mounted) {
        ref.read(navigationHandlerProvider).navigateToSignIn();
      }
      return;
    }

    // Don't allow reporting yourself
    if (authState.user.id == targetUserId) {
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.chatCannotReportSelf);
      }
      return;
    }

    // Open the canonical report destination with user context.
    final result = await context.push<bool>(
      RoutePaths.reportLocation(
        targetType: ReportTargetType.user.name,
        targetId: targetUserId,
      ),
    );

    // After reporting, offer to block the user for immediate protection
    if (result == true && mounted) {
      final shouldBlock = await showReportFollowUpDialog(
        context: this.context,
        displayName: targetUserName,
      );
      if (shouldBlock && mounted) {
        _handleBlockUser(this.context, targetUserId, targetUserName);
      }
    }
  }

  void _showSupportInfo(BuildContext context, Chat? chat) {
    if (chat == null || !chat.isSupportChat) return;

    AppBottomSheetBase.show<void>(
      context: context,
      title: context.l10n.chatSupportLabel,
      padding: EdgeInsets.zero,
      content: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          ListTile(
            title: Text(
              context.l10n.chatSupportInfoCategory(
                chat.supportCategory?.label(context.l10n) ??
                    context.l10n.chatNotAvailable,
              ),
            ),
          ),
          ListTile(
            title: Text(
              context.l10n.chatSupportInfoStatus(
                chat.supportStatus?.label(context.l10n) ??
                    context.l10n.chatNotAvailable,
              ),
            ),
          ),
          if (chat.assignedAdminName != null)
            ListTile(
              title: Text(context.l10n.chatAgentName(chat.assignedAdminName!)),
            ),
          if (chat.linkedOrderId != null)
            ListTile(
              title: Text(
                // Order reference only: max 8 chars per the app-wide order
                // reference convention (support surfaces truncate the same
                // way). The internal linkedOrderId stays complete.
                context.l10n.chatSupportInfoOrderId(
                  shortChatOrderReference(chat.linkedOrderId!),
                ),
              ),
            ),
        ],
      ),
    );
  }

  /// Handle block user from chat
  ///
  /// Shows confirmation dialog and blocks the user if confirmed.
  /// After blocking, exits the chat screen to return to chat list.
  Future<void> _handleBlockUser(
    BuildContext context,
    String targetUserId,
    String targetDisplayName,
  ) async {
    final l10n = context.l10n;
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.chatBlockConfirmTitle(targetDisplayName),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                Icons.visibility_off_outlined,
                size: AppIconSize.action,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  context.l10n.chatBlockConsequenceView,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurface,
                    height: 1.3,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                Icons.person_off_outlined,
                size: AppIconSize.action,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  context.l10n.chatBlockConsequenceVisibility,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurface,
                    height: 1.3,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                Icons.chat_bubble_outline,
                size: AppIconSize.action,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  context.l10n.chatBlockConsequenceChatHidden,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurface,
                    height: 1.3,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                Icons.people_outline,
                size: AppIconSize.action,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  context.l10n.chatBlockConsequenceFollowRemoved,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurface,
                    height: 1.3,
                  ),
                ),
              ),
            ],
          ),
        ],
      ),
      confirmLabel: context.l10n.chatBlockAction,
      cancelLabel: context.l10n.chatDialogCancel,
      intent: AppDialogIntent.destructive,
    );

    if (!confirmed || !mounted) return;

    final success = await ref
        .read(blockActionsProvider.notifier)
        .blockUser(
          targetUserId: targetUserId,
          targetDisplayName: targetDisplayName,
        );

    if (!mounted) return;

    if (success) {
      AppSnackBar.showSuccess(
        this.context,
        l10n.chatBlockedSuccess(targetDisplayName),
      );
      // Exit the chat screen after blocking
      if (Navigator.of(this.context).canPop()) {
        Navigator.of(this.context).pop();
      }
    } else {
      final failure = ref.read(blockActionsProvider).failure;
      AppSnackBar.showError(
        this.context,
        blockActionFailureMessage(
          l10n,
          failure ?? BlockActionFailure.blockFailed,
        ),
      );
    }
  }

  /// Build blocked user banner for chat screen
  ///
  /// Shows a banner when chatting with a blocked user, with an unblock option.
  /// After unblocking, invalidates the blocked users provider to refresh state.
  Widget _buildBlockedUserBanner(BuildContext context, String blockedUserId) {
    final l10n = context.l10n;
    final chat = ref.read(chatDetailProvider(_providerKey)).chat;
    // UUID-FREE IDENTITY: never render the entity's UUID-prefix fallback.
    // A missing name collapses to the existing neutral copy.
    String displayName;
    try {
      if (chat == null) {
        displayName = l10n.chatUnknownDisplayName;
      } else {
        final currentUserId = ref.read(currentUserIdProvider);
        final peerHandle = resolveChatPeerHandle(
          chat.participantNames,
          chat.getOtherParticipantId(currentUserId),
        );
        displayName = peerHandle.isEmpty
            ? l10n.chatUnknownDisplayName
            : peerHandle;
      }
    } catch (_) {
      displayName = l10n.chatUnknownDisplayName;
    }

    return BlockedUserBanner(
      displayName: displayName,
      isLoading: ref.watch(
        blockActionsProvider.select(
          (s) => s.pendingTargetIds.contains(blockedUserId),
        ),
      ),
      onUnblock: () async {
        final success = await ref
            .read(blockActionsProvider.notifier)
            .unblockUser(targetUserId: blockedUserId);
        if (mounted && success) {
          AppSnackBar.showSuccess(
            this.context,
            l10n.chatUnblockedSuccess(displayName),
          );
        } else if (mounted) {
          final failure = ref.read(blockActionsProvider).failure;
          AppSnackBar.showError(
            this.context,
            blockActionFailureMessage(
              l10n,
              failure ?? BlockActionFailure.unblockFailed,
            ),
          );
        }
      },
    );
  }
}

/// Extension for DateTime comparison
extension DateTimeComparison on DateTime {
  bool isSameDate(DateTime other) {
    return year == other.year && month == other.month && day == other.day;
  }
}

/// Message list.
///
/// Ordered newest-first with `reverse: true`, so index 0 is the newest message
/// and is rendered at the BOTTOM — index + 1 is the OLDER neighbour.
///
/// One message per row. Resource-bearing rows are rendered from their own
/// payload only: the canonical `resource_projection` when the server resolved
/// one, else the transport snapshot the message already carries. The list makes
/// no per-item resource resolution — no detail-endpoint fan-out per page.
class _MessageListWidget extends ConsumerWidget {
  final List<Message> messages;
  final bool hasMoreMessages;
  final ScrollController scrollController;
  final String currentUserId;
  final Function(Message) onLongPress;
  final Function(ShareReference) onForSaleTap;
  final Function(Message) onPurchase;
  final void Function(Message) onDealBuy;
  final Future<void> Function(Message) onRetry;

  /// Screen-owned handler that resolves the bubble's Commerce target and
  /// forwards it. The per-bubble authorization is derived from the message's
  /// own server-projected viewer capability (see [viewerCanOfferShippingQuote]).
  final void Function(Message) onOfferShippingQuote;

  const _MessageListWidget({
    required this.messages,
    required this.hasMoreMessages,
    required this.scrollController,
    required this.currentUserId,
    required this.onLongPress,
    required this.onForSaleTap,
    required this.onPurchase,
    required this.onDealBuy,
    required this.onRetry,
    required this.onOfferShippingQuote,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return ListView.builder(
      controller: scrollController,
      reverse:
          true, // Backend already returns newest-first; render newest at bottom.
      itemCount: messages.length + (hasMoreMessages ? 1 : 0),
      itemBuilder: (context, index) {
        if (index == messages.length) {
          // Loading indicator for more messages
          return const Center(
            child: Padding(
              padding: EdgeInsets.all(AppMetrics.p16),
              child: CircularProgressIndicator(),
            ),
          );
        }

        final message = messages[index];
        // The list is newest-first, so index + 1 is the OLDER neighbour: the one
        // rendered ABOVE this message, not the "next" one.
        final olderMessage = index < messages.length - 1
            ? messages[index + 1]
            : null;

        try {
          final isFromUser = message.isFromUser(currentUserId);
          final showAvatar =
              olderMessage == null || olderMessage.senderId != message.senderId;
          final showDateHeader = _shouldShowDateHeader(message, olderMessage);

          // The `⋮` product action is offered ONLY when the SERVER-PROJECTED
          // viewer capability grants product ownership to this viewer AND the
          // bubble is a LIVE product context. The bubble SENDER is irrelevant.
          final productMenu =
              viewerCanOfferShippingQuote(message) &&
                  sellerShippingQuoteTargetForMessage(message) != null
              ? () => onOfferShippingQuote(message)
              : null;

          return Column(
            children: [
              if (showDateHeader) _buildDateHeader(context, message.createdAt),
              MessageBubble(
                message: message,
                isFromUser: isFromUser,
                showAvatar: showAvatar,
                onLongPress: () => onLongPress(message),
                onRetry: message.status == MessageStatus.failed
                    ? () => onRetry(message)
                    : null,
                onTap:
                    message.objectReference?.targetType ==
                            ShareTargetType.forSale &&
                        message.objectReference != null
                    ? () => onForSaleTap(message.objectReference!)
                    : null,
                currentUserId: currentUserId,
                onPurchase: message.hasAttachment
                    ? () => onPurchase(message)
                    : null,
                onDealBuy: () => onDealBuy(message),
                onProductMenu: productMenu,
              ),
            ],
          );
        } catch (_) {
          return const SizedBox.shrink();
        }
      },
    );
  }

  Widget _buildDateHeader(BuildContext context, DateTime date) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: AppMetrics.p8),
      child: Center(
        child: Container(
          padding: const EdgeInsets.symmetric(
            horizontal: AppMetrics.p12,
            vertical: AppMetrics.p4,
          ),
          decoration: BoxDecoration(
            color: Theme.of(context).colorScheme.surfaceContainerHighest,
            borderRadius: BorderRadius.circular(AppShape.r12),
          ),
          child: Text(
            _formatDate(context, date),
            style: context.typeRoles.labelMicro.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ),
      ),
    );
  }

  bool _shouldShowDateHeader(Message current, Message? older) {
    if (older == null) return false;
    return !current.createdAt.isSameDate(older.createdAt);
  }

  /// Day-separator labels are presentation-specific to this chat surface
  /// (Today/Yesterday + calendar fallback). They intentionally do NOT flow
  /// through `context.formatRelativeTime`: this is a day pill, not a relative
  /// fact.
  String _formatDate(BuildContext context, DateTime dateTime) {
    final now = DateTime.now();
    final diff = now.difference(dateTime);

    if (diff.inDays == 0) {
      return context.l10n.chatDayToday;
    } else if (diff.inDays == 1) {
      return context.l10n.chatDayYesterday;
    }
    return context.formatters.formatDate(dateTime);
  }
}
