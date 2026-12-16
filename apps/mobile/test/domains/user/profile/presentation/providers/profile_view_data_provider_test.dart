import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show userApiDatasourceProvider;
import 'package:hishumi/domains/user/profile/presentation/providers/address_book_revision_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/services/logger_service.dart';

/// Fake datasource: one entry per userId, call counting, error injection.
/// Mirrors the backend inner `data` object of GET /users/:id (PublicUserResponse).
class _FakeUserApiDatasource extends UserApiDatasource {
  _FakeUserApiDatasource()
    : super(ApiClient(logger: LoggerService.instance));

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

Map<String, dynamic> _publicUser(String userId) => <String, dynamic>{
  'id': userId,
  'username': 'viewer_target',
  'bio': 'Bio target.',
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
    'username': 'viewer_target',
    'lifecycle': 'active',
    'is_kyc_verified': true,
  },
  'seller_tier': 'pro',
  'store_name': 'Toko Target',
  'store_image_url': 'https://cdn.example.com/stores/$userId.jpg',
  'public_origin_line': 'Bandung, Jawa Barat',
  'public_map_location': {
    'label': 'Kios',
    'latitude': -6.9,
    'longitude': 107.6,
  },
  'social_media': {'instagram_handle': 'toko.target'},
};

ProviderContainer _container(_FakeUserApiDatasource ds) {
  final container = ProviderContainer(
    overrides: [userApiDatasourceProvider.overrideWithValue(ds)],
  );
  addTearDown(container.dispose);
  return container;
}

void main() {
  group('canonical viewed provider — single GET, single response', () {
    test('one load performs exactly one GET and maps identity + extension', () async {
      const userId = 'u-canonical-1';
      final ds = _FakeUserApiDatasource()
        ..responses[userId] = _publicUser(userId);
      final container = _container(ds);

      final view = await container.read(
        profileViewDataProvider(userId).future,
      );

      expect(ds.calls[userId], 1);
      expect(view, isNotNull);
      // Identity from the same response.
      expect(view!.user.username, 'viewer_target');
      expect(view.user.bio, 'Bio target.');
      expect(
        view.user.avatarUrl,
        'https://cdn.example.com/avatars/$userId.jpg',
      );
      expect(view.user.lifecycle, ContentLifecycle.active);
      expect(view.user.isKycVerified, isTrue);
      expect(view.user.hasSellerProfile, isTrue);
      expect(view.user.hasMarketAuthority, isNull);
      // Extension from the SAME response (no second request possible).
      expect(
        view.profile.coverPhotoUrl,
        'https://cdn.example.com/covers/$userId.jpg',
      );
      expect(view.profile.stats.followersCount, 12);
      expect(view.profile.publicOriginLine, 'Bandung, Jawa Barat');
      expect(view.profile.publicMapLocation, isNotNull);
      expect(view.profile.farmInfo!.farmName, 'Toko Target');
      expect(
        view.profile.contactInfo!.instagramHandle,
        'toko.target',
      );
    });

    test('two consumers on the same userId share one GET while cached', () async {
      const userId = 'u-canonical-2';
      final ds = _FakeUserApiDatasource()
        ..responses[userId] = _publicUser(userId);
      final container = _container(ds);

      // Two independent subscriptions, as ProfileScreen + AboutTab do.
      final sub1 = container.listen(profileViewDataProvider(userId), (_, _) {});
      final sub2 = container.listen(profileViewDataProvider(userId), (_, _) {});
      addTearDown(sub1.close);
      addTearDown(sub2.close);

      final first = await container.read(
        profileViewDataProvider(userId).future,
      );
      final second = await container.read(
        profileViewDataProvider(userId).future,
      );

      expect(ds.calls[userId], 1);
      expect(identical(first, second), isTrue);
    });

    test('different userIds fetch isolated family data', () async {
      final ds = _FakeUserApiDatasource()
        ..responses['u-a'] = _publicUser('u-a')
        ..responses['u-b'] = (_publicUser('u-b')..['username'] = 'other_user');
      final container = _container(ds);

      final a = await container.read(profileViewDataProvider('u-a').future);
      final b = await container.read(profileViewDataProvider('u-b').future);

      expect(ds.calls['u-a'], 1);
      expect(ds.calls['u-b'], 1);
      expect(a!.user.username, 'viewer_target');
      expect(b!.user.username, 'other_user');
    });

    test('degraded lifecycle is preserved end to end', () async {
      const userId = 'u-canonical-3';
      final json = _publicUser(userId);
      (json['identity'] as Map<String, dynamic>)['lifecycle'] = 'unavailable';
      final ds = _FakeUserApiDatasource()..responses[userId] = json;
      final container = _container(ds);

      final view = await container.read(
        profileViewDataProvider(userId).future,
      );

      expect(view!.user.lifecycle, ContentLifecycle.unavailable);
      // Fail-closed account status, never active for public.
      expect(view.user.accountStatus?.name, isNot('active'));
    });
  });

  group('canonical viewed provider — 404 and error semantics', () {
    test('HTTP 404 surfaces as null (unavailable), not an error', () async {
      const userId = 'u-missing';
      final ds = _FakeUserApiDatasource()
        ..errors[userId] = 'User not found (404)';
      final container = _container(ds);

      final view = await container.read(
        profileViewDataProvider(userId).future,
      );

      expect(view, isNull);
    });

    test('non-404 failure surfaces as AsyncError, never a fake profile', () async {
      const userId = 'u-broken';
      final ds = _FakeUserApiDatasource()
        ..errors[userId] = 'Internal Server Error (500)';
      final container = _container(ds);

      Object? seenError;
      final sub = container.listen(
        profileViewDataProvider(userId),
        (_, _) {},
        onError: (e, _) => seenError = e,
      );
      addTearDown(sub.close);

      // NOTE: Riverpod retries a failed FutureProvider on a backoff timer, so
      // `.future` never settles on a persistent error and pumpAndSettle would
      // wait forever. Observe the surfaced AsyncError instead of awaiting it.
      await Future<void>.delayed(const Duration(milliseconds: 300));

      final async = container.read(profileViewDataProvider(userId));
      expect(async.hasError, isTrue);
      expect(async.hasValue, isFalse);
      expect(seenError ?? async.error, isA<Exception>());
      expect(ds.calls[userId] ?? 0, greaterThanOrEqualTo(1));

      // Recover to a settled success state so no retry timer is pending at
      // teardown — and prove the same provider recovers without re-creation.
      ds.errors.remove(userId);
      ds.responses[userId] = _publicUser(userId);
      container.invalidate(profileViewDataProvider);
      final recovered = await container.read(
        profileViewDataProvider(userId).future,
      );
      expect(recovered, isNotNull);
      expect(recovered!.user.username, 'viewer_target');
    });
  });

  group('canonical viewed provider — invalidation and freshness', () {
    test('invalidate refetches exactly once (post-edit contract)', () async {
      const userId = 'u-canonical-4';
      final ds = _FakeUserApiDatasource()
        ..responses[userId] = _publicUser(userId);
      final container = _container(ds);

      final before = await container.read(
        profileViewDataProvider(userId).future,
      );
      expect(before!.user.bio, 'Bio target.');
      expect(ds.calls[userId], 1);

      // Backend state changed by the edit (new bio persisted server-side).
      final updated = _publicUser(userId)..['bio'] = 'Bio baru sesudah edit.';
      ds.responses[userId] = updated;

      // Same call the edit flow makes (auth_controller invalidates the family).
      container.invalidate(profileViewDataProvider);
      final after = await container.read(
        profileViewDataProvider(userId).future,
      );

      expect(ds.calls[userId], 2);
      expect(after!.user.bio, 'Bio baru sesudah edit.');
      expect(after.profile.coverPhotoUrl, isNotNull);
    });

    test('address-book revision bump refetches the snapshot', () async {
      const userId = 'u-canonical-5';
      final ds = _FakeUserApiDatasource()
        ..responses[userId] = _publicUser(userId);
      final container = _container(ds);

      await container.read(profileViewDataProvider(userId).future);
      expect(ds.calls[userId], 1);

      container.read(addressBookRevisionProvider.notifier).bump();
      await container.read(profileViewDataProvider(userId).future);

      expect(ds.calls[userId], 2);
    });
  });
}
