import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';

import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_notifier.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/domains/chat/chat/presentation/screens/chat_detail_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

// ============================================================================
// F4 — PAGINATION SCROLL EDGE
//
// The thread is a `reverse: true` ListView over a newest-first state:
//   - minScrollExtent = bottom = the NEWEST message
//   - maxScrollExtent = top    = the OLDEST message
//
// Loading older history must be triggered only at the TOP edge. This test drives
// the real screen and its real scroll listener — not a helper predicate.
// ============================================================================

const _chatId = '00000000-0000-0000-0000-000000000401';
const _currentUserId = '00000000-0000-0000-0000-000000000402';
const _otherUserId = '00000000-0000-0000-0000-000000000403';

class _ScrollProbeChatDetail extends ChatDetail {
  _ScrollProbeChatDetail(this.initialState);

  final ChatDetailState initialState;
  int loadMoreCalls = 0;

  @override
  ChatDetailState build(String chatId) => initialState;

  @override
  Future<bool> loadChat(String userId) async => true;

  @override
  Future<bool> loadMessages(String userId) async => true;

  @override
  Future<bool> markAsRead(String userId) async => true;

  @override
  Future<void> loadMoreMessages(String userId) async {
    loadMoreCalls++;
  }
}

List<Message> _messages(int count) {
  final base = DateTime.utc(2026, 6, 2, 10);
  return List<Message>.generate(count, (i) {
    return Message(
      id: 'm_${count - i}',
      chatId: _chatId,
      senderId: i.isEven ? _otherUserId : _currentUserId,
      senderName: i.isEven ? 'Other' : 'Me',
      content: 'message ${count - i}',
      createdAt: base.subtract(Duration(minutes: i)),
    );
  });
}

ScrollableState _reverseScrollable(WidgetTester tester) {
  final states = tester.stateList<ScrollableState>(find.byType(Scrollable));
  return states.firstWhere(
    (state) => state.axisDirection == AxisDirection.up,
    orElse: () => states.first,
  );
}

void main() {
  setUpAll(() async {
    await initializeDateFormatting();
  });

  testWidgets('loads older history only when the OLDEST edge is reached', (
    tester,
  ) async {
    final probe = _ScrollProbeChatDetail(
      ChatDetailState(messages: _messages(40), hasMoreMessages: true),
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          currentUserIdProvider.overrideWith((ref) => _currentUserId),
          chatDetailProvider(_chatId).overrideWith(() => probe),
        ],
        child: MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: const ChatDetailScreen(chatId: _chatId),
        ),
      ),
    );
    await tester.pump(const Duration(milliseconds: 300));

    final position = _reverseScrollable(tester).position;
    expect(
      position.maxScrollExtent,
      greaterThan(0),
      reason: 'the fixture must be scrollable for this contract',
    );
    expect(
      probe.loadMoreCalls,
      0,
      reason: 'initial layout sits at the newest edge and must not load',
    );

    // Moving away from the top, then returning to the BOTTOM edge, must never
    // request history.
    position.jumpTo(position.maxScrollExtent * 0.5);
    await tester.pump();
    position.jumpTo(position.minScrollExtent);
    await tester.pump();
    expect(
      probe.loadMoreCalls,
      0,
      reason: 'the bottom edge (newest) is not a load-more trigger',
    );

    // Reaching the TOP edge (oldest) triggers exactly one history request.
    position.jumpTo(position.maxScrollExtent);
    await tester.pump();
    expect(
      probe.loadMoreCalls,
      1,
      reason: 'the oldest edge loads the previous page',
    );

    // Returning to the bottom and back to the top again must not duplicate
    // the trigger from non-edge positions.
    position.jumpTo(position.minScrollExtent);
    await tester.pump();
    expect(probe.loadMoreCalls, 1);
  });
}
