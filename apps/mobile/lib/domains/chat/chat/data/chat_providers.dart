/// Chat Data Providers - Riverpod providers for chat data layer
///
/// This file provides all data dependencies for the chat feature using pure Riverpod.
/// Replaces the GetIt-based ChatApiDI dependency injection.
///
/// MIGRATION STATUS: Migrated from chat_api_di.dart (GetIt) to Riverpod
library;

import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_room_event_dto.dart';
import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart'
    show WebSocketEventType;
import 'package:hishumi/domains/chat/chat/data/remote/chat_api_datasource.dart';
import 'package:hishumi/domains/chat/chat/data/repositories/chat_repository_impl.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';

// =============================================================================
// DATASOURCE PROVIDERS
// =============================================================================

/// Chat API Datasource Provider
final chatApiDatasourceProvider = Provider<ChatApiDatasource>((ref) {
  final apiClient = ref.watch(apiClientProvider);
  final logger = ref.watch(loggerServiceProvider);
  return ChatApiDatasource(apiClient, logger: logger);
});

// =============================================================================
// REPOSITORY PROVIDERS
// =============================================================================

/// Chat Repository Provider
///
/// Provides the API implementation of ChatRepository.
/// This replaces the GetIt-based ChatApiDI.chatRepository.
///
/// MIGRATION: Previously accessed via ChatApiDI.chatRepository or the generic `sl` accessor
final chatRepositoryProvider = Provider<ChatRepository>((ref) {
  final apiDatasource = ref.watch(chatApiDatasourceProvider);
  return ChatRepositoryImpl(apiDatasource: apiDatasource);
});

// =============================================================================
// REALTIME GATEWAY
// =============================================================================

/// Chat's domain-owned realtime synchronization seam.
///
/// The ONLY production caller is the chat presentation seam
/// `applyChatRealtimeEvent` (which the app-root RealtimeCoordinator invokes for
/// every validated `chat.room.created` / `chat.room.updated` frame). This
/// gateway parses the canonical room-summary payload and publishes typed room
/// events to the existing chat-list/thread synchronizers.
///
/// This is NOT a second realtime authority: it never opens a connection and
/// never reads the socket. It also does NOT own the badge — the badge is a
/// server projection invalidated by the caller for every accepted frame, so it
/// converges even when no chat surface is mounted.
class ChatRealtimeGateway {
  final StreamController<ChatRoomEventDto> _controller =
      StreamController<ChatRoomEventDto>.broadcast();

  Stream<ChatRoomEventDto> get events => _controller.stream;

  /// Returns true when the frame was a valid chat room event and was emitted.
  ///
  /// [viewerUserId] is the authenticated session that received the frame.
  /// It is stamped onto the parsed event so consumers can reject a frame that
  /// belongs to a previous account after a switch.
  bool ingest(String type, Map<String, dynamic> data, {String? viewerUserId}) {
    final eventType = switch (type) {
      'chat.room.created' => WebSocketEventType.roomCreated,
      'chat.room.updated' => WebSocketEventType.roomUpdated,
      _ => null,
    };
    if (eventType == null) return false;

    try {
      _controller.add(
        ChatRoomEventDto.fromJson(
          data,
          eventType: eventType,
          viewerUserId: viewerUserId,
        ),
      );
      return true;
    } catch (error) {
      // Malformed room payload → no event, no state mutation. Logged so a
      // backend payload drift is diagnosable instead of a silent dead badge.
      debugPrint('[CHAT] dropped $type frame: $error');
      return false;
    }
  }

  Future<void> dispose() => _controller.close();
}

final chatRealtimeGatewayProvider = Provider<ChatRealtimeGateway>((ref) {
  final gateway = ChatRealtimeGateway();
  ref.onDispose(gateway.dispose);
  return gateway;
});

/// Parsed chat room event stream.
///
/// Consumers (ChatList, ChatDetail) listen here. The stream is fed ONLY by the
/// app-root coordinator through [ChatRealtimeGateway].
final chatRoomEventsProvider = StreamProvider.autoDispose<ChatRoomEventDto>((
  ref,
) {
  return ref.watch(chatRealtimeGatewayProvider).events;
});
