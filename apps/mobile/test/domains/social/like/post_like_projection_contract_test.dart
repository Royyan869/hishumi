import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';
import 'package:hishumi/domains/social/like/domain/repositories/like_repository.dart';
import 'package:hishumi/domains/social/like/presentation/providers/like_notifier.dart';
import 'package:hishumi/domains/social/post/data/dto/post_dto.dart';
import 'package:hishumi/domains/social/post/data/mappers/post_mapper.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_engagement_actions.dart';
import 'package:hishumi/features/home/data/dto/feed_dto.dart';
import 'package:hishumi/features/home/data/mappers/feed_mapper.dart';

class _FakeAuthenticatedAuthController extends AuthController {
  @override
  AuthState build() => AuthState.authenticated(
    AuthUser(
      id: 'viewer-1',
      email: 'viewer@test.com',
      username: 'viewer',
      isEmailVerified: true,
      createdAt: DateTime(2026),
      updatedAt: DateTime(2026),
      roles: const [UserRole.user],
      provider: AuthProvider.email,
    ),
    emailVerified: true,
  );
}

class _FakeLikeRepository implements LikeRepository {
  _FakeLikeRepository(this.nextLiked);

  final bool nextLiked;

  @override
  Future<Result<bool>> toggleLike({
    required String targetId,
    required LikeTargetType targetType,
    required String userId,
  }) async => Result.success(nextLiked);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Map<String, dynamic> _feedItemJson({required bool? isLiked}) => {
  'type': 'post',
  'id': 'post-1',
  'author_id': 'author-1',
  'status': 'active',
  'body': 'feed body',
  'created_at': '2026-08-05T10:00:00Z',
  'updated_at': '2026-08-05T10:00:00Z',
  'media': <Map<String, dynamic>>[],
  'is_liked': ?isLiked,
};

Map<String, dynamic> _postJson({required bool? isLiked}) => {
  'id': 'post-1',
  'caption': 'detail body',
  'author_id': 'author-1',
  'status': 'active',
  'lifecycle': 'active',
  'visibility': 'public',
  'media': <Map<String, dynamic>>[],
  'engagement': {'likeCount': 1, 'commentCount': 0},
  'created_at': '2026-08-05T10:00:00Z',
  'updated_at': '2026-08-05T10:00:00Z',
  'is_liked': ?isLiked,
};

void main() {
  group('Feed Post projection is_liked', () {
    test('true and false are carried into FeedItem', () {
      expect(
        FeedItemDto.fromJson(
          _feedItemJson(isLiked: true),
        ).toFeedItem(viewerAuthenticated: true).isLiked,
        isTrue,
      );
      expect(
        FeedItemDto.fromJson(
          _feedItemJson(isLiked: false),
        ).toFeedItem(viewerAuthenticated: true).isLiked,
        isFalse,
      );
    });

    test('authenticated feed without is_liked is a contract violation', () {
      expect(
        () => FeedItemDto.fromJson(
          _feedItemJson(isLiked: null),
        ).toFeedItem(viewerAuthenticated: true),
        throwsStateError,
      );
    });
  });

  group('Post detail/profile projection is_liked', () {
    test('true and false are carried into Post', () {
      final liked = PostMapper.toEntity(
        PostDto.fromJson(_postJson(isLiked: true)),
      );
      final unliked = PostMapper.toEntity(
        PostDto.fromJson(_postJson(isLiked: false)),
      );

      expect(liked.isLiked, isTrue);
      expect(unliked.isLiked, isFalse);
    });
  });

  testWidgets('successful Like mutation reconciles the Post projection state', (
    tester,
  ) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authControllerProvider.overrideWith(
            _FakeAuthenticatedAuthController.new,
          ),
          likeRepositoryProvider.overrideWithValue(_FakeLikeRepository(true)),
        ],
        child: MaterialApp(
          locale: const Locale('id'),
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          home: Scaffold(
            body: PostEngagementActions(
              targetId: 'post-1',
              isLiked: false,
              likeCount: 0,
              commentCount: 0,
              onComment: () {},
              onShare: () {},
            ),
          ),
        ),
      ),
    );

    expect(find.byIcon(Icons.favorite_border), findsOneWidget);

    await tester.tap(find.byIcon(Icons.favorite_border));
    await tester.pumpAndSettle();

    expect(find.byIcon(Icons.favorite), findsOneWidget);
    expect(find.bySemanticsLabel('Batal suka, 1'), findsOneWidget);
  });
}
