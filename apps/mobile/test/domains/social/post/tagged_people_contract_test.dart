import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/social/post/data/dto/post_dto.dart';
import 'package:hishumi/domains/social/post/data/mappers/post_mapper.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/tagged_people_summary.dart';
import 'package:hishumi/features/home/data/dto/feed_dto.dart';
import 'package:hishumi/features/home/data/mappers/feed_mapper.dart';
import 'package:hishumi/features/home/domain/entities/feed_item.dart';
import 'package:hishumi/features/home/presentation/providers/feed_renderers.dart';
import 'package:hishumi/features/home/presentation/widgets/feed_media_mosaic.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

Map<String, dynamic> _postJson({List<Map<String, dynamic>> tagged = const []}) {
  return {
    'id': 'post-1',
    'caption': 'hello',
    'author_id': 'author-1',
    'author_username': 'author',
    'status': 'active',
    'lifecycle': 'active',
    'visibility': 'public',
    'media': <Map<String, dynamic>>[],
    'tags': <String>[],
    'mentions': [
      {
        'user_id': 'mention-1',
        'username': 'alice',
        'avatar_url': 'alice.jpg',
        'lifecycle': 'active',
        'start_offset': 0,
        'end_offset': 6,
      },
    ],
    'tagged_users': tagged,
    'tagged_user_count': tagged.length,
    'location': null,
    'engagement': {'likeCount': 0, 'commentCount': 0},
    'created_at': '2026-07-28T00:00:00.000Z',
    'updated_at': '2026-07-28T00:00:00.000Z',
    'original_author_id': null,
  };
}

class _GuestAuthController extends AuthController {
  @override
  AuthState build() => const AuthState.unauthenticated();
}

TaggedUser _user(
  String id,
  String username, {
  int position = 0,
  ContentLifecycle lifecycle = ContentLifecycle.active,
}) => TaggedUser(
  userId: id,
  username: username,
  position: position,
  lifecycle: lifecycle,
);

void main() {
  test('Post DTO maps tagged users independently from mention', () {
    final dto = PostDto.fromJson(
      _postJson(
        tagged: [
          {
            'user_id': 'tag-1',
            'username': 'gigi',
            'avatar_url': 'gigi.jpg',
            'position': 0,
            'lifecycle': 'active',
          },
          {
            'user_id': 'tag-2',
            'username': 'qiqi',
            'avatar_url': null,
            'position': 1,
            'lifecycle': 'suspended',
          },
        ],
      ),
    );
    final post = PostMapper.toEntity(dto);

    expect(post.mentions, hasLength(1));
    expect(post.mentions.single.userId, 'mention-1');
    expect(post.mentions.single.username, 'alice');
    expect(post.mentions.single.startOffset, 0);
    expect(post.mentions.single.endOffset, 6);
    expect(post.taggedUsers.map((u) => u.userId), ['tag-1', 'tag-2']);
    expect(post.taggedUserCount, 2);
    expect(post.taggedUsers[1].lifecycle, ContentLifecycle.unavailable);
  });

  test('Create request sends tagged_user_ids in selection order', () {
    final post = Post(
      id: '',
      post: 'hello',
      authorId: 'author-1',
      status: PostStatus.active,
      engagement: const PostEngagement(),
      createdAt: DateTime(2026),
      updatedAt: DateTime(2026),
    );

    final json = PostMapper.toCreateDto(
      post,
      mentions: const [
        MentionOccurrence(userId: 'mention-1', startOffset: 0, endOffset: 5),
      ],
      taggedUserIds: const ['tag-2', 'tag-1'],
    ).toJson();

    final sentMentions = (json['mentions'] as List)
        .cast<MentionOccurrence>()
        .map((occurrence) => occurrence.toJson())
        .toList();
    expect(sentMentions, [
      {'user_id': 'mention-1', 'start_offset': 0, 'end_offset': 5},
    ]);
    expect(json.containsKey('mentioned_user_ids'), isFalse);
    expect(json['tagged_user_ids'], ['tag-2', 'tag-1']);
  });

  test('Feed DTO preserves tag preview and full count', () {
    final dto = FeedItemDto.fromJson({
      'id': 'post-1',
      'author_id': 'author-1',
      'type': 'post',
      'status': 'active',
      'body': 'hello',
      'created_at': '2026-07-28T00:00:00.000Z',
      'updated_at': '2026-07-28T00:00:00.000Z',
      'media': <Map<String, dynamic>>[],
      'tagged_users_preview': [
        {
          'user_id': 'tag-1',
          'username': 'gigi',
          'avatar_url': null,
          'position': 0,
          'lifecycle': 'active',
        },
      ],
      'tagged_users_count': 7,
    });
    final item = dto.toFeedItem();

    expect(item.taggedUsersPreview.single.username, 'gigi');
    expect(item.taggedUsersCount, 7);
  });

  testWidgets('summary follows owner grammar and count', (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        locale: const Locale('id'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        theme: AppTheme.lightTheme,
        home: Scaffold(
          body: TaggedPeopleSummary(
            postId: 'post-1',
            users: [
              _user('1', 'gigi', position: 0),
              _user('2', 'qiqi', position: 1),
              _user('3', 'rina', position: 2),
            ],
            totalCount: 10,
          ),
        ),
      ),
    );

    final rich = tester
        .widgetList<RichText>(find.byType(RichText))
        .firstWhere(
          (widget) => widget.text.toPlainText().startsWith('Bersama'),
        );
    expect(
      rich.text.toPlainText(),
      'Bersama gigi, qiqi, rina, dan 7 orang lainnya',
    );
  });

  testWidgets('summary renders unavailable user muted in full text', (
    tester,
  ) async {
    await tester.pumpWidget(
      MaterialApp(
        locale: const Locale('id'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        theme: AppTheme.lightTheme,
        home: Scaffold(
          body: TaggedPeopleSummary(
            postId: 'post-1',
            users: [
              _user('1', 'gigi', position: 0),
              _user(
                '2',
                'qiqi',
                position: 1,
                lifecycle: ContentLifecycle.unavailable,
              ),
            ],
            totalCount: 2,
          ),
        ),
      ),
    );

    final rich = tester
        .widgetList<RichText>(find.byType(RichText))
        .firstWhere(
          (widget) => widget.text.toPlainText().startsWith('Bersama'),
        );
    expect(rich.text.toPlainText(), 'Bersama gigi dan qiqi');
  });

  testWidgets('Feed Card renders Tag People before media', (tester) async {
    final item = FeedItem(
      id: 'feed-1',
      content: 'hello',
      authorId: 'author-1',
      authorUsername: 'author',
      type: FeedItemType.content,
      createdAt: DateTime.utc(2026, 6, 2),
      media: [
        MediaEntity(
          id: 'media-1',
          originalUrl: 'https://example.invalid/a.jpg',
          type: MediaType.image,
          createdAt: DateTime.utc(2026, 6, 2),
        ),
      ],
      taggedUsersPreview: [_user('1', 'gigi')],
      taggedUsersCount: 1,
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authControllerProvider.overrideWith(_GuestAuthController.new),
        ],
        child: MaterialApp(
          locale: const Locale('id'),
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          theme: AppTheme.lightTheme,
          home: Scaffold(
            body: SingleChildScrollView(child: FeedCard(item: item)),
          ),
        ),
      ),
    );
    await tester.pump();

    final tag = find.byType(TaggedPeopleSummary);
    final media = find.byType(FeedMediaMosaic);
    expect(tag, findsOneWidget);
    expect(media, findsOneWidget);
    expect(tester.getTopLeft(tag).dy, lessThan(tester.getTopLeft(media).dy));
  });

  test('Post Detail places Tag People before location', () {
    final source = File(
      'lib/domains/social/post/presentation/screens/post_detail_screen.dart',
    ).readAsStringSync();
    final tag = source.indexOf('TaggedPeopleSummary');
    final location = source.indexOf('if (post.location != null)');
    expect(tag, greaterThanOrEqualTo(0));
    expect(location, greaterThan(tag));
  });

  testWidgets('summary is absent for zero tags', (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        locale: const Locale('id'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        theme: AppTheme.lightTheme,
        home: const Scaffold(
          body: TaggedPeopleSummary(postId: 'post-1', users: [], totalCount: 0),
        ),
      ),
    );

    expect(find.byType(RichText), findsNothing);
  });
}
