// Checkout shipping-OPTION presentation — field-authority proof.
//
// The delivery-option picker renders ONLY what the backend actually sends on
// POST /shipping/check:
//   shipping_option_id · name · transport_type · rate · is_available
// mapped to the Shipping `DeliveryOption{shippingSetupId, displayName, type,
// rate}` entity.
//
// PROOF ENCODED HERE:
// - the transport icon comes from the authoritative `transport_type`;
// - `custom` (and any value outside the canonical vocabulary) gets the neutral
//   package glyph — never a guessed transport icon and never an invented
//   description;
// - the seller-authored service name and the real rate stay visible;
// - selecting an option propagates that exact `shippingSetupId` into the
//   pricing preview that produces the checkout cost.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/checkout.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_providers.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/entities/shipping.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/repositories/shipping_repository.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/repositories/payment_repository.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/providers/payment_providers.dart';
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/notifiers/address_notifier.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/state/address_state.dart';
import 'package:hishumi/shared/shared.dart';

// ===========================================================================
// FAKES
// ===========================================================================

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

/// Records the pricing-preview inputs so the selected `shippingSetupId` can be
/// proven to reach the request that owns the checkout cost.
class _RecordingPreview {
  final List<PreviewOrderParams> requests = [];

  Future<PreviewOrderResult> request(PreviewOrderParams params) async {
    requests.add(params);
    return PreviewOrderResult(
      pricing: const OrderPricing(
        subtotal: 111000,
        shippingCost: 12000,
        serviceFeeAmount: 0,
        totalPayableAmount: 123000,
      ),
      pricingToken: 'token-${params.shippingSetupId ?? 'none'}',
      shippingMode: 'standard',
      expiresAt: DateTime.now().add(const Duration(minutes: 10)),
    );
  }
}

class _FakePaymentRepository implements PaymentRepository {
  @override
  Future<Result<PreOrderPaymentPricing>> getPreOrderPaymentPricing(
    String pricingToken,
  ) async => Result.success(
    PreOrderPaymentPricing(
      pricingToken: pricingToken,
      expiresAt: DateTime.now().add(const Duration(minutes: 10)),
      escrowAmount: 123000,
      cashAmount: 123000,
      currency: 'IDR',
      methods: const [
        PreOrderPaymentMethodOption(
          methodCode: 'bank_transfer',
          displayName: 'Transfer Bank',
          buyerPaymentFeeAmount: 0,
          finalPayableAmount: 123000,
        ),
      ],
    ),
  );

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _NoopCheckoutRepository implements CheckoutRepository {
  @override
  Future<CheckoutResponse> createOrder(
    CheckoutRequest request, {
    String? idempotencyKey,
  }) async => throw UnimplementedError();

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

Future<void> _pumpCheckout(
  WidgetTester tester, {
  required List<DeliveryOption> options,
  _RecordingPreview? preview,
}) async {
  tester.view.physicalSize = const Size(600, 2000);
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
        shippingRepositoryProvider.overrideWithValue(
          _FakeShippingRepository(options),
        ),
        if (preview != null)
          orderPreviewProvider.overrideWith(
            (ref, params) => preview.request(params),
          ),
        checkoutRepositoryProvider.overrideWithValue(_NoopCheckoutRepository()),
        paymentRepositoryProvider.overrideWithValue(_FakePaymentRepository()),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const CheckoutScreen(productId: 'product-1', forSaleId: 'sale-1'),
      ),
    ),
  );

  for (var i = 0; i < 8; i++) {
    await tester.pump(const Duration(milliseconds: 150));
  }
}

RadioListTile<String> _tile(WidgetTester tester, String serviceName) =>
    tester.widget<RadioListTile<String>>(
      find.ancestor(
        of: find.text(serviceName),
        matching: find.byType(RadioListTile<String>),
      ),
    );

void main() {
  group('delivery options — authoritative field presentation', () {
    const options = [
      DeliveryOption(
        shippingSetupId: 'ship-train',
        displayName: 'Ekspres',
        type: 'train',
        rate: 15000,
      ),
      DeliveryOption(
        shippingSetupId: 'ship-bus',
        displayName: 'Kencana',
        type: 'bus',
        rate: 12000,
      ),
      DeliveryOption(
        shippingSetupId: 'ship-plane',
        displayName: 'Udara',
        type: 'plane',
        rate: 30000,
      ),
      // Seller explicitly chose the "custom" category: the transport mode is
      // unknown, so the UI must not guess one.
      DeliveryOption(
        shippingSetupId: 'ship-custom',
        displayName: 'Titip Sopir',
        type: 'custom',
        rate: 5000,
      ),
      // A value outside the canonical vocabulary is equally unknown.
      DeliveryOption(
        shippingSetupId: 'ship-unknown',
        displayName: 'Kurir Lokal',
        type: 'courier',
        rate: 8000,
      ),
    ];

    testWidgets('transport icon comes from the backend transport_type', (
      tester,
    ) async {
      await _pumpCheckout(tester, options: options);

      expect(_tile(tester, 'Ekspres').secondary, isA<Icon>());
      expect((_tile(tester, 'Ekspres').secondary! as Icon).icon, Icons.train);
      expect(
        (_tile(tester, 'Kencana').secondary! as Icon).icon,
        Icons.directions_bus,
      );
      expect((_tile(tester, 'Udara').secondary! as Icon).icon, Icons.flight);
      expect(tester.takeException(), isNull);
    });

    testWidgets(
      'custom / unknown transport gets a neutral icon and no invented copy',
      (tester) async {
        await _pumpCheckout(tester, options: options);

        // Neutral package glyph — the same for `custom` and an unrecognised
        // value; neither is drawn as a transport mode that was never sent.
        expect(
          (_tile(tester, 'Titip Sopir').secondary! as Icon).icon,
          Icons.inventory_2_outlined,
        );
        expect(
          (_tile(tester, 'Kurir Lokal').secondary! as Icon).icon,
          Icons.inventory_2_outlined,
        );
        expect(find.byIcon(Icons.inventory_2_outlined), findsNWidgets(2));

        // The real service name is shown; no invented delivery description and
        // no guessed transport label are rendered for the custom option.
        expect(find.text('Titip Sopir'), findsOneWidget);
        expect(find.text('Antar sampai rumah'), findsNothing);
        expect(find.text('Custom'), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets('the real service name and rate stay visible', (tester) async {
      await _pumpCheckout(tester, options: options);

      expect(find.text('Kencana'), findsOneWidget);
      expect(find.textContaining('12.000'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets(
      'transport type label, service name, cost and indicator are separate',
      (tester) async {
        await _pumpCheckout(tester, options: options);

        final tile = _tile(tester, 'Kencana');

        // The type label comes from `transport_type` (bus), the service name
        // from the seller-authored `name`; they are never merged.
        expect(find.text('Bus'), findsOneWidget);
        expect(find.text('Kencana'), findsOneWidget);
        expect(find.text('Bus Kencana'), findsNothing);
        expect(tile.controlAffinity, ListTileControlAffinity.trailing);

        // The icon leads the row and the selected indicator trails it.
        final iconRect = tester.getRect(
          find.descendant(
            of: find.byWidget(tile),
            matching: find.byIcon(Icons.directions_bus),
          ),
        );
        final nameRect = tester.getRect(
          find.descendant(
            of: find.byWidget(tile),
            matching: find.text('Kencana'),
          ),
        );
        final indicatorRect = tester.getRect(
          find.descendant(
            of: find.byWidget(tile),
            matching: find.byType(Radio<String>),
          ),
        );
        expect(iconRect.right, lessThan(nameRect.left));
        expect(indicatorRect.left, greaterThan(nameRect.left));

        // Cost stays visible below the name.
        final costRect = tester.getRect(
          find.descendant(
            of: find.byWidget(tile),
            matching: find.textContaining('12.000'),
          ),
        );
        expect(costRect.top, greaterThan(nameRect.bottom - 1));
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets('the removed shipping clarity banner is not rendered', (
      tester,
    ) async {
      await _pumpCheckout(tester, options: options);

      // Owner decision: the seller-managed-shipping explainer banner was
      // removed from checkout. Checkout must render no replacement copy.
      expect(find.text('Pengiriman dikelola oleh penjual'), findsNothing);
      expect(
        find.textContaining(
          'penjual akan menginformasikan opsi pengiriman yang tersedia',
        ),
        findsNothing,
      );
      expect(tester.takeException(), isNull);
    });
  });

  group('delivery option selection keeps the cost path intact', () {
    testWidgets('the selected option id reaches the pricing preview', (
      tester,
    ) async {
      final preview = _RecordingPreview();
      await _pumpCheckout(
        tester,
        options: const [
          DeliveryOption(
            shippingSetupId: 'ship-train',
            displayName: 'Ekspres',
            type: 'train',
            rate: 15000,
          ),
          DeliveryOption(
            shippingSetupId: 'ship-bus',
            displayName: 'Kencana',
            type: 'bus',
            rate: 12000,
          ),
        ],
        preview: preview,
      );

      // No option is auto-selected while several are offered.
      expect(preview.requests, isEmpty);

      await tester.ensureVisible(find.text('Kencana'));
      await tester.pump();
      await tester.tap(find.text('Kencana'));
      for (var i = 0; i < 8; i++) {
        await tester.pump(const Duration(milliseconds: 150));
      }

      // The exact backend option id owns the preview that produces the cost.
      expect(preview.requests.last.shippingSetupId, 'ship-bus');
      expect(tester.takeException(), isNull);
    });
  });
}
