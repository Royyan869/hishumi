// Checkout cost summary — label + honest total/placeholder behavior.
//
// OWNER-CANONICAL BEHAVIOR UNDER TEST:
// - The payment fee row is labeled "Biaya layanan" (not the old verbose label).
// - Every cost label stays visible. A cost the backend has not produced yet is
//   shown as an explicit status/placeholder ("Menunggu konfirmasi", "—",
//   "Belum tersedia"), never as a fabricated Rp 0.
// - Product price remains visible from the sale surface before a preview.
// - The order summary and the bottom bar share ONE total authority: while a
//   required component is unavailable both say "Belum tersedia"; once the
//   buyer selects a payment method both show the same final amount.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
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
import 'package:hishumi/domains/finance/transaction/payment/domain/repositories/payment_repository.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/providers/payment_providers.dart';
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/notifiers/address_notifier.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/state/address_state.dart';
import 'package:hishumi/shared/shared.dart';

// ===========================================================================
// MONEY FIXTURES
// ===========================================================================

const _subtotal = 111000.0;
const _shipping = 2222.0;
const _escrowBase = 113222.0;
const _paymentFee = 4000;
const _finalPayable = 117222;

String _money(num amount) => amount
    .toStringAsFixed(0)
    .replaceAllMapped(
      RegExp(r'(\d{1,3})(?=(\d{3})+(?!\d))'),
      (match) => '${match[1]}.',
    );

// ===========================================================================
// FAKES
// ===========================================================================

class _FixedShippingRepository implements ShippingRepository {
  _FixedShippingRepository(this.options);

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

class _PreviewBoundary {
  Future<PreviewOrderResult> request(PreviewOrderParams params) async {
    return PreviewOrderResult(
      pricing: const OrderPricing(
        subtotal: _subtotal,
        shippingCost: _shipping,
        serviceFeeAmount: 0,
        totalPayableAmount: _escrowBase,
      ),
      pricingToken: 'token-A',
      shippingMode: 'standard',
      expiresAt: DateTime.now().add(const Duration(minutes: 10)),
    );
  }
}

class _DiscountPreviewBoundary {
  Future<PreviewOrderResult> request(PreviewOrderParams params) async {
    return PreviewOrderResult(
      pricing: const OrderPricing(
        subtotal: 100000,
        discountAmount: 10000,
        discountedProductAmount: 90000,
        shippingCost: 5000,
        serviceFeeAmount: 0,
        totalPayableAmount: 95000,
      ),
      pricingToken: 'token-discount',
      shippingMode: 'standard',
      expiresAt: DateTime.now().add(const Duration(minutes: 10)),
    );
  }
}

class _DiscountPaymentRepository implements PaymentRepository {
  @override
  Future<Result<PreOrderPaymentPricing>> getPreOrderPaymentPricing(
    String pricingToken,
  ) async => Result.success(
    PreOrderPaymentPricing(
      pricingToken: pricingToken,
      expiresAt: DateTime.now().add(const Duration(minutes: 10)),
      escrowAmount: 95000,
      cashAmount: 95000,
      currency: 'IDR',
      methods: const [
        PreOrderPaymentMethodOption(
          methodCode: 'bank_transfer',
          displayName: 'Transfer Bank',
          buyerPaymentFeeAmount: 2000,
          finalPayableAmount: 97000,
        ),
      ],
    ),
  );

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _FakePreOrderPaymentRepository implements PaymentRepository {
  @override
  Future<Result<PreOrderPaymentPricing>> getPreOrderPaymentPricing(
    String pricingToken,
  ) async => Result.success(
    PreOrderPaymentPricing(
      pricingToken: pricingToken,
      expiresAt: DateTime.now().add(const Duration(minutes: 10)),
      escrowAmount: _escrowBase.toInt(),
      cashAmount: _escrowBase.toInt(),
      currency: 'IDR',
      methods: const [
        PreOrderPaymentMethodOption(
          methodCode: 'bank_transfer',
          displayName: 'Transfer Bank',
          buyerPaymentFeeAmount: _paymentFee,
          finalPayableAmount: _finalPayable,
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
  required List<DeliveryOption> shippingOptions,
  Future<PreviewOrderResult> Function(PreviewOrderParams)? previewBuilder,
  PaymentRepository? paymentRepository,
}) async {
  tester.view.physicalSize = const Size(600, 2200);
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
          _FixedShippingRepository(shippingOptions),
        ),
        orderPreviewProvider.overrideWith(
          (ref, params) =>
              (previewBuilder ?? _PreviewBoundary().request)(params),
        ),
        checkoutRepositoryProvider.overrideWithValue(_NoopCheckoutRepository()),
        paymentRepositoryProvider.overrideWithValue(
          paymentRepository ?? _FakePreOrderPaymentRepository(),
        ),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: CheckoutScreen(productId: 'product-1', forSaleId: 'sale-1'),
      ),
    ),
  );

  await _settle(tester);
}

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

/// Chooses the only offered method (Transfer Bank) via the canonical picker.
Future<void> _selectPaymentMethod(WidgetTester tester) async {
  await _tap(tester, find.text('Pilih metode pembayaran'));
  await tester.pump(const Duration(milliseconds: 350));
  final option = find.text('Transfer Bank');
  expect(option, findsWidgets, reason: 'the picker must offer Transfer Bank');
  await tester.tap(option.last);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 350));
  await _settle(tester);
}

void main() {
  group('cost labels are simplified and never fabricate money', () {
    testWidgets(
      'no preview: labels stay, ongkir is pending, fee is "—", total unavailable',
      (tester) async {
        await _pumpCheckout(tester, shippingOptions: const []);

        // Product price still comes from the sale surface.
        expect(find.text('Harga Produk'), findsOneWidget);
        expect(find.textContaining(_money(1250000)), findsWidgets);

        // The fee row uses the simplified label and a placeholder, not Rp 0.
        expect(find.text('Biaya layanan'), findsOneWidget);
        expect(find.text('Biaya Layanan Pembayaran'), findsNothing);
        expect(find.text('—'), findsOneWidget);

        // Ongkir keeps its label with an explicit pending status.
        expect(find.text('Ongkir + Packing'), findsOneWidget);
        expect(find.text('Menunggu konfirmasi'), findsOneWidget);

        // Both surfaces keep the Total label and agree it is unavailable.
        expect(find.text('Total Pembayaran'), findsNWidgets(2));
        expect(find.text('Belum tersedia'), findsNWidgets(2));
        expect(find.textContaining('Rp 0'), findsNothing);

        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'preview but no method: fee unknown, total stays unavailable in both places',
      (tester) async {
        await _pumpCheckout(
          tester,
          shippingOptions: const [
            DeliveryOption(
              shippingSetupId: 'ship-A',
              displayName: 'Kurir A',
              type: 'courier',
              rate: 2222,
            ),
          ],
        );

        // Backend preview costs are shown; shipping is no longer pending.
        expect(find.textContaining(_money(_subtotal)), findsWidgets);
        expect(find.textContaining(_money(_shipping)), findsWidgets);
        expect(find.text('Menunggu konfirmasi'), findsNothing);

        // The method fee is still unknown → placeholder, not a fake zero.
        expect(find.text('Biaya layanan'), findsOneWidget);
        expect(find.text('—'), findsOneWidget);
        expect(find.textContaining('Rp 0'), findsNothing);

        // The pre-fee escrow base is NOT claimed as the final payable.
        expect(find.text('Total Pembayaran'), findsNWidgets(2));
        expect(find.text('Belum tersedia'), findsNWidgets(2));
        expect(find.textContaining(_money(_escrowBase)), findsNothing);
        expect(find.textContaining(_money(_finalPayable)), findsNothing);

        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'after selecting a method, summary and bottom bar show the same final total',
      (tester) async {
        await _pumpCheckout(
          tester,
          shippingOptions: const [
            DeliveryOption(
              shippingSetupId: 'ship-A',
              displayName: 'Kurir A',
              type: 'courier',
              rate: 2222,
            ),
          ],
        );

        await _selectPaymentMethod(tester);

        // The actual backend fee and total replace the placeholders.
        expect(find.text('Biaya layanan'), findsOneWidget);
        expect(
          find.text('Rp ${_money(_paymentFee)}'),
          findsOneWidget,
          reason: 'the available service fee shows its real amount',
        );
        expect(find.text('—'), findsNothing);
        expect(find.text('Belum tersedia'), findsNothing);

        // Exactly two amount texts: the summary total row and the bottom bar
        // header. The CTA label carries the same amount as a third string.
        expect(find.text('Total Pembayaran'), findsNWidgets(2));
        expect(find.text('Rp ${_money(_finalPayable)}'), findsNWidgets(2));
        expect(
          find.descendant(
            of: find.byType(BottomActionBar),
            matching: find.text('Rp ${_money(_finalPayable)}'),
          ),
          findsOneWidget,
          reason: 'the bottom bar must show the same final amount',
        );
        expect(
          find.textContaining(_money(_finalPayable)),
          findsNWidgets(3),
          reason: 'summary total, bottom bar header, and CTA label agree',
        );

        expect(tester.takeException(), isNull);
      },
    );
    testWidgets('discount rows sum P − D = PD and PD + S + F = total', (
      tester,
    ) async {
      await _pumpCheckout(
        tester,
        shippingOptions: const [
          DeliveryOption(
            shippingSetupId: 'ship-A',
            displayName: 'Kurir A',
            type: 'courier',
            rate: 5000,
          ),
        ],
        previewBuilder: _DiscountPreviewBoundary().request,
        paymentRepository: _DiscountPaymentRepository(),
      );

      await _selectPaymentMethod(tester);

      // P, D, PD, S, F. P also appears in the product card (unit + subtotal).
      expect(find.text('Rp ${_money(100000)}'), findsWidgets);
      expect(find.text('-Rp ${_money(10000)}'), findsOneWidget);
      expect(find.text('Harga Setelah Diskon'), findsOneWidget);
      expect(find.text('Rp ${_money(90000)}'), findsOneWidget);
      expect(find.text('Rp ${_money(5000)}'), findsWidgets);
      expect(find.text('Rp ${_money(2000)}'), findsOneWidget);

      // PD + S + F = 97.000 in both summary and bottom bar.
      expect(find.text('Total Pembayaran'), findsNWidgets(2));
      expect(find.text('Rp ${_money(97000)}'), findsNWidgets(2));
      expect(
        find.descendant(
          of: find.byType(BottomActionBar),
          matching: find.text('Rp ${_money(97000)}'),
        ),
        findsOneWidget,
      );
      expect(tester.takeException(), isNull);
    });
  });
}
