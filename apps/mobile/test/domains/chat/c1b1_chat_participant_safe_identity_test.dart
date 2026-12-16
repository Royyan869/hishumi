// C1B1 — Chat participant safe identity tests (Phase 2 convergence).
//
// Validates:
//   A) Chat entity raw identity availability (participant map + id resolution;
//      the entity fabricates NO display copy and performs NO localization)
//   B) formatChatHandle presentation helper
//   C) Canonical resolver composition (named / missing / degraded / fail-closed)
//   D) Negative contracts preventing UUID / @User / ? / synthetic fallbacks
//   E) Avatar URL passthrough
//
// Classification: behavioral-unit tests (pure entity / helper functions,
// no widget pumping).
//
// Scope: chat participant identity only. Does not cover:
//   - message sender labels (protected — message_bubble.dart unchanged)
//   - support/system chat identity (protected)
//   - lifecycle redaction visuals (validated in E10/E4.3 tests + widget tests)
//   - new-chat / search / mentions (C1A scope)
//
// Stage history:
//   - getOtherParticipantUsername → getOtherParticipantName (canonical)
//   - chatParticipantLabel → formatChatHandle (canonical)
//   - Phase 2: getOtherParticipantName REMOVED (UUID-prefix fallback deleted).
//     Display composition lives in resolveChatPeerDisplayName; the entity
//     exposes raw availability only.

import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';

import 'package:hishumi/domains/chat/chat/data/dto/chat_dto.dart';
import 'package:hishumi/domains/chat/chat/data/mappers/chat_mapper.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/utils/chat_identity_display.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

final _id = lookupAppLocalizations(const Locale('id'));

// =============================================================================
// Fixtures
// =============================================================================

const _otherUserId = '00000000-0000-0000-0000-000000000002';
const _roomId = '00000000-0000-0000-0000-000000000010';

/// Build a Chat entity directly (bypasses DTO parsing to test entity contract).
Chat _chatWithParticipant({
  String? username,
  String? avatarUrl,
  String lifecycle = 'active',
}) {
  final names = <String, String>{};
  final avatars = <String, String?>{};
  if (username != null) {
    names[_otherUserId] = username;
  }
  if (avatarUrl != null && avatarUrl.isNotEmpty) {
    avatars[_otherUserId] = avatarUrl;
  }
  return Chat(
    id: _roomId,
    type: ChatType.private,
    participantIds: [_otherUserId],
    participantNames: names,
    participantAvatars: avatars,
    createdAt: DateTime.parse('2026-01-01T00:00:00.000Z'),
    participantLifecycles: {
      _otherUserId: ContentLifecycleParse.fromWire(lifecycle),
    },
  );
}

/// Build via DTO → mapper (full ingress path).
Chat _chatFromDto({String? username, String? avatarUrl, String? lifecycle}) {
  final otherUser = <String, dynamic>{};
  if (username != null) otherUser['username'] = username;
  if (avatarUrl != null) otherUser['avatar_url'] = avatarUrl;
  if (lifecycle != null) otherUser['lifecycle'] = lifecycle;
  final dto = ChatDto.fromJson(<String, dynamic>{
    'id': _roomId,
    'other_user_id': _otherUserId,
    'room_type': 'direct',
    'created_at': '2026-01-01T00:00:00.000Z',
    'other_user': otherUser,
  });
  return ChatMapper.toDomain(dto);
}

/// Canonical display composition used by every peer surface.
String _display(Chat chat) {
  final otherUserId = chat.getOtherParticipantId('');
  return resolveChatPeerDisplayName(
    l10n: _id,
    participantNames: chat.participantNames,
    otherUserId: otherUserId,
    lifecycle: chat.getOtherParticipantLifecycle(''),
  );
}

// =============================================================================
// A) Chat entity raw identity availability — behavioral unit
// =============================================================================

void main() {
  group('C1B1 — Chat entity exposes raw availability (no display copy)', () {
    test('valid username is stored verbatim in participantNames', () {
      final chat = _chatWithParticipant(username: 'alice');
      expect(chat.participantNames[_otherUserId], 'alice');
    });

    test('missing username leaves no fabricated entry', () {
      final chat = _chatWithParticipant(username: null);
      expect(chat.participantNames.containsKey(_otherUserId), isFalse);
      // No 'User ...' fallback exists anywhere on the entity.
      expect(
        chat.participantNames.values.any((v) => v.startsWith('User ')),
        isFalse,
      );
    });

    test('whitespace-only username is stored as-is (no entity filtering)', () {
      final chat = _chatWithParticipant(username: '   ');
      expect(chat.participantNames[_otherUserId], '   ');
    });

    test('UUID-shaped stored name is preserved (no entity filtering)', () {
      for (final uuid in [
        'deadbeef-1234-5678-9abc-def012345678',
        'DEADBEEF-1234-5678-9ABC-DEF012345678',
        'user_deadbeef',
      ]) {
        final chat = _chatWithParticipant(username: uuid);
        expect(chat.participantNames[_otherUserId], uuid);
      }
    });

    test('getOtherParticipantId resolves the peer id (internal use)', () {
      final chat = _chatWithParticipant(username: 'alice');
      expect(chat.getOtherParticipantId('my-user-id'), _otherUserId);
    });

    test('getOtherParticipantId on empty participantIds throws StateError', () {
      expect(
        () => Chat(
          id: _roomId,
          type: ChatType.private,
          participantIds: const [],
          participantNames: const {},
          participantAvatars: const {},
          createdAt: DateTime.parse('2026-01-01T00:00:00.000Z'),
        ).getOtherParticipantId(''),
        throwsA(isA<StateError>()),
      );
    });

    test('missing lifecycle fails closed to unavailable', () {
      final chat = Chat(
        id: _roomId,
        type: ChatType.private,
        participantIds: [_otherUserId],
        participantNames: const {},
        participantAvatars: const {},
        createdAt: DateTime.parse('2026-01-01T00:00:00.000Z'),
      );
      expect(
        chat.getOtherParticipantLifecycle(''),
        ContentLifecycle.unavailable,
      );
    });
  });

  // ===========================================================================
  // B) formatChatHandle presentation helper — behavioral unit (unchanged)
  // ===========================================================================

  group('C1B1 — formatChatHandle (presentation)', () {
    test('valid raw username → @username', () {
      expect(formatChatHandle('alice'), '@alice');
    });

    test('leading-@ username → single @ (normalised)', () {
      expect(formatChatHandle('@alice'), '@alice');
    });

    test('double-@ username → preserved as-is (@-prefix check only)', () {
      expect(formatChatHandle('@@alice'), '@@alice');
    });

    test('empty username → empty string', () {
      expect(formatChatHandle(''), '');
    });

    test('whitespace-only username → empty after trim', () {
      expect(formatChatHandle('   '), '');
    });

    test('never returns @User', () {
      expect(formatChatHandle(''), isNot('@User'));
      expect(formatChatHandle('   '), isNot('@User'));
    });

    test('underscore-separated username → single @', () {
      expect(formatChatHandle('john_doe'), '@john_doe');
    });
  });

  // ===========================================================================
  // C) Canonical resolver composition — behavioral unit
  // ===========================================================================

  group('C1B1 — resolveChatPeerDisplayName composition', () {
    test('valid username + active lifecycle → @username', () {
      expect(_display(_chatWithParticipant(username: 'alice')), '@alice');
    });

    test('null username + active lifecycle → neutral missing label', () {
      expect(
        _display(_chatWithParticipant(username: null)),
        _id.identityUnavailable,
      );
    });

    test('empty username + active lifecycle → neutral missing label', () {
      expect(
        _display(_chatWithParticipant(username: '')),
        _id.identityUnavailable,
      );
    });

    test(
      'DTO ingress: missing lifecycle keys → fail-closed unavailable',
      () {
        final chat = _chatFromDto(username: 'alice');
        final lifecycle = chat.getOtherParticipantLifecycle('');
        // No lifecycle keys on the wire → entity fails closed.
        expect(lifecycle.isDegraded, isTrue);
        expect(_display(chat), _id.identityUnavailable);
      },
    );

    test('DTO ingress: explicit active + username → @username', () {
      final chat = _chatFromDto(username: 'alice', lifecycle: 'active');
      expect(_display(chat), '@alice');
    });

    test('DTO ingress: missing username → neutral label, no fallback', () {
      final chat = _chatFromDto(username: null);
      final display = _display(chat);
      expect(display, _id.identityUnavailable);
      expect(display.startsWith('User '), isFalse);
      expect(display.startsWith('@User'), isFalse);
    });

    test('DTO ingress: empty username → neutral label, no fallback', () {
      final chat = _chatFromDto(username: '');
      expect(_display(chat), _id.identityUnavailable);
    });

    test('DTO ingress: leading-@ username normalises to single @', () {
      final chat = _chatFromDto(username: '@alice', lifecycle: 'active');
      expect(_display(chat), '@alice');
    });

    test('UUID-shaped stored name + active lifecycle → shown as-is', () {
      // D-1: mobile never filters by string shape. A stored UUID-like name
      // is backend data and passes through; the backend no longer emits
      // synthetic names for missing profiles.
      final chat = _chatWithParticipant(username: _otherUserId);
      expect(_display(chat), '@$_otherUserId');
    });

    test('genuine user_deadbeef renders as a valid handle', () {
      final chat = _chatWithParticipant(username: 'user_deadbeef');
      expect(_display(chat), '@user_deadbeef');
    });

    test('lifecycle takes priority over valid username', () {
      final chat = _chatWithParticipant(
        username: 'alice',
        lifecycle: 'removed',
      );
      final display = _display(chat);
      expect(display, _id.identityRemoved);
      expect(display, isNot('@alice'));
      expect(display.contains('alice'), isFalse);
    });

    test('lifecycle takes priority over null username', () {
      final chat = _chatWithParticipant(
        username: null,
        lifecycle: 'unavailable',
      );
      expect(_display(chat), _id.identityUnavailable);
    });
  });

  // ===========================================================================
  // D) Negative contracts — behavioral unit
  // ===========================================================================

  group('C1B1 — Negative contracts', () {
    test('no User-prefix fallback exists for missing names', () {
      final chat = _chatWithParticipant(username: null);
      final display = _display(chat);
      expect(display.startsWith('User '), isFalse);
      expect(display.startsWith('@User '), isFalse);
      expect(display.contains(_otherUserId), isFalse);
    });

    test('full UUID never leaks into display identity', () {
      final chat = _chatWithParticipant(username: null);
      expect(_display(chat).length, lessThan(30));
      expect(_display(chat).contains('-'), isFalse);
    });

    test('no raw "?" fallback via formatChatHandle', () {
      expect(formatChatHandle(''), isNot('?'));
    });

    test('no bare "@" via formatChatHandle', () {
      expect(formatChatHandle(''), isNot('@'));
      expect(formatChatHandle('   '), isNot('@'));
    });

    test('no double "@@" via formatChatHandle for normal input', () {
      expect(formatChatHandle('alice'), isNot('@@alice'));
      expect(formatChatHandle('@alice'), isNot('@@alice'));
    });

    test('empty string senderUsername → formatChatHandle returns ""', () {
      // MessageBubble contract: empty senderUsername → empty display.
      expect(formatChatHandle(''), '');
    });

    test('valid senderUsername → formatChatHandle returns @username', () {
      expect(formatChatHandle('alice'), '@alice');
    });

    test('resolveChatPeerDisplayName is the canonical peer accessor', () {
      final chat = _chatWithParticipant(username: 'alice');
      expect(_display(chat), '@alice');
      final missing = _chatWithParticipant(username: null);
      expect(_display(missing), _id.identityUnavailable);
    });
  });

  // ===========================================================================
  // E) avatar URL passthrough — behavioral unit (unchanged)
  // ===========================================================================

  group('C1B1 — participantAvatars passthrough', () {
    test('avatar URL accessible via participantAvatars lookup', () {
      final chat = _chatWithParticipant(
        username: 'alice',
        avatarUrl: 'https://cdn.example.com/alice.jpg',
      );
      expect(
        chat.participantAvatars[_otherUserId],
        'https://cdn.example.com/alice.jpg',
      );
    });

    test('null avatar → participantAvatars lookup returns null', () {
      final chat = _chatWithParticipant(username: 'alice', avatarUrl: null);
      expect(chat.participantAvatars[_otherUserId], isNull);
    });

    test('DTO ingress: avatar_url → participantAvatars populated', () {
      final chat = _chatFromDto(
        username: 'alice',
        avatarUrl: 'https://cdn.example.com/alice.jpg',
      );
      expect(
        chat.participantAvatars[_otherUserId],
        'https://cdn.example.com/alice.jpg',
      );
    });
  });
}
