import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/providers/seller_payment_confirmation.dart';

/// Single-authority confirmation contract (pure decision layer).
///
/// These tests prove the verdict WITHOUT injecting AuthState into a widget:
/// the sync view is consumed explicitly, canonical activity alone confirms,
/// and no non-confirmed outcome ever claims expiry ("Perpanjang").
void main() {
  group('parseSellerPaymentSyncView', () {
    test('settled projection parses to settled', () {
      expect(
        parseSellerPaymentSyncView(
          Result<Map<String, dynamic>>.success({
            'settled': true,
            'status': 'settlement',
            'provider_state': 'settled',
            'mutated': true,
          }),
        ),
        SellerPaymentSyncView.settled,
      );
    });

    test('non-settled projection parses to pending', () {
      expect(
        parseSellerPaymentSyncView(
          Result<Map<String, dynamic>>.success({
            'settled': false,
            'status': 'pending',
            'provider_state': 'pending',
            'mutated': false,
          }),
        ),
        SellerPaymentSyncView.pending,
      );
    });

    test('error result parses to failed, never to pending-success', () {
      expect(
        parseSellerPaymentSyncView(
          Result<Map<String, dynamic>>.error('Failed to sync payment status'),
        ),
        SellerPaymentSyncView.failed,
      );
    });

    test('null (untracked payment) parses to unknown', () {
      expect(parseSellerPaymentSyncView(null), SellerPaymentSyncView.unknown);
    });
  });

  group('decideSellerPaymentConfirmation', () {
    test('canonical active confirms regardless of sync view', () {
      for (final syncView in SellerPaymentSyncView.values) {
        expect(
          decideSellerPaymentConfirmation(
            syncView: syncView,
            canonicalActive: true,
          ),
          SellerActivationConfirmation.confirmed,
          reason: 'syncView=$syncView must not veto canonical truth',
        );
      }
    });

    test('pending gateway without canonical move stays pending', () {
      expect(
        decideSellerPaymentConfirmation(
          syncView: SellerPaymentSyncView.pending,
          canonicalActive: false,
        ),
        SellerActivationConfirmation.pending,
      );
      expect(
        decideSellerPaymentConfirmation(
          syncView: SellerPaymentSyncView.unknown,
          canonicalActive: false,
        ),
        SellerActivationConfirmation.pending,
      );
    });

    test('settled gateway without canonical move is explicit transient', () {
      expect(
        decideSellerPaymentConfirmation(
          syncView: SellerPaymentSyncView.settled,
          canonicalActive: false,
        ),
        SellerActivationConfirmation.settledNotYetActive,
      );
    });

    test('failed sync without canonical move is explicit failure', () {
      expect(
        decideSellerPaymentConfirmation(
          syncView: SellerPaymentSyncView.failed,
          canonicalActive: false,
        ),
        SellerActivationConfirmation.confirmationFailed,
      );
    });
  });

  group('confirmation copy never claims expiry or success implicitly', () {
    test('confirmed and pending need no special pending subtext', () {
      expect(
        sellerPaymentPendingSubtext(
          lookupAppLocalizations(const Locale('id')),
          SellerActivationConfirmation.confirmed,
        ),
        isNull,
      );
      expect(
        sellerPaymentPendingSubtext(
          lookupAppLocalizations(const Locale('id')),
          SellerActivationConfirmation.pending,
        ),
        isNull,
      );
    });

    test('settled-not-active and failure subtexts stay expiry-free', () {
      for (final confirmation in [
        SellerActivationConfirmation.settledNotYetActive,
        SellerActivationConfirmation.confirmationFailed,
      ]) {
        final subtext = sellerPaymentPendingSubtext(
          lookupAppLocalizations(const Locale('id')),
          confirmation,
        );
        expect(subtext, isNotNull);
        expect(subtext!.contains('Perpanjang'), isFalse);
        expect(subtext.contains('berakhir'), isFalse);
      }
    });
  });
}
