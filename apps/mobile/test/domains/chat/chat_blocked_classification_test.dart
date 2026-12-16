import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_error_codes.dart' as api_codes;
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_notifier.dart';

void main() {
  group('isBlockedSendFailure', () {
    test('USER_BLOCKED code is blocked regardless of message', () {
      expect(
        isBlockedSendFailure(
          code: api_codes.userBlocked,
          message: 'You cannot send messages to this user.',
        ),
        isTrue,
      );
      expect(isBlockedSendFailure(code: 'USER_BLOCKED'), isTrue);
    });

    test('structured non-block codes are never blocked', () {
      for (final code in <String?>[
        'FORBIDDEN',
        'NOT_FOUND',
        'BACKEND_UNREACHABLE',
        'TIMEOUT',
        'NETWORK_ERROR',
        'UNKNOWN_ERROR',
        'CREATE_OUTCOME_UNKNOWN',
      ]) {
        expect(
          isBlockedSendFailure(
            code: code,
            message: 'You have been blocked by this user',
          ),
          isFalse,
          reason: 'code $code must win over a blocked-sounding message',
        );
      }
    });

    test('transport codes carrying blocked text are not blocks', () {
      expect(
        isBlockedSendFailure(
          code: api_codes.networkError,
          message: 'socket blocked reset by peer',
        ),
        isFalse,
      );
      expect(
        isBlockedSendFailure(
          code: api_codes.backendUnreachable,
          message: 'blocked host unreachable',
        ),
        isFalse,
      );
    });

    test('legacy uncoded blocked text still maps to blocked', () {
      expect(
        isBlockedSendFailure(
          code: null,
          message: 'You have been blocked by this user',
        ),
        isTrue,
      );
    });

    test('uncoded non-block text and nulls are not blocked', () {
      expect(isBlockedSendFailure(code: null, message: 'oops'), isFalse);
      expect(isBlockedSendFailure(code: null), isFalse);
    });
  });

  test('userBlocked constant matches the backend USER_BLOCKED code', () {
    expect(api_codes.userBlocked, 'USER_BLOCKED');
  });
}
