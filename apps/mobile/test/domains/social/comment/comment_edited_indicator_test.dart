// COMMENT "DIEDIT" INDICATOR CONTRACT.
//
// A comment (top-level or reply) whose body has been edited by its author shows
// a "Diedit" label directly under the body. The label is smaller than the body
// and uses the design system's secondary text role. The creation timestamp is
// unchanged, and unedited comments never show the label.
//
// Authority: Comment.editedAt (backend `edited_at`) — NOT updated_at, which the
// backend also mutates on soft-delete and moderation restore.
//
// Coverage:
//   * widget rendering: main/reply × edited/unedited, plus placement/scale and
//     the untouched creation timestamp;
//   * wire: CommentDto.fromJson + CommentMapper preserve `edited_at` (reload);
//   * flow: a successful edit immediately surfaces the indicator through the
//     real CommentNotifier + DiscussionScreen.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations_id.dart';
import 'package:hishumi/shared/presentation/labels/relative_time_labels.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/comment/data/dto/comment_dto.dart';
import 'package:hishumi/domains/social/comment/data/mappers/comment_mapper.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/domain/repositories/comment_repository.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_providers.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/domains/social/comment/presentation/screens/discussion_screen.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/comment_card.dart';
import 'package:hishumi/domains/social/post/data/post_providers.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/post/domain/repositories/post_repository.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';
import 'package:hishumi/domains/social/like/domain/repositories/like_repository.dart';
import 'package:hishumi/domains/social/like/presentation/providers/like_notifier.dart';
import 'package:hishumi/generated/app_localizations.dart';

const String _postId = 'content-edited-1';
const String _me = 'me';
const String _other = 'other-user';

Comment _comment({
  String id = 'comment-edited-1',
  String authorId = _me,
  String body = 'Isi komentar',
  String? parentId,
  DateTime? editedAt,
  DateTime? createdAt,
}) => Comment(
  id: id,
  authorId: authorId,
  postId: _postId,
  authorUsername: authorId == _me ? 'penulis' : 'lain',
  body: body,
  type: 'normal',
  parentId: parentId,
  createdAt: createdAt ?? DateTime.utc(2026, 6, 1),
  editedAt: editedAt,
);

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

class _EditedCommentRepository implements CommentRepository {
  List<Comment> seededComments = [_comment()];
  bool markEditedOnUpdate = true;

  @override
  Future<Result<CommentPage>> getComments({
    required String targetId,
    required CommentTargetType targetType,
    String? cursor,
    int limit = 20,
  }) async => Result.success(CommentPage(comments: seededComments));

  @override
  Future<Result<Comment>> updateComment({
    required String commentId,
    required String body,
    List<MentionOccurrence> mentions = const [],
  }) async {
    final base = seededComments.firstWhere((c) => c.id == commentId);
    return Result.success(
      base.copyWith(
        body: body,
        editedAt: markEditedOnUpdate ? DateTime.utc(2026, 6, 3) : null,
      ),
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _NoopPostRepository implements PostRepository {
  @override
  Future<Result<Post>> getPostById(String postId) async =>
      Result.error('edited flow gate: content payload not seeded');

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
// Harnesses
// ---------------------------------------------------------------------------

Widget _wrapCard(Widget child) => ProviderScope(
  overrides: [likeRepositoryProvider.overrideWithValue(_FakeLikeRepository())],
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(body: child),
  ),
);

Future<_EditedCommentRepository> _pumpDiscussion(
  WidgetTester tester, {
  required List<Comment> seed,
}) async {
  final comments = _EditedCommentRepository()..seededComments = seed;
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        commentRepositoryProvider.overrideWithValue(comments),
        postRepositoryProvider.overrideWithValue(_NoopPostRepository()),
        likeRepositoryProvider.overrideWithValue(_FakeLikeRepository()),
        authControllerProvider.overrideWith(() => _FakeAuthController()),
      ],
      child: MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const DiscussionScreen(postId: _postId),
      ),
    ),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 50));
  return comments;
}

void main() {
  // -------------------------------------------------------------------------
  // Widget rendering
  // -------------------------------------------------------------------------

  group('CommentCard "Diedit" indicator', () {
    testWidgets('unedited top-level comment shows no indicator', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrapCard(
          CommentCard(
            comment: _comment(),
            userName: '@penulis',
            userId: _me,
            currentUserId: _other,
          ),
        ),
      );
      await tester.pump();
      expect(find.text('Diedit'), findsNothing);
    });

    testWidgets('edited top-level comment shows the indicator', (tester) async {
      await tester.pumpWidget(
        _wrapCard(
          CommentCard(
            comment: _comment(editedAt: DateTime.utc(2026, 6, 3)),
            userName: '@penulis',
            userId: _me,
            currentUserId: _other,
          ),
        ),
      );
      await tester.pump();
      expect(find.text('Diedit'), findsOneWidget);
    });

    testWidgets('unedited reply shows no indicator', (tester) async {
      await tester.pumpWidget(
        _wrapCard(
          CommentCard(
            comment: _comment(id: 'reply', parentId: 'parent', body: 'Balasan'),
            userName: '@penulis',
            userId: _me,
            currentUserId: _other,
            isReply: true,
          ),
        ),
      );
      await tester.pump();
      expect(find.text('Diedit'), findsNothing);
    });

    testWidgets('edited reply shows the indicator (same rule as main)', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrapCard(
          CommentCard(
            comment: _comment(
              id: 'reply',
              parentId: 'parent',
              body: 'Balasan',
              editedAt: DateTime.utc(2026, 6, 3),
            ),
            userName: '@penulis',
            userId: _me,
            currentUserId: _other,
            isReply: true,
          ),
        ),
      );
      await tester.pump();
      expect(find.text('Diedit'), findsOneWidget);
    });

    testWidgets('indicator sits directly under the body and is smaller', (
      tester,
    ) async {
      const String body = 'Isi komentar yang diedit';
      await tester.pumpWidget(
        _wrapCard(
          CommentCard(
            comment: _comment(body: body, editedAt: DateTime.utc(2026, 6, 3)),
            userName: '@penulis',
            userId: _me,
            currentUserId: _other,
          ),
        ),
      );
      await tester.pump();

      final Rect bodyRect = tester.getRect(find.text(body));
      final Rect indicatorRect = tester.getRect(find.text('Diedit'));
      expect(
        indicatorRect.top,
        greaterThanOrEqualTo(bodyRect.bottom - 0.5),
        reason: 'the indicator must sit under the body text',
      );

      final Text indicator = tester.widget<Text>(find.text('Diedit'));
      final Text bodyText = tester
          .widgetList<Text>(find.byType(Text))
          .firstWhere(
            (widget) =>
                widget.textSpan?.toPlainText() == body || widget.data == body,
          );
      final double indicatorSize = indicator.style!.fontSize!;
      final double bodySize =
          (bodyText.style ?? bodyText.textSpan?.style)!.fontSize!;
      expect(
        indicatorSize,
        lessThan(bodySize),
        reason: 'the indicator must be smaller than the body text',
      );
    });

    testWidgets('creation timestamp is unchanged when the comment is edited', (
      tester,
    ) async {
      final DateTime createdAt = DateTime.utc(2026, 6, 1);
      final String expected = AppLocalizationsId().formatRelativeTime(
        createdAt,
      );
      await tester.pumpWidget(
        _wrapCard(
          CommentCard(
            comment: _comment(
              createdAt: createdAt,
              editedAt: DateTime.utc(2026, 6, 3),
            ),
            userName: '@penulis',
            userId: _me,
            currentUserId: _other,
          ),
        ),
      );
      await tester.pump();

      expect(find.text('Diedit'), findsOneWidget);
      expect(
        find.text(expected),
        findsOneWidget,
        reason: 'the creation timestamp must keep rendering as before',
      );
    });
  });

  // -------------------------------------------------------------------------
  // Wire contract: reload from API preserves the edit marker
  // -------------------------------------------------------------------------

  group('CommentDto / CommentMapper edited_at', () {
    Map<String, dynamic> baseJson() => {
      'id': 'c1',
      'target_id': _postId,
      'author_id': _me,
      'author_username': 'penulis',
      'type': 'normal',
      'body': 'Isi',
      'created_at': '2026-06-01T00:00:00Z',
    };

    test('absent edited_at → not edited after reload', () {
      final dto = CommentDto.fromJson(baseJson());
      final entity = CommentMapper.toEntity(dto);
      expect(dto.editedAt, isNull);
      expect(entity.isEdited, isFalse);
    });

    test('present edited_at → edited after reload', () {
      final dto = CommentDto.fromJson({
        ...baseJson(),
        'edited_at': '2026-06-03T00:00:00Z',
      });
      final entity = CommentMapper.toEntity(dto);
      expect(entity.editedAt, DateTime.utc(2026, 6, 3));
      expect(entity.isEdited, isTrue);
    });
  });

  // -------------------------------------------------------------------------
  // Flow: a successful edit immediately surfaces the indicator
  // -------------------------------------------------------------------------

  testWidgets('successful edit immediately shows "Diedit"', (tester) async {
    await _pumpDiscussion(tester, seed: [_comment(body: 'Komentar asli')]);
    expect(find.text('Diedit'), findsNothing);

    await tester.tap(find.byIcon(Icons.more_vert));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Ubah'));
    await tester.pumpAndSettle();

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

    expect(find.text('Komentar baru'), findsOneWidget);
    expect(find.text('Diedit'), findsOneWidget);
  });
}
