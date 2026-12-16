// Checkout preview convergence — R1 / R1.1 / R1.2 behavior proof.
//
// ROOT CAUSE PROVEN HERE (R1): the screen read the canonical preview provider
// WITHOUT awaiting its future. The provider family key was built from the
// current inputs, so a fresh key was AsyncLoading and `hasValue` stayed false:
// the backend pricing was never applied, readiness never became true, and
// "Buat Pesanan" was permanently unreachable.
//
// These are BEHAVIOR tests: they drive the real screen, the real readiness
// projection and the real order-creation guard through the real provider graph
// (with the pricing/shipping providers faked at the boundary). No source-text
// assertion appears in this file.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/api/api_error_codes.dart' as api_codes;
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
// FAKES
// ===========================================================================

/// Records whether order creation was ever attempted.
class _RecordingCheckoutRepository implements CheckoutRepository {
  int createOrderCalls = 0;
  CheckoutRequest? lastRequest;
  Object? failure;

  @override
  Future<CheckoutResponse> createOrder(
    CheckoutRequest request, {
    String? idempotencyKey,
  }) async {
    createOrderCalls++;
    lastRequest = request;
    if (failure != null) throw failure!;
    return CheckoutResponse(
      orderId: 'order-1',
      orderNumber: 'ORD-1',
      status: 'pending_payment',
      subtotal: 0,
      shippingTotal: 0,
      buyerFundedBaseAmount: 0,
      createdAt: DateTime.utc(2026, 9, 18),
    );
  }
}

/// Fake canonical pre-order payment pricing: one method per token, with the
/// final payable equal to that preview's subtotal + shipping. The token encodes
/// the shipping-option key (`token-<key>`), so the fake can mirror the same
/// money the preview engine produced.
class _FakePreOrderPaymentRepository implements PaymentRepository {
  /// Any payment initiation from checkout is a contract violation: order
  /// creation and payment initiation are separate lifecycles.
  int createPaymentCalls = 0;

  @override
  Future<Result<PaymentIntent>> createPayment(
    CreatePaymentRequest request,
  ) async {
    createPaymentCalls++;
    throw StateError('checkout must never initiate a payment');
  }

  @override
  Future<Result<PreOrderPaymentPricing>> getPreOrderPaymentPricing(
    String pricingToken,
  ) async {
    final key = pricingToken.replaceFirst('token-', '');
    final total =
        (_PreviewEngine.subtotals[key] ?? 0.0) +
        (_PreviewEngine.shipping[key] ?? 0.0);
    return Result.success(
      PreOrderPaymentPricing(
        pricingToken: pricingToken,
        expiresAt: DateTime.now().add(const Duration(minutes: 10)),
        escrowAmount: total.toInt(),
        cashAmount: total.toInt(),
        currency: 'IDR',
        methods: [
          PreOrderPaymentMethodOption(
            methodCode: 'bank_transfer',
            displayName: 'Transfer Bank',
            buyerPaymentFeeAmount: 0,
            finalPayableAmount: total.toInt(),
          ),
        ],
      ),
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

/// Drives the canonical preview boundary: every request is recorded, and the
/// result can be held open so overlapping-input scenarios are deterministic.
class _PreviewEngine {
  final Map<String, Completer<PreviewOrderResult>> _pending = {};

  /// Signatures (shipping option id) of every preview request, in order.
  final List<String> started = [];
  final List<PreviewOrderParams> requests = [];

  /// When true a request completes immediately with the canonical result.
  bool autoComplete = true;

  /// When set, every request fails with this error.
  Object? failure;

  static const subtotals = {'ship-A': 111000.0, 'ship-B': 222000.0};
  static const shipping = {'ship-A': 2222.0, 'ship-B': 3333.0};

  static String keyOf(PreviewOrderParams params) =>
      params.shippingSetupId ?? params.shippingQuoteId ?? 'none';

  Future<PreviewOrderResult> request(PreviewOrderParams params) {
    final key = keyOf(params);
    started.add(key);
    requests.add(params);
    if (failure != null) {
      return Future<PreviewOrderResult>.error(failure!);
    }
    final completer = Completer<PreviewOrderResult>();
    _pending[key] = completer;
    if (autoComplete) {
      completer.complete(resultFor(key));
    }
    return completer.future;
  }

  PreviewOrderResult resultFor(String key) {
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

  /// Resolves the request that is still in flight for [key].
  void complete(String key) {
    final completer = _pending.remove(key);
    completer?.complete(resultFor(key));
  }
}

class _FakeShippingRepository implements ShippingRepository {
  _FakeShippingRepository(this.options);

  final List<DeliveryOption> options;

  @override
  Future<Result<DeliveryAvailability>> checkDeliveryAvailability(
    CheckDeliveryRequest request,
  ) async => Result.success(
    DeliveryAvailability(options: options, productConfigured: true),
  );

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _FakeAuthController extends AuthController {
  @override
  AuthState build() => AuthState.authenticated(_buyer(), emailVerified: true);
}

class _FakeAddressNotifier extends AddressNotifier {
  _FakeAddressNotifier(this.addresses);

  final List<AddressEntity> addresses;

  @override
  AddressState build() => AddressState(
    addresses: AsyncValue.data(addresses),
    primaryAddress: AsyncValue.data(addresses.first),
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

ForSale _forSale({
  int stock = 3,
  ForSaleInventoryModel inventoryModel = ForSaleInventoryModel.inventory,
}) => ForSale(
  forSaleId: 'sale-1',
  productId: 'product-1',
  title: 'Ikan Koi Test',
  description: 'Deskripsi test',
  price: 1250000,
  stock: stock,
  inventoryModel: inventoryModel,
  media: const [],
  sellerId: 'seller-1',
  status: ForSaleStatus.active,
  visibility: ForSaleVisibility.public,
  createdAt: DateTime.utc(2026, 8, 1),
  updatedAt: DateTime.utc(2026, 8, 1),
);

DeliveryOption _option(String id, String label, double rate) => DeliveryOption(
  shippingSetupId: id,
  displayName: label,
  type: 'courier',
  rate: rate,
);

// ===========================================================================
// HARNESS
// ===========================================================================

/// Compact thousand-separated amount, exactly as the checkout surfaces render
/// money (summary rows and the primary action label).
String _money(double amount) => amount
    .toStringAsFixed(0)
    .replaceAllMapped(
      RegExp(r'(\d{1,3})(?=(\d{3})+(?!\d))'),
      (match) => '${match[1]}.',
    );

final _shipA = _option('ship-A', 'Kurir A', 2222);
final _shipB = _option('ship-B', 'Kurir B', 3333);

class _Harness {
  _Harness(this.engine, this.repository, this.paymentRepository);

  final _PreviewEngine engine;
  final _RecordingCheckoutRepository repository;
  final _FakePreOrderPaymentRepository paymentRepository;
}

Future<_Harness> _pumpCheckout(
  WidgetTester tester, {
  required _PreviewEngine engine,
  required List<DeliveryOption> options,
  String? negotiationId,
  int stock = 3,
  ForSaleInventoryModel inventoryModel = ForSaleInventoryModel.inventory,
  GoRouter? router,
  Object? createOrderFailure,
}) async {
  final repository = _RecordingCheckoutRepository()
    ..failure = createOrderFailure;
  final paymentRepository = _FakePreOrderPaymentRepository();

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
        addressProvider.overrideWith(
          () => _FakeAddressNotifier([_shippingAddress()]),
        ),
        forSaleDetailProvider.overrideWith(
          (ref, forSaleId) async =>
              _forSale(stock: stock, inventoryModel: inventoryModel),
        ),
        shippingRepositoryProvider.overrideWithValue(
          _FakeShippingRepository(options),
        ),
        orderPreviewProvider.overrideWith(
          (ref, params) => engine.request(params),
        ),
        checkoutRepositoryProvider.overrideWithValue(repository),
        paymentRepositoryProvider.overrideWithValue(paymentRepository),
      ],
      child: router == null
          ? MaterialApp(
              localizationsDelegates: AppLocalizations.localizationsDelegates,
              supportedLocales: AppLocalizations.supportedLocales,
              locale: const Locale('id'),
              home: CheckoutScreen(
                productId: 'product-1',
                forSaleId: 'sale-1',
                negotiationId: negotiationId,
              ),
            )
          : MaterialApp.router(
              localizationsDelegates: AppLocalizations.localizationsDelegates,
              supportedLocales: AppLocalizations.supportedLocales,
              locale: const Locale('id'),
              routerConfig: router,
            ),
    ),
  );

  await _settle(tester);
  await _fillRecipientContact(tester);
  return _Harness(engine, repository, paymentRepository);
}

/// Fills the REQUIRED recipient contact so tests that are about other states
/// (pricing, shipping, payment) are not blocked by the contact prerequisite.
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

/// Bounded pumps only: the pricing indicator renders a spinner while it is
/// loading, so `pumpAndSettle` would never settle.
Future<void> _settle(WidgetTester tester) async {
  for (var i = 0; i < 8; i++) {
    await tester.pump(const Duration(milliseconds: 150));
  }
}

/// Taps like a user would: the checkout body scrolls, so bring the target into
/// view first.
Future<void> _tap(WidgetTester tester, Finder finder) async {
  await tester.ensureVisible(finder);
  await tester.pump();
  await tester.tap(finder);
  await tester.pump();
}

/// Chooses a payment method through the canonical trigger + picker sheet.
///
/// Checkout NEVER preselects a method: until the buyer chooses one, the final
/// payable is unknown and the CTA is gated by readiness.
Future<void> _selectPaymentMethod(
  WidgetTester tester, {
  String displayName = 'Transfer Bank',
}) async {
  final trigger = find.text('Pilih metode pembayaran');
  expect(trigger, findsOneWidget, reason: 'no method may be preselected');
  await _tap(tester, trigger);
  await tester.pump(const Duration(milliseconds: 350));
  final option = find.text(displayName);
  expect(option, findsWidgets, reason: 'the picker must offer $displayName');
  await tester.tap(option.last);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 350));
  await _settle(tester);
}

/// The primary checkout action ("Buat Pesanan…").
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
  group('R1 — the canonical preview actually resolves', () {
    testWidgets(
      'backend pricing becomes the checkout money and the action becomes reachable',
      (tester) async {
        final engine = _PreviewEngine();
        await _pumpCheckout(
          tester,
          engine: engine,
          options: [_shipA], // single option → auto-selected by the screen
        );

        // The preview was requested through the canonical provider boundary…
        expect(engine.started, ['ship-A']);

        // …and its result is what the buyer now sees as the price breakdown.
        // With no method chosen, the PRE-FEE final total is deliberately not
        // claimed yet (the bottom bar and summary agree it is unknown).
        expect(find.textContaining(_money(111000)), findsWidgets);
        expect(find.textContaining(_money(2222)), findsWidgets);
        expect(find.textContaining(_money(113222)), findsNothing);

        // The local projection is gone: this is backend money, not a local one.
        expect(
          find.text('Harga lokal sementara — menunggu harga dari server'),
          findsNothing,
        );

        final submit = _submitButton(tester);
        expect(submit, isNotNull, reason: 'the primary action must exist');
        expect(
          submit!.onPressed,
          isNull,
          reason: 'no method is preselected, so checkout is not payable yet',
        );

        // The buyer's explicit choice unlocks the final total + the action.
        await _selectPaymentMethod(tester);
        expect(find.textContaining(_money(113222)), findsWidgets);
        expect(_submitButton(tester)!.onPressed, isNotNull);
        expect(find.textContaining('Buat Pesanan'), findsWidgets);
      },
    );
  });

  group('R1.1 — stale / out-of-order results can never become current', () {
    testWidgets(
      'a result for changed inputs is discarded, the latest inputs win, and no refresh is dropped',
      (tester) async {
        final engine = _PreviewEngine()..autoComplete = false;
        final harness = await _pumpCheckout(
          tester,
          engine: engine,
          options: [_shipA, _shipB],
        );

        // No option selected yet: the honest state is a prerequisite, and no
        // order can be created.
        expect(
          find.text('Pilih opsi pengiriman untuk memuat harga dari server.'),
          findsWidgets,
        );
        expect(_submitButton(tester)!.onPressed, isNull);

        // Select A → request A is in flight.
        await _tap(tester, find.text('Kurir A'));
        await _settle(tester);
        expect(engine.started, ['ship-A']);
        expect(_submitButton(tester)!.onPressed, isNull);
        expect(find.textContaining(_money(113222)), findsNothing);

        // Change the input while A is still in flight: B must not be issued
        // concurrently, and the change must be QUEUED.
        await _tap(tester, find.text('Kurir B'));
        await _settle(tester);
        expect(
          engine.started,
          ['ship-A'],
          reason: 'a single preview request may be in flight at a time',
        );

        // A completes AFTER the inputs changed → it must be discarded.
        engine.complete('ship-A');
        await _settle(tester);
        expect(
          find.textContaining(_money(113222)),
          findsNothing,
          reason: 'a preview for other inputs must never be applied',
        );
        expect(
          engine.started,
          ['ship-A', 'ship-B'],
          reason: 'the queued refresh must be re-issued with the latest inputs',
        );
        expect(
          _submitButton(tester)!.onPressed,
          isNull,
          reason: 'stale pricing can never enable the primary action',
        );

        // Even a direct tap while not ready must not create an order.
        await tester.tap(find.textContaining('Buat Pesanan'));
        await _settle(tester);
        expect(harness.repository.createOrderCalls, 0);

        // B completes → B is the current preview. No method was ever chosen,
        // so the final payable stays unknown until the buyer picks one.
        engine.complete('ship-B');
        await _settle(tester);
        expect(find.textContaining(_money(225333)), findsNothing);
        expect(find.textContaining(_money(113222)), findsNothing);
        expect(_submitButton(tester)!.onPressed, isNull);

        await _selectPaymentMethod(tester);
        expect(find.textContaining(_money(225333)), findsWidgets);
        expect(find.textContaining(_money(113222)), findsNothing);
        expect(_submitButton(tester)!.onPressed, isNotNull);
      },
    );

    testWidgets(
      'changing an input invalidates the applied preview until it is refreshed',
      (tester) async {
        final engine = _PreviewEngine();
        final harness = await _pumpCheckout(
          tester,
          engine: engine,
          options: [_shipA, _shipB],
        );

        // A → applied; the buyer chooses a method, making it ready.
        await _tap(tester, find.text('Kurir A'));
        await _settle(tester);
        await _selectPaymentMethod(tester);
        expect(find.textContaining(_money(113222)), findsWidgets);
        expect(_submitButton(tester)!.onPressed, isNotNull);

        // Now hold the next request open and change the input.
        engine.autoComplete = false;
        await _tap(tester, find.text('Kurir B'));
        await _settle(tester);

        // The preview applied for A is no longer current, so it must not be
        // shown as checkout money, and the action must be unreachable.
        expect(
          find.textContaining(_money(113222)),
          findsNothing,
          reason: 'the previous preview is not current anymore',
        );
        expect(_submitButton(tester)!.onPressed, isNull);

        await tester.tap(find.textContaining('Buat Pesanan'));
        await _settle(tester);
        expect(harness.repository.createOrderCalls, 0);

        engine.complete('ship-B');
        await _settle(tester);
        expect(find.textContaining(_money(225333)), findsWidgets);
        expect(_submitButton(tester)!.onPressed, isNotNull);
      },
    );
  });

  group('R1.2 — readiness is truthful', () {
    testWidgets(
      'a failed preview becomes an actionable retry state, never a permanent spinner',
      (tester) async {
        final engine = _PreviewEngine()..failure = Exception('preview down');
        await _pumpCheckout(tester, engine: engine, options: [_shipA]);

        expect(
          engine.started,
          ['ship-A'],
          reason: 'a failed preview must not be silently retried in the dark',
        );
        expect(find.text('Gagal Memuat Harga'), findsWidgets);
        expect(
          find.text('Memuat harga dari server...'),
          findsNothing,
          reason: 'a failure must not be presented as loading',
        );
        expect(find.text('Muat Ulang'), findsWidgets);
        expect(_submitButton(tester)!.onPressed, isNull);

        // Retry actually re-requests pricing and recovers.
        engine.failure = null;
        await _tap(tester, find.text('Muat Ulang').first);
        await _settle(tester);

        expect(engine.started.length, 2);
        expect(find.textContaining(_money(113222)), findsNothing);
        expect(_submitButton(tester)!.onPressed, isNull);

        await _selectPaymentMethod(tester);
        expect(find.textContaining(_money(113222)), findsWidgets);
        expect(_submitButton(tester)!.onPressed, isNotNull);
      },
    );

    testWidgets('a not-ready checkout cannot create an order', (tester) async {
      final engine = _PreviewEngine();
      final harness = await _pumpCheckout(
        tester,
        engine: engine,
        options: [_shipA, _shipB],
      );

      expect(engine.started, isEmpty);
      expect(_submitButton(tester)!.onPressed, isNull);

      await tester.tap(find.textContaining('Buat Pesanan'));
      await _settle(tester);
      expect(harness.repository.createOrderCalls, 0);
    });
  });

  group('quantity selector behavioral proof', () {
    testWidgets('stock zero blocks selector and purchase', (tester) async {
      final engine = _PreviewEngine();
      await _pumpCheckout(tester, engine: engine, options: [_shipA], stock: 0);

      expect(find.text('Tambah jumlah'), findsNothing);
      expect(find.text('Kurangi jumlah'), findsNothing);
      expect(_submitButton(tester)?.onPressed, isNull);
      expect(engine.requests, isEmpty);
    });

    testWidgets('stock one hides selector and keeps quantity one', (
      tester,
    ) async {
      final engine = _PreviewEngine();
      final router = GoRouter(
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
            builder: (context, state) => const Scaffold(),
          ),
        ],
      );
      final harness = await _pumpCheckout(
        tester,
        engine: engine,
        options: [_shipA],
        stock: 1,
        router: router,
      );

      expect(find.text('Tambah jumlah'), findsNothing);
      expect(find.text('Kurangi jumlah'), findsNothing);
      expect(find.text('Sisa stok: 1'), findsOneWidget);
      expect(engine.requests.single.quantity, 1);
      await _selectPaymentMethod(tester);
      expect(_submitButton(tester)!.onPressed, isNotNull);
      await _tap(tester, find.textContaining('Buat Pesanan'));
      await _settle(tester);
      expect(harness.repository.lastRequest!.quantity, 1);
    });

    testWidgets(
      'unique never offers a selector even with stock-shaped data and keeps quantity one',
      (tester) async {
        final engine = _PreviewEngine();
        await _pumpCheckout(
          tester,
          engine: engine,
          options: [_shipA],
          // Quantity-shaped data on a unique listing: the model must still win.
          stock: 5,
          inventoryModel: ForSaleInventoryModel.unique,
        );

        expect(find.text('Tambah jumlah'), findsNothing);
        expect(find.text('Kurangi jumlah'), findsNothing);
        expect(find.text('Sisa stok: 1'), findsNothing);
        expect(find.text('Jumlah'), findsNothing);
        expect(engine.requests.last.quantity, 1);
      },
    );

    testWidgets(
      'direct stock five respects minimum maximum and propagates three',
      (tester) async {
        final engine = _PreviewEngine();
        final router = GoRouter(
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
              builder: (context, state) => const Scaffold(),
            ),
          ],
        );
        final harness = await _pumpCheckout(
          tester,
          engine: engine,
          options: [_shipA],
          stock: 5,
          router: router,
        );

        final minus = find.byTooltip('Kurangi jumlah');
        final plus = find.byTooltip('Tambah jumlah');
        expect(find.text('1'), findsWidgets);
        await _tap(tester, minus);
        expect(find.text('1'), findsWidgets);
        for (var i = 0; i < 5; i++) {
          await _tap(tester, plus);
        }
        expect(find.text('5'), findsWidgets);
        await _tap(tester, minus);
        await _tap(tester, minus);
        expect(find.text('3'), findsWidgets);
        await _settle(tester);
        expect(engine.requests.last.quantity, 3);
        await _selectPaymentMethod(tester);
        await _tap(tester, find.textContaining('Buat Pesanan'));
        await _settle(tester);
        expect(harness.repository.lastRequest!.quantity, 3);
      },
    );

    testWidgets('accepted negotiation uses same quantity propagation', (
      tester,
    ) async {
      final engine = _PreviewEngine();
      final router = GoRouter(
        initialLocation: '/checkout/sale-1',
        routes: [
          GoRoute(
            path: '/checkout/:forSaleId',
            builder: (context, state) => const CheckoutScreen(
              productId: 'product-1',
              forSaleId: 'sale-1',
              negotiationId: 'accepted-nego-1',
            ),
          ),
          GoRoute(
            path: '/orders/:orderId',
            builder: (context, state) => const Scaffold(),
          ),
        ],
      );
      final harness = await _pumpCheckout(
        tester,
        engine: engine,
        options: [_shipA],
        stock: 5,
        negotiationId: 'accepted-nego-1',
        router: router,
      );
      await _tap(tester, find.byTooltip('Tambah jumlah'));
      await _tap(tester, find.byTooltip('Tambah jumlah'));
      await _settle(tester);
      expect(engine.requests.last.quantity, 3);
      expect(engine.requests.last.negotiationId, 'accepted-nego-1');
      expect(
        find.textContaining(_money(1250000)),
        findsNothing,
        reason:
            'negotiation must use the backend deal price, never the listing price',
      );
      await _selectPaymentMethod(tester);
      await _tap(tester, find.textContaining('Buat Pesanan'));
      await _settle(tester);
      expect(harness.repository.lastRequest!.quantity, 3);
      expect(harness.repository.lastRequest!.negotiationId, 'accepted-nego-1');
    });

    testWidgets(
      'negotiation: changing quantity discards the previous preview until refreshed',
      (tester) async {
        final engine = _PreviewEngine();
        final router = GoRouter(
          initialLocation: '/checkout/sale-1',
          routes: [
            GoRoute(
              path: '/checkout/:forSaleId',
              builder: (context, state) => const CheckoutScreen(
                productId: 'product-1',
                forSaleId: 'sale-1',
                negotiationId: 'accepted-nego-1',
              ),
            ),
            GoRoute(
              path: '/orders/:orderId',
              builder: (context, state) => const Scaffold(),
            ),
          ],
        );
        await _pumpCheckout(
          tester,
          engine: engine,
          options: [_shipA], // single option → auto-selected shipping
          stock: 5,
          negotiationId: 'accepted-nego-1',
          router: router,
        );

        // First preview applied (auto-completed): its (per-unit × qty) subtotal
        // is the on-screen product amount.
        expect(find.textContaining(_money(111000)), findsWidgets);

        // Hold the next request open, then raise the quantity. The applied
        // preview no longer matches the chosen quantity and must not be shown.
        engine.autoComplete = false;
        await _tap(tester, find.byTooltip('Tambah jumlah'));
        await _settle(tester);

        expect(engine.requests.last.quantity, 2);
        expect(
          find.textContaining(_money(111000)),
          findsNothing,
          reason: 'a preview for the old quantity must be discarded',
        );
        expect(_submitButton(tester)!.onPressed, isNull);

        // The refreshed preview (new quantity) becomes current.
        engine.complete('ship-A');
        await _settle(tester);
        expect(find.textContaining(_money(111000)), findsWidgets);
      },
    );
  });

  group(
    'canonical handoff — order creation → Order Detail (no auto-payment)',
    () {
      testWidgets(
        'tapping "Buat Pesanan" creates the order, lands on Order Detail, and never initiates payment',
        (tester) async {
          final engine = _PreviewEngine();
          final router = GoRouter(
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
          );

          final harness = await _pumpCheckout(
            tester,
            engine: engine,
            options: [_shipA], // single option → auto-selected shipping
            router: router,
          );

          // Checkout never picks a payment method on the buyer's behalf.
          expect(_submitButton(tester)!.onPressed, isNull);
          await _selectPaymentMethod(tester);
          expect(_submitButton(tester)!.onPressed, isNotNull);

          await _tap(tester, find.textContaining('Buat Pesanan'));
          await _settle(tester);

          // Order created exactly once…
          expect(harness.repository.createOrderCalls, 1);
          // …and handed off to the canonical Order Detail surface.
          expect(find.textContaining('ORDER_DETAIL:order-1'), findsOneWidget);
          // Order creation NEVER auto-initiates a payment.
          expect(harness.paymentRepository.createPaymentCalls, 0);
        },
      );
    },
  );

  group('order-time shipping quote rejection recovery', () {
    CheckoutException rejection(String code) => CheckoutException(
      message: 'backend $code',
      failure: checkoutFailureFromCode(code) ?? CheckoutFailure.unknown,
      code: code,
    );

    testWidgets('expired quote sends the buyer back to Chat for a new quote', (
      tester,
    ) async {
      final engine = _PreviewEngine();
      final harness = await _pumpCheckout(
        tester,
        engine: engine,
        options: [_shipA],
        createOrderFailure: rejection(api_codes.shippingQuoteExpired),
      );

      await _selectPaymentMethod(tester);
      await _tap(tester, find.textContaining('Buat Pesanan'));
      await _settle(tester);

      expect(harness.repository.createOrderCalls, 1);
      expect(find.text('Penawaran Ongkir Kedaluwarsa'), findsOneWidget);
      expect(
        find.textContaining('minta penawaran ongkir baru'),
        findsOneWidget,
      );
      expect(find.text('Kembali ke Chat'), findsOneWidget);
      expect(find.text('Refresh Harga'), findsNothing);
      expect(find.textContaining('Produk mungkin telah terjual'), findsNothing);
    });

    testWidgets(
      'unavailable quote never claims the product sold or asks for a price refresh',
      (tester) async {
        final engine = _PreviewEngine();
        await _pumpCheckout(
          tester,
          engine: engine,
          options: [_shipA],
          createOrderFailure: rejection(api_codes.shippingQuoteUnavailable),
        );

        await _selectPaymentMethod(tester);
        await _tap(tester, find.textContaining('Buat Pesanan'));
        await _settle(tester);

        expect(find.text('Penawaran Ongkir Tidak Berlaku'), findsOneWidget);
        expect(find.text('Kembali ke Chat'), findsOneWidget);
        expect(find.text('Refresh Harga'), findsNothing);
        expect(
          find.textContaining('Produk mungkin telah terjual'),
          findsNothing,
        );
      },
    );

    testWidgets('address mismatch explains the quote destination lock', (
      tester,
    ) async {
      final engine = _PreviewEngine();
      await _pumpCheckout(
        tester,
        engine: engine,
        options: [_shipA],
        createOrderFailure: rejection(api_codes.shippingQuoteAddressMismatch),
      );

      await _selectPaymentMethod(tester);
      await _tap(tester, find.textContaining('Buat Pesanan'));
      await _settle(tester);

      expect(find.text('Alamat Tidak Sesuai Penawaran Ongkir'), findsOneWidget);
      expect(find.textContaining('Pilih alamat yang sesuai'), findsOneWidget);
      expect(find.text('Mengerti'), findsOneWidget);
      expect(find.text('Kembali ke Chat'), findsNothing);
      expect(find.text('Refresh Harga'), findsNothing);
    });
  });
}
