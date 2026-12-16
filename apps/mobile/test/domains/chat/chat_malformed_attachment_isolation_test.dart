import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_room_event_dto.dart';
import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart';
import 'package:hishumi/domains/chat/chat/data/mappers/chat_mapper.dart';

/// F1 — Malformed attachment isolation.
///
/// Invariant: a failure to parse ONE attachment must be isolated to that
/// attachment. The hosting message and every other message must still parse
/// as long as their core fields are valid. A dropped attachment is never
/// replaced with invented product facts — it parses as `null`.
void main() {
  group('F1 malformed attachment isolation', () {
    test('valid reference attachment still parses identically', () {
      final dto = MessageDto.fromJson(
        _messageJson(
          id: 'm-valid',
          attachment: {
            'type': 'reference',
            'data': {
              'target_type': 'for_sale',
              'target_id': 'forSale-1',
              'preview': {'title': 'Produk'},
            },
          },
        ),
      );

      expect(dto.attachment, isNotNull);
      expect(dto.attachment!.type, 'reference');
      expect(dto.content, 'hello');
    });

    test('reference without full identity does not fail the message', () {
      final dto = MessageDto.fromJson(
        _messageJson(
          id: 'm-noid',
          attachment: {
            'type': 'reference',
            'data': {
              'preview': {'title': 'FAKE CLIENT SNAPSHOT'},
            },
          },
        ),
      );

      expect(dto.id, 'm-noid');
      expect(dto.content, 'hello');
      expect(dto.attachment, isNull);
    });

    test('reference with unknown target_type does not fail the message', () {
      final dto = MessageDto.fromJson(
        _messageJson(
          id: 'm-badtype',
          attachment: {
            'type': 'reference',
            'data': {
              'target_type': 'flying_carpet',
              'target_id': 'x-1',
              'preview': {'title': '???'},
            },
          },
        ),
      );

      expect(dto.id, 'm-badtype');
      expect(dto.attachment, isNull);
    });

    test('unknown attachment type does not fail the message', () {
      final dto = MessageDto.fromJson(
        _messageJson(
          id: 'm-unknown',
          attachment: {
            'type': 'hologram_v2',
            'data': {'whatever': true},
          },
        ),
      );

      expect(dto.id, 'm-unknown');
      expect(dto.content, 'hello');
      expect(dto.attachment, isNull);
    });

    test('malformed variant inside a message list does not kill siblings', () {
      final list = ListMessagesDto.fromJson({
        'messages': [
          _messageJson(
            id: 'm-good',
            attachment: {
              'type': 'reference',
              'data': {
                'target_type': 'auction',
                'target_id': 'auction-1',
                'preview': {'title': 'Lelang'},
              },
            },
          ),
          _messageJson(
            id: 'm-poison-missing-id',
            attachment: {
              'type': 'reference',
              'data': {'target_type': 'for_sale'},
            },
          ),
          _messageJson(
            id: 'm-poison-unknown-type',
            attachment: {'type': 'time_machine', 'data': {}},
          ),
          _messageJson(id: 'm-plain'),
        ],
        'has_more': false,
      });

      expect(list.messages.map((m) => m.id).toList(), [
        'm-good',
        'm-poison-missing-id',
        'm-poison-unknown-type',
        'm-plain',
      ]);
      expect(list.messages[0].attachment, isNotNull);
      expect(list.messages[1].attachment, isNull);
      expect(list.messages[2].attachment, isNull);
      expect(list.messages[3].attachment, isNull);
    });

    test('dropped attachment maps to domain without invented facts', () {
      final dto = MessageDto.fromJson(
        _messageJson(
          id: 'm-drop',
          attachment: {
            'type': 'reference',
            'data': {
              // Poisoned preview: must never become product truth.
              'target_type': 'for_sale',
              'preview': {'title': 'FAKE CLIENT SNAPSHOT'},
            },
          },
        ),
      );

      final message = ChatMapper.messageToDomain(dto);
      expect(message.id, 'm-drop');
      expect(message.content, 'hello');
      expect(message.objectReference, isNull);
    });

    test('invalid core message payload still fails per prior contract', () {
      expect(
        () => MessageDto.fromJson(_messageJson(id: 'm-core')..remove('id')),
        throwsA(anything),
      );
    });

    test('WS room event keeps raw attachment map without parse drift', () {
      final event = ChatRoomEventDto.fromJson({
        'room_id': 'r1',
        'room_type': 'direct',
        'other_user_id': 'u2',
        'other_user': {'id': 'u2', 'username': 'peer'},
        'unread_count': 0,
        'created_at': '2026-06-01T00:00:00.000Z',
        'updated_at': '2026-06-01T00:00:00.000Z',
        'last_message_at': '2026-06-01T00:00:00.000Z',
        'last_message': {
          'id': 'm-ws',
          'room_id': 'r1',
          'sender_id': 'u1',
          'message_type': 'text',
          'body': 'hi',
          // Unknown attachment shape: WS stores it raw and never throws.
          'attachment_json': {'type': 'hologram_v2', 'data': {}},
          'created_at': '2026-06-01T00:00:00.000Z',
        },
      }, eventType: WebSocketEventType.roomUpdated);

      // REST and WS agree: the attachment is preserved-but-uninterpreted,
      // never a second parse authority.
      expect(event.lastMessage, isNotNull);
      expect(event.lastMessage!.attachmentJson, {
        'type': 'hologram_v2',
        'data': {},
      });
    });
  });
}

Map<String, dynamic> _messageJson({
  required String id,
  Map<String, dynamic>? attachment,
}) {
  final json = <String, dynamic>{
    'id': id,
    'chat_room_id': 'c1',
    'sender_id': 'u1',
    'sender_name': 'Sender',
    'content': 'hello',
    'type': 'text',
    'status': 'sent',
    'is_read': false,
    'is_edited': false,
    'created_at': '2026-06-01T00:00:00.000Z',
    'updated_at': '2026-06-01T00:00:00.000Z',
  };
  if (attachment != null) json['attachment_json'] = attachment;
  return json;
}
