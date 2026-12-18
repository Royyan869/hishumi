import 'package:flutter/material.dart';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/config/seller_upgrade_config_entity.dart';
import 'package:hishumi/core/config/seller_upgrade_config_provider.dart';
import 'package:hishumi/domains/commerce/transaction/order/order.dart';
import 'package:hishumi/domains/user/identity/verification/verification.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart'
    show shippingNotifierProvider;
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/shipping_notifier.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/shipping_state.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_earnings.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_earning_history.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_analytics_read.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_performance.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_subscription.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_subscription_payment_methods.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/withdrawal.dart';
import 'package:hishumi/domains/user/preference/seller/domain/repositories/seller_repository.dart';
import 'package:hishumi/domains/user/preference/seller/seller_di.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/screens/seller_dashboard_screen.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/screens/seller_earnings_screen.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/providers/withdraw_notifier.dart';
import 'package:hishumi/domains/user/profile/domain/entities/bank_account_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/bank_account_provider.dart';

class _FakeSellerAuthController extends AuthController {
  _FakeSellerAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

class _VerifiedUserVerificationNotifier extends UserVerificationNotifier {
  @override
  UserVerificationState build() => const UserVerificationState.success(
    status: UserVerificationStatus.approved,
  );

  @override
  Future<void> loadStatus({bool force = false}) async {}
}

class _UnverifiedUserVerificationNotifier extends UserVerificationNotifier {
  @override
  UserVerificationState build() => const UserVerificationState.success(
    status: UserVerificationStatus.notSubmitted,
  );

  @override
  Future<void> loadStatus({bool force = false}) async {}
}

/// Starts unknown, then the Earnings screen's `ensureLoaded()` must resolve
/// the real approved state before the first withdraw decision.
class _AutoLoadingUserVerificationNotifier extends UserVerificationNotifier {
  _AutoLoadingUserVerificationNotifier(this.onEnsureLoaded);

  final void Function() onEnsureLoaded;

  @override
  UserVerificationState build() => const UserVerificationState.unknown();

  @override
  Future<void> ensureLoaded() async {
    onEnsureLoaded();
    state = const UserVerificationState.success(
      status: UserVerificationStatus.approved,
    );
  }
}

class _ResumeRecordingVerificationNotifier extends UserVerificationNotifier {
  int forcedLoads = 0;

  @override
  UserVerificationState build() => const UserVerificationState.success(
    status: UserVerificationStatus.approved,
  );

  @override
  Future<void> ensureLoaded() async {}

  @override
  Future<void> loadStatus({bool force = false}) async {
    if (force) forcedLoads++;
  }
}

class _ReadyShippingNotifier extends ShippingNotifier {
  @override
  ShippingSetupsListState build() =>
      ShippingSetupsListLoaded([_activeShippingSetup()]);
}

class _FailingSellerRepository implements SellerRepository {
  @override
  Future<Result<SellerAnalytics>> getAnalytics(String sellerId) async {
    throw UnimplementedError();
  }

  @override
  Future<Result<SellerPerformance>> getPerformance(String sellerId) async {
    throw UnimplementedError();
  }

  @override
  Future<Result<SellerEarnings>> getEarnings(String sellerId) async {
    throw Exception('boom');
  }

  @override
  Future<Result<SellerEarningsHistoryPage>> getEarningsHistory({
    int limit = 20,
    int offset = 0,
  }) async {
    throw Exception('boom');
  }

  @override
  Future<Result<SellerEarningRecord>> getEarningDetail(String orderId) async {
    throw Exception('boom');
  }

  @override
  Future<Result<List<WithdrawalRecord>>> getWithdrawalHistory({
    required String sellerId,
    int limit = 20,
    int offset = 0,
  }) async {
    throw UnimplementedError();
  }

  @override
  Future<Result<SellerSubscription>> getSubscription(String sellerId) async {
    throw UnimplementedError();
  }

  @override
  Future<SellerSubscriptionPaymentMethods>
  getSubscriptionPaymentMethods() async {
    throw UnimplementedError();
  }

  @override
  Future<Map<String, dynamic>> initiateSubscriptionPayment({
    required String paymentMethodCode,
  }) async {
    throw UnimplementedError();
  }

  @override
  Future<Result<WithdrawResult>> requestWithdraw(
    WithdrawRequest request, {
    String? idempotencyKey,
  }) async {
    throw UnimplementedError();
  }

  @override
  Future<Result<List<Withdrawal>>> getWithdrawHistory({
    int limit = 100,
    int offset = 0,
  }) async {
    throw UnimplementedError();
  }
}

AuthUser _sellerUser() {
  final now = DateTime.utc(2026, 8, 1);
  return AuthUser(
    id: 'seller-001',
    createdAt: now,
    updatedAt: now,
    email: 'seller@example.com',
    username: 'seller01',
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    hasSellerProfile: true,
    sellerSubscriptionStatus: 'active',
    hasMarketAuthority: true,
  );
}

SellerEarnings _earnings({
  double availableBalance = 125000,
  double lifetimeEarnings = 890000,
  double totalWithdrawn = 420000,
  double withdrawalFeeAmount = 5000,
}) {
  return SellerEarnings(
    sellerId: _sellerUser().id,
    lifetimeEarnings: lifetimeEarnings,
    availableBalance: availableBalance,
    withdrawalFeeAmount: withdrawalFeeAmount,
    totalWithdrawn: totalWithdrawn,
  );
}

BankAccountEntity _defaultBankAccount() {
  final now = DateTime.utc(2026, 8, 1);
  return BankAccountEntity(
    id: 'bank-001',
    bankName: 'BCA',
    bankCode: 'BCA',
    accountNumber: '1234567890',
    accountHolderName: 'Seller One',
    isDefault: true,
    status: BankAccountStatus.approved,
    canSetPrimary: false,
    createdAt: now,
    updatedAt: now,
  );
}

ShippingSetup _activeShippingSetup() {
  final now = DateTime.utc(2026, 8, 1);
  return ShippingSetup(
    id: 'shipping-001',
    name: 'Bus Kencana',
    type: ShippingType.bus,
    coverageAreas: const [],
    isActive: true,
    createdAt: now,
    updatedAt: now,
  );
}

SellerSubscription _activeSubscription() {
  final now = DateTime.utc(2026, 8, 1);
  return SellerSubscription(
    isActive: true,
    yearlyFee: 70000,
    startDate: now.subtract(const Duration(days: 30)),
    expiryDate: now.add(const Duration(days: 60)),
    status: SubscriptionStatus.active,
    paymentId: 'payment-001',
    createdAt: now.subtract(const Duration(days: 30)),
  );
}

dynamic _queueSafeOverrides() {
  return [
    shippingNotifierProvider.overrideWith(() => _ReadyShippingNotifier()),
    watchSellerOrdersProvider(
      sellerId: _sellerUser().id,
      status: OrderStatus.pending,
    ).overrideWith((ref) => Stream.value(const [])),
    watchSellerOrdersProvider(
      sellerId: _sellerUser().id,
      status: OrderStatus.paid,
    ).overrideWith((ref) => Stream.value(const [])),
    sellerSubscriptionFutureProvider(
      _sellerUser().id,
    ).overrideWith((ref) async => _activeSubscription()),
    sellerUpgradeConfigProvider.overrideWith(
      (ref) async => const SellerUpgradeConfigEntity(
        yearlyFee: 70000,
        durationDays: 365,
        isEnabled: true,
        renewalReminderDays: 7,
      ),
    ),
  ];
}

GoRouter _router({String initialLocation = RoutePaths.sellerDashboard}) {
  return GoRouter(
    initialLocation: initialLocation,
    routes: [
      GoRoute(
        path: RoutePaths.sellerDashboard,
        builder: (context, state) => const SellerDashboardScreen(),
      ),
      GoRoute(
        path: RoutePaths.sellerEarnings,
        builder: (context, state) => const SellerEarningsScreen(),
      ),
      GoRoute(
        path: RoutePaths.sellerBankAccounts,
        builder: (context, state) =>
            const Scaffold(body: Text('Bank Accounts')),
      ),
    ],
  );
}

Widget _buildApp({
  required dynamic overrides,
  String initialLocation = RoutePaths.sellerDashboard,
}) {
  return ProviderScope(
    overrides: [..._queueSafeOverrides(), ...overrides],
    child: MaterialApp.router(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      routerConfig: _router(initialLocation: initialLocation),
      theme: ThemeData(useMaterial3: true),
    ),
  );
}

void main() {
  group('Seller dashboard earnings exposure', () {
    testWidgets('available balance error stays isolated from dashboard', (
      tester,
    ) async {
      await tester.pumpWidget(
        _buildApp(
          overrides: [
            authControllerProvider.overrideWith(
              () => _FakeSellerAuthController(
                AuthState.authenticated(_sellerUser(), emailVerified: true),
              ),
            ),
            userVerificationNotifierProvider.overrideWith(
              _VerifiedUserVerificationNotifier.new,
            ),
            sellerRepositoryProvider.overrideWith(
              (ref) => _FailingSellerRepository(),
            ),
          ],
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Dashboard Penjual'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets(
      'earnings screen shows balance hierarchy and empty withdrawal history',
      (tester) async {
        await tester.pumpWidget(
          _buildApp(
            overrides: [
              authControllerProvider.overrideWith(
                () => _FakeSellerAuthController(
                  AuthState.authenticated(_sellerUser(), emailVerified: true),
                ),
              ),
              userVerificationNotifierProvider.overrideWith(
                _VerifiedUserVerificationNotifier.new,
              ),
              sellerEarningsProvider.overrideWith(
                (ref, sellerId) async => _earnings(),
              ),
              bankAccountsStreamProvider(_sellerUser().id).overrideWith(
                (ref) => Stream.value(Result.success([_defaultBankAccount()])),
              ),
              withdrawalHistoryProvider.overrideWith((ref) async => const []),
            ],
            initialLocation: RoutePaths.sellerEarnings,
          ),
        );
        await tester.pumpAndSettle();

        // Production balance card titles (Indonesian — this screen is id-first;
        // the old English pins were aligned to the codebase, per doctrine
        // "test mengikuti codebase"). The detailed definitions moved to the
        // canonical AppBar Info surface, so each title now appears once.
        expect(find.text('Saldo Tersedia'), findsOneWidget);
        expect(find.text('Total Penghasilan'), findsOneWidget);
        expect(find.text('Total Penarikan'), findsOneWidget);
        expect(find.text('Saldo Tertahan'), findsNothing);

        // Production withdraw button text.
        expect(
          find.widgetWithText(ElevatedButton, 'Tarik Dana'),
          findsOneWidget,
        );

        // Empty withdrawal history (canonical production text).
        expect(find.text('Belum ada riwayat penarikan'), findsOneWidget);

        // Withdraw button is enabled (balance >= minimum).
        final button = tester.widget<ElevatedButton>(
          find.widgetWithText(ElevatedButton, 'Tarik Dana'),
        );
        expect(button.onPressed, isNotNull);
      },
    );

    testWidgets(
      'approved seller can open the withdrawal form without visiting verification',
      (tester) async {
        var ensureLoadedCalls = 0;
        await tester.pumpWidget(
          _buildApp(
            overrides: [
              authControllerProvider.overrideWith(
                () => _FakeSellerAuthController(
                  AuthState.authenticated(_sellerUser(), emailVerified: true),
                ),
              ),
              userVerificationNotifierProvider.overrideWith(
                () => _AutoLoadingUserVerificationNotifier(
                  () => ensureLoadedCalls++,
                ),
              ),
              sellerEarningsProvider.overrideWith(
                (ref, sellerId) async => _earnings(),
              ),
              bankAccountsStreamProvider(_sellerUser().id).overrideWith(
                (ref) => Stream.value(Result.success([_defaultBankAccount()])),
              ),
              withdrawalHistoryProvider.overrideWith((ref) async => const []),
            ],
            initialLocation: RoutePaths.sellerEarnings,
          ),
        );
        await tester.pumpAndSettle();

        expect(
          ensureLoadedCalls,
          greaterThan(0),
          reason: 'Earnings entry must load verification automatically',
        );

        final withdrawButton = find.widgetWithText(
          ElevatedButton,
          'Tarik Dana',
        );
        await tester.scrollUntilVisible(
          withdrawButton,
          200,
          scrollable: find.byType(Scrollable),
        );
        await tester.tap(withdrawButton);
        await tester.pumpAndSettle();

        // The button and the opened dialog share the canonical label.
        expect(find.text('Tarik Dana'), findsWidgets);
        expect(find.text('Verifikasi Diperlukan'), findsNothing);
      },
    );

    testWidgets('app resume re-checks the canonical verification status', (
      tester,
    ) async {
      final notifier = _ResumeRecordingVerificationNotifier();
      await tester.pumpWidget(
        _buildApp(
          overrides: [
            authControllerProvider.overrideWith(
              () => _FakeSellerAuthController(
                AuthState.authenticated(_sellerUser(), emailVerified: true),
              ),
            ),
            userVerificationNotifierProvider.overrideWith(() => notifier),
            sellerEarningsProvider.overrideWith(
              (ref, sellerId) async => _earnings(),
            ),
            bankAccountsStreamProvider(_sellerUser().id).overrideWith(
              (ref) => Stream.value(Result.success([_defaultBankAccount()])),
            ),
            withdrawalHistoryProvider.overrideWith((ref) async => const []),
          ],
          initialLocation: RoutePaths.sellerEarnings,
        ),
      );
      await tester.pumpAndSettle();
      expect(notifier.forcedLoads, 0);

      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await tester.pump();

      expect(
        notifier.forcedLoads,
        1,
        reason: 'resume must re-read the canonical status',
      );
    });

    testWidgets(
      'unverified seller triggers verification dialog on withdraw tap',
      (tester) async {
        await tester.pumpWidget(
          _buildApp(
            overrides: [
              authControllerProvider.overrideWith(
                () => _FakeSellerAuthController(
                  AuthState.authenticated(_sellerUser(), emailVerified: true),
                ),
              ),
              userVerificationNotifierProvider.overrideWith(
                _UnverifiedUserVerificationNotifier.new,
              ),
              sellerEarningsProvider.overrideWith(
                (ref, sellerId) async => _earnings(),
              ),
              bankAccountsStreamProvider(_sellerUser().id).overrideWith(
                (ref) => Stream.value(Result.success([_defaultBankAccount()])),
              ),
              withdrawalHistoryProvider.overrideWith((ref) async => const []),
            ],
            initialLocation: RoutePaths.sellerEarnings,
          ),
        );
        await tester.pumpAndSettle();

        // Tap the withdraw button — production gates verification inside
        // the WithdrawDialog, not at the button level.
        final withdrawButton = find.widgetWithText(
          ElevatedButton,
          'Tarik Dana',
        );
        await tester.scrollUntilVisible(
          withdrawButton,
          200,
          scrollable: find.byType(Scrollable),
        );
        await tester.tap(withdrawButton);
        await tester.pumpAndSettle();

        // WithdrawDialog._buildVerificationRequiredDialog renders these
        // when userVerificationNotifierProvider.isVerified == false.
        expect(find.text('Verifikasi Diperlukan'), findsOneWidget);
        expect(
          find.text(
            'Verifikasi identitas diperlukan sebelum Anda dapat menarik dana '
            'atau melakukan tindakan yang memerlukan verifikasi.',
          ),
          findsOneWidget,
        );
        expect(
          find.widgetWithText(ElevatedButton, 'Verifikasi Sekarang'),
          findsOneWidget,
        );
      },
    );

    testWidgets('withdrawal history error shows canonical error text', (
      tester,
    ) async {
      await tester.pumpWidget(
        _buildApp(
          overrides: [
            authControllerProvider.overrideWith(
              () => _FakeSellerAuthController(
                AuthState.authenticated(_sellerUser(), emailVerified: true),
              ),
            ),
            userVerificationNotifierProvider.overrideWith(
              _VerifiedUserVerificationNotifier.new,
            ),
            sellerEarningsProvider.overrideWith(
              (ref, sellerId) async => _earnings(),
            ),
            bankAccountsStreamProvider(_sellerUser().id).overrideWith(
              (ref) => Stream.value(Result.success([_defaultBankAccount()])),
            ),
            withdrawalHistoryProvider.overrideWith((ref) async {
              throw Exception('history boom');
            }),
          ],
          initialLocation: RoutePaths.sellerEarnings,
        ),
      );
      await tester.pumpAndSettle();

      // Production error handler renders this exact text (no key, no retry
      // button — this is the canonical error state).
      expect(find.text('Gagal memuat riwayat penarikan'), findsOneWidget);
    });
  });
}
