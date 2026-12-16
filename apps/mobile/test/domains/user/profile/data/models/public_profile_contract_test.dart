import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/profile/data/mappers/user_api_mapper.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

/// Canonical contract tests for the PUBLIC profile response
/// (`GET /api/v1/users/:id`).
///
/// The backend emits a FLAT object (PublicUserResponse) inside the standard
/// `{success, data, timestamp}` envelope — there is NO nested `profile`
/// object. These fixtures mirror that inner `data` object exactly as the
/// backend produces it (see
/// backend/internal/identity/user/delivery/http/dto/user_response.go).
Map<String, dynamic> _fullPublicJson() => <String, dynamic>{
  'id': 'user-public-1',
  'username': 'kebun_maju',
  'bio': 'Petani milenial dari Bandung.',
  'avatar_url': 'https://cdn.example.com/avatars/user-public-1.jpg',
  'cover_photo_url': 'https://cdn.example.com/covers/user-public-1.jpg',
  'followers_count': 128,
  'following_count': 45,
  'is_seller': true,
  'is_kyc_verified': true,
  'roles': ['user', 'seller'],
  'created_at': '2025-03-10T08:00:00.000Z',
  'identity': {
    'id': 'user-public-1',
    'username': 'kebun_maju',
    'avatar_url': 'https://cdn.example.com/avatars/user-public-1.jpg',
    'lifecycle': 'active',
    'is_kyc_verified': true,
  },
  'seller_tier': 'pro',
  'store_name': 'Kebun Maju Farm',
  'store_image_url': 'https://cdn.example.com/stores/kebun-maju.jpg',
  'store_image_updated_at': '2025-06-01T10:00:00.000Z',
  'public_origin_line': 'Bandung, Jawa Barat',
  'public_map_location': {
    'label': 'Kebun Maju',
    'latitude': -6.9034,
    'longitude': 107.6132,
  },
  'social_media': {
    'instagram_handle': 'kebun.maju',
    'facebook_handle': 'Kebun Maju',
    'twitter_handle': null,
    'tiktok_handle': 'kebunmaju',
  },
};

/// Minimal public response: only the always-present keys.
Map<String, dynamic> _minimalPublicJson() => <String, dynamic>{
  'id': 'user-minimal-1',
  'username': 'plain_user',
  'followers_count': 0,
  'following_count': 0,
  'is_seller': false,
  'is_kyc_verified': false,
  'roles': ['user'],
  'created_at': '2025-01-01T00:00:00.000Z',
  'identity': {
    'id': 'user-minimal-1',
    'username': 'plain_user',
    'lifecycle': 'active',
    'is_kyc_verified': false,
  },
};

/// Self envelope as merged by UserApiDatasource.getCurrentUser:
/// `{user...}` + `profile...` flattened into one map (no `identity` key).
Map<String, dynamic> _selfEnvelopeJson() => <String, dynamic>{
  'id': 'user-self-1',
  'email': 'self@example.com',
  'phone_number': '+6281234567890',
  'account_status': 'active',
  'roles': ['user'],
  'seller_tier': 'elite',
  'has_seller_profile': true,
  'seller_subscription_status': 'active',
  'has_market_authority': true,
  'is_phone_verified': true,
  'is_email_verified': true,
  'created_at': '2024-12-01T00:00:00.000Z',
  'updated_at': '2025-07-01T00:00:00.000Z',
  'store_name': 'Toko Sendiri',
  'store_image_url': 'https://cdn.example.com/stores/self.jpg',
  'public_origin_line': 'Jakarta, DKI Jakarta',
  'cover_photo_url': 'https://cdn.example.com/covers/self.jpg',
  'commerce_restriction': {'status': 'inactive'},
  'profile': {
    'id': 'profile-self-1',
    'username': 'self_user',
    'bio': 'Bio milik sendiri.',
    'avatar_url': 'https://cdn.example.com/avatars/self.jpg',
    'cover_photo_url': 'https://cdn.example.com/covers/self-nested.jpg',
    'followers_count': 10,
    'following_count': 7,
    'gender': 'male',
    'preferred_lang': 'id',
    'social_media': {'instagram_handle': 'self.ig'},
  },
};

void main() {
  group('public flat response — full payload', () {
    test('parses every flat identity field', () {
      final response = UserApiResponse.fromJson(_fullPublicJson());

      expect(response.id, 'user-public-1');
      expect(response.username, 'kebun_maju');
      expect(response.publicBio, 'Petani milenial dari Bandung.');
      expect(
        response.publicAvatarUrl,
        'https://cdn.example.com/avatars/user-public-1.jpg',
      );
      expect(
        response.coverPhotoUrl,
        'https://cdn.example.com/covers/user-public-1.jpg',
      );
      expect(response.publicFollowersCount, 128);
      expect(response.publicFollowingCount, 45);
      expect(response.createdAt, DateTime.parse('2025-03-10T08:00:00.000Z'));
    });

    test('toAuthUser yields a complete viewed identity (no empties)', () {
      final user = UserApiMapper.toAuthUser(
        UserApiResponse.fromJson(_fullPublicJson()),
      );

      expect(user.id, 'user-public-1');
      expect(user.username, 'kebun_maju');
      expect(user.bio, 'Petani milenial dari Bandung.');
      expect(
        user.avatarUrl,
        'https://cdn.example.com/avatars/user-public-1.jpg',
      );
      expect(user.storeName, 'Kebun Maju Farm');
      expect(
        user.storeImageUrl,
        'https://cdn.example.com/stores/kebun-maju.jpg',
      );
      expect(user.isKycVerified, isTrue);
      expect(user.lifecycle, ContentLifecycle.active);
    });

    test('toProfileEntity maps cover, stats, origin, map, farm, social', () {
      final profile = UserApiMapper.toProfileEntity(
        UserApiResponse.fromJson(_fullPublicJson()),
      );

      expect(profile.userId, 'user-public-1');
      expect(
        profile.coverPhotoUrl,
        'https://cdn.example.com/covers/user-public-1.jpg',
      );
      expect(profile.stats.followersCount, 128);
      expect(profile.stats.followingCount, 45);
      expect(profile.publicOriginLine, 'Bandung, Jawa Barat');
      expect(profile.publicMapLocation, isNotNull);
      expect(profile.publicMapLocation!.latitude, closeTo(-6.9034, 1e-9));
      expect(profile.publicMapLocation!.longitude, closeTo(107.6132, 1e-9));
      expect(profile.farmInfo, isNotNull);
      expect(profile.farmInfo!.farmName, 'Kebun Maju Farm');
    });

    test('is_seller never implies market authority', () {
      final user = UserApiMapper.toAuthUser(
        UserApiResponse.fromJson(_fullPublicJson()),
      );

      // The public contract carries identity only; capability fields are
      // absent by design and must stay null.
      expect(user.hasSellerProfile, isTrue);
      expect(user.hasMarketAuthority, isNull);
      expect(user.sellerSubscriptionStatus, isNull);
    });
  });

  group('public response — omitted and null optionals', () {
    test('omitted optionals parse to empty defaults without crashing', () {
      final response = UserApiResponse.fromJson(_minimalPublicJson());

      expect(response.publicBio, isNull);
      expect(response.publicAvatarUrl, isNull);
      expect(response.coverPhotoUrl, isNull);
      expect(response.publicFollowersCount, 0);
      expect(response.publicFollowingCount, 0);
      expect(response.publicSocialMedia, isNull);
      expect(response.publicOriginLine, isNull);
      expect(response.publicMapLocation, isNull);
      expect(response.storeName, isNull);
      expect(response.sellerTier, isNull);
      expect(response.publicLifecycle, 'active');

      final user = UserApiMapper.toAuthUser(response);
      expect(user.username, 'plain_user');
      expect(user.bio, isNull);
      expect(user.avatarUrl, isNull);
      expect(user.lifecycle, ContentLifecycle.active);

      final profile = UserApiMapper.toProfileEntity(response);
      expect(profile.stats.followersCount, 0);
      expect(profile.contactInfo, isNull);
      expect(profile.farmInfo, isNull);
    });

    test('explicit nulls behave like omitted keys', () {
      final json = _fullPublicJson()
        ..['bio'] = null
        ..['avatar_url'] = null
        ..['cover_photo_url'] = null
        ..['public_origin_line'] = null
        ..['public_map_location'] = null
        ..['store_name'] = null
        ..['store_image_url'] = null
        ..['seller_tier'] = null
        ..['social_media'] = null;

      final response = UserApiResponse.fromJson(json);
      expect(response.publicBio, isNull);
      expect(response.publicAvatarUrl, isNull);
      expect(response.coverPhotoUrl, isNull);
      expect(response.publicSocialMedia, isNull);
      expect(response.storeName, isNull);

      final profile = UserApiMapper.toProfileEntity(response);
      // Flat identity scalars still map; only the nulled fields are empty.
      expect(profile.userId, 'user-public-1');
      expect(profile.contactInfo, isNull);
      expect(profile.farmInfo, isNull);
    });
  });

  group('public response — lifecycle', () {
    test('active lifecycle maps to active', () {
      final user = UserApiMapper.toAuthUser(
        UserApiResponse.fromJson(_fullPublicJson()),
      );
      expect(user.lifecycle, ContentLifecycle.active);
    });

    for (final wire in ['unavailable', 'removed']) {
      test('lifecycle "$wire" is preserved from identity', () {
        final json = _fullPublicJson();
        (json['identity'] as Map<String, dynamic>)['lifecycle'] = wire;

        final user = UserApiMapper.toAuthUser(
          UserApiResponse.fromJson(json),
        );
        expect(
          user.lifecycle,
          wire == 'active'
              ? ContentLifecycle.active
              : ContentLifecycle.values.byName(wire),
        );
      });
    }

    test('missing identity keeps the default (self envelope unaffected)', () {
      final response = UserApiResponse.fromJson(_selfEnvelopeJson());
      expect(response.publicLifecycle, isNull);
      final user = UserApiMapper.toAuthUser(response);
      expect(user.lifecycle, ContentLifecycle.active);
    });
  });

  group('public response — social handles reach ProfileEntity', () {
    test('flat social_media maps to contactInfo', () {
      final profile = UserApiMapper.toProfileEntity(
        UserApiResponse.fromJson(_fullPublicJson()),
      );

      final contact = profile.contactInfo;
      expect(contact, isNotNull);
      expect(contact!.instagramHandle, 'kebun.maju');
      expect(contact.facebookHandle, 'Kebun Maju');
      expect(contact.tiktokHandle, 'kebunmaju');
      expect(contact.twitterHandle, isNull);
      expect(contact.hasSocialMedia, isTrue);
      // No PII crosses the public boundary.
      expect(contact.maskedPhone, isNull);
      expect(contact.maskedEmail, isNull);
    });
  });

  group('no private leakage on the public path', () {
    test('public parser never fabricates email, phone, commerce, penalties',
        () {
      final user = UserApiMapper.toAuthUser(
        UserApiResponse.fromJson(_fullPublicJson()),
      );

      expect(user.email, isEmpty);
      expect(user.phoneNumber, isNull);
      expect(user.phoneVerifiedAt, isNull);
      expect(user.commerceRestriction, isNull);
      expect(user.totalPenaltyPoints, isNull);
      expect(user.activePenaltyPoints, isNull);
      expect(user.isPhoneVerified, isNull);
    });
  });

  group('self envelope regression', () {
    test('nested profile keeps precedence over flat keys', () {
      final response = UserApiResponse.fromJson(_selfEnvelopeJson());
      // Self envelope carries no flat identity scalars and no identity block.
      expect(response.publicBio, isNull);
      expect(response.publicAvatarUrl, isNull);
      expect(response.publicSocialMedia, isNull);
      expect(response.publicLifecycle, isNull);

      final user = UserApiMapper.toAuthUser(
        response,
        includeCommerceRestriction: true,
      );
      expect(user.username, 'self_user');
      expect(
        user.avatarUrl,
        'https://cdn.example.com/avatars/self.jpg',
      );
      expect(user.bio, 'Bio milik sendiri.');
      expect(user.email, 'self@example.com');
      expect(user.phoneNumber, '+6281234567890');
      expect(user.commerceRestriction, isNotNull);
      expect(user.hasSellerProfile, isTrue);
      expect(user.hasMarketAuthority, isTrue);
      expect(user.lifecycle, ContentLifecycle.active);
    });

    test('self profile entity still uses nested counts and social', () {
      final profile = UserApiMapper.toProfileEntity(
        UserApiResponse.fromJson(_selfEnvelopeJson()),
      );

      expect(profile.stats.followersCount, 10);
      expect(profile.stats.followingCount, 7);
      // Top-level self cover wins over the nested one (existing precedence).
      expect(
        profile.coverPhotoUrl,
        'https://cdn.example.com/covers/self.jpg',
      );
      expect(
        profile.contactInfo!.instagramHandle,
        'self.ig',
      );
      expect(profile.contactInfo!.maskedEmail, isNotNull);
      expect(profile.contactInfo!.maskedPhone, isNotNull);
    });
  });

  group('public account status fail-closed', () {
    test('public without account_status is never active', () {
      final json = _fullPublicJson();
      expect(json.containsKey('account_status'), isFalse);

      final user = UserApiMapper.toAuthUser(UserApiResponse.fromJson(json));

      expect(user.accountStatus, isNotNull);
      expect(user.accountStatus, isNot(AccountStatus.active));
      expect(user.accountStatus, AccountStatus.suspended);
    });

    test('public degraded keeps lifecycle and stays non-active', () {
      for (final wire in ['unavailable', 'removed']) {
        final json = _fullPublicJson();
        (json['identity'] as Map<String, dynamic>)['lifecycle'] = wire;

        final user = UserApiMapper.toAuthUser(
          UserApiResponse.fromJson(json),
        );

        expect(user.lifecycle, ContentLifecycle.values.byName(wire));
        expect(user.accountStatus, AccountStatus.suspended);
      }
    });

    test('public with explicit account_status parses per backend value', () {
      final json = _fullPublicJson()..['account_status'] = 'banned';

      final user = UserApiMapper.toAuthUser(UserApiResponse.fromJson(json));

      expect(user.accountStatus, AccountStatus.banned);
    });

    test('self with account status parses per backend value', () {
      final json = _selfEnvelopeJson()..['account_status'] = 'suspended';

      final user = UserApiMapper.toAuthUser(UserApiResponse.fromJson(json));

      expect(user.accountStatus, AccountStatus.suspended);
    });

    test('self without account status keeps historical default', () {
      final json = _selfEnvelopeJson()..remove('account_status');

      final user = UserApiMapper.toAuthUser(UserApiResponse.fromJson(json));

      // Historical self-envelope behavior: absent → active default.
      // Unchanged by the public fail-closed rule (no `identity` key here).
      expect(user.accountStatus, AccountStatus.active);
    });
  });
}
