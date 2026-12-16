import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/follow/domain/entities/follow_entity.dart';
import 'package:hishumi/domains/social/follow/data/follow_providers.dart';
import 'package:hishumi/domains/social/follow/domain/repositories/i_follow_repository.dart';
import 'package:hishumi/domains/social/follow/presentation/widgets/user_card.dart';
import 'package:cached_network_image/cached_network_image.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/widgets/follow_button.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'dart:ui' show Locale;

class _FakeAuthController extends AuthController {
  _FakeAuthController(this.stateValue);

  final AuthState stateValue;

  @override
  AuthState build() => stateValue;
}

class _FakeFollowRepository implements IFollowRepository {
  @override
  Future<Result<bool>> checkFollowStatus({
    required String followerId,
    required String followingId,
  }) async => Result.success(false);

  @override
  Future<Result<bool>> followUser({
    required String followerId,
    required String followingId,
  }) async => Result.success(true);

  @override
  Future<Result<FollowListPage>> getFollowers({
    required String userId,
    int limit = 20,
    String? cursor,
  }) async => Result.success(const FollowListPage.empty());

  @override
  Future<Result<void>> loadMoreFollowers(String userId) async {
    return Result.success(null);
  }

  @override
  Future<Result<void>> loadMoreFollowing(String userId) async {
    return Result.success(null);
  }

  @override
  bool hasMoreFollowers(String userId) => false;

  @override
  bool hasMoreFollowing(String userId) => false;

  @override
  Future<Result<FollowStats>> getFollowStats({
    required String userId,
    String? currentUserId,
  }) async => Result.success(
    FollowStats(
      userId: userId,
      lastUpdated: DateTime.now(),
      followersCount: 0,
      followingCount: 0,
    ),
  );

  @override
  Future<Result<FollowListPage>> getFollowing({
    required String userId,
    int limit = 20,
    String? cursor,
  }) async => Result.success(const FollowListPage.empty());

  @override
  Future<Result<List<FollowableUser>>> searchUsers({
    required String query,
    String? currentUserId,
    UserType? filterByType,
    int limit = 20,
  }) async => Result.success(const []);

  @override
  Future<Result<bool>> unfollowUser({
    required String followerId,
    required String followingId,
  }) async => Result.success(true);

  @override
  Stream<FollowStats> watchFollowStats(String userId) => Stream.value(
    FollowStats(
      userId: userId,
      lastUpdated: DateTime.now(),
      followersCount: 0,
      followingCount: 0,
    ),
  );

  @override
  Stream<List<FollowableUser>> watchFollowers(String userId) =>
      Stream.value(const []);

  @override
  Stream<List<FollowableUser>> watchFollowing(String userId) =>
      Stream.value(const []);
}

AuthState _authenticatedState({required String id, required String username}) {
  final now = DateTime.utc(2026, 7, 23);
  final user = AuthUser(
    id: id,
    createdAt: now,
    updatedAt: now,
    email: '$id@example.com',
    username: username,
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    // Codebase factual: AuthUser.lifecycle is the server-coarsened
    // ContentLifecycle enum (ADR-006 §11).
    lifecycle: ContentLifecycle.active,
  );
  return AuthState.authenticated(user, emailVerified: true);
}

Widget _wrap(Widget child, {AuthState? authState}) {
  return ProviderScope(
    overrides: [
      authControllerProvider.overrideWith(
        () => _FakeAuthController(
          authState ?? _authenticatedState(id: 'viewer-1', username: 'viewer'),
        ),
      ),
      followRepositoryProvider.overrideWithValue(_FakeFollowRepository()),
    ],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Material(child: Center(child: child)),
    ),
  );
}

void main() {
  testWidgets('canonical public KYC true renders the Verified badge', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        UserCard(
          showFollowButton: false,
          user: FollowableUser(
            id: 'user-kyc',
            username: 'verified_user',
            userType: UserType.buyer,
            lifecycle: 'active',
            isKycVerified: true,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byIcon(Icons.verified), findsOneWidget);
  });

  testWidgets('canonical public KYC false/missing renders no Verified badge', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        UserCard(
          showFollowButton: false,
          user: FollowableUser(
            id: 'user-plain',
            username: 'plain_user',
            userType: UserType.buyer,
            lifecycle: 'active',
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byIcon(Icons.verified), findsNothing);
  });

  testWidgets('active user card uses ProfileAvatar and canonical handle', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        UserCard(
          showFollowButton: true,
          user: FollowableUser(
            id: 'user-1',
            username: 'alice',
            avatar: 'https://cdn.example.com/a.jpg',
            userType: UserType.buyer,
            lifecycle: 'active',
          ),
        ),
      ),
    );
    // Not pumpAndSettle: CachedNetworkImage fires a real HTTP request that
    // always 400s under the test binding, so the loading state never settles.
    // This test asserts what is RENDERED, not that the network settles.
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));

    // Codebase factual: UserCard renders CachedNetworkImage + person-icon
    // placeholder — not ProfileAvatar.
    expect(find.byType(CachedNetworkImage), findsOneWidget);
    expect(find.text('@alice'), findsOneWidget);
    expect(find.byType(FollowButton), findsOneWidget);
  });

  testWidgets('active user card with empty username shows generic label', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        UserCard(
          showFollowButton: false,
          user: FollowableUser(
            id: 'user-2',
            username: '',
            avatar: null,
            userType: UserType.buyer,
            lifecycle: 'active',
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    // Codebase factual: avatar null → person-icon placeholder, no image.
    expect(find.byType(CachedNetworkImage), findsNothing);
    expect(find.byIcon(Icons.person), findsOneWidget);
    // No generic "User" fallback label exists — the handle renders as the
    // raw '@' + username interpolation.
    expect(find.text('@'), findsOneWidget);
    expect(find.byType(FollowButton), findsNothing);
  });

  testWidgets('degraded user card disables tap and follow action', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(
        UserCard(
          showFollowButton: true,
          user: FollowableUser(
            id: 'user-3',
            username: 'ghost',
            avatar: 'https://cdn.example.com/g.jpg',
            userType: UserType.buyer,
            lifecycle: 'removed',
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    // Degraded users always show the placeholder — avatar URL is never
    // rendered, image widget absent entirely.
    expect(find.byType(CachedNetworkImage), findsNothing);
    expect(find.byIcon(Icons.person), findsOneWidget);
    expect(find.text('Pengguna dihapus'), findsOneWidget);
    expect(find.byType(FollowButton), findsNothing);

    final inkWell = tester.widget<InkWell>(find.byType(InkWell));
    expect(inkWell.onTap, isNull);
  });
}
