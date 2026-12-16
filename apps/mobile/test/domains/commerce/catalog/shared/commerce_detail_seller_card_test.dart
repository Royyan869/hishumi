// CommerceDetailSellerCard — layout, Follow & rating contract.
//
// Locks the Owner-approved final design:
//   - store name + tier badge trailing on one row,
//   - handle below,
//   - canonical rating line (left) + canonical FollowButton (right) on one row,
//   - full-width origin row below the identity,
//   - chevron purged; card tap still routes to the seller profile,
//   - hide-not-fabricate for rating (loading/error/zero → nothing),
//   - Follow eligibility (self hidden, unauthenticated hidden) and
//     canonical mutation flow,
//   - user-axis degraded → redaction, no tap/origin/tier/follow/rating.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/presentation/labels/content_lifecycle_labels.dart';

import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_primitives.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_seller_card.dart';
import 'package:hishumi/domains/social/follow/data/follow_providers.dart'
    show followRepositoryProvider;
import 'package:hishumi/domains/social/follow/domain/repositories/i_follow_repository.dart';
import 'package:hishumi/domains/social/rating/domain/entities/rating_entity.dart';
import 'package:hishumi/domains/social/rating/presentation/providers/rating_provider.dart'
    show getUserRatingSummaryProvider;
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show userApiDatasourceProvider;
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart'
    show ProfileViewData, profileViewDataProvider;
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/governance/seller_tier_badge.dart';
import 'package:hishumi/shared/widgets/address_location_view.dart';
import 'package:hishumi/shared/widgets/follow_button.dart';
import 'package:hishumi/shared/widgets/seller_dual_avatar.dart';
import 'package:hishumi/shared/widgets/seller_rating_stars.dart';

const String _sellerId = 'seller-1';
const String _viewerId = 'viewer-9';
const String _storeName = 'Acme Farm';
const String _handle = '@qiqijho';
const String _origin = 'Magelang, Jawa Tengah';

class _RecordingNavigationHandler extends Fake implements NavigationHandler {
  final List<String> profileVisits = [];

  @override
  void navigateToUserProfile(String userId) => profileVisits.add(userId);
}

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);
  final AuthState _state;

  @override
  AuthState build() => _state;
}

AuthUser _user(String id) => AuthUser(
  id: id,
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
  email: '$id@example.com',
  username: id,
  isEmailVerified: true,
  roles: const [UserRole.user],
  provider: AuthProvider.email,
  lifecycle: ContentLifecycle.active,
);

/// In-memory follow authority — the notifier runs its REAL race/invalidation
/// logic over this fake; only the transport is substituted.
/// Canonical datasource fake: counts GET /users/:id per sellerId.
class _FakeUserApiDatasource extends UserApiDatasource {
  _FakeUserApiDatasource() : super(ApiClient());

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

/// Never-resolving datasource for the loading-state contract.
class _LoadingDatasource extends _FakeUserApiDatasource {
  _LoadingDatasource(this._pending);

  final Future<Map<String, dynamic>> _pending;

  @override
  Future<Result<UserApiResponse>> getUserById(String userId) async {
    calls[userId] = (calls[userId] ?? 0) + 1;
    final json = await _pending;
    return Result.success(UserApiResponse.fromJson(json));
  }
}

/// Canonical public seller wire for [_sellerId].
Map<String, dynamic> _publicSellerJson(String sellerId) => <String, dynamic>{
  'id': sellerId,
  'username': 'kios_maju',
  'bio': 'Bibit unggul.',
  'avatar_url': 'https://cdn.example.com/avatars/$sellerId.jpg',
  'cover_photo_url': null,
  'followers_count': 12,
  'following_count': 3,
  'is_seller': true,
  'is_kyc_verified': true,
  'roles': ['user', 'seller'],
  'created_at': '2025-04-01T10:00:00.000Z',
  'identity': {
    'id': sellerId,
    'username': 'kios_maju',
    'lifecycle': 'active',
    'is_kyc_verified': true,
  },
  'store_name': 'Toko Maju',
  'store_image_url': 'https://cdn.example.com/stores/$sellerId.jpg',
};

class _FakeFollowRepository implements IFollowRepository {
  _FakeFollowRepository({this.initialFollowing = false});

  final bool initialFollowing;
  final List<String> statusChecks = [];
  final List<String> followCalls = [];
  final List<String> unfollowCalls = [];

  @override
  Future<Result<bool>> checkFollowStatus({
    required String followerId,
    required String followingId,
  }) async {
    statusChecks.add(followingId);
    return Result.success(initialFollowing);
  }

  @override
  Future<Result<bool>> followUser({
    required String followerId,
    required String followingId,
  }) async {
    followCalls.add(followingId);
    return Result.success(true);
  }

  @override
  Future<Result<bool>> unfollowUser({
    required String followerId,
    required String followingId,
  }) async {
    unfollowCalls.add(followingId);
    return Result.success(true);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

RatingSummary _summary({double average = 4.8, int total = 125}) =>
    RatingSummary(
      totalRatings: total,
      averageRating: average,
      oneStarCount: 0,
      twoStarCount: 0,
      threeStarCount: 0,
      fourStarCount: 0,
      fiveStarCount: total,
    );

Widget _card({
  String sellerId = _sellerId,
  String? username = 'qiqijho',
  String? storeName = _storeName,
  String? avatarUrl,
  String? originLine = _origin,
  ContentLifecycle sellerUserLifecycle = ContentLifecycle.active,
  ContentLifecycle sellerTrustLifecycle = ContentLifecycle.active,
  String? tier,
  bool isKycVerified = false,
  required _RecordingNavigationHandler nav,
  AuthState auth = const AuthState.unauthenticated(),
  bool Function(String userId)? followInitially,
  _FakeFollowRepository? followRepo,
  Future<Result<RatingSummary>> Function(String userId)? ratingSummary,
  List<String>? ratingRequests,
  _FakeUserApiDatasource? datasource,
}) {
  final follow =
      followRepo ??
      _FakeFollowRepository(
        initialFollowing: followInitially?.call(sellerId) ?? false,
      );
  // Canonical source for every profile read on this card. Defaults to a
  // 404 so tests that render from entity props alone never fetch identity.
  final ds = datasource ?? (_FakeUserApiDatasource()..errors[sellerId] = 'User not found');

  return ProviderScope(
    overrides: [
      navigationHandlerProvider.overrideWithValue(nav),
      authControllerProvider.overrideWith(() => _FakeAuthController(auth)),
      followRepositoryProvider.overrideWithValue(follow),
      userApiDatasourceProvider.overrideWithValue(ds),
      getUserRatingSummaryProvider.overrideWith((ref, String userId) {
        ratingRequests?.add(userId);
        if (ratingSummary != null) return ratingSummary(userId);
        return Future.value(Result.success(_summary()));
      }),
    ],
    child: MaterialApp(
      theme: AppTheme.lightTheme,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: CommerceDetailSellerCard(
          sellerId: sellerId,
          username: username,
          storeName: storeName,
          avatarUrl: avatarUrl,
          originLine: originLine,
          sellerUserLifecycle: sellerUserLifecycle,
          sellerTrustLifecycle: sellerTrustLifecycle,
          tier: tier,
          isKycVerified: isKycVerified,
        ),
      ),
    ),
  );
}

Future<void> _pump(WidgetTester tester, Widget card) async {
  await tester.pumpWidget(card);
  await tester.pumpAndSettle();
}

AuthState get _viewerAuth =>
    AuthState.authenticated(_user(_viewerId), emailVerified: true);

void main() {
  testWidgets('canonical public KYC true renders the Verified badge', (
    tester,
  ) async {
    await _pump(
      tester,
      _card(
        nav: _RecordingNavigationHandler(),
        auth: _viewerAuth,
        isKycVerified: true,
      ),
    );

    expect(find.byIcon(Icons.verified), findsOneWidget);
  });

  testWidgets('canonical public KYC false renders no Verified badge', (
    tester,
  ) async {
    await _pump(
      tester,
      _card(
        nav: _RecordingNavigationHandler(),
        auth: _viewerAuth,
        isKycVerified: false,
      ),
    );

    expect(find.byIcon(Icons.verified), findsNothing);
  });

  testWidgets('chevron is purged from the card', (tester) async {
    await _pump(
      tester,
      _card(nav: _RecordingNavigationHandler(), tier: 'pro', auth: _viewerAuth),
    );

    expect(find.byIcon(Icons.chevron_right), findsNothing);
  });

  testWidgets('store name renders with tier badge trailing on its row', (
    tester,
  ) async {
    await _pump(
      tester,
      _card(nav: _RecordingNavigationHandler(), tier: 'pro', auth: _viewerAuth),
    );

    expect(find.text(_storeName), findsOneWidget);
    expect(find.text(_handle), findsOneWidget);

    final Rect nameRect = tester.getRect(find.text(_storeName));
    final Rect badgeRect = tester.getRect(find.byType(SellerTierBadge));

    // Same visual row as the store name, on its right side.
    expect((badgeRect.center.dy - nameRect.center.dy).abs() < 16, isTrue);
    expect(badgeRect.left > nameRect.left, isTrue);
    expect(badgeRect.right >= nameRect.right, isTrue);
  });

  testWidgets(
    'info block centers vertically against the combined dual avatar',
    (tester) async {
      await _pump(
        tester,
        _card(nav: _RecordingNavigationHandler(), auth: _viewerAuth),
      );

      final Rect avatarRect = tester.getRect(find.byType(SellerDualAvatar));
      final Rect nameRect = tester.getRect(find.text(_storeName));
      final Rect ratingRect = tester.getRect(find.text('4.8 (125)'));

      // The info column spans store-name top → rating text bottom; its center
      // must match the dual-avatar center (combined personal + store height),
      // never top-aligned.
      final double infoCenterY = (nameRect.top + ratingRect.bottom) / 2;
      expect((avatarRect.center.dy - infoCenterY).abs() < 3, isTrue);
    },
  );

  testWidgets('tier badge hides when trust lifecycle is degraded', (
    tester,
  ) async {
    await _pump(
      tester,
      _card(
        nav: _RecordingNavigationHandler(),
        tier: 'pro',
        sellerTrustLifecycle: ContentLifecycle.unavailable,
        auth: _viewerAuth,
      ),
    );

    expect(find.text(_storeName), findsOneWidget);
    expect(find.byType(SellerTierBadge), findsNothing);
  });

  testWidgets(
    'rating lives in the identity column; Follow sits on its own row below',
    (tester) async {
      await _pump(
        tester,
        _card(nav: _RecordingNavigationHandler(), auth: _viewerAuth),
      );

      final Finder ratingText = find.text('4.8 (125)');
      final Finder follow = find.byType(FollowButton);
      expect(ratingText, findsOneWidget);
      expect(follow, findsOneWidget);

      final Rect avatarRect = tester.getRect(find.byType(SellerDualAvatar));
      final Rect ratingRect = tester.getRect(ratingText);
      final Rect followRect = tester.getRect(follow);

      // Rating is inside the identity block (beside the avatar), NOT beside
      // Follow (Owner diagram — side-by-side cannot fit 320dp cards).
      expect(ratingRect.top < avatarRect.bottom, isTrue);
      // Follow is on its own row below the identity block, left-aligned.
      expect(followRect.top >= avatarRect.bottom - 1, isTrue);
      final Rect cardRect = tester.getRect(
        find.byType(CommerceDetailSectionCard),
      );
      expect((followRect.left - cardRect.left).abs() < 40, isTrue);
      expect(followRect.right <= cardRect.right + 1, isTrue);
      expect(ratingRect.left >= cardRect.left - 1, isTrue);
    },
  );

  testWidgets(
    'rating reads the canonical summary provider with the card sellerId',
    (tester) async {
      final requests = <String>[];
      await _pump(
        tester,
        _card(
          nav: _RecordingNavigationHandler(),
          auth: _viewerAuth,
          ratingRequests: requests,
        ),
      );

      expect(requests, contains(_sellerId));
      expect(find.text('4.8 (125)'), findsOneWidget);
      // Five-star display: four full gold + fifth at 0.8 partial fill.
      expect(find.byType(SellerRatingStars), findsOneWidget);
      for (var i = 0; i < 5; i++) {
        expect(find.byKey(ValueKey('seller-rating-star-$i')), findsOneWidget);
      }
    },
  );

  testWidgets('zero-rating SUCCESS renders five grey stars + 0.0 (0)', (
    tester,
  ) async {
    await _pump(
      tester,
      _card(
        nav: _RecordingNavigationHandler(),
        auth: _viewerAuth,
        ratingSummary: (_) async =>
            Result.success(_summary(average: 0.0, total: 0)),
      ),
    );

    // A confirmed empty summary is data, not absence: five grey stars and
    // the canonical zero values render.
    expect(find.byType(SellerRatingStars), findsOneWidget);
    expect(find.text('0.0 (0)'), findsOneWidget);
    expect(find.byType(FollowButton), findsOneWidget);
  });

  testWidgets('rating error hides the line (no fake zero)', (tester) async {
    // Failed Result inside a successful future (AsyncData carrying error).
    await _pump(
      tester,
      _card(
        nav: _RecordingNavigationHandler(),
        auth: _viewerAuth,
        ratingSummary: (_) async => Result.error('boom'),
      ),
    );

    expect(find.byIcon(Icons.star), findsNothing);
    expect(find.textContaining('0.0'), findsNothing);

    // Thrown future (AsyncError) — same treatment.
    await _pump(
      tester,
      _card(
        nav: _RecordingNavigationHandler(),
        auth: _viewerAuth,
        ratingSummary: (_) async => throw Exception('network down'),
      ),
    );

    expect(find.byIcon(Icons.star), findsNothing);
    expect(find.textContaining('0.0'), findsNothing);
  });

  testWidgets('rating loading hides the line (no fake zero)', (tester) async {
    final completer = Completer<Result<RatingSummary>>();
    await tester.pumpWidget(
      _card(
        nav: _RecordingNavigationHandler(),
        auth: _viewerAuth,
        ratingSummary: (_) => completer.future,
      ),
    );
    await tester.pump();

    expect(find.byIcon(Icons.star), findsNothing);
    expect(find.textContaining('0.0'), findsNothing);
  });

  testWidgets('follow status comes from the canonical authority', (
    tester,
  ) async {
    await _pump(
      tester,
      _card(
        nav: _RecordingNavigationHandler(),
        auth: _viewerAuth,
        followInitially: (_) => true,
      ),
    );

    expect(find.text('Mengikuti'), findsOneWidget);
    expect(find.text('Ikuti'), findsNothing);
  });

  testWidgets('follow tap runs the canonical mutation exactly once', (
    tester,
  ) async {
    final followRepo = _FakeFollowRepository(initialFollowing: false);
    await _pump(
      tester,
      _card(
        nav: _RecordingNavigationHandler(),
        auth: _viewerAuth,
        followRepo: followRepo,
      ),
    );
    expect(find.text('Ikuti'), findsOneWidget);

    await tester.tap(find.text('Ikuti'));
    await tester.pumpAndSettle();

    expect(followRepo.followCalls, [_sellerId]);
    expect(followRepo.unfollowCalls, isEmpty);
    expect(find.text('Mengikuti'), findsOneWidget);
  });

  testWidgets('unfollow tap runs the canonical mutation exactly once', (
    tester,
  ) async {
    final followRepo = _FakeFollowRepository(initialFollowing: true);
    await _pump(
      tester,
      _card(
        nav: _RecordingNavigationHandler(),
        auth: _viewerAuth,
        followRepo: followRepo,
      ),
    );
    expect(find.text('Mengikuti'), findsOneWidget);

    await tester.tap(find.text('Mengikuti'));
    await tester.pumpAndSettle();

    expect(followRepo.unfollowCalls, [_sellerId]);
    expect(followRepo.followCalls, isEmpty);
    expect(find.text('Ikuti'), findsOneWidget);
  });

  testWidgets('self-follow is hidden (own For Sale)', (tester) async {
    await _pump(
      tester,
      _card(
        nav: _RecordingNavigationHandler(),
        sellerId: _viewerId,
        auth: _viewerAuth,
      ),
    );

    // FollowButton mounts but renders SizedBox.shrink() for the owner —
    // no label, no affordance (domain self-follow contract).
    expect(find.text('Ikuti'), findsNothing);
    expect(find.text('Mengikuti'), findsNothing);
    expect(tester.getSize(find.byType(FollowButton)), Size.zero);
    // Rating still shows — it is not viewer-scoped.
    expect(find.text('4.8 (125)'), findsOneWidget);
  });

  testWidgets('unauthenticated viewer sees no follow action', (tester) async {
    await _pump(
      tester,
      _card(
        nav: _RecordingNavigationHandler(),
        auth: const AuthState.unauthenticated(),
      ),
    );

    expect(find.text('Ikuti'), findsNothing);
    expect(find.text('Mengikuti'), findsNothing);
    // Rating is public truth — still rendered for guests.
    expect(find.text('4.8 (125)'), findsOneWidget);
  });

  testWidgets('card tap navigates to the seller profile', (tester) async {
    final nav = _RecordingNavigationHandler();
    await _pump(tester, _card(nav: nav, auth: _viewerAuth));

    await tester.tap(find.text(_storeName));
    await tester.pump();

    expect(nav.profileVisits, [_sellerId]);
  });

  testWidgets(
    'user-axis degraded: redaction shown, no tap/origin/tier/follow/rating',
    (tester) async {
      await _pump(
        tester,
        _card(
          nav: _RecordingNavigationHandler(),
          sellerUserLifecycle: ContentLifecycle.unavailable,
          originLine: _origin,
          tier: 'pro',
          auth: _viewerAuth,
        ),
      );

      expect(
        find.text(
          contentLifecycleRedactionLabel(
            lookupAppLocalizations(const Locale('id')),
            ContentLifecycle.unavailable,
          ),
        ),
        findsOneWidget,
      );
      expect(find.byType(InkWell), findsNothing);
      expect(find.byType(AddressLocationView), findsNothing);
      expect(find.text(_origin), findsNothing);
      expect(find.byType(SellerTierBadge), findsNothing);
      expect(find.byType(FollowButton), findsNothing);
      expect(find.byIcon(Icons.star), findsNothing);
      expect(find.text(_storeName), findsNothing);
    },
  );

  testWidgets('origin row sits below the identity and spans the card width', (
    tester,
  ) async {
    await _pump(
      tester,
      _card(nav: _RecordingNavigationHandler(), auth: _viewerAuth),
    );

    final Finder identityRow = find.byType(InkWell).first;
    final Finder origin = find.byType(AddressLocationView);
    expect(origin, findsOneWidget);

    final Rect rowRect = tester.getRect(identityRow);
    final Rect originRect = tester.getRect(origin);
    expect(originRect.top >= rowRect.bottom - 1, isTrue);
    expect(
      find.descendant(of: find.byType(InkWell), matching: origin),
      findsNothing,
    );

    final Rect avatarRect = tester.getRect(find.byType(SellerDualAvatar));
    expect((originRect.left - avatarRect.left).abs() < 1, isTrue);
    expect(originRect.width > avatarRect.width, isTrue);
  });

  testWidgets('null origin hides the row without leaving a gap', (
    tester,
  ) async {
    await _pump(
      tester,
      _card(
        nav: _RecordingNavigationHandler(),
        originLine: null,
        auth: _viewerAuth,
      ),
    );

    expect(find.byType(AddressLocationView), findsNothing);
    expect(find.text(_origin), findsNothing);
  });

  testWidgets(
    'no identity truth renders SizedBox.shrink() (hide, never fabricate)',
    (tester) async {
      await _pump(
        tester,
        _card(
          nav: _RecordingNavigationHandler(),
          username: null,
          storeName: null,
          originLine: _origin,
          auth: _viewerAuth,
        ),
      );

      expect(find.byType(CommerceDetailSectionCard), findsNothing);
      expect(find.byType(AddressLocationView), findsNothing);
      expect(tester.getSize(find.byType(CommerceDetailSellerCard)), Size.zero);
    },
  );

  testWidgets('no overflow at 320dp with long origin and rating', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(320 * 3, 640 * 3);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);

    await _pump(
      tester,
      _card(
        nav: _RecordingNavigationHandler(),
        originLine: 'Kabupaten Temanggung, Jawa Tengah, Indonesia',
        auth: _viewerAuth,
        tier: 'pro',
      ),
    );

    expect(tester.takeException(), isNull);
    expect(find.byType(FollowButton), findsOneWidget);
    expect(find.byType(AddressLocationView), findsOneWidget);
  });

  group('canonical viewed provider — single source', () {
    testWidgets('fallback identity renders from one canonical GET', (
      tester,
    ) async {
      final ds = _FakeUserApiDatasource()
        ..responses[_sellerId] = _publicSellerJson(_sellerId);

      await _pump(
        tester,
        _card(
          nav: _RecordingNavigationHandler(),
          auth: _viewerAuth,
          username: null,
          avatarUrl: null,
          datasource: ds,

        ),
      );

      // Identity comes from the canonical provider, not the entity.
      expect(find.text('@kios_maju'), findsOneWidget);
      // One GET serves the whole card (identity + store extension below).
      expect(ds.calls[_sellerId], 1);

    });

    testWidgets('farm photo and avatar come from the canonical snapshot', (
      tester,
    ) async {
      final ds = _FakeUserApiDatasource()
        ..responses[_sellerId] = _publicSellerJson(_sellerId);

      await _pump(
        tester,
        _card(
          nav: _RecordingNavigationHandler(),
          auth: _viewerAuth,
          username: null,
          avatarUrl: null,
          datasource: ds,

        ),
      );

      final dual = tester.widget<SellerDualAvatar>(
        find.byType(SellerDualAvatar),
      );
      expect(
        dual.identity.storeImageUrl,
        'https://cdn.example.com/stores/$_sellerId.jpg',
      );
      expect(
        dual.identity.avatarUrl,
        'https://cdn.example.com/avatars/$_sellerId.jpg',
      );
      expect(ds.calls[_sellerId], 1);
    });

    testWidgets('loading shows the placeholder, never a fabricated card', (
      tester,
    ) async {
      final pending = Completer<Map<String, dynamic>>();
      final ds = _LoadingDatasource(pending.future);
      await tester.pumpWidget(
        _card(
          nav: _RecordingNavigationHandler(),
          auth: _viewerAuth,
          username: null,
          avatarUrl: null,
          datasource: ds,
        ),
      );
      await tester.pump();
      await tester.pump();

      expect(find.text('Memuat...'), findsOneWidget);
      expect(find.text(_storeName), findsNothing);
      expect(ds.calls[_sellerId], 1);
    });

    testWidgets('404 hides the card', (tester) async {
      final ds = _FakeUserApiDatasource()..errors[_sellerId] = 'User not found';

      await _pump(
        tester,
        _card(
          nav: _RecordingNavigationHandler(),
          auth: _viewerAuth,
          username: null,
          storeName: null,
          avatarUrl: null,
          originLine: _origin,
          datasource: ds,
        ),
      );

      expect(find.byType(CommerceDetailSectionCard), findsNothing);
      expect(ds.calls[_sellerId], 1);
    });

    testWidgets('non-404 error hides the card', (tester) async {
      await tester.binding.setSurfaceSize(const Size(1080, 2400));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            navigationHandlerProvider.overrideWithValue(
              _RecordingNavigationHandler(),
            ),
            authControllerProvider.overrideWith(
              () => _FakeAuthController(_viewerAuth),
            ),
            followRepositoryProvider.overrideWithValue(
              _FakeFollowRepository(),
            ),
            profileViewDataProvider(_sellerId).overrideWithValue(
              AsyncError<ProfileViewData?>(
                Exception('boom'),
                StackTrace.current,
              ),
            ),
            getUserRatingSummaryProvider.overrideWith(
              (ref, String userId) => Future.value(Result.success(_summary())),
            ),
          ],
          child: MaterialApp(
            theme: AppTheme.lightTheme,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: Scaffold(
              body: CommerceDetailSellerCard(
                sellerId: _sellerId,
                username: null,
                storeName: null,
                avatarUrl: null,
                sellerUserLifecycle: ContentLifecycle.active,
                sellerTrustLifecycle: ContentLifecycle.active,
              ),
            ),
          ),
        ),
      );
      await tester.pump();
      await tester.pump();

      // Error is hidden, never a fake identity — same contract as before.
      expect(find.byType(CommerceDetailSectionCard), findsNothing);
      expect(tester.takeException(), isNull);
    });
  });
}
