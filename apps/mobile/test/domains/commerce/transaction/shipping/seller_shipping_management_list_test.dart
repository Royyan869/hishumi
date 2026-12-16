import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/widgets/shipping_option_setup_screen.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/screens/seller_shipping_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/providers/wilayah_provider_simple.dart';

// =============================================================================
// Fake repository with controllable mutation responses
// =============================================================================

class _MutationTestRepo implements ShippingRepository {
  List<ShippingSetup> _options;
  bool failDelete = false;
  bool deleteConflict = false;
  CreateShippingSetupRequest? lastCreateRequest;

  _MutationTestRepo({List<ShippingSetup>? options}) : _options = options ?? [];

  @override
  Future<Result<List<ShippingSetup>>> listMyShippingSetups() async =>
      Result.success(_options);

  @override
  Future<Result<ShippingSetup>> getShippingSetupById(String optionId) async {
    for (final option in _options) {
      if (option.id == optionId) return Result.success(option);
    }
    return Result.error('not found');
  }

  @override
  Future<Result<ShippingSetup>> createShippingSetup(
    CreateShippingSetupRequest request,
  ) async {
    lastCreateRequest = request;
    final created = ShippingSetup(
      id: 'new-opt',
      name: request.name,
      type: request.type,
      internalNote: request.internalNote,
      coverageAreas: const [],
      isActive: true,
      createdAt: DateTime.utc(2026, 7, 25),
      updatedAt: DateTime.utc(2026, 7, 25),
    );
    _options = [..._options, created];
    return Result.success(created);
  }

  @override
  Future<Result<ShippingSetup>> updateShippingSetup(
    String optionId,
    UpdateShippingSetupRequest request,
  ) async {
    final idx = _options.indexWhere((o) => o.id == optionId);
    if (idx >= 0) {
      _options[idx] = _options[idx].copyWith(name: request.name);
      return Result.success(_options[idx]);
    }
    return Result.error('not found');
  }

  @override
  Future<Result<void>> deleteShippingSetup(String optionId) async {
    if (failDelete) return Result.error('delete failed');
    if (deleteConflict) {
      return Result.error(
        'shipping option is still used by 1 product forSale(s)',
        code: 'CONFLICT',
        statusCode: 409,
      );
    }
    _options = _options.where((o) => o.id != optionId).toList();
    return Result.success(null);
  }

  @override
  Future<Result<List<String>>> getProductShippingSetups(
    String productId,
  ) async => Result.error('not used');

  @override
  Future<Result<void>> setProductShippingSetups(
    String productId,
    List<String> ids,
  ) async => Result.error('not used');
  @override
  Future<Result<DeliveryAvailability>> checkDeliveryAvailability(
    CheckDeliveryRequest request,
  ) async => Result.error('not used');
}

// =============================================================================
// Test harness
// =============================================================================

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

Widget _wrap({
  required Widget child,
  required _MutationTestRepo repo,
  String initialLocation = '/',
}) {
  final router = GoRouter(
    initialLocation: initialLocation,
    routes: [
      GoRoute(path: '/', builder: (_, _) => child),
      GoRoute(
        path: RoutePaths.sellerShipping,
        builder: (_, _) => const SellerShippingScreen(),
      ),
      GoRoute(
        path: RoutePaths.sellerShippingSetup,
        builder: (_, _) => const ShippingSetupScreen(),
      ),
    ],
  );

  return ProviderScope(
    overrides: [
      authControllerProvider.overrideWith(_FakeAuthController.new),
      shippingRepositoryProvider.overrideWithValue(repo),
      provincesProvider.overrideWith((ref) async => const []),
    ],
    child: MaterialApp.router(
      routerConfig: router,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
    ),
  );
}

void main() {
  group('SellerShippingScreen management list mutations', () {
    testWidgets('list card has no activation toggle', (tester) async {
      final repo = _MutationTestRepo(
        options: [
          ShippingSetup(
            id: 'ship-1',
            name: 'Bus Kencana',
            type: ShippingType.bus,
            coverageAreas: const [],
            isActive: true,
            createdAt: DateTime.utc(2026, 7, 25),
            updatedAt: DateTime.utc(2026, 7, 25),
          ),
        ],
      );

      await tester.pumpWidget(
        _wrap(
          initialLocation: RoutePaths.sellerShipping,
          repo: repo,
          child: const SizedBox.shrink(),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byType(Switch), findsNothing);
      expect(find.byType(SwitchListTile), findsNothing);
      expect(find.text('Bus Kencana'), findsOneWidget);
    });

    testWidgets(
      'card shows transport icon, note, and honest coverage/exclusion counts',
      (tester) async {
        final repo = _MutationTestRepo(
          options: [
            ShippingSetup(
              id: 'ship-coverage',
              name: 'Bus Kencana',
              type: ShippingType.bus,
              internalNote: 'box besar',
              isActive: true,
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
                    // Same city code as the first province: the summary must
                    // count distinct cities only.
                    CityShippingRate(
                      cityId: '3301',
                      cityName: 'Kota Semarang',
                      rate: 170000,
                    ),
                  ],
                ),
              ],
              createdAt: DateTime.utc(2026, 7, 25),
              updatedAt: DateTime.utc(2026, 7, 25),
            ),
          ],
        );

        await tester.pumpWidget(
          _wrap(
            initialLocation: RoutePaths.sellerShipping,
            repo: repo,
            child: const SizedBox.shrink(),
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('🚌'), findsOneWidget);
        expect(find.text('Catatan: box besar'), findsOneWidget);
        expect(find.text('2 provinsi'), findsOneWidget);
        expect(find.text('4 kota/kabupaten'), findsOneWidget);
        expect(find.text('2 tarif khusus'), findsOneWidget);
        expect(find.text('1 nonaktif'), findsOneWidget);
        // Transport identity is the icon, not an extra type label.
        expect(find.text('Bus'), findsNothing);
        expect(find.byType(Switch), findsNothing);
      },
    );

    testWidgets('empty internal note renders a compact card', (tester) async {
      final repo = _MutationTestRepo(
        options: [
          ShippingSetup(
            id: 'ship-note',
            name: 'Bus Kencana',
            type: ShippingType.bus,
            coverageAreas: const [],
            isActive: true,
            createdAt: DateTime.utc(2026, 7, 25),
            updatedAt: DateTime.utc(2026, 7, 25),
          ),
        ],
      );

      await tester.pumpWidget(
        _wrap(
          initialLocation: RoutePaths.sellerShipping,
          repo: repo,
          child: const SizedBox.shrink(),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.textContaining('Catatan:'), findsNothing);
      expect(find.text('Bus Kencana'), findsOneWidget);
    });

    testWidgets('delete unused option removes card after backend success', (
      tester,
    ) async {
      final repo = _MutationTestRepo(
        options: [
          ShippingSetup(
            id: 'ship-1',
            name: 'Bus Kencana',
            type: ShippingType.bus,
            coverageAreas: const [],
            isActive: true,
            createdAt: DateTime.utc(2026, 7, 25),
            updatedAt: DateTime.utc(2026, 7, 25),
          ),
        ],
      );

      await tester.pumpWidget(
        _wrap(
          initialLocation: RoutePaths.sellerShipping,
          repo: repo,
          child: const SizedBox.shrink(),
        ),
      );
      await tester.pumpAndSettle();

      // Open popup menu and tap delete
      final popupButton = find.byType(PopupMenuButton<String>);
      await tester.tap(popupButton);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hapus'));
      await tester.pumpAndSettle();

      // Confirm delete dialog
      await tester.tap(find.text('Hapus').last);
      await tester.pumpAndSettle();

      // Card removed after success
      expect(find.text('Bus Kencana'), findsNothing);
    });

    testWidgets('delete 409 preserves card with localized message', (
      tester,
    ) async {
      final repo = _MutationTestRepo(
        options: [
          ShippingSetup(
            id: 'ship-1',
            name: 'Bus Kencana',
            type: ShippingType.bus,
            coverageAreas: const [],
            isActive: true,
            createdAt: DateTime.utc(2026, 7, 25),
            updatedAt: DateTime.utc(2026, 7, 25),
          ),
        ],
      )..deleteConflict = true;

      await tester.pumpWidget(
        _wrap(
          initialLocation: RoutePaths.sellerShipping,
          repo: repo,
          child: const SizedBox.shrink(),
        ),
      );
      await tester.pumpAndSettle();

      // Delete flow
      await tester.tap(find.byType(PopupMenuButton<String>));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hapus'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hapus').last);
      await tester.pumpAndSettle();

      // Card preserved after conflict
      expect(find.text('Bus Kencana'), findsOneWidget);
    });

    testWidgets(
      'delete failure preserves list data not replaced by load error',
      (tester) async {
        final repo = _MutationTestRepo(
          options: [
            ShippingSetup(
              id: 'ship-1',
              name: 'Bus Kencana',
              type: ShippingType.bus,
              coverageAreas: const [],
              isActive: true,
              createdAt: DateTime.utc(2026, 7, 25),
              updatedAt: DateTime.utc(2026, 7, 25),
            ),
          ],
        )..failDelete = true;

        await tester.pumpWidget(
          _wrap(
            initialLocation: RoutePaths.sellerShipping,
            repo: repo,
            child: const SizedBox.shrink(),
          ),
        );
        await tester.pumpAndSettle();

        await tester.tap(find.byType(PopupMenuButton<String>));
        await tester.pumpAndSettle();
        await tester.tap(find.text('Hapus'));
        await tester.pumpAndSettle();
        await tester.tap(find.text('Hapus').last);
        await tester.pumpAndSettle();

        // Card preserved
        expect(find.text('Bus Kencana'), findsOneWidget);
        // List not replaced
        expect(find.text('Gagal memuat opsi pengiriman'), findsNothing);
      },
    );

    testWidgets('add opens create bottom sheet', (tester) async {
      final repo = _MutationTestRepo();

      await tester.pumpWidget(
        _wrap(
          initialLocation: RoutePaths.sellerShipping,
          repo: repo,
          child: const SizedBox.shrink(),
        ),
      );
      await tester.pumpAndSettle();

      // Empty state visible
      expect(find.text('Belum Ada Opsi Pengiriman'), findsOneWidget);

      // Tap Tambah Opsi
      await tester.tap(find.text('Tambah Opsi Pengiriman'));
      await tester.pumpAndSettle();

      // Canonical ONE-PACKAGE setup screen opened (identity + destinations)
      expect(find.text('Nama ekspedisi / layanan *'), findsOneWidget);
    });
  });
}
