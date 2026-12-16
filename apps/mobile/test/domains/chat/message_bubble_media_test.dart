// CHAT MEDIA BUBBLE CONTRACT.
//
// A message whose `type` is image/video must render its media tile. The old
// `if (type == text) if (hasText) ... else if (type == image|video)` chain bound
// every media/file/system branch to the inner `hasText`, so a media message
// rendered only its footer. These proofs would pass on the broken tree only if
// the tile were reachable, which it was not.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/message_bubble.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:intl/date_symbol_data_local.dart';

void main() {
  setUpAll(() => initializeDateFormatting());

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

  Message mediaMessage({
    required String id,
    required MessageType type,
    required String url,
  }) {
    return Message(
      id: id,
      chatId: 'c1',
      senderId: 'user-1',
      senderName: 'Alice',
      content: '',
      type: type,
      mediaUrls: [url],
      hasMedia: true,
      createdAt: DateTime(2026, 1, 1, 12),
    );
  }

  testWidgets('image message renders its media tile', (tester) async {
    await tester.pumpWidget(
      buildBubble(
        mediaMessage(
          id: 'm-image',
          type: MessageType.image,
          url: 'https://cdn.example.test/images/chat.jpg',
        ),
      ),
    );
    await tester.pump();

    expect(
      find.byType(AppImage),
      findsOneWidget,
      reason: 'an image media message must reach _buildMediaMessage',
    );
  });

  testWidgets('video message renders a play tile, never the mp4 as an image', (
    tester,
  ) async {
    await tester.pumpWidget(
      buildBubble(
        mediaMessage(
          id: 'm-video',
          type: MessageType.video,
          url: 'https://cdn.example.test/videos/chat.mp4',
        ),
      ),
    );
    await tester.pump();

    expect(
      find.byIcon(Icons.play_circle_outline),
      findsOneWidget,
      reason: 'a video media message must render its play tile',
    );
    expect(
      find.byType(AppImage),
      findsNothing,
      reason: 'the mp4 must never be handed to the image renderer',
    );
  });

  testWidgets(
    'video with a verified poster renders the poster behind the play tile',
    (tester) async {
      await tester.pumpWidget(
        buildBubble(
          Message(
            id: 'm-video-poster',
            chatId: 'c1',
            senderId: 'user-1',
            senderName: 'Alice',
            content: '',
            type: MessageType.video,
            mediaUrls: const ['https://cdn.example.test/videos/chat.mp4'],
            media: const [
              ChatMediaItem(
                url: 'https://cdn.example.test/videos/chat.mp4',
                type: 'video',
                thumbnailUrl: 'https://cdn.example.test/videos/chat_poster.jpg',
              ),
            ],
            hasMedia: true,
            createdAt: DateTime(2026, 1, 1, 12),
          ),
        ),
      );
      await tester.pump();

      expect(
        find.byType(AppImage),
        findsOneWidget,
        reason: 'the verified poster is the display URL',
      );
      expect(
        find.byIcon(Icons.play_circle_outline),
        findsOneWidget,
        reason: 'the video affordance stays on top of the poster',
      );
    },
  );
}
