import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_notifier.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_state.dart';
import 'package:hishumi/domains/social/post/presentation/screens/post_detail_screen.dart';
import 'package:hishumi/domains/social/share/domain/domain.dart';
import 'package:hishumi/domains/social/share/presentation/providers/share_providers.dart';
import 'package:hishumi/features/home/domain/entities/feed_item.dart';
import 'package:hishumi/features/home/presentation/providers/feed_renderers.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_state.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

const _notPublic =
    'Konten ini hanya dapat dibagikan jika visibilitasnya Public.';

class _GuestAuthController extends AuthController {
  @override
  AuthState build() => const AuthState.unauthenticated();
}

class _LoadedPostDetail extends PostDetail {
  _LoadedPostDetail(this.post);
  final Post post;
  @override
  PostDetailState build() => PostDetailState.loaded(post);
  @override
  Future<Result<Post>> fetchPost(String postId) async =>
      Result.success(post);
}

class _StubShareRepository implements ShareRepository {
  int calls = 0;
  @override
  Future<Result<String>> shareAsPost({
    required ShareTarget target,
    String? caption,
  }) async {
    calls++;
    return Result.success('new-post-id');
  }

  @override
  Future<Result<ResourceProjection>> fetchResourceProjection({
    required ShareTarget target,
  }) async => throw UnimplementedError();
  @override
  Future<Result<ShareResult>> shareViaExternal({
    required ShareTarget target,
    required ShareDestinationType destination,
    required String shareText,
  }) async {
    calls++;
    return Result.success(ShareResult.success(destination));
  }

  @override
  Future<Result<ShareResult>> sendToChat({
    required ShareTarget target,
    required String roomId,
    required String senderId,
    required String senderName,
    String? message,
  }) async {
    calls++;
    return Result.success(ShareResult.success(ShareDestinationType.sendToChat));
  }

  @override
  Future<Result<ShareResult>> sendToChatDirect({
    required ShareTarget target,
    required String userId,
    required String senderId,
    required String senderName,
    String? message,
  }) async {
    calls++;
    return Result.success(ShareResult.success(ShareDestinationType.sendToChat));
  }
}

Widget _app({
  required Widget child,
  required _StubShareRepository repository,
  Post? detailPost,
  bool scrollable = true,
}) => ProviderScope(
  overrides: [
    authControllerProvider.overrideWith(_GuestAuthController.new),
    shareRepositoryProvider.overrideWithValue(repository),
    if (detailPost != null)
      postDetailProvider.overrideWith(() => _LoadedPostDetail(detailPost)),
  ],
  child: MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: scrollable
        ? Scaffold(body: SingleChildScrollView(child: child))
        : child,
  ),
);

FeedItem _feedItem(String visibility) => FeedItem(
  id: '11111111-1111-1111-1111-111111111111',
  content: 'Konten contoh',
  authorId: 'author-1',
  authorUsername: 'budi',
  visibility: visibility,
  type: FeedItemType.content,
  createdAt: DateTime.utc(2026, 6, 2),
);

Post _post(String visibility) => Post(
  id: '11111111-1111-1111-1111-111111111111',
  post: 'Konten contoh',
  authorId: 'author-1',
  authorUsername: 'budi',
  status: PostStatus.active,
  settings: PostSettings(
    visibility: visibility == 'public'
        ? PostVisibility.public
        : visibility == 'followers_only'
        ? PostVisibility.followersOnly
        : PostVisibility.private,
  ),
  engagement: const PostEngagement(),
  createdAt: DateTime.utc(2026, 6, 2),
  updatedAt: DateTime.utc(2026, 6, 2),
);

Future<void> _tapShare(WidgetTester tester) async {
  await tester.tap(find.bySemanticsLabel('Bagikan').last);
  await tester.pumpAndSettle();
}

void _expectDisabled(WidgetTester tester, _StubShareRepository repository) {
  expect(find.text(_notPublic), findsOneWidget);
  expect(find.text('Bagikan ke Feed'), findsNothing);
  expect(repository.calls, 0);
}

void main() {
  group('feed Post share entry point', () {
    testWidgets('public icon opens Share Bottom Sheet', (tester) async {
      final repository = _StubShareRepository();
      await tester.pumpWidget(
        _app(
          child: FeedCard(item: _feedItem('public')),
          repository: repository,
        ),
      );
      await _tapShare(tester);
      expect(find.text('Bagikan ke Feed'), findsWidgets);
      expect(repository.calls, 0);
    });

    for (final visibility in ['followers_only', 'private']) {
      testWidgets(
        '$visibility icon is visible, disabled, shows Snackbar, and sends no request',
        (tester) async {
          final repository = _StubShareRepository();
          await tester.pumpWidget(
            _app(
              child: FeedCard(item: _feedItem(visibility)),
              repository: repository,
            ),
          );
          expect(find.bySemanticsLabel('Bagikan'), findsWidgets);
          await _tapShare(tester);
          _expectDisabled(tester, repository);
        },
      );
    }
  });

  group('post detail share entry point', () {
    testWidgets('public icon opens Share Bottom Sheet', (tester) async {
      final repository = _StubShareRepository();
      final post = _post('public');
      await tester.pumpWidget(
        _app(
          child: PostDetailScreen(postId: post.id),
          detailPost: post,
          repository: repository,
          scrollable: false,
        ),
      );
      await tester.pumpAndSettle();
      await _tapShare(tester);
      expect(find.text('Bagikan ke Feed'), findsWidgets);
      expect(repository.calls, 0);
    });

    for (final visibility in ['followers_only', 'private']) {
      testWidgets(
        '$visibility icon shows Snackbar instead of Share Bottom Sheet',
        (tester) async {
          final repository = _StubShareRepository();
          final post = _post(visibility);
          await tester.pumpWidget(
            _app(
              child: PostDetailScreen(postId: post.id),
              detailPost: post,
              repository: repository,
              scrollable: false,
            ),
          );
          await tester.pumpAndSettle();
          expect(find.bySemanticsLabel('Bagikan'), findsWidgets);
          await _tapShare(tester);
          _expectDisabled(tester, repository);
        },
      );
    }
  });
}
