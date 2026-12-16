// CANONICAL header identity contract — ported from the purged duplicate
// (profile_screen/profile_header_builder.dart) onto the one true
// ProfileScreen header. Owner directive: one truth, purge duplicates.
//
// Locked here, on the production screen:
//   1. Non-seller header renders @username as the primary line (no store line).
//   2. Seller header renders the STORE NAME as the primary line (above and
//      larger) and @username as the secondary line (below, smaller), plus
//      SellerTierBadge. Store identity comes from the identity payload; the
//      profile stream carries a decoy store name and must never win.
//   3. Seller without a store renders @username only.
//   4. Degraded lifecycle renders the public redaction label only.
//   5. Deleted lifecycle preserves the tombstone redaction.
import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/auction.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/for_sale.dart';
import 'package:hishumi/domains/social/post/post.dart';
import 'package:hishumi/domains/social/follow/data/follow_providers.dart';
import 'package:hishumi/domains/social/follow/domain/repositories/i_follow_repository.dart';
import 'package:hishumi/domains/social/rating/rating.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/seller_tier.dart';
import 'package:hishumi/domains/user/profile/domain/entities/profile_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/profile_screen.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/profile_cover.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/governance/seller_tier_badge.dart';
import 'package:hishumi/shared/providers/block_state_provider.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/blocked_user_banner.dart';

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

class _FakeApiClient implements ApiClient {
  const _FakeApiClient();

  @override
  Dio get dio => throw UnimplementedError('Not used in profile header tests');

  @override
  Future<Response<T>> delete<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in profile header tests');

  @override
  ApiException extractException(DioException e) =>
      UnknownApiException(message: e.message ?? 'unknown', details: e.error);

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in profile header tests');

  @override
  bool isNotFound(DioException e) => false;

  @override
  bool isUnauthorized(DioException e) => false;

  @override
  bool isValidationError(DioException e) => false;

  @override
  Future<Response<T>> patch<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in profile header tests');

  @override
  Future<Response<T>> post<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in profile header tests');

  @override
  Future<Response<T>> put<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in profile header tests');

  @override
  Future<Response<T>> uploadFile<T>(
    String path, {
    required String filePath,
    required String fieldName,
    Map<String, dynamic>? additionalFields,
    Options? options,
    CancelToken? cancelToken,
    void Function(int, int)? onSendProgress,
  }) async => throw UnimplementedError('Not used in profile header tests');
}

class _FakeLoggerService implements ILoggerService {
  const _FakeLoggerService();

  Result<void> _okVoid() => Result.success(null);

  @override
  Future<Result<void>> clearLogs() async => _okVoid();

  @override
  Future<Result<void>> debug(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _okVoid();

  @override
  Future<Result<void>> debugCallingGetCurrentUser() async => _okVoid();

  @override
  Future<Result<void>> debugGetCurrentUserFailed(
    String userId,
    String? errorMessage,
  ) async => _okVoid();

  @override
  Future<Result<void>> debugGetCurrentUserSuccess(
    String userId,
    bool isEmailVerified,
  ) async => _okVoid();

  @override
  Future<void> debugRouterCheck(
    String userId,
    bool isEmailVerified,
    String location,
    bool isVerificationRoute,
  ) async {}

  @override
  Future<void> debugSync(String userId) async {}

  @override
  Future<void> debugSyncException(
    String userId,
    String errorMessage,
    String stackTrace,
  ) async {}

  @override
  Future<void> debugSyncFailed(String userId, String? errorMessage) async {}

  @override
  Future<void> debugSyncSuccess(String userId) async {}

  @override
  Future<Result<void>> error(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => _okVoid();

  @override
  Future<Result<List<LogEntry>>> getLogs({
    LogLevel? minLevel,
    DateTime? startDate,
    DateTime? endDate,
    int? limit,
  }) async => Result.success(const <LogEntry>[]);

  @override
  Future<Result<void>> fatal(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => _okVoid();

  @override
  Future<Result<void>> info(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _okVoid();

  @override
  Future<Result<void>> log(
    String message, {
    LogLevel level = LogLevel.debug,
  }) async => _okVoid();

  @override
  Future<Result<void>> setLogLevel(LogLevel level) async => _okVoid();

  @override
  Future<Result<void>> warning(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _okVoid();
}

class _MutableAuthController extends AuthController {
  _MutableAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

class _FakeFollowRepository implements IFollowRepository {
  @override
  Future<Result<bool>> checkFollowStatus({
    required String followerId,
    required String followingId,
  }) async => Result.success(false);

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakePostRepository implements PostRepository {
  @override
  Future<Result<PostAuthorPage>> getPostsByAuthorPaged(
    String authorId, {
    int limit = 20,
    String? cursor,
  }) async => Result.success(
    const PostAuthorPage(items: <Post>[], hasMore: false, nextCursor: null),
  );

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeRatingRepository implements IRatingRepository {
  @override
  Future<Result<RatingSummary>> getRatingSummary({
    required String ownerId,
    required RatingSummaryDirection direction,
  }) async => Result.success(
    const RatingSummary(
      totalRatings: 0,
      averageRating: 0,
      oneStarCount: 0,
      twoStarCount: 0,
      threeStarCount: 0,
      fourStarCount: 0,
      fiveStarCount: 0,
    ),
  );

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

AuthUser _authUser({
  required String id,
  required String username,
  String? storeName,
  bool hasSellerProfile = false,
  SellerTier? sellerTier,
  ContentLifecycle lifecycle = ContentLifecycle.active,
  bool isKycVerified = false,
}) {
  return AuthUser(
    id: id,
    createdAt: DateTime.utc(2026, 7, 1),
    updatedAt: DateTime.utc(2026, 7, 1),
    email: '$username@example.com',
    username: username,
    storeName: storeName,
    avatarUrl: null,
    bio: null,
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    hasSellerProfile: hasSellerProfile,
    sellerTier: sellerTier,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    // Codebase factual: AuthUser.lifecycle is the server-coarsened
    // ContentLifecycle enum (ADR-006 §11) — never a raw string.
    lifecycle: lifecycle,
    isKycVerified: isKycVerified,
  );
}

ProfileEntity _profileEntity({
  required String userId,
  String? farmName,
  String? coverPhotoUrl,
}) {
  return ProfileEntity(
    id: 'profile-$userId',
    userId: userId,
    coverPhotoUrl: coverPhotoUrl,
    joinedAt: DateTime.utc(2026, 7, 1),
    lastActiveAt: DateTime.utc(2026, 7, 1),
    stats: const ProfileStats(followersCount: 0, followingCount: 0),
    verification: const UserVerificationInfo(
      isPhoneVerified: false,
      isEmailVerified: true,
      badges: <ProfileBadge>[],
    ),
    farmInfo: farmName == null
        ? null
        : const FarmInfo(farmName: 'Farm Koi Nusantara'),
  );
}

void main() {
  testWidgets('Public profile KYC true renders the Verified badge', (
    tester,
  ) async {
    await _pumpCanonicalHeader(
      tester,
      username: 'yayan',
      hasSellerProfile: false,
      sellerTier: null,
      lifecycle: ContentLifecycle.active,
      isKycVerified: true,
    );

    expect(find.byIcon(Icons.verified), findsOneWidget);
  });

  testWidgets('Public profile KYC false/missing renders no Verified badge', (
    tester,
  ) async {
    await _pumpCanonicalHeader(
      tester,
      username: 'yayan',
      hasSellerProfile: false,
      sellerTier: null,
      lifecycle: ContentLifecycle.active,
      isKycVerified: false,
    );

    expect(find.byIcon(Icons.verified), findsNothing);
  });

  testWidgets('Non seller header renders @username only', (tester) async {
    await _pumpCanonicalHeader(
      tester,
      username: 'yayan',
      hasSellerProfile: false,
      sellerTier: null,
      lifecycle: ContentLifecycle.active,
    );

    expect(find.text('@yayan'), findsOneWidget);
    expect(find.text('Farm Koi Nusantara'), findsNothing);
    expect(find.text('Toko Palsu'), findsNothing);
  });

  testWidgets('Seller header renders store name above @username', (
    tester,
  ) async {
    await _pumpCanonicalHeader(
      tester,
      username: 'yayan',
      storeName: 'Farm Koi Nusantara',
      hasSellerProfile: true,
      sellerTier: SellerTier.sellerPro,
      lifecycle: ContentLifecycle.active,
    );

    expect(find.text('Farm Koi Nusantara'), findsOneWidget);
    expect(find.text('@yayan'), findsOneWidget);
    expect(find.byType(SellerTierBadge), findsOneWidget);

    // OWNER TRUTH: store name is the primary line — above and larger than the
    // handle.
    expect(
      tester.getTopLeft(find.text('Farm Koi Nusantara')).dy,
      lessThan(tester.getTopLeft(find.text('@yayan')).dy),
    );
    final storeSize = tester
        .widget<Text>(find.text('Farm Koi Nusantara'))
        .style!
        .fontSize!;
    final handleSize = tester
        .widget<Text>(find.text('@yayan'))
        .style!
        .fontSize!;
    expect(storeSize, greaterThan(handleSize));

    // The profile stream is not an identity authority.
    expect(find.text('Toko Palsu'), findsNothing);
  });

  testWidgets('Seller without a store renders @username only', (tester) async {
    await _pumpCanonicalHeader(
      tester,
      username: 'yayan',
      hasSellerProfile: true,
      sellerTier: null,
      lifecycle: ContentLifecycle.active,
    );

    expect(find.text('@yayan'), findsOneWidget);
    expect(find.text('Farm Koi Nusantara'), findsNothing);
    expect(find.text('Toko Palsu'), findsNothing);
  });

  testWidgets('Lifecycle degraded renders redaction label only', (
    tester,
  ) async {
    await _pumpCanonicalHeader(
      tester,
      username: 'yayan',
      hasSellerProfile: false,
      sellerTier: null,
      lifecycle: ContentLifecycle.unavailable,
    );

    expect(find.text('Pengguna tidak tersedia'), findsOneWidget);
    expect(find.text('@yayan'), findsNothing);
    expect(find.text('Farm Koi Nusantara'), findsNothing);
  });

  testWidgets('Lifecycle deleted preserves tombstone redaction', (
    tester,
  ) async {
    await _pumpCanonicalHeader(
      tester,
      username: 'yayan',
      hasSellerProfile: false,
      sellerTier: null,
      lifecycle: ContentLifecycle.removed,
    );

    expect(find.text('Pengguna dihapus'), findsOneWidget);
    expect(find.text('@yayan'), findsNothing);
    expect(find.text('Farm Koi Nusantara'), findsNothing);
  });

  // ── Cover state contract (canonical) ───────────────────────────────────
  // The official default cover may appear ONLY after the backend confirms
  // that no uploaded cover exists. Initial loading and read failures must
  // use a neutral surface instead.

  testWidgets('Initial cover loading never renders the official default', (
    tester,
  ) async {
    await _pumpCanonicalHeader(
      tester,
      username: 'yayan',
      hasSellerProfile: false,
      sellerTier: null,
      lifecycle: ContentLifecycle.active,
      profileViewOverride: const AsyncLoading<ProfileViewData?>(),
    );

    expect(find.byWidgetPredicate(_isDefaultCoverImage), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('Reading failure never renders the official default', (
    tester,
  ) async {
    await _pumpCanonicalHeader(
      tester,
      username: 'yayan',
      hasSellerProfile: false,
      sellerTier: null,
      lifecycle: ContentLifecycle.active,
      profileViewOverride: AsyncError<ProfileViewData?>(
        Exception('profile-read-failed'),
        StackTrace.current,
      ),
    );

    expect(find.byWidgetPredicate(_isDefaultCoverImage), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('Confirmed missing cover renders the official default', (
    tester,
  ) async {
    await _pumpCanonicalHeader(
      tester,
      username: 'yayan',
      hasSellerProfile: false,
      sellerTier: null,
      lifecycle: ContentLifecycle.active,
    );

    final cover = tester.widget<ProfileCover>(find.byType(ProfileCover));
    expect(cover.coverState, ProfileCoverState.missing);
    expect(find.byWidgetPredicate(_isDefaultCoverImage), findsOneWidget);
  });

  testWidgets('Degraded viewed profile is redacted, not confirmed missing', (
    tester,
  ) async {
    await _pumpCanonicalHeader(
      tester,
      username: 'yayan',
      hasSellerProfile: false,
      sellerTier: null,
      lifecycle: ContentLifecycle.unavailable,
    );

    final cover = tester.widget<ProfileCover>(find.byType(ProfileCover));
    expect(cover.coverState, ProfileCoverState.redacted);
    expect(cover.coverState, isNot(ProfileCoverState.missing));
    expect(find.byWidgetPredicate(_isDefaultCoverImage), findsOneWidget);
  });

  testWidgets(
    'Present uploaded cover reaches AppImage and never shows default',
    (tester) async {
      const coverUrl = 'https://cdn.example.com/images/profile-covers/user.jpg';
      await _pumpCanonicalHeader(
        tester,
        username: 'yayan',
        hasSellerProfile: false,
        sellerTier: null,
        lifecycle: ContentLifecycle.active,
        coverPhotoUrl: coverUrl,
      );

      final coverImages = tester
          .widgetList<AppImage>(find.byType(AppImage))
          .where((image) => image.imageUrl == coverUrl)
          .toList();
      expect(coverImages, hasLength(1));
      expect(find.byWidgetPredicate(_isDefaultCoverImage), findsNothing);
    },
  );

  testWidgets(
    'Refresh keeps a known uploaded cover and never shows the default',
    (tester) async {
      const coverUrl =
          'https://cdn.example.com/images/profile-covers/known.jpg';
      await _pumpCanonicalHeader(
        tester,
        username: 'yayan',
        hasSellerProfile: false,
        sellerTier: null,
        lifecycle: ContentLifecycle.active,
        coverPhotoUrl: coverUrl,
        isRefreshing: true,
      );

      final coverImages = tester
          .widgetList<AppImage>(find.byType(AppImage))
          .where((image) => image.imageUrl == coverUrl)
          .toList();
      expect(coverImages, hasLength(1));
      expect(find.byWidgetPredicate(_isDefaultCoverImage), findsNothing);
    },
  );

  testWidgets(
    'Own profile initial cover loading never renders the official default',
    (tester) async {
      await _pumpCanonicalHeader(
        tester,
        username: 'yayan',
        hasSellerProfile: false,
        sellerTier: null,
        lifecycle: ContentLifecycle.active,
        ownProfile: true,
        profileViewOverride: const AsyncLoading<ProfileViewData?>(),
      );

      expect(find.byWidgetPredicate(_isDefaultCoverImage), findsNothing);
      expect(tester.takeException(), isNull);
    },
  );

  group('block membership banner (UNKNOWN is not unblocked)', () {
    testWidgets('loading block set shows no banner and no unblocked claim', (
      tester,
    ) async {
      final pending = StreamController<Set<String>>();
      addTearDown(pending.close);
      await _pumpCanonicalHeader(
        tester,
        username: 'blocked-unknown',
        hasSellerProfile: false,
        sellerTier: null,
        lifecycle: ContentLifecycle.active,
        blockedIdsStream: pending.stream,
      );
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.byType(BlockedUserBanner), findsNothing);
    });

    testWidgets('confirmed blocked peer shows the banner', (tester) async {
      await _pumpCanonicalHeader(
        tester,
        username: 'blocked-user',
        hasSellerProfile: false,
        sellerTier: null,
        lifecycle: ContentLifecycle.active,
        blockedIdsStream: Stream.value({'target-1'}),
      );
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.byType(BlockedUserBanner), findsOneWidget);
    });

    testWidgets('confirmed unblocked peer shows no banner', (tester) async {
      await _pumpCanonicalHeader(
        tester,
        username: 'plain-user',
        hasSellerProfile: false,
        sellerTier: null,
        lifecycle: ContentLifecycle.active,
        blockedIdsStream: Stream.value(<String>{}),
      );
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.byType(BlockedUserBanner), findsNothing);
    });
  });
}

bool _isDefaultCoverImage(Widget widget) {
  return widget is Image &&
      widget.image is AssetImage &&
      (widget.image as AssetImage).assetName ==
          'assets/images/cover_profile.png';
}

/// Pumps the CANONICAL ProfileScreen (production widget, no test doubles for
/// the screen itself) against a fully overridden provider graph.
Future<void> _pumpCanonicalHeader(
  WidgetTester tester, {
  required String username,
  required bool hasSellerProfile,
  required SellerTier? sellerTier,
  required ContentLifecycle lifecycle,
  String? storeName,
  bool isKycVerified = false,
  String? coverPhotoUrl,
  AsyncValue<ProfileViewData?>? profileViewOverride,
  bool ownProfile = false,
  bool isRefreshing = false,
  Stream<Set<String>>? blockedIdsStream,
}) async {
  const targetId = 'target-1';
  final targetUser = _authUser(
    id: targetId,
    username: username,
    storeName: storeName,
    hasSellerProfile: hasSellerProfile,
    sellerTier: sellerTier,
    lifecycle: lifecycle,
    isKycVerified: isKycVerified,
  );
  // Cover + location now come from the profile-view payload (one GET). The
  // stream override stays only so no stray provider can fetch; it is NOT an
  // identity authority: it carries a decoy store name here on purpose.
  final targetProfile = _profileEntity(
    userId: targetId,
    farmName: 'Toko Palsu',
    coverPhotoUrl: coverPhotoUrl,
  );

  await tester.binding.setSurfaceSize(const Size(1080, 2400));
  addTearDown(() => tester.binding.setSurfaceSize(null));

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(
          () => _MutableAuthController(
            AuthState.authenticated(
              _authUser(
                id: ownProfile ? targetId : 'viewer-1',
                username: ownProfile ? username : 'viewer',
              ),
              emailVerified: true,
            ),
          ),
        ),
        // Identity card for the viewed profile — drives @username / farmName /
        // lifecycle rendering through the canonical _getProfileData path.
        profileViewDataProvider(targetId).overrideWithValue(
          profileViewOverride ??
              (isRefreshing
                  // Riverpod marks this refresh-with-previous constructor
                  // @internal; a widget test has no other way to build the
                  // exact state the production provider emits during refresh.
                  // ignore: invalid_use_of_internal_member
                  ? const AsyncLoading<ProfileViewData?>().copyWithPrevious(
                      AsyncData(
                        ProfileViewData(
                          user: targetUser,
                          profile: targetProfile,
                        ),
                      ),
                    )
                  : AsyncData(
                      ProfileViewData(user: targetUser, profile: targetProfile),
                    )),
        ),
        followRepositoryProvider.overrideWithValue(_FakeFollowRepository()),
        postRepositoryProvider.overrideWithValue(_FakePostRepository()),
        ratingRepositoryProvider.overrideWithValue(_FakeRatingRepository()),
        apiClientProvider.overrideWithValue(const _FakeApiClient()),
        loggerServiceProvider.overrideWithValue(const _FakeLoggerService()),
        blockedUserIdsProvider.overrideWith(
          (ref) => blockedIdsStream ?? Stream.value(<String>{}),
        ),
        userOnlineStatusProvider(
          targetId,
        ).overrideWith((ref) => Stream.value(false)),
        sellerForSalesProvider(
          SellerForSalesParams(sellerId: targetId, page: 1, pageSize: 50),
        ).overrideWith((ref) => Future.value(<ForSale>[])),
        sellerAuctionsProvider(
          targetId,
        ).overrideWith((ref) => Future.value(<Auction>[])),
      ],
      // Production wiring: MaterialApp carries the AppLocalizations
      // delegates exactly like main.dart. ProfileStoreTab's empty/error
      // builders call context.l10n, which null-checks on the lookup —
      // without the delegates the seller tabs crash with a _TypeError
      // that has nothing to do with the identity contract under test.
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: ProfileScreen(userId: targetId),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}
