/// Source contracts for the pre-transaction KYC gate.
///
/// These prove the CTA order, not just the existence of a call:
/// - the first Buy Now / Place Bid CTA consults the backend preflight before
///   entering checkout / submitting a bid;
/// - every Buy Now funnel (detail + chat) goes through the same intent;
/// - the exact checkout preview re-evaluates with the authoritative token;
/// - KYC_REQUIRED at order creation is presented through the one presenter;
/// - no mobile threshold, lifetime accumulation, cached KYC status, or
///   eligibility decision exists in the transaction paths.
library;

import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

void main() {
  const forSaleIntent =
      'lib/domains/commerce/catalog/for_sale/presentation/checkout_intent.dart';
  const auctionIntent =
      'lib/domains/commerce/catalog/auction/presentation/checkout_intent.dart';
  const auctionDetail =
      'lib/domains/commerce/catalog/auction/presentation/screens/auction_detail_screen.dart';
  const forSaleDetail =
      'lib/domains/commerce/catalog/for_sale/presentation/screens/for_sale_detail_screen.dart';
  const checkoutLogic =
      'lib/domains/commerce/transaction/checkout/presentation/screens/checkout_screen_logic.dart';
  const checkoutImpl =
      'lib/domains/commerce/transaction/checkout/presentation/screens/checkout_screen_impl.dart';
  const chatDetail =
      'lib/domains/chat/chat/presentation/screens/chat_detail_screen.dart';

  String read(String path) => File(path).readAsStringSync();

  test('For Sale Buy Now preflights before navigating to checkout', () {
    final source = read(forSaleIntent);
    final preflightIndex = source.indexOf('.purchasePreflight(');
    final pushIndex = source.indexOf('context.push(');

    expect(source, contains('PurchasePreflightParams('));
    expect(source, contains("sourceType: 'for_sale'"));
    expect(source, contains('KycRequiredPresenter.presentRequired'));
    expect(source, contains('KycRequiredAction.buy'));
    expect(preflightIndex, greaterThanOrEqualTo(0));
    expect(pushIndex, greaterThanOrEqualTo(0));
    expect(
      preflightIndex,
      lessThan(pushIndex),
      reason: 'the KYC decision must happen before checkout navigation',
    );

    // The repeated-tap lock must release after the decision.
    expect(source, contains('_forSalePreflightInFlight.add(preflightKey)'));
    expect(source, contains('_forSalePreflightInFlight.remove(preflightKey)'));
  });

  test(
    'every For Sale Buy Now entry point uses the ONE preflighted funnel',
    () {
      final detail = read(forSaleDetail);
      final chat = read(chatDetail);

      // Detail and chat both route through openForSaleCheckout; neither opens
      // checkout directly. The funnel above owns the preflight.
      expect(detail, contains('openForSaleCheckout('));
      expect(chat, contains('openForSaleCheckout('));
      expect(detail.contains("path: '/checkout/"), isFalse);
      expect(chat.contains("path: '/checkout/"), isFalse);
    },
  );

  test('Auction Buy Now preflights before checkout and skips only bid-win', () {
    final source = read(auctionIntent);
    final preflightIndex = source.indexOf('.purchasePreflight(');
    final pushIndex = source.indexOf('context.push(');

    expect(source, contains('if (!intent.bidWin)'));
    expect(source, contains("sourceType: 'auction'"));
    expect(preflightIndex, greaterThanOrEqualTo(0));
    expect(pushIndex, greaterThanOrEqualTo(0));
    expect(preflightIndex, lessThan(pushIndex));
  });

  test('Auction Place Bid preflights before the bid mutation', () {
    final source = read(auctionDetail);
    final modalSource = read(
      'lib/domains/commerce/catalog/auction/presentation/widgets/detail/auction_action_modal.dart',
    );
    final preflightIndex = source.indexOf('.bidPreflight(');
    final placeBidIndex = source.indexOf('.placeBid(');
    final guardEnabledIndex = source.indexOf('_isBidPreflightRunning = true');
    final guardReleasedIndex = source.lastIndexOf(
      '_isBidPreflightRunning = false',
    );
    final kycPresentIndex = source.indexOf(
      'KycRequiredPresenter.presentRequired',
    );
    final preflightGateIndex = modalSource.indexOf('onBidPreflightCheck(');
    final modalConfirmIndex = modalSource.indexOf('AppDialog.confirm(');
    final modalPlaceBidIndex = modalSource.indexOf('widget.onPlaceBid(amount)');

    expect(source, contains('_isBidPreflightRunning'));
    expect(source, contains('_handleBidPreflightCheck'));
    expect(source, contains('KycRequiredPresenter.presentRequired'));
    expect(source, contains('KycRequiredAction.bid'));
    expect(preflightIndex, greaterThanOrEqualTo(0));
    expect(placeBidIndex, greaterThanOrEqualTo(0));
    expect(
      preflightIndex,
      lessThan(placeBidIndex),
      reason: 'the KYC decision must happen before submitting the bid',
    );
    expect(
      source,
      contains('.bidPreflight(auctionId: auction.id, amount: amount)'),
      reason: 'preflight must carry the same proposed bid amount as PlaceBid',
    );
    expect(
      guardEnabledIndex,
      lessThan(preflightIndex),
      reason: 'the single CTA lock must be held before preflight',
    );
    expect(
      kycPresentIndex,
      greaterThanOrEqualTo(0),
      reason: 'preflight KYC uses the canonical presenter',
    );
    expect(
      kycPresentIndex,
      lessThan(guardReleasedIndex),
      reason: 'KYC presentation is covered by the same CTA lock',
    );
    // The preflight lock is released before the confirmation think-time:
    // the mutation runs in a later CTA phase guarded by the notifier's own
    // double-submit lock, so the preflight lock must not be held across it.
    expect(
      RegExp(r'_handlePlaceBid\(').allMatches(source).length,
      greaterThanOrEqualTo(1),
    );
    expect(
      source.substring(placeBidIndex),
      isNot(contains('bidPreflight')),
      reason:
          'the mutation phase must not run its own preflight; '
          'the gate already ran before confirmation',
    );
    expect(RegExp(r'\.placeBid\(').allMatches(source).length, 1);
    expect(RegExp(r'\.bidPreflight\(').allMatches(source).length, 1);
    // Modal order: preflight gate → confirmation dialog → mutation callback.
    // A blocked preflight returns before the dialog is ever built.
    expect(preflightGateIndex, greaterThanOrEqualTo(0));
    expect(modalConfirmIndex, greaterThanOrEqualTo(0));
    expect(modalPlaceBidIndex, greaterThanOrEqualTo(0));
    expect(
      preflightGateIndex,
      lessThan(modalConfirmIndex),
      reason: 'the KYC gate must run before the confirmation dialog is shown',
    );
    expect(
      modalConfirmIndex,
      lessThan(modalPlaceBidIndex),
      reason: 'the mutation callback runs only after explicit confirmation',
    );
  });

  test('every bid preflight caller sends the proposed amount', () {
    final offenders = <String>[];
    final callPattern = RegExp(r'\.bidPreflight\(');
    for (final entity in Directory('lib').listSync(recursive: true)) {
      if (entity is! File || !entity.path.endsWith('.dart')) continue;
      final source = entity.readAsStringSync();
      for (final match in callPattern.allMatches(source)) {
        final end = (match.start + 240).clamp(0, source.length);
        final callWindow = source.substring(match.start, end);
        if (!callWindow.contains('amount:')) {
          offenders.add(entity.path);
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason:
          'every .bidPreflight( call must carry the proposed amount; '
          'offenders=$offenders',
    );
  });

  test('checkout re-evaluates with the exact pricing token', () {
    final logic = read(checkoutLogic);
    expect(logic, contains('purchasePreflight('));
    expect(logic, contains('pricingToken: token'));
    expect(logic, contains('_checkoutEvaluatePurchaseKYC'));
    expect(logic, contains('_kycBlocked'));
    expect(logic, contains('KycRequiredPresenter.presentRequired'));

    final impl = read(checkoutImpl);
    expect(impl, contains('KycRequiredPresenter.handle'));
    expect(impl, contains('KycRequiredAction.buy'));
    expect(impl, contains('_kycBlocked'));
  });

  test('transport errors are never treated as KYC in the preflight paths', () {
    for (final path in [forSaleIntent, auctionIntent, checkoutLogic]) {
      final source = read(path);
      expect(
        source.contains('result.isError || result.data == null') ||
            (source.contains('if (preflight.isSuccess)') &&
                source.contains('catch (_)')),
        isTrue,
        reason:
            '$path must proceed on non-success and only block on an explicit decision',
      );
    }
  });

  test('no local threshold / lifetime / cached KYC eligibility exists', () {
    for (final path in [
      forSaleIntent,
      auctionIntent,
      auctionDetail,
      forSaleDetail,
      checkoutLogic,
      checkoutImpl,
      'lib/domains/commerce/catalog/auction/data/remote/auction_remote_datasource.dart',
      'lib/domains/commerce/catalog/auction/data/repositories/auction_repository_impl.dart',
    ]) {
      final source = read(path);
      expect(
        source.contains('1000000') || source.contains('1_000_000'),
        isFalse,
        reason: '$path must not calculate the Rp1,000,000 threshold',
      );
      for (final forbidden in [
        'userVerificationNotifierProvider',
        'userVerificationStatus',
        'user_verifications',
        'canBid(',
      ]) {
        expect(
          source.contains(forbidden),
          isFalse,
          reason: '$path must not read cached KYC state or decide eligibility',
        );
      }
    }
  });
}
