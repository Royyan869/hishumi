// COMMENT / REPLY REPORT NAVIGATION CONTRACT.
//
// Proves the Report action on a comment is a REAL navigation into the single
// canonical report route (`/report?type=comment&id=<target>`), not a dead
// menu item:
//
//   * tapping Report on a SHORT-bodied comment never throws (the old
//     `substring(0, 100)` RangeError) and navigates;
//   * a top-level comment reports `subject_type=comment` with its OWN id;
//   * a reply reports the REPLY id — never the parent id;
//   * an empty/null body falls back to the `Comment` label without throwing;
//   * a long body is safely clamped to 100 characters.
//
// Harness: real DiscussionScreen / real CommentCard under a real GoRouter so
// the pushed `/report` location (path + query) is observed.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/domain/repositories/comment_repository.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_providers.dart';
import 'package:hishumi/domains/social/comment/presentation/screens/discussion_screen.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/comment_card.dart';
import 'package:hishumi/domains/social/post/data/post_providers.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/post/domain/repositories/post_repository.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';
import 'package:hishumi/domains/social/like/domain/repositories/like_repository.dart';
import 'package:hishumi/domains/social/like/presentation/providers/like_notifier.dart';
import 'package:hishumi/generated/app_localizations.dart';

const String _postId = 'content-report-1';
const String _me = 'viewer-me';

const String _parentId = 'comment-parent-report';
const String _parentBody = 'Komentar pendek';
const String _parentAuthorId = 'parent-author-report';

const String _replyId = 'comment-reply-report';
const String _replyBody = 'Balasan pendek';
const String _replyAuthorId = 'reply-author-report';

Comment _parentComment() => Comment(
  id: _parentId,
  authorId: _parentAuthorId,
  postId: _postId,
  authorUsername: 'parentauthor',
  body: _parentBody,
  type: 'normal',
  createdAt: DateTime.utc(2026, 6, 1),
);

Comment _replyComment() => Comment(
  id: _replyId,
  authorId: _replyAuthorId,
  postId: _postId,
  authorUsername: 'replyauthor',
  body: _replyBody,
  type: 'normal',
  parentId: _parentId,
  createdAt: DateTime.utc(2026, 6, 2),
);

class _ReportVisit {
  Uri? uri;
}

class _NavCommentRepository implements CommentRepository {
  _NavCommentRepository(this.seededComments);

  List<Comment> seededComments;

  @override
  Future<Result<CommentPage>> getComments({
    required String targetId,
    required CommentTargetType targetType,
    String? cursor,
    int limit = 20,
  }) async {
    return Result.success(CommentPage(comments: seededComments));
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _NoopPostRepository implements PostRepository {
  @override
  Future<Result<Post>> getPostById(String postId) async =>
      Result.error('report nav flow gate: content payload not seeded');

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeLikeRepository implements LikeRepository {
  @override
  Future<Result<bool>> toggleLike({
    required String targetId,
    required LikeTargetType targetType,
    required String userId,
  }) async => Result.success(true);

  @override
  Future<Result<LikeToggleOutcome>> toggleCommentLike({
    required String targetId,
    required LikeTargetType targetType,
    required String userId,
  }) async =>
      Result.success(const LikeToggleOutcome(liked: true, count: 1));
}

class _FakeAuthController extends AuthController {
  @override
  AuthState build() =>
      AuthState.authenticated(_viewerUser(), emailVerified: true);
}

AuthUser _viewerUser() => AuthUser(
  id: _me,
  createdAt: DateTime(2025),
  updatedAt: DateTime(2025),
  email: 'me@test.com',
  username: 'viewer',
  isEmailVerified: true,
  roles: const <UserRole>[UserRole.user],
  provider: AuthProvider.email,
);

GoRoute _reportRoute(_ReportVisit visit) => GoRoute(
  path: RoutePaths.report,
  builder: (context, state) {
    visit.uri = state.uri;
    return const Scaffold(body: Text('REPORT'));
  },
);

Future<_ReportVisit> _pumpDiscussion(
  WidgetTester tester, {
  required List<Comment> seed,
}) async {
  final visit = _ReportVisit();
  final comments = _NavCommentRepository(seed);

  final router = GoRouter(
    initialLocation: '/',
    routes: [
      GoRoute(
        path: '/',
        builder: (context, state) => const DiscussionScreen(postId: _postId),
      ),
      _reportRoute(visit),
    ],
  );

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        commentRepositoryProvider.overrideWithValue(comments),
        postRepositoryProvider.overrideWithValue(_NoopPostRepository()),
        likeRepositoryProvider.overrideWithValue(_FakeLikeRepository()),
        authControllerProvider.overrideWith(() => _FakeAuthController()),
      ],
      child: MaterialApp.router(
        routerConfig: router,
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
      ),
    ),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 50));
  return visit;
}

Future<_ReportVisit> _pumpCard(WidgetTester tester, Comment comment) async {
  final visit = _ReportVisit();
  final router = GoRouter(
    initialLocation: '/',
    routes: [
      GoRoute(
        path: '/',
        builder: (context, state) => Scaffold(
          body: CommentCard(
            comment: comment,
            userName: '@someone',
            userId: comment.authorId,
            currentUserId: _me,
          ),
        ),
      ),
      _reportRoute(visit),
    ],
  );

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        likeRepositoryProvider.overrideWithValue(_FakeLikeRepository()),
      ],
      child: MaterialApp.router(
        routerConfig: router,
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
      ),
    ),
  );
  await tester.pumpAndSettle();
  return visit;
}

Future<void> _tapReportInCard(WidgetTester tester, Finder card) async {
  await tester.tap(
    find.descendant(of: card, matching: find.byIcon(Icons.more_vert)),
  );
  await tester.pumpAndSettle();
  await tester.tap(find.text('Report'));
  await tester.pumpAndSettle();
}

Finder _cardWithBody(String body) => find
    .ancestor(of: find.text(body), matching: find.byType(CommentCard))
    .first;

void main() {
  testWidgets('short top-level comment reports subject_type=comment + own id, '
      'with no exception', (tester) async {
    final visit = await _pumpDiscussion(
      tester,
      seed: [_parentComment(), _replyComment()],
    );

    await _tapReportInCard(tester, _cardWithBody(_parentBody));

    expect(tester.takeException(), isNull, reason: 'short body must not throw');
    expect(visit.uri, isNotNull, reason: 'Report must navigate');
    expect(visit.uri!.path, RoutePaths.report);
    expect(visit.uri!.queryParameters['type'], 'comment');
    expect(visit.uri!.queryParameters['id'], _parentId);
    expect(visit.uri!.queryParameters['title'], _parentBody);
  });

  testWidgets('reply reports the REPLY id — never the parent id', (
    tester,
  ) async {
    final visit = await _pumpDiscussion(
      tester,
      seed: [_parentComment(), _replyComment()],
    );

    await _tapReportInCard(tester, _cardWithBody(_replyBody));

    expect(visit.uri, isNotNull);
    expect(visit.uri!.queryParameters['type'], 'comment');
    expect(visit.uri!.queryParameters['id'], _replyId);
    expect(visit.uri!.queryParameters['id'], isNot(_parentId));
  });

  testWidgets('empty-body comment falls back to the Comment label', (
    tester,
  ) async {
    final empty = Comment(
      id: 'comment-empty-report',
      authorId: _parentAuthorId,
      postId: _postId,
      authorUsername: 'parentauthor',
      body: '',
      type: 'normal',
      createdAt: DateTime.utc(2026, 6, 1),
    );
    final visit = await _pumpCard(tester, empty);
    final card = find.byType(CommentCard);

    await _tapReportInCard(tester, card);

    expect(tester.takeException(), isNull);
    expect(visit.uri!.queryParameters['id'], 'comment-empty-report');
    expect(visit.uri!.queryParameters['title'], 'Comment');
  });

  testWidgets('null-body comment falls back to the Comment label', (
    tester,
  ) async {
    final nullBody = Comment(
      id: 'comment-null-report',
      authorId: _parentAuthorId,
      postId: _postId,
      authorUsername: 'parentauthor',
      type: 'normal',
      createdAt: DateTime.utc(2026, 6, 1),
    );
    final visit = await _pumpCard(tester, nullBody);

    await _tapReportInCard(tester, find.byType(CommentCard));

    expect(tester.takeException(), isNull);
    expect(visit.uri!.queryParameters['id'], 'comment-null-report');
    expect(visit.uri!.queryParameters['title'], 'Comment');
  });

  testWidgets('long body is clamped to 100 characters without throwing', (
    tester,
  ) async {
    final longBody = Comment(
      id: 'comment-long-report',
      authorId: _parentAuthorId,
      postId: _postId,
      authorUsername: 'parentauthor',
      body: 'L' * 250,
      type: 'normal',
      createdAt: DateTime.utc(2026, 6, 1),
    );
    final visit = await _pumpCard(tester, longBody);

    await _tapReportInCard(tester, find.byType(CommentCard));

    expect(tester.takeException(), isNull);
    expect(visit.uri!.queryParameters['id'], 'comment-long-report');
    expect(visit.uri!.queryParameters['title'], 'L' * 100);
  });
}
