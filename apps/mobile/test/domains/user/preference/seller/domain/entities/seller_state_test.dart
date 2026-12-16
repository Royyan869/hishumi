// Seller identity is defined by ACTIVATION (ONE authority: seller_subscriptions).
//
// A user who saved store data but never successfully paid is NOT a Seller: the
// backend emits hasSellerProfile=false, sellerSubscriptionStatus='none',
// hasMarketAuthority=false → SellerStateType.notSeller.
//
// Only `sellerSubscriptionStatus == 'expired'` may render expiry copy / a
// renewal CTA. These tests are the anti-regression lock.
import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/seller_tier.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_state.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/utils/seller_state_label.dart';
import 'package:hishumi/generated/app_localizations.dart';

final _id = lookupAppLocalizations(const Locale('id'));

AuthUser _testUser({
  List<UserRole> roles = const [UserRole.user],
  bool? hasSellerProfile,
  String? sellerSubscriptionStatus,
  bool? hasMarketAuthority,
  SellerTier? sellerTier,
}) {
  return AuthUser(
    id: 'test-user-id',
    createdAt: DateTime(2025),
    updatedAt: DateTime(2025),
    email: 'test@test.com',
    username: 'testuser',
    isEmailVerified: true,
    roles: roles,
    provider: AuthProvider.email,
    hasSellerProfile: hasSellerProfile,
    sellerSubscriptionStatus: sellerSubscriptionStatus,
    hasMarketAuthority: hasMarketAuthority,
    sellerTier: sellerTier,
  );
}

void main() {
  group('SellerState.fromAuthUser — activation-gated identity', () {
    test('never-paid user is NOT a seller and is never told to renew', () {
      // Canonical wire for a user who saved store data but never paid.
      final state = SellerState.fromAuthUser(
        _testUser(
          hasSellerProfile: false,
          sellerSubscriptionStatus: 'none',
          hasMarketAuthority: false,
        ),
      );

      expect(state.type, SellerStateType.notSeller);
      expect(state.isSeller, isFalse);
      expect(state.isExpired, isFalse);
      expect(state.needsRenewal, isFalse);
      expect(sellerStateBannerMessage(_id, state), isNull);
      expect(sellerStateLabel(_id, state), isNot('Berakhir'));
      expect(sellerStateCtaLabel(_id, state), isNot('Perpanjang Langganan'));
      expect(sellerStateLabel(_id, state), 'Bukan Penjual');
      expect(sellerStateCtaLabel(_id, state), 'Mulai Jualan');
    });

    test('absent subscription status with capability is still ACTIVE', () {
      // A wire surface that omits seller_subscription_status must never
      // downgrade a seller the backend already granted market authority.
      final state = SellerState.fromAuthUser(
        _testUser(hasSellerProfile: true, hasMarketAuthority: true),
      );

      expect(state.type, SellerStateType.active);
      expect(state.isExpired, isFalse);
    });

    test('active subscription is ACTIVE', () {
      final state = SellerState.fromAuthUser(
        _testUser(
          hasSellerProfile: true,
          sellerSubscriptionStatus: 'active',
          hasMarketAuthority: true,
        ),
      );

      expect(state.type, SellerStateType.active);
      expect(state.isExpired, isFalse);
    });

    test('ENDED subscription is EXPIRED and carries renewal copy', () {
      final state = SellerState.fromAuthUser(
        _testUser(
          hasSellerProfile: true,
          sellerSubscriptionStatus: 'expired',
          hasMarketAuthority: false,
        ),
      );

      expect(state.type, SellerStateType.expired);
      expect(state.isExpired, isTrue);
      expect(state.needsRenewal, isTrue);
      expect(
        sellerStateBannerMessage(_id, state),
        'Langganan Anda telah berakhir',
      );
      expect(sellerStateCtaLabel(_id, state), 'Perpanjang Langganan');
      expect(state.isSeller, isTrue);
    });

    test('null user is NOT_SELLER', () {
      expect(SellerState.fromAuthUser(null).type, SellerStateType.notSeller);
    });
  });
}
