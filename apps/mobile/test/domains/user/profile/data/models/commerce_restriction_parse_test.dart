import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/commerce_restriction.dart';
import 'package:hishumi/domains/user/profile/data/mappers/user_api_mapper.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';

Map<String, dynamic> _baseJson({Map<String, dynamic>? restriction}) {
  return {
    'id': 'user-1',
    'email': 'self@example.com',
    'account_status': 'active',
    'roles': ['user'],
    'created_at': '2026-01-01T00:00:00.000Z',
    'updated_at': '2026-01-01T00:00:00.000Z',
    'commerce_restriction': ?restriction,
  };
}

void main() {
  group('commerce_restriction wire parsing', () {
    test('parses an active restriction with its deadline', () {
      final response = UserApiResponse.fromJson(
        _baseJson(
          restriction: {
            'status': 'active',
            'restricted_until': '2026-11-01T10:00:00Z',
          },
        ),
      );

      expect(response.commerceRestriction, isNotNull);
      expect(response.commerceRestriction!.status, 'active');
      expect(
        response.commerceRestriction!.restrictedUntil,
        DateTime.parse('2026-11-01T10:00:00Z'),
      );
    });

    test('historical row keeps inactive and its historical deadline', () {
      final response = UserApiResponse.fromJson(
        _baseJson(
          restriction: {
            'status': 'inactive',
            'restricted_until': '2026-01-15T08:00:00Z',
          },
        ),
      );

      expect(response.commerceRestriction, isNotNull);
      expect(response.commerceRestriction!.status, 'inactive');
      expect(
        response.commerceRestriction!.restrictedUntil,
        DateTime.parse('2026-01-15T08:00:00Z'),
      );
    });

    test('unknown status carries no deadline and maps to unknown', () {
      final response = UserApiResponse.fromJson(
        _baseJson(restriction: {'status': 'unknown'}),
      );

      expect(response.commerceRestriction, isNotNull);
      expect(response.commerceRestriction!.status, 'unknown');
      expect(response.commerceRestriction!.restrictedUntil, isNull);

      final user = UserApiMapper.toAuthUser(
        response,
        includeCommerceRestriction: true,
      );
      expect(
        user.commerceRestriction!.status,
        CommerceRestrictionStatus.unknown,
      );
    });

    test('a missing or malformed status fails closed to unknown', () {
      final missing = UserApiResponse.fromJson(
        _baseJson(restriction: {'restricted_until': '2026-11-01T10:00:00Z'}),
      );
      final malformed = UserApiResponse.fromJson(
        _baseJson(restriction: {'status': 'not-a-status'}),
      );

      expect(missing.commerceRestriction!.status, 'unknown');
      expect(malformed.commerceRestriction!.status, 'not-a-status');

      final missingUser = UserApiMapper.toAuthUser(
        missing,
        includeCommerceRestriction: true,
      );
      final malformedUser = UserApiMapper.toAuthUser(
        malformed,
        includeCommerceRestriction: true,
      );
      expect(
        missingUser.commerceRestriction!.status,
        CommerceRestrictionStatus.unknown,
      );
      expect(
        malformedUser.commerceRestriction!.status,
        CommerceRestrictionStatus.unknown,
      );
    });

    test('absent or null field does not fail parsing', () {
      final absent = UserApiResponse.fromJson(_baseJson());
      final explicitNull = UserApiResponse.fromJson(
        _baseJson()..['commerce_restriction'] = null,
      );

      expect(absent.commerceRestriction, isNull);
      expect(explicitNull.commerceRestriction, isNull);
    });

    test('a malformed deadline never crashes the snapshot', () {
      final response = UserApiResponse.fromJson(
        _baseJson(
          restriction: {'status': 'active', 'restricted_until': 'not-a-date'},
        ),
      );

      expect(response.commerceRestriction, isNotNull);
      expect(response.commerceRestriction!.status, 'active');
      expect(response.commerceRestriction!.restrictedUntil, isNull);
    });
  });

  group('self-only projection boundary', () {
    test('the self snapshot path projects the restriction into AuthUser', () {
      final response = UserApiResponse.fromJson(
        _baseJson(
          restriction: {
            'status': 'active',
            'restricted_until': '2026-11-01T10:00:00Z',
          },
        ),
      );

      final user = UserApiMapper.toAuthUser(
        response,
        includeCommerceRestriction: true,
      );

      expect(user.commerceRestriction, isNotNull);
      expect(
        user.commerceRestriction!.status,
        CommerceRestrictionStatus.active,
      );
      expect(
        user.commerceRestriction!.restrictedUntil,
        DateTime.parse('2026-11-01T10:00:00Z'),
      );
    });

    test(
      'the public profile path never projects restriction even if the key is present',
      () {
        final response = UserApiResponse.fromJson(
          _baseJson(
            restriction: {
              'status': 'active',
              'restricted_until': '2026-11-01T10:00:00Z',
            },
          ),
        );

        // Default = public profile consumer (GET /users/:id).
        final user = UserApiMapper.toAuthUser(response);

        expect(user.commerceRestriction, isNull);
      },
    );
  });
}
