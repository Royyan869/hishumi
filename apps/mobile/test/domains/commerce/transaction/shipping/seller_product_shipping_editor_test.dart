import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/widgets/seller_product_shipping_editor.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

class _FakeShippingRepository implements ShippingRepository {
  _FakeShippingRepository({required this.currentIds, required this.setups});

  final List<String> currentIds;
  final List<ShippingSetup> setups;
  List<String>? savedIds;

  @override
  Future<Result<List<String>>> getProductShippingSetups(
    String productId,
  ) async => Result.success(currentIds);

  @override
  Future<Result<void>> setProductShippingSetups(
    String productId,
    List<String> ids,
  ) async {
    savedIds = List<String>.of(ids);
    return Result.success(null);
  }

  @override
  Future<Result<List<ShippingSetup>>> listMyShippingSetups() async =>
      Result.success(setups);

  @override
  Future<Result<ShippingSetup>> getShippingSetupById(String optionId) async {
    for (final setup in setups) {
      if (setup.id == optionId) return Result.success(setup);
    }
    return Result.error('not found');
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _FakeAuthController extends AuthController {
  @override
  AuthState build() {
    final now = DateTime.utc(2026, 1, 1);
    return AuthState.authenticated(
      AuthUser(
        id: 'seller-1',
        createdAt: now,
        updatedAt: now,
        email: 'seller@example.com',
        username: 'seller',
        isEmailVerified: true,
        roles: const [],
        provider: AuthProvider.email,
        lifecycle: ContentLifecycle.active,
      ),
      emailVerified: true,
    );
  }
}

ShippingSetup _setup(String id, String name) => ShippingSetup(
  id: id,
  name: name,
  type: ShippingType.custom,
  internalNote: null,
  coverageAreas: const [],
  isActive: true,
  createdAt: DateTime.utc(2026, 1, 1),
  updatedAt: DateTime.utc(2026, 1, 1),
);

void main() {
  testWidgets('loads current product links and saves the selected set', (
    tester,
  ) async {
    final repo = _FakeShippingRepository(
      currentIds: const ['ship-1'],
      setups: [_setup('ship-1', 'Kurir Satu'), _setup('ship-2', 'Kurir Dua')],
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authControllerProvider.overrideWith(_FakeAuthController.new),
          shippingRepositoryProvider.overrideWithValue(repo),
        ],
        child: MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(
            body: ListView(
              padding: const EdgeInsets.all(16),
              children: const [
                SellerProductShippingEditor(productId: 'product-1'),
              ],
            ),
          ),
        ),
      ),
    );

    await tester.pumpAndSettle();

    expect(find.text('Kurir Satu'), findsOneWidget);
    expect(find.text('Kurir Dua'), findsOneWidget);
    expect(find.text('Simpan Pengiriman'), findsOneWidget);

    await tester.tap(find.text('Simpan Pengiriman'));
    await tester.pumpAndSettle();

    expect(repo.savedIds, contains('ship-1'));
    expect(repo.savedIds, isNot(contains('ship-2')));
    expect(find.text('Pengaturan pengiriman disimpan'), findsOneWidget);
  });
}
