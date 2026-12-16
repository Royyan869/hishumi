// Checkout price visibility + shipping empty/error honesty.
//
// OWNER TRUTH encoded here:
// - The PRODUCT PRICE stays visible even when no shippable option exists; it is
//   sourced from the sale surface (ForSale.price) before a backend preview and
//   from the preview subtotal once it exists (never contradicting it).
// - Ongkir is an explicit "Menunggu konfirmasi" status before a preview; it is
//   never "Rp 0".
// - The Total label always stays visible; while a required component is not
//   available it shows "Belum tersedia" (never a fabricated amount).
// - A legitimate EMPTY delivery result (seller configured nothing / outside
//   coverage) is distinct from a FAILED delivery request (error + retry).
// - The single "select shipping" prerequisite is not repeated: the bottom bar
//   no longer repeats it, and it is suppressed entirely when the shipping
//   section owns the state (empty or failed).
// - Recipient name + phone live INSIDE the address group, above the card.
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
// FAKES
// ===========================================================================

/// Delivery boundary that can either return a fixed option list OR fail — the
/// two states the screen must keep apart.
class _FixedShippingRepository implements ShippingRepository {
  _FixedShippingRepository.success(this.options) : error = null;
  _FixedShippingRepository.failure(this.error) : options = const [];

  final List<DeliveryOption> options;
  final String? error;

  @override
  Future<Result<DeliveryAvailability>> checkDeliveryAvailability(
    CheckDeliveryRequest request,
  ) async {
    final failure = error;
    if (failure != null) return Result.error(failure);
    return Result.success(
      DeliveryAvailability(options: options, productConfigured: true),
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

/// Canonical preview boundary: one fixed snapshot for any shipping option.
class _PreviewBoundary {
  int calls = 0;

  Future<PreviewOrderResult> request(PreviewOrderParams params) async {
    calls++;
    return PreviewOrderResult(
      pricing: const OrderPricing(
        subtotal: 111000,
        shippingCost: 2222,
        serviceFeeAmount: 0,
        totalPayableAmount: 113222,
      ),
      pricingToken: 'token-A',
      shippingMode: 'standard',
      expiresAt: DateTime.now().add(const Duration(minutes: 10)),
    );
  }
}

class _FakePreOrderPaymentRepository implements PaymentRepository {
  @override
  Future<Result<PreOrderPaymentPricing>> getPreOrderPaymentPricing(
    String pricingToken,
  ) async => Result.success(
    PreOrderPaymentPricing(
      pricingToken: pricingToken,
      expiresAt: DateTime.now().add(const Duration(minutes: 10)),
      escrowAmount: 113222,
      cashAmount: 113222,
      currency: 'IDR',
      methods: const [
        PreOrderPaymentMethodOption(
          methodCode: 'bank_transfer',
          displayName: 'Transfer Bank',
          buyerPaymentFeeAmount: 0,
          finalPayableAmount: 113222,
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
  _FakeAuthController(this._user);

  final AuthUser _user;

  @override
  AuthState build() => AuthState.authenticated(_user, emailVerified: true);
}

class _FakeAddressNotifier extends AddressNotifier {
  _FakeAddressNotifier([List<AddressEntity>? addresses])
    : _addresses = addresses ?? [_shippingAddress()];

  final List<AddressEntity> _addresses;

  @override
  AddressState build() => AddressState(
    addresses: AsyncValue.data(_addresses),
    primaryAddress: AsyncValue.data(_addresses.first),
  );

  @override
  Future<void> loadAddresses(String userId) async {}
}

AuthUser _buyer({String? phoneNumber}) => AuthUser(
  id: 'buyer-1',
  createdAt: DateTime.utc(2026, 8, 1),
  updatedAt: DateTime.utc(2026, 8, 1),
  email: 'buyer@example.com',
  username: 'buyer',
  phoneNumber: phoneNumber,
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

AddressEntity _secondAddress() => AddressEntity(
  id: 'address-2',
  userId: 'buyer-1',
  nickname: 'Kantor',
  province: const Province(id: '32', name: 'Jawa Barat'),
  city: const City(id: '3204', name: 'Bandung', provinceId: '32'),
  district: const District(id: '3204010', name: 'Coblong', cityId: '3204'),
  village: const Village(id: '3204010001', name: 'Dago', districtId: '3204010'),
  streetAddress: 'Jl. Kedua No. 2',
  postalCode: '40135',
  isPrimary: false,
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

DeliveryOption _option(String id, String label, double rate) => DeliveryOption(
  shippingSetupId: id,
  displayName: label,
  type: 'courier',
  rate: rate,
);

// ===========================================================================
// HARNESS
// ===========================================================================

String _money(double amount) => amount
    .toStringAsFixed(0)
    .replaceAllMapped(
      RegExp(r'(\d{1,3})(?=(\d{3})+(?!\d))'),
      (match) => '${match[1]}.',
    );

Future<void> _pumpCheckout(
  WidgetTester tester, {
  required ShippingRepository shipping,
  AuthUser? buyer,
  List<AddressEntity>? addresses,
  bool fillContact = true,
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
        authControllerProvider.overrideWith(
          () => _FakeAuthController(buyer ?? _buyer()),
        ),
        addressProvider.overrideWith(() => _FakeAddressNotifier(addresses)),
        forSaleDetailProvider.overrideWith(
          (ref, forSaleId) async => _forSale(),
        ),
        shippingRepositoryProvider.overrideWithValue(shipping),
        orderPreviewProvider.overrideWith(
          (ref, params) => _PreviewBoundary().request(params),
        ),
        checkoutRepositoryProvider.overrideWithValue(_NoopCheckoutRepository()),
        paymentRepositoryProvider.overrideWithValue(
          _FakePreOrderPaymentRepository(),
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
  if (fillContact) await _fillRecipientContact(tester);
}

Future<void> _fillRecipientContact(
  WidgetTester tester, {
  String name = 'Budi Penerima',
  String phone = '081234567890',
}) async {
  await tester.enterText(
    find.byWidgetPredicate(
      (w) =>
          w is TextField &&
          w.decoration?.hintText == 'Nama orang yang menerima paket',
    ),
    name,
  );
  await tester.enterText(
    find.byWidgetPredicate(
      (w) => w is TextField && w.decoration?.hintText == '08xxxxxxxxxx',
    ),
    phone,
  );
  await tester.pump();
}

Future<void> _settle(WidgetTester tester) async {
  for (var i = 0; i < 10; i++) {
    await tester.pump(const Duration(milliseconds: 150));
  }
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
  group('Product price stays visible without any shippable option', () {
    testWidgets('empty options: price shown, ongkir/total not fabricated', (
      tester,
    ) async {
      await _pumpCheckout(
        tester,
        shipping: _FixedShippingRepository.success(const []),
      );

      // Product price from the sale surface (never hidden behind a preview).
      expect(find.text('Harga Produk'), findsOneWidget);
      expect(find.textContaining(_money(1250000)), findsWidgets);

      // ongkir is an explicit pending status, never Rp 0; the total label is
      // present but its amount stays unavailable.
      expect(find.text('Ongkir + Packing'), findsOneWidget);
      expect(find.text('Menunggu konfirmasi'), findsOneWidget);
      expect(find.text('Biaya layanan'), findsOneWidget);
      expect(find.text('—'), findsOneWidget);
      expect(find.text('Total Pembayaran'), findsNWidgets(2));
      expect(find.text('Belum tersedia'), findsNWidgets(2));
      expect(find.textContaining('Rp 0'), findsNothing);

      // The legitimate empty state + its exit.
      expect(
        find.text('Alamat ini di luar area pengiriman penjual'),
        findsOneWidget,
      );
      expect(find.text('Hubungi Penjual'), findsOneWidget);

      // The impossible "select shipping" instruction is gone.
      expect(
        find.text('Pilih opsi pengiriman untuk memuat harga dari server.'),
        findsNothing,
      );

      expect(_submitButton(tester)!.onPressed, isNull);
      expect(tester.takeException(), isNull);
    });
  });

  group('Delivery check failure is not the empty business state', () {
    testWidgets('failure: error + retry affordance, not "no options"', (
      tester,
    ) async {
      await _pumpCheckout(
        tester,
        shipping: _FixedShippingRepository.failure('network down'),
      );

      expect(find.text('Gagal memuat opsi pengiriman'), findsOneWidget);
      expect(find.text('Coba Lagi'), findsOneWidget);
      expect(
        find.text('Alamat ini di luar area pengiriman penjual'),
        findsNothing,
      );
      expect(find.text('Hubungi Penjual'), findsNothing);

      // Product price still visible; the impossible instruction stays gone.
      expect(find.text('Harga Produk'), findsOneWidget);
      expect(find.textContaining(_money(1250000)), findsWidgets);
      expect(
        find.text('Pilih opsi pengiriman untuk memuat harga dari server.'),
        findsNothing,
      );
      expect(tester.takeException(), isNull);
    });
  });

  group('Prerequisite is stated once, and matches the real state', () {
    testWidgets(
      'options present, none selected: message appears exactly once',
      (tester) async {
        await _pumpCheckout(
          tester,
          shipping: _FixedShippingRepository.success([
            _option('ship-A', 'Kurir A', 2222),
            _option('ship-B', 'Kurir B', 3333),
          ]),
        );

        expect(
          find.text('Pilih opsi pengiriman untuk memuat harga dari server.'),
          findsOneWidget,
        );
        expect(find.text('Harga Produk'), findsOneWidget);
        expect(find.textContaining(_money(1250000)), findsWidgets);
        expect(find.text('Total Pembayaran'), findsNWidgets(2));
        expect(find.text('Belum tersedia'), findsNWidgets(2));
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets(
      'one option auto-selects: product price equals preview subtotal',
      (tester) async {
        await _pumpCheckout(
          tester,
          shipping: _FixedShippingRepository.success([
            _option('ship-A', 'Kurir A', 2222),
          ]),
        );

        // Preview subtotal (backend authority) is what is shown, and it is
        // consistent with the preview ongkir.
        expect(find.text('Harga Produk'), findsOneWidget);
        expect(find.textContaining(_money(111000)), findsWidgets);
        expect(find.textContaining(_money(2222)), findsWidgets);
        // The sale-surface list price is no longer shown once the preview exists.
        expect(find.textContaining(_money(1250000)), findsNothing);
        expect(tester.takeException(), isNull);
      },
    );
  });

  group('Recipient fields are grouped with the shipping address', () {
    testWidgets('name + phone sit inside the address group, above the card', (
      tester,
    ) async {
      await _pumpCheckout(
        tester,
        shipping: _FixedShippingRepository.success(const []),
      );

      expect(find.text('Alamat Pengiriman'), findsOneWidget);
      expect(find.textContaining('Nama Penerima'), findsWidgets);
      expect(find.textContaining('Nomor HP Penerima'), findsWidgets);
      expect(find.byType(ShippingAddressCard), findsOneWidget);

      final nameY = tester
          .getTopLeft(find.textContaining('Nama Penerima').first)
          .dy;
      final cardY = tester.getTopLeft(find.byType(ShippingAddressCard)).dy;
      expect(
        nameY,
        lessThan(cardY),
        reason: 'recipient fields must render above the address card',
      );
      expect(tester.takeException(), isNull);
    });
  });

  group('Recipient contact — initialization and validation', () {
    testWidgets(
      'name always starts empty (never the username); phone starts empty '
      'when the profile has no number',
      (tester) async {
        await _pumpCheckout(
          tester,
          shipping: _FixedShippingRepository.success(const []),
          buyer: _buyer(),
          fillContact: false,
        );

        expect(
          _contactController(tester, 'Nama orang yang menerima paket')!.text,
          isEmpty,
          reason: 'the recipient name must never be seeded from username',
        );
        expect(
          _contactController(tester, '08xxxxxxxxxx')!.text,
          isEmpty,
          reason: 'no profile phone ⇒ the buyer must fill the field',
        );
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets('phone starts from the profile number when available', (
      tester,
    ) async {
      await _pumpCheckout(
        tester,
        shipping: _FixedShippingRepository.success(const []),
        buyer: _buyer(phoneNumber: '081234567890'),
        fillContact: false,
      );

      expect(_contactController(tester, '08xxxxxxxxxx')!.text, '081234567890');
      expect(
        _contactController(tester, 'Nama orang yang menerima paket')!.text,
        isEmpty,
      );
      expect(tester.takeException(), isNull);
    });

    testWidgets(
      'validators actually run inside a Form and use Indonesian copy',
      (tester) async {
        await _pumpCheckout(
          tester,
          shipping: _FixedShippingRepository.success(const []),
          buyer: _buyer(),
          fillContact: false,
        );

        final formFinder = find.byType(Form);
        expect(
          formFinder,
          findsOneWidget,
          reason: 'the contact fields must live inside an executable Form',
        );

        final formState = tester.state<FormState>(formFinder);
        expect(
          formState.validate(),
          isFalse,
          reason: 'empty required contact must not validate',
        );
        await tester.pump();

        expect(find.text('Nama penerima wajib diisi'), findsOneWidget);
        expect(find.text('Nomor HP penerima wajib diisi'), findsOneWidget);

        // Invalid format (letters) is rejected with the format-specific copy.
        await tester.enterText(
          find.byWidgetPredicate(
            (w) => w is TextField && w.decoration?.hintText == '08xxxxxxxxxx',
          ),
          '08abc',
        );
        await tester.pump();
        expect(formState.validate(), isFalse);
        await tester.pump();
        expect(
          find.text('Format nomor HP penerima tidak valid'),
          findsOneWidget,
        );
        expect(tester.takeException(), isNull);
      },
    );

    testWidgets('a fresh checkout never inherits a previous order name', (
      tester,
    ) async {
      // First checkout: fill a name, then tear the surface down.
      await _pumpCheckout(
        tester,
        shipping: _FixedShippingRepository.success(const []),
        fillContact: false,
      );
      await tester.enterText(
        find.byWidgetPredicate(
          (w) =>
              w is TextField &&
              w.decoration?.hintText == 'Nama orang yang menerima paket',
        ),
        'Penerima Pertama',
      );
      await tester.pump();
      expect(
        _contactController(tester, 'Nama orang yang menerima paket')!.text,
        'Penerima Pertama',
      );

      // A brand-new checkout surface starts empty again. Tear the old widget
      // tree down first so Flutter cannot reuse the same State instance.
      await tester.pumpWidget(const SizedBox.shrink());
      await tester.pump();
      await _pumpCheckout(
        tester,
        shipping: _FixedShippingRepository.success(const []),
        fillContact: false,
      );
      expect(
        _contactController(tester, 'Nama orang yang menerima paket')!.text,
        isEmpty,
        reason: 'the name only applies to the order being created',
      );
      expect(tester.takeException(), isNull);
    });
    testWidgets('changing the address never rewrites the recipient contact', (
      tester,
    ) async {
      await _pumpCheckout(
        tester,
        shipping: _FixedShippingRepository.success(const []),
        addresses: [_shippingAddress(), _secondAddress()],
        fillContact: false,
      );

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

      await tester.tap(find.text('Ubah alamat'));
      for (var i = 0; i < 6; i++) {
        await tester.pump(const Duration(milliseconds: 150));
      }
      await tester.tap(find.textContaining('Jl. Kedua').last);
      for (var i = 0; i < 6; i++) {
        await tester.pump(const Duration(milliseconds: 150));
      }

      expect(
        _contactController(tester, 'Nama orang yang menerima paket')!.text,
        'Budi Penerima',
        reason: 'the address selection must not reset the recipient name',
      );
      expect(
        _contactController(tester, '08xxxxxxxxxx')!.text,
        '081234567890',
        reason: 'the address selection must not reset the recipient phone',
      );
      expect(tester.takeException(), isNull);
    });
  });
}

TextEditingController? _contactController(WidgetTester tester, String hint) {
  for (final field in tester.widgetList<TextField>(find.byType(TextField))) {
    if (field.decoration?.hintText == hint) return field.controller;
  }
  return null;
}
