/// Source contract: Buy and Bid delegate KYC_REQUIRED to the one presenter.
///
/// This proves the two transaction call sites:
/// - parse the canonical backend code (not a message);
/// - dispatch before their generic failure paths;
/// - contain no local purchase threshold, KYC-status read, or bid-eligibility
///   decision;
/// - never retry the rejected mutation automatically.
library;

import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

void main() {
  const orderFile =
      'lib/domains/commerce/transaction/order/presentation/screens/order_detail/order_detail_handlers.dart';
  const auctionFile =
      'lib/domains/commerce/catalog/auction/presentation/screens/auction_detail_screen.dart';
  const presenterFile = 'lib/core/api/kyc_required_presenter.dart';

  test('Buy completion dispatches KYC_REQUIRED before generic failures', () {
    final source = File(orderFile).readAsStringSync();

    expect(source, contains('core.KycRequiredPresenter.handle'));
    expect(source, contains('action: core.KycRequiredAction.buy'));
    expect(source, contains('case core.kycRequired:'));

    final kycIndex = source.indexOf('core.KycRequiredPresenter.handle');
    final genericIndex = source.indexOf('if (!_isProvenConfirmFailure');
    expect(kycIndex, greaterThanOrEqualTo(0));
    expect(genericIndex, greaterThanOrEqualTo(0));
    expect(
      kycIndex,
      lessThan(genericIndex),
      reason: 'KYC must be consumed before the generic completion failure path',
    );

    // Exactly one buyer-initiated completion call: the rejected mutation is
    // never retried automatically after the KYC dialog.
    expect(RegExp(r'\.confirmDelivery\(').allMatches(source).length, 1);
  });

  test('Bid submission dispatches KYC_REQUIRED before other bid failures', () {
    final source = File(auctionFile).readAsStringSync();

    expect(source, contains('KycRequiredPresenter.handle'));
    expect(source, contains('action: KycRequiredAction.bid'));

    final kycIndex = source.indexOf('KycRequiredPresenter.handle');
    final emailIndex = source.indexOf(
      'notifierState.errorCode == api_codes.emailVerificationRequired',
    );
    expect(kycIndex, greaterThanOrEqualTo(0));
    expect(emailIndex, greaterThanOrEqualTo(0));
    expect(
      kycIndex,
      lessThan(emailIndex),
      reason: 'KYC must be consumed before the other bid-rejection branches',
    );

    // Exactly one bid mutation call site; no automatic retry after rejection.
    expect(RegExp(r'\.placeBid\(').allMatches(source).length, 1);
  });

  test('Buy/Bid/presenter contain no local threshold or KYC status read', () {
    for (final path in [orderFile, auctionFile, presenterFile]) {
      final source = File(path).readAsStringSync();
      expect(
        source.contains('1000000') || source.contains('1_000_000'),
        isFalse,
        reason: '$path must not calculate the Rp1,000,000 threshold',
      );
      for (final forbidden in [
        'userVerificationNotifierProvider',
        'userVerificationStatus',
        'isKycVerified',
        'user_verifications',
        'canBid(',
      ]) {
        expect(
          source.contains(forbidden),
          isFalse,
          reason:
              '$path must not read cached KYC state or decide bid eligibility',
        );
      }
    }
  });
}
