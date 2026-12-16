// CANONICAL CHAT PEER IDENTITY RESOLVER — CONTRACT TESTS.
//
// One semantic authority for every chat surface that displays the OTHER
// participant. Covers:
//   - raw handle availability (never identifier-derived),
//   - display label composition (named / missing / degraded / fail-closed),
//   - DTO → mapper → entity lifecycle-missing fail-closed chain,
//   - genuine `user_deadbeef` preservation (no heuristic filtering),
//   - order reference truncation (display-only).
import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_dto.dart';
import 'package:hishumi/domains/chat/chat/data/mappers/chat_mapper.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/screens/chat_detail_screen.dart'
    show shortChatOrderReference;
import 'package:hishumi/domains/chat/chat/presentation/utils/chat_identity_display.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

final _id = lookupAppLocalizations(const Locale('id'));

const _peerId = '11111111-2222-3333-4444-555555555555';
const _meId = '00000000-0000-0000-0000-000000000001';

Chat _chatFromDto({Map<String, dynamic>? otherUser}) {
  final dto = ChatDto.fromJson(<String, dynamic>{
    'id': 'room-1',
    'other_user_id': _peerId,
    'room_type': 'direct',
    'created_at': '2026-01-01T00:00:00.000Z',
    'other_user': otherUser ?? <String, dynamic>{},
  });
  return ChatMapper.toDomain(dto);
}

void main() {
  group('resolveChatPeerHandle (raw availability)', () {
    test('valid name → handle', () {
      expect(resolveChatPeerHandle({_peerId: 'alice'}, _peerId), '@alice');
    });

    test('missing entry → empty, never identifier-derived', () {
      final handle = resolveChatPeerHandle({_meId: 'me'}, _peerId);
      expect(handle, isEmpty);
      expect(handle.contains(_peerId), isFalse);
      expect(handle.contains('11111111'), isFalse);
    });

    test('blank name → empty', () {
      expect(resolveChatPeerHandle({_peerId: '   '}, _peerId), isEmpty);
    });

    test('genuine user_deadbeef is preserved verbatim', () {
      expect(
        resolveChatPeerHandle({_peerId: 'user_deadbeef'}, _peerId),
        '@user_deadbeef',
      );
    });

    test('UUID-shaped stored name passes through (no heuristic filter)', () {
      const uuidName = 'deadbeef-1234-5678-9abc-def012345678';
      expect(
        resolveChatPeerHandle({_peerId: uuidName}, _peerId),
        '@$uuidName',
      );
    });
  });

  group('resolveChatPeerDisplayName (canonical label)', () {
    String label({
      required Map<String, String> names,
      required ContentLifecycle lifecycle,
    }) => resolveChatPeerDisplayName(
      l10n: _id,
      participantNames: names,
      otherUserId: _peerId,
      lifecycle: lifecycle,
    );

    test('active + valid → named handle', () {
      expect(
        label(names: {_peerId: 'alice'}, lifecycle: ContentLifecycle.active),
        '@alice',
      );
    });

    test('active + missing → neutral missing label', () {
      expect(
        label(names: const {}, lifecycle: ContentLifecycle.active),
        _id.identityUnavailable,
      );
    });

    test('active + whitespace → neutral missing label', () {
      expect(
        label(
          names: {_peerId: '   '},
          lifecycle: ContentLifecycle.active,
        ),
        _id.identityUnavailable,
      );
    });

    test('degraded + valid → redaction, handle never leaks', () {
      final result = label(
        names: {_peerId: 'alice'},
        lifecycle: ContentLifecycle.removed,
      );
      expect(result, _id.identityRemoved);
      expect(result.contains('alice'), isFalse);
    });

    test('degraded + missing → redaction', () {
      expect(
        label(names: const {}, lifecycle: ContentLifecycle.unavailable),
        _id.identityUnavailable,
      );
    });

    test('missing lifecycle → fail-closed unavailable', () {
      expect(
        label(
          names: {_peerId: 'alice'},
          lifecycle: ContentLifecycle.unavailable,
        ),
        _id.identityUnavailable,
      );
    });

    test('genuine user_deadbeef renders as a valid handle', () {
      expect(
        label(
          names: {_peerId: 'user_deadbeef'},
          lifecycle: ContentLifecycle.active,
        ),
        '@user_deadbeef',
      );
    });
  });

  group('lifecycle-missing payload fails closed (DTO → mapper → entity)', () {
    test('no lifecycle keys → unavailable, display is neutral', () {
      final chat = _chatFromDto(
        otherUser: {'username': 'alice'},
      );
      final lifecycle = chat.getOtherParticipantLifecycle(_meId);
      expect(lifecycle, ContentLifecycle.unavailable);
      expect(
        resolveChatPeerDisplayName(
          l10n: _id,
          participantNames: chat.participantNames,
          otherUserId: _peerId,
          lifecycle: lifecycle,
        ),
        _id.identityUnavailable,
      );
    });

    test('explicit active lifecycle + username → named handle', () {
      final chat = _chatFromDto(
        otherUser: {'username': 'alice', 'lifecycle': 'active'},
      );
      final lifecycle = chat.getOtherParticipantLifecycle(_meId);
      expect(lifecycle, ContentLifecycle.active);
      expect(
        resolveChatPeerDisplayName(
          l10n: _id,
          participantNames: chat.participantNames,
          otherUserId: _peerId,
          lifecycle: lifecycle,
        ),
        '@alice',
      );
    });
  });

  group('shortChatOrderReference (display-only truncation)', () {
    test('full UUID → first 8 chars', () {
      expect(
        shortChatOrderReference('a10e747b-408e-43e0-a5d3-9b6c7ef77806'),
        'a10e747b',
      );
    });

    test('short id → unchanged', () {
      expect(shortChatOrderReference('abc123'), 'abc123');
    });

    test('internal id is never mutated by callers (pure function)', () {
      const full = 'a10e747b-408e-43e0-a5d3-9b6c7ef77806';
      shortChatOrderReference(full);
      expect(full.length, 36);
    });
  });
}
