// ProfileSourceCard — canonical profile-source card contract.
//
// Locks the Owner design shared by Post and Chat:
//   - seller: dual avatar (personal + store photo from the canonical profile
//     stream), store name primary / @handle secondary, GatedSellerTier
//     payload value rendered via SellerTierBadge, rating from the canonical
//     provider with hide-not-fabricate,
//   - ordinary user: ONE personal avatar + @handle only,
//   - no Follow, no Profil/LIVE badges, no commerce frame,
//   - navigation stays caller-owned.
import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/rating/domain/entities/rating_entity.dart';
import 'package:hishumi/domains/social/rating/presentation/providers/rating_provider.dart'
    show getUserRatingSummaryProvider;
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show userApiDatasourceProvider;
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart'
    show ProfileViewData, profileViewDataProvider;
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/governance/seller_tier_badge.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/profile_avatar.dart';
import 'package:hishumi/shared/widgets/profile_source_card.dart';
import 'package:hishumi/shared/widgets/seller_dual_avatar.dart';
import 'package:hishumi/shared/widgets/seller_rating_stars.dart';

const String _userId = 'user-1';
const String _storeName = 'Acme Farm';
const String _handle = '@qiqijho';

ProfileLivePayload _sellerPayload({String? tier}) => ProfileLivePayload(
  username: 'qiqijho',
  avatarUrl: null,
  storeName: _storeName,
  isSeller: true,
  tier: tier,
  lifecycle: 'active',
);

ProfileLivePayload _ordinaryPayload() =>
    const ProfileLivePayload(username: 'budiputra', lifecycle: 'active');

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

/// Canonical datasource fake: counts GET /users/:id per userId.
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

/// Public seller wire for [userId] (backend inner `data` of GET /users/:id).
Map<String, dynamic> _publicSellerJson(String userId) => <String, dynamic>{
  'id': userId,
  'username': 'kios_maju',
  'avatar_url': null,
  'cover_photo_url': null,
  'followers_count': 0,
  'following_count': 0,
  'is_seller': true,
  'is_kyc_verified': false,
  'roles': ['user', 'seller'],
  'created_at': '2025-01-01T00:00:00.000Z',
  'identity': {
    'id': userId,
    'username': 'kios_maju',
    'lifecycle': 'active',
    'is_kyc_verified': false,
  },
  'store_name': 'Acme Farm',
  'store_image_url': 'https://cdn.example.test/farm.png',
};

Widget _card({
  required ProfileLivePayload payload,
  String userId = _userId,
  VoidCallback? onTap,
  bool compact = false,
  _FakeUserApiDatasource? datasource,
  Future<Result<RatingSummary>> Function(String userId)? rating,
  List<String>? ratingRequests,
}) {
  // Canonical source for the seller extension; defaults to a 404 so identity
  // tests never fetch.
  final ds = datasource ?? (_FakeUserApiDatasource()..errors[userId] = 'User not found');
  return ProviderScope(
    overrides: [
      userApiDatasourceProvider.overrideWithValue(ds),
      getUserRatingSummaryProvider.overrideWith((ref, String id) {
        ratingRequests?.add(id);
        if (rating != null) return rating(id);
        return Future.value(Result.success(_summary()));
      }),
    ],
    child: MaterialApp(
      theme: AppTheme.lightTheme,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: ProfileSourceCard(
          userId: userId,
          payload: payload,
          onTap: onTap,
          compact: compact,
        ),
      ),
    ),
  );
}

Future<void> _pump(WidgetTester tester, Widget card) async {
  await tester.pumpWidget(card);
  await tester.pumpAndSettle();
}

void main() {
  testWidgets(
    'seller renders dual avatar with store name primary and handle secondary',
    (tester) async {
      await _pump(tester, _card(payload: _sellerPayload(tier: 'pro')));

      expect(find.byType(SellerDualAvatar), findsOneWidget);
      // Store name is the PRIMARY identity line; the handle is secondary.
      expect(find.text(_storeName), findsOneWidget);
      expect(find.text(_handle), findsOneWidget);
      final Rect storeRect = tester.getRect(find.text(_storeName));
      final Rect handleRect = tester.getRect(find.text(_handle));
      expect(storeRect.top < handleRect.top, isTrue);
      // Tier rides the name row, trailing (label is l10n-dependent; the badge
      // widget + its pro icon are the stable contract).
      expect(find.byType(SellerTierBadge), findsOneWidget);
      expect(find.byIcon(Icons.star_rounded), findsOneWidget);
    },
  );

  testWidgets('seller store photo comes from the canonical provider', (
    tester,
  ) async {
    const farmPhoto = 'https://cdn.example.test/farm.png';
    final ds = _FakeUserApiDatasource()..responses[_userId] = _publicSellerJson(_userId);
    await _pump(
      tester,
      _card(
        payload: _sellerPayload(),
        datasource: ds,
      ),
    );

    final appImage = tester.widget<AppImage>(find.byType(AppImage));
    expect(appImage.imageUrl, farmPhoto);
    // Identity + extension from one GET; the legacy read path is deleted.
    expect(ds.calls[_userId], 1);
  });

  testWidgets('rating comes from the canonical provider with the card userId', (
    tester,
  ) async {
    final requests = <String>[];
    await _pump(
      tester,
      _card(payload: _sellerPayload(), ratingRequests: requests),
    );

    expect(requests, contains(_userId));
    expect(find.text('4.8 (125)'), findsOneWidget);
    // Five-star display, consistent with the Commerce Detail seller card.
    expect(find.byType(SellerRatingStars), findsOneWidget);
    for (var i = 0; i < 5; i++) {
      expect(find.byKey(ValueKey('seller-rating-star-$i')), findsOneWidget);
    }
  });

  testWidgets('zero SUCCESS renders five grey stars + 0.0 (0)', (tester) async {
    await _pump(
      tester,
      _card(
        payload: _sellerPayload(),
        rating: (_) async => Result.success(_summary(average: 0.0, total: 0)),
      ),
    );
    expect(find.byType(SellerRatingStars), findsOneWidget);
    expect(find.text('0.0 (0)'), findsOneWidget);
  });

  testWidgets('rating error stays hidden (no fake zero)', (tester) async {
    await _pump(
      tester,
      _card(
        payload: _sellerPayload(),
        rating: (_) async => Result.error('boom'),
      ),
    );
    expect(find.byType(SellerRatingStars), findsNothing);
    expect(find.textContaining('0.0'), findsNothing);
  });

  testWidgets('rating loading stays hidden (no fake zero)', (tester) async {
    final completer = Completer<Result<RatingSummary>>();
    await tester.pumpWidget(
      _card(payload: _sellerPayload(), rating: (_) => completer.future),
    );
    await tester.pump();
    expect(find.byType(SellerRatingStars), findsNothing);
  });

  testWidgets('ordinary user renders one personal avatar and handle only', (
    tester,
  ) async {
    await _pump(tester, _card(payload: _ordinaryPayload()));

    expect(find.byType(ProfileAvatar), findsOneWidget);
    expect(find.byType(SellerDualAvatar), findsNothing);
    expect(find.text(_handle), findsNothing);
    expect(find.text('@budiputra'), findsOneWidget);
    expect(find.byType(SellerTierBadge), findsNothing);
    expect(find.byIcon(Icons.star), findsNothing);
    expect(find.byIcon(Icons.storefront), findsNothing);
  });

  testWidgets('seller info block centers vertically against the dual avatar', (
    tester,
  ) async {
    await _pump(tester, _card(payload: _sellerPayload(tier: 'pro')));

    final Rect avatarRect = tester.getRect(find.byType(SellerDualAvatar));
    final Rect nameRect = tester.getRect(find.text(_storeName));
    final Rect ratingRect = tester.getRect(find.text('4.8 (125)'));

    final double infoCenterY = (nameRect.top + ratingRect.bottom) / 2;
    expect((avatarRect.center.dy - infoCenterY).abs() < 3, isTrue);
  });

  testWidgets(
    'ordinary handle centers vertically against the personal avatar',
    (tester) async {
      await _pump(tester, _card(payload: _ordinaryPayload()));

      final Rect avatarRect = tester.getRect(find.byType(ProfileAvatar));
      final Rect handleRect = tester.getRect(find.text('@budiputra'));
      expect((avatarRect.center.dy - handleRect.center.dy).abs() < 3, isTrue);
    },
  );

  testWidgets('seller without a gated tier shows no badge', (tester) async {
    await _pump(tester, _card(payload: _sellerPayload(tier: null)));

    expect(find.byType(SellerDualAvatar), findsOneWidget);
    expect(find.byType(SellerTierBadge), findsNothing);
  });

  testWidgets('card tap routes through the caller-owned onTap', (tester) async {
    var taps = 0;
    await _pump(tester, _card(payload: _sellerPayload(), onTap: () => taps++));

    await tester.tap(find.byType(ProfileSourceCard));
    await tester.pump();
    expect(taps, 1);
  });

  testWidgets('compact sizing keeps the same identity composition', (
    tester,
  ) async {
    await _pump(
      tester,
      _card(payload: _sellerPayload(tier: 'pro'), compact: true),
    );

    expect(find.byType(SellerDualAvatar), findsOneWidget);
    expect(find.text(_storeName), findsOneWidget);
    expect(find.byType(SellerTierBadge), findsOneWidget);
  });

  test('profile-card trees carry no Follow and no commerce frame', () {
    for (final path in [
      'lib/shared/widgets/profile_source_card.dart',
      'lib/domains/chat/chat/presentation/widgets/chat_resource_projection_card.dart',
      'lib/domains/social/post/presentation/widgets/post_resource_projection_card.dart',
    ]) {
      final source = File(path).readAsStringSync().replaceAll('\r\n', '\n');
      expect(source, isNot(contains('FollowButton')), reason: path);
      expect(source, isNot(contains('follow_button')), reason: path);
    }

    // The profile renderer itself owns no envelope badges or commerce shell.
    final card = File(
      'lib/shared/widgets/profile_source_card.dart',
    ).readAsStringSync().replaceAll('\r\n', '\n');
    expect(card, isNot(contains('CommerceMarketplaceCardShell')));
    expect(card, isNot(contains('CommerceMarketplaceCardBadge')));
    expect(card, isNot(contains("'LIVE'")));
    expect(card, isNot(contains("'Profil'")));
  });

  group('canonical viewed provider — single source', () {
    testWidgets('card uses the requested userId for the canonical GET', (
      tester,
    ) async {
      const otherId = 'user-77';
      final json = _publicSellerJson(otherId)..['username'] = 'warung_77';
      final ds = _FakeUserApiDatasource()..responses[otherId] = json;
      await _pump(
        tester,
        _card(
          payload: ProfileLivePayload(
            username: 'warung_77',
            storeName: 'Warung 77',
            isSeller: true,
            lifecycle: 'active',
          ),
          userId: otherId,
          datasource: ds,
        ),
      );

      expect(find.text('@warung_77'), findsOneWidget);
      expect(find.text('Warung 77'), findsOneWidget);
      expect(ds.calls[otherId], 1);
      expect(ds.calls[_userId], isNull);
    });

    testWidgets('loading keeps identity, store photo arrives with data', (
      tester,
    ) async {
      final pending = Completer<Map<String, dynamic>>();
      final ds = _LoadingDatasource(pending.future);
      await tester.pumpWidget(
        _card(payload: _sellerPayload(), datasource: ds),
      );
      await tester.pump();
      await tester.pump();

      // Identity is payload-driven, so it renders while the extension loads.
      expect(find.text(_handle), findsOneWidget);
      expect(find.text(_storeName), findsOneWidget);
      expect(ds.calls[_userId], 1);

      pending.complete(_publicSellerJson(_userId));
      await tester.pumpAndSettle();

      final appImage = tester.widget<AppImage>(find.byType(AppImage));
      expect(appImage.imageUrl, 'https://cdn.example.test/farm.png');
      expect(ds.calls[_userId], 1);
    });

    testWidgets('null/404 keeps identity, omits the store photo', (
      tester,
    ) async {
      final ds = _FakeUserApiDatasource()..errors[_userId] = 'User not found';
      await _pump(
        tester,
        _card(
          payload: _sellerPayload(),
          datasource: ds,
        ),
      );

      expect(find.text(_handle), findsOneWidget);
      expect(find.text(_storeName), findsOneWidget);
      expect(find.byType(AppImage), findsNothing);
    });

    testWidgets('error hides the store photo, keeps identity', (tester) async {
      await tester.binding.setSurfaceSize(const Size(1080, 2400));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            profileViewDataProvider(_userId).overrideWithValue(
              AsyncError<ProfileViewData?>(
                Exception('boom'),
                StackTrace.current,
              ),
            ),
            getUserRatingSummaryProvider.overrideWith(
              (ref, String id) => Future.value(Result.success(_summary())),
            ),
          ],
          child: MaterialApp(
            theme: AppTheme.lightTheme,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: Scaffold(
              body: ProfileSourceCard(
                userId: _userId,
                payload: _sellerPayload(),
              ),
            ),
          ),
        ),
      );
      await tester.pump();
      await tester.pump();

      expect(find.text(_handle), findsOneWidget);
      expect(find.text(_storeName), findsOneWidget);
      expect(find.byType(AppImage), findsNothing);
      expect(tester.takeException(), isNull);
    });
  });
}
