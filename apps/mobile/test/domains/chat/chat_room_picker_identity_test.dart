// CHAT ROOM PICKER — PEER IDENTITY CONTRACT TESTS.
//
// The share-destination picker renders room rows through the canonical peer
// resolver: named → handle; missing → neutral label; degraded → redaction.
// No UUID-derived fallback, no handle for redacted peers, neutral avatars
// (ProfileAvatar, never an initial letter). Selection behavior (which
// recipient object pops) is unchanged and proven here.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_notifier.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/domains/social/share/presentation/widgets/chat_room_picker_sheet.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/widgets/profile_avatar.dart';

const _meId = '00000000-0000-0000-0000-000000000001';
const _namedPeerId = '00000000-0000-0000-0000-000000000002';
const _namelessPeerId = '00000000-0000-0000-0000-000000000003';
const _degradedPeerId = '00000000-0000-0000-0000-000000000004';

Chat _room({
  required String roomId,
  required String peerId,
  String? username,
  ContentLifecycle lifecycle = ContentLifecycle.active,
}) {
  final names = <String, String>{};
  if (username != null) names[peerId] = username;
  return Chat(
    id: roomId,
    type: ChatType.private,
    participantIds: [_meId, peerId],
    participantNames: names,
    participantAvatars: const {},
    participantLifecycles: {peerId: lifecycle},
    createdAt: DateTime.utc(2026, 7, 30),
  );
}

class _FakeChatList extends ChatList {
  _FakeChatList(this._seed);

  final ChatListState _seed;

  @override
  ChatListState build() => _seed;
}

/// Pumps a host button that opens the real picker sheet and captures the
/// popped recipient.
Future<ChatRoomPickerResult?> _openAndPick(
  WidgetTester tester,
  Finder row,
) async {
  ChatRoomPickerResult? result;
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        currentUserIdProvider.overrideWith((ref) => _meId),
        chatListProvider.overrideWith(
          () => _FakeChatList(
            ChatListState(
              chats: [
                _room(roomId: 'room-a', peerId: _namedPeerId, username: 'toko_koi'),
                _room(roomId: 'room-b', peerId: _namelessPeerId),
                _room(
                  roomId: 'room-c',
                  peerId: _degradedPeerId,
                  username: 'gone_user',
                  lifecycle: ContentLifecycle.removed,
                ),
              ],
            ),
          ),
        ),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: Builder(
            builder: (context) => ElevatedButton(
              onPressed: () async {
                result = await ChatRoomPickerSheet.show(context: context);
              },
              child: const Text('open-picker'),
            ),
          ),
        ),
      ),
    ),
  );

  await tester.tap(find.text('open-picker'));
  await tester.pumpAndSettle();

  await tester.tap(row);
  await tester.pumpAndSettle();
  return result;
}

void main() {
  group('picker room rows (canonical peer identity)', () {
    testWidgets('named peer renders handle and selects its room', (
      tester,
    ) async {
      final result = await _openAndPick(tester, find.text('@toko_koi'));

      expect(result, isA<RoomChatRecipient>());
      expect((result as RoomChatRecipient).roomId, 'room-a');
    });

    testWidgets('missing name renders neutral label, never UUID', (
      tester,
    ) async {
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            currentUserIdProvider.overrideWith((ref) => _meId),
            chatListProvider.overrideWith(
              () => _FakeChatList(
                ChatListState(
                  chats: [
                    _room(roomId: 'room-b', peerId: _namelessPeerId),
                  ],
                ),
              ),
            ),
          ],
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: Scaffold(
              body: Builder(
                builder: (context) => ElevatedButton(
                  onPressed: () {
                    ChatRoomPickerSheet.show(context: context);
                  },
                  child: const Text('open-picker'),
                ),
              ),
            ),
          ),
        ),
      );
      await tester.tap(find.text('open-picker'));
      await tester.pumpAndSettle();

      expect(find.text('Pengguna tidak tersedia'), findsOneWidget);
      expect(find.textContaining('User '), findsNothing);
      expect(find.textContaining(_namelessPeerId), findsNothing);
      expect(find.textContaining('00000000'), findsNothing);
      // Neutral avatar slot, no initial-letter fallback.
      expect(find.byType(ProfileAvatar), findsOneWidget);
      expect(find.text('?'), findsNothing);
      expect(find.text('P'), findsNothing);
    });

    testWidgets('degraded peer is redacted, handle never shown', (
      tester,
    ) async {
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            currentUserIdProvider.overrideWith((ref) => _meId),
            chatListProvider.overrideWith(
              () => _FakeChatList(
                ChatListState(
                  chats: [
                    _room(
                      roomId: 'room-c',
                      peerId: _degradedPeerId,
                      username: 'gone_user',
                      lifecycle: ContentLifecycle.removed,
                    ),
                  ],
                ),
              ),
            ),
          ],
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: Scaffold(
              body: Builder(
                builder: (context) => ElevatedButton(
                  onPressed: () {
                    ChatRoomPickerSheet.show(context: context);
                  },
                  child: const Text('open-picker'),
                ),
              ),
            ),
          ),
        ),
      );
      await tester.tap(find.text('open-picker'));
      await tester.pumpAndSettle();

      expect(find.text('Pengguna dihapus'), findsOneWidget);
      expect(find.text('@gone_user'), findsNothing);
      expect(find.textContaining('gone_user'), findsNothing);
      expect(find.textContaining(_degradedPeerId), findsNothing);
    });
  });
}
