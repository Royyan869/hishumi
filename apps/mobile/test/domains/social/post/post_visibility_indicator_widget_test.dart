import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_notifier.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_state.dart';
import 'package:hishumi/domains/social/post/presentation/screens/post_detail_screen.dart';
import 'package:hishumi/features/home/domain/entities/feed_item.dart';
import 'package:hishumi/features/home/presentation/providers/feed_renderers.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_state.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _GuestAuth extends AuthController {
  @override
  AuthState build() => const AuthState.unauthenticated();
}

class _LoadedDetail extends PostDetail {
  _LoadedDetail(this.post);
  final Post post;
  @override
  PostDetailState build() => PostDetailState.loaded(post);
  @override
  Future<Result<Post>> fetchPost(String postId) async =>
      Result.success(post);
}

FeedItem _feed(String visibility) => FeedItem(
  id: 'post-1',
  content: 'text',
  authorId: 'author-1',
  authorUsername: 'author',
  visibility: visibility,
  type: FeedItemType.content,
  createdAt: DateTime.utc(2026),
);

Post _post(String visibility) => Post(
  id: 'post-1',
  post: 'text',
  authorId: 'author-1',
  authorUsername: 'author',
  status: PostStatus.active,
  settings: PostSettings(
    visibility: switch (visibility) {
      'public' => PostVisibility.public,
      'followers_only' => PostVisibility.followersOnly,
      _ => PostVisibility.private,
    },
  ),
  engagement: const PostEngagement(),
  createdAt: DateTime.utc(2026),
  updatedAt: DateTime.utc(2026),
);

Widget _feedApp(FeedItem item) => ProviderScope(
  overrides: [authControllerProvider.overrideWith(_GuestAuth.new)],
  child: MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    home: Scaffold(
      body: SingleChildScrollView(child: FeedCard(item: item)),
    ),
  ),
);

Widget _detailApp(Post post) => ProviderScope(
  overrides: [
    authControllerProvider.overrideWith(_GuestAuth.new),
    postDetailProvider.overrideWith(() => _LoadedDetail(post)),
  ],
  child: MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    home: PostDetailScreen(postId: post.id),
  ),
);

IconData _icon(String visibility) => switch (visibility) {
  'public' => Icons.public,
  'followers_only' => Icons.people_outline,
  _ => Icons.lock_outline,
};

void main() {
  for (final visibility in ['public', 'followers_only', 'private']) {
    testWidgets('Feed Card shows $visibility indicator for non-author viewer', (
      tester,
    ) async {
      await tester.pumpWidget(_feedApp(_feed(visibility)));
      expect(find.byIcon(_icon(visibility)), findsOneWidget);
    });

    testWidgets(
      'Post Detail shows $visibility indicator for non-author viewer',
      (tester) async {
        await tester.pumpWidget(_detailApp(_post(visibility)));
        await tester.pumpAndSettle();
        expect(find.byIcon(_icon(visibility)), findsOneWidget);
      },
    );
  }
}
