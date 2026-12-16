import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/config/seller_upgrade_config_entity.dart';
import 'package:hishumi/core/config/seller_upgrade_config_provider.dart'
    as upgrade_config;
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/transaction/order/order.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart'
    show shippingNotifierProvider;
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/shipping_notifier.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/shipping_state.dart';
import 'package:hishumi/domains/finance/transaction/payment/data/remote/payment_remote_datasource.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/providers/payment_providers.dart'
    show paymentRemoteDatasourceProvider;
import 'package:hishumi/domains/user/identity/authentication/data/auth_providers.dart'
    as auth_data;
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/seller_tier.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/user_profile_patch.dart';
import 'package:hishumi/domains/user/identity/verification/verification.dart';
import 'package:hishumi/domains/user/preference/seller/data/dto/seller_dto.dart';
import 'package:hishumi/domains/user/preference/seller/data/remote/seller_remote_datasource.dart';
import 'package:hishumi/domains/user/preference/seller/data/seller_providers.dart'
    show sellerRemoteDatasourceProvider, sellerRepositoryProvider;
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_earnings.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_subscription.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_subscription_payment_methods.dart';
import 'package:hishumi/domains/user/preference/seller/domain/repositories/seller_repository.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/screens/seller_dashboard_screen.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/screens/seller_renewal_screen.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/screens/seller_upgrade_wizard_screen.dart';
import 'package:hishumi/domains/user/preference/seller/seller_di.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show addressRepositoryProvider;
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/domain/entities/profile_entity.dart'
    show FarmInfo, ProfileEntity, ProfileStats, UserVerificationInfo;
import 'package:hishumi/domains/user/profile/domain/repositories/i_address_repository.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart'
    show ProfileViewData, profileViewDataProvider;
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:mockito/mockito.dart';

/// Canonical navigation after first-time seller activation.
///
/// Business truth: a user who just became a seller lands on the Seller
/// Dashboard (`/seller/dashboard`, `SellerDashboardScreen`) â€” never on
/// Perpanjang, never back in the finished wizard. Navigation runs only
/// after `GET /users/me` confirms `hasMarketAuthority == true`; pending,
/// failed, or settled-but-not-active states never navigate.
const _sellerId = 'nav-seller';

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);

  AuthState _state;

  @override
  AuthState build() => _state;

  void update(AuthState nextState) {
    _state = nextState;
    state = nextState;
  }

  @override
  Future<void> forceRefreshAuthState() async {}
}

class _FakeAuthRepository implements IAuthRepository {
  @override
  Future<Result<UserProfilePatch>> updateProfile({
    String? photoUrl,
    String? phoneNumber,
    DateTime? phoneVerifiedAt,
    String? username,
    String? bio,
    String? coverPhotoUrl,
    String? instagramHandle,
    String? facebookHandle,
    String? tiktokHandle,
    String? twitterHandle,
  }) async {
    return Result.success(
      UserProfilePatch(username: username, bio: bio, phoneNumber: phoneNumber),
    );
  }

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeAddressRepository implements IAddressRepository {
  _FakeAddressRepository(this._addresses);

  final List<AddressEntity> _addresses;

  @override
  Future<Result<List<AddressEntity>>> getAddressesByUserId(
    String userId,
  ) async {
    return Result.success(_addresses);
  }

  @override
  Future<Result<AddressEntity?>> getPrimaryAddress(String userId) async {
    return Result.success(_addresses.where((a) => a.isPrimary).firstOrNull);
  }

  @override
  Future<Result<void>> addAddress(AddressEntity address) async {
    throw UnimplementedError();
  }

  @override
  Future<Result<void>> updateAddress(AddressEntity address) async {
    throw UnimplementedError();
  }

  @override
  Future<Result<void>> deleteAddress(String addressId) async {
    throw UnimplementedError();
  }

  @override
  Future<Result<void>> setPrimaryAddress(
    String addressId,
    String userId,
  ) async {
    throw UnimplementedError();
  }

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeSellerRemoteDatasource extends Mock
    implements SellerRemoteDatasource {
  int onboardingCalls = 0;
  int paymentCalls = 0;
  String paymentUrl = '';
  String? paymentId;
  String reportedStoreName = 'Koi Baru';

  @override
  Future<void> performOnboarding(
    String storeName, {
    String? storeImageUrl,
  }) async {
    onboardingCalls++;
  }

  @override
  Future<SellerSubscriptionPaymentMethodsDto>
  getSubscriptionPaymentMethods() async {
    return const SellerSubscriptionPaymentMethodsDto(
      principalAmount: 250000,
      currency: 'IDR',
      methods: [
        SellerSubscriptionPaymentMethodDto(
          methodCode: 'bca_va',
          displayName: 'BCA Virtual Account',
          serviceFeeAmount: 6250,
          grossAmount: 256250,
        ),
      ],
    );
  }

  @override
  Future<Map<String, dynamic>> initiateSubscriptionPayment({
    required String paymentMethodCode,
  }) async {
    paymentCalls++;
    return <String, dynamic>{
      'payment_url': paymentUrl,
      if (paymentId != null) 'payment_id': paymentId,
    };
  }

  @override
  Future<Map<String, dynamic>> getSellerProfile() async {
    return <String, dynamic>{
      'store_name': reportedStoreName,
      'store_image_url': null,
      'store_image_version': 0,
    };
  }

  @override
  Future<Map<String, dynamic>> updateSellerProfile({
    String? storeName,
    String? storeImageUrl,
    int? expectedStoreImageVersion,
  }) async {
    if (storeName != null) reportedStoreName = storeName;
    return <String, dynamic>{
      'store_name': reportedStoreName,
      'store_image_url': storeImageUrl,
      'store_image_version': 1,
    };
  }
}

class _FakeSellerRepository implements SellerRepository {
  _FakeSellerRepository({
    required SellerSubscription initialSubscription,
    this.paymentDatasource,
  }) : _subscription = initialSubscription;

  SellerSubscription _subscription;

  /// The wizard now reaches subscription-payment operations through the
  /// repository (single layering authority), so this fake delegates to the same
  /// datasource fake the assertions already count against.
  final _FakeSellerRemoteDatasource? paymentDatasource;

  void updateSubscription(SellerSubscription subscription) {
    _subscription = subscription;
  }

  @override
  Future<Result<SellerSubscription>> getSubscription(String sellerId) async {
    return Result.success(_subscription);
  }

  @override
  Future<SellerSubscriptionPaymentMethods>
  getSubscriptionPaymentMethods() async {
    final dto = await (paymentDatasource ?? _FakeSellerRemoteDatasource())
        .getSubscriptionPaymentMethods();
    return SellerSubscriptionPaymentMethods(
      principalAmount: dto.principalAmount,
      currency: dto.currency,
      methods: dto.methods
          .map(
            (m) => SellerSubscriptionPaymentMethod(
              methodCode: m.methodCode,
              displayName: m.displayName,
              serviceFeeAmount: m.serviceFeeAmount,
              grossAmount: m.grossAmount,
              feeDisclosure: m.feeDisclosure,
            ),
          )
          .toList(),
    );
  }

  @override
  Future<Map<String, dynamic>> initiateSubscriptionPayment({
    required String paymentMethodCode,
  }) {
    return (paymentDatasource ?? _FakeSellerRemoteDatasource())
        .initiateSubscriptionPayment(paymentMethodCode: paymentMethodCode);
  }

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeSellerRepositoryNoSubscription implements SellerRepository {
  _FakeSellerRepositoryNoSubscription({this.paymentDatasource});

  /// The wizard reaches subscription-payment operations through the repository,
  /// so this fake delegates to the datasource fake the flow scripts.
  final _FakeSellerRemoteDatasource? paymentDatasource;

  @override
  Future<Result<SellerSubscription>> getSubscription(String sellerId) async {
    return Result<SellerSubscription>.error('Not Found');
  }

  @override
  Future<SellerSubscriptionPaymentMethods>
  getSubscriptionPaymentMethods() async {
    final dto = await (paymentDatasource ?? _FakeSellerRemoteDatasource())
        .getSubscriptionPaymentMethods();
    return SellerSubscriptionPaymentMethods(
      principalAmount: dto.principalAmount,
      currency: dto.currency,
      methods: dto.methods
          .map(
            (m) => SellerSubscriptionPaymentMethod(
              methodCode: m.methodCode,
              displayName: m.displayName,
              serviceFeeAmount: m.serviceFeeAmount,
              grossAmount: m.grossAmount,
              feeDisclosure: m.feeDisclosure,
            ),
          )
          .toList(),
    );
  }

  @override
  Future<Map<String, dynamic>> initiateSubscriptionPayment({
    required String paymentMethodCode,
  }) {
    return (paymentDatasource ?? _FakeSellerRemoteDatasource())
        .initiateSubscriptionPayment(paymentMethodCode: paymentMethodCode);
  }

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakePaymentRemoteDatasource extends Mock
    implements PaymentRemoteDatasource {
  Result<Map<String, dynamic>> syncResult = Result<Map<String, dynamic>>.error(
    'no backend in widget tests',
  );
  int syncCalls = 0;

  @override
  Future<Result<Map<String, dynamic>>> syncPayment(String paymentId) async {
    syncCalls++;
    return syncResult;
  }
}

class _StaticUserVerificationNotifier extends UserVerificationNotifier {
  _StaticUserVerificationNotifier(this._state);

  final UserVerificationState _state;

  @override
  UserVerificationState build() => _state;

  @override
  Future<void> loadStatus({bool force = false}) async {}
}

class _StaticShippingNotifier extends ShippingNotifier {
  _StaticShippingNotifier(this._state);

  final ShippingSetupsListState _state;

  @override
  ShippingSetupsListState build() => _state;
}

AuthUser _sellerUser({
  required bool hasSellerProfile,
  required bool hasMarketAuthority,
  String? sellerSubscriptionStatus,
}) {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: _sellerId,
    createdAt: now,
    updatedAt: now,
    email: 'nav-seller@example.com',
    username: 'nav-seller',
    bio: 'Bio nav',
    phoneNumber: '+62111111111',
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: hasSellerProfile,
    sellerSubscriptionStatus:
        sellerSubscriptionStatus ?? (hasMarketAuthority ? 'active' : 'expired'),
    hasMarketAuthority: hasMarketAuthority,
    sellerTier: SellerTier.sellerElite,
    lifecycle: ContentLifecycle.active,
  );
}

SellerSubscription _subscriptionSnapshot({required DateTime expiryDate}) {
  final now = DateTime.utc(2026, 1, 1);
  return SellerSubscription(
    isActive: true,
    yearlyFee: 250000,
    startDate: now,
    expiryDate: expiryDate,
    status: SubscriptionStatus.active,
    paymentId: 'payment-nav',
    createdAt: now,
    lastRenewalDate: now,
  );
}

SellerEarnings _earnings() {
  return SellerEarnings(
    sellerId: _sellerId,
    lifetimeEarnings: 0,
    availableBalance: 0,
    withdrawalFeeAmount: 5000,
    totalWithdrawn: 0,
  );
}

ProfileEntity _profileFor(AuthUser user) {
  return ProfileEntity(
    id: 'profile-${user.id}',
    userId: user.id,
    joinedAt: DateTime.utc(2026, 1, 1),
    stats: const ProfileStats(followersCount: 0, followingCount: 0),
    verification: UserVerificationInfo.fromAuthUser(user),
    contactInfo: null,
    farmInfo: const FarmInfo(farmName: 'Koi Baru'),
  );
}

AddressEntity _senderAddress() {
  return AddressEntity(
    id: 'address-1',
    userId: _sellerId,
    nickname: 'Rumah',
    province: const Province(id: 'province-1', name: 'Jawa Barat'),
    city: const City(id: 'city-1', name: 'Bandung', provinceId: 'province-1'),
    district: const District(
      id: 'district-1',
      name: 'Coblong',
      cityId: 'city-1',
    ),
    village: const Village(
      id: 'village-1',
      name: 'Dago',
      districtId: 'district-1',
    ),
    streetAddress: 'Jl. Test No. 1',
    postalCode: '40135',
    isPrimary: true,
    createdAt: DateTime.utc(2026, 1, 1),
    updatedAt: DateTime.utc(2026, 1, 1),
  );
}

dynamic _overrides({
  required _FakeAuthController controller,
  required _FakeSellerRemoteDatasource sellerRemoteDatasource,
  required SellerRepository sellerRepository,
  required _FakePaymentRemoteDatasource paymentDatasource,
  required SellerSubscription dashboardSubscription,
}) {
  final profileUser = _sellerUser(
    hasSellerProfile: false,
    hasMarketAuthority: false,
    sellerSubscriptionStatus: 'none',
  );
  return [
    authControllerProvider.overrideWith(() => controller),
    auth_data.authRepositoryProvider.overrideWithValue(_FakeAuthRepository()),
    addressRepositoryProvider.overrideWithValue(
      _FakeAddressRepository([_senderAddress()]),
    ),
    sellerRemoteDatasourceProvider.overrideWithValue(sellerRemoteDatasource),
    sellerRepositoryProvider.overrideWithValue(sellerRepository),
    paymentRemoteDatasourceProvider.overrideWithValue(paymentDatasource),
    upgrade_config.sellerUpgradeConfigProvider.overrideWith(
      (ref) async => const SellerUpgradeConfigEntity(
        yearlyFee: 250000,
        durationDays: 365,
        isEnabled: true,
        renewalReminderDays: 30,
      ),
    ),
    profileViewDataProvider(_sellerId).overrideWithValue(
      AsyncData(ProfileViewData(user: profileUser, profile: _profileFor(profileUser))),
    ),
    // Real dashboard data surface: proves the destination authorizes with
    // the confirmed capability.
    userVerificationNotifierProvider.overrideWith(
      () => _StaticUserVerificationNotifier(
        const UserVerificationState.success(
          status: UserVerificationStatus.needsResubmission,
        ),
      ),
    ),
    shippingNotifierProvider.overrideWith(
      () => _StaticShippingNotifier(const ShippingSetupsListLoaded([])),
    ),
    sellerEarningsProvider(_sellerId).overrideWith((ref) async => _earnings()),
    watchSellerOrdersProvider(
      sellerId: _sellerId,
      status: OrderStatus.pending,
    ).overrideWith((ref) => Stream.value(<Order>[])),
    watchSellerOrdersProvider(
      sellerId: _sellerId,
      status: OrderStatus.paid,
    ).overrideWith((ref) => Stream.value(<Order>[])),
    sellerSubscriptionFutureProvider(
      _sellerId,
    ).overrideWith((ref) async => dashboardSubscription),
  ];
}

GoRouter _router({required String initialLocation}) {
  return GoRouter(
    initialLocation: initialLocation,
    routes: [
      GoRoute(
        path: '/home',
        builder: (context, state) => Scaffold(
          body: Center(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                ElevatedButton(
                  onPressed: () => context.push(RoutePaths.sellerUpgrade),
                  child: const Text('Open wizard'),
                ),
                ElevatedButton(
                  onPressed: () => context.push(RoutePaths.sellerRenewal),
                  child: const Text('Open renewal'),
                ),
                ElevatedButton(
                  onPressed: () => context.push(RoutePaths.sellerDashboard),
                  child: const Text('Seller dashboard from Home'),
                ),
              ],
            ),
          ),
        ),
      ),
      // Stand-in for a non-Home caller (Settings/notification shape): proves
      // the dashboard keeps the caller's stack beneath it on normal entry.
      GoRoute(
        path: '/settings',
        builder: (context, state) => Scaffold(
          body: Center(
            child: ElevatedButton(
              onPressed: () => context.push(RoutePaths.sellerDashboard),
              child: const Text('Seller dashboard from Settings'),
            ),
          ),
        ),
      ),
      GoRoute(
        path: RoutePaths.sellerUpgrade,
        builder: (context, state) => const SellerUpgradeWizardScreen(),
      ),
      GoRoute(
        path: RoutePaths.sellerRenewal,
        builder: (context, state) => const SellerRenewalScreen(),
      ),
      GoRoute(
        path: RoutePaths.sellerDashboard,
        builder: (context, state) => const SellerDashboardScreen(),
      ),
      GoRoute(
        path: RoutePaths.paymentWebview,
        builder: (context, state) =>
            const Scaffold(body: Text('Payment WebView')),
      ),
    ],
  );
}

/// Router location for the page hosting [finder]. Reads the nearest
/// GoRouterState (per-route truth) instead of the delegate's
/// currentConfiguration, which does not reflect `push` in this harness.
String _locationOf(WidgetTester tester, Finder finder) =>
    GoRouter.of(tester.element(finder)).state.uri.toString();

List<MethodCall> _mockUrlLauncher(TestWidgetsFlutterBinding binding) {
  const channel = MethodChannel('plugins.flutter.io/url_launcher');
  final calls = <MethodCall>[];
  binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (
    call,
  ) async {
    calls.add(call);
    return true;
  });
  return calls;
}

Future<void> _pumpRegistrationFlow(WidgetTester tester) async {
  await tester.tap(find.text('Lanjut Lengkapi Data'));
  await tester.pumpAndSettle();

  await tester.tap(find.text('Lanjut'));
  await tester.pumpAndSettle();

  await tester.tap(find.text('Lanjut'));
  await tester.pumpAndSettle();

  await tester.pump(const Duration(seconds: 5));
  await tester.pumpAndSettle();

  final checkbox = find.byType(Checkbox);
  await tester.ensureVisible(checkbox);
  await tester.tap(checkbox);
  await tester.pumpAndSettle();

  final paymentButton = find.text('Lanjut');
  await tester.ensureVisible(paymentButton);
  await tester.tap(paymentButton);
  await tester.pumpAndSettle();

  final methodSelector = find.text('Pilih metode pembayaran');
  await tester.ensureVisible(methodSelector);
  await tester.pumpAndSettle();
  await tester.tap(methodSelector);
  await tester.pumpAndSettle();
  await tester.tap(find.text('BCA Virtual Account'));
  await tester.pumpAndSettle();
}

Future<void> _returnFromPaymentWebView(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));
  expect(find.text('Payment WebView'), findsOneWidget);

  GoRouter.of(tester.element(find.text('Payment WebView'))).pop();
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));

  expect(find.text('Memproses pembayaran'), findsOneWidget);
}

Future<void> _selectRenewalMethod(WidgetTester tester) async {
  await tester.tap(find.text('Pilih metode pembayaran'));
  await tester.pumpAndSettle();
  await tester.tap(find.text('BCA Virtual Account'));
  await tester.pumpAndSettle();
}

AuthUser _freshSellerUser() => _sellerUser(
  hasSellerProfile: false,
  hasMarketAuthority: false,
  sellerSubscriptionStatus: 'none',
);

AuthUser _activatedSellerUser() => _sellerUser(
  hasSellerProfile: true,
  hasMarketAuthority: true,
  sellerSubscriptionStatus: 'active',
);

/// Pumps the app at [initialLocation] with [initialState] and the canonical
/// seller surfaces overridden. Returns the auth controller so a test can move
/// the session to the activated snapshot.
Future<_FakeAuthController> _pumpApp(
  WidgetTester tester, {
  required String initialLocation,
  required AuthState initialState,
}) async {
  final binding = TestWidgetsFlutterBinding.ensureInitialized();
  _mockUrlLauncher(binding);

  final controller = _FakeAuthController(initialState);
  final sellerRemoteDatasource = _FakeSellerRemoteDatasource()
    ..paymentUrl = 'https://example.com/pay'
    ..paymentId = 'payment-nav-1';
  final paymentDatasource = _FakePaymentRemoteDatasource()
    ..syncResult = Result<Map<String, dynamic>>.success({
      'settled': true,
      'status': 'settlement',
      'provider_state': 'settled',
      'mutated': true,
    });

  await tester.pumpWidget(
    ProviderScope(
      // A fresh container and subtree per pump: the consistency test activates
      // twice in one test body and must not reuse the previous session.
      key: UniqueKey(),
      overrides: _overrides(
        controller: controller,
        sellerRemoteDatasource: sellerRemoteDatasource,
        sellerRepository: _FakeSellerRepositoryNoSubscription(
          paymentDatasource: sellerRemoteDatasource,
        ),
        paymentDatasource: paymentDatasource,
        dashboardSubscription: _subscriptionSnapshot(
          expiryDate: DateTime.utc(2027, 1, 1),
        ),
      ),
      child: MaterialApp.router(
        routerConfig: _router(initialLocation: initialLocation),
        theme: ThemeData(useMaterial3: true),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
      ),
    ),
  );
  await tester.pumpAndSettle();
  return controller;
}

/// Runs the full first-activation flow and confirms capability, leaving the
/// app on the Seller Dashboard.
Future<_FakeAuthController> _activateSeller(WidgetTester tester) async {
  final controller = await _pumpApp(
    tester,
    initialLocation: RoutePaths.sellerUpgrade,
    initialState: AuthState.authenticated(
      _freshSellerUser(),
      emailVerified: true,
    ),
  );

  await _pumpRegistrationFlow(tester);
  await tester.tap(find.text('Bayar Sekarang'));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));
  await _returnFromPaymentWebView(tester);

  // Backend confirms capability: profile exists AND market authority.
  controller.update(
    AuthState.authenticated(_activatedSellerUser(), emailVerified: true),
  );
  await tester.pump(const Duration(seconds: 3));
  await tester.pumpAndSettle();
  return controller;
}

/// Final state required after Back from the post-activation dashboard.
void _expectHomeAfterBack(WidgetTester tester) {
  expect(find.text('Open wizard'), findsOneWidget);
  expect(_locationOf(tester, find.text('Open wizard')), RoutePaths.home);
  expect(find.text('Dashboard Penjual'), findsNothing);
  expect(find.text('Daftar Seller'), findsNothing);
  expect(find.text('Payment WebView'), findsNothing);
  expect(find.text('Memproses pembayaran'), findsNothing);
}

void main() {
  group('First-time activation navigates to the Seller Dashboard', () {
    testWidgets('lands on the dashboard with Home directly beneath it', (
      tester,
    ) async {
      await _activateSeller(tester);

      // The user ARRIVED at the canonical dashboard with capability live.
      expect(
        _locationOf(tester, find.text('Dashboard Penjual')),
        RoutePaths.sellerDashboard,
      );
      expect(find.text('Dashboard Penjual'), findsOneWidget);
      expect(find.text('Perpanjang Seller'), findsNothing);
      expect(find.text('Perpanjang Langganan'), findsNothing);
      expect(find.text('Memproses pembayaran'), findsNothing);

      // The dashboard is a normal pushed page: it can pop and the automatic
      // AppBar Back button is present.
      final dashboardCtx = tester.element(find.text('Dashboard Penjual'));
      expect(Navigator.of(dashboardCtx).canPop(), isTrue);
      expect(find.byType(BackButton), findsOneWidget);

      // Home is the page directly beneath the dashboard.
      final matches = GoRouter.of(
        dashboardCtx,
      ).routerDelegate.currentConfiguration.matches;
      expect(matches.length, 2);
      expect(matches.first.matchedLocation, RoutePaths.home);
    });

    testWidgets('AppBar Back returns to Home, not out of the app', (
      tester,
    ) async {
      await _activateSeller(tester);

      await tester.tap(find.byType(BackButton));
      await tester.pumpAndSettle();

      _expectHomeAfterBack(tester);
    });

    testWidgets('device Back returns to Home, not out of the app', (
      tester,
    ) async {
      await _activateSeller(tester);

      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();

      _expectHomeAfterBack(tester);
    });

    testWidgets('AppBar Back and device Back land on the same route', (
      tester,
    ) async {
      // AppBar Back.
      await _activateSeller(tester);
      await tester.tap(find.byType(BackButton));
      await tester.pumpAndSettle();
      final appBarLocation = _locationOf(tester, find.text('Open wizard'));
      _expectHomeAfterBack(tester);

      // Fresh activation, then device Back.
      await _activateSeller(tester);
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      final deviceLocation = _locationOf(tester, find.text('Open wizard'));

      expect(deviceLocation, appBarLocation);
      _expectHomeAfterBack(tester);
    });
  });

  group('Seller Dashboard keeps its caller context on normal entry', () {
    testWidgets('pushed from Home, Back returns Home', (tester) async {
      await _pumpApp(
        tester,
        initialLocation: RoutePaths.home,
        initialState: AuthState.authenticated(
          _activatedSellerUser(),
          emailVerified: true,
        ),
      );

      await tester.tap(find.text('Seller dashboard from Home'));
      await tester.pumpAndSettle();
      expect(find.text('Dashboard Penjual'), findsOneWidget);

      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();

      expect(find.text('Open wizard'), findsOneWidget);
      expect(_locationOf(tester, find.text('Open wizard')), RoutePaths.home);
      expect(find.text('Dashboard Penjual'), findsNothing);
    });

    testWidgets('pushed from another screen, Back returns to that screen', (
      tester,
    ) async {
      await _pumpApp(
        tester,
        initialLocation: '/settings',
        initialState: AuthState.authenticated(
          _activatedSellerUser(),
          emailVerified: true,
        ),
      );

      await tester.tap(find.text('Seller dashboard from Settings'));
      await tester.pumpAndSettle();
      expect(find.text('Dashboard Penjual'), findsOneWidget);

      await tester.tap(find.byType(BackButton));
      await tester.pumpAndSettle();

      expect(find.text('Seller dashboard from Settings'), findsOneWidget);
      expect(
        _locationOf(tester, find.text('Seller dashboard from Settings')),
        '/settings',
      );
      expect(find.text('Dashboard Penjual'), findsNothing);
    });
  });

  group('Settled without capability never navigates and never re-offers pay', () {
    testWidgets(
      'confirmation panel + explicit recheck, no fresh pay CTA, no dashboard',
      (tester) async {
        final binding = TestWidgetsFlutterBinding.ensureInitialized();
        _mockUrlLauncher(binding);

        final freshUser = _sellerUser(
          hasSellerProfile: false,
          hasMarketAuthority: false,
          sellerSubscriptionStatus: 'none',
        );
        final controller = _FakeAuthController(
          AuthState.authenticated(freshUser, emailVerified: true),
        );
        final sellerRemoteDatasource = _FakeSellerRemoteDatasource()
          ..paymentUrl = 'https://example.com/pay'
          ..paymentId = 'payment-nav-pending';
        // Gateway says settled, but the canonical snapshot NEVER gains
        // capability in this scenario (activation still pending backend-side).
        final paymentDatasource = _FakePaymentRemoteDatasource()
          ..syncResult = Result<Map<String, dynamic>>.success({
            'settled': true,
            'status': 'settlement',
            'provider_state': 'settled',
            'mutated': true,
          });
        final router = _router(initialLocation: RoutePaths.sellerUpgrade);
        await tester.pumpWidget(
          ProviderScope(
            overrides: _overrides(
              controller: controller,
              sellerRemoteDatasource: sellerRemoteDatasource,
              sellerRepository: _FakeSellerRepositoryNoSubscription(
                paymentDatasource: sellerRemoteDatasource,
              ),
              paymentDatasource: paymentDatasource,
              dashboardSubscription: _subscriptionSnapshot(
                expiryDate: DateTime.utc(2027, 1, 1),
              ),
            ),
            child: MaterialApp.router(
              routerConfig: router,
              theme: ThemeData(useMaterial3: true),
              localizationsDelegates: AppLocalizations.localizationsDelegates,
              supportedLocales: AppLocalizations.supportedLocales,
              locale: const Locale('id'),
            ),
          ),
        );
        await tester.pumpAndSettle();

        await _pumpRegistrationFlow(tester);
        await tester.tap(find.text('Bayar Sekarang'));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 400));
        await _returnFromPaymentWebView(tester);

        // First dialog tick: sync reports settled, canonical read reports no
        // capability â†’ settledNotYetActive. The dialog waits; nothing navigates.
        await tester.pump(const Duration(seconds: 3));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 50));
        expect(paymentDatasource.syncCalls, greaterThanOrEqualTo(1));
        expect(find.text('Dashboard Penjual'), findsNothing);
        expect(
          find.text(
            'Pembayaran terkonfirmasi. Menyelesaikan aktivasi seller Anda.',
          ),
          findsOneWidget,
        );

        // Close the dialog: the wizard STAYS in the confirmation-pending state.
        await tester.tap(find.text('Tutup'));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 400));

        // Still on the wizard â€” never navigated, never re-offered a pay CTA.
        expect(
          _locationOf(tester, find.text('Pembayaran sedang dikonfirmasi')),
          RoutePaths.sellerUpgrade,
        );
        expect(find.text('Dashboard Penjual'), findsNothing);
        expect(
          find.text('Bayar Sekarang'),
          findsNothing,
          reason: 'a settled-but-unactivated payment must never re-offer pay',
        );
        expect(find.text('Pembayaran sedang dikonfirmasi'), findsOneWidget);
        expect(
          find.text('Cek status pembayaran'),
          findsAtLeastNWidgets(1),
          reason: 'the pending state must expose an explicit recheck action',
        );

        // The explicit recheck reopens the canonical dialog and syncs again.
        final syncCallsBefore = paymentDatasource.syncCalls;
        await tester.tap(find.text('Cek status pembayaran').first);
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 50));
        await tester.pump(const Duration(seconds: 3));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 50));

        expect(paymentDatasource.syncCalls, greaterThan(syncCallsBefore));
        expect(find.text('Memproses pembayaran'), findsOneWidget);
        expect(find.text('Dashboard Penjual'), findsNothing);
      },
    );
  });

  group('True renewal keeps its own flow (no regression)', () {
    testWidgets('expired renewal pops back to its caller, not the dashboard', (
      tester,
    ) async {
      final binding = TestWidgetsFlutterBinding.ensureInitialized();
      _mockUrlLauncher(binding);

      final expiredUser = _sellerUser(
        hasSellerProfile: true,
        hasMarketAuthority: false,
        sellerSubscriptionStatus: 'expired',
      );
      final activeUser = _sellerUser(
        hasSellerProfile: true,
        hasMarketAuthority: true,
        sellerSubscriptionStatus: 'active',
      );
      final controller = _FakeAuthController(
        AuthState.authenticated(expiredUser, emailVerified: true),
      );
      final sellerRemoteDatasource = _FakeSellerRemoteDatasource()
        ..paymentUrl = 'https://example.com/pay'
        ..paymentId = 'payment-nav-5';
      final paymentDatasource = _FakePaymentRemoteDatasource()
        ..syncResult = Result<Map<String, dynamic>>.success({
          'settled': true,
          'status': 'settlement',
          'provider_state': 'settled',
          'mutated': true,
        });
      final router = _router(initialLocation: '/home');
      await tester.pumpWidget(
        ProviderScope(
          overrides: _overrides(
            controller: controller,
            sellerRemoteDatasource: sellerRemoteDatasource,
            sellerRepository: _FakeSellerRepository(
              initialSubscription: _subscriptionSnapshot(
                expiryDate: DateTime.utc(2026, 6, 30),
              ),
              paymentDatasource: sellerRemoteDatasource,
            ),
            paymentDatasource: paymentDatasource,
            dashboardSubscription: _subscriptionSnapshot(
              expiryDate: DateTime.utc(2027, 6, 30),
            ),
          ),
          child: MaterialApp.router(
            routerConfig: router,
            theme: ThemeData(useMaterial3: true),
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
          ),
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Open renewal'));
      await tester.pumpAndSettle();

      await _selectRenewalMethod(tester);
      await tester.tap(find.text('Bayar & Perpanjang'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 10));
      await _returnFromPaymentWebView(tester);

      controller.update(
        AuthState.authenticated(activeUser, emailVerified: true),
      );
      await tester.pump(const Duration(seconds: 3));
      await tester.pumpAndSettle();

      // Renewal success returns to its caller â€” the dashboard is the
      // first-activation destination only.
      expect(
        find.text('Perpanjangan seller berhasil diproses'),
        findsOneWidget,
      );
      expect(find.text('Open renewal'), findsOneWidget);
      expect(_locationOf(tester, find.text('Open renewal')), '/home');
      expect(find.text('Dashboard Penjual'), findsNothing);
    });
  });
}
