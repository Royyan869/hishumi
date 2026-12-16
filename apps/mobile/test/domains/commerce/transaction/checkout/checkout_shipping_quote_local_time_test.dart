import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/checkout.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_providers.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/repositories/payment_repository.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/providers/payment_providers.dart';
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/notifiers/address_notifier.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/state/address_state.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';
import 'package:hishumi/generated/app_localizations.dart';

// WIRE SHAPE: the pricing-token projection carries `expires_at` as an
// RFC3339 instant (offset-bearing). The checkout quote card must render that
// instant in the DEVICE's local timezone, never as the raw UTC wall time.
void main() {
  setUpAll(() => initializeDateFormatting('id'));

  testWidgets(
    'checkout quote expiry renders the UTC instant in device local time',
    (tester) async {
      final utc = DateTime.parse('2026-10-26T16:32:00Z');
      expect(
        utc.isUtc,
        isTrue,
        reason: 'fixture must exercise the UTC wire shape',
      );

      await _pumpQuoteCheckout(tester, expiresAt: utc);

      expect(find.text('Berlaku sampai'), findsOneWidget);

      final expectedLocal = AppFormatters.forLanguageCode(
        'id',
      ).formatDateTime(utc.toLocal());
      expect(find.text(expectedLocal), findsOneWidget);

      // On a machine with a non-zero offset, prove the raw UTC wall time is
      // NOT what the buyer sees. On a UTC-only runner this assertion is vacuous.
      if (utc.toLocal().timeZoneOffset != Duration.zero) {
        expect(
          find.text(AppFormatters.forLanguageCode('id').formatDateTime(utc)),
          findsNothing,
          reason: 'the checkout quote card must not display raw UTC wall time',
        );
      }
    },
  );
}

Future<void> _pumpQuoteCheckout(
  WidgetTester tester, {
  required DateTime expiresAt,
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
        authControllerProvider.overrideWith(_FakeAuthController.new),
        addressProvider.overrideWith(
          () => _FakeAddressNotifier([_shippingAddress()]),
        ),
        forSaleDetailProvider.overrideWith(
          (ref, forSaleId) async => _forSale(),
        ),
        orderPreviewProvider.overrideWith(
          (ref, params) async => _quotePreview(expiresAt),
        ),
        checkoutRepositoryProvider.overrideWithValue(_NoopCheckoutRepository()),
        paymentRepositoryProvider.overrideWithValue(_FakePaymentRepository()),
      ],
      child: MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const CheckoutScreen(
          productId: 'product-1',
          forSaleId: 'sale-1',
          shippingQuoteId: 'quote-1',
          chatId: 'chat-1',
        ),
      ),
    ),
  );

  // Bounded pumps only: the screen renders a pricing spinner while
  // prerequisites are in flight, so `pumpAndSettle` never settles.
  await _settle(tester);
}

Future<void> _settle(WidgetTester tester) async {
  for (var i = 0; i < 8; i++) {
    await tester.pump(const Duration(milliseconds: 150));
  }
}

PreviewOrderResult _quotePreview(DateTime expiresAt) => PreviewOrderResult(
  pricing: const OrderPricing(
    subtotal: 100000,
    shippingCost: 25000,
    serviceFeeAmount: 0,
    totalPayableAmount: 125000,
  ),
  pricingToken: 'token-quote-1',
  shippingMode: 'quote',
  expiresAt: DateTime.now().add(const Duration(minutes: 10)),
  shippingQuote: ShippingQuoteInfo(
    id: 'quote-1',
    status: 'ACTIVE',
    transportType: 'train',
    courierName: 'Bus Kencana',
    cost: 25000,
    destinationProvinceId: '31',
    destinationProvinceName: 'DKI Jakarta',
    destinationCityId: '3171',
    destinationCityName: 'Jakarta Selatan',
    expiresAt: expiresAt,
    checkoutUsable: true,
  ),
);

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

class _NoopCheckoutRepository implements CheckoutRepository {
  @override
  Future<CheckoutResponse> createOrder(
    CheckoutRequest request, {
    String? idempotencyKey,
  }) async => throw UnimplementedError();

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _FakePaymentRepository implements PaymentRepository {
  @override
  Future<Result<PreOrderPaymentPricing>> getPreOrderPaymentPricing(
    String pricingToken,
  ) async => Result.success(
    PreOrderPaymentPricing(
      pricingToken: pricingToken,
      expiresAt: DateTime.now().add(const Duration(minutes: 10)),
      escrowAmount: 125000,
      cashAmount: 125000,
      currency: 'IDR',
      methods: const [
        PreOrderPaymentMethodOption(
          methodCode: 'bank_transfer',
          displayName: 'Transfer Bank',
          buyerPaymentFeeAmount: 0,
          finalPayableAmount: 125000,
        ),
      ],
    ),
  );

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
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
