import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart' show AppTheme;
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/domains/chat/chat/presentation/screens/chat_list_screen.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/chat_card.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/widgets/count_badge.dart';

const _currentUserId = 'user_1';

/// Minimal notifier so the real screen renders without a chat repository.
class _FakeChatList extends ChatList {
  _FakeChatList(this._chats);

  final List<Chat> _chats;

  @override
  ChatListState build() => ChatListState(chats: _chats);

  @override
  Future<void> loadChats(String userId, {bool isRefresh = false}) async {}
}

Chat _chat({required String id, required int unread}) => Chat(
  id: id,
  participantIds: const [_currentUserId, 'user_2'],
  participantNames: const {'user_2': 'alice'},
  participantAvatars: const {'user_2': null},
  createdAt: DateTime(2026, 6, 2),
  unreadCount: unread,
);

Finder _badgeIn(Finder scope) =>
    find.descendant(of: scope, matching: find.byType(CountBadge));

Size _sizeOf(Finder badge) {
  final box = find.descendant(of: badge, matching: find.byType(DecoratedBox));
  expect(box, findsOneWidget, reason: 'the canonical badge box must render');
  final element = box.evaluate().single;
  final renderObject = element.renderObject! as RenderBox;
  expect(renderObject.hasSize, isTrue);
  return renderObject.size;
}

Future<void> _pumpCard(WidgetTester tester, Chat chat) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [currentUserIdProvider.overrideWithValue(_currentUserId)],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        theme: AppTheme.lightTheme,
        home: Scaffold(
          body: ListView(
            children: [ChatCard(chat: chat, onTap: () {})],
          ),
        ),
      ),
    ),
  );
  await tester.pump();
}

Future<void> _pumpScreen(WidgetTester tester, List<Chat> chats) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        currentUserIdProvider.overrideWithValue(_currentUserId),
        chatListProvider.overrideWith(() => _FakeChatList(chats)),
        // The badge authority is the server projection; this test double
        // reports the same totals the backend would compute.
        chatUnreadSummaryProvider.overrideWith(
          (ref) async => ChatUnreadSummary(
            totalUnread: chats.fold<int>(
              0,
              (sum, chat) => sum + chat.roomUnreadCount,
            ),
            unreadRoomCount: chats
                .where((chat) => chat.roomUnreadCount > 0)
                .length,
          ),
        ),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        theme: AppTheme.lightTheme,
        home: const ChatListScreen(),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  group('mobile unread surface alignment', () {
    // CANONICAL UNREAD AUTHORITY: the backend badge projection
    // (`GET /chat/unread-summary`). The client NEVER folds a page of rooms, so
    // a user with more rooms than one page still sees the correct badge.
    test('totalUnreadCountProvider is the server badge projection', () async {
      final container = ProviderContainer(
        overrides: [
          currentUserIdProvider.overrideWith((ref) => 'user_1'),
          chatUnreadSummaryProvider.overrideWith(
            (ref) async =>
                const ChatUnreadSummary(totalUnread: 8, unreadRoomCount: 2),
          ),
        ],
      );
      addTearDown(container.dispose);

      container.listen(chatUnreadSummaryProvider, (_, _) {});
      await pumpEventQueue();

      expect(container.read(totalUnreadCountProvider), 8);
    });
  });

  group('ChatCard row badge — canonical renderer', () {
    testWidgets('single digit renders a circle with the row colour', (
      tester,
    ) async {
      await _pumpCard(tester, _chat(id: 'row-single', unread: 5));

      final badge = _badgeIn(find.byType(ChatCard));
      expect(badge, findsOneWidget);
      final size = _sizeOf(badge);
      expect(size.height, closeTo(CountBadge.extent, 0.001));
      expect(size.width, closeTo(size.height, 0.001));
      expect(
        tester.widget<CountBadge>(badge).backgroundColor,
        AppTheme.lightTheme.colorScheme.primary,
      );
      expect(find.text('5'), findsOneWidget);
    });

    testWidgets('multi digit renders a pill, not a circle', (tester) async {
      await _pumpCard(tester, _chat(id: 'row-multi', unread: 12));

      final badge = _badgeIn(find.byType(ChatCard));
      expect(badge, findsOneWidget);
      final size = _sizeOf(badge);
      expect(size.height, closeTo(CountBadge.extent, 0.001));
      expect(size.width, greaterThan(size.height));
      expect(
        tester.widget<CountBadge>(badge).backgroundColor,
        AppTheme.lightTheme.colorScheme.primary,
      );
      expect(find.text('12'), findsOneWidget);
    });
  });

  group('ChatList AppBar total badge — canonical renderer', () {
    testWidgets('single digit is a square circle', (tester) async {
      await _pumpScreen(tester, [_chat(id: 'room-single', unread: 5)]);

      final badge = _badgeIn(find.byType(AppBar));
      expect(badge, findsOneWidget);
      final size = _sizeOf(badge);
      expect(size.height, closeTo(CountBadge.extent, 0.001));
      expect(size.width, closeTo(size.height, 0.001));
      expect(
        tester.widget<CountBadge>(badge).backgroundColor,
        AppTheme.lightTheme.colorScheme.error,
      );
    });

    testWidgets('multi digit is a pill at the same height', (tester) async {
      await _pumpScreen(tester, [
        _chat(id: 'room-a', unread: 5),
        _chat(id: 'room-b', unread: 7),
      ]);

      final badge = _badgeIn(find.byType(AppBar));
      expect(badge, findsOneWidget);
      final size = _sizeOf(badge);
      expect(size.height, closeTo(CountBadge.extent, 0.001));
      expect(size.width, greaterThan(size.height));
      expect(
        tester.widget<CountBadge>(badge).backgroundColor,
        AppTheme.lightTheme.colorScheme.error,
      );
      expect(
        find.descendant(of: find.byType(AppBar), matching: find.text('12')),
        findsOneWidget,
      );
    });
  });
}
