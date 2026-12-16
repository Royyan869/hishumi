import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/services/logger_service.dart';
import 'package:hishumi/domains/social/post/data/post_providers.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/post/domain/repositories/post_repository.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/profile_feed_tab.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show avatarCacheServiceProvider;
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/services/avatar_cache_service.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';
import 'package:hishumi/domains/social/like/domain/repositories/like_repository.dart';
import 'package:hishumi/domains/social/like/presentation/providers/like_notifier.dart'
    show likeRepositoryProvider;

const _profileId = 'profile-owner';

class _FakePostRepository implements PostRepository {
  _FakePostRepository(this.items, {required this.deleteResult});

  final List<Post> items;
  Result<void> deleteResult;

  @override
  Future<Result<PostAuthorPage>> getPostsByAuthorPaged(
    String authorId, {
    int limit = 20,
    String? cursor,
  }) async => Result.success(
    PostAuthorPage(items: items, nextCursor: null, hasMore: false),
  );

  @override
  Future<Result<void>> deletePost(String postId) async => deleteResult;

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

class _FakeAuthController extends AuthController {
  _FakeAuthController({this.userId = _profileId});

  final String userId;

  @override
  AuthState build() => AuthState.authenticated(
    AuthUser(
      id: userId,
      email: 'profile@test.com',
      username: 'owner',
      isEmailVerified: true,
      createdAt: DateTime(2025),
      updatedAt: DateTime(2025),
      roles: const [UserRole.user],
      provider: AuthProvider.email,
    ),
    emailVerified: true,
  );
}

class _NoOpDatasource extends Fake implements UserApiDatasource {}

class _NoOpAvatarCacheService extends AvatarCacheService {
  _NoOpAvatarCacheService() : super(datasource: _NoOpDatasource());
  @override
  Future<String?> getUserAvatarUrl(String userId) async => null;
}

Post _content(
  String id,
  String body, {
  PostVisibility visibility = PostVisibility.public,
  bool isLiked = false,
  int likeCount = 0,
  int commentCount = 0,
}) => Post(
  id: id,
  post: body,
  authorId: _profileId,
  authorUsername: 'owner',
  status: PostStatus.active,
  settings: PostSettings(visibility: visibility),
  engagement: PostEngagement(likeCount: likeCount, commentCount: commentCount),
  isLiked: isLiked,
  createdAt: DateTime(2026),
  updatedAt: DateTime(2026),
);

Future<void> _pump(
  WidgetTester tester, {
  required _FakePostRepository repository,
  String viewerId = 'different-viewer',
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        postRepositoryProvider.overrideWithValue(repository),
        authControllerProvider.overrideWith(
          () => _FakeAuthController(userId: viewerId),
        ),
        likeRepositoryProvider.overrideWithValue(_FakeLikeRepository()),
        avatarCacheServiceProvider.overrideWith(
          (_) => _NoOpAvatarCacheService(),
        ),
        loggerServiceProvider.overrideWithValue(LoggerService.instance),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        theme: AppTheme.lightTheme,
        home: const Scaffold(body: ProfileFeedTab(userId: _profileId)),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> _deleteFirstPost(WidgetTester tester) async {
  await tester.tap(find.byIcon(Icons.more_vert).first);
  await tester.pumpAndSettle();
  await tester.tap(find.text('Hapus Post'));
  await tester.pumpAndSettle();
  await tester.tap(find.text('Hapus Post').last);
  await tester.pumpAndSettle();
}

void main() {
  for (final visibility in PostVisibility.values) {
    testWidgets('profile post shows $visibility visibility for non-owner', (
      tester,
    ) async {
      final repository = _FakePostRepository([
        _content('visibility-post', 'visibility body', visibility: visibility),
      ], deleteResult: Result.success(null));
      await _pump(tester, repository: repository);

      final icon = switch (visibility) {
        PostVisibility.public => Icons.public,
        PostVisibility.followersOnly => Icons.people_outline,
        PostVisibility.private => Icons.lock_outline,
      };
      expect(find.byIcon(icon), findsOneWidget);
    });
  }

  testWidgets('successful delete removes target and keeps other profile post', (
    tester,
  ) async {
    final repository = _FakePostRepository([
      _content('target', 'target body'),
      _content('other', 'other body'),
    ], deleteResult: Result.success(null));
    await _pump(tester, repository: repository, viewerId: _profileId);

    await _deleteFirstPost(tester);

    expect(find.text('target body'), findsNothing);
    expect(find.text('other body'), findsOneWidget);
  });

  testWidgets('failed delete keeps target and other profile post', (
    tester,
  ) async {
    final repository = _FakePostRepository([
      _content('target', 'target body'),
      _content('other', 'other body'),
    ], deleteResult: Result.error('delete failed'));
    await _pump(tester, repository: repository, viewerId: _profileId);

    await _deleteFirstPost(tester);

    expect(find.text('target body'), findsOneWidget);
    expect(find.text('other body'), findsOneWidget);
    expect(find.text('Post berhasil dihapus'), findsNothing);
  });

  testWidgets('profile renders per-viewer Like state from Post projection', (
    tester,
  ) async {
    final repository = _FakePostRepository([
      _content('liked', 'liked body', isLiked: true),
      _content('unliked', 'unliked body'),
    ], deleteResult: Result.success(null));
    await _pump(tester, repository: repository);

    expect(find.byIcon(Icons.favorite), findsOneWidget);
    expect(find.byIcon(Icons.favorite_border), findsOneWidget);
  });

  testWidgets('profile carries Post engagement counts into the card', (
    tester,
  ) async {
    final repository = _FakePostRepository([
      _content(
        'with engagement',
        'engagement body',
        likeCount: 4,
        commentCount: 2,
      ),
    ], deleteResult: Result.success(null));
    await _pump(tester, repository: repository);

    expect(find.bySemanticsLabel('Suka, 4'), findsOneWidget);
    expect(find.bySemanticsLabel('Komentar, 2'), findsOneWidget);
  });
}
