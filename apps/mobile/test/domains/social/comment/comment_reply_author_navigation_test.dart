// REPLY AUTHOR PROFILE NAVIGATION CONTRACT.
//
// A reply's avatar and username must open the profile of the reply's AUTHOR,
// using the same canonical mechanism as a top-level comment (the author InkWell
// in CommentCard → DiscussionScreen onAuthorTap → `context.push('/user/$id')`).
//
// Locks:
//   * reply avatar tap navigates to the reply author's profile;
//   * reply username tap navigates to the reply author's profile;
//   * the id passed to navigation is the reply AUTHOR id — never the comment,
//     parent, or post id;
//   * the tap does not open the three-dot menu or start a reply;
//   * top-level comment author navigation does not regress;
//   * a redacted author is never navigated to (existing lifecycle contract).
//
// Harness: real DiscussionScreen + real CommentNotifier over a fake
// CommentRepository, under a real GoRouter so the pushed location is observed.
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
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/widgets/profile_avatar.dart';

const String _postId = 'content-nav-1';
const String _me = 'viewer-me';

// Reply thread: distinct author / comment / parent / post ids so the navigation
// target can only be satisfied by the AUTHOR id.
const String _parentId = 'comment-parent-nav';
const String _parentBody = 'Komentar induk';
const String _parentAuthorId = 'parent-author-nav';
const String _parentUsername = 'parentauthor';

const String _replyId = 'comment-reply-nav';
const String _replyBody = 'Balasan yang dinavigasi';
const String _replyAuthorId = 'reply-author-nav';
const String _replyUsername = 'replyauthor';

const String _replyUsernameLabel = '@$_replyUsername';

Comment _parentComment() => Comment(
  id: _parentId,
  authorId: _parentAuthorId,
  postId: _postId,
  authorUsername: _parentUsername,
  body: _parentBody,
  type: 'normal',
  createdAt: DateTime.utc(2026, 6, 1),
);

Comment _replyComment({
  ContentLifecycle authorLifecycle = ContentLifecycle.active,
}) => Comment(
  id: _replyId,
  authorId: _replyAuthorId,
  postId: _postId,
  authorUsername: _replyUsername,
  body: _replyBody,
  type: 'normal',
  parentId: _parentId,
  createdAt: DateTime.utc(2026, 6, 2),
  authorLifecycle: authorLifecycle,
);

List<Comment> _threadSeed({
  ContentLifecycle replyLifecycle = ContentLifecycle.active,
}) => [_parentComment(), _replyComment(authorLifecycle: replyLifecycle)];

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

class _NavCommentRepository implements CommentRepository {
  List<Comment> seededComments = _threadSeed();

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
      Result.error('nav flow gate: content payload not seeded');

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

// ---------------------------------------------------------------------------
// Harness — real DiscussionScreen under a real GoRouter
// ---------------------------------------------------------------------------

/// Records the `:userId` of every pushed profile route.
class _ProfileVisit {
  String? userId;
}

Future<
  ({
    ProviderContainer container,
    _NavCommentRepository comments,
    _ProfileVisit visit,
  })
>
_pumpRouted(WidgetTester tester, {List<Comment>? seed}) async {
  final comments = _NavCommentRepository();
  if (seed != null) comments.seededComments = seed;
  final visit = _ProfileVisit();

  final router = GoRouter(
    initialLocation: '/',
    routes: [
      GoRoute(
        path: '/',
        builder: (context, state) => const DiscussionScreen(postId: _postId),
      ),
      GoRoute(
        path: RoutePaths.userProfile, // '/user/:userId'
        builder: (context, state) {
          final userId = state.pathParameters['userId'];
          visit.userId = userId;
          return Scaffold(body: Text('PROFILE:$userId'));
        },
      ),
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
        locale: const Locale('id'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        routerConfig: router,
        theme: AppTheme.lightTheme,
      ),
    ),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 50));

  final container = ProviderScope.containerOf(
    tester.element(find.byType(DiscussionScreen)),
    listen: false,
  );
  return (container: container, comments: comments, visit: visit);
}

Finder _cardContaining(String bodyText) => find
    .ancestor(of: find.text(bodyText), matching: find.byType(CommentCard))
    .first;

Finder _avatarForRow(String bodyText) => find.descendant(
  of: _cardContaining(bodyText),
  matching: find.byType(ProfileAvatar),
);

void main() {
  testWidgets('reply avatar opens the reply author profile', (tester) async {
    final h = await _pumpRouted(tester);

    await tester.tap(_avatarForRow(_replyBody));
    await tester.pumpAndSettle();

    expect(
      h.visit.userId,
      _replyAuthorId,
      reason: 'the pushed id must be the reply AUTHOR id',
    );
    expect(find.text('PROFILE:$_replyAuthorId'), findsOneWidget);
  });

  testWidgets('reply username opens the same reply author profile', (
    tester,
  ) async {
    final h = await _pumpRouted(tester);

    await tester.tap(find.text(_replyUsernameLabel));
    await tester.pumpAndSettle();

    expect(h.visit.userId, _replyAuthorId);
    expect(find.text('PROFILE:$_replyAuthorId'), findsOneWidget);
  });

  testWidgets('navigation carries the author id, not comment/parent/post id', (
    tester,
  ) async {
    final h = await _pumpRouted(tester);

    await tester.tap(_avatarForRow(_replyBody));
    await tester.pumpAndSettle();

    expect(h.visit.userId, isNot(_replyId));
    expect(h.visit.userId, isNot(_parentId));
    expect(h.visit.userId, isNot(_postId));
    expect(h.visit.userId, _replyAuthorId);
  });

  testWidgets('reply author tap does not open the menu or start a reply', (
    tester,
  ) async {
    await _pumpRouted(tester);

    await tester.tap(_avatarForRow(_replyBody));
    // A no-op push settles; the DiscussionScreen stays under the pushed route.
    await tester.pumpAndSettle();

    // The pushed profile page is on top — the reply's own menu never opened.
    expect(find.byType(PopupMenuItem<String>), findsNothing);
    expect(find.text('Report'), findsNothing);
    expect(find.text('Hapus'), findsNothing);
  });

  testWidgets('top-level author navigation does not regress', (tester) async {
    final h = await _pumpRouted(tester);

    await tester.tap(_avatarForRow(_parentBody));
    await tester.pumpAndSettle();

    expect(h.visit.userId, _parentAuthorId);
    expect(find.text('PROFILE:$_parentAuthorId'), findsOneWidget);
  });

  testWidgets('redacted reply author is never navigated to', (tester) async {
    final h = await _pumpRouted(
      tester,
      seed: _threadSeed(replyLifecycle: ContentLifecycle.unavailable),
    );

    // The reply text still renders, but its identity is redacted.
    expect(find.text(_replyBody), findsOneWidget);
    await tester.tap(_avatarForRow(_replyBody));
    await tester.pumpAndSettle();

    expect(
      h.visit.userId,
      isNull,
      reason: 'a degraded author must not open any profile',
    );
    expect(find.text('PROFILE:$_replyAuthorId'), findsNothing);
  });

  // -------------------------------------------------------------------------
  // Widget boundary: a reply author tap fires ONLY onAuthorTap — never the
  // reply action, never the three-dot menu (which co-resides in the header).
  // -------------------------------------------------------------------------

  group('CommentCard reply author affordances', () {
    Widget wrap(Widget child) => ProviderScope(
      overrides: [
        likeRepositoryProvider.overrideWithValue(_FakeLikeRepository()),
      ],
      child: MaterialApp(
        locale: const Locale('id'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        theme: AppTheme.lightTheme,
        home: Scaffold(body: child),
      ),
    );

    CommentCard replyCard({
      required VoidCallback onAuthor,
      required VoidCallback onReply,
    }) => CommentCard(
      comment: _replyComment(),
      userName: _replyUsernameLabel,
      userId: _replyAuthorId,
      currentUserId: _me,
      isReply: true,
      onAuthorTap: (_) => onAuthor(),
      onReply: onReply,
    );

    testWidgets('avatar tap fires onAuthorTap only', (tester) async {
      var author = 0;
      var reply = 0;
      await tester.pumpWidget(
        wrap(replyCard(onAuthor: () => author++, onReply: () => reply++)),
      );
      await tester.pump();

      await tester.tap(find.byType(ProfileAvatar));
      await tester.pumpAndSettle();

      expect(author, 1);
      expect(reply, 0);
      expect(
        find.text('Report'),
        findsNothing,
        reason: 'menu must stay closed',
      );
      expect(find.text('Hapus'), findsNothing);
    });

    testWidgets('username tap fires onAuthorTap only', (tester) async {
      var author = 0;
      var reply = 0;
      await tester.pumpWidget(
        wrap(replyCard(onAuthor: () => author++, onReply: () => reply++)),
      );
      await tester.pump();

      await tester.tap(find.text(_replyUsernameLabel));
      await tester.pumpAndSettle();

      expect(author, 1);
      expect(reply, 0);
      expect(find.text('Report'), findsNothing);
    });
  });
}
