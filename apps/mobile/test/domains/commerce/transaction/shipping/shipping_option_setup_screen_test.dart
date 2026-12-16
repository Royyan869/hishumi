import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/widgets/seller_shipping_options_selector.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/widgets/shipping_option_setup_screen.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/screens/seller_shipping_screen.dart';
import 'package:hishumi/domains/user/profile/presentation/screens/settings_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/providers/wilayah_provider_simple.dart';

class _FakeAuthController extends AuthController {
  @override
  AuthState build() {
    final now = DateTime.utc(2026, 7, 25);
    final user = AuthUser(
      id: 'seller-1',
      createdAt: now,
      updatedAt: now,
      email: 'seller@example.com',
      username: 'seller',
      isEmailVerified: true,
      accountStatus: AccountStatus.active,
      hasSellerProfile: true,
      sellerSubscriptionStatus: 'active',
      hasMarketAuthority: true,
      roles: const [UserRole.user],
      provider: AuthProvider.email,
      lifecycle: ContentLifecycle.active,
    );
    return AuthState.authenticated(user, emailVerified: true);
  }
}

class _FakeShippingRepository implements ShippingRepository {
  List<ShippingSetup> options = const [];
  CreateShippingSetupRequest? lastCreateRequest;
  UpdateShippingSetupRequest? lastUpdateRequest;
  bool failCreate = false;
  bool failUpdate = false;
  bool failList = false;
  String? customError;
  Completer<List<ShippingSetup>>? listGate;

  @override
  Future<Result<List<ShippingSetup>>> listMyShippingSetups() async {
    if (failList) return Result.error(customError ?? 'list failed');
    final gate = listGate;
    if (gate != null) {
      return Result.success(await gate.future);
    }
    return Result.success(options);
  }

  @override
  Future<Result<List<String>>> getProductShippingSetups(
    String productId,
  ) async => Result.error('not used');

  @override
  Future<Result<ShippingSetup>> getShippingSetupById(String optionId) async {
    for (final option in options) {
      if (option.id == optionId) return Result.success(option);
    }
    return Result.error('shipping option not found: $optionId');
  }

  @override
  Future<Result<ShippingSetup>> createShippingSetup(
    CreateShippingSetupRequest request,
  ) async {
    lastCreateRequest = request;
    if (failCreate) {
      return Result.error(
        customError ?? 'coverages is required',
        code: 'BAD_REQUEST',
        statusCode: 400,
      );
    }
    final created = ShippingSetup(
      id: 'ship-created',
      name: request.name,
      type: request.type,
      internalNote: request.internalNote,
      coverageAreas: const [],
      createdAt: DateTime.utc(2026, 7, 25),
      updatedAt: DateTime.utc(2026, 7, 25),
    );
    options = [created];
    return Result.success(created);
  }

  @override
  Future<Result<ShippingSetup>> updateShippingSetup(
    String optionId,
    UpdateShippingSetupRequest request,
  ) async {
    lastUpdateRequest = request;
    if (failUpdate) {
      return Result.error(customError ?? 'update failed');
    }
    final updated = ShippingSetup(
      id: optionId,
      name: request.name,
      type: request.type,
      internalNote: request.internalNote,
      coverageAreas: const [],
      createdAt: DateTime.utc(2026, 7, 25),
      updatedAt: DateTime.utc(2026, 7, 25),
    );
    options = options.map((o) => o.id == optionId ? updated : o).toList();
    return Result.success(updated);
  }

  @override
  Future<Result<void>> deleteShippingSetup(String optionId) async {
    return Result.error('not used');
  }

  @override
  Future<Result<void>> setProductShippingSetups(
    String productId,
    List<String> shippingSetupIds,
  ) async {
    return Result.error('not used');
  }

  @override
  Future<Result<DeliveryAvailability>> checkDeliveryAvailability(
    CheckDeliveryRequest request,
  ) async {
    return Result.error('not used');
  }
}

Widget _wrapApp({
  required Widget child,
  required String initialLocation,
  required _FakeShippingRepository repo,
  bool includeSettings = false,
}) {
  final router = GoRouter(
    initialLocation: initialLocation,
    routes: [
      if (includeSettings)
        GoRoute(
          path: '/settings',
          builder: (context, state) => const SettingsScreen(),
        ),
      GoRoute(path: '/', builder: (context, state) => child),
      GoRoute(
        path: RoutePaths.sellerShippingSetup,
        builder: (context, state) {
          final extra = state.extra;
          return ShippingSetupScreen(
            editOptionId: extra is String ? extra : null,
          );
        },
      ),
      GoRoute(
        path: RoutePaths.sellerShipping,
        builder: (context, state) => const SellerShippingScreen(),
      ),
    ],
  );

  return ProviderScope(
    overrides: [
      authControllerProvider.overrideWith(_FakeAuthController.new),
      shippingRepositoryProvider.overrideWithValue(repo),
      provincesProvider.overrideWith((ref) async {
        return const [
          Province(id: '33', name: 'Jawa Tengah'),
          Province(id: '32', name: 'Jawa Barat'),
        ];
      }),
      citiesProvider.overrideWith((ref, provinceId) async {
        switch (provinceId) {
          case '33':
            return const [
              City(id: '3301', name: 'Kota Semarang', provinceId: '33'),
              City(id: '3302', name: 'Kabupaten Demak', provinceId: '33'),
              City(id: '3303', name: 'Kota Salatiga', provinceId: '33'),
            ];
          case '32':
            return const [
              City(id: '3201', name: 'Kota Bandung', provinceId: '32'),
            ];
          default:
            return const [];
        }
      }),
    ],
    child: MaterialApp.router(
      routerConfig: router,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
    ),
  );
}

Future<void> _pumpSelector(
  WidgetTester tester,
  _FakeShippingRepository repo, {
  ValueChanged<List<String>>? onSelectionChanged,
}) async {
  await tester.pumpWidget(
    _wrapApp(
      initialLocation: '/',
      repo: repo,
      child: Builder(
        builder: (context) => Scaffold(
          body: SingleChildScrollView(
            child: SellerShippingSetupsSelector(
              onSelectionChanged: onSelectionChanged ?? (_) {},
            ),
          ),
        ),
      ),
    ),
  );
}

Future<void> _openCreateSetup(
  WidgetTester tester,
  _FakeShippingRepository repo,
) async {
  await tester.pumpWidget(
    _wrapApp(
      initialLocation: '/',
      repo: repo,
      child: Builder(
        builder: (context) => Scaffold(
          body: Center(
            child: ElevatedButton(
              onPressed: () async {
                await ShippingSetupScreen.open(context);
              },
              child: const Text('open setup'),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.tap(find.text('open setup'));
  await tester.pumpAndSettle();
  expect(find.byType(ShippingSetupScreen), findsOneWidget);
}

Future<void> _openEditSetup(
  WidgetTester tester,
  _FakeShippingRepository repo,
  String optionId,
) async {
  await tester.pumpWidget(
    _wrapApp(
      initialLocation: '/',
      repo: repo,
      child: Builder(
        builder: (context) => Scaffold(
          body: Center(
            child: ElevatedButton(
              onPressed: () async {
                await ShippingSetupScreen.openEditById(context, optionId);
              },
              child: const Text('open edit'),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.tap(find.text('open edit'));
  await tester.pumpAndSettle();
  expect(find.byType(ShippingSetupScreen), findsOneWidget);
}

Future<void> _selectTransport(WidgetTester tester, String label) async {
  final field = find.byType(DropdownButtonFormField<ShippingType>);
  await tester.ensureVisible(field);
  await tester.tap(field);
  await tester.pumpAndSettle();
  await tester.tap(find.text(label).last);
  await tester.pumpAndSettle();
}

Finder _provinceCard(String id) =>
    find.byKey(ValueKey('shipping-province-$id'));

Future<void> _toggleProvince(WidgetTester tester, String name) async {
  final tile = find.widgetWithText(SwitchListTile, name);
  await tester.ensureVisible(tile);
  await tester.tap(tile);
  await tester.pumpAndSettle();
}

Future<void> _enterProvinceTariff(
  WidgetTester tester,
  String provinceId,
  String amount,
) async {
  final field = find.descendant(
    of: _provinceCard(provinceId),
    matching: find.byType(TextField),
  );
  await tester.ensureVisible(field);
  await tester.enterText(field, amount);
  await tester.pump();
}

Future<void> _openCitySheet(WidgetTester tester, String provinceId) async {
  final button = find.descendant(
    of: _provinceCard(provinceId),
    matching: find.widgetWithText(TextButton, 'Atur kota/kabupaten'),
  );
  await tester.ensureVisible(button);
  await tester.tap(button);
  await tester.pumpAndSettle();
}

Finder _cityRow(String cityId) => find.byKey(ValueKey('city-row-$cityId'));

Future<void> _setCityTariff(
  WidgetTester tester,
  String cityId,
  String amount,
) async {
  await tester.tap(
    find.descendant(
      of: _cityRow(cityId),
      matching: find.byIcon(Icons.edit_outlined),
    ),
  );
  await tester.pumpAndSettle();
  final dialogField = find.descendant(
    of: find.byType(Dialog),
    matching: find.byType(TextField),
  );
  await tester.enterText(dialogField, amount);
  await tester.tap(find.widgetWithText(ElevatedButton, 'Simpan'));
  await tester.pumpAndSettle();
}

Future<void> _resetCityTariff(WidgetTester tester, String cityId) async {
  await tester.tap(
    find.descendant(
      of: _cityRow(cityId),
      matching: find.byIcon(Icons.edit_outlined),
    ),
  );
  await tester.pumpAndSettle();
  await tester.tap(find.text('Gunakan tarif provinsi'));
  await tester.pumpAndSettle();
}

Future<void> _toggleCity(WidgetTester tester, String cityId) async {
  await tester.tap(
    find.descendant(of: _cityRow(cityId), matching: find.byType(Switch)),
  );
  await tester.pumpAndSettle();
}

Future<void> _closeSheet(WidgetTester tester) async {
  await tester.tap(find.widgetWithText(FilledButton, 'Selesai'));
  await tester.pumpAndSettle();
}

Future<void> _fillValidCreateDraft(
  WidgetTester tester, {
  String name = 'Bus Kencana',
  String tariff = '100000',
}) async {
  await _selectTransport(tester, 'Bus');
  await tester.enterText(find.byType(TextField).at(0), name);
  await _toggleProvince(tester, 'Jawa Tengah');
  await _enterProvinceTariff(tester, '33', tariff);
}

ShippingSetup _optionFixture({
  String id = 'ship-1',
  String name = 'Bus Kencana',
  bool coverageAvailable = true,
  List<CityShippingRate> cityRates = const [],
}) {
  return ShippingSetup(
    id: id,
    name: name,
    type: ShippingType.bus,
    internalNote: 'box besar',
    isActive: true,
    coverageAreas: [
      ShippingCoverage(
        provinceId: '33',
        provinceName: 'Jawa Tengah',
        provinceRate: 100000,
        isAvailable: coverageAvailable,
        cityOverrides: cityRates,
      ),
    ],
    createdAt: DateTime.utc(2026, 7, 25),
    updatedAt: DateTime.utc(2026, 7, 25),
  );
}

void main() {
  group('Province toggle UX', () {
    testWidgets('province is off by default and the tariff field is hidden', (
      tester,
    ) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);

      expect(find.byType(SwitchListTile), findsNWidgets(2));
      final tile = tester.widget<SwitchListTile>(
        find.widgetWithText(SwitchListTile, 'Jawa Tengah'),
      );
      expect(tile.value, isFalse);
      expect(find.text('Tarif provinsi (ongkir + packing) *'), findsNothing);
      expect(find.text('Atur kota/kabupaten'), findsNothing);
    });

    testWidgets(
      'enabling a province shows the tariff field and all cities are covered',
      (tester) async {
        final repo = _FakeShippingRepository();
        await _openCreateSetup(tester, repo);

        await _toggleProvince(tester, 'Jawa Tengah');
        expect(
          find.text('Tarif provinsi (ongkir + packing) *'),
          findsOneWidget,
        );
        expect(find.text('Atur kota/kabupaten'), findsOneWidget);

        await _enterProvinceTariff(tester, '33', '100000');
        await _openCitySheet(tester, '33');

        expect(find.text('Kota Semarang'), findsOneWidget);
        expect(find.text('Kabupaten Demak'), findsOneWidget);
        expect(find.text('Kota Salatiga'), findsOneWidget);
        expect(
          find.textContaining('Mengikuti tarif provinsi: Rp 100.000'),
          findsNWidgets(3),
        );
        expect(find.text('3 kota/kabupaten'), findsOneWidget);
        expect(find.text('0 tarif khusus'), findsOneWidget);
        expect(find.text('0 nonaktif'), findsOneWidget);
      },
    );

    testWidgets(
      'turning a province off keeps its city draft and restores it on',
      (tester) async {
        final repo = _FakeShippingRepository();
        await _openCreateSetup(tester, repo);
        await _fillValidCreateDraft(tester);

        await _openCitySheet(tester, '33');
        await _setCityTariff(tester, '3301', '140000');
        await _toggleCity(tester, '3302');
        await _closeSheet(tester);

        await _toggleProvince(tester, 'Jawa Tengah');
        expect(find.text('Tarif provinsi (ongkir + packing) *'), findsNothing);

        await _toggleProvince(tester, 'Jawa Tengah');
        await _openCitySheet(tester, '33');
        expect(find.textContaining('Tarif khusus: Rp 140.000'), findsOneWidget);
        final demakSwitch = tester.widget<Switch>(
          find.descendant(of: _cityRow('3302'), matching: find.byType(Switch)),
        );
        expect(demakSwitch.value, isFalse);
      },
    );
  });

  group('City bottom sheet', () {
    testWidgets('province rate change updates inherited but not custom', (
      tester,
    ) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);
      await _fillValidCreateDraft(tester);

      await _openCitySheet(tester, '33');
      await _setCityTariff(tester, '3301', '140000');
      await _closeSheet(tester);

      await _enterProvinceTariff(tester, '33', '120000');
      await _openCitySheet(tester, '33');

      expect(find.textContaining('Tarif khusus: Rp 140.000'), findsOneWidget);
      expect(
        find.textContaining('Mengikuti tarif provinsi: Rp 120.000'),
        findsNWidgets(2),
      );
    });

    testWidgets(
      'city toggle excludes and re-enabling restores the custom rate',
      (tester) async {
        final repo = _FakeShippingRepository();
        await _openCreateSetup(tester, repo);
        await _fillValidCreateDraft(tester);
        await _openCitySheet(tester, '33');

        await _setCityTariff(tester, '3301', '140000');
        await _toggleCity(tester, '3301');

        expect(
          find.textContaining(
            'Tidak dilayani · tarif khusus tersimpan Rp 140.000',
          ),
          findsOneWidget,
        );

        await _toggleCity(tester, '3301');
        expect(find.textContaining('Tarif khusus: Rp 140.000'), findsOneWidget);
      },
    );

    testWidgets('summary counts stay consistent with the draft', (
      tester,
    ) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);
      await _fillValidCreateDraft(tester);
      await _openCitySheet(tester, '33');

      await _setCityTariff(tester, '3301', '140000');
      await _toggleCity(tester, '3302');

      expect(find.text('3 kota/kabupaten'), findsOneWidget);
      expect(find.text('1 tarif khusus'), findsOneWidget);
      expect(find.text('1 nonaktif'), findsOneWidget);

      await _closeSheet(tester);
      expect(find.text('1 tarif khusus · 1 kota nonaktif'), findsOneWidget);
    });

    testWidgets('search only filters the list and never changes coverage', (
      tester,
    ) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);
      await _fillValidCreateDraft(tester);
      await _openCitySheet(tester, '33');

      await _setCityTariff(tester, '3301', '140000');
      await tester.enterText(
        find.byKey(const ValueKey('city-search')),
        'demak',
      );
      await tester.pumpAndSettle();

      expect(find.text('Kabupaten Demak'), findsOneWidget);
      expect(find.text('Kota Semarang'), findsNothing);
      expect(find.text('Kota Salatiga'), findsNothing);
      // Summary still reflects the full draft, not the filtered view.
      expect(find.text('1 tarif khusus'), findsOneWidget);

      await tester.enterText(find.byKey(const ValueKey('city-search')), '');
      await tester.pumpAndSettle();
      expect(find.text('Kota Semarang'), findsOneWidget);
      expect(find.textContaining('Tarif khusus: Rp 140.000'), findsOneWidget);
    });

    testWidgets('Selesai only closes the sheet and keeps every draft change', (
      tester,
    ) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);
      await _fillValidCreateDraft(tester);
      await _openCitySheet(tester, '33');

      await _toggleCity(tester, '3302');
      await _closeSheet(tester);

      expect(find.text('Selesai'), findsNothing);
      expect(repo.lastCreateRequest, isNull);

      await _openCitySheet(tester, '33');
      final demakSwitch = tester.widget<Switch>(
        find.descendant(of: _cityRow('3302'), matching: find.byType(Switch)),
      );
      expect(demakSwitch.value, isFalse);
    });

    testWidgets('custom tariff can be reset to the province tariff', (
      tester,
    ) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);
      await _fillValidCreateDraft(tester);
      await _openCitySheet(tester, '33');

      await _setCityTariff(tester, '3301', '140000');
      expect(find.textContaining('Tarif khusus: Rp 140.000'), findsOneWidget);

      await _resetCityTariff(tester, '3301');
      expect(
        find.textContaining('Mengikuti tarif provinsi: Rp 100.000'),
        findsNWidgets(3),
      );
      expect(find.text('0 tarif khusus'), findsOneWidget);
    });

    testWidgets('sheet occupies a tall, scrollable modal on a narrow phone', (
      tester,
    ) async {
      addTearDown(tester.view.reset);
      tester.view.physicalSize = const Size(320, 640);
      tester.view.devicePixelRatio = 1.0;

      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);
      await _fillValidCreateDraft(tester);
      await _openCitySheet(tester, '33');

      expect(tester.takeException(), isNull);
      final sheetRect = tester.getRect(find.byType(FractionallySizedBox).last);
      expect(sheetRect.height, closeTo(640 * 0.88, 2));
      expect(
        find.descendant(
          of: find.byType(FractionallySizedBox).last,
          matching: find.text('Jawa Tengah'),
        ),
        findsOneWidget,
      );
      expect(find.text('Selesai'), findsOneWidget);

      await _closeSheet(tester);
      expect(find.text('Selesai'), findsNothing);
      expect(tester.takeException(), isNull);
    });

    testWidgets('sheet lifts with the search keyboard without overflow', (
      tester,
    ) async {
      addTearDown(tester.view.reset);
      tester.view.physicalSize = const Size(320, 720);
      tester.view.devicePixelRatio = 1.0;

      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);
      await _fillValidCreateDraft(tester);
      await _openCitySheet(tester, '33');

      tester.view.viewInsets = FakeViewPadding(
        bottom: 260 * tester.view.devicePixelRatio,
      );
      await tester.pumpAndSettle();

      expect(tester.takeException(), isNull);
      final sheetRect = tester.getRect(find.byType(FractionallySizedBox).last);
      expect(sheetRect.top, greaterThanOrEqualTo(0));
      expect(find.text('Selesai'), findsOneWidget);
      expect(find.byKey(const ValueKey('city-search')), findsOneWidget);
    });
  });

  group('Draft and final save', () {
    testWidgets(
      'only Simpan Ekspedisi persists; inherited cities are not duplicated',
      (tester) async {
        final repo = _FakeShippingRepository();
        await _openCreateSetup(tester, repo);
        await _fillValidCreateDraft(tester);
        await _openCitySheet(tester, '33');
        await _closeSheet(tester);

        // No backend call from any draft action or the sheet.
        expect(repo.lastCreateRequest, isNull);

        await tester.tap(find.text('Simpan Ekspedisi'));
        await tester.pumpAndSettle();

        final request = repo.lastCreateRequest;
        expect(request, isNotNull);
        expect(request!.type, ShippingType.bus);
        expect(request.destinations, hasLength(1));
        final destination = request.destinations.single;
        expect(destination.provinceCode, '33');
        expect(destination.rate, 100000);
        expect(
          destination.cityQualifications,
          isEmpty,
          reason:
              'untouched cities inherit the province rate and must not be '
              'stored as per-city duplicate rates',
        );
        expect(find.byType(ShippingSetupScreen), findsNothing);
      },
    );

    testWidgets('a failed save keeps the draft and its dirty state', (
      tester,
    ) async {
      final repo = _FakeShippingRepository()..failCreate = true;
      await _openCreateSetup(tester, repo);
      await _fillValidCreateDraft(tester);

      await tester.tap(find.text('Simpan Ekspedisi'));
      await tester.pumpAndSettle();

      expect(find.byType(ShippingSetupScreen), findsOneWidget);
      expect(find.widgetWithText(TextField, 'Bus Kencana'), findsOneWidget);
      expect(find.text('Tarif provinsi (ongkir + packing) *'), findsOneWidget);

      await tester.tap(find.byIcon(Icons.arrow_back));
      await tester.pumpAndSettle();
      expect(find.text('Buang perubahan?'), findsOneWidget);
    });

    testWidgets('raw backend errors are mapped to a localized message', (
      tester,
    ) async {
      final repo = _FakeShippingRepository()
        ..failCreate = true
        ..customError =
            'json: cannot unmarshal number 50000.0 into Go struct field CreateShippingSetupCoverageRequest.coverages.tariff of type int64';
      await _openCreateSetup(tester, repo);
      await _fillValidCreateDraft(tester);

      await tester.tap(find.text('Simpan Ekspedisi'));
      await tester.pumpAndSettle();

      expect(
        find.text(
          'Format tarif tidak valid. Periksa kembali tarif provinsi dan kota.',
        ),
        findsOneWidget,
      );
      expect(find.textContaining('json:'), findsNothing);
      expect(find.textContaining('int64'), findsNothing);
    });

    testWidgets(
      'an unavailable province stays a hard gate and is preserved on save',
      (tester) async {
        final repo = _FakeShippingRepository()
          ..options = [
            _optionFixture(
              id: 'ship-unavailable',
              coverageAvailable: false,
              cityRates: const [
                CityShippingRate(
                  cityId: '3301',
                  cityName: 'Kota Semarang',
                  rate: 140000,
                ),
              ],
            ),
          ];
        await _openEditSetup(tester, repo, 'ship-unavailable');

        await _openCitySheet(tester, '33');
        expect(
          find.textContaining('Provinsi ini ditandai tidak tersedia'),
          findsOneWidget,
        );
        final citySwitch = tester.widget<Switch>(
          find.descendant(of: _cityRow('3301'), matching: find.byType(Switch)),
        );
        expect(citySwitch.onChanged, isNull);

        await _closeSheet(tester);
        await tester.tap(find.text('Simpan Ekspedisi'));
        await tester.pumpAndSettle();

        final destination = repo.lastUpdateRequest!.destinations!.single;
        expect(destination.isAvailable, isFalse);
        expect(destination.cityQualifications.single.rateOverride, 140000);
      },
    );

    testWidgets('edit hydrates the saved province and city configuration', (
      tester,
    ) async {
      final repo = _FakeShippingRepository()
        ..options = [
          _optionFixture(
            id: 'ship-edit',
            cityRates: const [
              CityShippingRate(
                cityId: '3301',
                cityName: 'Kota Semarang',
                rate: 140000,
              ),
              CityShippingRate(
                cityId: '3302',
                cityName: 'Kabupaten Demak',
                rate: 0,
                excluded: true,
              ),
            ],
          ),
        ];
      await _openEditSetup(tester, repo, 'ship-edit');

      expect(find.widgetWithText(TextField, 'Bus Kencana'), findsOneWidget);
      final tile = tester.widget<SwitchListTile>(
        find.widgetWithText(SwitchListTile, 'Jawa Tengah'),
      );
      expect(tile.value, isTrue);
      expect(find.text('Tarif provinsi (ongkir + packing) *'), findsOneWidget);

      await _openCitySheet(tester, '33');
      expect(find.textContaining('Tarif khusus: Rp 140.000'), findsOneWidget);
      final excludedSwitch = tester.widget<Switch>(
        find.descendant(of: _cityRow('3302'), matching: find.byType(Switch)),
      );
      expect(excludedSwitch.value, isFalse);
    });

    testWidgets('toggling an empty province on and off leaves the form clean', (
      tester,
    ) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);

      await _toggleProvince(tester, 'Jawa Tengah');
      await _toggleProvince(tester, 'Jawa Tengah');

      await tester.tap(find.byIcon(Icons.arrow_back));
      await tester.pumpAndSettle();

      expect(find.text('Buang perubahan?'), findsNothing);
      expect(find.byType(ShippingSetupScreen), findsNothing);
    });
  });

  group('Exit confirmation and dirty state', () {
    testWidgets('untouched create page exits without a confirmation', (
      tester,
    ) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);

      await tester.tap(find.byIcon(Icons.arrow_back));
      await tester.pumpAndSettle();

      expect(find.byType(ShippingSetupScreen), findsNothing);
      expect(find.text('Buang perubahan?'), findsNothing);
    });

    testWidgets('hydrated edit page exits without a confirmation', (
      tester,
    ) async {
      final repo = _FakeShippingRepository()
        ..options = [_optionFixture(id: 'ship-clean')];
      await _openEditSetup(tester, repo, 'ship-clean');

      await tester.tap(find.byIcon(Icons.arrow_back));
      await tester.pumpAndSettle();

      expect(find.byType(ShippingSetupScreen), findsNothing);
      expect(find.text('Buang perubahan?'), findsNothing);
    });

    testWidgets('a real change asks before leaving', (tester) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);

      await tester.enterText(find.byType(TextField).first, 'JNE Reguler');
      await tester.pump();
      await tester.tap(find.byIcon(Icons.arrow_back));
      await tester.pumpAndSettle();

      expect(find.text('Buang perubahan?'), findsOneWidget);
      expect(find.byType(ShippingSetupScreen), findsOneWidget);
    });

    testWidgets('"Tetap di sini" keeps the editor and draft', (tester) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);

      await tester.enterText(find.byType(TextField).first, 'JNE Reguler');
      await tester.pump();
      await tester.tap(find.byIcon(Icons.arrow_back));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Tetap di sini'));
      await tester.pumpAndSettle();

      expect(find.byType(ShippingSetupScreen), findsOneWidget);
      expect(find.text('Buang perubahan?'), findsNothing);
      expect(find.widgetWithText(TextField, 'JNE Reguler'), findsOneWidget);
    });

    testWidgets('"Buang" discards the draft and exits', (tester) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);

      await tester.enterText(find.byType(TextField).first, 'JNE Reguler');
      await tester.pump();
      await tester.tap(find.byIcon(Icons.arrow_back));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Buang'));
      await tester.pumpAndSettle();

      expect(find.byType(ShippingSetupScreen), findsNothing);
    });

    testWidgets('editing a value back to its original leaves the page clean', (
      tester,
    ) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);

      await tester.enterText(find.byType(TextField).first, 'JNE Reguler');
      await tester.pump();
      await tester.enterText(find.byType(TextField).first, '');
      await tester.pump();

      await tester.tap(find.byIcon(Icons.arrow_back));
      await tester.pumpAndSettle();

      expect(find.text('Buang perubahan?'), findsNothing);
      expect(find.byType(ShippingSetupScreen), findsNothing);
    });

    testWidgets('system back also confirms when dirty', (tester) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);

      await tester.enterText(find.byType(TextField).first, 'JNE Reguler');
      await tester.pump();
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();

      expect(find.text('Buang perubahan?'), findsOneWidget);
      expect(find.byType(ShippingSetupScreen), findsOneWidget);
    });
  });

  group('Transport dropdown and tooltips', () {
    testWidgets('transport is one dropdown with icons and the selected type', (
      tester,
    ) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);

      expect(find.byType(ChoiceChip), findsNothing);
      final dropdown = find.byType(DropdownButtonFormField<ShippingType>);
      expect(dropdown, findsOneWidget);

      await tester.tap(dropdown);
      await tester.pumpAndSettle();
      for (final label in ['Kereta', 'Bus', 'Travel', 'Pesawat', 'Custom']) {
        expect(find.text(label), findsWidgets, reason: 'missing $label');
      }
      for (final emoji in ['🚂', '🚌', '🚐', '✈️', '📦']) {
        expect(find.text(emoji), findsWidgets, reason: 'missing $emoji');
      }

      await tester.tap(find.text('Bus').last);
      await tester.pumpAndSettle();
      expect(find.text('Bus'), findsOneWidget);
      expect(find.text('🚌'), findsOneWidget);
    });

    testWidgets('explanation panels are canonical tooltips', (tester) async {
      final repo = _FakeShippingRepository();
      await _openCreateSetup(tester, repo);

      Tooltip tooltipWith(String fragment) {
        return tester.widget<Tooltip>(
          find.byWidgetPredicate(
            (widget) =>
                widget is Tooltip &&
                (widget.message?.contains(fragment) ?? false),
          ),
        );
      }

      expect(
        tooltipWith('Ongkir + Packing').message,
        contains('Input biaya pengiriman beserta biaya packing'),
      );
      expect(
        tooltipWith('tidak pernah tampil ke pembeli').message,
        contains('Pengingat pribadi'),
      );
      expect(
        find.textContaining('Di sisi pembeli, tarif ini tampil'),
        findsNothing,
      );
    });
  });

  group('ShippingSetup request integer serialization', () {
    test('province rate serializes as JSON integer', () {
      final req = ShippingDestinationRequest(
        provinceCode: '11',
        provinceName: 'Aceh',
        rate: 50000,
      );
      final json = req.toJson();
      expect(json['rate'], 50000);
      expect(json['rate'], isA<int>());
      expect(json['rate'], isNot(isA<double>()));
    });

    test('city override rate serializes as JSON integer', () {
      final req = CityQualificationRequest(
        cityCode: '1101',
        cityName: 'Kabupaten Pidie Jaya',
        rateOverride: 100000,
      );
      final json = req.toJson();
      expect(json['rate'], 100000);
      expect(json['rate'], isA<int>());
      expect(json['rate'], isNot(isA<double>()));
      expect(json['is_available'], true);
    });

    test('excluded city qualification serializes with no rate', () {
      final req = CityQualificationRequest(
        cityCode: '1102',
        cityName: 'Kota Banda Aceh',
        excluded: true,
      );
      final json = req.toJson();
      expect(json['is_available'], false);
      expect(json.containsKey('rate'), false);
    });

    test('multi-destination package serializes every rate as integer', () {
      final req = CreateShippingSetupRequest(
        name: 'KRT',
        type: ShippingType.custom,
        internalNote: 'kantong besar',
        destinations: [
          ShippingDestinationRequest(
            provinceCode: '11',
            provinceName: 'Aceh',
            rate: 50000,
            cityQualifications: [
              CityQualificationRequest(
                cityCode: '1101',
                cityName: 'Kabupaten Pidie Jaya',
                rateOverride: 100000,
              ),
            ],
          ),
          ShippingDestinationRequest(
            provinceCode: '12',
            provinceName: 'Sumatera Utara',
            rate: 75000,
          ),
        ],
      );
      final json = req.toJson();

      final destinations = json['destinations'] as List;
      expect(destinations.length, 2);
      expect(json['internal_purpose'], 'kantong besar');
      expect(destinations[0]['rate'], 50000);
      expect(destinations[0]['rate'], isA<int>());
      expect(destinations[0]['city_qualifications'][0]['rate'], 100000);
      expect(destinations[1]['rate'], 75000);
    });
  });

  group('Settings and selector routing', () {
    testWidgets('Settings opens the management list', (tester) async {
      final repo = _FakeShippingRepository();
      await tester.pumpWidget(
        _wrapApp(
          initialLocation: '/settings',
          repo: repo,
          includeSettings: true,
          child: const SizedBox.shrink(),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.text('Pengiriman').last);
      await tester.pumpAndSettle();

      expect(find.byType(SellerShippingScreen), findsOneWidget);
      expect(find.text('Belum Ada Opsi Pengiriman'), findsOneWidget);
    });

    testWidgets('empty state opens the canonical one-package setup', (
      tester,
    ) async {
      final repo = _FakeShippingRepository();
      await tester.pumpWidget(
        _wrapApp(
          initialLocation: '/settings',
          repo: repo,
          includeSettings: true,
          child: const SizedBox.shrink(),
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Pengiriman').last);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Tambah Opsi Pengiriman'));
      await tester.pumpAndSettle();

      expect(find.byType(ShippingSetupScreen), findsOneWidget);
      expect(find.text('Nama ekspedisi / layanan *'), findsOneWidget);
    });

    testWidgets(
      'product selector is opt-in and lists legacy inactive options',
      (tester) async {
        final repo = _FakeShippingRepository()
          ..options = [
            ShippingSetup(
              id: 'ship-legacy',
              name: 'Bus Kencana',
              type: ShippingType.bus,
              isActive: false,
              coverageAreas: const [],
              createdAt: DateTime.utc(2026, 7, 25),
              updatedAt: DateTime.utc(2026, 7, 25),
            ),
          ];
        final selected = <List<String>>[];

        await tester.pumpWidget(
          _wrapApp(
            initialLocation: '/',
            repo: repo,
            child: Builder(
              builder: (context) => Scaffold(
                body: SellerShippingSetupsSelector(
                  onSelectionChanged: selected.add,
                ),
              ),
            ),
          ),
        );
        await tester.pumpAndSettle();

        final card = find.byKey(const ValueKey('shipping-option-ship-legacy'));
        expect(find.byType(FilterChip), findsNothing);
        expect(card, findsOneWidget);
        expect(find.textContaining('Bus Kencana'), findsOneWidget);
        expect(selected, isEmpty);

        await tester.tap(card);
        await tester.pumpAndSettle();
        expect(selected.last, ['ship-legacy']);
      },
    );

    testWidgets('empty seller list does not auto-open the setup page', (
      tester,
    ) async {
      final repo = _FakeShippingRepository();
      await tester.pumpWidget(
        _wrapApp(
          initialLocation: '/settings',
          repo: repo,
          includeSettings: true,
          child: const SizedBox.shrink(),
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Pengiriman').last);
      await tester.pumpAndSettle();

      expect(find.byType(ShippingSetupScreen), findsNothing);
      expect(find.byType(SellerShippingScreen), findsOneWidget);
      expect(find.text('Tambah Opsi Pengiriman'), findsOneWidget);
    });

    testWidgets('selector empty state routes to the management surface', (
      tester,
    ) async {
      final repo = _FakeShippingRepository();
      await tester.pumpWidget(
        _wrapApp(
          initialLocation: '/',
          repo: repo,
          child: Builder(
            builder: (context) => Scaffold(
              body: SellerShippingSetupsSelector(onSelectionChanged: (_) {}),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Belum Ada Opsi Pengiriman'), findsOneWidget);
      expect(find.text('Atur Pengiriman'), findsOneWidget);
      await tester.tap(find.text('Atur Pengiriman'));
      await tester.pumpAndSettle();
      expect(find.byType(SellerShippingScreen), findsOneWidget);
    });

    testWidgets('selector refreshes the saved list after management', (
      tester,
    ) async {
      final repo = _FakeShippingRepository()
        ..options = [
          ShippingSetup(
            id: 'ship-1',
            name: 'Bus Kencana',
            type: ShippingType.bus,
            coverageAreas: const [],
            createdAt: DateTime.utc(2026, 7, 25),
            updatedAt: DateTime.utc(2026, 7, 25),
          ),
        ];
      await tester.pumpWidget(
        _wrapApp(
          initialLocation: '/',
          repo: repo,
          child: Builder(
            builder: (context) => Scaffold(
              body: SellerShippingSetupsSelector(onSelectionChanged: (_) {}),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(
        find.byKey(const ValueKey('shipping-option-ship-1')),
        findsOneWidget,
      );
      expect(find.text('Atur Pengiriman'), findsOneWidget);

      repo.options = [
        ...repo.options,
        ShippingSetup(
          id: 'ship-2',
          name: 'JNE Reguler',
          type: ShippingType.custom,
          coverageAreas: const [],
          createdAt: DateTime.utc(2026, 7, 25),
          updatedAt: DateTime.utc(2026, 7, 25),
        ),
      ];

      await tester.tap(find.text('Atur Pengiriman'));
      await tester.pumpAndSettle();
      expect(find.byType(SellerShippingScreen), findsOneWidget);

      await tester.tap(find.byType(BackButton));
      await tester.pumpAndSettle();
      expect(
        find.byKey(const ValueKey('shipping-option-ship-1')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey('shipping-option-ship-2')),
        findsOneWidget,
      );
      expect(find.textContaining('JNE Reguler'), findsOneWidget);
    });

    testWidgets(
      'selector card shows identity, private note, and coverage summary',
      (tester) async {
        final repo = _FakeShippingRepository()
          ..options = [
            ShippingSetup(
              id: 'ship-coverage',
              name: 'Bus Kencana',
              type: ShippingType.bus,
              internalNote: 'box besar',
              coverageAreas: const [
                ShippingCoverage(
                  provinceId: '33',
                  provinceName: 'Jawa Tengah',
                  provinceRate: 100000,
                  cityOverrides: [
                    CityShippingRate(
                      cityId: '3301',
                      cityName: 'Kota Semarang',
                      rate: 140000,
                    ),
                    CityShippingRate(
                      cityId: '3302',
                      cityName: 'Kabupaten Demak',
                      rate: 100000,
                    ),
                    CityShippingRate(
                      cityId: '3303',
                      cityName: 'Kota Salatiga',
                      rate: 0,
                      excluded: true,
                    ),
                  ],
                ),
                ShippingCoverage(
                  provinceId: '32',
                  provinceName: 'Jawa Barat',
                  provinceRate: 150000,
                  cityOverrides: [
                    CityShippingRate(
                      cityId: '3201',
                      cityName: 'Kota Bandung',
                      rate: 175000,
                    ),
                  ],
                ),
              ],
              createdAt: DateTime.utc(2026, 7, 25),
              updatedAt: DateTime.utc(2026, 7, 25),
            ),
          ];

        await _pumpSelector(tester, repo);
        await tester.pumpAndSettle();

        expect(find.text('Bus Kencana'), findsOneWidget);
        expect(find.text('Bus'), findsOneWidget);
        expect(find.text('Catatan: box besar'), findsOneWidget);
        expect(find.textContaining('2 provinsi'), findsOneWidget);
        expect(find.textContaining('4 kota/kabupaten'), findsOneWidget);
        expect(find.textContaining('2 tarif khusus'), findsOneWidget);
        expect(find.textContaining('1 nonaktif'), findsOneWidget);
        expect(find.text('Hapus'), findsNothing);
        expect(find.text('Edit paket'), findsNothing);
      },
    );

    testWidgets(
      'selector toggles multiple options and deselects independently',
      (tester) async {
        final selected = <List<String>>[];
        final repo = _FakeShippingRepository()
          ..options = [
            ShippingSetup(
              id: 'ship-1',
              name: 'Bus Kencana',
              type: ShippingType.bus,
              coverageAreas: const [],
              createdAt: DateTime.utc(2026, 7, 25),
              updatedAt: DateTime.utc(2026, 7, 25),
            ),
            ShippingSetup(
              id: 'ship-2',
              name: 'JNE Reguler',
              type: ShippingType.custom,
              coverageAreas: const [],
              createdAt: DateTime.utc(2026, 7, 25),
              updatedAt: DateTime.utc(2026, 7, 25),
            ),
          ];

        await _pumpSelector(tester, repo, onSelectionChanged: selected.add);
        await tester.pumpAndSettle();

        final first = find.byKey(const ValueKey('shipping-option-ship-1'));
        final second = find.byKey(const ValueKey('shipping-option-ship-2'));
        expect(find.byIcon(Icons.check_box_outline_blank), findsNWidgets(2));

        await tester.tap(first);
        await tester.pumpAndSettle();
        expect(selected.last, ['ship-1']);
        expect(find.byIcon(Icons.check_box), findsOneWidget);

        await tester.tap(second);
        await tester.pumpAndSettle();
        expect(selected.last, ['ship-1', 'ship-2']);
        expect(find.byIcon(Icons.check_box), findsNWidgets(2));

        await tester.tap(first);
        await tester.pumpAndSettle();
        expect(selected.last, ['ship-2']);
        expect(find.byIcon(Icons.check_box), findsOneWidget);
      },
    );

    testWidgets(
      'selector never renders zero coverage when detail data is unavailable',
      (tester) async {
        final repo = _FakeShippingRepository()
          ..options = [
            ShippingSetup(
              id: 'ship-nocov',
              name: 'Bus Tanpa Cakupan',
              type: ShippingType.bus,
              coverageAreas: const [],
              createdAt: DateTime.utc(2026, 7, 25),
              updatedAt: DateTime.utc(2026, 7, 25),
            ),
          ];

        await _pumpSelector(tester, repo);
        await tester.pumpAndSettle();

        expect(find.text('Bus Tanpa Cakupan'), findsOneWidget);
        expect(find.textContaining('0 provinsi'), findsNothing);
        expect(find.textContaining('0 kota/kabupaten'), findsNothing);
        expect(find.textContaining('tarif khusus'), findsNothing);
        expect(find.textContaining('nonaktif'), findsNothing);
      },
    );

    testWidgets('selector shows loading until saved options resolve', (
      tester,
    ) async {
      final gate = Completer<List<ShippingSetup>>();
      final repo = _FakeShippingRepository()
        ..listGate = gate
        ..options = [
          ShippingSetup(
            id: 'ship-loading',
            name: 'Bus Kencana',
            type: ShippingType.bus,
            coverageAreas: const [],
            createdAt: DateTime.utc(2026, 7, 25),
            updatedAt: DateTime.utc(2026, 7, 25),
          ),
        ];

      await _pumpSelector(tester, repo);
      await tester.pump();
      expect(find.text('Memuat opsi pengiriman...'), findsOneWidget);

      gate.complete(repo.options);
      await tester.pumpAndSettle();
      expect(
        find.byKey(const ValueKey('shipping-option-ship-loading')),
        findsOneWidget,
      );
    });

    testWidgets('selector error state retries and recovers', (tester) async {
      final repo = _FakeShippingRepository()
        ..failList = true
        ..customError = 'list failed';

      await _pumpSelector(tester, repo);
      await tester.pumpAndSettle();

      expect(find.text('Gagal memuat opsi pengiriman.'), findsOneWidget);
      expect(find.text('Coba Lagi'), findsOneWidget);

      repo
        ..failList = false
        ..options = [
          ShippingSetup(
            id: 'ship-recovered',
            name: 'Bus Kencana',
            type: ShippingType.bus,
            coverageAreas: const [],
            createdAt: DateTime.utc(2026, 7, 25),
            updatedAt: DateTime.utc(2026, 7, 25),
          ),
        ];

      await tester.tap(find.text('Coba Lagi'));
      await tester.pumpAndSettle();
      expect(
        find.byKey(const ValueKey('shipping-option-ship-recovered')),
        findsOneWidget,
      );
    });

    testWidgets('selector renders a long option list without overflow', (
      tester,
    ) async {
      final repo = _FakeShippingRepository()
        ..options = [
          for (var i = 0; i < 20; i++)
            ShippingSetup(
              id: 'ship-$i',
              name: 'Opsi Pengiriman $i',
              type: ShippingType.custom,
              coverageAreas: const [],
              createdAt: DateTime.utc(2026, 7, 25),
              updatedAt: DateTime.utc(2026, 7, 25),
            ),
        ];

      await _pumpSelector(tester, repo);
      await tester.pumpAndSettle();

      expect(
        find.byKey(const ValueKey('shipping-option-ship-0')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey('shipping-option-ship-19')),
        findsOneWidget,
      );
      expect(tester.takeException(), isNull);
    });
  });
}
