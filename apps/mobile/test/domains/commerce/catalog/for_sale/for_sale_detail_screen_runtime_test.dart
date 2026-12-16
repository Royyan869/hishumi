import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/shared/widgets/bottom_action_bar.dart';
import 'package:hishumi/shared/entities/map_location.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/screens/for_sale_detail_screen.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository_provider.dart';
import 'package:hishumi/domains/user/preference/saved_item/models/saved_item_model.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/follow/data/follow_providers.dart'
    show followRepositoryProvider;
import 'package:hishumi/domains/social/follow/domain/repositories/i_follow_repository.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_viewer_capabilities.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/order_providers.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';

/// The seller card's shared FollowButton fires a post-frame status check;
/// runtime harnesses substitute the follow transport so that check never
/// reaches the missing ApiClient chain. Runtime assertions are about CTAs,
/// not follow.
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

  void update(AuthState next) => state = next;

  @override
  AuthState build() => _state;
}

class _FakeSavedItemRepository extends SavedItemRepository {
  _FakeSavedItemRepository()
    : super(apiClient: ApiClient(baseUrl: 'http://localhost'));

  bool initialSaved = false;
  int isSavedCalls = 0;
  int addCalls = 0;
  int removeCalls = 0;

  @override
  Future<Result<bool>> isSaved({
    required String targetType,
    required String targetId,
  }) async {
    isSavedCalls += 1;
    return Result.success(initialSaved);
  }

  @override
  Future<Result<SavedItemModel>> addSavedItem({
    required String targetType,
    required String targetId,
  }) async {
    addCalls += 1;
    initialSaved = true;
    return Result.success(
      SavedItemModel(
        id: 'saved-$targetType-$targetId',
        userId: 'user-1',
        targetType: targetType == 'for_sale'
            ? TargetType.forSale
            : TargetType.auction,
        targetId: targetId,
        intentType: targetType == 'for_sale'
            ? IntentType.bookmark
            : IntentType.watch,
        createdAt: DateTime.utc(2026, 1, 1),
      ),
    );
  }

  @override
  Future<Result<void>> removeSavedItem({
    required String targetType,
    required String targetId,
  }) async {
    removeCalls += 1;
    initialSaved = false;
    return Result.success(null);
  }
}

class _FakeNavigationHandler extends Fake implements NavigationHandler {
  String? lastUserId;
  int verificationCalls = 0;

  @override
  void navigateToUserProfile(String userId) {
    lastUserId = userId;
  }

  @override
  void navigateToUserVerification() => verificationCalls++;
}

/// Fake order port for the CTA preflight. Other members are never exercised by
/// this harness; `noSuchMethod` keeps the fake focused on the preflight.
class _FakePreflightOrderRepository implements OrderRepository {
  _FakePreflightOrderRepository(this._handler);

  final Future<Result<PurchasePreflightResult>> Function(
    PurchasePreflightParams params,
  )
  _handler;

  int calls = 0;
  PurchasePreflightParams? lastParams;

  @override
  Future<Result<PurchasePreflightResult>> purchasePreflight(
    PurchasePreflightParams params,
  ) {
    calls++;
    lastParams = params;
    return _handler(params);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

AuthUser _authUser({required String id}) {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: id,
    createdAt: now,
    updatedAt: now,
    email: '$id@example.com',
    username: id,
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    lifecycle: ContentLifecycle.active,
  );
}

ForSale _forSale({
  required String id,
  required String sellerId,
  CommerceViewerCapabilities? capabilities,
  List<MediaEntity> media = const [],
  bool isNegotiable = true,
  bool stockAvailable = true,
  ForSaleStatus status = ForSaleStatus.active,
  ContentLifecycle sellerTrustLifecycle = ContentLifecycle.active,
  String? publicOriginLine,
  ForSaleVisibility visibility = ForSaleVisibility.public,
}) {
  final now = DateTime.utc(2026, 1, 1);
  return ForSale(
    forSaleId: id,
    productId: 'product-1',
    title: 'Showa Koi 30cm',
    description: 'Premium showa',
    price: 1500000,
    stock: stockAvailable ? 1 : 0,
    inventoryModel: ForSaleInventoryModel.inventory,
    sellerId: sellerId,
    sellerUsername: 'seller_user',
    sellerFarmName: 'Acme Farm',
    sellerAvatar: null,
    publicOriginLine: publicOriginLine,
    publicMapLocation: publicOriginLine == null
        ? null
        : const MapLocation(
            label: 'Magelang',
            latitude: -7.8,
            longitude: 110.4,
          ),
    sellerUserLifecycle: ContentLifecycle.active,
    sellerTrustLifecycle: sellerTrustLifecycle,
    sellerTier: 'pro',
    viewerCapabilities: capabilities,
    media: media,
    status: status,
    visibility: visibility,
    isNegotiable: isNegotiable,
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

const _buyerCaps = CommerceViewerCapabilities(
  role: 'buyer',
  canManage: false,
  canEdit: false,
  canPromote: false,
  canChat: true,
  canNegotiate: true,
  canBuy: true,
  canBid: false,
  canBuyNow: false,
);

const _buyerNoNegotiationCaps = CommerceViewerCapabilities(
  role: 'buyer',
  canManage: false,
  canEdit: false,
  canPromote: false,
  canChat: true,
  canNegotiate: false,
  canBuy: true,
  canBid: false,
  canBuyNow: false,
);

/// Seller-trust inactive: the evaluator yields an all-false capability set
/// for the buyer, so the bar renders the explanatory inactive banner.
const _sellerInactiveCaps = CommerceViewerCapabilities(
  role: 'buyer',
  canManage: false,
  canEdit: false,
  canPromote: false,
  canChat: false,
  canNegotiate: false,
  canBuy: false,
  canBid: false,
  canBuyNow: false,
);

const _ownerCaps = CommerceViewerCapabilities(
  role: 'owner',
  canManage: true,
  canEdit: true,
  canPromote: true,
  canChat: false,
  canNegotiate: false,
  canBuy: false,
  canBid: false,
  canBuyNow: false,
);

List<MediaEntity> _detailMedia() {
  final now = DateTime.utc(2026, 1, 1);
  return [
    MediaEntity(
      id: 'forSale-media-1',
      originalUrl:
          'https://cdn.example.com/gallery/forSale-1.jpg?X-Amz-Signature=one',
      type: MediaType.image,
      createdAt: now,
    ),
    MediaEntity(
      id: 'forSale-media-2',
      originalUrl:
          'https://cdn.example.com/gallery/forSale-2.jpg?X-Amz-Signature=two',
      type: MediaType.image,
      createdAt: now,
    ),
  ];
}

Widget _wrap({
  required ForSale forSale,
  required AuthState authState,
  ThemeData? theme,
  _FakeNavigationHandler? navigationHandler,
  OrderRepository? orderRepository,
}) {
  return ProviderScope(
    overrides: [
      authControllerProvider.overrideWith(() => _FakeAuthController(authState)),
      savedItemRepositoryProvider.overrideWithValue(_FakeSavedItemRepository()),
      forSaleDetailProvider(
        forSale.forSaleId,
      ).overrideWith((ref) async => forSale),
      navigationHandlerProvider.overrideWithValue(
        navigationHandler ?? _FakeNavigationHandler(),
      ),
      followRepositoryProvider.overrideWithValue(_FakeFollowRepository()),
      if (orderRepository != null)
        orderRepositoryProvider.overrideWithValue(orderRepository),
    ],
    child: MaterialApp.router(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      theme: theme,
      routerConfig: GoRouter(
        initialLocation: '/',
        routes: [
          GoRoute(
            path: '/',
            builder: (context, state) =>
                ForSaleDetailScreen(forSaleId: forSale.forSaleId),
          ),
          GoRoute(
            path: '/checkout/:id',
            builder: (context, state) => const Scaffold(body: Text('CHECKOUT')),
          ),
          GoRoute(
            path: '/report',
            builder: (context, state) => const Scaffold(
              body: Column(
                children: [Text('Reporting For Sale'), Text('Submit Report')],
              ),
            ),
          ),
        ],
      ),
    ),
  );
}

bool _iconActionEnabled(WidgetTester tester, String label) {
  final Finder ancestors = find.ancestor(
    of: find.text(label),
    matching: find.byType(Semantics),
  );
  for (final Element element in ancestors.evaluate()) {
    final Semantics widget = element.widget as Semantics;
    if (widget.properties.button == true) {
      return widget.properties.enabled ?? true;
    }
  }
  fail('No button Semantics ancestor found for "$label"');
}

void main() {
  testWidgets('private detail shows visibility badge with lock', (
    tester,
  ) async {
    final forSale = _forSale(
      id: 'forSale-private-visibility',
      sellerId: 'seller-1',
      visibility: ForSaleVisibility.private,
    );
    await tester.pumpWidget(
      _wrap(forSale: forSale, authState: const AuthStateUnauthenticated()),
    );
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(find.byIcon(Icons.lock_outline), 300);

    expect(find.byType(Text), findsWidgets);
    expect(find.byIcon(Icons.lock_outline), findsOneWidget);
    expect(find.byIcon(Icons.lock_outline), findsOneWidget);
  });

  testWidgets('public detail has no visibility badge or empty container', (
    tester,
  ) async {
    final forSale = _forSale(
      id: 'forSale-public-visibility',
      sellerId: 'seller-1',
      visibility: ForSaleVisibility.public,
    );
    await tester.pumpWidget(
      _wrap(forSale: forSale, authState: const AuthStateUnauthenticated()),
    );
    await tester.pumpAndSettle();

    expect(find.text('Privat'), findsNothing);
    expect(find.text('Public'), findsNothing);
    expect(find.byIcon(Icons.lock_outline), findsNothing);
  });

  testWidgets(
    'identity change refetches the detail and enables guest CTA for the buyer',
    (tester) async {
      final auth = _FakeAuthController(const AuthStateUnauthenticated());
      var useBuyerCaps = false;
      var fetches = 0;
      final guestSale = _forSale(
        id: 'forSale-auth-transition',
        sellerId: 'seller-1',
        capabilities: const CommerceViewerCapabilities.guest(),
      );
      final buyerSale = _forSale(
        id: 'forSale-auth-transition',
        sellerId: 'seller-1',
        capabilities: _buyerCaps,
      );

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            authControllerProvider.overrideWith(() => auth),
            savedItemRepositoryProvider.overrideWithValue(
              _FakeSavedItemRepository(),
            ),
            forSaleDetailProvider(guestSale.forSaleId).overrideWith((
              ref,
            ) async {
              fetches += 1;
              return useBuyerCaps ? buyerSale : guestSale;
            }),
            navigationHandlerProvider.overrideWithValue(
              _FakeNavigationHandler(),
            ),
            followRepositoryProvider.overrideWithValue(_FakeFollowRepository()),
          ],
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: ForSaleDetailScreen(forSaleId: guestSale.forSaleId),
          ),
        ),
      );
      await tester.pump();
      expect(fetches, 1);
      expect(find.byType(BottomActionBar), findsOneWidget);
      expect(_iconActionEnabled(tester, 'Chat'), isFalse);
      expect(
        tester
            .widget<ElevatedButton>(
              find.widgetWithText(ElevatedButton, 'Beli Sekarang'),
            )
            .onPressed,
        isNull,
      );

      useBuyerCaps = true;
      auth.update(
        AuthState.authenticated(_authUser(id: 'buyer-1'), emailVerified: true),
      );
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));

      expect(fetches, 2);
      expect(find.byType(ForSaleDetailScreen), findsOneWidget);
      expect(find.text('Chat'), findsOneWidget);
      expect(find.text('Tawar'), findsOneWidget);
      expect(find.text('Beli Sekarang'), findsOneWidget);
      expect(_iconActionEnabled(tester, 'Chat'), isTrue);
      expect(
        tester
            .widget<ElevatedButton>(
              find.widgetWithText(ElevatedButton, 'Beli Sekarang'),
            )
            .onPressed,
        isNotNull,
      );
    },
  );

  testWidgets(
    'authenticated → guest → another account refetches the viewer detail',
    (tester) async {
      final auth = _FakeAuthController(
        AuthState.authenticated(_authUser(id: 'buyer-a'), emailVerified: true),
      );
      var caps = _buyerCaps;
      var fetches = 0;
      final sale = _forSale(
        id: 'forSale-identity-switch',
        sellerId: 'seller-1',
        capabilities: _buyerCaps,
      );

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            authControllerProvider.overrideWith(() => auth),
            savedItemRepositoryProvider.overrideWithValue(
              _FakeSavedItemRepository(),
            ),
            forSaleDetailProvider(sale.forSaleId).overrideWith((ref) async {
              fetches += 1;
              return _forSale(
                id: sale.forSaleId,
                sellerId: sale.sellerId,
                capabilities: caps,
              );
            }),
            navigationHandlerProvider.overrideWithValue(
              _FakeNavigationHandler(),
            ),
            followRepositoryProvider.overrideWithValue(_FakeFollowRepository()),
          ],
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: ForSaleDetailScreen(forSaleId: sale.forSaleId),
          ),
        ),
      );
      await tester.pump();
      expect(fetches, 1);
      expect(_iconActionEnabled(tester, 'Chat'), isTrue);

      caps = const CommerceViewerCapabilities.guest();
      auth.update(const AuthState.unauthenticated());
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));
      expect(fetches, 2);
      expect(_iconActionEnabled(tester, 'Chat'), isFalse);

      caps = _buyerCaps;
      auth.update(
        AuthState.authenticated(_authUser(id: 'buyer-b'), emailVerified: true),
      );
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));
      expect(fetches, 3);
      expect(_iconActionEnabled(tester, 'Chat'), isTrue);
    },
  );

  testWidgets(
    'mounted detail rebuilds CTA after capabilities become complete',
    (tester) async {
      final forSale = _forSale(
        id: 'forSale-capability-transition',
        sellerId: 'seller-1',
        capabilities: null,
      );
      var fetches = 0;
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(
              AuthState.authenticated(
                _authUser(id: 'buyer-1'),
                emailVerified: true,
              ),
            ),
          ),
          savedItemRepositoryProvider.overrideWithValue(
            _FakeSavedItemRepository(),
          ),
          forSaleDetailProvider(forSale.forSaleId).overrideWith((ref) async {
            fetches += 1;
            return fetches == 1
                ? forSale
                : forSale.copyWith(viewerCapabilities: _buyerCaps);
          }),
          navigationHandlerProvider.overrideWithValue(_FakeNavigationHandler()),
          followRepositoryProvider.overrideWithValue(_FakeFollowRepository()),
        ],
      );
      addTearDown(container.dispose);

      await tester.pumpWidget(
        UncontrolledProviderScope(
          container: container,
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: ForSaleDetailScreen(forSaleId: forSale.forSaleId),
          ),
        ),
      );
      await tester.pump();
      expect(find.byType(ForSaleDetailScreen), findsOneWidget);
      expect(find.byType(BottomActionBar), findsOneWidget);
      expect(find.text('Chat'), findsOneWidget);
      expect(find.text('Tawar'), findsOneWidget);
      expect(find.text('Beli Sekarang'), findsOneWidget);
      expect(_iconActionEnabled(tester, 'Chat'), isFalse);
      expect(
        tester
            .widget<ElevatedButton>(
              find.widgetWithText(ElevatedButton, 'Beli Sekarang'),
            )
            .onPressed,
        isNull,
      );
      expect(fetches, 1);

      container.invalidate(forSaleDetailProvider(forSale.forSaleId));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));

      expect(fetches, 2);
      expect(find.byType(ForSaleDetailScreen), findsOneWidget);
      expect(find.text('Chat'), findsOneWidget);
      expect(find.text('Tawar'), findsOneWidget);
      expect(find.text('Beli Sekarang'), findsOneWidget);
      expect(_iconActionEnabled(tester, 'Chat'), isTrue);
      expect(
        tester
            .widget<ElevatedButton>(
              find.widgetWithText(ElevatedButton, 'Beli Sekarang'),
            )
            .onPressed,
        isNotNull,
      );
    },
  );

  testWidgets(
    'buyer detail renders capability-driven action bar (Chat/Nego/Buy Now)',
    (tester) async {
      await tester.binding.setSurfaceSize(const Size(320, 760));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      final forSale = _forSale(
        id: 'forSale-1',
        sellerId: 'seller-1',
        capabilities: _buyerCaps,
        media: _detailMedia(),
        publicOriginLine: 'Magelang, Jawa Tengah',
      );

      await tester.pumpWidget(
        _wrap(
          forSale: forSale,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-1'),
            emailVerified: true,
          ),
        ),
      );
      // Media renders through AppImage → CachedNetworkImage whose shimmer
      // animates until the cache-manager file IO completes (real async, not
      // drivable by fake-async pumpAndSettle). Bounded pumps are sufficient
      // for layout/assertions; the carousel itself is exercised in the
      // media-refresh test below.
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      // The visibility badge adds a real detail row. Scroll the content to
      // the price section before asserting its negotiable badge; the fixed
      // buyer action bar remains visible at this narrow viewport.
      await tester.drag(find.byType(CustomScrollView), const Offset(0, -180));
      await tester.pump();

      expect(find.text('Detail For Sale'), findsOneWidget);
      expect(find.text('Chat'), findsOneWidget);
      expect(find.text('Nego'), findsOneWidget);
      expect(find.text('Tawar'), findsOneWidget);
      expect(find.text('Beli Sekarang'), findsOneWidget);
      expect(
        find.ancestor(of: find.text('Nego'), matching: find.byType(Row)),
        findsWidgets,
      );
      final priceRows = tester.widgetList<Row>(
        find.ancestor(of: find.text('Nego'), matching: find.byType(Row)),
      );
      expect(priceRows, isNotEmpty);
      expect(find.text('Penjual tidak aktif'), findsNothing);
      expect(find.text('@seller_user', skipOffstage: false), findsOneWidget);
      expect(find.text('Acme Farm', skipOffstage: false), findsOneWidget);
      // Buyer-facing shipping origin of the For Sale, straight from the detail
      // wire — the buyer must be able to see where the goods ship from.
      expect(
        find.text('Magelang, Jawa Tengah', skipOffstage: false),
        findsOneWidget,
      );
      expect(
        find.byIcon(Icons.map_outlined, skipOffstage: false),
        findsOneWidget,
      );
      expect(find.byType(PageView), findsOneWidget);
      // Section cards below the first viewport are mounted but laid out
      // lazily — assert against the full element tree.
      expect(
        find.text('Estimasi siap kirim: 1–3 hari', skipOffstage: false),
        findsOneWidget,
      );
      expect(
        tester
            .getTopLeft(find.text(forSale.description, skipOffstage: false))
            .dy,
        lessThan(
          tester
              .getTopLeft(
                find.text('Estimasi siap kirim: 1–3 hari', skipOffstage: false),
              )
              .dy,
        ),
      );
      expect(
        find.text('Berdasarkan pernyataan seller', skipOffstage: false),
        findsNothing,
      );
      // NO REGRESS: the preparation-note concept is purged end-to-end; no note
      // copy may be rendered from any payload (even a smuggle attempt).
      expect(
        find.textContaining('Packing aman sebelum kirim', skipOffstage: false),
        findsNothing,
      );
      expect(
        find.text(forSale.description, skipOffstage: false),
        findsOneWidget,
      );
      expect(find.byIcon(Icons.more_vert), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'initial Nego CTA opens the offer sheet with the For Sale price',
    (tester) async {
      await tester.binding.setSurfaceSize(const Size(400, 900));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      final forSale = _forSale(
        id: 'forSale-nego-price',
        sellerId: 'seller-1',
        capabilities: _buyerCaps,
        media: _detailMedia(),
      );

      await tester.pumpWidget(
        _wrap(
          forSale: forSale,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-1'),
            emailVerified: true,
          ),
        ),
      );
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));

      await tester.tap(find.text('Tawar'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));

      final price = tester.widget<Text>(
        find.byKey(const Key('negotiation_sheet_for_sale_price')),
      );
      expect(price.data, 'Rp 1.500.000');
      expect(find.text('Harga For Sale saat ini'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('For Sale without a resolved origin hides the line', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(320, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final forSale = _forSale(
      id: 'forSale-no-origin',
      sellerId: 'seller-1',
      capabilities: _buyerCaps,
      media: _detailMedia(),
    );

    await tester.pumpWidget(
      _wrap(
        forSale: forSale,
        authState: AuthState.authenticated(
          _authUser(id: 'buyer-1'),
          emailVerified: true,
        ),
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    // Missing truth is HIDDEN, never fabricated — no origin line, no icon.
    expect(
      find.byIcon(Icons.location_on_outlined, skipOffstage: false),
      findsNothing,
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('seller identity tap navigates by durable seller id', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(320, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final nav = _FakeNavigationHandler();
    final forSale = _forSale(
      id: 'forSale-nav',
      sellerId: 'seller-nav-1',
      capabilities: _buyerCaps,
      media: _detailMedia(),
    );

    await tester.pumpWidget(
      _wrap(
        forSale: forSale,
        authState: AuthState.authenticated(
          _authUser(id: 'buyer-nav'),
          emailVerified: true,
        ),
        navigationHandler: nav,
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    expect(find.text('@seller_user', skipOffstage: false), findsOneWidget);

    // The seller card sits below the fold — scroll it into the viewport
    // before tapping (the identity assert above resolves from the full tree).
    await tester.ensureVisible(find.text('@seller_user', skipOffstage: false));
    await tester.pump();
    await tester.tap(find.text('@seller_user'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    expect(nav.lastUserId, 'seller-nav-1');
    expect(nav.lastUserId, isNot('seller_user'));
    expect(nav.lastUserId, isNot(contains('@')));
  });

  testWidgets('buyer without negotiation capability sees Chat + Buy Now only', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(320, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final forSale = _forSale(
      id: 'forSale-no-nego',
      sellerId: 'seller-no-nego',
      capabilities: _buyerNoNegotiationCaps,
      isNegotiable: false,
    );

    await tester.pumpWidget(
      _wrap(
        forSale: forSale,
        authState: AuthState.authenticated(
          _authUser(id: 'buyer-no-nego'),
          emailVerified: true,
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Chat'), findsOneWidget);
    expect(find.text('Beli Sekarang'), findsOneWidget);
    expect(find.text('Nego'), findsNothing);
    expect(find.text('Penjual tidak aktif'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('seller-trust inactive keeps commerce CTA visible but disabled', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(320, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final forSale = _forSale(
      id: 'forSale-inactive',
      sellerId: 'seller-inactive',
      capabilities: _sellerInactiveCaps,
      sellerTrustLifecycle: ContentLifecycle.unavailable,
    );

    await tester.pumpWidget(
      _wrap(
        forSale: forSale,
        authState: AuthState.authenticated(
          _authUser(id: 'buyer-inactive'),
          emailVerified: true,
        ),
      ),
    );
    await tester.pumpAndSettle();

    // RESTRICTION = disabled, never hidden. The seller-trust axis still owns
    // the explanation; the CTA remains visible with the backend's all-false
    // capabilities.
    expect(find.text('Penjual tidak aktif'), findsNothing);
    expect(
      find.text('Transaksi baru tidak tersedia untuk seller ini.'),
      findsNothing,
    );
    expect(find.text('Chat'), findsOneWidget);
    expect(find.text('Tawar'), findsOneWidget);
    expect(find.text('Beli Sekarang'), findsOneWidget);
    expect(_iconActionEnabled(tester, 'Chat'), isFalse);
    expect(_iconActionEnabled(tester, 'Tawar'), isFalse);
    expect(
      tester
          .widget<ElevatedButton>(
            find.widgetWithText(ElevatedButton, 'Beli Sekarang'),
          )
          .onPressed,
      isNull,
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets(
    'all-false capabilities with ACTIVE seller trust never show the banner',
    (tester) async {
      await tester.binding.setSurfaceSize(const Size(320, 640));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      // NEGATIVE PROOF: an all-false capability set also occurs when the
      // viewer identity never reached the backend. It must NOT be presented
      // as "Penjual tidak aktif" — the seller-trust axis alone owns that label.
      final forSale = _forSale(
        id: 'forSale-caps-only',
        sellerId: 'seller-caps-only',
        capabilities: _sellerInactiveCaps,
        sellerTrustLifecycle: ContentLifecycle.active,
      );

      await tester.pumpWidget(
        _wrap(
          forSale: forSale,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-caps-only'),
            emailVerified: true,
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Penjual tidak aktif'), findsNothing);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('owner detail hides buyer action bar and report action', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(360, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final forSale = _forSale(
      id: 'forSale-owner',
      sellerId: 'seller-owner',
      capabilities: _ownerCaps,
      isNegotiable: false,
    );

    await tester.pumpWidget(
      _wrap(
        forSale: forSale,
        authState: AuthState.authenticated(
          _authUser(id: 'seller-owner'),
          emailVerified: true,
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Chat'), findsNothing);
    expect(find.text('Nego'), findsNothing);
    expect(find.text('Beli Sekarang'), findsNothing);
    expect(find.text('Penjual tidak aktif'), findsNothing);
    // Owner still has share; report (more) is hidden for owners.
    expect(find.byTooltip('Bagikan'), findsOneWidget);
    expect(find.byIcon(Icons.more_vert), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('guest sees applicable CTA visible and disabled', (tester) async {
    await tester.binding.setSurfaceSize(const Size(320, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final forSale = _forSale(
      id: 'forSale-guest',
      sellerId: 'seller-guest',
      capabilities: const CommerceViewerCapabilities.guest(),
      media: _detailMedia(),
    );

    await tester.pumpWidget(
      _wrap(forSale: forSale, authState: const AuthState.unauthenticated()),
    );
    // Bounded pumps: media shimmer never settles under fake async.
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    expect(find.byType(BottomActionBar), findsOneWidget);
    expect(find.text('Chat'), findsOneWidget);
    expect(find.text('Tawar'), findsOneWidget);
    expect(find.text('Beli Sekarang'), findsOneWidget);
    expect(_iconActionEnabled(tester, 'Chat'), isFalse);
    expect(_iconActionEnabled(tester, 'Tawar'), isFalse);
    expect(
      tester
          .widget<ElevatedButton>(
            find.widgetWithText(ElevatedButton, 'Beli Sekarang'),
          )
          .onPressed,
      isNull,
    );
    // Slot law: a non-null bar is a real bar, never a zero-height stand-in.
    expect(
      tester.widget<Scaffold>(find.byType(Scaffold)).bottomNavigationBar,
      isNotNull,
    );

    // Disabled CTA must not reach a mutation surface.
    await tester.tap(find.text('Chat'));
    await tester.tap(find.text('Tawar'));
    await tester.tap(find.text('Beli Sekarang'));
    await tester.pump();
    expect(find.text('Negosiasi Harga'), findsNothing);
    expect(find.text('CHECKOUT'), findsNothing);
    expect(find.byType(ForSaleDetailScreen), findsOneWidget);

    expect(find.text('@seller_user', skipOffstage: false), findsOneWidget);
    expect(find.text('Acme Farm', skipOffstage: false), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('guest on a non-negotiable listing sees no Tawar CTA', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(320, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final forSale = _forSale(
      id: 'forSale-guest-no-nego',
      sellerId: 'seller-guest',
      capabilities: const CommerceViewerCapabilities.guest(),
      isNegotiable: false,
      media: _detailMedia(),
    );

    await tester.pumpWidget(
      _wrap(forSale: forSale, authState: const AuthState.unauthenticated()),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    expect(find.text('Chat'), findsOneWidget);
    expect(find.text('Beli Sekarang'), findsOneWidget);
    expect(find.text('Tawar'), findsNothing);
    expect(_iconActionEnabled(tester, 'Chat'), isFalse);
    expect(
      tester
          .widget<ElevatedButton>(
            find.widgetWithText(ElevatedButton, 'Beli Sekarang'),
          )
          .onPressed,
      isNull,
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets(
    'guest on an unavailable listing keeps Chat and hides Buy/Tawar',
    (tester) async {
      final cases = <({String id, ForSaleStatus status, bool inStock})>[
        (
          id: 'forSale-guest-out-of-stock',
          status: ForSaleStatus.active,
          inStock: false,
        ),
        (id: 'forSale-guest-sold', status: ForSaleStatus.sold, inStock: true),
      ];

      for (final testCase in cases) {
        await tester.binding.setSurfaceSize(const Size(320, 640));
        addTearDown(() => tester.binding.setSurfaceSize(null));

        final forSale = _forSale(
          id: testCase.id,
          sellerId: 'seller-guest',
          capabilities: const CommerceViewerCapabilities.guest(),
          status: testCase.status,
          stockAvailable: testCase.inStock,
          media: _detailMedia(),
        );

        await tester.pumpWidget(
          KeyedSubtree(
            key: ValueKey(testCase.id),
            child: _wrap(
              forSale: forSale,
              authState: const AuthState.unauthenticated(),
            ),
          ),
        );
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 400));

        expect(find.text('Chat'), findsOneWidget);
        expect(find.text('Tawar'), findsNothing);
        expect(find.text('Beli Sekarang'), findsNothing);
        expect(_iconActionEnabled(tester, 'Chat'), isFalse);
        expect(tester.takeException(), isNull);
      }
    },
  );

  testWidgets('missing capabilities keep CTA visible and disabled', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(320, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final forSale = _forSale(
      id: 'forSale-caps-missing',
      sellerId: 'seller-1',
      capabilities: null,
      media: _detailMedia(),
    );

    await tester.pumpWidget(
      _wrap(
        forSale: forSale,
        authState: AuthState.authenticated(
          _authUser(id: 'buyer-1'),
          emailVerified: true,
        ),
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    expect(find.text('Chat'), findsOneWidget);
    expect(find.text('Tawar'), findsOneWidget);
    expect(find.text('Beli Sekarang'), findsOneWidget);
    expect(_iconActionEnabled(tester, 'Chat'), isFalse);
    expect(_iconActionEnabled(tester, 'Tawar'), isFalse);
    expect(
      tester
          .widget<ElevatedButton>(
            find.widgetWithText(ElevatedButton, 'Beli Sekarang'),
          )
          .onPressed,
      isNull,
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('terminal For Sale hides Save and commerce Share', (
    tester,
  ) async {
    for (final status in [ForSaleStatus.sold, ForSaleStatus.withdrawn]) {
      final forSale = _forSale(
        id: 'terminal-${status.name}',
        sellerId: 'seller-terminal',
        status: status,
        capabilities: _buyerNoNegotiationCaps,
      );
      await tester.pumpWidget(
        KeyedSubtree(
          key: ValueKey('terminal-${status.name}'),
          child: _wrap(
            forSale: forSale,
            authState: AuthState.authenticated(
              _authUser(id: 'buyer-terminal'),
              emailVerified: true,
            ),
          ),
        ),
      );
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));
      expect(find.byTooltip('Bagikan'), findsNothing);
      expect(find.byIcon(Icons.bookmark_border), findsNothing);
      expect(find.byIcon(Icons.bookmark), findsNothing);
    }
  });

  testWidgets('Nego opens the offer sheet ON detail — no chat navigation', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(360, 740));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final forSale = _forSale(
      id: 'forSale-nego-sheet',
      sellerId: 'seller-nego-sheet',
      capabilities: _buyerCaps,
    );

    await tester.pumpWidget(
      _wrap(
        forSale: forSale,
        authState: AuthState.authenticated(
          _authUser(id: 'buyer-nego-sheet'),
          emailVerified: true,
        ),
      ),
    );
    // Bounded pumps: media shimmer never settles under fake async.
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    await tester.tap(find.text('Tawar'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    // The offer input opens on the detail surface — no navigation to chat,
    // no silently auto-sent product card (autoOpenNegotiation is purged).
    expect(find.text('Negosiasi Harga'), findsOneWidget);
    expect(find.text('Masukkan harga tawaran Anda'), findsOneWidget);
    expect(find.text('Kirim Penawaran'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('Buy Now KYC preflight blocks checkout and shows the dialog', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(360, 740));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final navigation = _FakeNavigationHandler();
    final repo = _FakePreflightOrderRepository(
      (_) async => Result.success(
        const PurchasePreflightResult(kycRequired: true, decision: 'required'),
      ),
    );
    final forSale = _forSale(
      id: 'forSale-kyc-required',
      sellerId: 'seller-kyc',
      capabilities: _buyerNoNegotiationCaps,
    );

    await tester.pumpWidget(
      _wrap(
        forSale: forSale,
        authState: AuthState.authenticated(
          _authUser(id: 'buyer-kyc'),
          emailVerified: true,
        ),
        navigationHandler: navigation,
        orderRepository: repo,
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    await tester.tap(find.text('Beli Sekarang'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));

    expect(repo.calls, 1);
    expect(repo.lastParams?.sourceType, 'for_sale');
    expect(repo.lastParams?.sourceId, forSale.forSaleId);
    expect(find.text('Verifikasi Identitas Diperlukan'), findsOneWidget);
    expect(
      find.text(
        'Demi keamanan transaksi di HiShumi, verifikasi identitas diperlukan saat akumulasi pembelian Anda mencapai Rp1.000.000.\n\nSilakan verifikasi identitas Anda. Setelah disetujui, Anda dapat melanjutkan pembelian.',
      ),
      findsOneWidget,
    );
    expect(find.text('CHECKOUT'), findsNothing);
    expect(navigation.verificationCalls, 0);

    await tester.tap(find.text('Buka Verifikasi Identitas'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    expect(navigation.verificationCalls, 1);
    expect(find.text('CHECKOUT'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('Buy Now KYC cancel does not start checkout', (tester) async {
    await tester.binding.setSurfaceSize(const Size(360, 740));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final navigation = _FakeNavigationHandler();
    final repo = _FakePreflightOrderRepository(
      (_) async => Result.success(
        const PurchasePreflightResult(kycRequired: true, decision: 'required'),
      ),
    );
    final forSale = _forSale(
      id: 'forSale-kyc-cancel',
      sellerId: 'seller-kyc',
      capabilities: _buyerNoNegotiationCaps,
    );

    await tester.pumpWidget(
      _wrap(
        forSale: forSale,
        authState: AuthState.authenticated(
          _authUser(id: 'buyer-kyc'),
          emailVerified: true,
        ),
        navigationHandler: navigation,
        orderRepository: repo,
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    await tester.tap(find.text('Beli Sekarang'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));
    await tester.tap(find.text('Batal'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    expect(find.text('CHECKOUT'), findsNothing);
    expect(navigation.verificationCalls, 0);
  });

  testWidgets('Buy Now preflight network failure is not KYC and continues', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(360, 740));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final repo = _FakePreflightOrderRepository(
      (_) async => Result.error('NETWORK_ERROR', code: 'NETWORK_ERROR'),
    );
    final forSale = _forSale(
      id: 'forSale-preflight-network',
      sellerId: 'seller-net',
      capabilities: _buyerNoNegotiationCaps,
    );

    await tester.pumpWidget(
      _wrap(
        forSale: forSale,
        authState: AuthState.authenticated(
          _authUser(id: 'buyer-net'),
          emailVerified: true,
        ),
        orderRepository: repo,
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    await tester.tap(find.text('Beli Sekarang'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 600));

    expect(find.text('Verifikasi Identitas Diperlukan'), findsNothing);
    expect(find.text('CHECKOUT'), findsOneWidget);
  });

  testWidgets('repeated Buy Now taps issue exactly one preflight', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(360, 740));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final gate = Completer<Result<PurchasePreflightResult>>();
    final repo = _FakePreflightOrderRepository((_) => gate.future);
    final forSale = _forSale(
      id: 'forSale-preflight-repeat',
      sellerId: 'seller-repeat',
      capabilities: _buyerNoNegotiationCaps,
    );

    await tester.pumpWidget(
      _wrap(
        forSale: forSale,
        authState: AuthState.authenticated(
          _authUser(id: 'buyer-repeat'),
          emailVerified: true,
        ),
        orderRepository: repo,
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));

    await tester.tap(find.text('Beli Sekarang'));
    await tester.tap(find.text('Beli Sekarang'));
    await tester.pump();

    expect(repo.calls, 1);

    gate.complete(
      Result.success(
        const PurchasePreflightResult(kycRequired: true, decision: 'required'),
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));
    expect(find.text('Verifikasi Identitas Diperlukan'), findsOneWidget);
  });

  testWidgets('report flow opens the full-screen submission for non-owners', (
    tester,
  ) async {
    // The report form is a full screen; give it a tall surface so the reason
    // selector + description fit without overflow.
    await tester.binding.setSurfaceSize(const Size(600, 2200));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    final forSale = _forSale(
      id: 'forSale-report',
      sellerId: 'seller-report',
      capabilities: _buyerNoNegotiationCaps,
    );

    await tester.pumpWidget(
      _wrap(
        forSale: forSale,
        authState: AuthState.authenticated(
          _authUser(id: 'buyer-report'),
          emailVerified: true,
        ),
      ),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byIcon(Icons.more_vert));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Laporkan'));
    await tester.pumpAndSettle();

    // Full-screen report form (owner decision: substantial forms belong on a
    // full screen, not in a bottom sheet).
    expect(find.text('Reporting For Sale'), findsOneWidget);
    expect(find.text('Submit Report'), findsOneWidget);
  });
}
