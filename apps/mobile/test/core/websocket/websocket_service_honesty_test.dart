// Runtime Honesty Tier 4 — WebSocketService.
//
// Verifies the remaining runtime contract:
//   1. `_handleMessage` parse failures emit a stream error on the `messages`
//      stream (instead of being silently logged) AND the controller stays open
//      so subsequent valid frames still flow through.
//   2. The dead room-subscription / ACK transport contract stays dead.
//
// The subscribe/unsubscribe/ACK machinery was deleted together with its only
// producer (`chat.message.sent`): the per-viewer `chat.room.updated` summary is
// the ONE live-message signal and requires no room subscription.

import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/websocket/websocket_message.dart';
import 'package:hishumi/core/websocket/websocket_service.dart';

void main() {
  group('WebSocketService — message parse honesty (C1)', () {
    test('malformed frame emits stream error and the service keeps the '
        'messages stream open for subsequent valid frames', () async {
      final service = WebSocketService(baseUrl: 'ws://example.invalid');
      service.primeMessageControllerForTest();

      final errors = <Object>[];
      final messages = <WebSocketMessage>[];
      final sub = service.messages.listen(messages.add, onError: errors.add);

      // 1) Drive a malformed frame — the parse error path must emit
      // a stream error instead of swallowing it.
      service.handleMessageForTest('this is not JSON');

      // Yield to let the stream deliver the error.
      await Future<void>.delayed(Duration.zero);

      expect(
        errors,
        hasLength(1),
        reason: 'malformed frame must surface as a stream error',
      );
      expect(errors.single, isA<FormatException>());

      // 2) Drive a VALID frame next — the controller must still be
      // open and deliver the message normally.
      service.handleMessageForTest(
        jsonEncode({
          'id': 'msg_recovered',
          'type': 'chat',
          'timestamp': DateTime.utc(2026, 5, 16).toIso8601String(),
          'from': 'user_1',
          'data': {'content': 'after the parse error'},
        }),
      );

      await Future<void>.delayed(Duration.zero);

      expect(
        messages,
        hasLength(1),
        reason:
            'service must remain alive after a parse error — '
            'subsequent valid frames still flow through',
      );
      expect(messages.single.id, equals('msg_recovered'));

      await sub.cancel();
    });
  });

  group('dead transport contract — negative proof', () {
    test('room subscribe/unsubscribe + ACK machinery stays deleted', () {
      final serviceSource = File(
        'lib/core/websocket/websocket_service.dart',
      ).readAsStringSync();
      expect(serviceSource.contains('subscribeToRoom'), isFalse);
      expect(serviceSource.contains('unsubscribeFromRoom'), isFalse);
      expect(serviceSource.contains('_resubscribeRooms'), isFalse);
      expect(serviceSource.contains('_pendingAcks'), isFalse);
      expect(serviceSource.contains('_subscribedRooms'), isFalse);

      final messageSource = File(
        'lib/core/websocket/websocket_message.dart',
      ).readAsStringSync();
      expect(messageSource.contains('requireAck'), isFalse);
      expect(messageSource.contains('require_ack'), isFalse);
    });
  });
}
