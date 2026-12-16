// CHAT BADGE — INITIAL LOAD & RESUME CONVERGENCE.
//
// CANONICAL AUTHORITY: the app-bar chat badge is the server projection
// GET /chat/unread-summary, read by `chatUnreadSummaryProvider` (keep-alive per
// authenticated session) and rendered through `totalUnreadCountProvider`.
//
// The app-lifecycle owner (SessionLifecycleObserver) does NOT initialize chat
// state and does NOT keep the Chat List mounted for the badge. A real
// background→foreground transition delegates to the ONE RealtimeCoordinator,
// whose resume recovery invalidates the same server projection.
//
// NEGATIVE CONTRACT: the badge never boots the Chat List (no getUserChats at
// session boot) and never folds a room page.

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';

const _userId = 'user-1';

class _RecordingAuthController extends AuthController {
  @override
  AuthState build() => AuthState.authenticated(
    AuthUser(
      id: _userId,
      email: 'test@example.com',
      username: 'testuser',
      isEmailVerified: true,
      createdAt: DateTime.utc(2026, 1, 1),
      updatedAt: DateTime.utc(2026, 1, 1),
      roles: const [UserRole.user],
      provider: AuthProvider.email,
    ),
    emailVerified: true,
  );

  @override
  Future<void> forceRefreshAuthState() async {}
}

class _RecordingWebSocketService extends WebSocketService {
  _RecordingWebSocketService() : super(baseUrl: 'ws://example.invalid');

  int reconnectCalls = 0;

  @override
  bool get isConnected => true;

  @override
  void reconnectNow() => reconnectCalls++;
}

/// Scripted canonical chat backend: serves the server badge projection and
/// records every read. The room list is deliberately tracked separately so the
/// negative contract can prove the badge never boots it.
class _ScriptedChatRepo implements ChatRepository {
  int totalUnread = 0;

  /// When set, the backend reports this projection instead of [totalUnread]
  /// (proves the badge is server-wide, not limited to a loaded page).
  ChatUnreadSummary? serverSummary;

  int summaryCalls = 0;
  int getUserChatsCalls = 0;

  @override
  Future<Result<List<Chat>>> getUserChats({
    required String userId,
    int page = 1,
    int limit = 20,
  }) async {
    getUserChatsCalls++;
    return Result.success(const <Chat>[]);
  }

  @override
  Future<Result<ChatUnreadSummary>> getUnreadSummary() async {
    summaryCalls++;
    final override = serverSummary;
    if (override != null) return Result.success(override);
    return Result.success(
      ChatUnreadSummary(
        totalUnread: totalUnread,
        unreadRoomCount: totalUnread > 0 ? 1 : 0,
      ),
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

Future<(SessionLifecycleObserverState, ProviderContainer, _ScriptedChatRepo)>
_pumpHarness(
  WidgetTester tester, {
  required int serverUnread,
  ChatUnreadSummary? serverSummary,
}) async {
  final repo = _ScriptedChatRepo()
    ..totalUnread = serverUnread
    ..serverSummary = serverSummary;
  final socket = _RecordingWebSocketService();

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(() => _RecordingAuthController()),
        webSocketServiceProvider.overrideWithValue(socket),
        chatRepositoryProvider.overrideWithValue(repo),
      ],
      child: const MaterialApp(
        home: SessionLifecycleObserver(child: Scaffold(body: Text('body'))),
      ),
    ),
  );
  await tester.pumpAndSettle();

  final container = ProviderScope.containerOf(
    tester.element(find.byType(SessionLifecycleObserver)),
  );
  // The production app root instantiates the ONE realtime coordinator.
  container.read(realtimeCoordinatorProvider);
  // The production app bar watches this projection; keep the badge read active
  // exactly as the Home surface does.
  container.listen(totalUnreadCountProvider, (_, _) {});
  await tester.pumpAndSettle();
  final state = tester.state<SessionLifecycleObserverState>(
    find.byType(SessionLifecycleObserver),
  );
  return (state, container, repo);
}

void main() {
  testWidgets(
    'Case 1: authenticated Home has the unread count without opening Chat List',
    (tester) async {
      final (_, container, repo) = await _pumpHarness(tester, serverUnread: 3);

      expect(
        container.read(totalUnreadCountProvider),
        3,
        reason:
            'Home Chat badge must show the server unread projection without '
            'the Chat List ever opening',
      );
      expect(
        repo.getUserChatsCalls,
        0,
        reason:
            'the badge is a server projection; it must never boot the room '
            'list (that is the Chat List screen\'s own load)',
      );
    },
  );

  testWidgets('Case 2: zero unread keeps the badge hidden at zero', (
    tester,
  ) async {
    final (_, container, _) = await _pumpHarness(tester, serverUnread: 0);

    expect(container.read(totalUnreadCountProvider), 0);
  });

  testWidgets(
    'Case 3: resume reconciles a new unread that arrived while backgrounded',
    (tester) async {
      final (observer, container, repo) = await _pumpHarness(
        tester,
        serverUnread: 0,
      );
      expect(container.read(totalUnreadCountProvider), 0);
      final readsBefore = repo.summaryCalls;

      // While backgrounded a new message arrives on the server.
      repo.totalUnread = 1;

      // Drive a REAL background→foreground cycle through the production seam.
      observer.handleLifecycle(AppLifecycleState.paused);
      observer.handleLifecycle(AppLifecycleState.resumed);
      await tester.pumpAndSettle();

      expect(
        repo.summaryCalls,
        readsBefore + 1,
        reason:
            'resume must re-read the canonical badge projection exactly once',
      );
      expect(
        container.read(totalUnreadCountProvider),
        1,
        reason:
            'the badge must show the unread that arrived while backgrounded',
      );
    },
  );

  testWidgets('Case 4: resume reconciles a read-state change made elsewhere', (
    tester,
  ) async {
    final (observer, container, repo) = await _pumpHarness(
      tester,
      serverUnread: 1,
    );
    expect(container.read(totalUnreadCountProvider), 1);

    // While backgrounded the message is read on another device.
    repo.totalUnread = 0;

    observer.handleLifecycle(AppLifecycleState.paused);
    observer.handleLifecycle(AppLifecycleState.resumed);
    await tester.pumpAndSettle();

    expect(
      container.read(totalUnreadCountProvider),
      0,
      reason:
          'the badge must drop when the canonical read state changed elsewhere',
    );
  });

  testWidgets('Case 5: the badge is the server summary projection', (
    tester,
  ) async {
    final (_, container, _) = await _pumpHarness(
      tester,
      serverUnread: 2,
      serverSummary: const ChatUnreadSummary(
        totalUnread: 57,
        unreadRoomCount: 25,
      ),
    );

    expect(
      container.read(totalUnreadCountProvider),
      57,
      reason:
          'the badge must equal the backend projection, never a client fold',
    );
  });

  testWidgets('Case 6: resume still reconnects the realtime socket', (
    tester,
  ) async {
    final repo = _ScriptedChatRepo()..totalUnread = 0;
    final socket = _RecordingWebSocketService();

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authControllerProvider.overrideWith(() => _RecordingAuthController()),
          webSocketServiceProvider.overrideWithValue(socket),
          chatRepositoryProvider.overrideWithValue(repo),
        ],
        child: const MaterialApp(
          home: SessionLifecycleObserver(child: Scaffold(body: Text('body'))),
        ),
      ),
    );
    await tester.pumpAndSettle();

    final container = ProviderScope.containerOf(
      tester.element(find.byType(SessionLifecycleObserver)),
    );
    container.read(realtimeCoordinatorProvider);
    await tester.pumpAndSettle();
    final beforeResume = socket.reconnectCalls;

    final observer = tester.state<SessionLifecycleObserverState>(
      find.byType(SessionLifecycleObserver),
    );
    observer.handleLifecycle(AppLifecycleState.paused);
    observer.handleLifecycle(AppLifecycleState.resumed);
    await tester.pumpAndSettle();

    expect(
      socket.reconnectCalls,
      beforeResume + 1,
      reason: 'resume must issue exactly one transport reconnect',
    );
  });

  testWidgets('a focus blip does NOT re-fetch the badge', (tester) async {
    final (observer, _, repo) = await _pumpHarness(tester, serverUnread: 0);
    final readsAfterBoot = repo.summaryCalls;

    observer.handleLifecycle(AppLifecycleState.inactive);
    observer.handleLifecycle(AppLifecycleState.resumed);
    await tester.pumpAndSettle();

    expect(
      repo.summaryCalls,
      readsAfterBoot,
      reason: 'a window focus blip is not a resume and must not re-fetch',
    );
  });
}
