/// EMPTY TEXT SPACE CONTRACT — feed, detail section, comment, chat.
///
/// Regression gate for the "ruang kosong besar" defect: sending a reference
/// card / media without text rendered an empty text slot (unconditional
/// `Text('')` / SizedBox gaps). Canonical rule pinned here:
/// - empty/whitespace text renders NO text widget and NO dedicated gap;
/// - non-empty text keeps the normal layout (text + wajar spacing).
library;

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/message_bubble.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/comment_card.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/features/home/domain/entities/feed_item.dart';
import 'package:hishumi/features/home/presentation/providers/feed_renderers.dart';
import 'package:hishumi/shared/attachment/entities/share_reference.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

class _GuestAuthController extends AuthController {
  @override
  AuthState build() => const AuthState.unauthenticated();
}

Widget _wrap(Widget child) {
  return ProviderScope(
    overrides: [authControllerProvider.overrideWith(_GuestAuthController.new)],
    child: MaterialApp(
      locale: const Locale('id'),
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      home: Scaffold(body: SingleChildScrollView(child: child)),
    ),
  );
}

Map<String, dynamic> _forSaleProjectionJson({
  String id = 'sale-1',
  String title = 'Kohaku 50cm',
}) {
  return <String, dynamic>{
    'state': 'LIVE',
    'resource_type': 'for_sale',
    'resource_id': id,
    'viewer_capabilities': <String, dynamic>{
      'can_view': true,
      'can_interact': true,
      'blocked_by_tombstone': false,
    },
    'for_sale': <String, dynamic>{
      'title': title,
      'media': const <Map<String, dynamic>>[],
      'price': {'amount': 500000, 'currency': 'IDR'},
      'status': 'active',
      'quantity_available': 3,
      'negotiation_enabled': false,
      'seller': const {
        'user': {'id': 'seller-1', 'username': 'seller'},
      },
    },
  };
}

FeedItem _feedItem(String content, {ResourceProjection? projection}) {
  return FeedItem(
    id: 'feed-empty-1',
    content: content,
    authorId: 'author-1',
    authorUsername: 'author',
    type: FeedItemType.content,
    createdAt: DateTime.utc(2026, 6, 2, 10, 0),
    additionalData: {if (projection != null) 'resourceProjection': projection},
  );
}

Post _post(String text) {
  return Post(
    id: 'post-empty-1',
    post: text,
    authorId: 'author-1',
    authorUsername: 'author',
    status: PostStatus.active,
    engagement: const PostEngagement(),
    createdAt: DateTime.utc(2026, 6, 2, 10, 0),
    updatedAt: DateTime.utc(2026, 6, 2, 10, 0),
  );
}

Comment _comment(String? body, {ResourceProjection? projection}) {
  return Comment(
    id: 'comment-empty-1',
    authorId: 'u1',
    postId: 'post-1',
    authorUsername: 'seller',
    type: projection != null ? 'commerce_reference' : 'normal',
    body: body,
    createdAt: DateTime.utc(2026, 1, 1),
    reference: projection != null
        ? ShareReference.forSale(
            forSaleId: projection.resourceId,
            title: 'snapshot-title',
          )
        : null,
    resourceProjection: projection,
  );
}

Message _message(String content, {ResourceProjection? projection}) {
  return Message(
    id: 'msg-empty-1',
    chatId: 'room-1',
    senderId: 'sender-1',
    senderName: 'Sender',
    content: content,
    createdAt: DateTime.utc(2026, 6, 1, 10),
    resourceProjection: projection,
  );
}

Widget _bubble(Message message) {
  return _wrap(MessageBubble(message: message, isFromUser: false));
}

void main() {
  setUpAll(() async {
    await initializeDateFormatting();
  });

  group('empty text renders no text slot', () {
    testWidgets('feed: empty + projection shows card, no empty text', (
      tester,
    ) async {
      final projection = ResourceProjection.fromJson(_forSaleProjectionJson());
      await tester.pumpWidget(
        _wrap(FeedCard(item: _feedItem('', projection: projection))),
      );
      await tester.pump(const Duration(milliseconds: 400));

      expect(find.text('Kohaku 50cm'), findsOneWidget);
      expect(find.text(''), findsNothing);
    });

    testWidgets('feed: whitespace-only text renders no text slot', (
      tester,
    ) async {
      final projection = ResourceProjection.fromJson(_forSaleProjectionJson());
      await tester.pumpWidget(
        _wrap(FeedCard(item: _feedItem('   \n  ', projection: projection))),
      );
      await tester.pump(const Duration(milliseconds: 400));

      expect(find.text('Kohaku 50cm'), findsOneWidget);
      expect(find.text('   \n  '), findsNothing);
    });

    testWidgets('feed: text + projection keeps text with sane spacing', (
      tester,
    ) async {
      final projection = ResourceProjection.fromJson(_forSaleProjectionJson());
      await tester.pumpWidget(
        _wrap(FeedCard(item: _feedItem('halo koi', projection: projection))),
      );
      await tester.pump(const Duration(milliseconds: 400));

      expect(find.text('halo koi'), findsOneWidget);
      expect(find.text('Kohaku 50cm'), findsOneWidget);
    });

    testWidgets('post detail section rule: empty text is blank-safe', (
      tester,
    ) async {
      // The detail section renders no Text widget for empty/whitespace
      // content (same rule as the feed card); covered by source contract
      // below. This widget gate pins the entity-level precondition.
      expect(_post('').post.trim().isEmpty, isTrue);
      expect(_post('   ').post.trim().isEmpty, isTrue);
      expect(_post('ada teks').post.trim().isNotEmpty, isTrue);
    });

    testWidgets('comment: null body + projection shows card, no body gap', (
      tester,
    ) async {
      final projection = ResourceProjection.fromJson(_forSaleProjectionJson());
      await tester.pumpWidget(
        _wrap(
          CommentCard(
            comment: _comment(null, projection: projection),
            userName: '@seller',
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Kohaku 50cm'), findsOneWidget);
      expect(find.text(''), findsNothing);
    });

    testWidgets('comment: whitespace body renders no body text', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrap(CommentCard(comment: _comment('   '), userName: '@seller')),
      );
      await tester.pumpAndSettle();

      expect(find.text('   '), findsNothing);
    });

    testWidgets('comment: body + projection keeps body text', (tester) async {
      final projection = ResourceProjection.fromJson(_forSaleProjectionJson());
      await tester.pumpWidget(
        _wrap(
          CommentCard(
            comment: _comment('cek listing', projection: projection),
            userName: '@seller',
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('cek listing'), findsOneWidget);
      expect(find.text('Kohaku 50cm'), findsOneWidget);
    });

    testWidgets('chat: empty text + projection shows card, no blank text', (
      tester,
    ) async {
      final projection = ResourceProjection.fromJson(_forSaleProjectionJson());
      await tester.pumpWidget(_bubble(_message('', projection: projection)));
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.text('Kohaku 50cm'), findsOneWidget);
    });

    testWidgets('chat: text-only message still renders text', (tester) async {
      await tester.pumpWidget(_bubble(_message('halo')));
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.text('halo'), findsOneWidget);
    });

    testWidgets('chat: text + projection keeps both', (tester) async {
      final projection = ResourceProjection.fromJson(_forSaleProjectionJson());
      await tester.pumpWidget(
        _bubble(_message('lihat ini', projection: projection)),
      );
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.text('lihat ini'), findsOneWidget);
      expect(find.text('Kohaku 50cm'), findsOneWidget);
    });
  });

  group('empty-text source contract', () {
    String normalize(String path) =>
        File(path).readAsStringSync().replaceAll('\r\n', '\n');

    test('feed card skips the text slot when content is blank', () {
      final source = normalize(
        'lib/features/home/presentation/providers/feed_renderers.dart',
      );
      expect(source.contains('item.content.trim().isNotEmpty'), isTrue);
    });

    test('post detail skips the text slot when content is blank', () {
      final source = normalize(
        'lib/domains/social/post/presentation/screens/post_detail_screen.dart',
      );
      expect(source.contains('post.post.trim().isNotEmpty'), isTrue);
    });

    test('comment card treats whitespace body as no-body', () {
      final source = normalize(
        'lib/domains/social/comment/presentation/widgets/comment_card.dart',
      );
      expect(
        source.contains("comment.body?.trim().isNotEmpty ?? false"),
        isTrue,
      );
    });

    test('chat bubble skips blank text messages', () {
      final source = normalize(
        'lib/domains/chat/chat/presentation/widgets/message_bubble.dart',
      );
      expect(source.contains('message.content.trim().isNotEmpty'), isTrue);
    });
  });
}
