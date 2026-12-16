// CANONICAL COMMENT & REPLY RENDERER CONTRACT.
//
// Owner decisions (2026-10-21):
//   * comment media is capped at 260dp, feed media geometry untouched
//   * reply is indented 24dp from the parent comment start
//   * reply avatar is 28dp and uses the canonical ProfileAvatar
//   * reply timestamp sits BELOW the username
//   * both author menus use the canonical vertical icon
//   * parent and reply render through ONE component (CommentCard)
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/generated/app_localizations_id.dart';
import 'package:hishumi/shared/presentation/labels/relative_time_labels.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/comment_card.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';
import 'package:hishumi/domains/social/like/domain/repositories/like_repository.dart';
import 'package:hishumi/domains/social/like/presentation/providers/like_notifier.dart'
    show likeRepositoryProvider;
import 'package:hishumi/features/home/presentation/widgets/feed_media_mosaic.dart';
import 'package:hishumi/shared/widgets/media_viewer_widget.dart';
import 'package:hishumi/shared/widgets/profile_avatar.dart';

const String _avatarUrl = 'https://cdn.example.test/avatar.png';

class _FakeLikeRepository implements LikeRepository {
  @override
  Future<Result<bool>> toggleLike({
    required String targetId,
    required LikeTargetType targetType,
    required String userId,
  }) async {
    return Result.success(true);
  }

  @override
  Future<Result<LikeToggleOutcome>> toggleCommentLike({
    required String targetId,
    required LikeTargetType targetType,
    required String userId,
  }) async {
    return Result.success(const LikeToggleOutcome(liked: true, count: 1));
  }
}

CommentMedia _media(String id, int position) {
  return CommentMedia(
    id: id,
    mediaUrl: 'https://cdn.example.test/images/$id.jpg',
    mediaType: 'image',
    position: position,
  );
}

Comment _comment({
  String id = 'comment-1',
  String username = 'replyperson',
  String? avatar,
  bool isReply = false,
  List<CommentMedia> media = const [],
  DateTime? createdAt,
}) {
  return Comment(
    id: id,
    authorId: 'author-$id',
    postId: 'post-1',
    authorUsername: username,
    authorAvatarUrl: avatar,
    body: 'Isi komentar',
    type: 'normal',
    parentId: isReply ? 'comment-parent' : null,
    createdAt: createdAt ?? DateTime.now(),
    media: media,
  );
}

Widget _wrap(Widget child) {
  return ProviderScope(
    overrides: [
      likeRepositoryProvider.overrideWithValue(_FakeLikeRepository()),
    ],
    child: MaterialApp(
      theme: AppTheme.lightTheme,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(body: child),
    ),
  );
}

Finder _mosaicTiles() {
  return find.descendant(
    of: find.byType(FeedMediaMosaic),
    matching: find.byType(GestureDetector),
  );
}

void main() {
  testWidgets('reply renders the canonical ProfileAvatar with its URL', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        CommentCard(
          comment: _comment(isReply: true, avatar: _avatarUrl),
          userName: '@replyperson',
          userAvatar: _avatarUrl,
          userId: 'reply-author-id',
          isReply: true,
        ),
      ),
    );
    await tester.pump();

    final ProfileAvatar avatar = tester.widget<ProfileAvatar>(
      find.byType(ProfileAvatar),
    );
    expect(avatar.size, 28);
    expect(avatar.imageUrl, _avatarUrl);
    expect(avatar.userId, 'reply-author-id');
  });

  testWidgets('reply is indented 24dp from the parent comment start', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        SingleChildScrollView(
          child: Column(
            children: [
              CommentCard(
                comment: _comment(id: 'parent', username: 'parentauthor'),
                userName: '@parentauthor',
                userId: 'parent-author-id',
              ),
              CommentCard(
                comment: _comment(id: 'reply', isReply: true),
                userName: '@replyperson',
                userId: 'reply-author-id',
                isReply: true,
              ),
            ],
          ),
        ),
      ),
    );
    await tester.pump();

    final List<Rect> avatars = [
      for (int i = 0; i < 2; i++)
        tester.getRect(find.byType(ProfileAvatar).at(i)),
    ];

    expect(
      avatars[1].left - avatars[0].left,
      24,
      reason: 'reply content must be indented 24dp from the parent comment',
    );
  });

  testWidgets('reply timestamp renders below the username', (tester) async {
    final DateTime createdAt = DateTime.now();
    final String expected = AppLocalizationsId().formatRelativeTime(createdAt);

    await tester.pumpWidget(
      _wrap(
        CommentCard(
          comment: _comment(isReply: true, createdAt: createdAt),
          userName: '@replyperson',
          isReply: true,
        ),
      ),
    );
    await tester.pump();

    final Rect username = tester.getRect(find.text('@replyperson'));
    final Rect timestamp = tester.getRect(find.text(expected));
    expect(
      timestamp.top,
      greaterThanOrEqualTo(username.bottom - 0.5),
      reason: 'reply timestamp must sit under the username',
    );
  });

  testWidgets('comment media is capped at 260dp; feed media is not', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        Center(
          child: SizedBox(
            width: 800,
            child: CommentCard(
              comment: _comment(media: [_media('m0', 0), _media('m1', 1)]),
              userName: '@replyperson',
            ),
          ),
        ),
      ),
    );
    await tester.pump();

    expect(
      tester.getSize(find.byType(FeedMediaMosaic)).width,
      lessThanOrEqualTo(260),
    );

    await tester.pumpWidget(
      _wrap(
        Center(
          child: SizedBox(
            width: 800,
            child: FeedMediaMosaic(
              media: [
                MediaEntity(
                  id: 'f0',
                  originalUrl: 'https://cdn.example.test/images/f0.jpg',
                  type: MediaType.image,
                  position: 0,
                  createdAt: DateTime.now(),
                ),
                MediaEntity(
                  id: 'f1',
                  originalUrl: 'https://cdn.example.test/images/f1.jpg',
                  type: MediaType.image,
                  position: 1,
                  createdAt: DateTime.now(),
                ),
              ],
            ),
          ),
        ),
      ),
    );
    await tester.pump();

    expect(
      tester.getSize(find.byType(FeedMediaMosaic)).width,
      800,
      reason: 'feed geometry must remain unchanged',
    );
  });

  testWidgets('own comment menu is vertical and keeps edit/delete', (
    tester,
  ) async {
    bool edited = false;
    await tester.pumpWidget(
      _wrap(
        CommentCard(
          comment: _comment(id: 'mine'),
          userName: '@replyperson',
          userId: 'me',
          currentUserId: 'me',
          onEdit: () => edited = true,
          onDelete: () {},
        ),
      ),
    );
    await tester.pump();

    expect(find.byIcon(Icons.more_vert), findsOneWidget);
    expect(find.byIcon(Icons.more_horiz), findsNothing);

    await tester.tap(find.byIcon(Icons.more_vert));
    await tester.pumpAndSettle();
    expect(find.text('Ubah'), findsOneWidget);
    expect(find.text('Hapus'), findsOneWidget);

    await tester.tap(find.text('Ubah'));
    await tester.pumpAndSettle();
    expect(edited, isTrue);
  });

  testWidgets('other user comment menu is vertical and keeps report', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        CommentCard(
          comment: _comment(id: 'theirs'),
          userName: '@replyperson',
          userId: 'someone-else',
          currentUserId: 'me',
        ),
      ),
    );
    await tester.pump();

    expect(find.byIcon(Icons.more_vert), findsOneWidget);
    expect(find.byIcon(Icons.more_horiz), findsNothing);

    await tester.tap(find.byIcon(Icons.more_vert));
    await tester.pumpAndSettle();
    expect(find.text('Laporkan'), findsOneWidget);
  });

  testWidgets('reply with media uses the canonical mosaic and media viewer', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        CommentCard(
          comment: _comment(
            isReply: true,
            media: [_media('r0', 0), _media('r1', 1)],
          ),
          userName: '@replyperson',
          isReply: true,
        ),
      ),
    );
    await tester.pump();

    expect(find.byType(FeedMediaMosaic), findsOneWidget);
    expect(_mosaicTiles(), findsNWidgets(2));

    await tester.tap(_mosaicTiles().at(1));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));

    expect(find.byType(MediaViewerWidget), findsOneWidget);
    final MediaViewerWidget viewer = tester.widget<MediaViewerWidget>(
      find.byType(MediaViewerWidget),
    );
    expect(viewer.initialIndex, 1);
  });

  test('duplicate reply renderer and horizontal menu cannot come back', () {
    final String screen = File(
      'lib/domains/social/comment/presentation/screens/discussion_screen.dart',
    ).readAsStringSync();
    final String card = File(
      'lib/domains/social/comment/presentation/widgets/comment_card.dart',
    ).readAsStringSync();

    expect(screen.contains('_buildReplyItem'), isFalse);
    expect(screen.contains('_buildReplyLikeSection'), isFalse);
    expect(screen.contains('_ReplyLikeButton'), isFalse);
    expect(screen.contains('isReply: item.isReply'), isTrue);

    expect(card.contains('Icons.more_horiz'), isFalse);
    expect(card.contains('PopupMenuButton<String>'), isFalse);
    expect(card.contains('PopupMoreOptionsButton('), isTrue);
    expect(card.contains('isReply ? 28 : 32'), isTrue);
    expect(card.contains('maxWidth: _mediaMaxWidth'), isTrue);
  });
}
