import 'dart:io';

import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';
import 'package:hishumi/domains/social/like/domain/repositories/like_repository.dart';
import 'package:hishumi/domains/social/like/presentation/providers/like_notifier.dart'
    show likeRepositoryProvider;
import 'package:hishumi/domains/social/post/data/post_providers.dart'
    show postRepositoryProvider;
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/post/domain/repositories/post_repository.dart';
import 'package:hishumi/domains/social/post/presentation/screens/post_detail_screen.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show avatarCacheServiceProvider;
import 'package:hishumi/domains/user/profile/data/services/avatar_cache_service.dart';
import 'package:hishumi/features/home/domain/entities/feed_item.dart';
import 'package:hishumi/features/home/presentation/providers/feed_renderers.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';

class _FakeNavigationHandler extends Fake implements NavigationHandler {
  String? lastUserId;

  @override
  void navigateToUserProfile(String userId) {
    lastUserId = userId;
  }
}

class _GuestAuthController extends AuthController {
  @override
  AuthState build() => const AuthState.unauthenticated();
}

class _NoOpDatasource extends Fake implements UserApiDatasource {}

class _NoOpAvatarCacheService extends AvatarCacheService {
  _NoOpAvatarCacheService() : super(datasource: _NoOpDatasource());
  @override
  Future<String?> getUserAvatarUrl(String userId) async => null;
}

class _FakePostRepository implements PostRepository {
  _FakePostRepository(this.content);
  final Post content;

  @override
  Future<Result<Post>> getPostById(String postId) async {
    return Result.success(content);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeLikeRepository implements LikeRepository {
  @override
  Future<Result<bool>> toggleLike({
    required String targetId,
    required LikeTargetType targetType,
    required String userId,
  }) async => Result.success(false);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

List<TextSpan> _flatten(InlineSpan span) {
  final spans = <TextSpan>[];
  if (span is TextSpan) {
    spans.add(span);
    for (final child in span.children ?? const <InlineSpan>[]) {
      spans.addAll(_flatten(child));
    }
  }
  return spans;
}

Text _captionText(WidgetTester tester, String text) {
  return tester
      .widgetList<Text>(find.byType(Text))
      .firstWhere(
        (widget) =>
            widget.textSpan?.toPlainText() == text || widget.data == text,
      );
}

const _caption = '😀 @alice and @gone';
const _mentions = [
  MentionOccurrence(
    userId: 'user-alice',
    startOffset: 2,
    endOffset: 8,
    username: 'alice',
    lifecycle: 'active',
  ),
  MentionOccurrence(
    userId: 'user-gone',
    startOffset: 13,
    endOffset: 18,
    username: 'gone',
    lifecycle: 'unavailable',
  ),
];

FeedItem _feedItem() => FeedItem(
  id: 'feed-1',
  content: _caption,
  authorId: 'author-1',
  authorUsername: 'author',
  type: FeedItemType.content,
  createdAt: DateTime.utc(2026, 1, 1),
  mentions: _mentions,
);

Post _post() => Post(
  id: 'post-1',
  post: _caption,
  authorId: 'author-1',
  authorUsername: 'author',
  status: PostStatus.active,
  mentions: _mentions,
  engagement: const PostEngagement(),
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
);

void main() {
  testWidgets('Feed renders canonical mentions and navigates with user_id', (
    tester,
  ) async {
    final navigation = _FakeNavigationHandler();
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authControllerProvider.overrideWith(_GuestAuthController.new),
          navigationHandlerProvider.overrideWithValue(navigation),
        ],
        child: MaterialApp(
          locale: const Locale('id'),
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          theme: AppTheme.lightTheme,
          home: Scaffold(
            body: SingleChildScrollView(child: FeedCard(item: _feedItem())),
          ),
        ),
      ),
    );
    await tester.pump();

    final rich = _captionText(tester, _caption);
    final spans = _flatten(rich.textSpan!);
    final active = spans.firstWhere((s) => s.text == '@alice');
    final muted = spans.firstWhere((s) => s.text == '@gone');

    expect(active.recognizer, isA<TapGestureRecognizer>());
    expect(muted.recognizer, isNull);
    (active.recognizer as TapGestureRecognizer).onTap!.call();
    expect(navigation.lastUserId, 'user-alice');
  });

  testWidgets(
    'Post Detail renders canonical mentions and navigates with user_id',
    (tester) async {
      final navigation = _FakeNavigationHandler();
      final post = _post();
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            authControllerProvider.overrideWith(_GuestAuthController.new),
            avatarCacheServiceProvider.overrideWith(
              (_) => _NoOpAvatarCacheService(),
            ),
            postRepositoryProvider.overrideWithValue(_FakePostRepository(post)),
            likeRepositoryProvider.overrideWithValue(_FakeLikeRepository()),
            navigationHandlerProvider.overrideWithValue(navigation),
          ],
          child: MaterialApp(
            locale: const Locale('id'),
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            theme: AppTheme.lightTheme,
            home: PostDetailScreen(postId: 'post-1'),
          ),
        ),
      );
      for (int i = 0; i < 8; i++) {
        await tester.pump(const Duration(milliseconds: 50));
      }

      final rich = _captionText(tester, _caption);
      final spans = _flatten(rich.textSpan!);
      final active = spans.firstWhere((s) => s.text == '@alice');
      final muted = spans.firstWhere((s) => s.text == '@gone');

      expect(active.recognizer, isA<TapGestureRecognizer>());
      expect(muted.recognizer, isNull);
      (active.recognizer as TapGestureRecognizer).onTap!.call();
      expect(navigation.lastUserId, 'user-alice');
    },
  );

  test('Feed and Detail share the same canonical renderer', () {
    final feed = File(
      'lib/features/home/presentation/providers/feed_renderers.dart',
    ).readAsStringSync();
    final detail = File(
      'lib/domains/social/post/presentation/screens/post_detail_screen.dart',
    ).readAsStringSync();

    expect(feed, contains('MentionOccurrenceText'));
    expect(feed, contains('mentions: item.mentions'));
    expect(feed, isNot(contains('MentionParser')));
    expect(feed, isNot(contains('MentionRichText')));
    expect(detail, contains('MentionOccurrenceText'));
    expect(detail, contains('mentions: post.mentions'));
    expect(detail, isNot(contains('MentionParser')));
    expect(detail, isNot(contains('MentionRichText')));
  });
}
