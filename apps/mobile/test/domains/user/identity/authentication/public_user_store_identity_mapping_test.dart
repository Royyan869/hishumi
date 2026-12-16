// PUBLIC VIEWED-PROFILE STORE IDENTITY — canonical mapper contract.
//
// Proves `UserApiMapper.toAuthUser(UserApiResponse.fromJson(...))` (the
// `profileViewDataProvider` pipeline behind `/user/{id}`) maps the public
// GET /api/v1/users/:id wire into AuthUser:
//   - `store_name` → `AuthUser.storeName` (trimmed; empty/whitespace → null;
//     NEVER a username fallback — a farm name is store truth, not handle);
//   - `store_image_url` → `AuthUser.storeImageUrl` (same rules);
//   - existing seller-state/lifecycle/capability mapping unchanged.
//
// Regression root cause: the mapper read `store_name` only to derive
// `hasSellerProfile` and dropped the value, so viewed seller profiles lost
// the farm name/photo even though the backend returned them (e.g. staging
// @royyan → "Rokoi").
//
// NOTE 4E-4: these tests previously exercised the same mapping through
// `AuthProfileRepository.getUserById` (the obsolete `userDataProvider`
// pipeline). The production chain it pinned is dead; the assertions now run
// against the canonical DTO+mapper so the regression stays locked without
// keeping the legacy repository path alive in tests.
//
// These tests exercise the CANONICAL path (parsed DTO → real mapper),
// not a hand-built AuthUser and not the separate /users/me contract.

import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/data/mappers/user_api_mapper.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

AuthUser _mapThroughCanonicalMapper(Map<String, dynamic> wire) {
  return UserApiMapper.toAuthUser(UserApiResponse.fromJson(wire));
}

Map<String, dynamic> _publicUserWire({
  String username = 'royyan',
  bool? isSeller,
  String? storeName,
  String? storeImageUrl,
  String lifecycle = 'active',
}) {
  return <String, dynamic>{
    'id': '1cd749ba-3c59-41af-b203-4a0b4cf77a9b',
    'username': username,
    'avatar_url': 'https://cdn.example.test/a.jpg',
    'email_verified': true,
    'account_status': 'active',
    'roles': <String>['user'],
    'created_at': '2026-01-01T00:00:00Z',
    'updated_at': '2026-01-01T00:00:00Z',
    'identity': <String, dynamic>{'lifecycle': lifecycle},
    'is_seller': ?isSeller,
    'store_name': ?storeName,
    'store_image_url': ?storeImageUrl,
  };
}

void main() {
  test(
    'activated seller: store name and store image survive the mapping',
    () {
      final user = _mapThroughCanonicalMapper(
        _publicUserWire(
          isSeller: true,
          storeName: '  Rokoi  ',
          storeImageUrl: ' https://cdn.example.test/farm.png ',
        ),
      );

      expect(user.storeName, 'Rokoi');
      expect(user.storeImageUrl, 'https://cdn.example.test/farm.png');
      // Existing mapping behaviour is preserved.
      expect(user.username, 'royyan');
      expect(user.hasSellerProfile, isTrue);
      expect(user.lifecycle, ContentLifecycle.active);
    },
  );

  test('absent store fields stay null — no fabricated farm identity', () {
    final user = _mapThroughCanonicalMapper(_publicUserWire(isSeller: true));

    expect(user.storeName, isNull);
    expect(user.storeImageUrl, isNull);
    expect(user.hasSellerProfile, isTrue);
  });

  test('empty or whitespace store fields collapse to null', () {
    final user = _mapThroughCanonicalMapper(
      _publicUserWire(isSeller: true, storeName: '   ', storeImageUrl: ''),
    );

    expect(user.storeName, isNull);
    expect(user.storeImageUrl, isNull);
  });

  test('ordinary user gets no farm identity from username alone', () {
    final user = _mapThroughCanonicalMapper(
      _publicUserWire(username: 'budiputra', isSeller: false),
    );

    expect(user.username, 'budiputra');
    expect(user.storeName, isNull);
    expect(user.storeImageUrl, isNull);
    // Activation rule unchanged: a public wire without store data never
    // yields a seller flag from username alone (nullable stays non-true).
    expect(user.hasSellerProfile == true, isFalse);
  });
}
