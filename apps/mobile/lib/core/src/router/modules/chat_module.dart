import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
// PHASE 7-8 CUTOVER: Using chat_refactor screens
import 'package:hishumi/domains/chat/chat/chat.dart';
import 'package:hishumi/core/src/router/route_paths.dart';
import 'package:hishumi/domains/chat/chat/presentation/models/pending_commerce_attachment.dart';
import 'base_module.dart';

/// Chat Module - Routes dan dependencies untuk fitur chat
/// PHASE 7-8 CUTOVER: Now using chat_refactor screens
class ChatModule implements BaseModule {
  @override
  String get moduleName => 'Chat';

  @override
  List<GoRoute> get routes => _chatRoutes;

  late final List<GoRoute> _chatRoutes;

  @override
  Future<void> initialize() async {
    // Chat module dependencies sudah di-setup di core/di/di.dart
    // Initialize routes
    _chatRoutes = _buildRoutes();
  }

  @override
  void dispose() {
    // Clean up resources if needed
  }

  List<GoRoute> _buildRoutes() {
    return [
      // Chat list route - PHASE 7-8: Using chat_refactor
      GoRoute(
        path: RoutePaths.chat,
        name: RouteNames.chat,
        builder: (context, state) => const ChatListScreen(),
      ),

      // New chat route - Using chat_refactor screen
      GoRoute(
        path: RoutePaths.newChat,
        name: RouteNames.newChat,
        builder: (context, state) => const NewChatScreen(),
      ),

      // Chat conversation route - PHASE 7-8: Using chat_refactor
      GoRoute(
        path: RoutePaths.chatConversation,
        name: RouteNames.chatConversation,
        builder: (context, state) {
          final conversationId = state.pathParameters['conversationId'];

          if (conversationId == null || conversationId.isEmpty) {
            return Scaffold(
              body: Center(child: Text(context.l10n.chatInvalidConversationId)),
            );
          }

          // Extract route extras from commerce detail entry points
          final extra = state.extra as Map<String, dynamic>?;
          final initialMessage = extra?['initialMessage'] as String?;
          // Canonical commerce chat opener (openCommerceChat) delivers the
          // pending product attachment here.
          final pendingCommerce =
              extra?['pendingCommerce'] as PendingCommerceAttachment?;
          // Optional composer draft (Checkout uncovered-shipping shortcut).
          // Pre-fills the textarea only; never auto-sends.
          final draftMessage = extra?['draftMessage'] as String?;

          return ChatDetailScreen(
            chatId: conversationId,
            initialMessage: initialMessage,
            pendingCommerce: pendingCommerce,
            draftMessage: draftMessage,
          );
        },
      ),

      // PENDING DIRECT CHAT route — conversation addressed by user id.
      // Opening this route NEVER creates a conversation: the screen resolves
      // an existing room read-only, and the first accepted message creates the
      // room atomically server-side.
      GoRoute(
        path: '${RoutePaths.chatDirect}/:userId',
        name: RouteNames.chatDirect,
        builder: (context, state) {
          final userId = state.pathParameters['userId'];

          if (userId == null || userId.isEmpty) {
            return Scaffold(
              body: Center(child: Text(context.l10n.chatInvalidUserId)),
            );
          }

          final extra = state.extra as Map<String, dynamic>?;
          final pendingCommerce =
              extra?['pendingCommerce'] as PendingCommerceAttachment?;
          final draftMessage = extra?['draftMessage'] as String?;
          final orderId = extra?['orderId'] as String?;

          return ChatDetailScreen(
            otherUserId: userId,
            orderId: orderId,
            pendingCommerce: pendingCommerce,
            draftMessage: draftMessage,
          );
        },
      ),
    ];
  }

  @override
  void registerRoutes(List<GoRoute> routes) {
    routes.addAll(_chatRoutes);
  }
}
