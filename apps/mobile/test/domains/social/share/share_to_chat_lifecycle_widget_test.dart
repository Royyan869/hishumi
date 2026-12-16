import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/domains/social/share/domain/domain.dart';
import 'package:hishumi/domains/social/share/presentation/providers/share_notifier.dart';
import 'package:hishumi/domains/social/share/presentation/providers/share_state.dart';
import 'package:hishumi/domains/social/share/presentation/widgets/share_bottom_sheet.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/features/search/search/data/remote/search_api_service.dart';
import 'package:hishumi/features/search/search/presentation/providers/providers.dart'
    show searchApiServiceProvider;
import 'package:hishumi/shared/providers/auth_status_providers.dart'
    show currentUserIdProvider;

/// Share to Chat lifecycle widget regression test.
///
/// The bug this pins: `_handleSendToChat` popped the share sheet and then
/// awaited `ChatRoomPickerSheet.show` using the SHEET's BuildContext/WidgetRef.
/// After the room pick returned, the sheet element was already unmounted, the
/// `context.mounted` guard silently aborted, and NO send, loading dialog, or
/// snackbar ever ran. These tests drive the REAL widget flow (sheet → picker →
/// send → feedback) so a stale-context regression fails them.

const _userId = 'user-1';
const _otherUserId = 'user-2';
const _roomId = 'room-1';

// A search-selected recipient that has NO room with the sender — its share
// must travel the atomic direct-message path.
const _directUserId = 'user-9';
const _directUsername = 'budiman';

const _target = ShareTarget(
  id: 'content-1',
  type: ExternalShareType.post,
  title: 'Koi showa',
  description: 'Deskripsi',
  // Chat shares are public-only too; these lifecycle tests exercise a
  // public original so the canonical gate lets the flow proceed.
  originalVisibility: 'public',
);

// ============================================================================
// Fakes
// ============================================================================

class _AuthenticatedAuthController extends AuthController {
  @override
  AuthState build() => AuthStateAuthenticated(
    AuthUser(
      id: _userId,
      createdAt: DateTime.utc(2026, 1, 1),
      updatedAt: DateTime.utc(2026, 1, 1),
      email: 'user@example.com',
      username: 'alice',
      isEmailVerified: true,
      accountStatus: AccountStatus.active,
      roles: const [],
      provider: AuthProvider.email,
    ),
    emailVerified: true,
  );
}

class _FakeChatList extends ChatList {
  _FakeChatList(this._initial);

  final ChatListState _initial;

  @override
  ChatListState build() => _initial;

  @override
  Future<void> loadChats(String userId, {bool isRefresh = false}) async {}
}

ChatListState _oneRoomState() => ChatListState(
  chats: [
    Chat(
      id: _roomId,
      participantIds: const [_userId, _otherUserId],
      participantNames: const {_userId: 'Alice', _otherUserId: 'Budi'},
      participantAvatars: const {},
      createdAt: DateTime.utc(2026, 1, 1),
    ),
  ],
);

/// Recording/canned [SearchApiService] backing `newChatUserSearchProvider`
/// in the picker — any non-empty query returns one user without a room.
class _FakeSearchApiClient extends Fake implements ApiClient {}

class _CannedSearchApiService extends SearchApiService {
  _CannedSearchApiService() : super(_FakeSearchApiClient());

  @override
  Future<UserSearchResponseDto> searchUsers({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async {
    return UserSearchResponseDto(
      query: query,
      users: const [
        UserSearchResultDto(id: _directUserId, username: _directUsername),
      ],
      total: 1,
      limit: limit,
      offset: offset,
    );
  }
}

class _RecordingShareNotifier extends ShareNotifier {
  final List<String> sentRoomIds = [];
  final List<String> sentUserIds = [];

  /// When set, `sendToChat` parks on this completer — the loading dialog is
  /// observable while the "request" is in flight.
  Completer<bool>? gate;

  /// Failure result: returns false and publishes the canonical ShareError.
  bool failNext = false;

  /// Failure result for the direct (atomic) send path.
  bool failNextDirect = false;

  @override
  Future<bool> sendToChat({
    required ShareTarget target,
    required String roomId,
    required String senderId,
    required String senderName,
    String? message,
  }) async {
    sentRoomIds.add(roomId);
    state = const ShareLoading();

    final g = gate;
    if (g != null) {
      final ok = await g.future;
      if (!ok) {
        state = const ShareError('Server menolak');
        return false;
      }
    }

    if (failNext) {
      failNext = false;
      state = const ShareError('Server menolak');
      return false;
    }

    state = ShareSuccess(
      result: ShareResult.success(ShareDestinationType.sendToChat),
    );
    return true;
  }

  @override
  Future<bool> sendToChatDirect({
    required ShareTarget target,
    required String userId,
    required String senderId,
    required String senderName,
    String? message,
  }) async {
    sentUserIds.add(userId);
    state = const ShareLoading();

    if (failNextDirect) {
      failNextDirect = false;
      state = const ShareError('Server menolak direct');
      return false;
    }

    state = ShareSuccess(
      result: ShareResult.success(ShareDestinationType.sendToChat),
    );
    return true;
  }
}

// ============================================================================
// Harness
// ============================================================================

Future<_RecordingShareNotifier> _openSheet(WidgetTester tester) async {
  final notifier = _RecordingShareNotifier();

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(_AuthenticatedAuthController.new),
        currentUserIdProvider.overrideWithValue(_userId),
        chatListProvider.overrideWith(() => _FakeChatList(_oneRoomState())),
        shareNotifierProvider.overrideWith(() => notifier),
        // Picker search source: canned /search/users results, no network.
        searchApiServiceProvider.overrideWith(
          (ref) => _CannedSearchApiService(),
        ),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: Builder(
            builder: (context) => Center(
              child: ElevatedButton(
                onPressed: () =>
                    ShareBottomSheet.show(context: context, target: _target),
                child: const Text('open-share'),
              ),
            ),
          ),
        ),
      ),
    ),
  );

  await tester.tap(find.text('open-share'));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 350));
  expect(find.text('Bagikan ke Feed'), findsWidgets);
  await tester.tap(find.text('Chat'));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 350));
  expect(find.text('Kirim ke Chat'), findsOneWidget);

  return notifier;
}

Future<void> _openPicker(WidgetTester tester) async {
  await tester.tap(find.text('Kirim ke Chat'));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 350));
  // Picker header — the share sheet is fully popped by now.
  expect(find.text('Kirim ke Chat'), findsOneWidget);
  expect(find.text('Budi'), findsOneWidget);
}

// ============================================================================
// Tests
// ============================================================================

void main() {
  testWidgets('selecting a room sends once and shows the success snackbar '
      'even though the share sheet is gone', (tester) async {
    final notifier = await _openSheet(tester);
    await _openPicker(tester);

    final gate = Completer<bool>();
    notifier.gate = gate;

    await tester.tap(find.text('Budi'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 350));

    // The send must have been issued for the picked room — the pre-fix
    // code silently aborted here on the dead sheet context.
    expect(notifier.sentRoomIds, [_roomId]);
    // Loading feedback is visible while the send is in flight.
    expect(find.byType(CircularProgressIndicator), findsOneWidget);

    gate.complete(true);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));
    await tester.pump(const Duration(milliseconds: 300));

    expect(find.text('Berhasil dikirim ke chat'), findsOneWidget);
    expect(find.text('Gagal mengirim ke chat'), findsNothing);
    // No double send from the lifecycle re-entry.
    expect(notifier.sentRoomIds, [_roomId]);
  });

  testWidgets(
    'cancelling the room picker sends nothing and shows no feedback',
    (tester) async {
      final notifier = await _openSheet(tester);
      await _openPicker(tester);

      await tester.tap(find.byIcon(Icons.close));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 350));

      expect(notifier.sentRoomIds, isEmpty);
      expect(find.byType(CircularProgressIndicator), findsNothing);
      expect(find.text('Berhasil dikirim ke chat'), findsNothing);
      expect(find.text('Gagal mengirim ke chat'), findsNothing);
      expect(find.text('Server menolak'), findsNothing);
    },
  );

  testWidgets(
    'a failed send surfaces the error snackbar, never a false success',
    (tester) async {
      final notifier = await _openSheet(tester);
      await _openPicker(tester);

      notifier.failNext = true;

      await tester.tap(find.text('Budi'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 350));
      expect(notifier.sentRoomIds, [_roomId]);

      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.text('Server menolak'), findsOneWidget);
      expect(find.text('Berhasil dikirim ke chat'), findsNothing);
      expect(notifier.sentRoomIds, [_roomId]);
    },
  );

  testWidgets(
    'selecting a search result sends via sendToChatDirect once with the '
    'picked user id and never the room path',
    (tester) async {
      final notifier = await _openSheet(tester);
      await _openPicker(tester);

      // Type a query in the picker search field; the canned search source
      // returns one user without a room with the sender.
      await tester.enterText(find.byType(TextField), 'budiman');
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 350));
      // Canonical identity label: the @username handle.
      expect(find.text('@budiman'), findsOneWidget);
      // The room list is replaced by search results while a query is active.
      expect(find.text('Budi'), findsNothing);

      await tester.tap(find.text('@budiman'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 350));

      // The selected user travels the atomic direct path exactly once…
      expect(notifier.sentUserIds, [_directUserId]);
      // …and the existing-room send never fires on this route.
      expect(
        notifier.sentRoomIds,
        isEmpty,
        reason: 'a search selection must not use the room-scoped send',
      );
      expect(find.text('Berhasil dikirim ke chat'), findsOneWidget);
      expect(find.text('Gagal mengirim ke chat'), findsNothing);
    },
  );

  testWidgets(
    'cancelling the picker during search sends nothing and shows no feedback',
    (tester) async {
      final notifier = await _openSheet(tester);
      await _openPicker(tester);

      await tester.enterText(find.byType(TextField), 'budiman');
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 350));
      expect(find.text('@budiman'), findsOneWidget);

      await tester.tap(find.byIcon(Icons.close));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 350));

      expect(notifier.sentUserIds, isEmpty);
      expect(notifier.sentRoomIds, isEmpty);
      expect(find.byType(CircularProgressIndicator), findsNothing);
      expect(find.text('Berhasil dikirim ke chat'), findsNothing);
      expect(find.text('Gagal mengirim ke chat'), findsNothing);
      expect(find.text('Server menolak direct'), findsNothing);
    },
  );

  testWidgets(
    'a failed direct send surfaces the error snackbar, never a false success',
    (tester) async {
      final notifier = await _openSheet(tester);
      await _openPicker(tester);

      notifier.failNextDirect = true;

      await tester.enterText(find.byType(TextField), 'budiman');
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 350));

      await tester.tap(find.text('@budiman'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 350));
      await tester.pump(const Duration(milliseconds: 300));

      expect(notifier.sentUserIds, [_directUserId]);
      expect(notifier.sentRoomIds, isEmpty);
      expect(find.text('Server menolak direct'), findsOneWidget);
      expect(find.text('Berhasil dikirim ke chat'), findsNothing);
    },
  );
}
