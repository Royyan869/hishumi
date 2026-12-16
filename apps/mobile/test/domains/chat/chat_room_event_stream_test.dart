import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/domains/chat/chat/data/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_room_event_dto.dart';
import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart';

Map<String, dynamic> _roomCreatedPayload() => <String, dynamic>{
  'room_id': 'room_created_1',
  'room_type': 'direct',
  'other_user_id': 'user_other',
  'other_user': <String, dynamic>{
    'id': 'user_other',
    'display_name': 'Other User',
    'username': 'other_user',
    'avatar_url': 'https://example.com/avatar.png',
    'lifecycle': 'active',
  },
  'context': <String, dynamic>{'target_type': 'forSale', 'target_id': 'lst_1'},
  'context_set_by': 'user_self',
  'linked_order_id': null,
  'last_message': null,
  'unread_count': 2,
  'created_at': '2026-06-02T10:00:00.000Z',
  'updated_at': '2026-06-02T10:01:00.000Z',
  'last_message_at': '2026-06-02T10:01:00.000Z',
};

Map<String, dynamic> _roomUpdatedPayload() => <String, dynamic>{
  'room_id': 'room_updated_1',
  'room_type': 'direct',
  'other_user_id': 'user_other',
  'other_user': <String, dynamic>{
    'id': 'user_other',
    'display_name': 'Other User',
    'username': 'other_user',
    'avatar_url': 'https://example.com/avatar.png',
    'lifecycle': 'active',
  },
  'context': <String, dynamic>{'target_type': 'forSale', 'target_id': 'lst_1'},
  'context_set_by': 'user_self',
  'linked_order_id': 'order_1',
  'last_message': <String, dynamic>{
    'id': 'msg_last_1',
    'room_id': 'room_updated_1',
    'sender_id': 'user_other',
    'message_type': 'text',
    'body': 'preview message',
    'is_hidden': false,
    'created_at': '2026-06-02T10:04:00.000Z',
  },
  'unread_count': 1,
  'created_at': '2026-06-02T10:00:00.000Z',
  'updated_at': '2026-06-02T10:05:00.000Z',
  'last_message_at': '2026-06-02T10:04:00.000Z',
};

Map<String, dynamic> _roomMalformedPayload() => <String, dynamic>{
  'room_type': 'direct',
  'other_user_id': 'user_other',
  'created_at': '2026-06-02T10:00:00.000Z',
  'updated_at': '2026-06-02T10:05:00.000Z',
  'last_message_at': '2026-06-02T10:04:00.000Z',
};

void main() {
  group('Chat realtime gateway (fed only by RealtimeCoordinator)', () {
    test('chat.room.created emits one typed room event', () async {
      final gateway = ChatRealtimeGateway();
      final events = <ChatRoomEventDto>[];
      final sub = gateway.events.listen(events.add);

      final accepted = gateway.ingest(
        'chat.room.created',
        _roomCreatedPayload(),
        viewerUserId: 'user_self',
      );

      await Future<void>.delayed(Duration.zero);

      expect(accepted, isTrue);
      expect(events, hasLength(1));
      expect(events.single.eventType, WebSocketEventType.roomCreated);
      expect(events.single.roomId, 'room_created_1');
      expect(
        events.single.viewerUserId,
        'user_self',
        reason: 'the session stamp is transport metadata for account isolation',
      );
      expect(events.single.lastMessage, isNull);
      expect(events.single.unreadCount, 2);

      await sub.cancel();
      await gateway.dispose();
    });

    test('chat.room.updated emits one typed room event', () async {
      final gateway = ChatRealtimeGateway();
      final events = <ChatRoomEventDto>[];
      final sub = gateway.events.listen(events.add);

      gateway.ingest('chat.room.updated', _roomUpdatedPayload());

      await Future<void>.delayed(Duration.zero);

      expect(events, hasLength(1));
      expect(events.single.eventType, WebSocketEventType.roomUpdated);
      expect(events.single.roomId, 'room_updated_1');
      expect(events.single.lastMessage, isNotNull);
      expect(events.single.lastMessage!.isHidden, isFalse);
      expect(events.single.lastMessage!.body, 'preview message');

      await sub.cancel();
      await gateway.dispose();
    });

    test('malformed room payload is rejected and emits nothing', () async {
      final gateway = ChatRealtimeGateway();
      final events = <ChatRoomEventDto>[];
      final sub = gateway.events.listen(events.add);

      final accepted = gateway.ingest(
        'chat.room.updated',
        _roomMalformedPayload(),
      );

      await Future<void>.delayed(Duration.zero);

      expect(accepted, isFalse);
      expect(events, isEmpty);

      await sub.cancel();
      await gateway.dispose();
    });

    test('unknown/non-room event names are rejected', () async {
      final gateway = ChatRealtimeGateway();
      final events = <ChatRoomEventDto>[];
      final sub = gateway.events.listen(events.add);

      expect(
        gateway.ingest('chat.room.removed', _roomCreatedPayload()),
        isFalse,
      );
      expect(
        gateway.ingest('chat.message.sent', _roomCreatedPayload()),
        isFalse,
      );

      await Future<void>.delayed(Duration.zero);

      expect(events, isEmpty);

      await sub.cancel();
      await gateway.dispose();
    });

    test('gateway dispose closes the stream', () async {
      final gateway = ChatRealtimeGateway();
      final done = expectLater(gateway.events, emitsDone);

      await gateway.dispose();

      await done;
    });
  });
}
