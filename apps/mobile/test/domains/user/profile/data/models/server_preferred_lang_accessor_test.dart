import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';

/// B5.1-B T1 — null-preserving server locale accessor.
///
/// `UserProfileApiResponse.preferredLang` defaults to `'id'` for rendering and
/// therefore cannot distinguish "server has no preference" from an explicit
/// `"id"`. `serverPreferredLang` preserves that distinction for the B5.1-A
/// initial-sync contract: only null authorizes pushing the local preference.
Map<String, dynamic> _profileJson({Object? preferredLang = _absent}) =>
    <String, dynamic>{
      'id': 'user-1',
      'username': 'kebun_maju',
      if (preferredLang != _absent) 'preferred_lang': preferredLang,
    };

const _absent = Object();

void main() {
  group('UserProfileApiResponse.serverPreferredLang', () {
    test('absent key yields null', () {
      final res = UserProfileApiResponse.fromJson(_profileJson());
      expect(res.serverPreferredLang, isNull);
    });

    test('explicit null yields null', () {
      final res = UserProfileApiResponse.fromJson(
        _profileJson(preferredLang: null),
      );
      expect(res.serverPreferredLang, isNull);
    });

    test('explicit "id" yields "id"', () {
      final res = UserProfileApiResponse.fromJson(
        _profileJson(preferredLang: 'id'),
      );
      expect(res.serverPreferredLang, 'id');
    });

    test('explicit "en" yields "en"', () {
      final res = UserProfileApiResponse.fromJson(
        _profileJson(preferredLang: 'en'),
      );
      expect(res.serverPreferredLang, 'en');
    });

    test('legacy getter still defaults absent/null to "id"', () {
      expect(
        UserProfileApiResponse.fromJson(_profileJson()).preferredLang,
        'id',
      );
      expect(
        UserProfileApiResponse.fromJson(
          _profileJson(preferredLang: null),
        ).preferredLang,
        'id',
      );
    });

    test('legacy getter still passes "id" and "en" through', () {
      expect(
        UserProfileApiResponse.fromJson(
          _profileJson(preferredLang: 'id'),
        ).preferredLang,
        'id',
      );
      expect(
        UserProfileApiResponse.fromJson(
          _profileJson(preferredLang: 'en'),
        ).preferredLang,
        'en',
      );
    });
  });
}
