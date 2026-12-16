// INVENTORY-AWARE FOR SALE DETAIL — stock display contract.
//
// Owner rules (canonical authority: backend `inventory_model`, never quantity):
//   - unique / qty 1     -> NO stock information anywhere.
//   - inventory / qty 5   -> "5 tersedia".
//   - inventory / qty 1   -> "Tersisa 1" (must NOT be hidden).
//   - inventory / qty 0   -> "Habis".
//
// These are buyer-facing widget assertions on the real detail screen: the
// same quantity (1) must render differently by model, proving the mode is
// never inferred from quantity.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/mappers/for_sale_dto_mapper.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/screens/for_sale_detail_screen.dart';
import 'package:hishumi/domains/social/follow/data/follow_providers.dart'
    show followRepositoryProvider;
import 'package:hishumi/domains/social/follow/domain/repositories/i_follow_repository.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository_provider.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

class _FakeFollowRepository implements IFollowRepository {
  @override
  Future<Result<bool>> checkFollowStatus({
    required String followerId,
    required String followingId,
  }) async => Result.success(false);

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

class _FakeSavedItemRepository extends SavedItemRepository {
  _FakeSavedItemRepository()
    : super(apiClient: ApiClient(baseUrl: 'http://localhost'));

  @override
  Future<Result<bool>> isSaved({
    required String targetType,
    required String targetId,
  }) async => Result.success(false);

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeNavigationHandler extends Fake implements NavigationHandler {}

ForSale _forSale({
  required String id,
  required ForSaleInventoryModel inventoryModel,
  required int stock,
  ForSaleStatus status = ForSaleStatus.active,
}) {
  final now = DateTime.utc(2026, 1, 1);
  return ForSale(
    forSaleId: id,
    productId: 'product-1',
    title: 'Kohaku Koi 30cm',
    description: 'Premium kohaku',
    price: 1500000,
    stock: stock,
    inventoryModel: inventoryModel,
    sellerId: 'seller-1',
    sellerUsername: 'seller_user',
    sellerFarmName: 'Acme Farm',
    sellerAvatar: null,
    publicOriginLine: null,
    publicMapLocation: null,
    sellerUserLifecycle: ContentLifecycle.active,
    sellerTrustLifecycle: ContentLifecycle.active,
    sellerTier: 'pro',
    viewerCapabilities: null,
    media: const [],
    status: status,
    visibility: ForSaleVisibility.public,
    isNegotiable: false,
    createdAt: now,
    updatedAt: now,
    variety: 'Kohaku',
    sizeCm: 30,
    ageMonths: 12,
    gender: 'male',
    breeder: 'Hiro',
    bloodline: 'Miyabi',
    preparationTime: PreparationTime.days1_3,
  );
}

Widget _wrap({required ForSale forSale}) {
  return ProviderScope(
    overrides: [
      authControllerProvider.overrideWith(
        () => _FakeAuthController(const AuthStateUnauthenticated()),
      ),
      savedItemRepositoryProvider.overrideWithValue(
        _FakeSavedItemRepository(),
      ),
      forSaleDetailProvider(
        forSale.forSaleId,
      ).overrideWith((ref) async => forSale),
      navigationHandlerProvider.overrideWithValue(_FakeNavigationHandler()),
      followRepositoryProvider.overrideWithValue(_FakeFollowRepository()),
    ],
    child: MaterialApp.router(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      routerConfig: GoRouter(
        initialLocation: '/',
        routes: [
          GoRoute(
            path: '/',
            builder: (context, state) =>
                ForSaleDetailScreen(forSaleId: forSale.forSaleId),
          ),
        ],
      ),
    ),
  );
}

void main() {
  group('for sale detail stock display (model authority)', () {
    testWidgets('unique qty 1 shows no stock information', (tester) async {
      await tester.pumpWidget(
        _wrap(
          forSale: _forSale(
            id: 'unique-1',
            inventoryModel: ForSaleInventoryModel.unique,
            stock: 1,
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(
        find.text('Kohaku Koi 30cm', skipOffstage: false),
        findsOneWidget,
      );
      expect(find.text('Tersisa 1', skipOffstage: false), findsNothing);
      expect(find.text('Stok', skipOffstage: false), findsNothing);
      expect(find.text('1 tersedia', skipOffstage: false), findsNothing);
      expect(find.text('Habis', skipOffstage: false), findsNothing);
    });

    testWidgets('inventory qty 5 shows availability count', (tester) async {
      await tester.pumpWidget(
        _wrap(
          forSale: _forSale(
            id: 'inventory-5',
            inventoryModel: ForSaleInventoryModel.inventory,
            stock: 5,
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Stok', skipOffstage: false), findsOneWidget);
      expect(find.text('5 tersedia', skipOffstage: false), findsOneWidget);
      expect(find.text('Tersisa 1', skipOffstage: false), findsNothing);
    });

    testWidgets('inventory qty 1 shows Tersisa 1 (never hidden)', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrap(
          forSale: _forSale(
            id: 'inventory-1',
            inventoryModel: ForSaleInventoryModel.inventory,
            stock: 1,
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Stok', skipOffstage: false), findsOneWidget);
      expect(find.text('Tersisa 1', skipOffstage: false), findsOneWidget);
      expect(find.text('1 tersedia', skipOffstage: false), findsNothing);
    });

    testWidgets('inventory qty 0 shows Habis', (tester) async {
      await tester.pumpWidget(
        _wrap(
          forSale: _forSale(
            id: 'inventory-0',
            inventoryModel: ForSaleInventoryModel.inventory,
            stock: 0,
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Habis', skipOffstage: false), findsOneWidget);
      expect(find.text('Tersisa 1', skipOffstage: false), findsNothing);
    });

    test('inventory mode is never inferred from quantity', () {
      Map<String, dynamic> json(String model, int quantity) => {
        'id': 'sale-1',
        'seller_id': 'seller-1',
        'title': 'Koi',
        'description': 'desc',
        'price': 500000,
        'quantity': quantity,
        'inventory_model': model,
        'status': 'active',
        'visibility': 'public',
        'created_at': '2026-01-01T00:00:00Z',
        'updated_at': '2026-01-01T00:00:00Z',
      };

      final unique = ForSaleDtoMapper.toEntity(
        ForSaleResponseDto.fromJson(json('unique', 1)),
      );
      final lastItem = ForSaleDtoMapper.toEntity(
        ForSaleResponseDto.fromJson(json('inventory', 1)),
      );

      expect(unique.inventoryModel, ForSaleInventoryModel.unique);
      expect(lastItem.inventoryModel, ForSaleInventoryModel.inventory);
      expect(unique.stock, lastItem.stock);
    });
  });
}
