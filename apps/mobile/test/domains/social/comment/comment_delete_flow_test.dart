// COMMENT DELETE FLOW CONTRACT — real DiscussionScreen, real CommentNotifier.
//
// Locks the fixed main-comment AND reply delete path end to end at the UI
// boundary:
//   * success removes the row and shows the canonical success snackbar;
//   * the content-detail comment count authority is re-fetched through
//     PostDetail.fetchPost after a successful delete (never invalidated);
//   * cancel never fires a request;
//   * a server denial (FORBIDDEN / NOT_FOUND) keeps the row on screen and
//     maps the machine-readable code to Indonesian copy — never the raw
//     backend message, never a generic "Gagal menghapus";
//   * while a delete is in flight the row's menu is disabled.
//
// Reply specifics (generic delete path, reply ids only):
//   * own reply menu = Edit + Hapus; other's reply menu = Report without
//     Hapus/Edit — composed by CommentCard, one canonical vertical menu;
//   * confirm fires the SAME generic delete with the REPLY id, never the
//     parent id;
//   * success removes only that reply from the grouping; the parent and the
//     sibling reply stay; top-level rows are untouched (top-level count is
//     the backend authority — proven in the wire integration test);
//   * failure keeps the reply and re-enables its menu.
//
// Harness: real CommentNotifier + real CommentState over a fake
// CommentRepository; DiscussionScreen is pumped exactly as in production.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/domain/repositories/comment_repository.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_providers.dart';
import 'package:hishumi/domains/social/comment/presentation/screens/discussion_screen.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/comment_card.dart';
import 'package:hishumi/domains/social/post/data/post_providers.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_notifier.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';
import 'package:hishumi/domains/social/like/domain/repositories/like_repository.dart';
import 'package:hishumi/domains/social/like/presentation/providers/like_notifier.dart';
import 'package:hishumi/generated/app_localizations.dart';

const String _postId = 'content-delete-1';
const String _commentId = 'comment-delete-1';
const String _commentBody = 'Komentar yang akan dihapus';
const String _me = 'me';

// Reply thread fixtures: parent + own reply + other's reply.
const String _parentId = 'comment-parent-del';
const String _parentBody = 'Komentar induk';
const String _replyOwnId = 'comment-reply-own';
const String _replyOwnBody = 'Balasan milik sendiri';
const String _replyOtherId = 'comment-reply-other';
const String _replyOtherBody = 'Balasan milik orang lain';

Comment _parentComment() => Comment(
  id: _parentId,
  authorId: _me,
  postId: _postId,
  authorUsername: 'penulis',
  body: _parentBody,
  type: 'normal',
  createdAt: DateTime.utc(2026, 6, 1),
);

Comment _replyComment({
  required String id,
  required String authorId,
  required String body,
}) => Comment(
  id: id,
  authorId: authorId,
  postId: _postId,
  authorUsername: authorId == _me ? 'penulis' : 'lain',
  body: body,
  type: 'normal',
  parentId: _parentId,
  createdAt: DateTime.utc(2026, 6, 2),
);

List<Comment> _replyThreadSeed() => [
  _parentComment(),
  _replyComment(id: _replyOwnId, authorId: _me, body: _replyOwnBody),
  _replyComment(
    id: _replyOtherId,
    authorId: 'other-user',
    body: _replyOtherBody,
  ),
];

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

class _DeleteCommentRepository implements CommentRepository {
  Completer<Result<bool>>? deleteGate;
  Result<bool> deleteResult = Result.success(true);
  int deleteCalls = 0;
  final List<String> deletedIds = [];

  List<Comment> seededComments = [
    Comment(
      id: _commentId,
      authorId: _me,
      postId: _postId,
      authorUsername: 'penulis',
      body: _commentBody,
      type: 'normal',
      createdAt: DateTime.utc(2026, 6, 1),
    ),
  ];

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
  Future<Result<bool>> deleteComment(String commentId) async {
    deleteCalls++;
    deletedIds.add(commentId);
    final gate = deleteGate;
    if (gate != null) {
      return gate.future;
    }
    return deleteResult;
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _CountingPostRepository implements PostRepository {
  int getPostByIdCalls = 0;

  @override
  Future<Result<Post>> getPostById(String postId) async {
    getPostByIdCalls++;
    // The count-refresh assertion only needs the CALL to happen; the loaded
    // Post payload is irrelevant to this gate.
    return Result.error('delete flow gate: content payload not seeded');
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

class _FakeAuthController extends AuthController {
  _FakeAuthController() : super();

  @override
  AuthState build() =>
      AuthState.authenticated(_viewerUser(), emailVerified: true);
}

AuthUser _viewerUser() {
  return AuthUser(
    id: _me,
    createdAt: DateTime(2025),
    updatedAt: DateTime(2025),
    email: 'me@test.com',
    username: 'penulis',
    isEmailVerified: true,
    roles: const <UserRole>[UserRole.user],
    provider: AuthProvider.email,
  );
}

// ---------------------------------------------------------------------------
// Harness
// ---------------------------------------------------------------------------

Future<
  ({
    ProviderContainer container,
    _DeleteCommentRepository comments,
    _CountingPostRepository posts,
  })
>
_pumpDiscussion(WidgetTester tester, {List<Comment>? seed}) async {
  final comments = _DeleteCommentRepository();
  if (seed != null) comments.seededComments = seed;
  final posts = _CountingPostRepository();

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        commentRepositoryProvider.overrideWithValue(comments),
        postRepositoryProvider.overrideWithValue(posts),
        likeRepositoryProvider.overrideWithValue(_FakeLikeRepository()),
        authControllerProvider.overrideWith(() => _FakeAuthController()),
      ],
      child: MaterialApp(
        locale: const Locale('id'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        theme: AppTheme.lightTheme,
        home: DiscussionScreen(postId: _postId),
      ),
    ),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 50));

  final container = ProviderScope.containerOf(
    tester.element(find.byType(DiscussionScreen)),
    listen: false,
  );
  return (container: container, comments: comments, posts: posts);
}

Future<void> _openDeleteDialog(WidgetTester tester) async {
  await tester.tap(find.byIcon(Icons.more_vert));
  await tester.pumpAndSettle();
  await tester.tap(find.text('Hapus'));
  await tester.pumpAndSettle();
  expect(find.text('Hapus Komentar'), findsOneWidget);
}

PopupMenuButton<String> _menuButton(WidgetTester tester) {
  return tester.widget<PopupMenuButton<String>>(
    find.byType(PopupMenuButton<String>),
  );
}

// ---------------------------------------------------------------------------
// Reply-thread helpers: resolve the canonical menu INSIDE the CommentCard
// that renders the given body (parent and each reply own one menu).
// ---------------------------------------------------------------------------

Finder _cardContaining(String bodyText) => find
    .ancestor(of: find.text(bodyText), matching: find.byType(CommentCard))
    .first;

PopupMenuButton<String> _menuForRow(WidgetTester tester, String bodyText) {
  return tester.widget<PopupMenuButton<String>>(
    find.descendant(
      of: _cardContaining(bodyText),
      matching: find.byType(PopupMenuButton<String>),
    ),
  );
}

Future<void> _openRowMenu(WidgetTester tester, String bodyText) async {
  await tester.tap(
    find.descendant(
      of: _cardContaining(bodyText),
      matching: find.byIcon(Icons.more_vert),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> _openRowDeleteDialog(WidgetTester tester, String bodyText) async {
  await _openRowMenu(tester, bodyText);
  await tester.tap(find.text('Hapus'));
  await tester.pumpAndSettle();
  expect(find.text('Hapus Komentar'), findsOneWidget);
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

void main() {
  testWidgets('delete success removes the row and refreshes the count', (
    tester,
  ) async {
    final h = await _pumpDiscussion(tester);
    expect(find.text(_commentBody), findsOneWidget);

    // Keep the detail surface alive so the guarded refresh is allowed to run.
    final sub = h.container.listen(postDetailProvider, (_, _) {});
    addTearDown(sub.close);

    final baselineFetches = h.posts.getPostByIdCalls;

    await _openDeleteDialog(tester);
    await tester.tap(find.widgetWithText(ElevatedButton, 'Hapus'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.pumpAndSettle();

    expect(find.text('Komentar dihapus'), findsOneWidget);
    expect(find.text(_commentBody), findsNothing);
    expect(h.comments.deleteCalls, 1);
    expect(h.comments.deletedIds, [_commentId]);

    // The count authority lives on the detail surface: fetchPost ran once.
    expect(
      h.posts.getPostByIdCalls,
      baselineFetches + 1,
      reason: 'a successful delete must re-fetch the content detail count',
    );
  });

  testWidgets('cancel never fires a delete request', (tester) async {
    final h = await _pumpDiscussion(tester);

    await _openDeleteDialog(tester);
    await tester.tap(find.widgetWithText(TextButton, 'Batal'));
    await tester.pumpAndSettle();

    expect(h.comments.deleteCalls, 0);
    expect(find.text(_commentBody), findsOneWidget);
    expect(find.text('Komentar dihapus'), findsNothing);
  });

  testWidgets('FORBIDDEN denial keeps the row with Indonesian copy', (
    tester,
  ) async {
    final h = await _pumpDiscussion(tester);
    h.comments.deleteResult = Result.error(
      'Only the comment author can delete this comment',
      code: 'FORBIDDEN',
      statusCode: 403,
    );

    await _openDeleteDialog(tester);
    await tester.tap(find.widgetWithText(ElevatedButton, 'Hapus'));
    await tester.pump();
    await tester.pumpAndSettle();

    expect(
      find.text('Komentar hanya bisa dihapus oleh penulisnya'),
      findsOneWidget,
    );
    // The row stays, and its menu re-enables — the failure is actionable.
    expect(find.text(_commentBody), findsOneWidget);
    expect(_menuButton(tester).enabled, isTrue);
  });

  testWidgets('NOT_FOUND denial keeps the row with Indonesian copy', (
    tester,
  ) async {
    final h = await _pumpDiscussion(tester);
    h.comments.deleteResult = Result.error(
      'Comment not found',
      code: 'NOT_FOUND',
      statusCode: 404,
    );

    await _openDeleteDialog(tester);
    await tester.tap(find.widgetWithText(ElevatedButton, 'Hapus'));
    await tester.pump();
    await tester.pumpAndSettle();

    expect(find.text('Komentar tidak ditemukan'), findsOneWidget);
    expect(find.text(_commentBody), findsOneWidget);
  });

  testWidgets('menu is disabled while the delete is in flight', (tester) async {
    final h = await _pumpDiscussion(tester);
    final gate = Completer<Result<bool>>();
    h.comments.deleteGate = gate;

    await _openDeleteDialog(tester);
    await tester.tap(find.widgetWithText(ElevatedButton, 'Hapus'));
    await tester.pump();

    expect(h.comments.deleteCalls, 1);
    expect(
      _menuButton(tester).enabled,
      isFalse,
      reason: 'a delete in flight must disable the row menu',
    );

    gate.complete(Result.success(true));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.pumpAndSettle();

    expect(find.text(_commentBody), findsNothing);
    expect(find.text('Komentar dihapus'), findsOneWidget);
  });

  // -------------------------------------------------------------------------
  // Reply delete — same generic path, reply ids, parent + sibling intact.
  // -------------------------------------------------------------------------

  testWidgets('own reply menu shows Edit and Hapus, never Report', (
    tester,
  ) async {
    await _pumpDiscussion(tester, seed: _replyThreadSeed());

    await _openRowMenu(tester, _replyOwnBody);
    expect(find.text('Hapus'), findsOneWidget);
    expect(find.text('Ubah'), findsOneWidget);
    expect(find.text('Laporkan'), findsNothing);

    // Dismiss the popup so teardown is clean.
    await tester.tapAt(const Offset(8, 8));
    await tester.pumpAndSettle();
  });

  testWidgets("other's reply menu is Report without Hapus or Edit", (
    tester,
  ) async {
    await _pumpDiscussion(tester, seed: _replyThreadSeed());

    await _openRowMenu(tester, _replyOtherBody);
    expect(find.text('Laporkan'), findsOneWidget);
    expect(find.text('Hapus'), findsNothing);
    expect(find.text('Ubah'), findsNothing);

    await tester.tapAt(const Offset(8, 8));
    await tester.pumpAndSettle();
  });

  testWidgets('confirm fires the generic delete with the REPLY id', (
    tester,
  ) async {
    final h = await _pumpDiscussion(tester, seed: _replyThreadSeed());

    // Keep the detail surface alive so the guarded refresh is allowed to run
    // (same canonical gate as the top-level success test).
    final sub = h.container.listen(postDetailProvider, (_, _) {});
    addTearDown(sub.close);
    final baselineFetches = h.posts.getPostByIdCalls;

    await _openRowDeleteDialog(tester, _replyOwnBody);
    await tester.tap(find.widgetWithText(ElevatedButton, 'Hapus'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.pumpAndSettle();

    expect(h.comments.deleteCalls, 1);
    expect(
      h.comments.deletedIds,
      [_replyOwnId],
      reason: 'the request must carry the reply id, never the parent id',
    );
    // Top-level rows are untouched — the top-level count authority (backend
    // CountTopLevelCommentsByPost) cannot have changed; the detail refresh
    // still runs through the same canonical fetchPost path.
    expect(find.text(_parentBody), findsOneWidget);
    expect(h.posts.getPostByIdCalls, baselineFetches + 1);
  });

  testWidgets('success removes only that reply; parent and sibling stay', (
    tester,
  ) async {
    final h = await _pumpDiscussion(tester, seed: _replyThreadSeed());

    await _openRowDeleteDialog(tester, _replyOwnBody);
    await tester.tap(find.widgetWithText(ElevatedButton, 'Hapus'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.pumpAndSettle();

    expect(find.text('Komentar dihapus'), findsOneWidget);
    expect(find.text(_replyOwnBody), findsNothing);
    expect(find.text(_parentBody), findsOneWidget);
    expect(find.text(_replyOtherBody), findsOneWidget);
    expect(h.comments.deletedIds, [_replyOwnId]);
  });

  testWidgets('reply cancel never fires a request', (tester) async {
    final h = await _pumpDiscussion(tester, seed: _replyThreadSeed());

    await _openRowDeleteDialog(tester, _replyOwnBody);
    await tester.tap(find.widgetWithText(TextButton, 'Batal'));
    await tester.pumpAndSettle();

    expect(h.comments.deleteCalls, 0);
    expect(find.text(_replyOwnBody), findsOneWidget);
    expect(find.text('Komentar dihapus'), findsNothing);
  });

  testWidgets('reply FORBIDDEN keeps the row and re-enables its menu', (
    tester,
  ) async {
    final h = await _pumpDiscussion(tester, seed: _replyThreadSeed());
    h.comments.deleteResult = Result.error(
      'Only the comment author can delete this comment',
      code: 'FORBIDDEN',
      statusCode: 403,
    );

    await _openRowDeleteDialog(tester, _replyOwnBody);
    await tester.tap(find.widgetWithText(ElevatedButton, 'Hapus'));
    await tester.pump();
    await tester.pumpAndSettle();

    expect(
      find.text('Komentar hanya bisa dihapus oleh penulisnya'),
      findsOneWidget,
    );
    expect(find.text(_replyOwnBody), findsOneWidget);
    expect(find.text(_parentBody), findsOneWidget);
    expect(_menuForRow(tester, _replyOwnBody).enabled, isTrue);
  });

  testWidgets('reply menu is disabled while its delete is in flight', (
    tester,
  ) async {
    final h = await _pumpDiscussion(tester, seed: _replyThreadSeed());
    final gate = Completer<Result<bool>>();
    h.comments.deleteGate = gate;

    await _openRowDeleteDialog(tester, _replyOwnBody);
    await tester.tap(find.widgetWithText(ElevatedButton, 'Hapus'));
    await tester.pump();

    expect(h.comments.deleteCalls, 1);
    expect(
      _menuForRow(tester, _replyOwnBody).enabled,
      isFalse,
      reason: "the reply's own delete in flight must disable its menu",
    );

    gate.complete(Result.success(true));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.pumpAndSettle();

    expect(find.text(_replyOwnBody), findsNothing);
    expect(find.text('Komentar dihapus'), findsOneWidget);
    expect(find.text(_parentBody), findsOneWidget);
    expect(find.text(_replyOtherBody), findsOneWidget);
  });
}
