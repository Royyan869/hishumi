// Checkout product card + section order — behavioral proof.
//
// OWNER TRUTH encoded here:
// - Section order is Produk → Alamat → Opsi Pengiriman → Kode Promo →
//   Metode Pembayaran → Catatan → Ringkasan Pembayaran.
// - Inventory listings show the unit price, quantity, and the PRE-DISCOUNT
//   product subtotal (P). Unique listings and Auction are one individual item
//   and show only the price fact — no quantity row and no SKU table.
// - For Sale: unit price follows the sale-surface transaction authority before
//   a preview and the backend preview subtotal (P) once it exists.
// - Auction: unit price is the buy-now price / winning bid.
// - An unavailable price is rendered as an explicit status, never as Rp 0.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_providers.dart';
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

const _unitPrice = 125000.0;
const _shipping = 10000.0;

String _money(num amount) => amount
    .toStringAsFixed(0)
    .replaceAllMapped(
      RegExp(r'(\d{1,3})(?=(\d{3})+(?!\d))'),
      (match) => '${match[1]}.',
    );

String _rupiah(num amount) => 'Rp ${_money(amount)}';

// ===========================================================================
// FAKES
// ===========================================================================

/// Backend preview fake. The subtotal is unitPrice × quantity (P), so the
/// product card and the payment summary must agree on the same P.
class _PreviewEngine {
  _PreviewEngine({this.unitPrice = _unitPrice, this.discountPerUnit = 0});

  final double unitPrice;
  final double discountPerUnit;
  final List<PreviewOrderParams> requests = [];

  Future<PreviewOrderResult> request(PreviewOrderParams params) async {
    requests.add(params);
    final subtotal = unitPrice * params.quantity;
    final discount = discountPerUnit * params.quantity;
    final discounted = subtotal - discount;
    return PreviewOrderResult(
      pricing: OrderPricing(
        subtotal: subtotal,
        discountAmount: discount,
        discountedProductAmount: discounted,
        shippingCost: _shipping,
        serviceFeeAmount: 0,
        totalPayableAmount: discounted + _shipping,
      ),
      pricingToken: 'token-${params.shippingSetupId}',
      shippingMode: 'standard',
      expiresAt: DateTime.now().add(const Duration(minutes: 10)),
    );
  }
}

class _FixedShippingRepository implements ShippingRepository {
  @override
  Future<Result<DeliveryAvailability>> checkDeliveryAvailability(
    CheckDeliveryRequest request,
  ) async => Result.success(
    const DeliveryAvailability(
      options: [
        DeliveryOption(
          shippingSetupId: 'ship-A',
          displayName: 'Kurir A',
          type: 'courier',
          rate: _shipping,
        ),
      ],
      productConfigured: true,
    ),
  );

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
      escrowAmount: 0,
      cashAmount: 0,
      currency: 'IDR',
      methods: const [
        PreOrderPaymentMethodOption(
          methodCode: 'bank_transfer',
          displayName: 'Transfer Bank',
          buyerPaymentFeeAmount: 4000,
          finalPayableAmount: 139000,
        ),
      ],
    ),
  );

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _NoopCheckoutRepository implements CheckoutRepository {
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

class _FakeAddressNotifier extends AddressNotifier {
  _FakeAddressNotifier(this._addresses);

  final List<AddressEntity> _addresses;

  @override
  AddressState build() => AddressState(
    addresses: AsyncValue.data(_addresses),
    primaryAddress: AsyncValue.data(
      _addresses.isEmpty ? null : _addresses.first,
    ),
  );

  @override
  Future<void> loadAddresses(String userId) async {}
}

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
  double price = _unitPrice,
  int stock = 3,
  ForSaleInventoryModel inventoryModel = ForSaleInventoryModel.inventory,
  String? variety,
  double? sizeCm,
}) => ForSale(
  forSaleId: 'sale-1',
  productId: 'product-1',
  title: 'Ikan Koi Test',
  description: 'Deskripsi test',
  price: price,
  stock: stock,
  inventoryModel: inventoryModel,
  media: const [],
  sellerId: 'seller-1',
  status: ForSaleStatus.active,
  visibility: ForSaleVisibility.public,
  createdAt: DateTime.utc(2026, 8, 1),
  updatedAt: DateTime.utc(2026, 8, 1),
  variety: variety,
  sizeCm: sizeCm,
);

Auction _auction({
  int currentBid = 250000,
  int? buyNowPrice = 300000,
  AuctionSettlementMethod? settlementMethod,
}) => Auction(
  id: 'auction-1',
  sellerId: 'seller-1',
  title: 'Lelang Koi Test',
  description: 'Deskripsi lelang test',
  koiDetails: const KoiDetails(
    variety: 'Kohaku',
    sizeInCm: 30,
    ageInMonths: 12,
    gender: 'male',
  ),
  openingBid: 100000,
  currentBid: currentBid,
  bidIncrement: 10000,
  buyNowPrice: buyNowPrice,
  startTime: DateTime.utc(2026, 8, 1),
  endTime: DateTime.utc(2026, 8, 2),
  status: AuctionStatus.active,
  settlementMethod: settlementMethod,
  productId: 'product-1',
  createdAt: DateTime.utc(2026, 8, 1),
);

// ===========================================================================
// HARNESS
// ===========================================================================

class _Harness {
  _Harness(this.preview);

  final _PreviewEngine preview;
}

Future<_Harness> _pumpCheckout(
  WidgetTester tester, {
  _PreviewEngine? preview,
  ForSale? forSale,
  Auction? auction,
  bool bidWin = false,
  String? negotiationId,
  bool hasAddress = true,
  Future<ForSale?> Function()? forSaleLoader,
}) async {
  final engine = preview ?? _PreviewEngine();
  tester.view.physicalSize = const Size(600, 3200);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(() {
    tester.view.resetPhysicalSize();
    tester.view.resetDevicePixelRatio();
  });

  final sale = forSale ?? _forSale();
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        loggerServiceProvider.overrideWithValue(LoggerService.instance),
        authControllerProvider.overrideWith(_FakeAuthController.new),
        addressProvider.overrideWith(
          () => _FakeAddressNotifier(
            hasAddress ? [_shippingAddress()] : const [],
          ),
        ),
        forSaleDetailProvider.overrideWith(
          (ref, forSaleId) => forSaleLoader != null
              ? forSaleLoader()
              : Future<ForSale?>.value(sale),
        ),
        if (auction != null)
          auctionDetailProvider.overrideWith((ref, auctionId) async => auction),
        shippingRepositoryProvider.overrideWithValue(
          _FixedShippingRepository(),
        ),
        orderPreviewProvider.overrideWith(
          (ref, params) => engine.request(params),
        ),
        checkoutRepositoryProvider.overrideWithValue(_NoopCheckoutRepository()),
        paymentRepositoryProvider.overrideWithValue(_FakePaymentRepository()),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: auction != null
            ? CheckoutScreen(
                productId: 'product-1',
                forSaleId: auction.id,
                auctionId: auction.id,
                bidWin: bidWin,
              )
            : CheckoutScreen(
                productId: 'product-1',
                forSaleId: sale.forSaleId,
                negotiationId: negotiationId,
              ),
      ),
    ),
  );

  await _settle(tester);
  return _Harness(engine);
}

Future<void> _settle(WidgetTester tester) async {
  for (var i = 0; i < 12; i++) {
    await tester.pump(const Duration(milliseconds: 150));
  }
}

Finder _inProductCard(String text) => find.descendant(
  of: find.byKey(const Key('checkout-product-section')),
  matching: find.text(text),
);

Finder _inProductCardContaining(String text) => find.descendant(
  of: find.byKey(const Key('checkout-product-section')),
  matching: find.textContaining(text),
);

void main() {
  group('section order', () {
    testWidgets(
      'produk → alamat → pengiriman → kode promo → metode pembayaran → catatan → ringkasan',
      (tester) async {
        await _pumpCheckout(tester);

        final product = find.byKey(const Key('checkout-product-section'));
        final address = find.byKey(const Key('checkout-address-section'));
        final shipping = find.byKey(const Key('checkout-shipping-section'));
        final promo = find.byKey(const Key('checkout-promo-section'));
        final payment = find.text('Metode Pembayaran');
        final notes = find.byKey(const Key('checkout-notes-section'));
        final summary = find.byKey(
          const Key('checkout-payment-summary-section'),
        );

        for (final section in [
          product,
          address,
          shipping,
          promo,
          payment,
          notes,
          summary,
        ]) {
          expect(section, findsOneWidget);
        }

        final productY = tester.getTopLeft(product).dy;
        final addressY = tester.getTopLeft(address).dy;
        final shippingY = tester.getTopLeft(shipping).dy;
        final promoY = tester.getTopLeft(promo).dy;
        final paymentY = tester.getTopLeft(payment).dy;
        final notesY = tester.getTopLeft(notes).dy;
        final summaryY = tester.getTopLeft(summary).dy;

        expect(productY, lessThan(addressY));
        expect(addressY, lessThan(shippingY));
        expect(shippingY, lessThan(promoY));
        expect(promoY, lessThan(paymentY));
        expect(paymentY, lessThan(notesY));
        expect(notesY, lessThan(summaryY));

        expect(tester.takeException(), isNull);
      },
    );
  });

  group('For Sale product card', () {
    testWidgets(
      'unique: no quantity selector, no quantity row, no SKU table, no x1',
      (tester) async {
        await _pumpCheckout(
          tester,
          forSale: _forSale(
            inventoryModel: ForSaleInventoryModel.unique,
            stock: 1,
          ),
        );

        expect(find.text('Tambah jumlah'), findsNothing);
        expect(find.text('Kurangi jumlah'), findsNothing);
        expect(_inProductCard('Jumlah'), findsNothing);
        expect(_inProductCard('Harga satuan'), findsNothing);
        expect(_inProductCard('Subtotal produk'), findsNothing);
        expect(_inProductCard('x1'), findsNothing);
        expect(_inProductCard('1'), findsNothing);

        // Identity + price authority remain visible.
        expect(_inProductCard('Ikan Koi Test'), findsOneWidget);
        expect(_inProductCard('Harga'), findsOneWidget);
        expect(_inProductCard(_rupiah(_unitPrice)), findsOneWidget);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets('shows unit price, quantity, and pre-discount subtotal', (
      tester,
    ) async {
      await _pumpCheckout(tester);

      expect(_inProductCard('Harga satuan'), findsOneWidget);
      expect(_inProductCard('Jumlah'), findsOneWidget);
      expect(_inProductCard('Subtotal produk'), findsOneWidget);

      expect(_inProductCard(_rupiah(_unitPrice)), findsNWidgets(2));
      expect(_inProductCard('1'), findsOneWidget);

      // The card never claims the order total.
      expect(_inProductCard('Total Pembayaran'), findsNothing);
      expect(
        _inProductCardContaining(_rupiah(_unitPrice + _shipping)),
        findsNothing,
      );

      expect(tester.takeException(), isNull);
    });

    testWidgets('changing quantity updates the product subtotal', (
      tester,
    ) async {
      final harness = await _pumpCheckout(tester);

      await tester.tap(find.byTooltip('Tambah jumlah'));
      await tester.pump(const Duration(milliseconds: 700));
      await _settle(tester);

      expect(_inProductCard('2'), findsOneWidget);
      expect(_inProductCard(_rupiah(_unitPrice)), findsOneWidget);
      expect(_inProductCard(_rupiah(_unitPrice * 2)), findsOneWidget);
      expect(harness.preview.requests.last.quantity, 2);
      expect(tester.takeException(), isNull);
    });

    testWidgets('subtotal stays PRE-discount (P), never the discounted PD', (
      tester,
    ) async {
      await _pumpCheckout(
        tester,
        preview: _PreviewEngine(discountPerUnit: 25000),
      );

      // P = 125.000 (unit + subtotal), D = 25.000, PD = 100.000.
      expect(_inProductCard(_rupiah(_unitPrice)), findsNWidgets(2));
      expect(_inProductCard(_rupiah(100000)), findsNothing);

      // The summary owns the discount presentation.
      expect(find.text('Harga Setelah Diskon'), findsOneWidget);
      expect(find.text(_rupiah(100000)), findsOneWidget);
      expect(find.text('-${_rupiah(25000)}'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });

  group('Product identity', () {
    testWidgets('master variety and size render as Variety · Size', (
      tester,
    ) async {
      await _pumpCheckout(
        tester,
        forSale: _forSale(variety: 'Kohaku', sizeCm: 42),
      );

      expect(_inProductCard('Kohaku · 42 cm'), findsOneWidget);
      expect(_inProductCard('Koi'), findsNothing);
    });

    testWidgets('custom variety and size render without a master lookup', (
      tester,
    ) async {
      await _pumpCheckout(
        tester,
        forSale: _forSale(variety: 'Long Body', sizeCm: 35),
      );

      expect(_inProductCard('Long Body · 35 cm'), findsOneWidget);
    });

    testWidgets('empty/null variety never becomes Koi or Unknown', (
      tester,
    ) async {
      await _pumpCheckout(tester, forSale: _forSale(variety: '', sizeCm: 30));

      expect(_inProductCard('30 cm'), findsOneWidget);
      expect(_inProductCard('Koi'), findsNothing);
      expect(_inProductCard('Unknown'), findsNothing);
    });

    testWidgets('null size never fabricates 0 cm', (tester) async {
      await _pumpCheckout(tester, forSale: _forSale(variety: 'Kohaku'));

      expect(_inProductCard('Kohaku'), findsOneWidget);
      expect(_inProductCard('0 cm'), findsNothing);
      expect(_inProductCardContaining('cm'), findsNothing);
    });
  });

  group('Auction product card', () {
    testWidgets(
      'buy-now uses the buy-now price without quantity UI or SKU table',
      (tester) async {
        await _pumpCheckout(
          tester,
          auction: _auction(currentBid: 250000, buyNowPrice: 300000),
          preview: _PreviewEngine(unitPrice: 300000),
        );

        expect(find.text('Tambah jumlah'), findsNothing);
        expect(find.text('Kurangi jumlah'), findsNothing);
        expect(_inProductCard('Kohaku · 30 cm'), findsOneWidget);
        expect(_inProductCard('Harga'), findsOneWidget);
        expect(_inProductCard('Harga satuan'), findsNothing);
        expect(_inProductCard('Jumlah'), findsNothing);
        expect(_inProductCard('Subtotal produk'), findsNothing);
        expect(_inProductCard('x1'), findsNothing);
        expect(_inProductCard('1'), findsNothing);
        expect(_inProductCard(_rupiah(300000)), findsOneWidget);
        expect(_inProductCard(_rupiah(250000)), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'bid-win uses the winning bid without quantity UI or SKU table',
      (tester) async {
        await _pumpCheckout(
          tester,
          auction: _auction(
            currentBid: 275000,
            buyNowPrice: 300000,
            settlementMethod: AuctionSettlementMethod.bidWin,
          ),
          bidWin: true,
          preview: _PreviewEngine(unitPrice: 275000),
        );

        expect(find.text('Tambah jumlah'), findsNothing);
        expect(find.text('Kurangi jumlah'), findsNothing);
        expect(_inProductCard('Harga'), findsOneWidget);
        expect(_inProductCard('Jumlah'), findsNothing);
        expect(_inProductCard('1'), findsNothing);
        expect(_inProductCard(_rupiah(275000)), findsOneWidget);
        expect(_inProductCard(_rupiah(300000)), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );
  });

  group('unavailable price state', () {
    testWidgets(
      'negotiation before a preview shows "Belum ditentukan", never Rp 0',
      (tester) async {
        await _pumpCheckout(tester, negotiationId: 'nego-1', hasAddress: false);

        expect(_inProductCardContaining('Harga satuan'), findsOneWidget);
        expect(_inProductCard('Belum ditentukan'), findsNWidgets(2));
        expect(_inProductCard('Jumlah'), findsOneWidget);
        expect(_inProductCard('1'), findsOneWidget);
        expect(_inProductCardContaining('Rp 0'), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets('while product data loads no amount is fabricated', (
      tester,
    ) async {
      final completer = Completer<ForSale?>();
      await _pumpCheckout(
        tester,
        hasAddress: false,
        forSaleLoader: () => completer.future,
      );

      // Loading renders the progress state, not a zero price.
      expect(find.byKey(const Key('checkout-product-section')), findsNothing);
      expect(find.text('Harga satuan'), findsNothing);
      expect(find.textContaining('Rp 0'), findsNothing);

      completer.complete(_forSale());
      await _settle(tester);

      expect(_inProductCard('Harga satuan'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });
}
