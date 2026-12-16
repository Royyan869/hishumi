// Checkout promo convergence:
// - promo is usable before an address is selected;
// - the backend application is shown as one success surface with D and PD;
// - section order is product → address → shipping → promo → notes → summary;
// - there is a real vertical gap between promo and the next section.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_application.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/repositories/i_discount_repository.dart';
import 'package:hishumi/domains/commerce/pricing/discount/data/discount_providers.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/checkout.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/entities/shipping.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/repositories/shipping_repository.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/repositories/payment_repository.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/providers/payment_providers.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/notifiers/address_notifier.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/state/address_state.dart';
import 'package:hishumi/shared/shared.dart';

const _unitPrice = 1250000;
const _discount = 125000;
const _discounted = _unitPrice - _discount;

class _ValidDiscountRepository implements IDiscountRepository {
  @override
  Future<Result<DiscountApplication>> validateDiscountCode({
    required String code,
    required String sourceType,
    required String sourceId,
    required int quantity,
  }) async {
    return Result.success(
      DiscountApplication(
        discount: Discount(
          id: 'discount-1',
          code: code,
          description: 'Diskon 10%',
          type: DiscountType.percentage,
          value: 10,
          appliesTo: DiscountAppliesTo.forSale,
          sellerId: 'seller-1',
          validUntil: DateTime.utc(2099, 1, 1),
          isActive: true,
          createdAt: DateTime.utc(2026, 1, 1),
          createdBy: 'seller-1',
        ),
        unitPrice: _unitPrice,
        quantity: quantity,
        subtotal: _unitPrice * quantity,
        discountAmount: _discount * quantity,
        discountedProductAmount: _discounted * quantity,
      ),
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _FixedShippingRepository implements ShippingRepository {
  @override
  Future<Result<DeliveryAvailability>> checkDeliveryAvailability(
    CheckDeliveryRequest request,
  ) async => Result.success(
    const DeliveryAvailability(options: [], productConfigured: true),
  );

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _NoopCheckoutRepository implements CheckoutRepository {
  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _NoopPaymentRepository implements PaymentRepository {
  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _FakeAuthController extends AuthController {
  @override
  AuthState build() => AuthState.authenticated(
    AuthUser(
      id: 'buyer-1',
      createdAt: DateTime.utc(2026, 8, 1),
      updatedAt: DateTime.utc(2026, 8, 1),
      email: 'buyer@example.com',
      username: 'buyer',
      isEmailVerified: true,
      roles: const [],
      provider: AuthProvider.email,
    ),
    emailVerified: true,
  );
}

class _EmptyAddressNotifier extends AddressNotifier {
  @override
  AddressState build() => const AddressState();

  @override
  Future<void> loadAddresses(String userId) async {}
}

ForSale _forSale() => ForSale(
  forSaleId: 'sale-1',
  productId: 'product-1',
  title: 'Ikan Koi Test',
  description: 'Deskripsi test',
  price: _unitPrice.toDouble(),
  stock: 1,
  inventoryModel: ForSaleInventoryModel.inventory,
  media: const [],
  sellerId: 'seller-1',
  status: ForSaleStatus.active,
  visibility: ForSaleVisibility.public,
  createdAt: DateTime.utc(2026, 8, 1),
  updatedAt: DateTime.utc(2026, 8, 1),
);

Future<void> _pumpCheckout(WidgetTester tester) async {
  tester.view.physicalSize = const Size(600, 2400);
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
        addressProvider.overrideWith(_EmptyAddressNotifier.new),
        forSaleDetailProvider.overrideWith(
          (ref, forSaleId) async => _forSale(),
        ),
        shippingRepositoryProvider.overrideWithValue(
          _FixedShippingRepository(),
        ),
        discountRepositoryProvider.overrideWithValue(
          _ValidDiscountRepository(),
        ),
        checkoutRepositoryProvider.overrideWithValue(_NoopCheckoutRepository()),
        paymentRepositoryProvider.overrideWithValue(_NoopPaymentRepository()),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: CheckoutScreen(productId: 'product-1', forSaleId: 'sale-1'),
      ),
    ),
  );

  for (var i = 0; i < 10; i++) {
    await tester.pump(const Duration(milliseconds: 150));
  }
}

String _money(num amount) => amount
    .toStringAsFixed(0)
    .replaceAllMapped(
      RegExp(r'(\d{1,3})(?=(\d{3})+(?!\d))'),
      (match) => '${match[1]}.',
    );

void main() {
  testWidgets('promo applies before an address and shows D/PD immediately', (
    tester,
  ) async {
    await _pumpCheckout(tester);

    // No address is selected (empty book) — the promo must still be usable.
    expect(find.text('Alamat Pengiriman'), findsOneWidget);

    await tester.enterText(
      find.byWidgetPredicate(
        (w) =>
            w is TextField && w.decoration?.hintText == 'Masukkan kode promo',
      ),
      'SAVE10',
    );
    await tester.tap(find.text('Terapkan'));
    await tester.pumpAndSettle();

    expect(find.text('Kode "SAVE10" berhasil diterapkan'), findsOneWidget);
    expect(find.text('Diskon -Rp ${_money(_discount)}'), findsOneWidget);
    expect(
      find.text('Harga setelah diskon Rp ${_money(_discounted)}'),
      findsOneWidget,
    );

    // The bottom summary carries the same backend numbers (the product card
    // also shows P, so the amount appears more than once).
    expect(find.text('Harga Produk'), findsOneWidget);
    expect(find.text('Rp ${_money(_unitPrice)}'), findsWidgets);
    expect(find.text('Diskon'), findsOneWidget);
    expect(find.text('Harga Setelah Diskon'), findsOneWidget);
    expect(find.text('Rp ${_money(_discounted)}'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
    'sections are ordered product → address → shipping → promo → notes → summary',
    (tester) async {
      await _pumpCheckout(tester);

      final product = find.byKey(const Key('checkout-product-section'));
      final promo = find.byKey(const Key('checkout-promo-section'));
      final address = find.byKey(const Key('checkout-address-section'));
      final shipping = find.byKey(const Key('checkout-shipping-section'));
      final notes = find.byKey(const Key('checkout-notes-section'));
      final summary = find.byKey(const Key('checkout-payment-summary-section'));

      expect(product, findsOneWidget);
      expect(promo, findsOneWidget);
      expect(address, findsOneWidget);
      expect(shipping, findsOneWidget);
      expect(notes, findsOneWidget);
      expect(summary, findsOneWidget);

      final productY = tester.getTopLeft(product).dy;
      final addressY = tester.getTopLeft(address).dy;
      final shippingY = tester.getTopLeft(shipping).dy;
      final promoY = tester.getTopLeft(promo).dy;
      final notesY = tester.getTopLeft(notes).dy;
      final summaryY = tester.getTopLeft(summary).dy;

      expect(productY, lessThan(addressY));
      expect(addressY, lessThan(shippingY));
      expect(shippingY, lessThan(promoY));
      expect(promoY, lessThan(notesY));
      expect(notesY, lessThan(summaryY));

      final promoBottom = tester.getBottomLeft(promo).dy;
      expect(
        notesY - promoBottom,
        greaterThanOrEqualTo(16),
        reason: 'promo must have a real vertical gap before the next section',
      );

      // One term only: no redundant "Kode Diskon" label.
      expect(find.text('Kode Promo'), findsOneWidget);
      expect(find.text('Kode Diskon'), findsNothing);
    },
  );
}
