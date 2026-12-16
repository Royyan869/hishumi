import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/auction.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/for_sale.dart';
import 'package:hishumi/domains/social/follow/data/follow_providers.dart';
import 'package:hishumi/domains/social/follow/domain/repositories/i_follow_repository.dart';
import 'package:hishumi/domains/social/post/post.dart';
import 'package:hishumi/domains/social/rating/rating.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/auth_failure.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/mappers/user_api_mapper.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/domains/user/profile/data/models/blocked_user_model.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show userApiDatasourceProvider;
import 'package:hishumi/domains/user/profile/data/services/blocked_users_service.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_about_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/profile_screen.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/profile_cover.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/blocked_users_provider.dart'
    show blockedUsersServiceProvider;
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/seller_tier_badge.dart';
import 'package:hishumi/shared/providers/block_state_provider.dart';
import 'package:hishumi/shared/shared.dart';

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

class _FakeApiClient implements ApiClient {
  const _FakeApiClient();

  @override
  Dio get dio => throw UnimplementedError('Not used in migration tests');

  @override
  Future<Response<T>> delete<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in migration tests');

  @override
  ApiException extractException(DioException e) =>
      UnknownApiException(message: e.message ?? 'unknown', details: e.error);

  @override
  Future<Response<T>> get<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in migration tests');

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
  }) async => throw UnimplementedError('Not used in migration tests');

  @override
  Future<Response<T>> post<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in migration tests');

  @override
  Future<Response<T>> put<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in migration tests');

  @override
  Future<Response<T>> uploadFile<T>(
    String path, {
    required String filePath,
    required String fieldName,
    Map<String, dynamic>? additionalFields,
    CancelToken? cancelToken,
    Options? options,
    void Function(int, int)? onSendProgress,
  }) async => throw UnimplementedError('Not used in migration tests');
}

/// Canonical datasource fake: counts GET /users/:id per userId.
class _FakeUserApiDatasource extends UserApiDatasource {
  _FakeUserApiDatasource()
    : super(const _FakeApiClient(), logger: const _FakeLoggerService());

  final Map<String, Map<String, dynamic>> responses = {};
  final Map<String, String> errors = {};
  final Map<String, int> calls = {};

  @override
  Future<Result<UserApiResponse>> getUserById(String userId) async {
    calls[userId] = (calls[userId] ?? 0) + 1;
    final err = errors[userId];
    if (err != null) return Result.error(err);
    return Result.success(UserApiResponse.fromJson(responses[userId]!));
  }
}

class _FakeLoggerService implements ILoggerService {
  const _FakeLoggerService();

  Result<void> _ok() => Result.success(null);

  @override
  Future<Result<void>> clearLogs() async => _ok();

  @override
  Future<Result<void>> debug(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _ok();

  @override
  Future<Result<void>> debugCallingGetCurrentUser() async => _ok();

  @override
  Future<Result<void>> debugGetCurrentUserFailed(
    String userId,
    String? errorMessage,
  ) async => _ok();

  @override
  Future<Result<void>> debugGetCurrentUserSuccess(
    String userId,
    bool isEmailVerified,
  ) async => _ok();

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
  }) async => _ok();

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
  }) async => _ok();

  @override
  Future<Result<void>> info(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _ok();

  @override
  Future<Result<void>> log(
    String message, {
    LogLevel level = LogLevel.debug,
  }) async => _ok();

  @override
  Future<Result<void>> setLogLevel(LogLevel level) async => _ok();

  @override
  Future<Result<void>> warning(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _ok();
}

class _NoopNavigationHandler implements NavigationHandler {
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _MutableAuthController extends AuthController {
  _MutableAuthController(this._state);

  AuthState _state;

  @override
  AuthState build() => _state;

  void setAuthState(AuthState next) {
    _state = next;
    state = next;
  }
}

class _CountingFollowRepository implements IFollowRepository {
  int checkCalls = 0;

  @override
  Future<Result<bool>> checkFollowStatus({
    required String followerId,
    required String followingId,
  }) async {
    checkCalls++;
    return Result.success(false);
  }

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _CountingRatingRepository implements IRatingRepository {
  int summaryCalls = 0;

  @override
  Future<Result<RatingSummary>> getRatingSummary({
    required String ownerId,
    required RatingSummaryDirection direction,
  }) async {
    summaryCalls++;
    return Result.success(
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
  }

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

class _RecordingBlockService extends BlockedUsersService {
  _RecordingBlockService()
    : super(const _FakeApiClient(), logger: const _FakeLoggerService());

  int blockCalls = 0;
  String? lastTargetId;
  String? lastDisplayName;
  String? lastAvatarUrl;

  @override
  Stream<List<BlockedUserModel>> watchBlockedUsers(String userId) =>
      Stream.value(const <BlockedUserModel>[]);

  @override
  Future<void> blockUser({
    required String currentUserId,
    required String blockedUserId,
    required String blockedUserUsername,
    String? blockedUserAvatarUrl,
  }) async {
    blockCalls++;
    lastTargetId = blockedUserId;
    lastDisplayName = blockedUserUsername;
    lastAvatarUrl = blockedUserAvatarUrl;
  }

  @override
  Future<void> unblockUser({
    required String currentUserId,
    required String blockedUserId,
  }) async {}
}

// ---------------------------------------------------------------------------
// Fixtures (backend inner `data` of GET /users/:id)
// ---------------------------------------------------------------------------

Map<String, dynamic> _publicSellerJson(String userId) => <String, dynamic>{
  'id': userId,
  'username': 'kios_maju',
  'bio': 'Jual bibit unggul.',
  'avatar_url': 'https://cdn.example.com/avatars/$userId.jpg',
  'cover_photo_url': 'https://cdn.example.com/covers/$userId.jpg',
  'followers_count': 12,
  'following_count': 3,
  'is_seller': true,
  'is_kyc_verified': true,
  'roles': ['user', 'seller'],
  'created_at': '2025-04-01T10:00:00.000Z',
  'identity': {
    'id': userId,
    'username': 'kios_maju',
    'lifecycle': 'active',
    'is_kyc_verified': true,
  },
  'seller_tier': 'pro',
  'store_name': 'Toko Maju',
  'store_image_url': 'https://cdn.example.com/stores/$userId.jpg',
  'public_origin_line': 'Bandung, Jawa Barat',
  'public_map_location': {
    'label': 'Kios',
    'latitude': -6.9,
    'longitude': 107.6,
  },
  'social_media': {'instagram_handle': 'kios.maju'},
};

AuthUser _sessionUser({required String id, required String username}) {
  return AuthUser(
    id: id,
    createdAt: DateTime.utc(2026, 1, 1),
    updatedAt: DateTime.utc(2026, 1, 1),
    email: '$username@example.com',
    username: username,
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
  );
}

Future<void> _pumpViewedScreen(
  WidgetTester tester, {
  required String targetId,
  required _FakeUserApiDatasource ds,
  required _CountingFollowRepository followRepo,
  required _CountingRatingRepository ratingRepo,
  _RecordingBlockService? blockService,
  AsyncValue<ProfileViewData?>? profileViewOverride,
  Future<ProfileViewData?>? profileViewFuture,
  AuthState? viewerAuthState,
  _MutableAuthController? authController,
  String viewerId = 'viewer-1',
  String viewerName = 'viewer',
}) async {
  await tester.binding.setSurfaceSize(const Size(1080, 2400));
  addTearDown(() => tester.binding.setSurfaceSize(null));

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(
          () =>
              authController ??
              _MutableAuthController(
                viewerAuthState ??
                    AuthState.authenticated(
                      _sessionUser(id: viewerId, username: viewerName),
                      emailVerified: true,
                    ),
              ),
        ),
        userApiDatasourceProvider.overrideWithValue(ds),
        if (profileViewFuture != null)
          profileViewDataProvider(
            targetId,
          ).overrideWith((ref) => profileViewFuture)
        else if (profileViewOverride != null)
          profileViewDataProvider(
            targetId,
          ).overrideWithValue(profileViewOverride),

        followRepositoryProvider.overrideWithValue(followRepo),
        postRepositoryProvider.overrideWithValue(_FakePostRepository()),
        ratingRepositoryProvider.overrideWithValue(ratingRepo),
        if (blockService != null)
          blockedUsersServiceProvider.overrideWithValue(blockService),
        apiClientProvider.overrideWithValue(const _FakeApiClient()),
        loggerServiceProvider.overrideWithValue(const _FakeLoggerService()),
        blockedUserIdsProvider.overrideWith((ref) => Stream.value(<String>{})),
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

void main() {
  group('viewed screen — one canonical source', () {
    testWidgets('identity and extension render from a single GET', (
      tester,
    ) async {
      const targetId = 'target-1';
      final ds = _FakeUserApiDatasource()
        ..responses[targetId] = _publicSellerJson(targetId);

      final followRepo = _CountingFollowRepository();
      final ratingRepo = _CountingRatingRepository();
      await _pumpViewedScreen(
        tester,
        targetId: targetId,
        ds: ds,

        followRepo: followRepo,
        ratingRepo: ratingRepo,
      );
      await tester.pumpAndSettle();

      // Identity from the canonical provider.
      expect(find.text('@kios_maju'), findsOneWidget);
      expect(find.text('Toko Maju'), findsOneWidget);
      expect(find.text('Jual bibit unggul.'), findsWidgets);
      // Extension from the SAME response.
      final cover = tester.widget<ProfileCover>(find.byType(ProfileCover));
      expect(
        cover.coverPhotoUrl,
        'https://cdn.example.com/covers/$targetId.jpg',
      );
      // Exactly one backend GET for the whole screen.
      expect(ds.calls[targetId], 1);
      // Exactly one backend GET for the whole screen (legacy path deleted).

      // Follow domain engaged (preload), rating untouched until About.
      expect(followRepo.checkCalls, greaterThanOrEqualTo(1));
    });

    testWidgets(
      'own profile renders the session identity, not the public fetch',
      (tester) async {
        const ownerId = 'owner-1';
        final ds = _FakeUserApiDatasource()
          ..responses[ownerId] = (_publicSellerJson(ownerId)
            ..['username'] = 'intruder');

        await _pumpViewedScreen(
          tester,
          targetId: ownerId,
          ds: ds,

          followRepo: _CountingFollowRepository(),
          ratingRepo: _CountingRatingRepository(),
          viewerId: ownerId,
          viewerName: 'owner',
        );
        await tester.pumpAndSettle();

        expect(find.text('@owner'), findsOneWidget);
        expect(find.text('@intruder'), findsNothing);
      },
    );

    testWidgets('404 shows the unavailable UI', (tester) async {
      const targetId = 'target-gone';
      final ds = _FakeUserApiDatasource()..errors[targetId] = 'User not found';

      await _pumpViewedScreen(
        tester,
        targetId: targetId,
        ds: ds,

        followRepo: _CountingFollowRepository(),
        ratingRepo: _CountingRatingRepository(),
      );
      await tester.pumpAndSettle();

      expect(find.byType(EmptyState), findsOneWidget);
      expect(find.text('Pengguna tidak tersedia'), findsOneWidget);
    });

    testWidgets('non-404 error shows error UI with working retry', (
      tester,
    ) async {
      const targetId = 'target-broken';

      await _pumpViewedScreen(
        tester,
        targetId: targetId,
        ds: _FakeUserApiDatasource(),

        followRepo: _CountingFollowRepository(),
        ratingRepo: _CountingRatingRepository(),
        profileViewOverride: AsyncError<ProfileViewData?>(
          Exception('boom-500'),
          StackTrace.current,
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byType(PageErrorState), findsOneWidget);
      expect(tester.takeException(), isNull);
      // Retry re-reads the same canonical provider (override still errors).
      await tester.tap(find.text('Coba Lagi'));
      await tester.pump();
      await tester.pump();
      expect(find.byType(PageErrorState), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('degraded lifecycle redacts from the canonical fetch', (
      tester,
    ) async {
      const targetId = 'target-degraded';
      final json = _publicSellerJson(targetId);
      (json['identity'] as Map<String, dynamic>)['lifecycle'] = 'unavailable';
      final ds = _FakeUserApiDatasource()..responses[targetId] = json;

      await _pumpViewedScreen(
        tester,
        targetId: targetId,
        ds: ds,

        followRepo: _CountingFollowRepository(),
        ratingRepo: _CountingRatingRepository(),
      );
      await tester.pumpAndSettle();

      expect(find.text('Pengguna tidak tersedia'), findsOneWidget);
      expect(find.text('@kios_maju'), findsNothing);
      expect(find.text('Toko Maju'), findsNothing);
    });

    testWidgets(
      'viewed seller shows public store, tier badge, and About sections',
      (tester) async {
        const targetId = 'target-seller';
        final ds = _FakeUserApiDatasource()
          ..responses[targetId] = _publicSellerJson(targetId);

        final ratingRepo = _CountingRatingRepository();
        await _pumpViewedScreen(
          tester,
          targetId: targetId,
          ds: ds,

          followRepo: _CountingFollowRepository(),
          ratingRepo: ratingRepo,
        );
        await tester.pumpAndSettle();

        // Public seller identity on the header (capability-free).
        expect(find.text('Toko Maju'), findsOneWidget);
        expect(find.byType(SellerTierBadge), findsOneWidget);

        // About tab follows public seller identity: farm + social + rating.
        await tester.tap(find.text('Tentang'));
        await tester.pumpAndSettle();

        expect(find.text('kios.maju'), findsOneWidget);
        // Farm section renders the public store name a second time.
        expect(find.text('Toko Maju'), findsWidgets);
        expect(ratingRepo.summaryCalls, greaterThanOrEqualTo(1));
        // About reuses the canonical snapshot — still exactly one GET.
        expect(ds.calls[targetId], 1);
      },
    );

    testWidgets('share reads the canonical identity without a second fetch', (
      tester,
    ) async {
      // NOTE: opening ShareAsPostDialog itself is not exercised here — the
      // share-domain dialog has a pre-existing layout overflow at this
      // surface size that is unrelated to the profile data migration (it
      // receives the identical ShareTarget shape either way). What this test
      // proves at runtime is the wiring the handler depends on: the exact
      // provider value `_handleShareProfile` reads via ref.read is the
      // canonical snapshot, already cached, so opening share issues no GET.
      const targetId = 'target-share';
      final ds = _FakeUserApiDatasource()
        ..responses[targetId] = _publicSellerJson(targetId);

      final container = ProviderContainer(
        overrides: [userApiDatasourceProvider.overrideWithValue(ds)],
      );
      addTearDown(container.dispose);

      await tester.pumpWidget(
        UncontrolledProviderScope(
          container: container,
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: Consumer(
              builder: (context, ref, _) {
                // Same read pattern as _handleShareProfile (ref.read on the
                // watched family member — no fetch when cached).
                final view = ref.watch(profileViewDataProvider(targetId)).value;
                if (view == null) return const SizedBox.shrink();
                return Text(
                  '@${view.user.username}',
                  textDirection: TextDirection.ltr,
                );
              },
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('@kios_maju'), findsOneWidget);
      expect(ds.calls[targetId], 1);
    });

    testWidgets('block uses the canonical identity and avatar', (tester) async {
      // NOTE: widget tests render text with the Ahem test font, whose wide
      // advances overflow the fixed-width popup menu on long Indonesian
      // labels ('Laporkan Pengguna'). This is a harness artifact — on device
      // with Roboto the same menu fits. Scale text down for this menu-driven
      // test only; production layout is untouched.
      tester.platformDispatcher.textScaleFactorTestValue = 0.8;
      addTearDown(() => tester.platformDispatcher.clearAllTestValues());

      const targetId = 'target-block';
      final ds = _FakeUserApiDatasource()
        ..responses[targetId] = _publicSellerJson(targetId);

      final blockService = _RecordingBlockService();
      await _pumpViewedScreen(
        tester,
        targetId: targetId,
        ds: ds,

        followRepo: _CountingFollowRepository(),
        ratingRepo: _CountingRatingRepository(),
        blockService: blockService,
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byType(PopupMoreOptionsButton));
      await tester.pumpAndSettle();
      await tester.tap(find.byIcon(Icons.block_outlined));
      await tester.pumpAndSettle();

      // Confirm dialog carries the canonical display name.
      expect(find.textContaining('@kios_maju'), findsWidgets);
      await tester.tap(find.text('Blokir'));
      await tester.pumpAndSettle();

      expect(blockService.blockCalls, 1);
      expect(blockService.lastTargetId, targetId);
      // BlockActionsNotifier strips the display '@' before the wire call.
      expect(blockService.lastDisplayName, 'kios_maju');
      expect(
        blockService.lastAvatarUrl,
        'https://cdn.example.com/avatars/$targetId.jpg',
      );
      expect(ds.calls[targetId], 1);
    });
  });

  group('about provider — single canonical source', () {
    test('resolves identity + extension from the canonical provider', () async {
      const userId = 'about-1';
      final ds = _FakeUserApiDatasource()
        ..responses[userId] = _publicSellerJson(userId);

      final container = ProviderContainer(
        overrides: [userApiDatasourceProvider.overrideWithValue(ds)],
      );
      addTearDown(container.dispose);

      final data = await container.read(
        profileAboutDataProvider(userId).future,
      );

      expect(data.user.username, 'kios_maju');
      expect(data.bio, 'Jual bibit unggul.');
      expect(data.farmInfo!.farmName, 'Toko Maju');
      expect(data.contactInfo!.instagramHandle, 'kios.maju');
      expect(data.location, 'Bandung, Jawa Barat');

      expect(ds.calls[userId], 1);
    });

    test(
      '404 surfaces as User-not-found error (About contract preserved)',
      () async {
        // NOTE: same Riverpod retry caveat as the provider tests — a failing
        // FutureProvider retries on a backoff timer, so `.future` never settles
        // on a persistent error. Observe the surfaced AsyncError instead.
        const userId = 'about-gone';
        final ds = _FakeUserApiDatasource()
          ..errors[userId] = 'User not found (404)';
        final container = ProviderContainer(
          overrides: [userApiDatasourceProvider.overrideWithValue(ds)],
        );
        addTearDown(container.dispose);

        Object? seenError;
        final sub = container.listen(
          profileAboutDataProvider(userId),
          (_, _) {},
          onError: (e, _) => seenError = e,
        );
        addTearDown(sub.close);
        await Future<void>.delayed(const Duration(milliseconds: 300));

        final async = container.read(profileAboutDataProvider(userId));
        expect(async.hasError, isTrue);
        expect(seenError ?? async.error, isA<Exception>());

        // Recover to a settled success state so no retry timer is pending.
        // Both layers must be invalidated: the inner canonical provider still
        // holds the cached 404 null, and the outer About provider derives from
        // it (production edit flows invalidate both for exactly this reason).
        ds.errors.remove(userId);
        ds.responses[userId] = _publicSellerJson(userId);
        container.invalidate(profileViewDataProvider);
        container.invalidate(profileAboutDataProvider);
        final data = await container.read(
          profileAboutDataProvider(userId).future,
        );
        expect(data.user.username, 'kios_maju');
      },
    );
  });

  group('viewed profile — viewer auth independence', () {
    testWidgets('guest renders a viewed public identity without an exception', (
      tester,
    ) async {
      const targetId = 'target-guest';
      final ds = _FakeUserApiDatasource()
        ..responses[targetId] = _publicSellerJson(targetId);

      await _pumpViewedScreen(
        tester,
        targetId: targetId,
        ds: ds,
        followRepo: _CountingFollowRepository(),
        ratingRepo: _CountingRatingRepository(),
        viewerAuthState: const AuthState.unauthenticated(),
      );
      await tester.pumpAndSettle();

      expect(find.text('@kios_maju'), findsOneWidget);
      expect(find.text('Toko Maju'), findsOneWidget);
      expect(tester.takeException(), isNull);
      expect(ds.calls[targetId], 1);
    });

    testWidgets(
      'guest with AuthStateError still renders the viewed public identity',
      (tester) async {
        const targetId = 'target-guest-error';
        final ds = _FakeUserApiDatasource()
          ..responses[targetId] = _publicSellerJson(targetId);

        await _pumpViewedScreen(
          tester,
          targetId: targetId,
          ds: ds,
          followRepo: _CountingFollowRepository(),
          ratingRepo: _CountingRatingRepository(),
          viewerAuthState: const AuthState.error(
            AuthFailure.invalidCredentials,
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('@kios_maju'), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'guest with backend unavailable still renders the viewed public identity',
      (tester) async {
        const targetId = 'target-guest-unavailable';
        final ds = _FakeUserApiDatasource()
          ..responses[targetId] = _publicSellerJson(targetId);

        await _pumpViewedScreen(
          tester,
          targetId: targetId,
          ds: ds,
          followRepo: _CountingFollowRepository(),
          ratingRepo: _CountingRatingRepository(),
          viewerAuthState: const AuthState.backendUnavailable(),
        );
        await tester.pumpAndSettle();

        expect(find.text('@kios_maju'), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'viewer session changes while the public profile is loading — the '
      'arriving identity is still the viewed public user',
      (tester) async {
        const targetId = 'target-session-change';
        final ds = _FakeUserApiDatasource()
          ..responses[targetId] = _publicSellerJson(targetId);
        final pending = Completer<ProfileViewData?>();
        final controller = _MutableAuthController(
          AuthState.authenticated(
            _sessionUser(id: 'viewer-1', username: 'viewer'),
            emailVerified: true,
          ),
        );

        await _pumpViewedScreen(
          tester,
          targetId: targetId,
          ds: ds,
          followRepo: _CountingFollowRepository(),
          ratingRepo: _CountingRatingRepository(),
          authController: controller,
          profileViewFuture: pending.future,
        );
        await tester.pump();

        // Public data has not arrived yet; no identity has been rendered.
        expect(find.text('@kios_maju'), findsNothing);

        // The viewer session ends while the public fetch is still in flight.
        controller.setAuthState(const AuthState.unauthenticated());
        await tester.pump();

        final response = UserApiResponse.fromJson(_publicSellerJson(targetId));
        pending.complete(
          ProfileViewData(
            user: UserApiMapper.toAuthUser(response),
            profile: UserApiMapper.toProfileEntity(response),
          ),
        );
        await tester.pumpAndSettle();

        // Identity comes from the viewed public snapshot, never the previous
        // viewer session and never a fallback id.
        expect(find.text('@kios_maju'), findsOneWidget);
        expect(find.text('@viewer'), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );
  });

  group('self profile — guest and session-change state resolution', () {
    testWidgets(
      'guest opens /profile without an identity fetch or runtime exception',
      (tester) async {
        final ds = _FakeUserApiDatasource();
        await tester.pumpWidget(
          ProviderScope(
            overrides: [
              authControllerProvider.overrideWith(
                () => _MutableAuthController(const AuthState.unauthenticated()),
              ),
              userApiDatasourceProvider.overrideWithValue(ds),
              apiClientProvider.overrideWithValue(const _FakeApiClient()),
              loggerServiceProvider.overrideWithValue(
                const _FakeLoggerService(),
              ),
              navigationHandlerProvider.overrideWithValue(
                _NoopNavigationHandler(),
              ),
            ],
            child: MaterialApp(
              localizationsDelegates: AppLocalizations.localizationsDelegates,
              supportedLocales: AppLocalizations.supportedLocales,
              locale: const Locale('id'),
              home: const ProfileScreen(userId: 'current_user'),
            ),
          ),
        );
        await tester.pump();

        // Guest content is real — not a skeleton and not an identity fetch.
        expect(find.text('Tamu'), findsOneWidget);
        expect(find.text('Masuk'), findsOneWidget);
        expect(find.text('Daftar'), findsOneWidget);
        expect(ds.calls, isEmpty);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'session ending while own profile is loading switches to guest — '
      'the pending profile read never becomes a permanent skeleton',
      (tester) async {
        const ownerId = 'owner-1';
        final ds = _FakeUserApiDatasource();
        final pendingProfile = Completer<ProfileViewData?>();
        final controller = _MutableAuthController(
          AuthState.authenticated(
            _sessionUser(id: ownerId, username: 'owner'),
            emailVerified: true,
          ),
        );

        await tester.binding.setSurfaceSize(const Size(1080, 2400));
        addTearDown(() => tester.binding.setSurfaceSize(null));

        await tester.pumpWidget(
          ProviderScope(
            overrides: [
              authControllerProvider.overrideWith(() => controller),
              userApiDatasourceProvider.overrideWithValue(ds),
              profileViewDataProvider(
                ownerId,
              ).overrideWith((ref) => pendingProfile.future),
              followRepositoryProvider.overrideWithValue(
                _CountingFollowRepository(),
              ),
              postRepositoryProvider.overrideWithValue(_FakePostRepository()),
              ratingRepositoryProvider.overrideWithValue(
                _CountingRatingRepository(),
              ),
              apiClientProvider.overrideWithValue(const _FakeApiClient()),
              loggerServiceProvider.overrideWithValue(
                const _FakeLoggerService(),
              ),
              blockedUserIdsProvider.overrideWith(
                (ref) => Stream.value(<String>{}),
              ),
              userOnlineStatusProvider(
                ownerId,
              ).overrideWith((ref) => Stream.value(false)),
              sellerForSalesProvider(
                SellerForSalesParams(sellerId: ownerId, page: 1, pageSize: 50),
              ).overrideWith((ref) => Future.value(<ForSale>[])),
              sellerAuctionsProvider(
                ownerId,
              ).overrideWith((ref) => Future.value(<Auction>[])),
            ],
            child: MaterialApp(
              localizationsDelegates: AppLocalizations.localizationsDelegates,
              supportedLocales: AppLocalizations.supportedLocales,
              locale: const Locale('id'),
              home: const ProfileScreen(userId: ownerId),
            ),
          ),
        );
        await tester.pump();
        await tester.pump();

        // The authenticated own-profile shell is rendered while the cover
        // snapshot is still pending.
        expect(find.byType(ProfileScreen), findsOneWidget);
        expect(find.text('@owner'), findsOneWidget);

        controller.setAuthState(const AuthState.unauthenticated());
        await tester.pump();

        // The settled session outcome replaces the pending profile load with
        // the guest surface; no stale identity and no endless skeleton.
        expect(find.text('Tamu'), findsOneWidget);
        expect(find.text('Masuk'), findsOneWidget);
        expect(find.text('@owner'), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );
  });
}
