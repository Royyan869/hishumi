// ignore_for_file: use_null_aware_elements

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/auth/app_role.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/comment_card.dart';
import 'package:hishumi/domains/social/like/domain/entities/like.dart';
import 'package:hishumi/domains/social/like/domain/repositories/like_repository.dart';
import 'package:hishumi/domains/social/like/presentation/providers/like_notifier.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

/// LikeRepository fake driven by embedded engagement + controllable toggle.
///
/// `toggleCommentLike` returns the programmed [toggleOutcome] (or an error
/// when [toggleError] is set) so optimistic → reconcile → rollback paths are
/// deterministic. Call counts are tracked per comment id.
class _FakeLikeRepository implements LikeRepository {
  Result<LikeToggleOutcome> toggleOutcome = Result.success(
    const LikeToggleOutcome(liked: true, count: 1),
  );
  final Map<String, int> toggleCalls = {};
  Completer<void>? gate;

  void _record(String targetId) {
    toggleCalls[targetId] = (toggleCalls[targetId] ?? 0) + 1;
  }

  @override
  Future<Result<LikeToggleOutcome>> toggleCommentLike({
    required String targetId,
    required LikeTargetType targetType,
    required String userId,
  }) async {
    _record(targetId);
    if (gate != null) await gate!.future;
    return toggleOutcome;
  }

  @override
  Future<Result<bool>> toggleLike({
    required String targetId,
    required LikeTargetType targetType,
    required String userId,
  }) async {
    _record(targetId);
    return Result.success(true);
  }
}

class _FakeAuthController extends AuthController {
  @override
  AuthState build() => AuthState.authenticated(
    AuthUser(
      id: 'user-1',
      email: 'test@example.com',
      username: 'testuser',
      isEmailVerified: true,
      createdAt: DateTime.utc(2026, 1, 1),
      updatedAt: DateTime.utc(2026, 1, 1),
      roles: const [UserRole.user],
      provider: AuthProvider.email,
    ),
    emailVerified: true,
  );
}

class _UnauthController extends AuthController {
  @override
  AuthState build() => const AuthState.unauthenticated();
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

Comment _rootComment({
  String id = 'comment-root-1',
  CommentEngagement? engagement,
}) => Comment(
  id: id,
  authorId: 'author-1',
  postId: 'content-1',
  authorUsername: 'alice',
  body: 'Root comment body',
  type: 'normal',
  createdAt: DateTime(2026, 1, 1),
  engagement: engagement,
);

Comment _replyComment({
  String id = 'comment-reply-1',
  CommentEngagement? engagement,
}) => Comment(
  id: id,
  authorId: 'author-2',
  postId: 'content-1',
  authorUsername: 'bob',
  body: 'Reply body',
  type: 'normal',
  parentId: 'comment-root-1',
  createdAt: DateTime(2026, 1, 2),
  engagement: engagement,
);

Widget _buildApp({
  required LikeRepository likeRepo,
  AuthController? authController,
  required Widget child,
}) {
  return ProviderScope(
    overrides: [
      likeRepositoryProvider.overrideWithValue(likeRepo),
      authControllerProvider.overrideWith(
        () => authController ?? _FakeAuthController(),
      ),
    ],
    child: MaterialApp(
      locale: const Locale('id'),
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      home: Scaffold(body: child),
    ),
  );
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

void main() {
  late _FakeLikeRepository likeRepo;

  setUp(() {
    likeRepo = _FakeLikeRepository();
  });

  group('Comment engagement display (embedded source)', () {
    testWidgets(
      'top-level comment renders like count and reply count from engagement',
      (tester) async {
        await tester.pumpWidget(
          _buildApp(
            likeRepo: likeRepo,
            child: CommentCard(
              comment: _rootComment(
                engagement: const CommentEngagement(
                  likeCount: 3,
                  replyCount: 2,
                  isLiked: false,
                ),
              ),
              userName: '@alice',
              userId: 'author-1',
              currentUserId: 'user-1',
              onReply: () {},
            ),
          ),
        );
        await tester.pumpAndSettle();

        // Unfilled heart (not liked) + both counts visible.
        expect(find.byIcon(Icons.favorite_border), findsOneWidget);
        expect(find.text('3'), findsOneWidget);
        expect(find.text('2'), findsOneWidget);
        // Reply affordance present for top-level comment.
        expect(find.text('Balas'), findsOneWidget);
      },
    );

    testWidgets('liked top-level comment renders filled heart', (
      tester,
    ) async {
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          child: CommentCard(
            comment: _rootComment(
              engagement: const CommentEngagement(
                likeCount: 5,
                replyCount: 0,
                isLiked: true,
              ),
            ),
            userName: '@alice',
            userId: 'author-1',
            currentUserId: 'user-1',
            onReply: () {},
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byIcon(Icons.favorite), findsOneWidget);
      expect(find.text('5'), findsOneWidget);
      // Zero reply count hides the number but keeps icon + label.
      expect(find.text('0'), findsNothing);
      expect(find.text('Balas'), findsOneWidget);
    });

    testWidgets('zero counts hide numbers but keep icons', (tester) async {
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          child: CommentCard(
            comment: _rootComment(
              engagement: const CommentEngagement(
                likeCount: 0,
                replyCount: 0,
                isLiked: false,
              ),
            ),
            userName: '@alice',
            userId: 'author-1',
            currentUserId: 'user-1',
            onReply: () {},
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byIcon(Icons.favorite_border), findsOneWidget);
      expect(find.byIcon(Icons.reply), findsOneWidget);
      expect(find.text('0'), findsNothing);
      expect(find.text('Balas'), findsOneWidget);
    });

    testWidgets('null engagement renders icons without numbers', (
      tester,
    ) async {
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          child: CommentCard(
            comment: _rootComment(),
            userName: '@alice',
            userId: 'author-1',
            currentUserId: 'user-1',
            onReply: () {},
          ),
        ),
      );
      await tester.pumpAndSettle();

      // Authenticated: interactive affordances stay, numbers hidden.
      expect(find.byIcon(Icons.favorite_border), findsOneWidget);
      expect(find.text('Balas'), findsOneWidget);
      // No numeric count text anywhere in the action row.
      expect(
        find.descendant(
          of: find.ancestor(
            of: find.text('Balas'),
            matching: find.byType(Row),
          ),
          matching: find.byWidgetPredicate(
            (w) => w is Text && RegExp(r'^\d+$').hasMatch(w.data ?? ''),
          ),
        ),
        findsNothing,
      );
    });

    testWidgets('reply renders like count only, no reply count, no Balas', (
      tester,
    ) async {
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          child: CommentCard(
            comment: _replyComment(
              engagement: const CommentEngagement(
                likeCount: 2,
                replyCount: 0,
                isLiked: false,
              ),
            ),
            userName: '@bob',
            userId: 'author-2',
            currentUserId: 'user-1',
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byIcon(Icons.favorite_border), findsOneWidget);
      expect(find.text('2'), findsOneWidget);
      expect(find.text('Balas'), findsNothing);
      expect(find.text('0'), findsNothing);
    });

    testWidgets('reply with liked state shows filled heart', (tester) async {
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          child: CommentCard(
            comment: _replyComment(
              engagement: const CommentEngagement(
                likeCount: 1,
                replyCount: 0,
                isLiked: true,
              ),
            ),
            userName: '@bob',
            userId: 'author-2',
            currentUserId: 'user-1',
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byIcon(Icons.favorite), findsOneWidget);
      expect(find.text('1'), findsOneWidget);
      expect(find.text('Balas'), findsNothing);
    });

    testWidgets('liked comment and reply Like icons use the error red', (
      tester,
    ) async {
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          child: Column(
            children: [
              CommentCard(
                comment: _rootComment(
                  engagement: const CommentEngagement(
                    likeCount: 5,
                    replyCount: 0,
                    isLiked: true,
                  ),
                ),
                userName: '@alice',
                userId: 'author-1',
                currentUserId: 'user-1',
                onReply: () {},
              ),
              CommentCard(
                comment: _replyComment(
                  engagement: const CommentEngagement(
                    likeCount: 1,
                    replyCount: 0,
                    isLiked: true,
                  ),
                ),
                userName: '@bob',
                userId: 'author-2',
                currentUserId: 'user-1',
                isReply: true,
              ),
            ],
          ),
        ),
      );
      await tester.pumpAndSettle();

      final icons = tester
          .widgetList<Icon>(find.byIcon(Icons.favorite))
          .toList();
      expect(icons, hasLength(2));
      final scheme = Theme.of(
        tester.element(find.byIcon(Icons.favorite).first),
      ).colorScheme;
      for (final icon in icons) {
        expect(icon.color, scheme.error);
      }
      // Unliked affordance stays neutral.
      expect(find.byIcon(Icons.favorite_border), findsNothing);
    });

    testWidgets('anonymous sees read-only counts without tap affordance', (
      tester,
    ) async {
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          authController: _UnauthController(),
          child: CommentCard(
            comment: _rootComment(
              engagement: const CommentEngagement(
                likeCount: 5,
                replyCount: 1,
              ),
            ),
            userName: '@alice',
            userId: 'author-1',
            // currentUserId null → anonymous.
            onReply: () {},
          ),
        ),
      );
      await tester.pumpAndSettle();

      // Counts visible...
      expect(find.text('5'), findsOneWidget);
      expect(find.text('1'), findsOneWidget);
      // ...but no tap registered on the heart (no toggle dispatched).
      await tester.tap(find.byIcon(Icons.favorite_border));
      await tester.pump();
      expect(likeRepo.toggleCalls, isEmpty);
    });

    testWidgets('anonymous null engagement shows no like section', (
      tester,
    ) async {
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          authController: _UnauthController(),
          child: CommentCard(
            comment: _rootComment(),
            userName: '@alice',
            userId: 'author-1',
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byIcon(Icons.favorite), findsNothing);
      expect(find.byIcon(Icons.favorite_border), findsNothing);
    });

    testWidgets('root comment keeps like and Balas in one action row', (
      tester,
    ) async {
      var replyTapped = false;
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          child: CommentCard(
            comment: _rootComment(
              engagement: const CommentEngagement(
                likeCount: 3,
                replyCount: 2,
              ),
            ),
            userName: '@alice',
            userId: 'author-1',
            currentUserId: 'user-1',
            onReply: () => replyTapped = true,
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('@alice'), findsOneWidget);
      expect(find.text('Balas'), findsOneWidget);

      final reply = find.text('Balas');
      final heart = find.byIcon(Icons.favorite_border);
      final actionRow = find.ancestor(of: reply, matching: find.byType(Row));
      expect(actionRow, findsWidgets);
      expect(
        find.descendant(of: actionRow.at(1), matching: heart),
        findsOneWidget,
      );

      await tester.tap(reply);
      expect(replyTapped, isTrue);
    });
  });

  group('Comment like mutation (optimistic override)', () {
    testWidgets('like tap optimistically +1 then reconciles toggle count', (
      tester,
    ) async {
      likeRepo.toggleOutcome = Result.success(
        const LikeToggleOutcome(liked: true, count: 4),
      );
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          child: CommentCard(
            comment: _rootComment(
              engagement: const CommentEngagement(
                likeCount: 3,
                replyCount: 0,
                isLiked: false,
              ),
            ),
            userName: '@alice',
            userId: 'author-1',
            currentUserId: 'user-1',
            onReply: () {},
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('3'), findsOneWidget);

      await tester.tap(find.byIcon(Icons.favorite_border));
      // Optimistic frame: 3 + 1 before the toggle future completes.
      await tester.pump();
      expect(find.text('4'), findsOneWidget);
      expect(find.byIcon(Icons.favorite), findsOneWidget);

      await tester.pumpAndSettle();
      // Authoritative reconcile keeps server values.
      expect(find.text('4'), findsOneWidget);
      expect(likeRepo.toggleCalls['comment-root-1'], 1);
    });

    testWidgets('unlike tap optimistically -1 with floor at zero', (
      tester,
    ) async {
      likeRepo.toggleOutcome = Result.success(
        const LikeToggleOutcome(liked: false, count: 0),
      );
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          child: CommentCard(
            comment: _rootComment(
              engagement: const CommentEngagement(
                likeCount: 1,
                replyCount: 0,
                isLiked: true,
              ),
            ),
            userName: '@alice',
            userId: 'author-1',
            currentUserId: 'user-1',
            onReply: () {},
          ),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.favorite));
      await tester.pump();
      // 1 - 1 = 0 hides the number but keeps the icon.
      expect(find.text('1'), findsNothing);
      expect(find.byIcon(Icons.favorite_border), findsOneWidget);

      await tester.pumpAndSettle();
      expect(likeRepo.toggleCalls['comment-root-1'], 1);
    });

    testWidgets('failed toggle rolls back and shows feedback', (
      tester,
    ) async {
      likeRepo.toggleOutcome = Result.error('network down');
      likeRepo.gate = Completer<void>();
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          child: CommentCard(
            comment: _rootComment(
              engagement: const CommentEngagement(
                likeCount: 3,
                replyCount: 0,
                isLiked: false,
              ),
            ),
            userName: '@alice',
            userId: 'author-1',
            currentUserId: 'user-1',
            onReply: () {},
          ),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.favorite_border));
      await tester.pump();
      // Optimistic frame first (toggle still gated).
      expect(find.text('4'), findsOneWidget);

      likeRepo.gate!.complete();
      await tester.pumpAndSettle();
      // Rollback to embedded server values + snackbar.
      expect(find.text('3'), findsOneWidget);
      expect(find.text('Gagal menyukai komentar'), findsOneWidget);
      expect(likeRepo.toggleCalls['comment-root-1'], 1);
    });

    testWidgets('duplicate tap on same id fires a single toggle', (
      tester,
    ) async {
      likeRepo.gate = Completer<void>();
      likeRepo.toggleOutcome = Result.success(
        const LikeToggleOutcome(liked: true, count: 4),
      );
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          child: CommentCard(
            comment: _rootComment(
              engagement: const CommentEngagement(
                likeCount: 3,
                replyCount: 0,
                isLiked: false,
              ),
            ),
            userName: '@alice',
            userId: 'author-1',
            currentUserId: 'user-1',
            onReply: () {},
          ),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.favorite_border));
      await tester.pump();
      // Second tap while the first is in flight is ignored.
      await tester.tap(find.byIcon(Icons.favorite));
      await tester.pump();

      likeRepo.gate!.complete();
      await tester.pumpAndSettle();
      expect(likeRepo.toggleCalls['comment-root-1'], 1);
      expect(find.text('4'), findsOneWidget);
    });

    testWidgets('toggles on different ids do not block each other', (
      tester,
    ) async {
      likeRepo.toggleOutcome = Result.success(
        const LikeToggleOutcome(liked: true, count: 6),
      );
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          child: Column(
            children: [
              CommentCard(
                comment: _rootComment(
                  id: 'comment-a',
                  engagement: const CommentEngagement(likeCount: 5),
                ),
                userName: '@alice',
                userId: 'author-1',
                currentUserId: 'user-1',
                onReply: () {},
              ),
              CommentCard(
                comment: _rootComment(
                  id: 'comment-b',
                  engagement: const CommentEngagement(likeCount: 5),
                ),
                userName: '@alice',
                userId: 'author-1',
                currentUserId: 'user-1',
                onReply: () {},
              ),
            ],
          ),
        ),
      );
      await tester.pumpAndSettle();

      final hearts = find.byIcon(Icons.favorite_border);
      expect(hearts, findsNWidgets(2));
      await tester.tap(hearts.first);
      await tester.pumpAndSettle();

      expect(likeRepo.toggleCalls['comment-a'], 1);
      expect(likeRepo.toggleCalls['comment-b'], isNull);
      // Only the tapped card flips to the reconciled count.
      expect(find.text('6'), findsOneWidget);
      expect(find.text('5'), findsOneWidget);
    });

    testWidgets('reply Like tap canonical path with embedded base', (
      tester,
    ) async {
      likeRepo.toggleOutcome = Result.success(
        const LikeToggleOutcome(liked: true, count: 1),
      );
      await tester.pumpWidget(
        _buildApp(
          likeRepo: likeRepo,
          child: CommentCard(
            comment: _replyComment(
              engagement: const CommentEngagement(likeCount: 0),
            ),
            userName: '@bob',
            userId: 'author-2',
            currentUserId: 'user-1',
          ),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.favorite_border));
      await tester.pumpAndSettle();

      expect(likeRepo.toggleCalls['comment-reply-1'], 1);
      expect(find.text('1'), findsOneWidget);
      // Reply must not gain a reply button.
      expect(find.text('Balas'), findsNothing);
    });
  });
}
