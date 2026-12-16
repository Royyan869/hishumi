import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';

AuthUser _user({CommerceRestriction? restriction}) {
  return AuthUser(
    id: 'user-1',
    createdAt: DateTime(2026),
    updatedAt: DateTime(2026),
    email: 'self@example.com',
    username: 'selfuser',
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    commerceRestriction: restriction,
  );
}

void main() {
  group('AuthUser commerce restriction state', () {
    test('active → null is a state change (refresh must republish)', () {
      final before = _user(
        restriction: CommerceRestriction(
          status: CommerceRestrictionStatus.active,
          restrictedUntil: DateTime(2099),
        ),
      );
      final after = _user();

      expect(after != before, isTrue);
    });

    test('active → inactive historical row is a state change', () {
      final before = _user(
        restriction: CommerceRestriction(
          status: CommerceRestrictionStatus.active,
          restrictedUntil: DateTime(2099),
        ),
      );
      final after = _user(
        restriction: CommerceRestriction(
          status: CommerceRestrictionStatus.inactive,
          restrictedUntil: DateTime(2026),
        ),
      );

      expect(after != before, isTrue);
    });

    test('active → unknown is a state change', () {
      final before = _user(
        restriction: CommerceRestriction(
          status: CommerceRestrictionStatus.active,
          restrictedUntil: DateTime(2099),
        ),
      );
      final after = _user(
        restriction: const CommerceRestriction(
          status: CommerceRestrictionStatus.unknown,
        ),
      );

      expect(after != before, isTrue);
    });

    test('copyWith can explicitly CLEAR a previous restriction', () {
      final before = _user(
        restriction: CommerceRestriction(
          status: CommerceRestrictionStatus.active,
          restrictedUntil: DateTime(2099),
        ),
      );

      final after = before.copyWith(clearCommerceRestriction: true);

      expect(after.commerceRestriction, isNull);
    });

    test('copyWith without a new value preserves the restriction', () {
      final restriction = CommerceRestriction(
        status: CommerceRestrictionStatus.active,
        restrictedUntil: DateTime(2099),
      );
      final before = _user(restriction: restriction);

      final after = before.copyWith(username: 'renamed');

      expect(after.commerceRestriction, restriction);
    });
  });
}
