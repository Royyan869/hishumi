import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/config/seller_upgrade_config_entity.dart';
import 'package:hishumi/core/config/seller_upgrade_config_provider.dart'
    as upgrade_config;
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/user/identity/authentication/data/auth_providers.dart'
    as auth_data;
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/seller_tier.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/user_profile_patch.dart';
import 'package:hishumi/domains/finance/transaction/payment/data/remote/payment_remote_datasource.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/providers/payment_providers.dart'
    show paymentRemoteDatasourceProvider;
import 'package:hishumi/domains/user/preference/seller/data/dto/seller_dto.dart';
import 'package:hishumi/domains/user/preference/seller/data/remote/seller_remote_datasource.dart';
import 'package:hishumi/domains/user/preference/seller/data/seller_providers.dart'
    show sellerRemoteDatasourceProvider, sellerRepositoryProvider;
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_subscription.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_subscription_payment_methods.dart';
import 'package:hishumi/domains/user/preference/seller/domain/repositories/seller_repository.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/screens/seller_renewal_screen.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:mockito/mockito.dart';

/// SCOPE 3 — canonical seller renewal contract.
///
/// Seller Renewal is PAYMENT-ONLY for users who are ALREADY sellers:
/// read-only subscription context → payment method → subscription payment
/// → internal Payment WebView → status polling → renewal result.
///
/// These tests are the anti-resurrection lock: renewal must never run seller
/// onboarding, never mutate the seller/store profile, and never require
/// registration terms or registration wizard steps.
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
  int updateProfileCalls = 0;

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
    updateProfileCalls++;
    return Result.success(
      UserProfilePatch(username: username, bio: bio, phoneNumber: phoneNumber),
    );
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
  String? lastPaymentMethodCode;
  int methodsCalls = 0;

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
    methodsCalls++;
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
    lastPaymentMethodCode = paymentMethodCode;
    return <String, dynamic>{
      'payment_url': paymentUrl,
      if (paymentId != null) 'payment_id': paymentId,
    };
  }
}

/// Fake for POST /payments/:id/sync. The default production path is
/// unreachable in widget tests, so every sync view must be scripted here —
/// a test that never scripts it proves nothing about confirmation.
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

class _FakeSellerRepository implements SellerRepository {
  _FakeSellerRepository({
    required SellerSubscription initialSubscription,
    this.paymentDatasource,
  }) : _subscription = initialSubscription;

  int subscriptionCalls = 0;
  SellerSubscription _subscription;

  /// The screen now reaches subscription-payment operations through the
  /// repository (one layering authority), so the fake delegates to the same
  /// datasource fake the assertions already count against.
  final _FakeSellerRemoteDatasource? paymentDatasource;

  void updateSubscription(SellerSubscription subscription) {
    _subscription = subscription;
  }

  @override
  Future<Result<SellerSubscription>> getSubscription(String sellerId) async {
    subscriptionCalls++;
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

/// Backend with NO seller_subscriptions row: GET /seller/subscription → 404
/// (first activation — the seller has never had an interval).
class _FakeSellerRepositoryNoSubscription implements SellerRepository {
  int subscriptionCalls = 0;

  @override
  Future<Result<SellerSubscription>> getSubscription(String sellerId) async {
    subscriptionCalls++;
    return Result<SellerSubscription>.error('Not Found');
  }

  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

AuthUser _sellerUser({
  required String id,
  required bool hasMarketAuthority,
  String subscriptionStatus = 'expired',
}) {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: id,
    createdAt: now,
    updatedAt: now,
    email: '$id@example.com',
    username: id,
    bio: 'Bio $id',
    phoneNumber: '+628123456789',
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    // Renewal only exists for users who ALREADY have a seller profile.
    hasSellerProfile: true,
    sellerSubscriptionStatus: hasMarketAuthority
        ? 'active'
        : subscriptionStatus,
    hasMarketAuthority: hasMarketAuthority,
    sellerTier: SellerTier.sellerElite,
    lifecycle: ContentLifecycle.active,
  );
}

SellerSubscription _subscriptionSnapshot({
  required DateTime expiryDate,
  required String paymentId,
}) {
  final now = DateTime.utc(2026, 1, 1);
  return SellerSubscription(
    isActive: true,
    yearlyFee: 250000,
    startDate: now,
    expiryDate: expiryDate,
    status: SubscriptionStatus.active,
    paymentId: paymentId,
    createdAt: now,
    lastRenewalDate: now,
  );
}

/// Real routes: renewal is reached from the signed-in shell (e.g. the seller
/// dashboard CTA) and its payment URL opens the internal Payment WebView.
Widget _wrap(
  _FakeAuthController controller,
  _FakeAuthRepository authRepository,
  _FakeSellerRemoteDatasource sellerRemoteDatasource,
  SellerRepository sellerRepository, {
  PaymentRemoteDatasource? paymentDatasource,
}) {
  return ProviderScope(
    overrides: [
      authControllerProvider.overrideWith(() => controller),
      auth_data.authRepositoryProvider.overrideWithValue(authRepository),
      sellerRemoteDatasourceProvider.overrideWithValue(sellerRemoteDatasource),
      sellerRepositoryProvider.overrideWithValue(sellerRepository),
      if (paymentDatasource != null)
        paymentRemoteDatasourceProvider.overrideWithValue(paymentDatasource),
      upgrade_config.sellerUpgradeConfigProvider.overrideWith(
        (ref) async => const SellerUpgradeConfigEntity(
          yearlyFee: 250000,
          durationDays: 365,
          isEnabled: true,
          renewalReminderDays: 30,
        ),
      ),
    ],
    child: MaterialApp.router(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      routerConfig: GoRouter(
        initialLocation: '/home',
        routes: [
          GoRoute(
            path: '/home',
            builder: (context, state) => Scaffold(
              body: Center(
                child: ElevatedButton(
                  onPressed: () => context.push(RoutePaths.sellerRenewal),
                  child: const Text('Open renewal'),
                ),
              ),
            ),
          ),
          GoRoute(
            path: RoutePaths.sellerRenewal,
            builder: (context, state) => const SellerRenewalScreen(),
          ),
          GoRoute(
            path: RoutePaths.paymentWebview,
            builder: (context, state) =>
                const Scaffold(body: Text('Payment WebView')),
          ),
        ],
      ),
    ),
  );
}

Future<void> _openRenewal(WidgetTester tester) async {
  await tester.pumpAndSettle();
  await tester.tap(find.text('Open renewal'));
  await tester.pumpAndSettle();
}

Future<void> _selectPaymentMethod(WidgetTester tester) async {
  await tester.tap(find.text('Pilih metode pembayaran'));
  await tester.pumpAndSettle();
  await tester.tap(find.text('BCA Virtual Account'));
  await tester.pumpAndSettle();
}

/// The renewal payment flow awaits the internal Payment WebView (`context.push`
/// completes when that route is dismissed); returning from it starts payment
/// confirmation polling.
Future<void> _returnFromPaymentWebView(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));
  expect(find.text('Payment WebView'), findsOneWidget);

  GoRouter.of(tester.element(find.text('Payment WebView'))).pop();
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));

  expect(find.text('Memproses pembayaran'), findsOneWidget);
}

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

void main() {
  group('SellerRenewalScreen — payment-only lifecycle', () {
    testWidgets(
      'reads subscription context only: no editable seller/store fields',
      (tester) async {
        final user = _sellerUser(
          id: 'expired-seller',
          hasMarketAuthority: false,
        );
        final controller = _FakeAuthController(
          AuthState.authenticated(user, emailVerified: true),
        );
        final authRepository = _FakeAuthRepository();
        final sellerRemoteDatasource = _FakeSellerRemoteDatasource();
        final sellerRepository = _FakeSellerRepository(
          initialSubscription: _subscriptionSnapshot(
            expiryDate: DateTime.utc(2026, 6, 30),
            paymentId: 'payment-old',
          ),
          paymentDatasource: sellerRemoteDatasource,
        );

        await tester.pumpWidget(
          _wrap(
            controller,
            authRepository,
            sellerRemoteDatasource,
            sellerRepository,
          ),
        );
        await _openRenewal(tester);

        // Read-only context.
        expect(find.text('Mode perpanjang'), findsOneWidget);
        expect(find.text('Ringkasan Pembayaran Seller'), findsOneWidget);

        // No registration surface whatsoever: no account/store fields and no
        // registration terms consent.
        expect(find.byType(TextField), findsNothing);
        expect(find.byType(TextFormField), findsNothing);
        expect(find.byType(Checkbox), findsNothing);
        expect(find.text('Lanjut Lengkapi Data'), findsNothing);
        expect(find.text('Lengkapi Akun Seller Baru'), findsNothing);
        expect(find.text('Paket & Syarat Seller'), findsNothing);
      },
    );

    testWidgets(
      'canonical trigger forwards the selected method code to the picker',
      (tester) async {
        final user = _sellerUser(
          id: 'expired-seller',
          hasMarketAuthority: false,
        );
        final controller = _FakeAuthController(
          AuthState.authenticated(user, emailVerified: true),
        );
        final authRepository = _FakeAuthRepository();
        final sellerRemoteDatasource = _FakeSellerRemoteDatasource();
        final sellerRepository = _FakeSellerRepository(
          initialSubscription: _subscriptionSnapshot(
            expiryDate: DateTime.utc(2026, 6, 30),
            paymentId: 'payment-old',
          ),
          paymentDatasource: sellerRemoteDatasource,
        );

        await tester.pumpWidget(
          _wrap(
            controller,
            authRepository,
            sellerRemoteDatasource,
            sellerRepository,
          ),
        );
        await _openRenewal(tester);

        // The obsolete local renderer is replaced by the one canonical trigger.
        expect(find.byType(PaymentMethodTrigger), findsOneWidget);

        await _selectPaymentMethod(tester);
        expect(find.text('BCA Virtual Account'), findsOneWidget);

        // Re-opening the canonical picker forwards the selected code: the
        // current row renders checked.
        await tester.tap(find.byIcon(Icons.chevron_right));
        await tester.pumpAndSettle();
        expect(find.byIcon(Icons.check_circle), findsOneWidget);
      },
    );

    testWidgets(
      'renewal payment never calls onboarding and never mutates the seller profile',
      (tester) async {
        final binding = TestWidgetsFlutterBinding.ensureInitialized();
        final urlLauncherCalls = _mockUrlLauncher(binding);

        final user = _sellerUser(
          id: 'expired-seller',
          hasMarketAuthority: false,
        );
        final controller = _FakeAuthController(
          AuthState.authenticated(user, emailVerified: true),
        );
        final authRepository = _FakeAuthRepository();
        final sellerRemoteDatasource = _FakeSellerRemoteDatasource()
          ..paymentUrl = 'https://example.com/pay';
        final sellerRepository = _FakeSellerRepository(
          initialSubscription: _subscriptionSnapshot(
            expiryDate: DateTime.utc(2026, 6, 30),
            paymentId: 'payment-old',
          ),
          paymentDatasource: sellerRemoteDatasource,
        );

        await tester.pumpWidget(
          _wrap(
            controller,
            authRepository,
            sellerRemoteDatasource,
            sellerRepository,
          ),
        );
        await _openRenewal(tester);

        await _selectPaymentMethod(tester);
        await tester.tap(find.text('Bayar & Perpanjang'));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 10));

        // Payment uses the shared payment infrastructure (POST initiate with the
        // chosen method code only) — never POST /seller/onboarding, never
        // updateProfile.
        expect(sellerRemoteDatasource.onboardingCalls, 0);
        expect(authRepository.updateProfileCalls, 0);
        expect(sellerRemoteDatasource.paymentCalls, 1);
        expect(sellerRemoteDatasource.lastPaymentMethodCode, 'bca_va');
        // Payment URLs are presented exclusively inside HiShumi's internal WebView.
        expect(urlLauncherCalls, isEmpty);

        await _returnFromPaymentWebView(tester);
      },
    );

    testWidgets(
      'expired renewal is confirmed by market authority alone (single authority)',
      (tester) async {
        final binding = TestWidgetsFlutterBinding.ensureInitialized();
        final urlLauncherCalls = _mockUrlLauncher(binding);

        final expiredUser = _sellerUser(
          id: 'expired-seller',
          hasMarketAuthority: false,
        );
        final activeUser = _sellerUser(
          id: 'expired-seller',
          hasMarketAuthority: true,
        );
        final controller = _FakeAuthController(
          AuthState.authenticated(expiredUser, emailVerified: true),
        );
        final authRepository = _FakeAuthRepository();
        final sellerRemoteDatasource = _FakeSellerRemoteDatasource()
          ..paymentUrl = 'https://example.com/pay';
        final sellerRepository = _FakeSellerRepository(
          initialSubscription: _subscriptionSnapshot(
            expiryDate: DateTime.utc(2026, 6, 30),
            paymentId: 'payment-old',
          ),
          paymentDatasource: sellerRemoteDatasource,
        );

        await tester.pumpWidget(
          _wrap(
            controller,
            authRepository,
            sellerRemoteDatasource,
            sellerRepository,
          ),
        );
        await _openRenewal(tester);

        await _selectPaymentMethod(tester);
        await tester.tap(find.text('Bayar & Perpanjang'));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 10));

        expect(urlLauncherCalls, isEmpty);
        await _returnFromPaymentWebView(tester);

        // SINGLE AUTHORITY: the seller was inactive at submit, so the
        // canonical capability verdict alone confirms the renewal. No second
        // GET /seller/subscription expiry gate may hold success hostage —
        // an active interval can only be written by ProcessSuccessfulPaymentTx
        // (settled payment).
        controller.update(
          AuthState.authenticated(activeUser, emailVerified: true),
        );
        await tester.pump(const Duration(seconds: 3));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 600));

        expect(find.text('Memproses pembayaran'), findsNothing);
        expect(
          find.text('Perpanjangan seller berhasil diproses'),
          findsOneWidget,
        );
        expect(sellerRemoteDatasource.onboardingCalls, 0);
        expect(authRepository.updateProfileCalls, 0);
      },
    );

    testWidgets(
      'early renewal (already active at submit) still requires interval movement',
      (tester) async {
        final binding = TestWidgetsFlutterBinding.ensureInitialized();
        _mockUrlLauncher(binding);

        final user = _sellerUser(id: 'active-seller', hasMarketAuthority: true);
        final controller = _FakeAuthController(
          AuthState.authenticated(user, emailVerified: true),
        );
        final authRepository = _FakeAuthRepository();
        final sellerRemoteDatasource = _FakeSellerRemoteDatasource()
          ..paymentUrl = 'https://example.com/pay';
        final sellerRepository = _FakeSellerRepository(
          initialSubscription: _subscriptionSnapshot(
            expiryDate: DateTime.utc(2026, 12, 31),
            paymentId: 'payment-active',
          ),
          paymentDatasource: sellerRemoteDatasource,
        );

        await tester.pumpWidget(
          _wrap(
            controller,
            authRepository,
            sellerRemoteDatasource,
            sellerRepository,
          ),
        );
        await _openRenewal(tester);

        await _selectPaymentMethod(tester);
        await tester.tap(find.text('Bayar & Perpanjang'));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 10));
        await _returnFromPaymentWebView(tester);

        // Capability was already true at submit, so it cannot prove the new
        // payment. Expiry unchanged → still waiting, no success claimed.
        await tester.pump(const Duration(seconds: 3));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 50));

        expect(find.text('Memproses pembayaran'), findsOneWidget);
        expect(
          find.text('Perpanjangan seller berhasil diproses'),
          findsNothing,
        );

        // Interval moved forward → the single relevant signal confirms.
        sellerRepository.updateSubscription(
          _subscriptionSnapshot(
            expiryDate: DateTime.utc(2027, 12, 31),
            paymentId: 'payment-new',
          ),
        );
        await tester.pump(const Duration(seconds: 3));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 600));

        expect(find.text('Memproses pembayaran'), findsNothing);
        expect(
          find.text('Perpanjangan seller berhasil diproses'),
          findsOneWidget,
        );
      },
    );

    testWidgets('active seller can early renew without recreating identity', (
      tester,
    ) async {
      final user = _sellerUser(id: 'active-seller', hasMarketAuthority: true);
      final controller = _FakeAuthController(
        AuthState.authenticated(user, emailVerified: true),
      );
      final authRepository = _FakeAuthRepository();
      final sellerRemoteDatasource = _FakeSellerRemoteDatasource()
        ..paymentUrl = 'https://example.com/pay';
      final sellerRepository = _FakeSellerRepository(
        initialSubscription: _subscriptionSnapshot(
          expiryDate: DateTime.utc(2026, 12, 31),
          paymentId: 'payment-active',
        ),
        paymentDatasource: sellerRemoteDatasource,
      );

      await tester.pumpWidget(
        _wrap(
          controller,
          authRepository,
          sellerRemoteDatasource,
          sellerRepository,
        ),
      );
      await _openRenewal(tester);

      expect(find.text('Mode perpanjang dini'), findsOneWidget);

      await _selectPaymentMethod(tester);
      await tester.tap(find.text('Bayar & Perpanjang'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 10));

      expect(sellerRemoteDatasource.onboardingCalls, 0);
      expect(authRepository.updateProfileCalls, 0);
      expect(sellerRemoteDatasource.paymentCalls, 1);
    });
  });

  group('SellerRenewalScreen — single-authority explicit states', () {
    testWidgets('unknown auth snapshot never renders Perpanjang copy', (
      tester,
    ) async {
      final controller = _FakeAuthController(const AuthState.unauthenticated());
      final authRepository = _FakeAuthRepository();
      final sellerRemoteDatasource = _FakeSellerRemoteDatasource();
      final sellerRepository = _FakeSellerRepositoryNoSubscription();

      await tester.pumpWidget(
        _wrap(
          controller,
          authRepository,
          sellerRemoteDatasource,
          sellerRepository,
        ),
      );
      // No pumpAndSettle: the neutral loading spinner intentionally never
      // settles. Fixed pumps only.
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      await tester.tap(find.text('Open renewal'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));

      // Neutral loading: no activation CTA and no renewal/expiry claim.
      expect(find.text('Langganan Seller'), findsOneWidget);
      expect(find.byType(CircularProgressIndicator), findsWidgets);
      expect(find.text('Perpanjang Seller'), findsNothing);
      expect(find.text('Perpanjang Langganan'), findsNothing);
      expect(find.text('Mode perpanjang'), findsNothing);
      expect(find.text('Mode perpanjang dini'), findsNothing);
      expect(find.text('Bayar & Perpanjang'), findsNothing);
      expect(find.text('Bayar & Aktifkan'), findsNothing);
      expect(find.text('Langganan Anda telah berakhir'), findsNothing);
    });

    testWidgets('sync failure surfaces explicit re-check, never success', (
      tester,
    ) async {
      final binding = TestWidgetsFlutterBinding.ensureInitialized();
      _mockUrlLauncher(binding);

      final user = _sellerUser(id: 'expired-seller', hasMarketAuthority: false);
      final controller = _FakeAuthController(
        AuthState.authenticated(user, emailVerified: true),
      );
      final authRepository = _FakeAuthRepository();
      final sellerRemoteDatasource = _FakeSellerRemoteDatasource()
        ..paymentUrl = 'https://example.com/pay'
        ..paymentId = 'payment-1';
      final paymentDatasource = _FakePaymentRemoteDatasource();
      final sellerRepository = _FakeSellerRepository(
        initialSubscription: _subscriptionSnapshot(
          expiryDate: DateTime.utc(2026, 6, 30),
          paymentId: 'payment-old',
        ),
        paymentDatasource: sellerRemoteDatasource,
      );

      await tester.pumpWidget(
        _wrap(
          controller,
          authRepository,
          sellerRemoteDatasource,
          sellerRepository,
          paymentDatasource: paymentDatasource,
        ),
      );
      await _openRenewal(tester);

      await _selectPaymentMethod(tester);
      await tester.tap(find.text('Bayar & Perpanjang'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 10));
      await _returnFromPaymentWebView(tester);

      // The pending dialog polls: the on-demand sync fails and canonical
      // state is unchanged. The dialog surfaces the explicit failure copy.
      await tester.pump(const Duration(seconds: 3));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      // The sync result was consumed, not skipped: a payment id was tracked
      // and the sync endpoint was actually called.
      expect(paymentDatasource.syncCalls, greaterThanOrEqualTo(1));
      expect(find.text('Memproses pembayaran'), findsOneWidget);
      expect(
        find.text(
          'Konfirmasi status gagal. Tetap di sini — polling akan mencoba '
          'lagi, atau tutup dialog untuk cek manual.',
        ),
        findsOneWidget,
      );
      // Failure is not success and not expiry.
      expect(find.text('Perpanjangan seller berhasil diproses'), findsNothing);

      // Closing the dialog must NOT re-present a fresh pay CTA: the screen
      // stays in the confirmation-pending state.
      await tester.tap(find.text('Tutup'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));

      expect(find.text('Memproses pembayaran'), findsNothing);
      expect(find.text('Cek status pembayaran'), findsOneWidget);
      expect(
        find.text('Bayar & Perpanjang'),
        findsNothing,
        reason: 'a pending payment must never re-present a fresh pay CTA',
      );

      // The explicit recheck reopens the canonical dialog (never a new
      // payment): the sync endpoint is called again.
      final syncCallsBefore = paymentDatasource.syncCalls;
      await tester.tap(find.text('Cek status pembayaran'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));
      await tester.pump(const Duration(seconds: 3));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 50));

      expect(paymentDatasource.syncCalls, greaterThan(syncCallsBefore));
      expect(find.text('Memproses pembayaran'), findsOneWidget);
    });
  });
}
