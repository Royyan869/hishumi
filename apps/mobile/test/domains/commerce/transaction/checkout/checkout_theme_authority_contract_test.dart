// R5 — Checkout theme-authority contract (BEHAVIOR, not source text).
//
// PROOF: the SAME checkout screen renders its surfaces from the canonical
// `Theme.of(context).colorScheme`. The test pumps it twice — once under the
// app's light theme, once under the app's dark theme — and asserts the rendered
// colours follow the scheme in both. A widget that had a local colour authority
// (a hardcoded `AppColors.neutral*` constant, or a checkout-local
// `brightness == dark` branch) cannot satisfy both halves of this test.
import 'dart:async';
import 'dart:io';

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
import 'package:hishumi/shared/models/wilayah_models.dart';

import '../../../../support/theme_authority_gate.dart';

class _NoopCheckoutRepository implements CheckoutRepository {
  @override
  Future<CheckoutResponse> createOrder(
    CheckoutRequest request, {
    String? idempotencyKey,
  }) async => throw UnimplementedError();

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _FakeShippingRepository implements ShippingRepository {
  @override
  Future<Result<DeliveryAvailability>> checkDeliveryAvailability(
    CheckDeliveryRequest request,
  ) async => Result.success(
    DeliveryAvailability(
      options: [
        DeliveryOption(
          shippingSetupId: 'ship-A',
          displayName: 'Kurir A',
          type: 'courier',
          rate: 2222,
        ),
      ],
      productConfigured: true,
    ),
  );

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

/// Canonical pre-order payment pricing fake: one method, backend-computed fee.
class _FakePaymentRepository implements PaymentRepository {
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
          buyerPaymentFeeAmount: 4000,
          finalPayableAmount: 117222,
        ),
      ],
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

/// The canonical preview money the fake backend returns for the single
/// auto-selected shipping option.
PreviewOrderResult _previewResult() => PreviewOrderResult(
  pricing: const OrderPricing(
    subtotal: 111000,
    shippingCost: 2222,
    serviceFeeAmount: 0,
    totalPayableAmount: 113222,
  ),
  pricingToken: 'token-ship-A',
  shippingMode: 'standard',
  expiresAt: DateTime.now().add(const Duration(minutes: 10)),
);

/// Pumps the checkout screen WITHOUT settling: the order preview stays
/// pending behind [previewGate] so the caller fully controls async timing.
///
/// Rationale: the token-validity loading fill (the only
/// `surfaceContainerHighest` container reachable in this state) exists only
/// while every prerequisite is ready and the preview is still pending. That
/// window is timing-sensitive across first/second pumps in one test, so the
/// caller gates the preview, pumps until the fill is on screen, asserts,
/// completes the gate, and only then settles. No vacuous scheme assertions.
Future<void> _pumpCheckout(
  WidgetTester tester,
  ThemeData theme, {
  required Future<PreviewOrderResult> Function() previewFuture,
}) async {
  tester.view.physicalSize = const Size(600, 1800);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(() {
    tester.view.resetPhysicalSize();
    tester.view.resetDevicePixelRatio();
  });

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(_FakeAuthController.new),
        addressProvider.overrideWith(_FakeAddressNotifier.new),
        forSaleDetailProvider.overrideWith(
          (ref, forSaleId) async => _forSale(),
        ),
        shippingRepositoryProvider.overrideWithValue(_FakeShippingRepository()),
        orderPreviewProvider.overrideWith((ref, params) => previewFuture()),
        checkoutRepositoryProvider.overrideWithValue(_NoopCheckoutRepository()),
        paymentRepositoryProvider.overrideWithValue(_FakePaymentRepository()),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        theme: theme,
        home: const CheckoutScreen(productId: 'product-1', forSaleId: 'sale-1'),
      ),
    ),
  );
  await _fillRecipientContact(tester);
}

/// Fills the REQUIRED recipient contact so the theme test can exercise the
/// enabled primary action once pricing and the payment method resolve.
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

/// Pumps until the gated loading fill is on screen (the gate keeps the
/// preview pending, so once shown it cannot disappear), then settles.
Future<void> _settleCheckout(
  WidgetTester tester,
  Completer<PreviewOrderResult> previewGate,
) async {
  previewGate.complete(_previewResult());
  for (var i = 0; i < 8; i++) {
    await tester.pump(const Duration(milliseconds: 150));
  }
}

/// Chooses the offered method. Checkout never preselects one, so the primary
/// action only carries the enabled scheme colours after an explicit choice.
Future<void> _selectPaymentMethod(WidgetTester tester) async {
  final trigger = find.text('Pilih metode pembayaran');
  expect(trigger, findsOneWidget);
  await tester.ensureVisible(trigger);
  await tester.tap(trigger);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 350));
  await tester.tap(find.text('Transfer Bank').last);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 350));
  for (var i = 0; i < 8; i++) {
    await tester.pump(const Duration(milliseconds: 150));
  }
}

/// Every colour any checkout container decoration actually renders with.
Set<Color> _decorationColors(WidgetTester tester) => tester
    .widgetList<Container>(find.byType(Container))
    .map((c) => c.decoration)
    .whereType<BoxDecoration>()
    .map((d) => d.color)
    .whereType<Color>()
    .toSet();

/// Every border colour any checkout container decoration renders with.
Set<Color> _borderColors(WidgetTester tester) => tester
    .widgetList<Container>(find.byType(Container))
    .map((c) => c.decoration)
    .whereType<BoxDecoration>()
    .map((d) => d.border)
    .whereType<Border>()
    .map((b) => b.top.color)
    .toSet();

ElevatedButton _submitButton(WidgetTester tester) => tester
    .widgetList<ElevatedButton>(find.byType(ElevatedButton))
    .firstWhere(
      (b) => b.child is Text && (b.child! as Text).data!.startsWith('Buat'),
    );

/// Effective button style: AppTheme.elevatedButtonTheme first, local
/// ButtonStyle on top.
///
/// The colour authority lives in the THEME ("call sites may only express
/// variants, never re-state these defaults" — app_theme.dart). The checkout
/// submit button therefore sets only disabledBackgroundColor locally; its
/// enabled primary/onPrimary come from elevatedButtonTheme. Reading the
/// widget's local style alone asserts the mechanism, not the rendered
/// outcome, and contradicts that doctrine.
ButtonStyle _effectiveButtonStyle(WidgetTester tester, ElevatedButton button) {
  final themeStyle =
      Theme.of(
        tester.element(find.byWidget(button)),
      ).elevatedButtonTheme.style ??
      const ButtonStyle();
  return themeStyle.merge(button.style);
}

void main() {
  // NOTE: dark and light live in SEPARATE testWidgets. A second pumpWidget
  // in one test does not reliably re-theme the tree (proven by probe: the
  // second theme's brightness/containers lag or never land), and transient
  // loading states resolve differently on warm versus cold engines. One
  // theme per test keeps every assertion deterministic.
  testWidgets(
    'checkout surfaces and primary action follow the canonical color scheme (dark)',
    (tester) async {
      final dark = AppTheme.darkTheme.colorScheme;
      final darkGate = Completer<PreviewOrderResult>();
      await _pumpCheckout(
        tester,
        AppTheme.darkTheme,
        previewFuture: () => darkGate.future,
      );
      // Prerequisites resolve while the preview stays gated, so the loading
      // fill is guaranteed present (never transient-raced). No container
      // with this tone exists on the settled screen.
      for (
        var i = 0;
        i < 10 &&
            !_decorationColors(tester).contains(dark.surfaceContainerHighest);
        i++
      ) {
        await tester.pump(const Duration(milliseconds: 150));
      }
      expect(
        _decorationColors(tester),
        contains(dark.surfaceContainerHighest),
        reason: 'loading fill renders the scheme container tone (dark)',
      );
      await _settleCheckout(tester, darkGate);

      expect(
        Theme.of(tester.element(find.byType(Scaffold))).brightness,
        Brightness.dark,
      );

      final darkScaffold = tester.widget<Scaffold>(find.byType(Scaffold));
      expect(
        darkScaffold.backgroundColor,
        dark.surfaceContainerLowest,
        reason: 'the screen background is the scheme tone, not a local branch',
      );
      expect(
        _decorationColors(tester),
        contains(dark.surface),
        reason: 'checkout cards render the scheme surface tone',
      );
      expect(
        _borderColors(tester),
        contains(dark.outlineVariant),
        reason: 'checkout card borders render the scheme outline tone',
      );
      await _selectPaymentMethod(tester);

      // Enabled primary action: canonical primary + onPrimary.
      final darkSubmit = _submitButton(tester);
      expect(darkSubmit.onPressed, isNotNull);
      final darkEffective = _effectiveButtonStyle(tester, darkSubmit);
      expect(darkEffective.backgroundColor?.resolve({}), dark.primary);
      expect(darkEffective.foregroundColor?.resolve({}), dark.onPrimary);

      // The rendered surface must NOT be the light-mode palette constant.
      expect(
        _decorationColors(tester),
        isNot(contains(AppColors.neutralWhite)),
        reason: 'a hardcoded light-mode surface cannot survive dark mode',
      );
    },
  );

  testWidgets(
    'checkout surfaces and primary action follow the canonical color scheme (light)',
    (tester) async {
      final light = AppTheme.lightTheme.colorScheme;
      final lightGate = Completer<PreviewOrderResult>();
      await _pumpCheckout(
        tester,
        AppTheme.lightTheme,
        previewFuture: () => lightGate.future,
      );
      for (
        var i = 0;
        i < 10 &&
            !_decorationColors(tester).contains(light.surfaceContainerHighest);
        i++
      ) {
        await tester.pump(const Duration(milliseconds: 150));
      }
      expect(
        _decorationColors(tester),
        contains(light.surfaceContainerHighest),
        reason: 'loading fill renders the scheme container tone (light)',
      );
      await _settleCheckout(tester, lightGate);

      expect(
        Theme.of(tester.element(find.byType(Scaffold))).brightness,
        Brightness.light,
      );
      expect(
        tester.widget<Scaffold>(find.byType(Scaffold)).backgroundColor,
        light.surfaceContainerLowest,
      );
      expect(_decorationColors(tester), contains(light.surface));
      expect(_borderColors(tester), contains(light.outlineVariant));

      await _selectPaymentMethod(tester);

      final lightSubmit = _submitButton(tester);
      expect(
        _effectiveButtonStyle(tester, lightSubmit).backgroundColor?.resolve({}),
        light.primary,
      );
    },
  );

  testWidgets(
    'clearing the required recipient contact disables the primary action',
    (tester) async {
      final light = AppTheme.lightTheme.colorScheme;
      final gate = Completer<PreviewOrderResult>();
      await _pumpCheckout(
        tester,
        AppTheme.lightTheme,
        previewFuture: () => gate.future,
      );
      await _settleCheckout(tester, gate);
      await _selectPaymentMethod(tester);

      expect(
        _submitButton(tester).onPressed,
        isNotNull,
        reason:
            'with pricing, shipping, payment and contact complete the CTA is enabled',
      );

      await tester.enterText(
        find.byWidgetPredicate(
          (w) =>
              w is TextField &&
              w.decoration?.hintText == 'Nama orang yang menerima paket',
        ),
        '',
      );
      await tester.pump();
      expect(
        _submitButton(tester).onPressed,
        isNull,
        reason: 'an empty required name must disable the CTA',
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
        '08abc',
      );
      await tester.pump();
      expect(
        _submitButton(tester).onPressed,
        isNull,
        reason: 'an invalid phone format must disable the CTA',
      );

      expect(light.primary, isNotNull);
      expect(tester.takeException(), isNull);
    },
  );

  group('checkout colour-authority negative guard', () {
    // Checkout-owned presentation only. The payment-result screens live in this
    // folder but belong to the Payment Result domain, which this scope must not
    // touch (see the scope handoff), so they are excluded here.
    final checkoutUiFiles = <String>[
      'lib/domains/commerce/transaction/checkout/presentation/screens/checkout_screen_impl.dart',
      ...Directory(
            'lib/domains/commerce/transaction/checkout/presentation/widgets',
          )
          .listSync()
          .whereType<File>()
          .where((f) => f.path.endsWith('.dart'))
          .map((f) => f.path.replaceAll(r'\', '/')),
    ];

    test(
      'no checkout-owned UI file binds a palette neutral or a raw theme colour',
      () {
        // The rule is NOT restated here: one shared gate owns the pattern and
        // the scan, this test only narrows the scope to checkout.
        final violations = themeAuthorityViolations(
          paths: checkoutUiFiles,
          skipAuthority: false,
        );
        expect(
          violations,
          isEmpty,
          reason:
              'checkout owns no colour authority:\n${violations.join('\n')}',
        );
      },
    );
  });
}
