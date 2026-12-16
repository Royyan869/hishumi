import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/message_bubble.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:intl/date_symbol_data_local.dart';

/// MESSAGE BUBBLE ADAPTIVE PADDING CONTRACT.
///
/// The bubble padding adapts to the dominant content type:
/// - Card/attachment content (product cards, negotiation proposals, shipping
///   quotes, resource projections) already carries its own internal padding
///   and visual border. The bubble tightens to h8/v8 to avoid double-inset.
/// - Plain text, media, and file content keep the generous h16/v12 reading
///   padding.
void main() {
  setUpAll(() => initializeDateFormatting());

  group('MessageBubble adaptive padding', () {
    Widget buildBubble(Message message) {
      return ProviderScope(
        child: MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(
            body: SingleChildScrollView(
              child: MessageBubble(
                message: message,
                isFromUser: false,
                currentUserId: 'other-user',
              ),
            ),
          ),
        ),
      );
    }

    Message plainTextMessage() {
      return Message(
        id: 'm1',
        chatId: 'c1',
        senderId: 'user-1',
        senderName: 'Alice',
        content: 'Hello world',
        createdAt: DateTime(2026, 1, 1, 12),
      );
    }

    Message cardMessage() {
      return Message(
        id: 'm2',
        chatId: 'c1',
        senderId: 'user-1',
        senderName: 'Alice',
        content: 'Check this out',
        createdAt: DateTime(2026, 1, 1, 12),
        resourceProjection: const TombstoneResourceProjection(
          state: ResourceProjectionState.tombstone,
          resourceType: ResourceProjectionType.profile,
          viewerCapabilities: ResourceViewerCapabilities.tombstone(),
          resourceId: 'user-1',
        ),
      );
    }

    Container findBubbleContainer(WidgetTester tester) {
      final containers = tester.widgetList<Container>(find.byType(Container));
      return containers.firstWhere(
        (c) =>
            c.decoration is BoxDecoration &&
            (c.decoration as BoxDecoration).borderRadius ==
                BorderRadius.circular(AppShape.r20),
      );
    }

    testWidgets('plain text message uses h16/v12 reading padding', (
      tester,
    ) async {
      await tester.pumpWidget(buildBubble(plainTextMessage()));
      await tester.pumpAndSettle();

      final bubble = findBubbleContainer(tester);
      expect(
        bubble.padding,
        const EdgeInsets.symmetric(
          horizontal: AppMetrics.p16,
          vertical: AppMetrics.p12,
        ),
        reason: 'Plain text keeps the generous reading padding',
      );
    });

    testWidgets('card/attachment message uses tightened h8/v8 padding', (
      tester,
    ) async {
      await tester.pumpWidget(buildBubble(cardMessage()));
      await tester.pumpAndSettle();

      final bubble = findBubbleContainer(tester);
      expect(
        bubble.padding,
        const EdgeInsets.symmetric(
          horizontal: AppMetrics.p8,
          vertical: AppMetrics.p8,
        ),
        reason:
            'Card content tightens bubble padding to avoid double-inset gap',
      );
    });
  });
}
