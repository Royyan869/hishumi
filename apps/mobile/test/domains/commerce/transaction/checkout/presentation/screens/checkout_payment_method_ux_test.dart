// Checkout payment-method UX — behavioral proof.
//
// OWNER-CANONICAL BEHAVIOR UNDER TEST:
// 1. Checkout NEVER preselects a payment method. The buyer explicitly picks
//    one; until then the final payable is unknown and the CTA is gated.
// 2. The selected method's backend fee/total is what the summary and the CTA
//    display, and the SAME method_code is submitted with POST /orders.
// 3. Switching methods re-syncs the total; the order can never be created with
//    a method other than the one whose total is displayed.
// 4. A stale method response (older token/request) can never overwrite the
//    pricing of the current preview.
// 5. Empty / failed method loads are honest, distinct states (never "choose
//    one" when no choice exists, never a success).
// 6. A submit retry reuses the SAME idempotency key, and a rapid double tap
//    issues only ONE order-creation call.
// 7. PAYMENT_METHOD_QUOTE_CHANGED (the disclosed fee formula changed after the
//    quote) NEVER re-submits: the buyer gets an explanatory dialog, the method
//    list is reloaded, and the NEXT order attempt stays in the buyer's hands.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/checkout.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_providers.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/entities/shipping.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/repositories/shipping_repository.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment_intent.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/repositories/payment_repository.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/providers/payment_providers.dart';
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/notifiers/address_notifier.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/state/address_state.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/services/logger_service.dart';

// ===========================================================================
// MONEY FIXTURES
// ===========================================================================

const _baseA = 113222; // preview A: 111.000 + 2.222
const _baseB = 225333; // preview B: 222.000 + 3.333
const _bankFee = 4000;
const _qrisFee = 2000;

String _money(int amount) => amount.toString().replaceAllMapped(
  RegExp(r'(\d{1,3})(?=(\d{3})+(?!\d))'),
  (match) => '${match[1]}.',
);

const _methodNames = {'bank_transfer': 'Transfer Bank', 'qris': 'QRIS'};

// ===========================================================================
// FAKES
// ===========================================================================

/// Canonical preview boundary: token encodes the shipping option, so the
/// method-pricing fake can mirror the same base.
class _PreviewEngine {
  final List<String> started = [];

  static const subtotals = {'ship-A': 111000.0, 'ship-B': 222000.0};
  static const shipping = {'ship-A': 2222.0, 'ship-B': 3333.0};

  static String keyOf(PreviewOrderParams params) =>
      params.shippingSetupId ?? params.shippingQuoteId ?? 'none';

  Future<PreviewOrderResult> request(PreviewOrderParams params) async {
    final key = keyOf(params);
    started.add(key);
    final subtotal = subtotals[key] ?? 0.0;
    final ship = shipping[key] ?? 0.0;
    return PreviewOrderResult(
      pricing: OrderPricing(
        subtotal: subtotal,
        shippingCost: ship,
        serviceFeeAmount: 0,
        totalPayableAmount: subtotal + ship,
      ),
      pricingToken: 'token-$key',
      shippingMode: 'standard',
      expiresAt: DateTime.now().add(const Duration(minutes: 10)),
    );
  }
}

/// Pre-order method boundary. Every method is priced by the backend fake from
/// the token's base + that method's fee; the client never computes money.
class _PaymentEngine implements PaymentRepository {
  /// Per-token method offer. Defaults to bank_transfer only.
  final Map<String, List<String>> methodsByToken = {};

  /// When true every request is held until [complete] is called.
  bool defer = false;

  /// When true every request fails (used to reach the error state).
  bool failAll = false;

  final List<String> requestedTokens = [];
  final Map<String, Completer<Result<PreOrderPaymentPricing>>> _pending = {};

  static int baseFor(String token) => token.endsWith('ship-B')
      ? _baseB
      : token.endsWith('ship-A')
      ? _baseA
      : 0;

  PreOrderPaymentPricing pricingFor(String token) {
    final base = baseFor(token);
    final codes = methodsByToken[token] ?? const ['bank_transfer'];
    return PreOrderPaymentPricing(
      pricingToken: token,
      expiresAt: DateTime.now().add(const Duration(minutes: 10)),
      escrowAmount: base,
      cashAmount: base,
      currency: 'IDR',
      methods: [
        for (final code in codes)
          PreOrderPaymentMethodOption(
            methodCode: code,
            displayName: _methodNames[code] ?? code,
            buyerPaymentFeeAmount: code == 'qris' ? _qrisFee : _bankFee,
            finalPayableAmount: base + (code == 'qris' ? _qrisFee : _bankFee),
            // The backend fee-config version disclosed for this quote; it must
            // travel back with the order so POST /orders can reject a stale
            // quote.
            quoteVersion: 'qv-$code-v1',
          ),
      ],
    );
  }

  @override
  Future<Result<PreOrderPaymentPricing>> getPreOrderPaymentPricing(
    String pricingToken,
  ) {
    requestedTokens.add(pricingToken);
    if (failAll) {
      return Future.value(
        Result.error('payment methods down', code: 'METHODS_LOAD_FAILED'),
      );
    }
    if (defer) {
      final completer = Completer<Result<PreOrderPaymentPricing>>();
      _pending[pricingToken] = completer;
      return completer.future;
    }
    return Future.value(Result.success(pricingFor(pricingToken)));
  }

  void complete(String token) {
    _pending.remove(token)?.complete(Result.success(pricingFor(token)));
  }

  void fail(String token) {
    _pending
        .remove(token)
        ?.complete(Result.error('late failure', code: 'METHODS_LOAD_FAILED'));
  }

  @override
  Future<Result<PaymentIntent>> createPayment(
    CreatePaymentRequest request,
  ) async {
    throw StateError('checkout must never initiate a payment');
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

/// Records every order-creation attempt, including the idempotency key.
class _CheckoutRecorder implements CheckoutRepository {
  int createOrderCalls = 0;
  final List<String?> idempotencyKeys = [];
  final List<CheckoutRequest> requests = [];

  /// Number of initial attempts that must fail before succeeding.
  int failuresRemaining = 0;

  /// Number of attempts the backend rejects with PAYMENT_METHOD_QUOTE_CHANGED
  /// (the fee configuration changed after the disclosed quote).
  int quoteChangedRemaining = 0;

  /// When true the call is held until [completeCreate] is called.
  bool defer = false;
  Completer<CheckoutResponse>? _pendingCreate;

  @override
  Future<CheckoutResponse> createOrder(
    CheckoutRequest request, {
    String? idempotencyKey,
  }) {
    createOrderCalls++;
    idempotencyKeys.add(idempotencyKey);
    requests.add(request);

    if (quoteChangedRemaining > 0) {
      quoteChangedRemaining--;
      return Future.error(
        CheckoutException(
          message: 'Payment fee quote has changed; reload payment methods',
          failure: CheckoutFailure.unknown,
          code: 'PAYMENT_METHOD_QUOTE_CHANGED',
        ),
      );
    }

    if (failuresRemaining > 0) {
      failuresRemaining--;
      return Future.error(
        CheckoutException(
          message: 'transport down',
          failure: CheckoutFailure.network,
          code: 'NETWORK',
        ),
      );
    }

    final response = CheckoutResponse(
      orderId: 'order-1',
      orderNumber: 'ORD-1',
      status: 'pending_payment',
      subtotal: 0,
      shippingTotal: 0,
      buyerFundedBaseAmount: 0,
      createdAt: DateTime.utc(2026, 10, 19),
    );

    if (defer) {
      final completer = Completer<CheckoutResponse>();
      _pendingCreate = completer;
      return completer.future;
    }
    return Future.value(response);
  }

  void completeCreate() {
    _pendingCreate?.complete(
      CheckoutResponse(
        orderId: 'order-1',
        orderNumber: 'ORD-1',
        status: 'pending_payment',
        subtotal: 0,
        shippingTotal: 0,
        buyerFundedBaseAmount: 0,
        createdAt: DateTime.utc(2026, 10, 19),
      ),
    );
    _pendingCreate = null;
  }
}

class _FakeShippingRepository implements ShippingRepository {
  @override
  Future<Result<DeliveryAvailability>> checkDeliveryAvailability(
    CheckDeliveryRequest request,
  ) async => Result.success(
    DeliveryAvailability(
      options: const [
        DeliveryOption(
          shippingSetupId: 'ship-A',
          displayName: 'Kurir A',
          type: 'courier',
          rate: 2222,
        ),
        DeliveryOption(
          shippingSetupId: 'ship-B',
          displayName: 'Kurir B',
          type: 'courier',
          rate: 3333,
        ),
      ],
      productConfigured: true,
    ),
  );

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _FakeAuthController extends AuthController {
  @override
  AuthState build() => AuthState.authenticated(_buyer(), emailVerified: true);
}

class _FakeAddressNotifier extends AddressNotifier {
  @override
  AddressState build() => AddressState(
    addresses: AsyncValue.data([_shippingAddress()]),
    primaryAddress: AsyncValue.data(_shippingAddress()),
  );

  @override
  Future<void> loadAddresses(String userId) async {}
}

AuthUser _buyer() => AuthUser(
  id: 'buyer-1',
  createdAt: DateTime.utc(2026, 8, 1),
  updatedAt: DateTime.utc(2026, 8, 1),
  email: 'buyer@example.com',
  username: 'buyer',
  isEmailVerified: true,
  roles: const [],
  provider: AuthProvider.email,
);

AddressEntity _shippingAddress() => AddressEntity(
  id: 'address-1',
  userId: 'buyer-1',
  province: const Province(id: '31', name: 'DKI Jakarta'),
  city: const City(id: '3171', name: 'Jakarta Selatan', provinceId: '31'),
  district: const District(id: '3171010', name: 'Kebayoran', cityId: '3171'),
  village: const Village(
    id: '3171010001',
    name: 'Melawai',
    districtId: '3171010',
  ),
  streetAddress: 'Jl. Test No. 1',
  postalCode: '12160',
  isPrimary: true,
  createdAt: DateTime.utc(2026, 8, 1),
  updatedAt: DateTime.utc(2026, 8, 1),
);

ForSale _forSale() => ForSale(
  forSaleId: 'sale-1',
  productId: 'product-1',
  title: 'Ikan Koi Test',
  description: 'Deskripsi test',
  price: 1250000,
  stock: 3,
  inventoryModel: ForSaleInventoryModel.inventory,
  media: const [],
  sellerId: 'seller-1',
  status: ForSaleStatus.active,
  visibility: ForSaleVisibility.public,
  createdAt: DateTime.utc(2026, 8, 1),
  updatedAt: DateTime.utc(2026, 8, 1),
);

// ===========================================================================
// HARNESS
// ===========================================================================

class _Harness {
  _Harness(this.preview, this.payments, this.checkout);

  final _PreviewEngine preview;
  final _PaymentEngine payments;
  final _CheckoutRecorder checkout;
}

Future<_Harness> _pumpCheckout(WidgetTester tester) async {
  final preview = _PreviewEngine();
  final payments = _PaymentEngine();
  final checkout = _CheckoutRecorder();

  tester.view.physicalSize = const Size(600, 1800);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(() {
    tester.view.resetPhysicalSize();
    tester.view.resetDevicePixelRatio();
  });

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        loggerServiceProvider.overrideWithValue(LoggerService.instance),
        authControllerProvider.overrideWith(_FakeAuthController.new),
        addressProvider.overrideWith(_FakeAddressNotifier.new),
        forSaleDetailProvider.overrideWith(
          (ref, forSaleId) async => _forSale(),
        ),
        shippingRepositoryProvider.overrideWithValue(_FakeShippingRepository()),
        orderPreviewProvider.overrideWith(
          (ref, params) => preview.request(params),
        ),
        checkoutRepositoryProvider.overrideWithValue(checkout),
        paymentRepositoryProvider.overrideWithValue(payments),
      ],
      child: MaterialApp.router(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        routerConfig: GoRouter(
          initialLocation: '/checkout/sale-1',
          routes: [
            GoRoute(
              path: '/checkout/:forSaleId',
              builder: (context, state) => const CheckoutScreen(
                productId: 'product-1',
                forSaleId: 'sale-1',
              ),
            ),
            GoRoute(
              path: '/orders/:orderId',
              builder: (context, state) => Scaffold(
                body: Text('ORDER_DETAIL:${state.pathParameters['orderId']}'),
              ),
            ),
          ],
        ),
      ),
    ),
  );

  await _settle(tester);
  await _fillRecipientContact(tester);
  return _Harness(preview, payments, checkout);
}

/// Fills the REQUIRED recipient contact so payment/submit tests are not blocked
/// by the contact prerequisite (which has its own dedicated tests).
Future<void> _fillRecipientContact(WidgetTester tester) async {
  await tester.enterText(
    find.byWidgetPredicate(
      (w) =>
          w is TextField &&
          w.decoration?.hintText == 'Nama orang yang menerima paket',
    ),
    'Budi Penerima',
  );
  await tester.enterText(
    find.byWidgetPredicate(
      (w) => w is TextField && w.decoration?.hintText == '08xxxxxxxxxx',
    ),
    '081234567890',
  );
  await tester.pump();
}

/// Bounded pumps only: checkout renders spinners that never settle.
Future<void> _settle(WidgetTester tester) async {
  for (var i = 0; i < 10; i++) {
    await tester.pump(const Duration(milliseconds: 150));
  }
}

Future<void> _tap(WidgetTester tester, Finder finder) async {
  await tester.ensureVisible(finder);
  await tester.pump();
  await tester.tap(finder);
  await tester.pump();
}

/// Selects the canonical shipping option, which triggers the preview.
Future<void> _chooseShipping(WidgetTester tester, String label) async {
  await _tap(tester, find.text(label));
  await _settle(tester);
}

/// Opens the canonical method picker from the current trigger label and picks
/// [option].
Future<void> _pickMethod(
  WidgetTester tester, {
  required String currentLabel,
  required String option,
}) async {
  final trigger = find.text(currentLabel);
  expect(trigger, findsOneWidget, reason: 'trigger must show $currentLabel');
  await _tap(tester, trigger);
  await tester.pump(const Duration(milliseconds: 350));
  final choice = find.text(option);
  expect(choice, findsWidgets, reason: 'picker must offer $option');
  await tester.tap(choice.last);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 350));
  await _settle(tester);
}

ElevatedButton? _submitButton(WidgetTester tester) {
  for (final button in tester.widgetList<ElevatedButton>(
    find.byType(ElevatedButton),
  )) {
    final child = button.child;
    if (child is Text && (child.data ?? '').startsWith('Buat Pesanan')) {
      return button;
    }
  }
  return null;
}

void main() {
  group('explicit selection — no silent default method', () {
    testWidgets(
      'the buyer must choose a method; switching it re-syncs the total and binds the submitted code',
      (tester) async {
        final harness = await _pumpCheckout(tester);
        harness.payments.methodsByToken['token-ship-A'] = [
          'bank_transfer',
          'qris',
        ];

        await _chooseShipping(tester, 'Kurir A');

        // Methods are available, but NOTHING is selected on the buyer's behalf.
        expect(find.text('Pilih metode pembayaran'), findsOneWidget);
        expect(find.text('Total Pembayaran'), findsNWidgets(2));
        expect(find.text('Belum tersedia'), findsNWidgets(2));
        expect(_submitButton(tester)!.onPressed, isNull);
        expect(
          find.text('Pilih metode pembayaran untuk melihat total final.'),
          findsWidgets,
        );

        // Choose the bank transfer (fee 4.000) → final = base + fee.
        await _pickMethod(
          tester,
          currentLabel: 'Pilih metode pembayaran',
          option: 'Transfer Bank',
        );
        expect(find.text('Transfer Bank'), findsOneWidget);
        expect(find.textContaining(_money(_baseA + _bankFee)), findsWidgets);
        expect(find.textContaining(_money(_baseA)), findsNothing);
        expect(_submitButton(tester)!.onPressed, isNotNull);

        // Switch to QRIS (fee 2.000) → the SAME summary/CTA now show the other
        // backend total; no stale fee survives.
        await _pickMethod(
          tester,
          currentLabel: 'Transfer Bank',
          option: 'QRIS',
        );
        expect(find.text('QRIS'), findsOneWidget);
        expect(find.textContaining(_money(_baseA + _qrisFee)), findsWidgets);
        expect(find.textContaining(_money(_baseA + _bankFee)), findsNothing);

        // The order carries exactly the displayed method.
        await _tap(tester, find.textContaining('Buat Pesanan'));
        await _settle(tester);
        expect(harness.checkout.requests.single.paymentMethodCode, 'qris');
        expect(find.textContaining('ORDER_DETAIL:order-1'), findsOneWidget);
      },
    );
  });

  group('pricing refresh — selection is preserved only while still offered', () {
    testWidgets(
      'a method change clears a selection the new token no longer offers (no auto-first fallback)',
      (tester) async {
        final harness = await _pumpCheckout(tester);
        harness.payments.methodsByToken['token-ship-A'] = [
          'bank_transfer',
          'qris',
        ];
        harness.payments.methodsByToken['token-ship-B'] = ['qris'];

        await _chooseShipping(tester, 'Kurir A');
        await _pickMethod(
          tester,
          currentLabel: 'Pilih metode pembayaran',
          option: 'Transfer Bank',
        );
        expect(find.textContaining(_money(_baseA + _bankFee)), findsWidgets);

        // The next preview no longer offers bank_transfer. The buyer's old
        // choice must NOT silently become "the first available method".
        await _chooseShipping(tester, 'Kurir B');
        expect(find.text('Pilih metode pembayaran'), findsOneWidget);
        expect(find.text('Total Pembayaran'), findsNWidgets(2));
        expect(find.text('Belum tersedia'), findsNWidgets(2));
        expect(_submitButton(tester)!.onPressed, isNull);

        // Choosing from the current list re-syncs to the new base.
        await _pickMethod(
          tester,
          currentLabel: 'Pilih metode pembayaran',
          option: 'QRIS',
        );
        expect(find.textContaining(_money(_baseB + _qrisFee)), findsWidgets);
        expect(find.textContaining(_money(_baseA + _bankFee)), findsNothing);
        expect(_submitButton(tester)!.onPressed, isNotNull);
      },
    );
  });

  group('stale method responses', () {
    testWidgets(
      'an older token/request response can never overwrite the current pricing',
      (tester) async {
        final harness = await _pumpCheckout(tester);
        harness.payments.methodsByToken['token-ship-A'] = ['bank_transfer'];
        harness.payments.methodsByToken['token-ship-B'] = ['bank_transfer'];

        // Token A fails once, so the trigger offers a retry.
        harness.payments.failAll = true;
        await _chooseShipping(tester, 'Kurir A');
        expect(find.text('Gagal Memuat Metode Pembayaran'), findsWidgets);

        // Hold the retry (A) and the next token's request (B) open.
        harness.payments.failAll = false;
        harness.payments.defer = true;
        await _tap(tester, find.text('Coba lagi'));

        // Moving to B applies a NEW preview; its methods resolve first.
        await _chooseShipping(tester, 'Kurir B');
        harness.payments.complete('token-ship-B');
        await _settle(tester);
        await _pickMethod(
          tester,
          currentLabel: 'Pilih metode pembayaran',
          option: 'Transfer Bank',
        );
        expect(find.textContaining(_money(_baseB + _bankFee)), findsWidgets);

        // The late A response must be ignored: B remains the displayed money.
        harness.payments.complete('token-ship-A');
        await _settle(tester);
        expect(find.textContaining(_money(_baseB + _bankFee)), findsWidgets);
        expect(find.textContaining(_money(_baseA + _bankFee)), findsNothing);
        expect(find.text('Transfer Bank'), findsOneWidget);
        expect(_submitButton(tester)!.onPressed, isNotNull);
      },
    );
  });

  group('empty and error method states are honest', () {
    testWidgets('an empty method list is unavailable, never "choose one"', (
      tester,
    ) async {
      final harness = await _pumpCheckout(tester);
      harness.payments.methodsByToken['token-ship-A'] = const [];

      await _chooseShipping(tester, 'Kurir A');

      expect(find.text('Tidak ada metode pembayaran tersedia'), findsOneWidget);
      expect(find.text('Metode Pembayaran Tidak Tersedia'), findsWidgets);
      expect(
        find.text('Belum ada metode pembayaran yang tersedia saat ini.'),
        findsWidgets,
      );
      expect(find.text('Pilih metode pembayaran'), findsNothing);
      expect(find.text('Total Pembayaran'), findsNWidgets(2));
      expect(find.text('Belum tersedia'), findsNWidgets(2));
      expect(_submitButton(tester)!.onPressed, isNull);
    });

    testWidgets('a failed method load is retryable and never a success', (
      tester,
    ) async {
      final harness = await _pumpCheckout(tester);
      harness.payments.failAll = true;

      await _chooseShipping(tester, 'Kurir A');
      expect(find.text('Gagal Memuat Metode Pembayaran'), findsWidgets);
      expect(find.text('Coba lagi'), findsWidgets);
      expect(_submitButton(tester)!.onPressed, isNull);
      expect(harness.checkout.createOrderCalls, 0);

      harness.payments.failAll = false;
      await _tap(tester, find.text('Coba lagi'));
      await _settle(tester);

      // Recovered honestly: methods are offered again, still unselected.
      expect(find.text('Pilih metode pembayaran'), findsOneWidget);
      expect(find.text('Gagal Memuat Metode Pembayaran'), findsNothing);
      expect(_submitButton(tester)!.onPressed, isNull);
    });
  });

  group('submit safety', () {
    testWidgets('a retry reuses the SAME idempotency key', (tester) async {
      final harness = await _pumpCheckout(tester);
      harness.checkout.failuresRemaining = 1;

      await _chooseShipping(tester, 'Kurir A');
      await _pickMethod(
        tester,
        currentLabel: 'Pilih metode pembayaran',
        option: 'Transfer Bank',
      );

      // First attempt fails; the key must survive for the retry.
      await _tap(tester, find.textContaining('Buat Pesanan'));
      await _settle(tester);
      expect(harness.checkout.createOrderCalls, 1);

      await _tap(tester, find.textContaining('Buat Pesanan'));
      await _settle(tester);

      expect(harness.checkout.createOrderCalls, 2);
      expect(harness.checkout.idempotencyKeys.length, 2);
      expect(harness.checkout.idempotencyKeys[0], isNotNull);
      expect(
        harness.checkout.idempotencyKeys[1],
        harness.checkout.idempotencyKeys[0],
        reason: 'a retry of the same attempt must reuse its key',
      );
      expect(find.textContaining('ORDER_DETAIL:order-1'), findsOneWidget);
    });

    testWidgets('a rapid double tap issues only one order-creation call', (
      tester,
    ) async {
      final harness = await _pumpCheckout(tester);
      harness.checkout.defer = true;

      await _chooseShipping(tester, 'Kurir A');
      await _pickMethod(
        tester,
        currentLabel: 'Pilih metode pembayaran',
        option: 'Transfer Bank',
      );

      final submit = find.textContaining('Buat Pesanan');
      await tester.tap(submit);
      await tester.tap(submit);
      await tester.pump();

      expect(harness.checkout.createOrderCalls, 1);

      harness.checkout.completeCreate();
      await _settle(tester);
      expect(find.textContaining('ORDER_DETAIL:order-1'), findsOneWidget);
    });
  });

  group('quote changed after disclosure — buyer decides the next attempt', () {
    testWidgets(
      'PAYMENT_METHOD_QUOTE_CHANGED never re-submits: dialog → reload → manual retry',
      (tester) async {
        final harness = await _pumpCheckout(tester);
        harness.payments.methodsByToken['token-ship-A'] = [
          'bank_transfer',
          'qris',
        ];

        await _chooseShipping(tester, 'Kurir A');
        await _pickMethod(
          tester,
          currentLabel: 'Pilih metode pembayaran',
          option: 'Transfer Bank',
        );

        // The disclosed quote version travels with the submitted method so the
        // backend can reject a stale fee configuration.
        expect(
          harness.checkout.requests,
          isEmpty,
          reason: 'nothing is submitted before the buyer taps the CTA',
        );

        // The backend refuses the FIRST attempt: the fee formula changed after
        // this quote was disclosed.
        harness.checkout.quoteChangedRemaining = 1;
        await _tap(tester, find.textContaining('Buat Pesanan'));
        await _settle(tester);

        expect(harness.checkout.createOrderCalls, 1);
        expect(
          harness.checkout.requests.single.paymentMethodQuoteVersion,
          'qv-bank_transfer-v1',
        );
        expect(
          find.textContaining('ORDER_DETAIL:order-1'),
          findsNothing,
          reason: 'a rejected quote must never navigate to a created order',
        );

        // The buyer is TOLD what happened; nothing runs on their behalf.
        expect(find.text('Biaya pembayaran berubah'), findsOneWidget);
        expect(
          find.textContaining('Biaya layanan untuk metode pembayaran'),
          findsOneWidget,
        );
        expect(find.text('Muat ulang'), findsOneWidget);
        await _settle(tester);
        expect(
          harness.checkout.createOrderCalls,
          1,
          reason: 'the quote-change path must never auto-resubmit the order',
        );
        expect(harness.payments.requestedTokens.length, 1);

        // Closing the dialog reloads the CURRENT method list (second fetch for
        // the same token) and leaves the CTA with the buyer.
        await _tap(tester, find.text('Muat ulang'));
        await _settle(tester);
        expect(harness.payments.requestedTokens.length, 2);
        expect(harness.checkout.createOrderCalls, 1);
        expect(find.text('Transfer Bank'), findsOneWidget);
        expect(find.text('Biaya pembayaran berubah'), findsNothing);
        expect(_submitButton(tester)!.onPressed, isNotNull);

        // Only a fresh, explicit tap creates the order.
        await _tap(tester, find.textContaining('Buat Pesanan'));
        await _settle(tester);
        expect(harness.checkout.createOrderCalls, 2);
        expect(find.textContaining('ORDER_DETAIL:order-1'), findsOneWidget);
      },
    );
  });
}
