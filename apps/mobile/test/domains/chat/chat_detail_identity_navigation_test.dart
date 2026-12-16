// CHAT ROOM IDENTITY NAVIGATION + USER INFO BOTTOMSHEET CLEANUP — FOCUSED
// PROOF.
//
// Covers the approved scope only:
// - AppBar identity (avatar + username) is ONE clickable surface to the
//   canonical `/user/:userId` profile route (peer id, never current user).
// - Back and Info keep independent behavior.
// - Bottomsheet shows avatar + handle, hides ALL internal identifiers, and
//   its identity row navigates to the same peer profile.
// - Missing names never render a UUID prefix; degraded lifecycles stay
//   redacted consistently between AppBar and bottomsheet.
// - Report / Block entries keep their canonical targets; Block keeps its
//   confirmation dialog.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/src/auth/app_role.dart';
import 'package:hishumi/core/src/router/route_paths.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/domains/chat/chat/presentation/screens/chat_detail_screen.dart';
import 'package:hishumi/domains/chat/chat/presentation/utils/chat_identity_display.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_notifier.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_providers.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_state.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/providers/block_state_provider.dart';
import 'package:hishumi/shared/widgets/profile_avatar.dart';

const _chatId = '00000000-0000-0000-0000-000000001111';
const _currentUserId = '00000000-0000-0000-0000-000000002222';
const _otherUserId = '00000000-0000-0000-0000-000000003333';

class _FakeAuthController extends AuthController {
  @override
  AuthState build() {
    final now = DateTime.utc(2026, 7, 30, 8);
    final user = AuthUser(
      id: _currentUserId,
      createdAt: now,
      updatedAt: now,
      email: 'me@example.com',
      username: 'me',
      isEmailVerified: true,
      accountStatus: AccountStatus.active,
      hasSellerProfile: false,
      hasMarketAuthority: false,
      sellerSubscriptionStatus: 'none',
      roles: const [UserRole.user],
      provider: AuthProvider.email,
      lifecycle: ContentLifecycle.active,
    );
    return AuthState.authenticated(user, emailVerified: true);
  }
}

class _FakeNegotiationNotifier extends NegotiationNotifier {
  @override
  NegotiationState build() => const NegotiationState();
}

class _FakeChatDetailNotifier extends ChatDetail {
  _FakeChatDetailNotifier({required this.initialState});

  final ChatDetailState initialState;

  @override
  ChatDetailState build(String chatId) => initialState;

  @override
  Future<bool> loadChat(String userId) async => true;

  @override
  Future<bool> loadMessages(String userId) async => true;

  @override
  Future<bool> markAsRead(String userId) async => true;
}

Chat _makeChat({
  Map<String, String> participantNames = const {
    _currentUserId: 'me',
    _otherUserId: 'other',
  },
  Map<String, ContentLifecycle> lifecycles = const {
    _otherUserId: ContentLifecycle.active,
  },
}) => Chat(
  id: _chatId,
  participantIds: const [_currentUserId, _otherUserId],
  participantNames: participantNames,
  participantAvatars: const {},
  participantLifecycles: lifecycles,
  roomType: ChatRoomType.direct,
  createdAt: DateTime.utc(2026, 7, 30),
  status: ChatStatus.active,
);

/// Router harness: `/chat` is the room under test, `/user/:userId` and
/// `/report` are marker pages proving navigation targets.
ProviderScope _buildScope({required Chat chat, String initialLocation = '/chat'}) {
  final router = GoRouter(
    initialLocation: initialLocation,
    routes: [
      GoRoute(
        path: '/home',
        builder: (context, state) =>
            const Scaffold(body: Text('home-marker')),
      ),
      GoRoute(
        path: '/chat',
        builder: (context, state) => const ChatDetailScreen(chatId: _chatId),
      ),
      GoRoute(
        path: '/user/:userId',
        builder: (context, state) => Scaffold(
          body: Text('profile-page:${state.pathParameters['userId']}'),
        ),
      ),
      GoRoute(
        path: RoutePaths.report,
        builder: (context, state) => Scaffold(
          body: Text(
            'report-marker:'
            '${state.uri.queryParameters['type']}:'
            '${state.uri.queryParameters['id']}',
          ),
        ),
      ),
    ],
  );

  return ProviderScope(
    overrides: [
      authControllerProvider.overrideWith(_FakeAuthController.new),
      currentUserIdProvider.overrideWith((ref) => _currentUserId),
      blockedUserIdsProvider.overrideWith((ref) => Stream.value(<String>{})),
      negotiationNotifierProvider.overrideWith(_FakeNegotiationNotifier.new),
      chatDetailProvider(_chatId).overrideWith(
        () => _FakeChatDetailNotifier(
          initialState: ChatDetailState(chat: chat, messages: const []),
        ),
      ),
    ],
    child: MaterialApp.router(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      routerConfig: router,
    ),
  );
}

Future<void> _openInfoSheet(WidgetTester tester) async {
  await tester.tap(find.byIcon(Icons.info_outline));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 500));
}

void main() {
  group('resolveChatPeerHandle (UUID-free identity resolution)', () {
    test('returns @handle for a known participant name', () {
      expect(
        resolveChatPeerHandle(const {_otherUserId: 'other'}, _otherUserId),
        '@other',
      );
    });

    test('does not double-prefix an already-handled name', () {
      expect(
        resolveChatPeerHandle(const {_otherUserId: '@other'}, _otherUserId),
        '@other',
      );
    });

    test('missing name resolves to empty (never a UUID prefix)', () {
      final resolved = resolveChatPeerHandle(
        const {_currentUserId: 'me'},
        _otherUserId,
      );
      expect(resolved, isEmpty);
      expect(resolved.contains(_otherUserId), isFalse);
    });

    test('blank name resolves to empty', () {
      expect(
        resolveChatPeerHandle(const {_otherUserId: '   '}, _otherUserId),
        isEmpty,
      );
    });

    test('never leaks the internal identifier', () {
      const names = {_currentUserId: 'me', _otherUserId: 'other'};
      final resolved = resolveChatPeerHandle(names, _otherUserId);
      expect(resolved.contains(_otherUserId), isFalse);
      expect(resolved.contains('00000000'), isFalse);
    });
  });

  group('AppBar identity navigation', () {
    testWidgets('avatar + username share ONE surface to the peer profile',
        (tester) async {
      await tester.pumpWidget(_buildScope(chat: _makeChat()));
      await tester.pumpAndSettle();

      final surface = find.byKey(const ValueKey('chatAppBarIdentity'));
      expect(surface, findsOneWidget);
      // Both identity visuals live inside the single tappable surface.
      expect(
        find.descendant(
          of: surface,
          matching: find.byType(ProfileAvatar),
        ),
        findsOneWidget,
      );
      expect(
        find.descendant(of: surface, matching: find.text('@other')),
        findsOneWidget,
      );
      // No internal identifier anywhere on the room.
      expect(find.textContaining(_otherUserId), findsNothing);
      expect(find.textContaining('ID:'), findsNothing);

      await tester.tap(surface);
      await tester.pumpAndSettle();

      expect(find.text('profile-page:$_otherUserId'), findsOneWidget);
    });

    testWidgets('navigation target is the peer, never the current user',
        (tester) async {
      await tester.pumpWidget(_buildScope(chat: _makeChat()));
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(const ValueKey('chatAppBarIdentity')));
      await tester.pumpAndSettle();

      expect(find.text('profile-page:$_currentUserId'), findsNothing);
      expect(find.text('profile-page:$_otherUserId'), findsOneWidget);
    });

    testWidgets('back pops while info still opens the sheet', (tester) async {
      await tester.pumpWidget(
        _buildScope(chat: _makeChat(), initialLocation: '/home'),
      );
      await tester.pumpAndSettle();

      final router = GoRouter.of(
        tester.element(find.text('home-marker')),
      );
      router.push('/chat');
      await tester.pumpAndSettle();

      expect(find.byType(BackButton), findsOneWidget);
      await tester.tap(find.byType(BackButton));
      await tester.pumpAndSettle();
      expect(find.text('home-marker'), findsOneWidget);

      router.push('/chat');
      await tester.pumpAndSettle();
      await _openInfoSheet(tester);
      expect(find.byKey(const ValueKey('chatInfoIdentityRow')), findsOneWidget);
    });

    testWidgets('missing name renders unavailable label, not UUID prefix',
        (tester) async {
      await tester.pumpWidget(
        _buildScope(
          chat: _makeChat(participantNames: const {_currentUserId: 'me'}),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Pengguna tidak tersedia'), findsOneWidget);
      expect(find.textContaining('User '), findsNothing);
      expect(find.textContaining(_otherUserId), findsNothing);
      expect(find.textContaining('00000000'), findsNothing);
    });

    testWidgets('degraded lifecycle stays redacted in the AppBar',
        (tester) async {
      await tester.pumpWidget(
        _buildScope(
          chat: _makeChat(
            lifecycles: const {_otherUserId: ContentLifecycle.unavailable},
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Pengguna tidak tersedia'), findsOneWidget);
      expect(
        find.descendant(
          of: find.byType(AppBar),
          matching: find.text('@other'),
        ),
        findsNothing,
      );
      expect(find.textContaining(_otherUserId), findsNothing);
    });
  });

  group('user info bottomsheet', () {
    testWidgets('shows avatar + handle, no UUID, with report/block/cancel',
        (tester) async {
      await tester.pumpWidget(_buildScope(chat: _makeChat()));
      await tester.pumpAndSettle();
      await _openInfoSheet(tester);

      final identityRow = find.byKey(const ValueKey('chatInfoIdentityRow'));
      expect(identityRow, findsOneWidget);
      expect(
        find.descendant(
          of: identityRow,
          matching: find.byType(ProfileAvatar),
        ),
        findsOneWidget,
      );
      expect(
        find.descendant(of: identityRow, matching: find.text('@other')),
        findsOneWidget,
      );

      expect(find.text('Laporkan Pengguna'), findsOneWidget);
      expect(find.text('Blokir'), findsOneWidget);
      expect(find.text('Batal'), findsOneWidget);

      expect(find.textContaining(_otherUserId), findsNothing);
      expect(find.textContaining('00000000'), findsNothing);
      expect(find.textContaining('ID:'), findsNothing);
    });

    testWidgets('identity row navigates to the peer profile', (tester) async {
      await tester.pumpWidget(_buildScope(chat: _makeChat()));
      await tester.pumpAndSettle();
      await _openInfoSheet(tester);

      await tester.tap(find.byKey(const ValueKey('chatInfoIdentityRow')));
      await tester.pumpAndSettle();

      expect(find.text('profile-page:$_otherUserId'), findsOneWidget);
      expect(find.text('profile-page:$_currentUserId'), findsNothing);
    });

    testWidgets('cancel dismisses without navigating', (tester) async {
      await tester.pumpWidget(_buildScope(chat: _makeChat()));
      await tester.pumpAndSettle();
      await _openInfoSheet(tester);

      await tester.tap(find.text('Batal'));
      await tester.pumpAndSettle();

      expect(find.text('profile-page:$_otherUserId'), findsNothing);
      expect(find.byKey(const ValueKey('chatAppBarIdentity')), findsOneWidget);
    });

    testWidgets('redaction is consistent between AppBar and sheet',
        (tester) async {
      await tester.pumpWidget(
        _buildScope(
          chat: _makeChat(
            lifecycles: const {_otherUserId: ContentLifecycle.unavailable},
          ),
        ),
      );
      await tester.pumpAndSettle();
      await _openInfoSheet(tester);

      // One label in the AppBar, one in the sheet identity row — same copy.
      expect(find.text('Pengguna tidak tersedia'), findsNWidgets(2));
      expect(find.textContaining(_otherUserId), findsNothing);
      expect(find.textContaining('00000000'), findsNothing);
    });
  });

  group('protected behavior regression', () {
    testWidgets('report keeps the canonical peer target', (tester) async {
      await tester.pumpWidget(_buildScope(chat: _makeChat()));
      await tester.pumpAndSettle();
      await _openInfoSheet(tester);

      await tester.tap(find.text('Laporkan Pengguna'));
      await tester.pumpAndSettle();

      expect(find.text('report-marker:user:$_otherUserId'), findsOneWidget);
    });

    testWidgets('block keeps its confirmation dialog', (tester) async {
      await tester.pumpWidget(_buildScope(chat: _makeChat()));
      await tester.pumpAndSettle();
      await _openInfoSheet(tester);

      await tester.tap(find.text('Blokir'));
      await tester.pumpAndSettle();

      expect(find.byType(AlertDialog), findsOneWidget);
    });
  });
}
