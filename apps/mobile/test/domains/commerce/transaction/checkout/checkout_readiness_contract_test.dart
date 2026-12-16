// Checkout readiness contract — R1.2 proof.
//
// The checkout pricing step has ONE truthful readiness projection
// (presentation/models/checkout_readiness.dart). These tests prove the
// projection contract itself, including the states that a widget test cannot
// reach deterministically (token expiry uses wall-clock time).
//
// INVARIANT UNDER TEST:
//   ready ⟺ product identity + address + explicit recipient name + explicit
//             valid recipient phone + shipping selection (when required)
//             + an applied preview that is CURRENT for the inputs
//             + an unexpired, usable pricing token
//             + a selected payment method WHEN this checkout binds one at
//               creation (auction bid-win does NOT — its method is chosen at
//               Order Detail and the first payment binds it)
//
// A local price (`forSale.price`) is not an input: it can never make checkout
// ready.
import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/presentation/models/checkout_readiness.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/presentation/utils/checkout_readiness_labels.dart';
import 'package:hishumi/generated/app_localizations.dart';

final _l10n = lookupAppLocalizations(const Locale('id'));

/// Builds inputs with explicit, readable defaults: a satisfied precondition
/// set with a current, unexpired preview carrying a usable token.
CheckoutReadinessInputs _inputs({
  bool hasProductId = true,
  bool hasAddress = true,
  bool hasRecipientName = true,
  bool hasRecipientPhone = true,
  bool isRecipientPhoneValid = true,
  bool requiresShippingSelection = true,
  bool hasShippingSelection = true,
  bool hasPreview = true,
  bool isPreviewCurrent = true,
  bool isPreviewExpired = false,
  bool hasPricingToken = true,
  bool isLoadingPreview = false,
  bool hasPreviewError = false,
  bool isLoadingPaymentMethods = false,
  bool hasPaymentMethodsError = false,
  bool hasPaymentMethods = true,
  bool hasSelectedPaymentMethod = true,
  bool requiresPaymentMethodSelection = true,
  bool isShippingQuoteCheckout = false,
  bool shippingQuoteUsable = true,
  bool shippingQuoteAddressMatches = true,
}) {
  return CheckoutReadinessInputs(
    hasProductId: hasProductId,
    hasAddress: hasAddress,
    hasRecipientName: hasRecipientName,
    hasRecipientPhone: hasRecipientPhone,
    isRecipientPhoneValid: isRecipientPhoneValid,
    requiresShippingSelection: requiresShippingSelection,
    hasShippingSelection: hasShippingSelection,
    hasPreview: hasPreview,
    isPreviewCurrent: isPreviewCurrent,
    isPreviewExpired: isPreviewExpired,
    hasPricingToken: hasPricingToken,
    isLoadingPreview: isLoadingPreview,
    hasPreviewError: hasPreviewError,
    isLoadingPaymentMethods: isLoadingPaymentMethods,
    hasPaymentMethodsError: hasPaymentMethodsError,
    hasPaymentMethods: hasPaymentMethods,
    hasSelectedPaymentMethod: hasSelectedPaymentMethod,
    requiresPaymentMethodSelection: requiresPaymentMethodSelection,
    isShippingQuoteCheckout: isShippingQuoteCheckout,
    shippingQuoteUsable: shippingQuoteUsable,
    shippingQuoteAddressMatches: shippingQuoteAddressMatches,
  );
}

void main() {
  group('CheckoutReadiness — ready invariant', () {
    test(
      'ready requires product, address, shipping, current unexpired token',
      () {
        expect(evaluateCheckoutReadiness(_inputs()), CheckoutReadiness.ready);
      },
    );

    test('a current preview is not enough when the token is missing', () {
      expect(
        evaluateCheckoutReadiness(_inputs(hasPricingToken: false)),
        CheckoutReadiness.error,
      );
    });

    test('an expired token is never ready, even with a current preview', () {
      final readiness = evaluateCheckoutReadiness(
        _inputs(isPreviewExpired: true),
      );
      expect(readiness, CheckoutReadiness.expired);
      expect(readiness.isReady, isFalse);
      expect(readiness.isRefreshable, isTrue);
    });

    test('a preview computed for other inputs is never ready', () {
      expect(
        evaluateCheckoutReadiness(_inputs(isPreviewCurrent: false)),
        CheckoutReadiness.stale,
      );
    });

    test('no preview can make checkout ready', () {
      expect(
        evaluateCheckoutReadiness(_inputs(hasPreview: false)),
        CheckoutReadiness.loading,
      );
    });

    test(
      'a current preview without a selected payment method is not ready',
      () {
        expect(
          evaluateCheckoutReadiness(_inputs(hasSelectedPaymentMethod: false)),
          CheckoutReadiness.missingPaymentMethod,
        );
      },
    );

    test('payment-method loading and failure gate readiness', () {
      expect(
        evaluateCheckoutReadiness(_inputs(isLoadingPaymentMethods: true)),
        CheckoutReadiness.loadingPaymentMethods,
      );
      expect(
        evaluateCheckoutReadiness(_inputs(hasPaymentMethodsError: true)),
        CheckoutReadiness.paymentMethodsError,
      );
    });

    test('an empty method list is unavailable, never "choose one"', () {
      // No choice exists, so asking the buyer to select one is impossible.
      final readiness = evaluateCheckoutReadiness(
        _inputs(hasPaymentMethods: false, hasSelectedPaymentMethod: false),
      );
      expect(readiness, CheckoutReadiness.paymentMethodsUnavailable);
      expect(readiness.isReady, isFalse);
      expect(
        checkoutReadinessTitle(_l10n, readiness),
        'Metode Pembayaran Tidak Tersedia',
      );
      expect(checkoutReadinessMessage(_l10n, readiness), isNotEmpty);
    });

    test('loading/failure outrank the empty state', () {
      expect(
        evaluateCheckoutReadiness(
          _inputs(hasPaymentMethods: false, isLoadingPaymentMethods: true),
        ),
        CheckoutReadiness.loadingPaymentMethods,
      );
      expect(
        evaluateCheckoutReadiness(
          _inputs(hasPaymentMethods: false, hasPaymentMethodsError: true),
        ),
        CheckoutReadiness.paymentMethodsError,
      );
    });
  });

  group('CheckoutReadiness — explicit recipient contact is a prerequisite', () {
    test('missing name blocks the CTA with its own actionable state', () {
      final readiness = evaluateCheckoutReadiness(
        _inputs(hasRecipientName: false),
      );
      expect(readiness, CheckoutReadiness.missingRecipientName);
      expect(readiness.isReady, isFalse);
      expect(
        checkoutReadinessTitle(_l10n, readiness),
        'Lengkapi Nama Penerima',
      );
      expect(
        checkoutReadinessMessage(_l10n, readiness),
        contains('nama penerima'),
      );
      expect(
        readiness.isRefreshable,
        isFalse,
        reason: 'pricing refresh cannot fix a missing contact',
      );
    });

    test('missing phone blocks the CTA with its own actionable state', () {
      final readiness = evaluateCheckoutReadiness(
        _inputs(hasRecipientPhone: false),
      );
      expect(readiness, CheckoutReadiness.missingRecipientPhone);
      expect(readiness.isReady, isFalse);
      expect(
        checkoutReadinessTitle(_l10n, readiness),
        'Lengkapi Nomor HP Penerima',
      );
      expect(
        checkoutReadinessMessage(_l10n, readiness),
        contains('nomor HP penerima'),
      );
    });

    test('invalid phone format blocks the CTA (empty is a distinct state)', () {
      final readiness = evaluateCheckoutReadiness(
        _inputs(isRecipientPhoneValid: false),
      );
      expect(readiness, CheckoutReadiness.invalidRecipientPhone);
      expect(readiness.isReady, isFalse);
      expect(
        checkoutReadinessTitle(_l10n, readiness),
        'Periksa Nomor HP Penerima',
      );
      expect(
        checkoutReadinessMessage(_l10n, readiness),
        contains('tidak valid'),
      );
    });

    test('pricing/quote facts outrank contact; contact outranks payment', () {
      // The pricing indicator keeps telling the truth while prices load/fail or
      // shipping is still missing.
      expect(
        evaluateCheckoutReadiness(
          _inputs(hasRecipientName: false, hasShippingSelection: false),
        ),
        CheckoutReadiness.missingShipping,
      );
      expect(
        evaluateCheckoutReadiness(
          _inputs(hasRecipientName: false, hasPreview: false),
        ),
        CheckoutReadiness.loading,
      );
      expect(
        evaluateCheckoutReadiness(
          _inputs(hasRecipientName: false, isPreviewExpired: true),
        ),
        CheckoutReadiness.expired,
      );
      // Contact is a prerequisite of order creation, so it precedes the
      // optional payment-method selection.
      expect(
        evaluateCheckoutReadiness(
          _inputs(hasRecipientName: false, hasSelectedPaymentMethod: false),
        ),
        CheckoutReadiness.missingRecipientName,
      );
      expect(
        evaluateCheckoutReadiness(
          _inputs(hasRecipientPhone: false, hasSelectedPaymentMethod: false),
        ),
        CheckoutReadiness.missingRecipientPhone,
      );
    });

    test('product and address outrank contact', () {
      expect(
        evaluateCheckoutReadiness(
          _inputs(hasProductId: false, hasRecipientName: false),
        ),
        CheckoutReadiness.missingProduct,
      );
      expect(
        evaluateCheckoutReadiness(
          _inputs(hasAddress: false, hasRecipientName: false),
        ),
        CheckoutReadiness.missingAddress,
      );
    });

    test('bid-win checkout still requires the explicit contact', () {
      expect(
        evaluateCheckoutReadiness(
          _inputs(
            requiresPaymentMethodSelection: false,
            hasSelectedPaymentMethod: false,
            hasRecipientName: false,
          ),
        ),
        CheckoutReadiness.missingRecipientName,
      );
      expect(
        evaluateCheckoutReadiness(
          _inputs(
            requiresPaymentMethodSelection: false,
            hasSelectedPaymentMethod: false,
            hasRecipientPhone: false,
          ),
        ),
        CheckoutReadiness.missingRecipientPhone,
      );
    });
  });

  group('CheckoutReadiness — auction bid-win binds no method at creation', () {
    test('bid-win is ready without any payment-method state', () {
      // Owner canonical: the winner chooses the method at Order Detail; the
      // first POST /payments binds it. Checkout must not gate on it.
      expect(
        evaluateCheckoutReadiness(
          _inputs(
            requiresPaymentMethodSelection: false,
            hasSelectedPaymentMethod: false,
            isLoadingPaymentMethods: false,
            hasPaymentMethodsError: false,
          ),
        ),
        CheckoutReadiness.ready,
      );
    });

    test('bid-win still gates on every non-method prerequisite', () {
      expect(
        evaluateCheckoutReadiness(
          _inputs(
            requiresPaymentMethodSelection: false,
            hasAddress: false,
            hasSelectedPaymentMethod: false,
          ),
        ),
        CheckoutReadiness.missingAddress,
      );
      expect(
        evaluateCheckoutReadiness(
          _inputs(
            requiresPaymentMethodSelection: false,
            isPreviewExpired: true,
            hasSelectedPaymentMethod: false,
          ),
        ),
        CheckoutReadiness.expired,
      );
    });

    test('method-binding checkouts are unchanged (missing method gates)', () {
      expect(
        evaluateCheckoutReadiness(_inputs(hasSelectedPaymentMethod: false)),
        CheckoutReadiness.missingPaymentMethod,
      );
    });
  });

  group('CheckoutReadiness — prerequisites come first', () {
    test('each missing prerequisite has its own truthful state', () {
      expect(
        evaluateCheckoutReadiness(_inputs(hasProductId: false)),
        CheckoutReadiness.missingProduct,
      );
      expect(
        evaluateCheckoutReadiness(_inputs(hasAddress: false)),
        CheckoutReadiness.missingAddress,
      );
      expect(
        evaluateCheckoutReadiness(_inputs(hasShippingSelection: false)),
        CheckoutReadiness.missingShipping,
      );
    });

    test('a shipping quote checkout needs no option selection', () {
      expect(
        evaluateCheckoutReadiness(
          _inputs(
            requiresShippingSelection: false,
            hasShippingSelection: false,
          ),
        ),
        CheckoutReadiness.ready,
      );
    });

    test('a stale error never masks a missing prerequisite', () {
      // A previous failure must not hide the action the buyer has to take.
      expect(
        evaluateCheckoutReadiness(
          _inputs(hasPreview: false, hasPreviewError: true, hasAddress: false),
        ),
        CheckoutReadiness.missingAddress,
      );
    });
  });

  group('CheckoutReadiness — failure is truthful, never a spinner', () {
    test('a failed preview with no applicable result is an error state', () {
      final readiness = evaluateCheckoutReadiness(
        _inputs(hasPreview: false, hasPreviewError: true),
      );
      expect(readiness, CheckoutReadiness.error);
      expect(readiness.isReady, isFalse);
      expect(readiness.isRefreshable, isTrue);
      expect(checkoutReadinessTitle(_l10n, readiness), 'Gagal Memuat Harga');
      expect(checkoutReadinessMessage(_l10n, readiness), isNotEmpty);
    });

    test(
      'refreshing a stale preview reads as loading, not as a stale banner',
      () {
        expect(
          evaluateCheckoutReadiness(
            _inputs(isPreviewCurrent: false, isLoadingPreview: true),
          ),
          CheckoutReadiness.loading,
        );
      },
    );

    test(
      'a failed refresh never invalidates a preview that is still current',
      () {
        // The applied pricing still matches the inputs, so checkout stays ready;
        // the failure is surfaced by the manual-refresh path instead.
        expect(
          evaluateCheckoutReadiness(_inputs(hasPreviewError: true)),
          CheckoutReadiness.ready,
        );
      },
    );
  });

  group('CheckoutReadiness — copy contract', () {
    test('every not-ready state explains itself in the buyer language', () {
      for (final readiness in CheckoutReadiness.values) {
        if (readiness.isReady) continue;
        expect(
          checkoutReadinessMessage(_l10n, readiness),
          isNotEmpty,
          reason: '$readiness must explain why checkout is not ready',
        );
        expect(
          checkoutReadinessTitle(_l10n, readiness),
          isNotEmpty,
          reason: '$readiness must have a title',
        );
      }
    });

    test('ready carries no blocking copy', () {
      expect(checkoutReadinessMessage(_l10n, CheckoutReadiness.ready), isEmpty);
      expect(CheckoutReadiness.ready.isReady, isTrue);
      expect(CheckoutReadiness.ready.isRefreshable, isFalse);
    });

    test('the prerequisite copy names the required action', () {
      expect(
        checkoutReadinessMessage(_l10n, CheckoutReadiness.missingShipping),
        'Pilih opsi pengiriman untuk memuat harga dari server.',
      );
      expect(
        checkoutReadinessMessage(_l10n, CheckoutReadiness.missingProduct),
        'Lengkapi data checkout untuk memuat harga dari server.',
      );
      expect(
        checkoutReadinessMessage(_l10n, CheckoutReadiness.missingAddress),
        'Pilih alamat pengiriman terlebih dahulu',
      );
      expect(
        checkoutReadinessMessage(_l10n, CheckoutReadiness.stale),
        'Harga perlu diperbarui karena detail checkout berubah.',
      );
      expect(
        checkoutReadinessMessage(_l10n, CheckoutReadiness.loading),
        'Memuat harga dari server...',
      );
    });
  });

  group('CheckoutReadiness — token-bound shipping quote', () {
    test('usable quote + matching address is ready', () {
      expect(
        evaluateCheckoutReadiness(
          _inputs(
            requiresShippingSelection: false,
            isShippingQuoteCheckout: true,
          ),
        ),
        CheckoutReadiness.ready,
      );
    });

    test('an unusable quote blocks checkout', () {
      final readiness = evaluateCheckoutReadiness(
        _inputs(
          requiresShippingSelection: false,
          isShippingQuoteCheckout: true,
          shippingQuoteUsable: false,
        ),
      );
      expect(readiness, CheckoutReadiness.shippingQuoteUnavailable);
      expect(readiness.isReady, isFalse);
      expect(checkoutReadinessMessage(_l10n, readiness), isNotEmpty);
    });

    test('an address mismatch blocks checkout and names the correction', () {
      final readiness = evaluateCheckoutReadiness(
        _inputs(
          requiresShippingSelection: false,
          isShippingQuoteCheckout: true,
          shippingQuoteAddressMatches: false,
        ),
      );
      expect(readiness, CheckoutReadiness.shippingQuoteAddressMismatch);
      expect(readiness.isReady, isFalse);
      expect(
        checkoutReadinessMessage(_l10n, readiness).toLowerCase(),
        contains('alamat'),
      );
    });

    test('standard checkout ignores quote flags', () {
      expect(
        evaluateCheckoutReadiness(
          _inputs(
            shippingQuoteUsable: false,
            shippingQuoteAddressMatches: false,
          ),
        ),
        CheckoutReadiness.ready,
      );
    });
  });
}
