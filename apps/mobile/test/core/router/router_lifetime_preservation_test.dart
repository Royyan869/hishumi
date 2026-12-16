import 'package:firebase_core/firebase_core.dart';
// ignore: depend_on_referenced_packages
import 'package:firebase_core_platform_interface/test.dart';
import 'package:firebase_auth/firebase_auth.dart' hide AuthProvider;
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/app.dart';
import 'package:hishumi/core/core.dart' hide NotificationEntity;
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/domains/commerce/catalog/auction/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/my_bids_response_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/my_bids_provider.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/screens/create_for_sale_screen.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/screens/for_sale_detail_screen.dart';
import 'package:hishumi/domains/social/post/post.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/domains/social/follow/data/follow_providers.dart';
import 'package:hishumi/domains/social/follow/domain/entities/follow_entity.dart';
import 'package:hishumi/domains/social/follow/domain/repositories/i_follow_repository.dart';
import 'package:hishumi/domains/social/rating/data/rating_providers.dart';
import 'package:hishumi/domains/social/rating/domain/entities/rating_entity.dart';
import 'package:hishumi/domains/social/rating/domain/repositories/i_rating_repository.dart';
import 'package:hishumi/domains/social/rating/presentation/providers/rating_provider.dart';
import 'package:hishumi/domains/user/identity/authentication/data/auth_providers.dart'
    as auth_data
    show authRepositoryProvider;
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show userSyncServiceProvider;
import 'package:hishumi/domains/user/profile/domain/entities/profile_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/profile_screen.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/settings_screen.dart';
import 'package:hishumi/domains/user/profile/data/services/user_sync_service.dart';
import 'package:hishumi/domains/system/notification/data/notification_providers.dart';
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/domain/repositories/i_notification_repository.dart';
import 'package:hishumi/domains/system/notification/services/fcm_service.dart';
import 'package:hishumi/domains/system/notification/services/local_notification_service.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/providers/saved_item_query_providers.dart';
import 'package:hishumi/features/marketplace/marketplace.dart';
import 'package:hishumi/features/home/home.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/providers/authenticated_account_provider.dart'
    show authenticatedUserProvider;

const _profileUserId = '00000000-0000-0000-0000-00000000a001';
const _sellerUserId = '00000000-0000-0000-0000-00000000a002';
const _forSaleId = 'for-sale-001';

AuthUser _buildUser({
  required String id,
  required bool hasSellerProfile,
  required bool hasMarketAuthority,
  DateTime? updatedAt,
}) {
  final now = DateTime.utc(2026, 7, 31, 6);
  return AuthUser(
    id: id,
    createdAt: now,
    updatedAt: updatedAt ?? now,
    email: '$id@example.com',
    username: hasSellerProfile ? 'seller_user' : 'profile_user',
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    hasSellerProfile: hasSellerProfile,
    hasMarketAuthority: hasMarketAuthority,
    sellerSubscriptionStatus: hasMarketAuthority == true ? 'active' : 'none',
    roles: hasSellerProfile == true
        ? const [UserRole.user]
        : const [UserRole.user],
    provider: AuthProvider.email,
    lifecycle: ContentLifecycle.active,
  );
}

AuthStateAuthenticated _buildAuthenticatedState(AuthUser user) {
  return AuthState.authenticated(user, emailVerified: true)
      as AuthStateAuthenticated;
}

ProfileEntity _buildProfileEntity(String userId) {
  final now = DateTime.utc(2026, 7, 31, 6);
  return ProfileEntity(
    id: userId,
    userId: userId,
    joinedAt: now,
    stats: const ProfileStats(followersCount: 0, followingCount: 0),
    verification: const UserVerificationInfo(
      isPhoneVerified: false,
      isEmailVerified: false,
      badges: <ProfileBadge>[],
    ),
  );
}

ForSale _buildForSale() {
  final now = DateTime.utc(2026, 7, 31, 6);
  return ForSale(
    forSaleId: _forSaleId,
    productId: 'product-001',
    title: 'Showa Koi 30cm',
    description: 'Premium showa for lifecycle preservation proof.',
    price: 1500000,
    stock: 1,
    inventoryModel: ForSaleInventoryModel.inventory,
    sellerId: _sellerUserId,
    sellerUsername: 'seller_user',
    sellerFarmName: 'Acme Farm',
    sellerAvatar: null,
    sellerUserLifecycle: ContentLifecycle.active,
    sellerTrustLifecycle: ContentLifecycle.active,
    sellerTier: null,
    status: ForSaleStatus.active,
    visibility: ForSaleVisibility.public,
    isNegotiable: true,
    preparationTime: PreparationTime.days1_3,
    createdAt: now,
    updatedAt: now,
    variety: 'Showa',
    sizeCm: 30,
    ageMonths: 14,
    gender: 'female',
    breeder: 'Kohaku Lab',
    bloodline: 'Matsunosuke',
  );
}

Auction _buildAuction() {
  final now = DateTime.utc(2026, 7, 31, 6);
  return Auction(
    id: 'auction-001',
    sellerId: _sellerUserId,
    sellerUsername: 'seller_user',
    sellerFarmName: 'Acme Farm',
    sellerAvatar: null,
    sellerUserLifecycle: ContentLifecycle.active,
    sellerTrustLifecycle: ContentLifecycle.active,
    title: 'Auction Showa 28cm',
    description: 'Auction preview item.',
    media: const [],
    koiDetails: const KoiDetails(
      variety: 'Showa',
      sizeInCm: 28,
      ageInMonths: 12,
      gender: 'female',
    ),
    openingBid: 1000000,
    currentBid: 0,
    bidIncrement: 100000,
    buyNowPrice: null,
    startTime: now,
    endTime: now.add(const Duration(hours: 24)),
    status: AuctionStatus.active,
    createdAt: now,
  );
}

class _NoopLoggerService implements ILoggerService {
  const _NoopLoggerService();

  Result<void> _ok() => Result.success(null);

  @override
  Future<Result<void>> clearLogs() async => _ok();

  @override
  Future<Result<void>> debug(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _ok();

  @override
  Future<void> debugCallingGetCurrentUser() async {}

  @override
  Future<void> debugGetCurrentUserFailed(
    String userId,
    String? errorMessage,
  ) async {}

  @override
  Future<void> debugGetCurrentUserSuccess(
    String userId,
    bool isEmailVerified,
  ) async {}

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
  Future<void> log(String message, {LogLevel level = LogLevel.debug}) async {}

  @override
  Future<Result<void>> setLogLevel(LogLevel level) async => _ok();

  @override
  Future<Result<void>> warning(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _ok();
}

class _NoopAnalyticsRepository implements IAnalyticsRepository {
  const _NoopAnalyticsRepository();

  Result<void> _ok() => Result.success(null);

  @override
  Future<Result<void>> logEvent(
    String eventName, {
    Map<String, dynamic>? parameters,
    String? userId,
  }) async => _ok();

  @override
  Future<Result<void>> logScreenView({
    required String screenName,
    String? screenClass,
  }) async => _ok();
}

class _FakeAuthRepository extends Fake implements IAuthRepository {}

class _FakeLocalStorageService extends Fake implements ILocalStorageService {}

class _FakeFcmService extends Fake implements FcmService {}

class _FakeLocalNotificationService extends Fake
    implements LocalNotificationService {}

class _FakeFirebaseUser extends Fake implements User {
  _FakeFirebaseUser(this.uid);

  @override
  final String uid;

  @override
  Future<String> getIdToken([bool forceRefresh = false]) async => 'token';

  @override
  Future<void> reload() async {}
}

class _FakeFirebaseAuth extends Fake implements FirebaseAuth {
  _FakeFirebaseAuth(this._currentUser);

  final User? _currentUser;

  @override
  User? get currentUser => _currentUser;
}

class _HarnessUserSyncService extends UserSyncService {
  _HarnessUserSyncService({
    required AuthUser syncUser,
    required FirebaseAuth firebaseAuth,
  }) : _syncUser = syncUser,
       super(
         firebaseAuth: firebaseAuth,
         datasource: UserApiDatasource(
           ApiClient(logger: const _NoopLoggerService()),
           logger: const _NoopLoggerService(),
         ),
         logger: const _NoopLoggerService(),
         localStorage: _FakeLocalStorageService(),
       );

  final AuthUser _syncUser;

  @override
  Future<Result<AuthUser>> getCurrentUser() async {
    return Result.success(_syncUser);
  }
}

class _HarnessAuthController extends AuthController {
  _HarnessAuthController({required this.authState, required this.firebaseUser});

  final AuthStateAuthenticated authState;
  final User? firebaseUser;

  @override
  bool get shouldInitializeAuthListener => false;

  @override
  User? get activeFirebaseUser => firebaseUser;

  @override
  AuthState build() {
    super.build();
    return authState;
  }
}

class _FakeHomeRepository implements HomeRepository {
  @override
  Future<FeedPage> getFeedPage({
    int limit = 20,
    String? currentUserId,
    bool loadMore = false,
  }) async {
    return const FeedPage(items: <FeedItem>[], hasMore: false);
  }

  @override
  Stream<List<FeedItem>> watchFeedItems({
    int limit = 20,
    String? currentUserId,
  }) {
    return const Stream<List<FeedItem>>.empty();
  }

  @override
  Future<void> refreshFeedItems() async {}
}

class _FakePostRepository implements PostRepository {
  @override
  Future<Result<Post>> createPost({
    required String authorId,
    String? authorUsername,
    String? authorAvatarUrl,
    required String post,
    List<MediaEntity> media = const [],
    List<String> tags = const [],
    List<MentionOccurrence> mentions = const [],
    List<String> taggedUserIds = const [],
    PostSettings settings = const PostSettings(),
    PostLocationInfo? location,
    String? idempotencyKey,
  }) async => Result.error('not used');

  @override
  Future<Result<void>> deletePost(String postId) async =>
      Result.error('not used');

  @override
  Future<Result<Post>> getPostById(String postId) async =>
      Result.error('not used');

  @override
  Future<Result<List<Post>>> getPosts({
    int? limit,
    int? offset,
    String? location,
    PostStatus? status,
  }) async => Result.success(const <Post>[]);

  @override
  Future<Result<List<Post>>> getPostsByAuthor(
    String authorId, {
    int? limit,
    int? offset,
  }) async => Result.success(const <Post>[]);

  @override
  Future<Result<PostAuthorPage>> getPostsByAuthorPaged(
    String authorId, {
    int limit = 20,
    String? cursor,
  }) async => Result.success(
    const PostAuthorPage(items: <Post>[], nextCursor: null, hasMore: false),
  );

  @override
  Future<Result<List<Post>>> getPostsByLocation({
    required String location,
    int? limit,
  }) async => Result.success(const <Post>[]);

  @override
  Future<Result<PostPage>> getTrendingPosts({
    int limit = 20,
    String? cursor,
  }) async => Result.success(
    const PostPage(items: <Post>[], nextCursor: null, hasMore: false),
  );

  // PostRepository.searchPosts was removed: content-domain search is
  // served by the unified Search feature (features/search). The fake must
  // not resurrect the old API.

  @override
  Future<Result<Post>> updatePost(String postId, Post post) async =>
      Result.error('not used');

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _FakeNotificationRepository extends Fake
    implements INotificationRepository {
  @override
  Future<Result<List<NotificationEntity>>> getNotifications({
    required String userId,
    int limit = 20,
  }) async => Result.success(const <NotificationEntity>[]);

  @override
  Future<Result<int>> markAsRead({required String notificationId}) async =>
      Result.success(0);

  @override
  Future<Result<int>> markAsReadByEntity({
    required String userId,
    required String entityType,
    required String entityId,
  }) async => Result.success(0);

  @override
  Future<Result<int>> markAllAsRead({required String userId}) async =>
      Result.success(0);

  @override
  Future<Result<int>> getUnreadCount({required String userId}) async =>
      Result.success(0);


  @override
  Future<Result<int>> deleteNotification({required String notificationId}) =>
      Future.value(Result.success(0));
}

class _FakeFollowRepository extends Fake implements IFollowRepository {
  @override
  Future<Result<bool>> followUser({
    required String followerId,
    required String followingId,
  }) async => Result.success(true);

  @override
  Future<Result<bool>> unfollowUser({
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
  Future<Result<FollowListPage>> getFollowing({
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
      followersCount: 0,
      followingCount: 0,
      lastUpdated: DateTime.utc(2026, 1, 1),
    ),
  );

  @override
  Future<Result<List<FollowableUser>>> searchUsers({
    required String query,
    String? currentUserId,
    UserType? filterByType,
    int limit = 20,
  }) async => Result.success(const <FollowableUser>[]);

  @override
  Future<Result<bool>> checkFollowStatus({
    required String followerId,
    required String followingId,
  }) async => Result.success(false);

  @override
  Stream<List<FollowableUser>> watchFollowers(String userId) =>
      Stream.value(const <FollowableUser>[]);

  @override
  Stream<List<FollowableUser>> watchFollowing(String userId) =>
      Stream.value(const <FollowableUser>[]);

  @override
  Stream<FollowStats> watchFollowStats(String userId) => Stream.value(
    FollowStats(
      userId: userId,
      followersCount: 0,
      followingCount: 0,
      lastUpdated: DateTime.utc(2026, 1, 1),
    ),
  );
}

class _FakeRatingRepository implements IRatingRepository {
  @override
  Future<Result<Rating>> createRatingForOrder({
    required String orderId,
    required int ratingValue,
    String? comment,
  }) async => Result.error('not used');

  @override
  Future<Result<List<Rating>>> getRatingsReceived({
    required String sellerId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async => Result.success(const <Rating>[]);

  @override
  Future<Result<List<Rating>>> getRatingsGivenByUser({
    required String userId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async => Result.success(const <Rating>[]);

  @override
  Future<Result<List<Rating>>> getRatingsGiven({
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async => Result.success(const <Rating>[]);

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
  Future<Result<Rating?>> getRatingForOrder({required String orderId}) async =>
      Result.success(null);
}

Future<ProviderContainer> _buildContainer({
  required AuthStateAuthenticated authState,
  required AuthUser syncUser,
  required ForSale forSale,
  required Auction auction,
}) async {
  final fakeFirebaseUser = _FakeFirebaseUser(syncUser.id);
  final registry = NavigationRegistryImpl();
  registerHomeTab(registry);
  registerMarketplaceTab(registry);

  final overrides = [
    authControllerProvider.overrideWith(
      () => _HarnessAuthController(
        authState: authState,
        firebaseUser: fakeFirebaseUser,
      ),
    ),
    auth_data.authRepositoryProvider.overrideWithValue(_FakeAuthRepository()),
    loggerServiceProvider.overrideWithValue(const _NoopLoggerService()),
    coreAnalyticsRepositoryProvider.overrideWithValue(
      const _NoopAnalyticsRepository(),
    ),
    localStorageServiceProvider.overrideWithValue(_FakeLocalStorageService()),
    webSocketServiceProvider.overrideWithValue(
      WebSocketService(baseUrl: 'ws://example.invalid'),
    ),
    notificationRepositoryProvider.overrideWithValue(
      _FakeNotificationRepository(),
    ),
    // The shell's badge reads are not the subject of this router test; without
    // fakes they reach the real HTTP client, fail to parse the stub response,
    // and Riverpod schedules a retry timer past the test body.
    savedItemsCountProvider.overrideWith(
      (ref, userId) async => Result.success(0),
    ),
    myBidsProvider.overrideWith(
      (ref, userId) async => const MyBidsResponseDto(items: [], activeCount: 0),
    ),
    followRepositoryProvider.overrideWithValue(_FakeFollowRepository()),
    fcmServiceProvider.overrideWithValue(_FakeFcmService()),
    localNotificationServiceProvider.overrideWithValue(
      _FakeLocalNotificationService(),
    ),
    apiClientProvider.overrideWithValue(
      ApiClient(logger: const _NoopLoggerService()),
    ),
    navigationRegistryProvider.overrideWithValue(registry),
    homeRepositoryProvider.overrideWithValue(_FakeHomeRepository()),
    postRepositoryProvider.overrideWithValue(_FakePostRepository()),
    ratingRepositoryProvider.overrideWithValue(_FakeRatingRepository()),
    profileViewDataProvider.overrideWith((ref, userId) async {
      if (userId != _profileUserId && userId != _sellerUserId) {
        return null;
      }
      final user = userId == _profileUserId
          ? _buildUser(
              id: _profileUserId,
              hasSellerProfile: false,
              hasMarketAuthority: false,
            )
          : _buildUser(
              id: _sellerUserId,
              hasSellerProfile: true,
              hasMarketAuthority: true,
            );
      return ProfileViewData(user: user, profile: _buildProfileEntity(userId));
    }),
    forSalesProvider.overrideWith((ref, params) async {
      return [forSale];
    }),
    marketplaceForSalePageProvider.overrideWith((ref, params) async {
      return CommercePromotionPage<ForSale>(items: [forSale]);
    }),
    marketplaceAuctionsProvider.overrideWith((ref) async {
      return [auction];
    }),
    marketplaceAuctionPageProvider.overrideWith((ref) async {
      return CommercePromotionPage<Auction>(items: [auction]);
    }),
    forSaleDetailProvider.overrideWith((ref, forSaleId) async {
      if (forSaleId == forSale.forSaleId) {
        return forSale;
      }
      return null;
    }),
    getUserRatingSummaryProvider.overrideWith((ref, userId) async {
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
    }),
    userSyncServiceProvider.overrideWithValue(
      _HarnessUserSyncService(
        syncUser: syncUser,
        firebaseAuth: _FakeFirebaseAuth(fakeFirebaseUser),
      ),
    ),
  ];

  return ProviderContainer(overrides: overrides);
}

Widget _buildApp(ProviderContainer container) {
  return UncontrolledProviderScope(
    container: container,
    child: const HiShumiApp(),
  );
}

Future<void> _pumpHarness(
  WidgetTester tester,
  ProviderContainer container,
) async {
  await tester.binding.setSurfaceSize(const Size(1600, 2400));
  addTearDown(() async {
    await tester.binding.setSurfaceSize(null);
  });
  await tester.pumpWidget(_buildApp(container));
  await tester.pumpAndSettle();
}

Future<void> _refreshSamePrincipal(
  WidgetTester tester,
  ProviderContainer container,
) async {
  await container.read(authControllerProvider.notifier).forceRefreshAuthState();
  await tester.pumpAndSettle();
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  setUpAll(() async {
    setupFirebaseCoreMocks();
    await Firebase.initializeApp();
    await initializeRouterModules();
  });

  testWidgets(
    '/profile keeps the same screen and router identity after same-principal refresh',
    (tester) async {
      final user = _buildUser(
        id: _profileUserId,
        hasSellerProfile: false,
        hasMarketAuthority: false,
      );
      final refreshedUser = user;
      final container = await _buildContainer(
        authState: _buildAuthenticatedState(user),
        syncUser: refreshedUser,
        forSale: _buildForSale(),
        auction: _buildAuction(),
      );
      addTearDown(container.dispose);

      await _pumpHarness(tester, container);
      final router = container.read(goRouterProvider);
      router.go(RoutePaths.profile);
      await tester.pumpAndSettle();

      expect(find.byType(ProfileScreen), findsOneWidget);
      final profileState = tester.state(find.byType(ProfileScreen));
      final routerBefore = container.read(goRouterProvider);

      await _refreshSamePrincipal(tester, container);

      expect(container.read(goRouterProvider), same(routerBefore));
      expect(tester.state(find.byType(ProfileScreen)), same(profileState));
    },
  );

  // Design note: SettingsScreen no longer hosts any SwitchListTile (the
  // 'Show Online Status' toggle was removed from the settings design), so the
  // refresh contract for /settings is screen + router IDENTITY preservation.
  testWidgets(
    '/settings keeps screen and router identity after same-principal refresh',
    (tester) async {
      final user = _buildUser(
        id: _profileUserId,
        hasSellerProfile: false,
        hasMarketAuthority: false,
      );
      final refreshedUser = user;
      final container = await _buildContainer(
        authState: _buildAuthenticatedState(user),
        syncUser: refreshedUser,
        forSale: _buildForSale(),
        auction: _buildAuction(),
      );
      addTearDown(container.dispose);

      await _pumpHarness(tester, container);
      container.read(goRouterProvider).go(RoutePaths.settings);
      await tester.pumpAndSettle();

      expect(find.byType(SettingsScreen), findsOneWidget);
      final settingsState = tester.state(find.byType(SettingsScreen));
      final routerBefore = container.read(goRouterProvider);

      await _refreshSamePrincipal(tester, container);

      expect(container.read(goRouterProvider), same(routerBefore));
      expect(tester.state(find.byType(SettingsScreen)), same(settingsState));
    },
  );

  testWidgets(
    'for-sale detail stays mounted and router identity stays stable',
    (tester) async {
      final user = _buildUser(
        id: _profileUserId,
        hasSellerProfile: false,
        hasMarketAuthority: false,
      );
      final refreshedUser = user;
      final forSale = _buildForSale();
      final container = await _buildContainer(
        authState: _buildAuthenticatedState(user),
        syncUser: refreshedUser,
        forSale: forSale,
        auction: _buildAuction(),
      );
      addTearDown(container.dispose);

      await _pumpHarness(tester, container);
      container.read(goRouterProvider).go('/for-sale/${forSale.forSaleId}');
      await tester.pumpAndSettle();

      expect(find.byType(ForSaleDetailScreen), findsOneWidget);
      final detailState = tester.state(find.byType(ForSaleDetailScreen));
      final routerBefore = container.read(goRouterProvider);

      await _refreshSamePrincipal(tester, container);

      expect(container.read(goRouterProvider), same(routerBefore));
      expect(tester.state(find.byType(ForSaleDetailScreen)), same(detailState));
    },
  );

  testWidgets(
    'create forSale form keeps text state after same-principal refresh',
    (tester) async {
      final sellerUser = _buildUser(
        id: _sellerUserId,
        hasSellerProfile: true,
        hasMarketAuthority: true,
      );
      final refreshedSeller = sellerUser;
      final container = await _buildContainer(
        authState: _buildAuthenticatedState(sellerUser),
        syncUser: refreshedSeller,
        forSale: _buildForSale(),
        auction: _buildAuction(),
      );
      addTearDown(container.dispose);

      await _pumpHarness(tester, container);
      container.read(goRouterProvider).go(RoutePaths.createForSale);
      await tester.pumpAndSettle();

      expect(find.byType(CreateForSaleScreen), findsOneWidget);
      final createState = tester.state(find.byType(CreateForSaleScreen));
      final titleField = find.byType(TextFormField).first;

      await tester.enterText(titleField, 'Lifecycle Proof ForSale');
      await tester.pump();

      expect(find.text('Lifecycle Proof ForSale'), findsWidgets);
      final routerBefore = container.read(goRouterProvider);

      await _refreshSamePrincipal(tester, container);

      expect(container.read(goRouterProvider), same(routerBefore));
      expect(tester.state(find.byType(CreateForSaleScreen)), same(createState));
      expect(find.text('Lifecycle Proof ForSale'), findsWidgets);
    },
  );

  testWidgets(
    'shell route keeps branch selection and shell identity after same-principal refresh',
    (tester) async {
      final user = _buildUser(
        id: _profileUserId,
        hasSellerProfile: false,
        hasMarketAuthority: false,
      );
      final refreshedUser = user;
      final container = await _buildContainer(
        authState: _buildAuthenticatedState(user),
        syncUser: refreshedUser,
        forSale: _buildForSale(),
        auction: _buildAuction(),
      );
      addTearDown(container.dispose);

      await _pumpHarness(tester, container);
      container.read(goRouterProvider).go(RoutePaths.home);
      await tester.pumpAndSettle();

      expect(find.byType(MainScreen), findsOneWidget);
      final mainState = tester.state(find.byType(MainScreen));

      await tester.tap(
        find.descendant(
          of: find.byType(BottomNavigationBar),
          matching: find.byIcon(Icons.storefront_outlined),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.byType(MarketplaceScreen), findsOneWidget);

      final routerBefore = container.read(goRouterProvider);
      await _refreshSamePrincipal(tester, container);

      expect(container.read(goRouterProvider), same(routerBefore));
      expect(tester.state(find.byType(MainScreen)), same(mainState));
      expect(find.byType(MarketplaceScreen), findsOneWidget);
    },
  );

  // Regression lock for the "screenshot → loading → splash → home" bug.
  // The router used to be rebuilt (brand-new GoRouter at initialLocation
  // /splash) on EVERY auth state change, so a single mid-session refresh was
  // enough to throw the user off whatever screen they were on. A refresh that
  // actually CHANGES the user must keep both the router instance and the open
  // route.
  testWidgets(
    'mid-session authority refresh keeps router identity and the open route',
    (tester) async {
      final user = _buildUser(
        id: _profileUserId,
        hasSellerProfile: false,
        hasMarketAuthority: true,
      );
      final refreshedUser = _buildUser(
        id: _profileUserId,
        hasSellerProfile: false,
        hasMarketAuthority: false,
      );
      expect(
        refreshedUser,
        isNot(user),
        reason: 'sanity: the refresh must actually change authority',
      );

      final container = await _buildContainer(
        authState: _buildAuthenticatedState(user),
        syncUser: refreshedUser,
        forSale: _buildForSale(),
        auction: _buildAuction(),
      );
      addTearDown(container.dispose);

      await _pumpHarness(tester, container);
      container.read(goRouterProvider).go(RoutePaths.settings);
      await tester.pumpAndSettle();

      expect(find.byType(SettingsScreen), findsOneWidget);
      final settingsState = tester.state(find.byType(SettingsScreen));
      final routerBefore = container.read(goRouterProvider);

      // Real resume path: forceRefreshAuthState() publishes a NEW
      // authenticated state because the fresh user's authority differs from
      // the cached one.
      await container
          .read(authControllerProvider.notifier)
          .forceRefreshAuthState();
      await tester.pumpAndSettle();

      expect(
        container.read(authenticatedUserProvider)?.hasMarketAuthority,
        isFalse,
        reason: 'sanity: the fresh authority must have landed',
      );
      expect(container.read(goRouterProvider), same(routerBefore));
      expect(
        find.byType(SettingsScreen),
        findsOneWidget,
        reason: 'a session refresh must not eject the user to /splash → /home',
      );
      expect(tester.state(find.byType(SettingsScreen)), same(settingsState));
    },
  );
}
