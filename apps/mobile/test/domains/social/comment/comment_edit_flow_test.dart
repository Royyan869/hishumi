// COMMENT EDIT FLOW CONTRACT — real DiscussionScreen, real CommentNotifier.
//
// Locks the main-comment edit path end to end at the UI boundary and at the
// notifier boundary:
//   * own top-level comment shows the Edit menu; dialog is pre-filled with the
//     current body;
//   * saving sends the SAME comment id with the trimmed body and replaces the
//     row with the backend representation;
//   * invalid input (empty, or over the code-point limit) never fires a
//     request;
//   * a server failure keeps the old text and surfaces the backend message;
//   * cancel and an unchanged body never fire a request;
//   * a second dispatch while a request is in flight reuses the SAME request
//     (no duplicate PUT).
//
// The length contract is measured in Unicode code points on both mobile and
// backend, so a multibyte body of N code points is accepted at the limit.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/domain/repositories/comment_repository.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_notifier.dart'
    show commentProvider;
import 'package:hishumi/domains/social/comment/presentation/providers/comment_providers.dart';
import 'package:hishumi/domains/social/comment/presentation/screens/discussion_screen.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/comment_card.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/domains/social/post/post.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';
import 'package:hishumi/domains/social/like/domain/repositories/like_repository.dart';
import 'package:hishumi/domains/social/like/presentation/providers/like_notifier.dart';
import 'package:hishumi/generated/app_localizations.dart';

const String _postId = 'content-edit-1';
const String _commentId = 'comment-edit-1';
const String _commentBody = 'Komentar asli';
const String _me = 'me';

String _repeat(String unit, int times) =>
    List<String>.filled(times, unit).join();

Comment _seedComment({String body = _commentBody}) => Comment(
  id: _commentId,
  authorId: _me,
  postId: _postId,
  authorUsername: 'penulis',
  body: body,
  type: 'normal',
  createdAt: DateTime.utc(2026, 6, 1),
);

// Reply thread fixtures: parent (mine) + my reply + another user's sibling.
const String _parentId = 'comment-parent-edit';
const String _parentBody = 'Komentar induk';
const String _replyId = 'comment-reply-edit';
const String _replyBody = 'Balasan asli';
const String _siblingId = 'comment-reply-sibling';
const String _siblingBody = 'Balasan orang lain';
const String _other = 'other-user';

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

List<Comment> _threadSeed() => [
  _parentComment(),
  _replyComment(id: _replyId, authorId: _me, body: _replyBody),
  _replyComment(id: _siblingId, authorId: _other, body: _siblingBody),
];

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

class _EditCommentRepository implements CommentRepository {
  Completer<Result<Comment>>? updateGate;

  /// When non-null, returned verbatim; otherwise the repo echoes the row with
  /// the new body (the canonical backend representation).
  Result<Comment>? updateResult;

  int updateCalls = 0;
  final List<String> updatedIds = [];
  final List<String> updatedBodies = [];

  List<Comment> seededComments = [_seedComment()];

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
  Future<Result<Comment>> updateComment({
    required String commentId,
    required String body,
    List<MentionOccurrence> mentions = const [],
  }) async {
    updateCalls++;
    updatedIds.add(commentId);
    updatedBodies.add(body);
    final gate = updateGate;
    if (gate != null) return gate.future;
    final override = updateResult;
    if (override != null) return override;
    final base = seededComments.firstWhere((c) => c.id == commentId);
    return Result.success(base.copyWith(body: body));
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _NoopPostRepository implements PostRepository {
  @override
  Future<Result<Post>> getPostById(String postId) async =>
      Result.error('edit flow gate: content payload not seeded');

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
  username: 'penulis',
  isEmailVerified: true,
  roles: const <UserRole>[UserRole.user],
  provider: AuthProvider.email,
);

// ---------------------------------------------------------------------------
// Widget harness
// ---------------------------------------------------------------------------

Future<({ProviderContainer container, _EditCommentRepository comments})>
_pumpDiscussion(WidgetTester tester, {List<Comment>? seed}) async {
  final comments = _EditCommentRepository();
  if (seed != null) comments.seededComments = seed;

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        commentRepositoryProvider.overrideWithValue(comments),
        postRepositoryProvider.overrideWithValue(_NoopPostRepository()),
        likeRepositoryProvider.overrideWithValue(_FakeLikeRepository()),
        authControllerProvider.overrideWith(() => _FakeAuthController()),
      ],
      child: MaterialApp(
        locale: const Locale('id'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        theme: AppTheme.lightTheme,
        home: const DiscussionScreen(postId: _postId),
      ),
    ),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 50));

  final container = ProviderScope.containerOf(
    tester.element(find.byType(DiscussionScreen)),
    listen: false,
  );
  return (container: container, comments: comments);
}

Future<void> _openEditDialog(WidgetTester tester) async {
  await tester.tap(find.byIcon(Icons.more_vert));
  await tester.pumpAndSettle();
  await tester.tap(find.text('Ubah'));
  await tester.pumpAndSettle();
  expect(find.text('Edit Komentar'), findsOneWidget);
  // The canonical form header owns the title; the field keeps only the hint.
  // Scope to the dialog: the screen itself has a "Komentar" tab label.
  expect(
    find.descendant(of: find.byType(Dialog), matching: find.text('Komentar')),
    findsNothing,
  );
  expect(
    find.descendant(
      of: find.byType(Dialog),
      matching: find.text('Tulis komentar...'),
    ),
    findsOneWidget,
  );
}

TextField _dialogField(WidgetTester tester) => tester.widget<TextField>(
  find.descendant(of: find.byType(Dialog), matching: find.byType(TextField)),
);

FilledButton _saveButton(WidgetTester tester) =>
    tester.widget<FilledButton>(find.widgetWithText(FilledButton, 'Simpan'));

Finder _cardContaining(String bodyText) => find
    .ancestor(of: find.text(bodyText), matching: find.byType(CommentCard))
    .first;

Future<void> _openRowMenu(WidgetTester tester, String bodyText) async {
  await tester.tap(
    find.descendant(
      of: _cardContaining(bodyText),
      matching: find.byIcon(Icons.more_vert),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> _openEditForRow(WidgetTester tester, String bodyText) async {
  await _openRowMenu(tester, bodyText);
  await tester.tap(find.text('Ubah'));
  await tester.pumpAndSettle();
  expect(find.text('Edit Komentar'), findsOneWidget);
}

void main() {
  // -------------------------------------------------------------------------
  // Notifier-level contract (no widget).
  // -------------------------------------------------------------------------

  ProviderContainer newContainer(_EditCommentRepository repo) {
    final container = ProviderContainer(
      overrides: [commentRepositoryProvider.overrideWithValue(repo)],
    );
    addTearDown(container.dispose);
    // Keep the auto-dispose notifier alive across async gaps.
    final sub = container.listen(commentProvider, (_, _) {});
    addTearDown(sub.close);
    return container;
  }

  test('success replaces the row with the backend representation', () async {
    final repo = _EditCommentRepository();
    final container = newContainer(repo);
    final notifier = container.read(commentProvider.notifier);
    await notifier.loadComments(
      targetId: _postId,
      targetType: CommentTargetType.post,
    );

    final res = await notifier.updateComment(
      commentId: _commentId,
      body: ' baru ',
    );

    expect(res.isSuccess, isTrue);
    expect(repo.updateCalls, 1);
    expect(repo.updatedIds, [
      _commentId,
    ], reason: 'the main comment id is sent');
    expect(repo.updatedBodies, ['baru'], reason: 'the body is trimmed');
    expect(container.read(commentProvider).comments.first.body, 'baru');
  });

  test('empty input never fires a request', () async {
    final repo = _EditCommentRepository();
    final container = newContainer(repo);
    final notifier = container.read(commentProvider.notifier);

    final res = await notifier.updateComment(
      commentId: _commentId,
      body: '   ',
    );

    expect(res.isError, isTrue);
    expect(repo.updateCalls, 0);
  });

  test('length contract counts code points, not bytes', () async {
    final repo = _EditCommentRepository();
    final container = newContainer(repo);
    final notifier = container.read(commentProvider.notifier);

    final atLimit = _repeat('好', commentMaxBodyLength);
    final atLimitRes = await notifier.updateComment(
      commentId: _commentId,
      body: atLimit,
    );
    expect(
      atLimitRes.isSuccess,
      isTrue,
      reason: 'exactly $commentMaxBodyLength code points (6000 bytes) is valid',
    );
    expect(repo.updateCalls, 1);

    final overLimit = _repeat('好', commentMaxBodyLength + 1);
    final overLimitRes = await notifier.updateComment(
      commentId: _commentId,
      body: overLimit,
    );
    expect(overLimitRes.isError, isTrue);
    expect(
      repo.updateCalls,
      1,
      reason: 'one code point over the limit must not fire a request',
    );
  });

  test('a second dispatch while in flight reuses the same request', () async {
    final repo = _EditCommentRepository();
    final gate = Completer<Result<Comment>>();
    repo.updateGate = gate;
    final container = newContainer(repo);
    final notifier = container.read(commentProvider.notifier);
    await notifier.loadComments(
      targetId: _postId,
      targetType: CommentTargetType.post,
    );

    final first = notifier.updateComment(commentId: _commentId, body: 'satu');
    final second = notifier.updateComment(commentId: _commentId, body: 'dua');
    await Future<void>.delayed(Duration.zero);

    expect(repo.updateCalls, 1, reason: 'no duplicate PUT while in flight');

    gate.complete(Result.success(_seedComment(body: 'satu')));
    await Future.wait([first, second]);

    expect(repo.updateCalls, 1);
    expect(container.read(commentProvider).comments.first.body, 'satu');
  });

  test('server error keeps the existing text', () async {
    final repo = _EditCommentRepository();
    repo.updateResult = Result.error(
      'Server sedang bermasalah',
      code: 'INTERNAL_SERVER_ERROR',
      statusCode: 500,
    );
    final container = newContainer(repo);
    final notifier = container.read(commentProvider.notifier);
    await notifier.loadComments(
      targetId: _postId,
      targetType: CommentTargetType.post,
    );

    final res = await notifier.updateComment(
      commentId: _commentId,
      body: 'baru',
    );

    expect(res.isError, isTrue);
    expect(
      container.read(commentProvider).comments.first.body,
      _commentBody,
      reason: 'a failed edit must not mutate the row',
    );
  });

  // -------------------------------------------------------------------------
  // Widget-level contract (real DiscussionScreen + real CommentNotifier).
  // -------------------------------------------------------------------------

  testWidgets('dialog is pre-filled and saving updates the visible text', (
    tester,
  ) async {
    final h = await _pumpDiscussion(tester);

    await _openEditDialog(tester);
    expect(_dialogField(tester).controller!.text, _commentBody);

    await tester.enterText(
      find.descendant(
        of: find.byType(Dialog),
        matching: find.byType(TextField),
      ),
      'Komentar baru',
    );
    await tester.pump();
    await tester.tap(find.widgetWithText(FilledButton, 'Simpan'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.pumpAndSettle();

    expect(find.text('Komentar diperbarui'), findsOneWidget);
    expect(find.text('Komentar baru'), findsOneWidget);
    expect(find.text(_commentBody), findsNothing);
    expect(h.comments.updatedIds, [_commentId]);
  });

  testWidgets('cancel never fires a request and leaves the text intact', (
    tester,
  ) async {
    final h = await _pumpDiscussion(tester);

    await _openEditDialog(tester);
    await tester.tap(find.widgetWithText(TextButton, 'Batal'));
    await tester.pumpAndSettle();

    expect(h.comments.updateCalls, 0);
    expect(find.text(_commentBody), findsOneWidget);
    expect(find.text('Komentar diperbarui'), findsNothing);
  });

  testWidgets('unchanged body never fires a request', (tester) async {
    final h = await _pumpDiscussion(tester);

    await _openEditDialog(tester);
    await tester.tap(find.widgetWithText(FilledButton, 'Simpan'));
    await tester.pumpAndSettle();

    expect(h.comments.updateCalls, 0);
    expect(find.text(_commentBody), findsOneWidget);
  });

  testWidgets('empty text disables Simpan', (tester) async {
    await _pumpDiscussion(tester);

    await _openEditDialog(tester);
    await tester.enterText(
      find.descendant(
        of: find.byType(Dialog),
        matching: find.byType(TextField),
      ),
      '',
    );
    await tester.pump();

    expect(_saveButton(tester).onPressed, isNull);
  });

  testWidgets('server failure keeps the old text and shows feedback', (
    tester,
  ) async {
    final h = await _pumpDiscussion(tester);
    h.comments.updateResult = Result.error(
      'Server sedang bermasalah',
      code: 'INTERNAL_SERVER_ERROR',
      statusCode: 500,
    );

    await _openEditDialog(tester);
    await tester.enterText(
      find.descendant(
        of: find.byType(Dialog),
        matching: find.byType(TextField),
      ),
      'Perubahan gagal',
    );
    await tester.pump();
    await tester.tap(find.widgetWithText(FilledButton, 'Simpan'));
    await tester.pump();
    await tester.pumpAndSettle();

    expect(find.text('Server sedang bermasalah'), findsOneWidget);
    expect(find.text(_commentBody), findsOneWidget);
  });

  // -------------------------------------------------------------------------
  // A3 retry contract: invalid input and server errors must release the slot.
  // -------------------------------------------------------------------------

  test('an invalid attempt does not lock out the next valid edit', () async {
    final repo = _EditCommentRepository();
    final container = newContainer(repo);
    final notifier = container.read(commentProvider.notifier);
    await notifier.loadComments(
      targetId: _postId,
      targetType: CommentTargetType.post,
    );

    final invalid = await notifier.updateComment(
      commentId: _commentId,
      body: '   ',
    );
    expect(invalid.isError, isTrue);
    expect(repo.updateCalls, 0);

    final valid = await notifier.updateComment(
      commentId: _commentId,
      body: 'baru',
    );
    expect(valid.isSuccess, isTrue);
    expect(
      repo.updateCalls,
      1,
      reason: 'an earlier invalid body must not stick in the in-flight slot',
    );
  });

  test('a server failure releases the slot so the user can retry', () async {
    final repo = _EditCommentRepository();
    repo.updateResult = Result.error(
      'boom',
      code: 'INTERNAL_SERVER_ERROR',
      statusCode: 500,
    );
    final container = newContainer(repo);
    final notifier = container.read(commentProvider.notifier);
    await notifier.loadComments(
      targetId: _postId,
      targetType: CommentTargetType.post,
    );

    final failed = await notifier.updateComment(
      commentId: _commentId,
      body: 'x',
    );
    expect(failed.isError, isTrue);
    expect(repo.updateCalls, 1);

    repo.updateResult = null; // next call echoes success
    final retried = await notifier.updateComment(
      commentId: _commentId,
      body: 'y',
    );
    expect(retried.isSuccess, isTrue);
    expect(
      repo.updateCalls,
      2,
      reason: 'a failed edit must release the in-flight slot for a retry',
    );
  });

  // -------------------------------------------------------------------------
  // Reply edit — same generic path, reply ids, parent + sibling intact.
  // -------------------------------------------------------------------------

  test(
    'success replaces only the edited reply; parent and sibling intact',
    () async {
      final repo = _EditCommentRepository();
      repo.seededComments = _threadSeed();
      final container = newContainer(repo);
      final notifier = container.read(commentProvider.notifier);
      await notifier.loadComments(
        targetId: _postId,
        targetType: CommentTargetType.post,
      );

      final res = await notifier.updateComment(
        commentId: _replyId,
        body: 'balasan baru',
      );

      expect(res.isSuccess, isTrue);
      expect(repo.updatedIds, [
        _replyId,
      ], reason: 'the reply id is sent, never the parent id');
      final comments = container.read(commentProvider).comments;
      String bodyOf(String id) => comments.firstWhere((c) => c.id == id).body!;
      expect(bodyOf(_replyId), 'balasan baru');
      expect(bodyOf(_parentId), _parentBody);
      expect(bodyOf(_siblingId), _siblingBody);
    },
  );

  testWidgets('own reply menu shows Edit and Hapus, never Report', (
    tester,
  ) async {
    await _pumpDiscussion(tester, seed: _threadSeed());

    await _openRowMenu(tester, _replyBody);
    expect(find.text('Ubah'), findsOneWidget);
    expect(find.text('Hapus'), findsOneWidget);
    expect(find.text('Laporkan'), findsNothing);

    await tester.tapAt(const Offset(8, 8));
    await tester.pumpAndSettle();
  });

  testWidgets("other's reply menu has no Edit and no Hapus", (tester) async {
    await _pumpDiscussion(tester, seed: _threadSeed());

    await _openRowMenu(tester, _siblingBody);
    expect(find.text('Ubah'), findsNothing);
    expect(find.text('Hapus'), findsNothing);
    expect(find.text('Laporkan'), findsOneWidget);

    await tester.tapAt(const Offset(8, 8));
    await tester.pumpAndSettle();
  });

  testWidgets('reply dialog is pre-filled; save sends the reply id', (
    tester,
  ) async {
    final h = await _pumpDiscussion(tester, seed: _threadSeed());

    await _openEditForRow(tester, _replyBody);
    expect(_dialogField(tester).controller!.text, _replyBody);

    await tester.enterText(
      find.descendant(
        of: find.byType(Dialog),
        matching: find.byType(TextField),
      ),
      'balasan baru',
    );
    await tester.pump();
    await tester.tap(find.widgetWithText(FilledButton, 'Simpan'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    await tester.pumpAndSettle();

    expect(find.text('Komentar diperbarui'), findsOneWidget);
    expect(find.text('balasan baru'), findsOneWidget);
    expect(find.text(_replyBody), findsNothing);
    expect(h.comments.updatedIds, [_replyId]);
    expect(find.text(_parentBody), findsOneWidget);
    expect(find.text(_siblingBody), findsOneWidget);
  });

  testWidgets('reply cancel never fires a request', (tester) async {
    final h = await _pumpDiscussion(tester, seed: _threadSeed());

    await _openEditForRow(tester, _replyBody);
    await tester.tap(find.widgetWithText(TextButton, 'Batal'));
    await tester.pumpAndSettle();

    expect(h.comments.updateCalls, 0);
    expect(find.text(_replyBody), findsOneWidget);
  });

  testWidgets('reply server failure keeps the old text', (tester) async {
    final h = await _pumpDiscussion(tester, seed: _threadSeed());
    h.comments.updateResult = Result.error(
      'Server sedang bermasalah',
      code: 'INTERNAL_SERVER_ERROR',
      statusCode: 500,
    );

    await _openEditForRow(tester, _replyBody);
    await tester.enterText(
      find.descendant(
        of: find.byType(Dialog),
        matching: find.byType(TextField),
      ),
      'perubahan gagal',
    );
    await tester.pump();
    await tester.tap(find.widgetWithText(FilledButton, 'Simpan'));
    await tester.pump();
    await tester.pumpAndSettle();

    expect(find.text('Server sedang bermasalah'), findsOneWidget);
    expect(find.text(_replyBody), findsOneWidget);
    expect(find.text(_parentBody), findsOneWidget);
    expect(find.text(_siblingBody), findsOneWidget);
  });
}
